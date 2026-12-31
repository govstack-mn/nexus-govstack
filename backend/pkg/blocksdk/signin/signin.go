/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 * SPDX-License-Identifier: Apache-2.0
 */

// Package signin lets people sign in with OpenID Connect on a page that a block
// has for everybody. The browser gets a cookie and none of the tokens; of the
// person the block takes what it asks for and nothing else. The block has the
// tables logins (state, secret, expires_at) and sessions (id, claims,
// expires_at), and calls Sweep now and then.
package signin

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blockapi"
	"github.com/jackc/pgx/v5"
)

const (
	sessionLife = 2 * time.Hour
	signinLife  = 15 * time.Minute
)

// Site is a page and where its people sign in.
type Site struct {
	blockapi.API
	Address string // of the block, https
	Home    string // the page's path: /book. Its /callback is where people come back
	Name    string // of its cookies
	// Header is on every request of the page that changes something. Another
	// site cannot send it, so it cannot use the cookie.
	Header string
	Scope  string
	Claims []string       // asked for at the userinfo endpoint
	Places *regexp.Regexp // of the page that somebody may come back to

	Issuer, ClientID, ClientSecret string

	paces paces
}

type (
	request = blockapi.Request
	handler = blockapi.Handler
	problem = blockapi.Problem
)

func secret() string { return rand.Text() + rand.Text() }

// Hashed is how the database knows a secret.
func Hashed(s string) []byte { h := sha256.Sum256([]byte(s)); return h[:] }

// Sweep forgets sign-ins and sessions that are over.
func (g *Site) Sweep(ctx context.Context) error {
	_, err := g.DB().Exec(ctx, `WITH l AS (DELETE FROM logins WHERE expires_at < now()) DELETE FROM sessions WHERE expires_at < now()`)
	return err
}

func badGateway(message string) error {
	return problem{Status: http.StatusBadGateway, Code: "SIGN_IN", Message: message}
}

func (g *Site) cookie(name, value string, life time.Duration) *http.Cookie {
	c := &http.Cookie{Name: g.cookieName(name), Value: value, Path: "/", MaxAge: int(life / time.Second), HttpOnly: true, Secure: g.overTLS(), SameSite: http.SameSiteLaxMode}
	if value == "" {
		c.MaxAge = -1
	}
	return c
}

func (g *Site) overTLS() bool { return strings.HasPrefix(g.Address, "https:") }

func (g *Site) cookieName(name string) string {
	if g.overTLS() {
		return "__Host-" + g.Name + "-" + name // no other site under the same domain can set it
	}
	return g.Name + "-" + name
}

func (g *Site) callback() string { return g.Address + g.Home + "/callback" }

// provider is what the sign-in provider says of itself.
type provider struct {
	Issuer        string `json:"issuer"`
	Authorization string `json:"authorization_endpoint"`
	Token         string `json:"token_endpoint"`
	UserInfo      string `json:"userinfo_endpoint"`
	Keys          string `json:"jwks_uri"`
	End           string `json:"end_session_endpoint"`
}

func (g *Site) provider(ctx context.Context) (*provider, error) {
	if g.Issuer == "" {
		return nil, blockapi.Conflict("NO_SIGN_IN", "nobody has set up the sign-in yet")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.Issuer+"/.well-known/openid-configuration", nil)
	if err != nil {
		return nil, err
	}
	body, _, err := g.ask(req)
	if err != nil {
		return nil, err
	}
	p := &provider{}
	if err := json.Unmarshal(body, p); err != nil || p.Issuer != g.Issuer {
		return nil, badGateway("the sign-in provider does not say that it is " + g.Issuer)
	}
	for _, u := range []string{p.Authorization, p.Token, p.UserInfo, p.Keys} {
		if !WebAddress(u) {
			return nil, badGateway("the sign-in provider has an address that is not https")
		}
	}
	return p, nil
}

func (g *Site) ask(req *http.Request) (body []byte, kind string, err error) {
	res, err := g.HTTP().Do(req)
	if err != nil {
		return nil, "", badGateway("the sign-in provider does not answer")
	}
	defer func() { _ = res.Body.Close() }()
	body, err = io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil || res.StatusCode != http.StatusOK {
		return nil, "", badGateway(fmt.Sprintf("the sign-in provider answered %d", res.StatusCode))
	}
	kind, _, _ = mime.ParseMediaType(res.Header.Get("Content-Type"))
	return body, kind, nil
}

// signin is what is remembered while somebody is away signing in.
type signin struct {
	Nonce    string `json:"nonce"`
	Verifier string `json:"verifier"`
	To       string `json:"to"`
}

// Start sends somebody away to sign in.
func (g *Site) Start(r request) (any, error) {
	p, err := g.provider(r.Context())
	if err != nil {
		return nil, err
	}
	state := secret()
	in := signin{Nonce: secret(), Verifier: secret()}
	if to := r.URL.Query().Get("to"); g.Places.MatchString(to) {
		in.To = to
	}
	if _, err := g.DB().Exec(r.Context(), `INSERT INTO logins (state, secret, expires_at) VALUES ($1, $2, $3)`, Hashed(state), g.Seal(blockapi.Encode(in), "signin"), time.Now().Add(signinLife)); err != nil {
		return nil, err
	}
	at, err := url.Parse(p.Authorization)
	if err != nil {
		return nil, err
	}
	asked := map[string]any{}
	for _, name := range g.Claims {
		asked[name] = nil
	}
	q := at.Query()
	for name, v := range map[string]string{"response_type": "code", "client_id": g.ClientID, "redirect_uri": g.callback(), "scope": g.Scope, "state": state, "nonce": in.Nonce,
		"code_challenge": base64.RawURLEncoding.EncodeToString(Hashed(in.Verifier)), "code_challenge_method": "S256", "claims": string(blockapi.Encode(map[string]any{"userinfo": asked})), "ui_locales": Lang(r)} {
		q.Set(name, v)
	}
	at.RawQuery = q.Encode()
	// The browser that comes back has to be the one that left.
	http.SetCookie(r.W, g.cookie("signin", state, signinLife))
	http.Redirect(r.W, r.Request, at.String(), http.StatusSeeOther)
	return blockapi.Sent{}, nil
}

// Lang is the language of the page that asks.
func Lang(r request) string {
	if r.URL.Query().Get("lang") == "en" || r.Header.Get("X-Lang") == "en" {
		return "en"
	}
	return "mn"
}

// Finish is where they come back.
func (g *Site) Finish(r request) (any, error) {
	q := r.URL.Query()
	back := func(to string) (any, error) {
		http.SetCookie(r.W, g.cookie("signin", "", 0))
		http.Redirect(r.W, r.Request, g.Address+g.Home+to, http.StatusSeeOther)
		return blockapi.Sent{}, nil
	}
	c, err := r.Cookie(g.cookieName("signin"))
	if err != nil || q.Get("state") == "" || subtle.ConstantTimeCompare([]byte(c.Value), []byte(q.Get("state"))) != 1 {
		return back("?signin=again")
	}
	var sealed []byte
	err = g.DB().QueryRow(r.Context(), `DELETE FROM logins WHERE state = $1 AND expires_at > now() RETURNING secret`, Hashed(q.Get("state"))).Scan(&sealed)
	if errors.Is(err, pgx.ErrNoRows) {
		return back("?signin=again")
	}
	if err != nil {
		return nil, err
	}
	var in signin
	if err := g.Unseal(sealed, "signin", &in); err != nil {
		return nil, err
	}
	if q.Get("error") != "" || q.Get("code") == "" {
		return back("?signin=refused")
	}
	p, err := g.provider(r.Context())
	if err != nil {
		return nil, err
	}
	if iss := q.Get("iss"); iss != "" && iss != p.Issuer {
		return back("?signin=again")
	}
	who, err := g.redeem(r.Context(), p, q.Get("code"), in)
	var refused problem
	if errors.As(err, &refused) {
		slog.WarnContext(r.Context(), "a sign-in failed", "why", refused.Message)
		return back("?signin=failed")
	}
	if err != nil {
		return nil, err
	}
	id := secret()
	if _, err := g.DB().Exec(r.Context(), `INSERT INTO sessions (id, claims, expires_at) VALUES ($1, $2, $3)`, Hashed(id), g.Seal(blockapi.Encode(who), "session"), time.Now().Add(sessionLife)); err != nil {
		return nil, err
	}
	http.SetCookie(r.W, g.cookie("session", id, sessionLife))
	return back("#/" + in.To)
}

// Person has signed in.
type Person struct {
	Subject string `json:"sub"`
	Name    string `json:"name"`
	Email   string `json:"email"`
	Given   string `json:"given_name,omitempty"`
	Family  string `json:"family_name,omitempty"`
	Born    string `json:"birthdate,omitempty"`
	Token   string `json:"token"` // the ID token, which signing out shows to the provider
}

var signatures = []jose.SignatureAlgorithm{jose.RS256, jose.PS256, jose.ES256}

// redeem exchanges the code for who signed in.
func (g *Site) redeem(ctx context.Context, p *provider, code string, in signin) (who Person, err error) {
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {g.callback()}, "code_verifier": {in.Verifier}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.Token, strings.NewReader(form.Encode()))
	if err != nil {
		return who, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(url.QueryEscape(g.ClientID), url.QueryEscape(g.ClientSecret))
	body, _, err := g.ask(req)
	if err != nil {
		return who, err
	}
	var tokens struct {
		ID     string `json:"id_token"`
		Access string `json:"access_token"`
	}
	if json.Unmarshal(body, &tokens) != nil || tokens.ID == "" || tokens.Access == "" {
		return who, badGateway("the sign-in provider gave no tokens")
	}

	if req, err = http.NewRequestWithContext(ctx, http.MethodGet, p.Keys, nil); err != nil {
		return who, err
	}
	if body, _, err = g.ask(req); err != nil {
		return who, err
	}
	var keys jose.JSONWebKeySet
	if err := json.Unmarshal(body, &keys); err != nil {
		return who, badGateway("the sign-in provider's keys cannot be read")
	}
	var standard jwt.Claims
	var own struct {
		Nonce string `json:"nonce"`
	}
	token, err := jwt.ParseSigned(tokens.ID, signatures)
	if err != nil || token.Claims(keys, &standard, &own) != nil {
		return who, badGateway("the ID token is not signed by the provider")
	}
	if standard.Expiry == nil || standard.Subject == "" || own.Nonce != in.Nonce ||
		standard.Validate(jwt.Expected{Issuer: p.Issuer, AnyAudience: jwt.Audience{g.ClientID}}) != nil {
		return who, badGateway("the ID token is not for this sign-in")
	}

	if req, err = http.NewRequestWithContext(ctx, http.MethodGet, p.UserInfo, nil); err != nil {
		return who, err
	}
	req.Header.Set("Authorization", "Bearer "+tokens.Access)
	body, kind, err := g.ask(req)
	if err != nil {
		return who, err
	}
	if kind == "application/jwt" {
		token, err := jwt.ParseSigned(strings.TrimSpace(string(body)), signatures)
		if err != nil || token.Claims(keys, &who) != nil {
			return who, badGateway("the person's data is not signed by the provider")
		}
	} else if err := json.Unmarshal(body, &who); err != nil {
		return who, badGateway("the person's data cannot be read")
	}
	if who.Subject != standard.Subject {
		return who, badGateway("the person's data is somebody else's")
	}
	who.Token = tokens.ID
	return who, nil
}

// Session is who is signed in, nil when nobody is.
func (g *Site) Session(r *http.Request) (*Person, error) {
	c, err := r.Cookie(g.cookieName("session"))
	if err != nil {
		return nil, nil //nolint:nilerr // it only says that there is no cookie
	}
	var sealed []byte
	err = g.DB().QueryRow(r.Context(), `SELECT claims FROM sessions WHERE id = $1 AND expires_at > now()`, Hashed(c.Value)).Scan(&sealed)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	who := &Person{}
	return who, g.Unseal(sealed, "session", who)
}

// Out ends the session here. The provider remembers the person too, so the
// answer is where the browser goes to end that.
func (g *Site) Out(r request) (any, error) {
	was, err := g.Session(r.Request)
	if err != nil {
		return nil, err
	}
	if c, err := r.Cookie(g.cookieName("session")); err == nil {
		if _, err := g.DB().Exec(r.Context(), `DELETE FROM sessions WHERE id = $1`, Hashed(c.Value)); err != nil {
			return nil, err
		}
	}
	http.SetCookie(r.W, g.cookie("session", "", 0))
	p, err := g.provider(r.Context())
	if err != nil || !WebAddress(p.End) {
		return map[string]any{"goto": ""}, nil //nolint:nilerr // signed out here only
	}
	at, err := url.Parse(p.End)
	if err != nil {
		return nil, err
	}
	q := at.Query()
	q.Set("client_id", g.ClientID)
	q.Set("post_logout_redirect_uri", g.Address+g.Home)
	q.Set("ui_locales", Lang(r))
	if was != nil {
		q.Set("id_token_hint", was.Token)
	}
	at.RawQuery = q.Encode()
	return map[string]any{"goto": at.String()}, nil
}

// Open is for whoever comes, without a key.
func (g *Site) Open(h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		by := request{Request: r, W: w, By: blockapi.Who{Actor: g.Name + " page"}}
		if !g.paces.within(r.RemoteAddr[:max(strings.LastIndexByte(r.RemoteAddr, ':'), 0)], 6000, time.Now()) {
			blocksdk.TooMany(w)
			return
		}
		g.Answer(by, h)
	}
}

// Personal is for whoever has signed in. A request that changes something comes
// from the page itself.
func (g *Site) Personal(h func(r request, who *Person) (any, error)) http.HandlerFunc {
	return g.Open(func(r request) (any, error) {
		if r.Method != http.MethodGet && r.Header.Get(g.Header) == "" {
			return nil, blockapi.Forbidden(g.Header + " is missing")
		}
		who, err := g.Session(r.Request)
		if err != nil {
			return nil, err
		}
		if who == nil {
			return nil, problem{Status: http.StatusUnauthorized, Code: "UNAUTHORIZED", Message: "sign in first"}
		}
		if !g.paces.within(who.Subject, 120, time.Now()) {
			return nil, problem{Status: http.StatusTooManyRequests, Code: "TOO_MANY", Message: "that was a lot at once: wait a minute"}
		}
		return h(r, who)
	})
}

// paces counts what each asked for in the minute that is going on. Each copy of
// the block counts for itself.
type paces struct {
	mu    sync.Mutex
	by    map[string]*pace
	swept time.Time
}

type pace struct {
	from time.Time
	n    int
}

func (p *paces) within(who string, most int, now time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	over := func(one *pace) bool { return now.Sub(one.from) >= time.Minute }
	if p.by == nil {
		p.by = map[string]*pace{}
	}
	if now.Sub(p.swept) >= time.Minute {
		maps.DeleteFunc(p.by, func(_ string, one *pace) bool { return over(one) })
		p.swept = now
	}
	one := p.by[who]
	if one == nil || over(one) {
		one = &pace{from: now}
		p.by[who] = one
	}
	one.n++
	return one.n <= most
}

// Page is a page that is told what it is called, in <html>'s data-name, data-logo
// and data-trial.
func Page(files fs.FS, file, name, logo string, trial bool) http.HandlerFunc {
	page, err := fs.ReadFile(files, file)
	if err != nil {
		panic(err)
	}
	attributes := ` data-name="` + html.EscapeString(name) + `" data-logo="` + html.EscapeString(logo) + `"`
	if trial {
		attributes += ` data-trial="true"`
	}
	page = bytes.Replace(page, []byte("<html "), []byte("<html"+attributes+" "), 1)
	if logo != "" {
		page = bytes.Replace(page, []byte("</head>"), []byte(`<link rel="icon" href="`+html.EscapeString(logo)+`" /></head>`), 1)
	}
	return func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, file, time.Time{}, bytes.NewReader(page))
	}
}

// Files are the page's scripts and styles.
func Files(files fs.FS, prefix string) http.HandlerFunc {
	served := http.StripPrefix(prefix, http.FileServerFS(files))
	return func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, ".js") && !strings.HasSuffix(r.URL.Path, ".css") {
			http.NotFound(w, r)
			return
		}
		served.ServeHTTP(w, r)
	}
}

// WebAddress reports whether a browser or the block may be sent there.
func WebAddress(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Host != "" && u.User == nil && len(raw) <= 2000 && (u.Scheme == "https" || u.Scheme == "http" && blocksdk.ForTests())
}
