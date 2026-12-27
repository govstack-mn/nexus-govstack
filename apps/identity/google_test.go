package main

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

// fakeGoogle gives an ID token for every code: the code is the account.
type fakeGoogle struct {
	*httptest.Server
	t      *testing.T
	key    *rsa.PrivateKey
	signer *rsa.PrivateKey // another's, for a forged token
	change fields          // to the claims
	nonce  string          // of the last question
	proof  string          // its code_challenge
}

func (w *world) withGoogle() *fakeGoogle {
	w.t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		w.t.Fatal(err)
	}
	g := &fakeGoogle{t: w.t, key: key, signer: key}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /keys", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: key.Public(), KeyID: "k", Algorithm: "RS256", Use: "sig"}}})
	})
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		if r.PostFormValue("client_secret") != "s" || challengeOf(r.PostFormValue("code_verifier")) != g.proof || r.PostFormValue("redirect_uri") != issuer+googlePath {
			w.WriteHeader(400)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		claims := fields{"iss": "https://accounts.google.com", "aud": "id", "sub": r.PostFormValue("code"), "exp": time.Now().Add(time.Hour).Unix(),
			"nonce": g.nonce, "email": r.PostFormValue("code") + "@gmail.com", "email_verified": true}
		for k, v := range g.change {
			claims[k] = v
		}
		signer, _ := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: g.signer}, (&jose.SignerOptions{}).WithHeader("kid", "k"))
		token, _ := jwt.Signed(signer).Claims(map[string]any(claims)).Serialize()
		_ = json.NewEncoder(w).Encode(fields{"id_token": token})
	})
	g.Server = httptest.NewServer(mux)
	w.t.Cleanup(g.Close)
	w.i.google = google{id: "id", secret: "s", authorize: "https://accounts.google.com/o/oauth2/v2/auth", token: g.URL + "/token", keys: g.URL + "/keys"}
	return g
}

// through asks at path and answers as the account does. It gives the answer
// that was sent, to be sent again.
func (g *fakeGoogle) through(j *jar, path, transaction, account string) (int, fields) {
	j.t.Helper()
	asked := j.send("POST", path, nil, fields{"transactionId": transaction})
	if asked.Code != 200 {
		return asked.Code, nil
	}
	to, err := url.Parse(j.parse(asked).text("goto"))
	if err != nil {
		j.t.Fatal(err)
	}
	q := to.Query()
	if q.Get("redirect_uri") != issuer+googlePath || q.Get("code_challenge_method") != "S256" {
		j.t.Errorf("Google is asked %v", q)
	}
	g.nonce, g.proof = q.Get("nonce"), q.Get("code_challenge")
	answer := fields{"transactionId": transaction, "state": q.Get("state"), "code": account}
	return j.send("POST", path, nil, answer).Code, answer
}

func TestALinkedGoogleAccountSignsInWhereItWillDo(t *testing.T) {
	w := newWorld(t)
	w.levelled("news", levelLow)
	w.levelled("mail", levelSubstantial)
	low := url.Values{"acr_values": {"low"}}
	j := w.newJar()
	if page := j.open("news", low); strings.Contains(page.Body.String(), `id="google"`) || j.send("POST", "/authorize/google", nil, fields{"transactionId": transactionOn(page)}).Code != 404 {
		t.Error("Google is offered without a client")
	}
	g := w.withGoogle()
	link := func(j *jar, account string) int { code, _ := g.through(j, "/me/google", "", account); return code }
	enter := func(client, account string) int {
		n := w.newJar()
		code, _ := g.through(n, "/authorize/google", transactionOn(n.open(client, low)), account)
		return code
	}

	if code := link(j, "bat"); code != 403 {
		t.Errorf("a stranger links an account: %d", code)
	}
	j.me()
	w.exec(`UPDATE sessions SET authenticated_at = now() - interval '11 minutes'`)
	if code := link(j, "bat"); code != 403 {
		t.Errorf("an account is linked long after the e-ID: %d", code)
	}
	w.exec(`UPDATE sessions SET authenticated_at = now()`)
	if code := enter("news", "bat"); code != 403 {
		t.Errorf("an account nobody linked: %d", code)
	}
	code, answer := g.through(j, "/me/google", "", "bat")
	if code != 204 {
		t.Fatalf("the account was not linked: %d", code)
	}
	if code := j.send("POST", "/me/google", nil, answer).Code; code != 403 {
		t.Errorf("the same answer again: %d", code)
	}
	if page := j.send("GET", "/me", nil, nil).Body.String(); !strings.Contains(page, "bat@gmail.com") || strings.Contains(page, `id="add-google"`) {
		t.Error("the page does not show the account")
	}
	if w.count(`SELECT count(*) FROM google_accounts WHERE position('bat'::bytea IN email_sealed) = 0 AND position('bat'::bytea IN subject_print) = 0`) != 1 {
		t.Error("what is kept can be read")
	}

	n := w.newJar()
	page := n.open("news", low)
	if !strings.Contains(page.Body.String(), `id="google"`) {
		t.Error("the page does not offer Google")
	}
	if code, _ := g.through(n, "/authorize/google", transactionOn(page), "bat"); code != 204 {
		t.Fatalf("the account did not sign in: %d", code)
	}
	if s := n.page(page, "/authorize/status", fields{}).text("status"); s != "consent" {
		t.Fatalf("the page says %s", s)
	}
	to, _ := url.Parse(n.page(page, "/authorize/consent", fields{"accept": true, "claims": []string{"name"}}).text("goto"))
	if c := w.claimsOf(w.redeem(200, "news", to.Query().Get("code"), nil, clientSecret).text("id_token")); c["acr"] != levelLow {
		t.Errorf("the ID token says %v", c["acr"])
	}
	if code := link(n, "other"); code != 403 {
		t.Errorf("a sign-in by Google links an account: %d", code)
	}

	if page := n.open("mail", low); strings.Contains(page.Body.String(), `id="google"`) {
		t.Error("Google is offered where it is not enough")
	}
	if code := enter("mail", "bat"); code != 403 {
		t.Errorf("Google was enough where it is not: %d", code)
	}

	// Whoever starts a sign-in ends it, with their own question.
	a, b := w.newJar(), w.newJar()
	pageA, pageB := a.open("news", low), b.open("news", low)
	_, theirs := g.through(a, "/authorize/google", transactionOn(pageA), "nobody")
	b.send("POST", "/authorize/google", nil, fields{"transactionId": transactionOn(pageB)})
	theirs["transactionId"], theirs["code"] = transactionOn(pageB), "bat"
	if code := b.send("POST", "/authorize/google", nil, theirs).Code; code != 403 {
		t.Errorf("the state of another sign-in: %d", code)
	}

	for name, change := range map[string]fields{
		"another issuer": {"iss": "https://evil.example"}, "another client": {"aud": "other"}, "too late": {"exp": time.Now().Add(-time.Hour).Unix()},
		"another nonce": {"nonce": "x"}, "no verified address": {"email_verified": false},
	} {
		g.change = change
		if code := enter("news", "bat"); code != 403 {
			t.Errorf("%s: %d", name, code)
		}
	}
	g.change = nil
	g.signer, _ = rsa.GenerateKey(rand.Reader, 2048)
	if code := enter("news", "bat"); code != 403 {
		t.Errorf("a forged token: %d", code)
	}
	g.signer = g.key

	// The account is one person's, and lasts as long as the proof behind it.
	w.provider.who = &evidence{id: "somebody else", attributes: map[string]string{"name": "Өөр Хүн"}}
	other := w.newJar()
	form := other.send("GET", "/me/sign-in", nil, nil)
	other.page(form, "/authorize/start", fields{})
	other.page(form, "/authorize/status", fields{})
	if code := link(other, "bat"); code != 409 {
		t.Errorf("somebody else links the same account: %d", code)
	}
	w.exec(`UPDATE people SET proved_at = now() - interval '91 days' WHERE kept IS NOT NULL`)
	if code := enter("news", "bat"); code != 403 {
		t.Errorf("after 91 days: %d", code)
	}
	w.exec(`UPDATE people SET proved_at = now() WHERE kept IS NOT NULL`)
	if code := enter("news", "bat"); code != 204 {
		t.Errorf("before that: %d", code)
	}
	j.press("/me/google/remove", nil)
	if code := enter("news", "bat"); code != 403 {
		t.Errorf("a removed account: %d", code)
	}
	if w.count(`SELECT count(*) FROM people WHERE kept IS NOT NULL OR proved_at IS NOT NULL`) != 0 {
		t.Error("the person's data stayed after the last way was removed")
	}
}

func TestGoogleTakesBothSettingsOrNone(t *testing.T) {
	t.Setenv("IDENTITY_GOOGLE_CLIENT_ID", "id")
	if _, err := googleFromEnv(); err == nil {
		t.Error("an id without a secret was taken")
	}
	t.Setenv("IDENTITY_GOOGLE_CLIENT_SECRET", "s")
	if g, err := googleFromEnv(); err != nil || !g.on() {
		t.Error("both were not taken")
	}
}
