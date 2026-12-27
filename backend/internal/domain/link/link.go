/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 * SPDX-License-Identifier: Apache-2.0
 */

// Package link is the direct line between two Nexus platforms: signed requests
// over TLS 1.3, and an outbox that outlasts the other side being off.
//
// Each platform has an Ed25519 key of its own and knows its peers' public keys,
// so nothing secret is shared. A request is signed for one peer, one path, one
// body and one moment; the answer is signed for that request. What is sent
// leaves the outbox only on such an answer, so a proxy's error page or a
// half-started peer cannot make a message disappear.
package link

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/config"
	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/security"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/nexus"
)

// The environment of a linked platform: all three, or none.
const (
	envName  = "LINK_NAME"  // what the peers call this platform
	envKey   = "LINK_KEY"   // its private key: openssl rand -base64 32
	envPeers = "LINK_PEERS" // {"ring":{"url":"https://…","keys":["…"],"services":["…"]}}
)

const (
	header       = "Nexus-Link"
	pathAsk      = "/api/v1/link/ask"
	pathMessages = "/api/v1/link/messages"

	// tolerance is how far two platforms' clocks may differ, and so how long a
	// question that somebody recorded could be asked again. A message could not:
	// its id is remembered.
	tolerance = 2 * time.Minute
	timeout   = 20 * time.Second
	maxAnswer = 4 << 20
)

var (
	peerName    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
	serviceName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,79}$`)
)

type peer struct {
	name string
	URL  string `json:"url"`
	// Keys are its public keys: two while it changes from one to the other.
	Keys []string `json:"keys"`
	// Services are what it may ask of this platform and send to it.
	Services []string `json:"services"`
	keys     []ed25519.PublicKey
}

type service struct {
	nexus.LinkService
	module string
}

// Link is this platform's end. Nil when it is not linked.
type Link struct {
	name     string
	key      ed25519.PrivateKey
	peers    map[string]*peer
	services map[string]service
	db       *pgxpool.Pool
	http     *http.Client
}

// FromEnv reads the settings; nil without them. modules are asked for their services.
func FromEnv(getenv func(string) string, db *pgxpool.Pool, modules []nexus.Module) (*Link, error) {
	name, key, peers := getenv(envName), getenv(envKey), getenv(envPeers)
	if name == "" && key == "" && peers == "" {
		return nil, nil
	}
	l := &Link{name: name, services: map[string]service{}, db: db, http: client()}
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(key))
	switch {
	case !peerName.MatchString(name):
		return nil, fmt.Errorf("%s must be lowercase letters, digits and '-'", envName)
	case err != nil || len(seed) != ed25519.SeedSize:
		return nil, fmt.Errorf("%s must be 32 bytes in base64: openssl rand -base64 32", envKey)
	case !security.EncryptionConfigured():
		return nil, fmt.Errorf("a linked platform needs %s: what waits to be sent is kept sealed", security.EncryptionKeyEnv)
	}
	l.key = ed25519.NewKeyFromSeed(seed)
	in := json.NewDecoder(strings.NewReader(peers))
	in.DisallowUnknownFields()
	if err := in.Decode(&l.peers); err != nil {
		return nil, fmt.Errorf("%s: %w", envPeers, err)
	}
	for name, p := range l.peers {
		if p == nil || !peerName.MatchString(name) || name == l.name {
			return nil, fmt.Errorf("%s: %q cannot be a peer", envPeers, name)
		}
		p.name = name
		u, err := url.Parse(p.URL)
		if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Scheme != "https" && (u.Scheme != "http" || config.IsProduction()) {
			return nil, fmt.Errorf("%s: %s: url must be https://HOST", envPeers, name)
		}
		p.URL = strings.TrimRight(p.URL, "/")
		for _, k := range p.Keys {
			raw, err := base64.StdEncoding.DecodeString(k)
			if err != nil || len(raw) != ed25519.PublicKeySize {
				return nil, fmt.Errorf("%s: %s: a key is not an Ed25519 public key in base64", envPeers, name)
			}
			p.keys = append(p.keys, raw)
		}
		if len(p.keys) == 0 {
			return nil, fmt.Errorf("%s: %s has no keys", envPeers, name)
		}
	}
	for _, m := range modules {
		server, ok := m.(nexus.LinkServer)
		if !ok {
			continue
		}
		for name, s := range server.LinkServices() {
			if _, taken := l.services[name]; taken || !serviceName.MatchString(name) {
				return nil, fmt.Errorf("link: %s cannot serve %q: the name is taken or not a name", m.ID(), name)
			}
			l.services[name] = service{s, m.ID()}
		}
	}
	return l, nil
}

// PublicKey is what the peers put in their LINK_PEERS.
func (l *Link) PublicKey() string {
	return base64.StdEncoding.EncodeToString(l.key.Public().(ed25519.PublicKey))
}

func client() *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS13}
	t.DialContext = (&net.Dialer{Timeout: 5 * time.Second}).DialContext
	t.MaxIdleConnsPerHost = 8
	return &http.Client{Transport: t, Timeout: timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// signed is what a signature covers. The first line keeps a signature made for
// one purpose from being taken for another; no field can hold a line break.
func signed(kind string, body []byte, fields ...string) []byte {
	sum := sha256.Sum256(body)
	return fmt.Appendf(nil, "nexus-link v1 %s\n%s\n%x", kind, strings.Join(fields, "\n"), sum)
}

func (l *Link) sign(message []byte) string {
	return base64.StdEncoding.EncodeToString(ed25519.Sign(l.key, message))
}

func (p *peer) signed(message []byte, signature string) bool {
	raw, err := base64.StdEncoding.DecodeString(signature)
	return err == nil && slices.ContainsFunc(p.keys, func(k ed25519.PublicKey) bool { return ed25519.Verify(k, message, raw) })
}

// call makes one signed request and returns the answer only if the peer signed
// it, for this request.
func (l *Link) call(ctx context.Context, p *peer, path string, body []byte) (int, []byte, error) {
	at, nonce := strconv.FormatInt(time.Now().Unix(), 10), rand.Text()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.URL+path, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(header, strings.Join([]string{l.name, p.name, at, nonce,
		l.sign(signed("request", body, l.name, p.name, at, nonce, path))}, " "))
	res, err := l.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))
	if err != nil {
		return 0, nil, err
	}
	if len(raw) > maxAnswer {
		return 0, nil, errors.New("the answer is too long")
	}
	if !p.signed(signed("answer", raw, p.name, l.name, nonce, strconv.Itoa(res.StatusCode)), res.Header.Get(header)) {
		return 0, nil, fmt.Errorf("status %d without the peer's signature", res.StatusCode)
	}
	return res.StatusCode, raw, nil
}

func (l *Link) peer(name, service string) (*peer, error) {
	p := l.peers[name]
	if p == nil {
		return nil, fmt.Errorf("link: no peer %q", name)
	}
	if !serviceName.MatchString(service) {
		return nil, fmt.Errorf("link: %q is not a service's name", service)
	}
	return p, nil
}

// Ask is nexus.Link's.
func (l *Link) Ask(ctx context.Context, to, service string, question, answer any) error {
	p, err := l.peer(to, service)
	if err != nil {
		return err
	}
	body, err := json.Marshal(question)
	if err != nil {
		return fmt.Errorf("link: %w", err)
	}
	status, raw, err := l.call(ctx, p, pathAsk+"/"+service, body)
	if err != nil {
		return fmt.Errorf("link: %s: %w", to, err)
	}
	if status != http.StatusOK {
		refusal := &nexus.LinkError{}
		if json.Unmarshal(raw, refusal) != nil || refusal.Code == "" {
			refusal.Code = "FAILED"
		}
		return refusal
	}
	if answer == nil {
		return nil
	}
	return json.Unmarshal(raw, answer)
}
