package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

// accountProvider is somewhere people have accounts: Google, Apple, Facebook or
// X. It says which account somebody has there, and never who they are; that is
// the e-ID's to say, the first time an account is used here.
type accountProvider struct {
	Key, Name        string
	id               string
	secret           func() (string, error)
	authorize, token string
	scope            string
	more             url.Values // of the question
	basic            bool       // the secret goes in the header
	issuers          []string   // of the ID token, and
	keys             string     // what it is signed with; or
	profile          string     // where the access token is taken
	read             func(p *accountProvider, ctx context.Context, token string) (*account, error)
}

// account is one that its provider has said somebody has. The address is empty
// unless the provider has checked it.
type account struct {
	Provider, Subject, Email, Name string
}

// label is what a person knows the account by.
func (a *account) label() string {
	if a.Email != "" {
		return a.Email
	}
	return a.Name
}

// asked is what has to come back, or be known, with a provider's answer.
type asked struct{ Provider, State, Nonce, Verifier string }

// providerNames are all there are, in the order of the page. Every one has its
// address to come back to, whether it is used here or not.
var providerNames = map[string]string{"google": "Google", "apple": "Apple", "facebook": "Facebook", "x": "X"}

// providersFromEnv are those this block is a client of.
func providersFromEnv() ([]*accountProvider, error) {
	var all []*accountProvider
	add := func(p accountProvider, settings ...string) error {
		var set []string
		values := make([]string, len(settings))
		for n, s := range settings {
			settings[n] = "IDENTITY_" + strings.ToUpper(p.Key) + "_" + s
			if values[n] = strings.TrimSpace(os.Getenv(settings[n])); values[n] != "" {
				set = append(set, s)
			}
		}
		if len(set) == 0 {
			return nil
		}
		if len(set) != len(settings) {
			return errors.New(strings.Join(settings, ", ") + " are needed all, or none")
		}
		p.Name, p.id = providerNames[p.Key], values[0]
		if p.Key == "apple" {
			key, err := appleKey(values[3])
			if err != nil {
				return errors.New(settings[3] + " is not the .p8 key from Apple")
			}
			p.secret = func() (string, error) { return appleSecret(key, values[1], values[2], p.id) }
		} else {
			p.secret = func() (string, error) { return values[1], nil }
		}
		all = append(all, &p)
		return nil
	}
	return all, errors.Join(
		add(accountProvider{Key: "google", authorize: "https://accounts.google.com/o/oauth2/v2/auth", token: "https://oauth2.googleapis.com/token", scope: "openid email profile",
			// Whoever used this browser before is not chosen for them.
			more: url.Values{"prompt": {"select_account"}}, issuers: []string{"https://accounts.google.com", "accounts.google.com"}, keys: "https://www.googleapis.com/oauth2/v3/certs"},
			"CLIENT_ID", "CLIENT_SECRET"),
		// Apple sends the browser back with a form whenever it is asked for an address.
		add(accountProvider{Key: "apple", authorize: appleIssuer + "/auth/authorize", token: appleIssuer + "/auth/token", scope: "openid email",
			more: url.Values{"response_mode": {"form_post"}}, issuers: []string{appleIssuer}, keys: appleIssuer + "/auth/keys"},
			"CLIENT_ID", "TEAM_ID", "KEY_ID", "PRIVATE_KEY"),
		add(accountProvider{Key: "facebook", authorize: "https://www.facebook.com/v24.0/dialog/oauth", token: "https://graph.facebook.com/v24.0/oauth/access_token", scope: "public_profile",
			profile: "https://graph.facebook.com/v24.0/me", read: readFacebook},
			"CLIENT_ID", "CLIENT_SECRET"),
		// X refuses users.read without tweet.read.
		add(accountProvider{Key: "x", authorize: "https://x.com/i/oauth2/authorize", token: "https://api.x.com/2/oauth2/token", scope: "users.read tweet.read", basic: true,
			profile: "https://api.x.com/2/users/me", read: readX},
			"CLIENT_ID", "CLIENT_SECRET"))
}

func (p *accountProvider) callback(issuer string) string {
	return issuer + "/auth/" + p.Key + "/callback"
}

// ask gives the address at the provider where a person chooses their account.
func (p *accountProvider) ask(callback string) (string, asked) {
	a := asked{p.Key, secret(), secret(), secret()}
	challenge := sha256.Sum256([]byte(a.Verifier))
	q := url.Values{"client_id": {p.id}, "redirect_uri": {callback}, "response_type": {"code"}, "scope": {p.scope},
		"state": {a.State}, "code_challenge": {base64.RawURLEncoding.EncodeToString(challenge[:])}, "code_challenge_method": {"S256"}}
	if p.keys != "" {
		q.Set("nonce", a.Nonce)
	}
	for k, v := range p.more {
		q[k] = v
	}
	return p.authorize + "?" + q.Encode(), a
}

func fetch(r *http.Request, dst any) error {
	client := http.Client{Timeout: 10 * time.Second}
	res, err := client.Do(r)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		var e struct{ Error any }
		_ = json.Unmarshal(raw, &e) // the status says enough
		code, _ := e.Error.(string)
		return fmt.Errorf("%s answered %d %s", r.URL.Host, res.StatusCode, code)
	}
	return json.Unmarshal(raw, dst)
}

// account redeems the code and finds out whose it is.
func (p *accountProvider) account(ctx context.Context, code, callback string, a *asked) (*account, error) {
	key, err := p.secret()
	if err != nil {
		return nil, err
	}
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {callback}, "code_verifier": {a.Verifier}, "client_id": {p.id}}
	if !p.basic {
		form.Set("client_secret", key)
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, p.token, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if p.basic {
		r.SetBasicAuth(url.QueryEscape(p.id), url.QueryEscape(key))
	}
	var got struct {
		IDToken     string `json:"id_token"`
		AccessToken string `json:"access_token"`
	}
	if err := fetch(r, &got); err != nil {
		return nil, err
	}
	var is *account
	if p.keys != "" {
		is, err = p.fromIDToken(ctx, got.IDToken, a.Nonce)
	} else if got.AccessToken == "" {
		err = errors.New("no access token came")
	} else {
		is, err = p.read(p, ctx, got.AccessToken)
	}
	if err != nil {
		return nil, err
	}
	if is.Subject == "" {
		return nil, errors.New("the answer does not say whose it is")
	}
	is.Provider, is.Name = p.Key, short(is.Name)
	return is, nil
}

// short keeps a name that somebody gave themselves from being a letter.
func short(name string) string {
	if r := []rune(strings.TrimSpace(name)); len(r) > 100 {
		return string(r[:100])
	} else {
		return string(r)
	}
}

func (p *accountProvider) fromIDToken(ctx context.Context, raw, nonce string) (*account, error) {
	token, err := jwt.ParseSigned(raw, []jose.SignatureAlgorithm{jose.RS256})
	if err != nil {
		return nil, err
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, p.keys, nil)
	if err != nil {
		return nil, err
	}
	var keys jose.JSONWebKeySet
	if err := fetch(r, &keys); err != nil {
		return nil, err
	}
	var claims jwt.Claims
	var more struct {
		Nonce    string `json:"nonce"`
		Email    string `json:"email"`
		Verified any    `json:"email_verified"` // Apple has said "true" too
		Name     string `json:"name"`
	}
	if err := token.Claims(&keys, &claims, &more); err != nil {
		return nil, err
	}
	if err := claims.Validate(jwt.Expected{AnyAudience: jwt.Audience{p.id}, Time: time.Now()}); err != nil {
		return nil, err
	}
	verified := more.Verified == true || more.Verified == "true"
	switch {
	case !slices.Contains(p.issuers, claims.Issuer):
		return nil, errors.New("the ID token is not " + p.Name + "'s")
	case claims.Expiry == nil:
		return nil, errors.New("the ID token does not say until when")
	case subtle.ConstantTimeCompare([]byte(more.Nonce), []byte(nonce)) != 1:
		return nil, errors.New("the ID token is of another sign-in")
	case p.Key == "google" && (!verified || more.Email == ""):
		return nil, errors.New("the account has no verified address")
	}
	if !verified {
		more.Email = ""
	}
	return &account{Subject: claims.Subject, Email: more.Email, Name: more.Name}, nil
}

func (p *accountProvider) about(ctx context.Context, q url.Values, token string, dst any) error {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, p.profile+"?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	r.Header.Set("Authorization", "Bearer "+token)
	return fetch(r, dst)
}

// readFacebook does not ask for the address: Facebook does not say whether it
// has checked it.
func readFacebook(p *accountProvider, ctx context.Context, token string) (*account, error) {
	key, err := p.secret()
	if err != nil {
		return nil, err
	}
	// The proof says that the token is used by this client and not by one who took it.
	proof := hmac.New(sha256.New, []byte(key))
	proof.Write([]byte(token))
	var me struct{ ID, Name string }
	err = p.about(ctx, url.Values{"fields": {"id,name"}, "appsecret_proof": {hex.EncodeToString(proof.Sum(nil))}}, token, &me)
	return &account{Subject: me.ID, Name: me.Name}, err
}

func readX(p *accountProvider, ctx context.Context, token string) (*account, error) {
	var me struct{ Data struct{ ID, Username string } }
	err := p.about(ctx, nil, token, &me)
	a := &account{Subject: me.Data.ID}
	if me.Data.Username != "" {
		a.Name = "@" + me.Data.Username
	}
	return a, err
}

const appleIssuer = "https://appleid.apple.com"

// appleKey reads the .p8 file, also on one line or with its line ends as \n, as
// settings often have it.
func appleKey(raw string) (*ecdsa.PrivateKey, error) {
	raw = strings.NewReplacer("-----BEGIN PRIVATE KEY-----", "", "-----END PRIVATE KEY-----", "", `\n`, "").Replace(raw)
	der, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(raw), ""))
	if err != nil {
		return nil, err
	}
	parsed, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok || key.Curve != elliptic.P256() {
		return nil, errors.New("the key is not of P-256")
	}
	return key, nil
}

// appleSecret is what Apple takes for a client's secret: a statement this block
// signs, good for five minutes.
func appleSecret(key *ecdsa.PrivateKey, team, keyID, client string) (string, error) {
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: key}, (&jose.SignerOptions{}).WithHeader("kid", keyID))
	if err != nil {
		return "", err
	}
	now := time.Now()
	return jwt.Signed(signer).Claims(jwt.Claims{Issuer: team, Subject: client, Audience: jwt.Audience{appleIssuer}, IssuedAt: jwt.NewNumericDate(now), Expiry: jwt.NewNumericDate(now.Add(5 * time.Minute))}).Serialize()
}
