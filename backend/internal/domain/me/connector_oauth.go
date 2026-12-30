/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 * SPDX-License-Identifier: Apache-2.0
 */

package me

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/config"
	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/credentials"
	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/security"
)

// Signing in to a connector the way MCP's authorisation spec has a client do
// it, so any provider that follows it works without a line of its own:
//
//  1. the MCP address, asked without a token, names its protected-resource
//     metadata (RFC 9728) — or the well-known address is tried;
//  2. that names the authorisation server, whose metadata (RFC 8414) names
//     the authorize, token and registration endpoints;
//  3. Nexus registers itself as a client there (RFC 7591), with the
//     deployment's /connectors/callback as its return address;
//  4. the person signs in with PKCE (S256); the code comes back to that page,
//     which hands it here, and the tokens are kept sealed.
//
// A provider that does not offer registration (Google) has its endpoints here
// and its client among the deployment's credentials (connectorProviders); the
// rest of the sign-in is the same.

// connectorProvider is a service the deployment itself is registered with.
type connectorProvider struct {
	authorize, token       string
	clientID, clientSecret string // names in the credentials
	params                 url.Values
}

var connectorProviders = map[string]connectorProvider{
	"google": {
		authorize: "https://accounts.google.com/o/oauth2/v2/auth",
		token:     "https://oauth2.googleapis.com/token",
		clientID:  credentials.GoogleConnectorClientID, clientSecret: credentials.GoogleConnectorClientSecret,
		// A refresh token is given only for these two: the assistant works
		// while the person is not at Google.
		params: url.Values{"access_type": {"offline"}, "prompt": {"consent"}},
	},
}

// client is the deployment's registration with the provider; empty when an
// administrator has not set it.
func (p connectorProvider) client() (id, secret string) {
	return strings.TrimSpace(credentials.Get(p.clientID)), strings.TrimSpace(credentials.Get(p.clientSecret))
}

// ready: whether it can be connected here at all.
func (d ConnectorDef) ready() bool {
	p, registered := connectorProviders[d.Provider]
	if !registered {
		return true
	}
	id, secret := p.client()
	return id != "" && secret != ""
}

// errScopesMissing is a sign-in where the person did not tick everything the
// connector works with (Google lets them).
var errScopesMissing = errors.New("not every permission was given")

// errGrantEnded is a refresh the provider refused: the person has to sign in again.
var errGrantEnded = errors.New("the provider ended the sign-in")

func allowedOrigins() string {
	return strings.Join([]string{os.Getenv("ALLOWED_ORIGINS"), config.WebOrigin()}, ",")
}

type serverMeta struct {
	Authorize    string   `json:"authorization_endpoint"`
	Token        string   `json:"token_endpoint"`
	Registration string   `json:"registration_endpoint"`
	Scopes       []string `json:"scopes_supported"`
}

var resourceMetadataParam = regexp.MustCompile(`resource_metadata="([^"]+)"`)

// connectorStateTTL bounds how long a started sign-in can be finished. The
// workspace's connectors keep an expires_at beside their state
// (integration.oauthStateTTL); this table has no such column, so the state
// carries the moment it was issued and is read back from the stored value.
const connectorStateTTL = 15 * time.Minute

// errInsecureEndpoint refuses an address the code, the verifier or a token
// would cross in the clear.
var errInsecureEndpoint = errors.New("it names an address that is not https")

// newState is a sign-in's state: the second it was issued, then the random
// part that makes it unguessable. Only a state equal to the stored one is ever
// accepted, so the stamp read from it is the one this server wrote.
func newState(issued time.Time) string {
	return strconv.FormatInt(issued.Unix(), 36) + "." + randomToken(24)
}

// stateLive reports whether a state was issued within connectorStateTTL of
// now. A state without a readable stamp — one issued before states carried
// one — is not live: the person starts the sign-in again.
func stateLive(state string, now time.Time) bool {
	stamp, random, found := strings.Cut(state, ".")
	if !found || random == "" {
		return false
	}
	seconds, err := strconv.ParseInt(stamp, 36, 64)
	if err != nil {
		return false
	}
	// No lower bound: a stamp a moment ahead is another replica's clock, and
	// the stored state is this server's own in any case.
	return now.Sub(time.Unix(seconds, 0)) <= connectorStateTTL
}

// secureEndpoint reports whether an address a provider named may be called or
// sent the person to: https, with a host and no credentials in it. Plain http
// is left to a developer's machine and a test run, as for the e-ID callback.
func secureEndpoint(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || len(raw) > 500 {
		return false
	}
	return u.Scheme == "https" || u.Scheme == "http" && !config.IsProduction()
}

func getJSON(ctx context.Context, address string, into any) error {
	if !secureEndpoint(address) {
		return errInsecureEndpoint
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	res, err := mcpHTTP.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %d", address, res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(into)
}

// discover finds the authorisation server behind an MCP address.
func discover(ctx context.Context, mcpURL string) (serverMeta, []string, error) {
	var meta serverMeta
	u, err := url.Parse(mcpURL)
	if err != nil {
		return meta, nil, err
	}
	// 1. What the server itself says, on an unauthorised call.
	var candidates []string
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, mcpURL, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if res, err := mcpHTTP.Do(req); err == nil {
		_ = res.Body.Close()
		if m := resourceMetadataParam.FindStringSubmatch(res.Header.Get("WWW-Authenticate")); m != nil {
			candidates = append(candidates, m[1])
		}
	}
	origin := u.Scheme + "://" + u.Host
	path := strings.TrimSuffix(u.Path, "/")
	candidates = append(candidates, origin+"/.well-known/oauth-protected-resource"+path, origin+"/.well-known/oauth-protected-resource")
	var resource struct {
		Servers []string `json:"authorization_servers"`
		Scopes  []string `json:"scopes_supported"`
	}
	for _, candidate := range candidates {
		if getJSON(ctx, candidate, &resource) == nil && len(resource.Servers) > 0 {
			break
		}
	}
	// A server without resource metadata is its own authorisation server.
	issuer := origin
	if len(resource.Servers) > 0 {
		issuer = strings.TrimSuffix(resource.Servers[0], "/")
	}
	iu, err := url.Parse(issuer)
	if err != nil {
		return meta, nil, err
	}
	base, ipath := iu.Scheme+"://"+iu.Host, strings.TrimSuffix(iu.Path, "/")
	for _, candidate := range []string{
		base + "/.well-known/oauth-authorization-server" + ipath,
		base + "/.well-known/openid-configuration" + ipath,
		issuer + "/.well-known/openid-configuration",
	} {
		if getJSON(ctx, candidate, &meta) == nil && meta.Authorize != "" && meta.Token != "" {
			// The person's browser is sent to the first and the code and the
			// tokens to the second; register and exchange check their own.
			if !secureEndpoint(meta.Authorize) || !secureEndpoint(meta.Token) {
				return meta, nil, errInsecureEndpoint
			}
			scopes := resource.Scopes
			if len(scopes) == 0 {
				scopes = meta.Scopes
			}
			return meta, scopes, nil
		}
	}
	return meta, nil, errors.New("it publishes no OAuth metadata")
}

// register makes Nexus a client of the authorisation server (RFC 7591).
func register(ctx context.Context, endpoint, redirect string) (string, string, error) {
	if !secureEndpoint(endpoint) {
		return "", "", errInsecureEndpoint
	}
	body, _ := json.Marshal(map[string]any{
		"client_name":                config.BrandName(),
		"redirect_uris":              []string{redirect},
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(string(body)))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := mcpHTTP.Do(req)
	if err != nil {
		return "", "", err
	}
	defer func() { _ = res.Body.Close() }()
	var out struct {
		ClientID     string `json:"client_id"`
		ClientSecret string `json:"client_secret"`
	}
	if res.StatusCode >= 300 || json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&out) != nil || out.ClientID == "" {
		return "", "", fmt.Errorf("registration answered %d", res.StatusCode)
	}
	return out.ClientID, out.ClientSecret, nil
}

func challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// startOAuth prepares a sign-in and answers where to send the person.
func (s *Store) startOAuth(ctx context.Context, userID string, d ConnectorDef, redirect string) (string, error) {
	if !security.EncryptionConfigured() {
		return "", errors.New("this deployment cannot keep tokens: INTEGRATION_ENCRYPTION_KEY is not set")
	}
	var meta serverMeta
	var clientID, clientSecret string
	scopes := d.Scopes
	provider, registered := connectorProviders[d.Provider]
	if registered {
		// Its secret stays with the credentials, so a rotated one is used at once.
		meta.Authorize, meta.Token = provider.authorize, provider.token
		clientID, _ = provider.client()
	} else {
		var offered []string
		var err error
		if meta, offered, err = discover(ctx, d.URL); err != nil {
			return "", err
		}
		if len(scopes) == 0 {
			scopes = offered
		}
		if meta.Registration == "" {
			return "", errors.New("it does not let an app register itself")
		}
		if clientID, clientSecret, err = register(ctx, meta.Registration, redirect); err != nil {
			return "", err
		}
	}
	state, verifier := newState(time.Now()), randomToken(48)
	sealedVerifier, err := security.Seal([]byte(verifier))
	if err != nil {
		return "", err
	}
	var sealedSecret []byte
	if clientSecret != "" {
		if sealedSecret, err = security.Seal([]byte(clientSecret)); err != nil {
			return "", err
		}
	}
	if _, err := s.db.Exec(ctx,
		`INSERT INTO registry.user_connectors (user_id, catalog, name, url, client_id, client_secret, token_endpoint, oauth_state, oauth_verifier, redirect_uri)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		 ON CONFLICT (user_id, catalog) DO UPDATE SET client_id = excluded.client_id, client_secret = excluded.client_secret,
		     token_endpoint = excluded.token_endpoint, oauth_state = excluded.oauth_state,
		     oauth_verifier = excluded.oauth_verifier, redirect_uri = excluded.redirect_uri, url = excluded.url`,
		userID, d.Key, d.Name, d.URL, clientID, sealedSecret, meta.Token, state, sealedVerifier, redirect); err != nil {
		return "", err
	}
	q := url.Values{
		"response_type":         {"code"},
		"client_id":             {clientID},
		"redirect_uri":          {redirect},
		"state":                 {state},
		"code_challenge":        {challenge(verifier)},
		"code_challenge_method": {"S256"},
	}
	if registered {
		for k, v := range provider.params {
			q[k] = v
		}
	} else {
		q.Set("resource", d.URL)
	}
	if len(scopes) > 0 {
		q.Set("scope", strings.Join(scopes, " "))
	}
	sep := "?"
	if strings.Contains(meta.Authorize, "?") {
		sep = "&"
	}
	return meta.Authorize + sep + q.Encode(), nil
}

type tokenAnswer struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Expires int    `json:"expires_in"`
	Scope   string `json:"scope"`
}

func exchange(ctx context.Context, endpoint string, form url.Values) (tokenAnswer, error) {
	var out tokenAnswer
	// Checked here as well as at discovery: a refresh uses the address kept
	// when the connector was signed in to, which may be older than the rule.
	if !secureEndpoint(endpoint) {
		return out, errInsecureEndpoint
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return out, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	res, err := mcpHTTP.Do(req)
	if err != nil {
		return out, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode == http.StatusBadRequest || res.StatusCode == http.StatusUnauthorized {
		var refused struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&refused)
		if refused.Error == "invalid_grant" {
			return out, errGrantEnded
		}
		return out, fmt.Errorf("the token endpoint answered %d", res.StatusCode)
	}
	if res.StatusCode >= 300 || json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&out) != nil || out.Access == "" {
		return out, fmt.Errorf("the token endpoint answered %d", res.StatusCode)
	}
	return out, nil
}

// execer is the pool or a transaction.
type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// keepTokens seals and stores tokens. A sign-in switches the connector on; a
// refresh leaves it as the person has it, who may have switched it off since
// the question that refreshes was asked.
func (s *Store) keepTokens(ctx context.Context, db execer, id string, t tokenAnswer, previousRefresh []byte, signIn bool) error {
	access, err := security.Seal([]byte(t.Access))
	if err != nil {
		return err
	}
	refresh := previousRefresh
	if t.Refresh != "" {
		if refresh, err = security.Seal([]byte(t.Refresh)); err != nil {
			return err
		}
	}
	var expires *time.Time
	if t.Expires > 0 {
		at := time.Now().Add(time.Duration(t.Expires) * time.Second)
		expires = &at
	}
	connectorTools.Forget(id)
	_, err = db.Exec(ctx,
		`UPDATE registry.user_connectors SET token = $2, refresh_token = $3, token_expires_at = $4,
		        oauth_state = NULL, oauth_verifier = NULL, enabled = enabled OR $5
		  WHERE id = $1`, id, access, refresh, expires, signIn)
	return err
}

// finishOAuth trades the code for tokens; it answers the connector's name.
// A state older than connectorStateTTL is no sign-in at all (pgx.ErrNoRows,
// as for one never issued), and what was kept for it is dropped.
func (s *Store) finishOAuth(ctx context.Context, userID, state, code string) (string, error) {
	if !stateLive(state, time.Now()) {
		// The answer is the same whether or not the cleanup worked — the
		// sign-in is over either way — and a database error must not become
		// the caller's message, so a failure here is for the log.
		if _, err := s.db.Exec(ctx,
			`UPDATE registry.user_connectors SET oauth_state = NULL, oauth_verifier = NULL
			  WHERE user_id = $1 AND oauth_state = $2`, userID, state); err != nil {
			slog.Warn("could not drop an expired connector sign-in", "error", err)
		}
		return "", pgx.ErrNoRows
	}
	var id, catalog, name, resource, clientID, endpoint, redirect string
	var verifier, secret []byte
	if err := s.db.QueryRow(ctx,
		`SELECT id::text, coalesce(catalog, ''), name, url, client_id, token_endpoint, redirect_uri, oauth_verifier, client_secret
		   FROM registry.user_connectors WHERE user_id = $1 AND oauth_state = $2`, userID, state).
		Scan(&id, &catalog, &name, &resource, &clientID, &endpoint, &redirect, &verifier, &secret); err != nil {
		return "", err
	}
	plainVerifier, err := security.Open(verifier)
	if err != nil {
		return "", err
	}
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirect},
		"client_id":     {clientID},
		"code_verifier": {string(plainVerifier)},
	}
	d, _ := catalogConnector(catalog)
	if err := authenticate(form, d, resource, secret); err != nil {
		return "", err
	}
	answer, err := exchange(ctx, endpoint, form)
	if err != nil {
		return "", err
	}
	if answer.Scope != "" {
		given := strings.Fields(answer.Scope)
		for _, wanted := range d.Scopes {
			if !slices.Contains(given, wanted) {
				return "", errScopesMissing
			}
		}
	}
	return name, s.keepTokens(ctx, s.db, id, answer, nil, true)
}

// authenticate adds to a token request who is asking and for what: a
// provider's client with its secret from the credentials, or the one this
// connector registered with the secret kept beside it (sealed).
func authenticate(form url.Values, d ConnectorDef, resource string, sealed []byte) error {
	if provider, registered := connectorProviders[d.Provider]; registered {
		_, secret := provider.client()
		form.Set("client_secret", secret)
		return nil
	}
	form.Set("resource", resource)
	if len(sealed) == 0 {
		return nil
	}
	plain, err := security.Open(sealed)
	if err == nil {
		form.Set("client_secret", string(plain))
	}
	return err
}

// accessToken is the token to call with, refreshed first when it has run out.
func (s *Store) accessToken(ctx context.Context, userID string, c connectorRow) (string, error) {
	if len(c.token) == 0 {
		return "", nil
	}
	if c.due() {
		return s.refreshToken(ctx, userID, c)
	}
	plain, err := security.Open(c.token)
	return string(plain), err
}

func (c connectorRow) due() bool {
	return c.expires != nil && time.Until(*c.expires) < time.Minute && len(c.refresh) > 0 && c.tokenEndpoint != ""
}

// refreshToken trades the refresh token for a new pair, one call at a time: a
// provider takes a refresh token once, and may end the whole grant when it
// sees it again. Whoever waited finds the tokens the first one kept.
func (s *Store) refreshToken(ctx context.Context, userID string, c connectorRow) (string, error) {
	// Not called off with the question: the provider would have spent the old
	// token, and nobody would hold the new one.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := tx.QueryRow(ctx,
		`SELECT token, refresh_token, token_expires_at FROM registry.user_connectors
		  WHERE id = $1 AND user_id = $2 AND token IS NOT NULL FOR UPDATE`, c.id, userID).
		Scan(&c.token, &c.refresh, &c.expires); err != nil {
		return "", err
	}
	if !c.due() {
		plain, err := security.Open(c.token)
		return string(plain), err
	}
	refresh, err := security.Open(c.refresh)
	if err != nil {
		return "", err
	}
	form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {string(refresh)}, "client_id": {c.clientID}}
	d, _ := catalogConnector(c.catalog)
	if err := authenticate(form, d, c.address, c.clientSecret); err != nil {
		return "", err
	}
	answer, refused := exchange(ctx, c.tokenEndpoint, form)
	switch {
	case refused == nil:
		err = s.keepTokens(ctx, tx, c.id, answer, c.refresh, false)
	case errors.Is(refused, errGrantEnded):
		// Without its token the connector asks to be signed in to again
		// (connectorRow.connected), which is the only thing that helps.
		_, err = tx.Exec(ctx,
			`UPDATE registry.user_connectors SET token = NULL, refresh_token = NULL, token_expires_at = NULL WHERE id = $1`, c.id)
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err = errors.Join(refused, err); err != nil {
		return "", fmt.Errorf("refresh %s: %w", c.name, err)
	}
	return answer.Access, nil
}
