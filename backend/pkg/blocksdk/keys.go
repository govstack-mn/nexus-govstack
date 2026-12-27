/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 * SPDX-License-Identifier: Apache-2.0
 */

package blocksdk

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/telemetry"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/time/rate"
)

// PermWebhooks lets a key subscribe to the block's events.
const PermWebhooks = "webhooks"

// Client is a system that calls the block. Its key says who it is.
type Client struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Permissions []string   `json:"permissions"`
	CreatedAt   time.Time  `json:"created_at"`
	RevokedAt   *time.Time `json:"revoked_at"`
	// ExpiresAt is when a key issued in a sandbox ends; other keys do not.
	ExpiresAt *time.Time `json:"expires_at"`
	// Member is INSTANCE/CLASS/MEMBER/SUBSYSTEM of one that comes through the
	// Information Mediator, which has no key.
	Member string `json:"member"`
}

// clientColumns are the fields of Client, in their order.
const clientColumns = `id::text, name, permissions, created_at, revoked_at, expires_at, member`

// Actor is the client as the audit log names it.
func (c Client) Actor() string { return "client:" + c.ID }

// Can reports whether the client was given a permission.
func (c Client) Can(permission string) bool { return slices.Contains(c.Permissions, permission) }

// ErrNoKey is a request without a key, or with one that is unknown or revoked.
var ErrNoKey = errors.New("blocksdk: no valid key")

// Authenticate says which client a key belongs to.
func (b *Block) Authenticate(ctx context.Context, key string) (Client, error) {
	if key == "" {
		return Client{}, ErrNoKey
	}
	hash := sha256.Sum256([]byte(key))
	rows, err := b.db.Query(ctx, `SELECT `+clientColumns+` FROM block_clients
		WHERE key_hash = $1 AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > now())`, hash[:])
	if err != nil {
		return Client{}, err
	}
	c, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Client])
	if errors.Is(err, pgx.ErrNoRows) {
		return Client{}, ErrNoKey
	}
	return c, err
}

// ID is an id that somebody sent, for a comparison with a uuid column: one that
// is no id equals nothing. A comparison as text would read the whole table.
func ID(s string) pgtype.UUID {
	var u pgtype.UUID
	if u.Scan(s) != nil || u.String() != strings.ToLower(s) {
		return pgtype.UUID{}
	}
	return u
}

// Within reports whether the client is inside its rate limit, and counts the
// request.
func (b *Block) Within(c Client) bool {
	b.mu.Lock()
	limiter, ok := b.limits[c.ID]
	if !ok {
		limiter = rate.NewLimiter(rate.Limit(float64(b.perMinute)/60), max(1, b.perMinute/6))
		b.limits[c.ID] = limiter // one for each key there is, so it needs no sweep
	}
	b.mu.Unlock()
	return limiter.Allow()
}

// For lets through a request whose key has the permission and is inside its
// rate limit. The key is a bearer token.
func (b *Block) For(permission string, next func(http.ResponseWriter, *http.Request, Client)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := b.who(r)
		switch {
		case errors.Is(err, errNotKnown):
			slog.WarnContext(r.Context(), "a member of the mediator was refused", "log_type", telemetry.LogTypeSecurity, "member", Member(r.Context()))
			Fail(w, http.StatusForbidden, "UNKNOWN_MEMBER", "this subsystem is not registered here")
		case errors.Is(err, ErrNoKey):
			if r.Header.Get("Authorization") != "" {
				slog.WarnContext(r.Context(), "a key was refused", "log_type", telemetry.LogTypeSecurity)
			}
			w.Header().Set("WWW-Authenticate", "Bearer")
			Fail(w, http.StatusUnauthorized, "UNAUTHORIZED", "a valid key is needed")
		case err != nil:
			Broken(w, r, err)
		case !b.Within(c):
			TooMany(w)
		case !c.Can(permission):
			Fail(w, http.StatusForbidden, "FORBIDDEN", "this key does not have the permission "+permission)
		default:
			next(w, r, c)
		}
	}
}

// TooMany answers a caller over its rate limit.
func TooMany(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "10")
	Fail(w, http.StatusTooManyRequests, "RATE_LIMITED", "too many requests; try again shortly")
}

// permissions are all that a key of this block can have.
func (b *Block) permissions() []string { return append(slices.Clone(b.opts.Permissions), PermWebhooks) }

// errInvalid is a request for a key that cannot be made; its text is for
// whoever asked.
type errInvalid string

func (e errInvalid) Error() string { return string(e) }

// AddKey makes a key for a system. The key is returned here and kept nowhere.
// actor is who made it, for the audit log.
func (b *Block) AddKey(ctx context.Context, actor, name string, permissions ...string) (Client, string, error) {
	key := newKey()
	c, err := b.addClient(ctx, newClient{actor: actor, name: name, permissions: permissions, key: key})
	return c, key, err
}

// newClient is a key to be made. owner and until are for an issued one; one
// with a member has no key.
type newClient struct {
	member       string
	actor, owner string
	until        *time.Time
	name         string
	permissions  []string
	key          string
}

// newKeyAnswer is the one answer that carries the key.
type newKeyAnswer struct {
	Client
	Key string `json:"key"`
}

func (b *Block) addClient(ctx context.Context, n newClient) (Client, error) {
	name, permissions := strings.TrimSpace(n.name), n.permissions
	if name == "" || len([]rune(name)) > 200 {
		return Client{}, errInvalid("a key needs a name of at most 200 characters")
	}
	if len(permissions) == 0 {
		return Client{}, errInvalid("a key needs at least one of: " + strings.Join(b.permissions(), ", "))
	}
	for _, p := range permissions {
		if !slices.Contains(b.permissions(), p) {
			return Client{}, errInvalid(fmt.Sprintf("no permission %q; there are: %s", p, strings.Join(b.permissions(), ", ")))
		}
	}
	var hash []byte
	if n.member == "" {
		sum := sha256.Sum256([]byte(n.key))
		hash = sum[:]
	}
	var c Client
	err := pgx.BeginFunc(ctx, b.db, func(tx pgx.Tx) error {
		if n.owner != "" {
			// One at a time for a person, so that two requests do not both find room.
			var has int
			if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, n.owner); err != nil {
				return err
			}
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM block_clients WHERE owner = $1 AND revoked_at IS NULL AND expires_at > now()`, n.owner).Scan(&has); err != nil {
				return err
			}
			if has >= issuedLimit {
				return ErrTooManyKeys
			}
		}
		rows, err := tx.Query(ctx, `INSERT INTO block_clients (name, key_hash, permissions, owner, expires_at, member) VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (member) WHERE member <> '' AND revoked_at IS NULL DO NOTHING RETURNING `+clientColumns, name, hash, permissions, n.owner, n.until, n.member)
		if err != nil {
			return err
		}
		if c, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Client]); errors.Is(err, pgx.ErrNoRows) {
			return errInvalid(n.member + " is registered already; revoke it first")
		} else if err != nil {
			return err
		}
		return Audit(ctx, tx, Entry{Actor: n.actor, Action: "key.add", Target: "client:" + c.ID, Detail: map[string]any{"permissions": permissions, "member": n.member}})
	})
	return c, err
}

// revokeClient reports whether there was such a key in use. An owner revokes
// only their own; without one, it is any key.
func (b *Block) revokeClient(ctx context.Context, actor, id, owner string) (bool, error) {
	found := false
	err := pgx.BeginFunc(ctx, b.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE block_clients SET revoked_at = now() WHERE id = $1 AND revoked_at IS NULL AND ($2 = '' OR owner = $2)`, ID(id), owner)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		found = true
		// Nothing more is sent to a system that may no longer ask.
		if _, err := tx.Exec(ctx, `DELETE FROM block_subscriptions WHERE client_id = $1`, ID(id)); err != nil {
			return err
		}
		return Audit(ctx, tx, Entry{Actor: actor, Action: "key.revoke", Target: "client:" + id})
	})
	return found, err
}

func (b *Block) clients(ctx context.Context) ([]Client, error) {
	rows, err := b.db.Query(ctx, `SELECT `+clientColumns+` FROM block_clients ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Client])
}

func newKey() string {
	raw := make([]byte, 32)
	_, _ = rand.Read(raw) // crypto/rand.Read never fails
	return "blk_" + base64.RawURLEncoding.EncodeToString(raw)
}

const usage = `usage:
  key add -name NAME -can PERMISSION[,PERMISSION]   prints the new key, once
  key add -name NAME -can PERMISSION[,PERMISSION] -member INSTANCE/CLASS/MEMBER/SUBSYSTEM
                                                    a system that comes through X-Road; it has no key
  key list
  key revoke ID`

// command is the operator's side: somebody with the block's environment.
func (b *Block) command(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	if len(args) < 2 || args[0] != "key" {
		return errors.New(usage)
	}
	switch args[1] {
	case "add":
		flags := flag.NewFlagSet("key add", flag.ContinueOnError)
		name := flags.String("name", "", "whose key it is")
		can := flags.String("can", "", "permissions, separated by commas")
		member := flags.String("member", "", "INSTANCE/CLASS/MEMBER/SUBSYSTEM of a system that comes through X-Road")
		given := flags.Bool("stdin", false, "take the key from standard input; only with ENVIRONMENT=test")
		if err := flags.Parse(args[2:]); err != nil {
			return err
		}
		if *member != "" {
			c, err := b.AddMember(ctx, "operator", *name, *member, strings.Split(*can, ",")...)
			if err == nil {
				_, err = fmt.Fprintf(out, "id   %s\n", c.ID)
			}
			return err
		}
		var key string
		if *given {
			// A key somebody chose can be guessed. GovStack's API tests come
			// with theirs written in them, and nothing else needs this.
			if os.Getenv("ENVIRONMENT") != "test" {
				return errors.New("a chosen key is for tests only")
			}
			raw, err := io.ReadAll(io.LimitReader(in, 1024))
			if err != nil {
				return err
			}
			key = strings.TrimSpace(string(raw))
		}
		permissions := strings.Split(*can, ",")
		if *given {
			c, err := b.addClient(ctx, newClient{actor: "operator", name: *name, permissions: permissions, key: key})
			if err == nil {
				_, err = fmt.Fprintf(out, "id   %s\n", c.ID)
			}
			return err
		}
		c, key, err := b.AddKey(ctx, "operator", *name, permissions...)
		if err == nil {
			_, err = fmt.Fprintf(out, "id   %s\nkey  %s\n", c.ID, key)
		}
		return err
	case "list":
		all, err := b.clients(ctx)
		if err != nil {
			return err
		}
		for _, c := range all {
			state := "active"
			if c.RevokedAt != nil {
				state = "revoked"
			}
			if _, err := fmt.Fprintf(out, "%s  %-7s  %s  %s\n", c.ID, state, strings.Join(c.Permissions, ","), strings.TrimSpace(c.Name+"  "+c.Member)); err != nil {
				return err
			}
		}
		return nil
	case "revoke":
		if len(args) != 3 {
			return errors.New(usage)
		}
		found, err := b.revokeClient(ctx, "operator", args[2], "")
		if err == nil && !found {
			err = errors.New("no such key in use")
		}
		return err
	}
	return errors.New(usage)
}

// ForTests reports whether plain HTTP will do. Unset means production.
func ForTests() bool {
	e := os.Getenv("ENVIRONMENT")
	return e == "test" || e == "development"
}
