/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 * SPDX-License-Identifier: Apache-2.0
 */

package blocksdk

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
)

// EnvAddress is the address at which people open the block in a window of its
// own (the manifest's embed: new_tab). It is for a block on the platform's own
// site, which the shell does not frame (docs/APPS.md). There is no launch token
// then, so the block signs people in at the platform itself, as the manifest's
// public client, and its page works as it does in the shell.
const EnvAddress = "BLOCK_ADDRESS"

// What a browser keeps: for ten minutes what a sign-in began with, and until it
// closes the platform's id_token. The token itself runs out after an hour, and
// the next sign-in asks nobody anything while they are signed in at the platform.
const (
	cookieBegun = "nexus-sign-in"
	cookieToken = "nexus-block"

	signInTime = 10 * time.Minute
)

//go:embed window.js
var windowScript string

type window struct{ address, platform, client, script string }

type begun struct {
	State, Verifier, Nonce, Next string
	Until                        time.Time
}

// windowFromEnv is nil when the block is opened in the shell only.
func windowFromEnv(platform string) (*window, error) {
	raw := os.Getenv(EnvAddress)
	if raw == "" {
		return nil, nil
	}
	address := origin(raw)
	switch {
	case address == "" || address != strings.TrimRight(raw, "/"):
		return nil, fmt.Errorf("blocksdk: %s is https://host, got %q", EnvAddress, raw)
	case platform == "":
		return nil, fmt.Errorf("blocksdk: %s needs NEXUS_ISSUER, where people sign in", EnvAddress)
	case !strings.HasPrefix(address, "https://") && !strings.HasPrefix(address, "http://127.0.0.1") && !strings.HasPrefix(address, "http://localhost"):
		return nil, fmt.Errorf("blocksdk: %s has to be https", EnvAddress)
	}
	host, err := json.Marshal(platform)
	if err != nil {
		return nil, err
	}
	return &window{address: address, platform: platform, client: os.Getenv(EnvClientID),
		script: strings.Replace(windowScript, `"PLATFORM"`, string(host), 1)}, nil
}

func (s *window) cookie(name, value, path string, same http.SameSite) *http.Cookie {
	c := &http.Cookie{Name: name, Value: value, Path: path, HttpOnly: true, SameSite: same, Secure: strings.HasPrefix(s.address, "https://")}
	if c.Secure && path == "/" {
		c.Name = "__Host-" + name // no other site under the same domain can set it
	}
	return c
}

func (b *Block) windowRoutes(r chi.Router) {
	r.Get("/sign-in.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = io.WriteString(w, b.window.script)
	})
	r.Get("/sign-in", b.signIn)
	r.Get("/callback", b.signedIn)
	r.Post("/session", b.session)
}

func (b *Block) signIn(w http.ResponseWriter, r *http.Request) {
	s := begun{State: rand.Text(), Verifier: rand.Text() + rand.Text(), Nonce: rand.Text(), Next: ownPath(r.URL.Query().Get("next")), Until: time.Now().Add(signInTime)}
	raw, err := json.Marshal(s)
	if err != nil {
		Broken(w, r, err)
		return
	}
	c := b.window.cookie(cookieBegun, base64.RawURLEncoding.EncodeToString(b.Seal(raw, cookieBegun)), "/callback", http.SameSiteLaxMode)
	c.MaxAge = int(signInTime.Seconds())
	http.SetCookie(w, c)
	challenge := sha256.Sum256([]byte(s.Verifier))
	http.Redirect(w, r, b.window.platform+"/oauth2/auth?"+url.Values{
		"response_type": {"code"}, "client_id": {b.window.client}, "redirect_uri": {b.window.address + "/callback"},
		"scope": {"openid roles"}, "state": {s.State}, "nonce": {s.Nonce},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(challenge[:])}, "code_challenge_method": {"S256"},
	}.Encode(), http.StatusSeeOther)
}

// ownPath is where to go back to, which is only ever on this block.
func ownPath(next string) string {
	u, err := url.Parse(next)
	if err != nil || u.IsAbs() || u.Host != "" || !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.ContainsAny(next, "\\\r\n\t") {
		return "/"
	}
	return next
}

func (b *Block) signedIn(w http.ResponseWriter, r *http.Request) {
	done := b.window.cookie(cookieBegun, "", "/callback", http.SameSiteLaxMode)
	done.MaxAge = -1
	http.SetCookie(w, done)
	q := r.URL.Query()
	s, err := b.begunBy(r)
	if err == nil && subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(s.State)) != 1 {
		err = errors.New("another sign-in's answer")
	}
	if err == nil && q.Get("error") != "" {
		err = fmt.Errorf("the platform said %.60q", q.Get("error"))
	}
	var token string
	if err == nil {
		token, err = b.exchange(r, q.Get("code"), s)
	}
	if err != nil {
		slog.WarnContext(r.Context(), "a sign-in at the platform failed", "error", err)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		_ = notIn.Execute(w, b.window.platform)
		return
	}
	http.SetCookie(w, b.window.cookie(cookieToken, token, "/", http.SameSiteStrictMode))
	http.Redirect(w, r, s.Next, http.StatusSeeOther)
}

var notIn = template.Must(template.New("").Parse(`<!doctype html>
<html lang="mn">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Нэвтэрч чадсангүй</title><link rel="stylesheet" href="/look/look.css"></head>
<body><main><h1>Нэвтэрч чадсангүй</h1><p>Энэ блок таны багт нэмэгдээгүй, эсвэл нэвтрэх хугацаа дууссан байна.</p><p><a href="/sign-in">Дахин оролдох</a> · <a href="{{.}}/blocks">Nexus руу буцах</a></p></main></body>
</html>
`))

func (b *Block) begunBy(r *http.Request) (s begun, err error) {
	c, err := r.Cookie(cookieBegun)
	if err != nil {
		return s, errors.New("it was not begun in this browser")
	}
	sealed, err := base64.RawURLEncoding.DecodeString(c.Value)
	if err != nil {
		return s, err
	}
	raw, err := b.Open(sealed, cookieBegun)
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		return s, err
	}
	if time.Now().After(s.Until) {
		return s, errors.New("it took too long")
	}
	return s, nil
}

// exchange gives the code for an id_token, and believes it only as ForAdmin does.
func (b *Block) exchange(r *http.Request, code string, s begun) (string, error) {
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "client_id": {b.window.client},
		"redirect_uri": {b.window.address + "/callback"}, "code_verifier": {s.Verifier}}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, b.window.platform+"/oauth2/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := b.http.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the platform answered %d for the code", res.StatusCode)
	}
	var got struct {
		IDToken string `json:"id_token"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&got); err != nil {
		return "", err
	}
	if _, err := b.people.Verify(r.Context(), got.IDToken); err != nil {
		return "", err
	}
	if nonceOf(got.IDToken) != s.Nonce {
		return "", errors.New("the token is of another sign-in")
	}
	return got.IDToken, nil
}

// nonceOf reads a token that was verified already.
func nonceOf(token string) string {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return ""
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var claims struct {
		Nonce string `json:"nonce"`
	}
	_ = json.Unmarshal(raw, &claims)
	return claims.Nonce
}

// session hands the page its token, as the shell does in the frame. No route
// takes the cookie itself, so a request that another site makes does nothing.
func (b *Block) session(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(b.window.cookie(cookieToken, "", "/", http.SameSiteStrictMode).Name)
	if err == nil {
		_, err = b.people.Verify(r.Context(), c.Value)
	}
	if err != nil {
		Fail(w, http.StatusUnauthorized, "UNAUTHORIZED", "sign in again")
		return
	}
	Answer(w, http.StatusOK, map[string]string{"token": c.Value})
}
