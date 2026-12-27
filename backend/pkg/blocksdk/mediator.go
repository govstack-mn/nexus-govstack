/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 * SPDX-License-Identifier: Apache-2.0
 */

package blocksdk

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/netguard"
	"github.com/jackc/pgx/v5"
)

// The environment of a block that exchanges data with other organizations
// through the Information Mediator, which is an X-Road security server.
const (
	// EnvMediatorPeer is the security server's own TLS certificate, and
	// EnvMediatorCert and EnvMediatorKey the block's. Each knows the other by
	// its certificate, in both directions. All three are set, or none.
	EnvMediatorPeer = "MEDIATOR_PEER_FILE"
	EnvMediatorCert = "MEDIATOR_CERT_FILE"
	EnvMediatorKey  = "MEDIATOR_KEY_FILE"
	// EnvMediatorPort is where the block answers the security server, and nobody else.
	EnvMediatorPort = "MEDIATOR_PORT"
	// EnvMediatorURL is where the block calls it, to ask other organizations.
	EnvMediatorURL = "MEDIATOR_URL"
)

const (
	headerRoadClient = "X-Road-Client"
	headerRoadID     = "X-Road-Id"
	// headerMediator is GovStack's name for the same thing as X-Road-Client.
	headerMediator = "Information-Mediator-Client"
)

// mediator is the security server beside this block.
type mediator struct {
	port, host string // "" when the block does not answer it, or does not call it
	peer       *x509.Certificate
	own        tls.Certificate
}

func mediatorFromEnv() (*mediator, error) {
	peer, cert, key := os.Getenv(EnvMediatorPeer), os.Getenv(EnvMediatorCert), os.Getenv(EnvMediatorKey)
	m := mediator{port: os.Getenv(EnvMediatorPort)}
	address := os.Getenv(EnvMediatorURL)
	if peer == "" && cert == "" && key == "" && m.port == "" && address == "" {
		return nil, nil
	}
	if peer == "" || cert == "" || key == "" || m.port == "" && address == "" {
		return nil, fmt.Errorf("blocksdk: %s, %s and %s are set together, with %s, %s or both", EnvMediatorPeer, EnvMediatorCert, EnvMediatorKey, EnvMediatorPort, EnvMediatorURL)
	}
	if address != "" {
		u, err := url.Parse(address)
		if err != nil || u.Scheme != "https" || u.Host == "" || strings.Trim(u.Path, "/") != "" {
			return nil, fmt.Errorf("blocksdk: %s is https://HOST:PORT", EnvMediatorURL)
		}
		m.host = u.Host
	}
	raw, err := os.ReadFile(peer) // #nosec G304,G703 -- the operator's own setting
	if err != nil {
		return nil, fmt.Errorf("blocksdk: %s: %w", EnvMediatorPeer, err)
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, fmt.Errorf("blocksdk: %s has no PEM certificate", EnvMediatorPeer)
	}
	if m.peer, err = x509.ParseCertificate(block.Bytes); err != nil {
		return nil, fmt.Errorf("blocksdk: %s: %w", EnvMediatorPeer, err)
	}
	if m.own, err = tls.LoadX509KeyPair(cert, key); err != nil {
		return nil, fmt.Errorf("blocksdk: %s: %w", EnvMediatorCert, err)
	}
	return &m, nil
}

// tlsForPeer lets in the security server alone. Its certificate is compared,
// not its issuer: it signs its own.
func (m *mediator) tlsForPeer() *tls.Config {
	c := tls13()
	c.Certificates = []tls.Certificate{m.own}
	c.ClientAuth = tls.RequireAnyClientCert
	c.VerifyConnection = func(s tls.ConnectionState) error {
		if len(s.PeerCertificates) == 0 || !bytes.Equal(s.PeerCertificates[0].Raw, m.peer.Raw) {
			return errors.New("blocksdk: not the security server's certificate")
		}
		return nil
	}
	return c
}

// transport goes to the security server with the block's certificate, and
// everywhere else as before: no other address is shown it.
func (m *mediator) transport(rest http.RoundTripper) http.RoundTripper {
	special := netguard.Transport()
	trusted := x509.NewCertPool()
	trusted.AddCert(m.peer)
	special.TLSClientConfig = tls13()
	special.TLSClientConfig.RootCAs = trusted
	special.TLSClientConfig.Certificates = []tls.Certificate{m.own}
	return toMediator{host: m.host, special: special, rest: rest}
}

type toMediator struct {
	host          string
	special, rest http.RoundTripper
}

func (t toMediator) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme == "https" && strings.EqualFold(r.URL.Host, t.host) {
		return t.special.RoundTrip(r)
	}
	return t.rest.RoundTrip(r)
}

type memberKey struct{}

// Member is the subsystem that a request comes from, as the security server
// vouches for it; "" for a request that came any other way.
func Member(ctx context.Context) string {
	m, _ := ctx.Value(memberKey{}).(string)
	return m
}

// FromMediator is the block as the security server sees it. Who asks is what
// X-Road proved by the organization's certificate. A key or another name that
// came along was written by the asker, and counts for nothing.
func (b *Block) FromMediator() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		member, err := memberOf(r.Header.Get(headerRoadClient))
		if err != nil {
			Fail(w, http.StatusBadRequest, "INVALID", headerRoadClient+" is INSTANCE/CLASS/MEMBER/SUBSYSTEM")
			return
		}
		r = r.WithContext(context.WithValue(r.Context(), memberKey{}, member))
		r.Header.Del("Authorization")
		r.Header.Set(headerMediator, member)
		// The same id is in the logs of both security servers.
		if id := r.Header.Get(headerRoadID); id != "" && len(id) <= 100 {
			r.Header.Set("X-Request-Id", id)
		}
		b.Router.ServeHTTP(w, r)
	})
}

// memberOf reads INSTANCE/CLASS/MEMBER/SUBSYSTEM, each part percent-encoded.
func memberOf(raw string) (string, error) {
	parts := strings.Split(raw, "/")
	if len(parts) != 4 || len(raw) > 500 {
		return "", errInvalid("a member is INSTANCE/CLASS/MEMBER/SUBSYSTEM")
	}
	for n, p := range parts {
		plain, err := url.PathUnescape(p)
		if err != nil || plain == "" || !utf8.ValidString(plain) || strings.Contains(plain, "/") || strings.ContainsFunc(plain, unicode.IsControl) {
			return "", errInvalid("a member is INSTANCE/CLASS/MEMBER/SUBSYSTEM")
		}
		parts[n] = plain
	}
	return strings.Join(parts, "/"), nil
}

// who says which client a request is from: by the security server's word for
// what came through it, by a key for everything else.
func (b *Block) who(r *http.Request) (Client, error) {
	member := Member(r.Context())
	if member == "" {
		key, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		return b.Authenticate(r.Context(), key)
	}
	rows, err := b.db.Query(r.Context(), `SELECT `+clientColumns+` FROM block_clients WHERE member = $1 AND revoked_at IS NULL`, member)
	if err != nil {
		return Client{}, err
	}
	c, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Client])
	if errors.Is(err, pgx.ErrNoRows) {
		return Client{}, errNotKnown
	}
	return c, err
}

// errNotKnown is a member that nobody registered here. X-Road let it through,
// so it has a right there that was not given here.
var errNotKnown = errors.New("blocksdk: no such member")

// AddMember registers a subsystem of another organization. It gets no key:
// the security server says who it is.
func (b *Block) AddMember(ctx context.Context, actor, name, member string, permissions ...string) (Client, error) {
	plain, err := memberOf(member)
	if err != nil {
		return Client{}, err
	}
	return b.addClient(ctx, newClient{actor: actor, name: name, permissions: permissions, member: plain})
}
