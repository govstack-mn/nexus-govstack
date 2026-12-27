/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 * SPDX-License-Identifier: Apache-2.0
 */

package link

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"

	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/async"
	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/httpx"
	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/security"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/nexus"
)

const (
	batchSize  = 100
	batchBytes = int(httpx.DefaultMaxBody) - 64<<10 // the envelopes take the rest
	maxMessage = batchBytes / 2

	// The longest a peer that is back waits to be noticed.
	maxAway = time.Minute
	// How often a message that the peer refuses is offered again, at most.
	maxRefused = 10 * time.Minute
	// keepInbox is how long a message is known as handled. It comes again only
	// when the answer was lost and this platform's sender was then off.
	keepInbox = 90 * 24 * time.Hour
)

var oldest = promauto.NewGaugeVec(prometheus.GaugeOpts{
	Name: "link_oldest_waiting_seconds",
	Help: "Age of the oldest message that a linked platform has not taken yet; 0 when none waits",
}, []string{"peer"})

// Send is nexus.Link's. The database function lets a workspace's transaction
// put a message in the outbox without being able to read it.
func (l *Link) Send(ctx context.Context, tx pgx.Tx, to, service string, message any) error {
	if _, err := l.peer(to, service); err != nil {
		return err
	}
	body, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("link: %w", err)
	}
	if len(body) > maxMessage {
		return fmt.Errorf("link: the message is %d bytes, over %d", len(body), maxMessage)
	}
	sealed, err := security.Seal(body)
	if err != nil {
		return fmt.Errorf("link: %w", err)
	}
	if _, err := tx.Exec(ctx, `SELECT registry.link_send($1, $2, $3)`, to, service, sealed); err != nil {
		return fmt.Errorf("link: %w", err)
	}
	return nil
}

// Start sends what waits, one loop for each peer, until ctx ends. jobs is the
// job pool: a loop holds a connection while a batch is on its way.
func (l *Link) Start(ctx context.Context, jobs *pgxpool.Pool) {
	if l == nil {
		return
	}
	slog.Info("linked to other platforms", "name", l.name, "public_key", l.PublicKey(), "peers", len(l.peers))
	ctx = nexus.WithoutWorkspace(ctx)
	for _, p := range l.peers {
		async.Go("link "+p.name, func() { l.run(ctx, jobs, p) })
	}
	async.Go("link inbox", func() {
		for {
			if _, err := l.db.Exec(ctx, `DELETE FROM platform.link_inbox WHERE at < now() - $1 * interval '1 second'`, keepInbox.Seconds()); err != nil && ctx.Err() == nil {
				slog.Warn("link: old messages were not forgotten", "error", err)
			}
			if !sleep(ctx, 6*time.Hour) {
				return
			}
		}
	})
}

func (l *Link) run(ctx context.Context, jobs *pgxpool.Pool, p *peer) {
	for away := time.Duration(0); ; {
		sent, err := l.deliver(ctx, jobs, p)
		wait := time.Second
		switch {
		case ctx.Err() != nil:
			return
		case err != nil:
			// Said once, not at every attempt of a night.
			if away == 0 {
				slog.Warn("link: a peer cannot be reached; its messages wait", "peer", p.name, "error", err)
			}
			away = min(max(2*away, 2*time.Second), maxAway)
			wait = away
		default:
			if away > 0 {
				slog.Info("link: a peer is back", "peer", p.name)
			}
			away = 0
			if sent {
				wait = 0
			}
		}
		if !sleep(ctx, wait) {
			return
		}
	}
}

// deliver sends one batch and reports whether the peer took any of it. Under
// the peer's lock only one replica sends to it, which keeps the order. A
// process that dies before the commit leaves the batch as it was: it is sent
// again, and the peer knows it.
func (l *Link) deliver(ctx context.Context, jobs *pgxpool.Pool, p *peer) (took bool, err error) {
	var due bool
	var age float64
	if err := l.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM platform.link_outbox WHERE peer = $1 AND next_at <= now()),
		coalesce((SELECT extract(epoch FROM now() - sent_at) FROM platform.link_outbox WHERE peer = $1 ORDER BY seq LIMIT 1), 0)::float8`,
		p.name).Scan(&due, &age); err != nil {
		return false, err
	}
	oldest.WithLabelValues(p.name).Set(age)
	if !due {
		return false, nil
	}
	err = pgx.BeginFunc(ctx, jobs, func(tx pgx.Tx) error {
		var mine bool
		if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(hashtextextended('nexus.link:' || $1, 0))
			FROM set_config('idle_in_transaction_session_timeout', $2, true)`, p.name, (2 * timeout).String()).Scan(&mine); err != nil || !mine {
			return err
		}
		batch, err := l.batch(ctx, tx, p)
		if err != nil || len(batch) == 0 {
			return err
		}
		body, err := json.Marshal(batch)
		if err != nil {
			return err
		}
		status, raw, err := l.call(ctx, p, pathMessages, body)
		if err != nil {
			return err
		}
		var res result
		if status != http.StatusOK || json.Unmarshal(raw, &res) != nil {
			return fmt.Errorf("the peer answered %d", status)
		}
		took = len(res.Done) > 0
		if _, err := tx.Exec(ctx, `DELETE FROM platform.link_outbox WHERE peer = $1 AND id = ANY ($2::uuid[])`, p.name, res.Done); err != nil {
			return err
		}
		for id, code := range res.Refused {
			slog.Warn("link: a peer refused a message; it is offered again", "peer", p.name, "id", id, "code", code)
			if _, err := tx.Exec(ctx, `UPDATE platform.link_outbox SET attempts = attempts + 1, last_error = $3,
					next_at = now() + least(power(2, least(attempts, 20)) * 5, $4) * interval '1 second'
				WHERE peer = $1 AND id = $2::uuid`, p.name, id, code, maxRefused.Seconds()); err != nil {
				return err
			}
		}
		return nil
	})
	return took && err == nil, err
}

// batch is the oldest messages that are due and fit in one request.
func (l *Link) batch(ctx context.Context, tx pgx.Tx, p *peer) ([]nexus.LinkMessage, error) {
	rows, err := tx.Query(ctx, `SELECT id::text, service, sent_at, body FROM platform.link_outbox
		WHERE peer = $1 AND next_at <= now() ORDER BY seq LIMIT $2`, p.name, batchSize)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var batch []nexus.LinkMessage
	for size := 0; rows.Next(); {
		var m nexus.LinkMessage
		var sealed []byte
		if err := rows.Scan(&m.ID, &m.Service, &m.SentAt, &sealed); err != nil {
			return nil, err
		}
		if m.Body, err = security.Open(sealed); err != nil {
			return nil, errors.Join(errors.New("a waiting message cannot be opened: is "+security.PreviousEncryptionKeyEnv+" set?"), err)
		}
		if size += len(m.Body); size > batchBytes {
			break
		}
		batch = append(batch, m)
	}
	return batch, rows.Err()
}

func sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}
