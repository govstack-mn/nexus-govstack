package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
	"github.com/jackc/pgx/v5"
)

// googlePath is where Google sends the browser back to. The client at Google
// has to be registered with it.
const googlePath = "/auth/google/callback"

const wayGoogle = "Google"

// What a Google account was proved by there is not known, so it is said only
// that somebody else vouches for it.
var amrGoogle = []string{"fed"}

// google is the client this block is at Google. Without an id nobody is offered it.
type google struct {
	id, secret             string
	authorize, token, keys string
}

func googleFromEnv() (google, error) {
	g := google{id: os.Getenv("IDENTITY_GOOGLE_CLIENT_ID"), secret: os.Getenv("IDENTITY_GOOGLE_CLIENT_SECRET"),
		authorize: "https://accounts.google.com/o/oauth2/v2/auth", token: "https://oauth2.googleapis.com/token", keys: "https://www.googleapis.com/oauth2/v3/certs"}
	if (g.id == "") != (g.secret == "") {
		return g, errors.New("IDENTITY_GOOGLE_CLIENT_ID and IDENTITY_GOOGLE_CLIENT_SECRET are needed both, or neither")
	}
	return g, nil
}

func (g google) on() bool { return g.id != "" }

// googleAsked is what has to come back, or be known, with Google's answer.
type googleAsked struct{ State, Nonce, Verifier string }

type googleAccount struct{ subject, email string }

// ask gives the address at Google where a person chooses their account.
func (g google) ask(callback string) (string, googleAsked) {
	a := googleAsked{secret(), secret(), secret()}
	challenge := sha256.Sum256([]byte(a.Verifier))
	return g.authorize + "?" + url.Values{"client_id": {g.id}, "redirect_uri": {callback}, "response_type": {"code"}, "scope": {"openid email"},
		"state": {a.State}, "nonce": {a.Nonce}, "code_challenge": {base64.RawURLEncoding.EncodeToString(challenge[:])}, "code_challenge_method": {"S256"},
		// Whoever used this browser before is not chosen for them.
		"prompt": {"select_account"}}.Encode(), a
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
		var e struct{ Error string }
		_ = json.Unmarshal(raw, &e) // the status says enough
		return fmt.Errorf("%s answered %d %s", r.URL.Host, res.StatusCode, e.Error)
	}
	return json.Unmarshal(raw, dst)
}

// account redeems the code and checks the ID token that comes for it.
func (g google) account(ctx context.Context, code, callback string, asked *googleAsked) (*googleAccount, error) {
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {callback}, "code_verifier": {asked.Verifier}, "client_id": {g.id}, "client_secret": {g.secret}}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, g.token, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var got struct {
		IDToken string `json:"id_token"`
	}
	if err := fetch(r, &got); err != nil {
		return nil, err
	}
	token, err := jwt.ParseSigned(got.IDToken, []jose.SignatureAlgorithm{jose.RS256})
	if err != nil {
		return nil, err
	}
	if r, err = http.NewRequestWithContext(ctx, http.MethodGet, g.keys, nil); err != nil {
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
		Verified bool   `json:"email_verified"`
	}
	if err := token.Claims(&keys, &claims, &more); err != nil {
		return nil, err
	}
	if err := claims.Validate(jwt.Expected{AnyAudience: jwt.Audience{g.id}, Time: time.Now()}); err != nil {
		return nil, err
	}
	switch {
	case !slices.Contains([]string{"https://accounts.google.com", "accounts.google.com"}, claims.Issuer):
		return nil, errors.New("the ID token is not Google's")
	case claims.Expiry == nil || claims.Subject == "":
		return nil, errors.New("the ID token does not say whose it is, or until when")
	case subtle.ConstantTimeCompare([]byte(more.Nonce), []byte(asked.Nonce)) != 1:
		return nil, errors.New("the ID token is of another sign-in")
	case !more.Verified || more.Email == "":
		return nil, errors.New("the account has no verified address")
	}
	return &googleAccount{claims.Subject, more.Email}, nil
}

type googleBody struct {
	TransactionID string `json:"transactionId"`
	State         string `json:"state"`
	Code          string `json:"code"`
}

type googleGoto struct {
	Goto string `json:"goto"`
}

// throughGoogle is the two steps of both pages: first without a code, for the
// address to go to, and then with what Google sent back. It answers the page
// itself unless it gives an account. The question is kept in table, at hash.
func (i *identity) throughGoogle(w http.ResponseWriter, r *http.Request, table string, hash []byte, body googleBody) *googleAccount {
	ctx := r.Context()
	if body.State == "" {
		to, asked := i.google.ask(i.issuer + googlePath)
		if _, err := i.DB().Exec(ctx, `UPDATE `+table+` SET google = $2 WHERE hash = $1`, hash, asked); err != nil {
			blocksdk.Broken(w, r, err)
			return nil
		}
		blocksdk.Answer(w, http.StatusOK, googleGoto{to})
		return nil
	}
	asked, err := spend[googleAsked](ctx, i, table, "google", hash)
	if err != nil {
		blocksdk.Broken(w, r, err)
		return nil
	}
	refused := errors.New("nothing was asked, or it was answered")
	if asked != nil && subtle.ConstantTimeCompare([]byte(asked.State), []byte(body.State)) == 1 {
		var account *googleAccount
		if account, refused = i.google.account(ctx, body.Code, i.issuer+googlePath, asked); refused == nil {
			return account
		}
	}
	slog.InfoContext(ctx, "a Google account was refused", "log_type", "security", "error", refused)
	notProven(w)
	return nil
}

func (i *identity) googleOff(w http.ResponseWriter) bool {
	if !i.google.on() {
		blocksdk.Fail(w, http.StatusNotFound, "NOT_FOUND", "Google is not used here")
	}
	return !i.google.on()
}

// googleOnPage signs in the person who has linked the account. An account that
// nobody has linked is nobody's: Google does not say who a person is.
func (i *identity) googleOnPage(w http.ResponseWriter, r *http.Request) {
	var body googleBody
	if i.googleOff(w) || !blocksdk.Read(w, r, &body) {
		return
	}
	t := i.onPage(w, r, body.TransactionID)
	if t == nil || !offered(w, t, levelLow) {
		return
	}
	account := i.throughGoogle(w, r, "transactions", t.hash, body)
	if account == nil {
		return
	}
	var person string
	err := i.DB().QueryRow(r.Context(), `UPDATE google_accounts SET used_at = now() WHERE subject_print = $1 RETURNING person_id::text`, i.print("google", account.subject)).Scan(&person)
	switch {
	case ignoreNone(err) != nil:
		blocksdk.Broken(w, r, err)
	case person == "":
		notProven(w)
	default:
		i.enter(w, r, t, person, levelLow, amrGoogle)
	}
}

// meGoogle links an account, in the same two steps.
func (i *identity) meGoogle(w http.ResponseWriter, r *http.Request) {
	var body googleBody
	if i.googleOff(w) || !ownPage(w, r) || !blocksdk.Read(w, r, &body) {
		return
	}
	ctx := r.Context()
	s, err := i.sessionOf(r)
	if err != nil {
		blocksdk.Broken(w, r, err)
		return
	}
	if kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); s == nil || !s.fresh() || kind != "application/json" {
		blocksdk.Fail(w, http.StatusForbidden, "SIGN_IN_AGAIN", "an account is linked right after a sign-in with the e-ID")
		return
	}
	account := i.throughGoogle(w, r, "sessions", s.hash, body)
	if account == nil {
		return
	}
	taken := false
	if err := pgx.BeginFunc(ctx, i.DB(), func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO google_accounts (person_id, subject_print, email_sealed) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
			s.person, i.print("google", account.subject), i.Seal([]byte(account.email), "google:"+s.person))
		if taken = err == nil && tag.RowsAffected() == 0; err != nil || taken {
			return err
		}
		return i.addedWay(ctx, tx, s, wayGoogle, "")
	}); err != nil {
		blocksdk.Broken(w, r, err)
		return
	}
	if taken {
		blocksdk.Fail(w, http.StatusConflict, "TAKEN", "the account is somebody's already, or the person has one")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (i *identity) meRemoveGoogle(_ http.ResponseWriter, r *http.Request, tx pgx.Tx, s *session) error {
	tag, err := tx.Exec(r.Context(), `DELETE FROM google_accounts WHERE person_id = $1`, s.person)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	return i.removedWay(r.Context(), tx, s, wayGoogle, "")
}

// googleOf is the account a person has linked, or nil.
func (i *identity) googleOf(ctx context.Context, person string) (*myWay, error) {
	var sealed []byte
	var at time.Time
	var last *time.Time
	err := i.DB().QueryRow(ctx, `SELECT email_sealed, created_at, used_at FROM google_accounts WHERE person_id = $1`, person).Scan(&sealed, &at, &last)
	if err != nil {
		return nil, ignoreNone(err)
	}
	email, err := i.Open(sealed, "google:"+person)
	return &myWay{Name: string(email), At: when(at), Used: lastly(last)}, err
}
