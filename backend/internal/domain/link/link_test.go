/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 * SPDX-License-Identifier: Apache-2.0
 */

package link

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/security"
	"github.com/govstack-mn/nexus-govstack/backend/internal/testutil"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/nexus"
)

// module is a nexus.Module with services and nothing else.
type module struct {
	nexus.Module
	services map[string]nexus.LinkService
}

func (module) ID() string                                   { return "io.example.link-test" }
func (m module) LinkServices() map[string]nexus.LinkService { return m.services }

// platform is one end: its Link, and a server that can be switched off.
type platform struct {
	*Link
	server *httptest.Server
	off    atomic.Bool
	// lost makes the server do the work and lose the answer.
	lost atomic.Bool
}

func key(t *testing.T) string {
	t.Helper()
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	return base64.StdEncoding.EncodeToString(raw)
}

// pair links two platforms, a and b, over TLS. They share the test database,
// where the peers' names keep their rows apart.
func pair(t *testing.T, allowed []string, services map[string]nexus.LinkService) (a, b *platform, db *pgxpool.Pool) {
	t.Helper()
	t.Setenv(security.EncryptionKeyEnv, strings.Repeat("ab", 32))
	security.ResetEncryptionKeyForTest()
	t.Cleanup(security.ResetEncryptionKeyForTest)
	db = testutil.AppPool(t)
	run := strings.ToLower(rand.Text()[:8])
	names := []string{"a-" + run, "b-" + run}
	ends := []*platform{{}, {}}
	for _, p := range ends {
		p.server = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if p.off.Load() {
				http.Error(w, "maintenance", http.StatusOK) // as a careless proxy would
				return
			}
			router := chi.NewRouter()
			p.Routes(router)
			if p.lost.Load() {
				router.ServeHTTP(httptest.NewRecorder(), r)
				http.Error(w, "gateway timeout", http.StatusGatewayTimeout)
				return
			}
			router.ServeHTTP(w, r)
		}))
		p.server.StartTLS()
		t.Cleanup(p.server.Close)
	}
	keys := []string{key(t), key(t)}
	public := func(i int) string {
		l, err := FromEnv(env(names[i], keys[i], "{}"), nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		return l.PublicKey()
	}
	for i, p := range ends {
		other := 1 - i
		peers, _ := json.Marshal(map[string]any{names[other]: map[string]any{
			"url": ends[other].server.URL, "keys": []string{public(other)}, "services": allowed}})
		l, err := FromEnv(env(names[i], keys[i], string(peers)), db, []nexus.Module{module{services: services}})
		if err != nil {
			t.Fatal(err)
		}
		l.http.Transport.(*http.Transport).TLSClientConfig.RootCAs = ends[other].server.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs
		p.Link = l
	}
	return ends[0], ends[1], db
}

func env(name, key, peers string) func(string) string {
	return func(v string) string { return map[string]string{envName: name, envKey: key, envPeers: peers}[v] }
}

func (p *platform) only() *peer {
	for _, other := range p.peers {
		return other
	}
	return nil
}

func send(t *testing.T, db *pgxpool.Pool, from, to *platform, service string, n int) {
	t.Helper()
	// As a module does it: in a workspace's transaction.
	ctx := nexus.WithWorkspaceID(t.Context(), "00000000-0000-0000-0000-000000000000")
	if err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error { return from.Send(ctx, tx, to.name, service, n) }); err != nil {
		t.Fatal(err)
	}
}

func (p *platform) waiting(t *testing.T) (n int) {
	t.Helper()
	if err := p.db.QueryRow(nexus.WithoutWorkspace(t.Context()), `SELECT count(*) FROM platform.link_outbox WHERE peer = $1`, p.only().name).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// inbox is a service that remembers what it was given.
type inbox struct {
	mu   sync.Mutex
	got  []string
	fail map[string]int // how often to fail on a body
}

func (i *inbox) service() nexus.LinkService {
	return nexus.LinkService{Receive: func(_ context.Context, _ pgx.Tx, m nexus.LinkMessage) error {
		i.mu.Lock()
		defer i.mu.Unlock()
		if i.fail[string(m.Body)] > 0 {
			i.fail[string(m.Body)]--
			panic("not now")
		}
		i.got = append(i.got, string(m.Body))
		return nil
	}}
}

func (i *inbox) is(t *testing.T, want ...string) {
	t.Helper()
	i.mu.Lock()
	defer i.mu.Unlock()
	if !slices.Equal(i.got, want) {
		t.Fatalf("handled %v, want %v", i.got, want)
	}
}

func TestMessagesOutlastAPeerThatIsOff(t *testing.T) {
	in := &inbox{}
	a, b, db := pair(t, []string{"notes"}, map[string]nexus.LinkService{"notes": in.service()})
	b.off.Store(true)
	for n := range 3 {
		send(t, db, a, b, "notes", n)
	}
	// Its proxy answers 200 with a page of its own: that is not the peer.
	if took, err := a.deliver(t.Context(), db, a.only()); err == nil || took {
		t.Fatalf("took %v, err %v; want an error", took, err)
	}
	if n := a.waiting(t); n != 3 {
		t.Fatalf("%d wait, want 3", n)
	}
	b.off.Store(false)

	// The work is done and the answer lost: sent again, and not done twice.
	b.lost.Store(true)
	if _, err := a.deliver(t.Context(), db, a.only()); err == nil {
		t.Fatal("a lost answer was believed")
	}
	b.lost.Store(false)
	in.is(t, "0", "1", "2")
	if took, err := a.deliver(t.Context(), db, a.only()); err != nil || !took {
		t.Fatalf("took %v, err %v", took, err)
	}
	in.is(t, "0", "1", "2")
	if n := a.waiting(t); n != 0 {
		t.Fatalf("%d still wait", n)
	}
}

func TestARolledBackMessageIsNotSent(t *testing.T) {
	a, b, db := pair(t, nil, nil)
	_ = pgx.BeginFunc(t.Context(), db, func(tx pgx.Tx) error {
		if err := a.Send(t.Context(), tx, b.name, "notes", 1); err != nil {
			t.Fatal(err)
		}
		return errors.New("changed its mind")
	})
	if n := a.waiting(t); n != 0 {
		t.Fatalf("%d wait", n)
	}
}

func TestAFailedMessageComesAgainAndHoldsUpNoOther(t *testing.T) {
	in := &inbox{fail: map[string]int{"0": 1}}
	a, b, db := pair(t, []string{"notes", "nothing"}, map[string]nexus.LinkService{"notes": in.service()})
	send(t, db, a, b, "notes", 0)
	send(t, db, a, b, "nothing", 7)
	send(t, db, a, b, "notes", 1)
	if _, err := a.deliver(t.Context(), db, a.only()); err != nil {
		t.Fatal(err)
	}
	in.is(t, "1")
	var why string
	if err := db.QueryRow(t.Context(), `SELECT string_agg(last_error, ' ' ORDER BY seq) FROM platform.link_outbox WHERE peer = $1`, b.name).Scan(&why); err != nil || why != "FAILED NO_SERVICE" {
		t.Fatalf("why %q, err %v", why, err)
	}
	if _, err := db.Exec(t.Context(), `UPDATE platform.link_outbox SET next_at = now() WHERE peer = $1`, b.name); err != nil {
		t.Fatal(err)
	}
	if _, err := a.deliver(t.Context(), db, a.only()); err != nil {
		t.Fatal(err)
	}
	in.is(t, "1", "0")
	if n := a.waiting(t); n != 1 {
		t.Fatalf("%d wait, want the one nobody serves", n)
	}
}

func TestTwoReplicasSendInOrderAndOnce(t *testing.T) {
	in := &inbox{}
	a, b, db := pair(t, []string{"notes"}, map[string]nexus.LinkService{"notes": in.service()})
	var want []string
	for n := range 2*batchSize + 5 {
		send(t, db, a, b, "notes", n)
		want = append(want, fmt.Sprint(n))
	}
	ctx, stop := context.WithCancel(t.Context())
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() { a.run(ctx, db, a.only()) })
	}
	for until := time.Now().Add(20 * time.Second); a.waiting(t) > 0 && time.Now().Before(until); {
		time.Sleep(20 * time.Millisecond)
	}
	stop()
	wg.Wait()
	in.is(t, want...)
}

func TestAsk(t *testing.T) {
	a, b, _ := pair(t, []string{"double", "refuse", "break"}, map[string]nexus.LinkService{
		"double": {Answer: func(_ context.Context, m nexus.LinkMessage) (any, error) {
			var n int
			return map[string]any{"from": m.Peer, "n": 2 * n}, errors.Join(json.Unmarshal(m.Body, &n))
		}},
		"refuse": {Answer: func(context.Context, nexus.LinkMessage) (any, error) {
			return nil, &nexus.LinkError{Code: "NO_SUCH_PERSON"}
		}},
		"break":  {Answer: func(context.Context, nexus.LinkMessage) (any, error) { return nil, errors.New("password=1") }},
		"secret": {Answer: func(context.Context, nexus.LinkMessage) (any, error) { return 1, nil }},
	})
	var got struct{ From string }
	if err := a.Ask(t.Context(), b.name, "double", 21, &got); err != nil || got.From != a.name {
		t.Fatalf("%+v, %v", got, err)
	}
	for service, code := range map[string]string{"refuse": "NO_SUCH_PERSON", "break": "FAILED", "secret": "NOT_ALLOWED"} {
		var refusal *nexus.LinkError
		if err := a.Ask(t.Context(), b.name, service, 1, nil); !errors.As(err, &refusal) || refusal.Code != code || strings.Contains(err.Error(), "password") {
			t.Errorf("%s: %v, want %s", service, err, code)
		}
	}
	b.off.Store(true)
	if err := a.Ask(t.Context(), b.name, "double", 21, nil); err == nil {
		t.Error("an answer that is not the peer's was believed")
	}
}

// What an outsider, or a peer, can do with a request that was signed for something else.
func TestOnlyWhatWasSigned(t *testing.T) {
	a, b, _ := pair(t, []string{"notes"}, map[string]nexus.LinkService{"notes": {Answer: func(context.Context, nexus.LinkMessage) (any, error) { return 1, nil }}})
	now := time.Now().Unix()
	request := func(from *Link, to string, at int64, path, body string) (string, string, string) {
		stamp := fmt.Sprint(at)
		return strings.Join([]string{from.name, to, stamp, "n", from.sign(signed("request", []byte(body), from.name, to, stamp, "n", path))}, " "), path, body
	}
	stranger, err := FromEnv(env(a.name, key(t), "{}"), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		want   int
		change func(h, path, body string) (string, string, string)
	}{
		"as signed":    {200, func(h, p, b string) (string, string, string) { return h, p, b }},
		"no signature": {401, func(_, p, b string) (string, string, string) { return "", p, b }},
		"another body": {401, func(h, p, _ string) (string, string, string) { return h, p, "2" }},
		"another path": {401, func(h, _, b string) (string, string, string) { return h, pathMessages, b }},
		"another key": {401, func(string, string, string) (string, string, string) {
			return request(stranger, b.name, now, pathAsk+"/notes", "1")
		}},
		"an old one": {401, func(string, string, string) (string, string, string) {
			return request(a.Link, b.name, now-300, pathAsk+"/notes", "1")
		}},
		"from tomorrow": {401, func(string, string, string) (string, string, string) {
			return request(a.Link, b.name, now+300, pathAsk+"/notes", "1")
		}},
		"for another": {401, func(string, string, string) (string, string, string) {
			return request(a.Link, "c", now, pathAsk+"/notes", "1")
		}},
		"from itself": {401, func(string, string, string) (string, string, string) {
			return request(b.Link, b.name, now, pathAsk+"/notes", "1")
		}},
	} {
		h, path, body := c.change(request(a.Link, b.name, now, pathAsk+"/notes", "1"))
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, b.server.URL+path, strings.NewReader(body))
		req.Header.Set(header, h)
		res, err := b.server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if res.StatusCode != c.want {
			t.Errorf("%s: %d %s, want %d", name, res.StatusCode, raw, c.want)
		}
	}
}

func TestAKeyCanBeChanged(t *testing.T) {
	a, b, _ := pair(t, []string{"notes"}, map[string]nexus.LinkService{"notes": {Answer: func(context.Context, nexus.LinkMessage) (any, error) { return 1, nil }}})
	next, err := FromEnv(env(a.name, key(t), "{}"), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	a.key = next.key
	if err := a.Ask(t.Context(), b.name, "notes", 1, nil); err == nil {
		t.Fatal("an unknown key was believed")
	}
	b.only().keys = append(b.only().keys, next.key.Public().(ed25519.PublicKey))
	if err := a.Ask(t.Context(), b.name, "notes", 1, nil); err != nil {
		t.Fatal(err)
	}
}

func TestSettings(t *testing.T) {
	t.Setenv(security.EncryptionKeyEnv, strings.Repeat("ab", 32))
	security.ResetEncryptionKeyForTest()
	t.Cleanup(security.ResetEncryptionKeyForTest)
	if l, err := FromEnv(env("", "", ""), nil, nil); l != nil || err != nil {
		t.Fatalf("%v, %v; want no link", l, err)
	}
	good := key(t)
	for name, e := range map[string]func(string) string{
		"no key":       env("a", "", "{}"),
		"short key":    env("a", "YWJj", "{}"),
		"bad name":     env("A b", good, "{}"),
		"no peers":     env("a", good, ""),
		"itself":       env("a", good, `{"a":{"url":"https://a","keys":["`+good+`"]}}`),
		"no peer keys": env("a", good, `{"b":{"url":"https://b"}}`),
		"a typo":       env("a", good, `{"b":{"url":"https://b","keys":["`+good+`"],"service":["x"]}}`),
		"no https":     env("a", good, `{"b":{"url":"ftp://b","keys":["`+good+`"]}}`),
	} {
		if _, err := FromEnv(e, nil, nil); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
