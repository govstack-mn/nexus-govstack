package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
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
		if r.PostFormValue("client_secret") != "s" || challengeOf(r.PostFormValue("code_verifier")) != g.proof || r.PostFormValue("redirect_uri") != issuer+"/auth/google/callback" {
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
	w.t.Setenv("IDENTITY_GOOGLE_CLIENT_ID", "id")
	w.t.Setenv("IDENTITY_GOOGLE_CLIENT_SECRET", "s")
	if w.i.accounts, err = providersFromEnv(); err != nil {
		w.t.Fatal(err)
	}
	w.i.accounts[0].token, w.i.accounts[0].keys = g.URL+"/token", g.URL+"/keys"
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
	if q.Get("redirect_uri") != issuer+"/auth/google/callback" || q.Get("code_challenge_method") != "S256" {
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
	if page := j.open("news", low); strings.Contains(page.Body.String(), `data-provider="google"`) || j.send("POST", "/authorize/accounts/google", nil, fields{"transactionId": transactionOn(page)}).Code != 404 {
		t.Error("Google is offered without a client")
	}
	g := w.withGoogle()
	const waits = 0 // for the e-ID
	link := func(j *jar, account string) int {
		code, _ := g.through(j, "/me/accounts/google", "", account)
		return code
	}
	enter := func(client, account string) int {
		n := w.newJar()
		page := n.open(client, low)
		code, _ := g.through(n, "/authorize/accounts/google", transactionOn(page), account)
		if code == 204 && n.page(page, "/authorize/status", fields{}).text("status") == "none" {
			return waits
		}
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
	if code := enter("news", "bat"); code != waits {
		t.Errorf("an account nobody linked: %d", code)
	}
	code, answer := g.through(j, "/me/accounts/google", "", "bat")
	if code != 204 {
		t.Fatalf("the account was not linked: %d", code)
	}
	if code := j.send("POST", "/me/accounts/google", nil, answer).Code; code != 403 {
		t.Errorf("the same answer again: %d", code)
	}
	if page := j.my("/ways"); !strings.Contains(page, "bat@gmail.com") || strings.Contains(page, `data-provider="google"`) {
		t.Error("the page does not show the account")
	}
	if w.count(`SELECT count(*) FROM accounts WHERE position('bat'::bytea IN label_sealed) = 0 AND position('bat'::bytea IN subject_print) = 0`) != 1 {
		t.Error("what is kept can be read")
	}

	n := w.newJar()
	page := n.open("news", low)
	if !strings.Contains(page.Body.String(), `data-provider="google"`) {
		t.Error("the page does not offer Google")
	}
	if code, _ := g.through(n, "/authorize/accounts/google", transactionOn(page), "bat"); code != 204 {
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

	if page := n.open("mail", low); strings.Contains(page.Body.String(), `data-provider="google"`) {
		t.Error("Google is offered where it is not enough")
	}
	if code := enter("mail", "bat"); code != 403 {
		t.Errorf("Google was enough where it is not: %d", code)
	}

	// Whoever starts a sign-in ends it, with their own question.
	a, b := w.newJar(), w.newJar()
	pageA, pageB := a.open("news", low), b.open("news", low)
	_, theirs := g.through(a, "/authorize/accounts/google", transactionOn(pageA), "nobody")
	b.send("POST", "/authorize/accounts/google", nil, fields{"transactionId": transactionOn(pageB)})
	theirs["transactionId"], theirs["code"] = transactionOn(pageB), "bat"
	if code := b.send("POST", "/authorize/accounts/google", nil, theirs).Code; code != 403 {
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
	if code := enter("news", "bat"); code != waits {
		t.Errorf("after 91 days: %d", code)
	}
	w.exec(`UPDATE people SET proved_at = now() WHERE kept IS NOT NULL`)
	if code := enter("news", "bat"); code != 204 {
		t.Errorf("before that: %d", code)
	}
	id := w.one(`SELECT id::text FROM accounts`)
	other.press("/me/accounts/remove", url.Values{"account": {id}})
	if w.count(`SELECT count(*) FROM accounts`) != 1 {
		t.Error("somebody else removed the account")
	}
	j.press("/me/accounts/remove", url.Values{"account": {id}})
	if code := enter("news", "bat"); code != waits {
		t.Errorf("a removed account: %d", code)
	}
	if w.count(`SELECT count(*) FROM people WHERE kept IS NOT NULL OR proved_at IS NOT NULL`) != 0 {
		t.Error("the person's data stayed after the last way was removed")
	}
}

// The first time, an account is linked by the e-ID of whoever says it is theirs.
func TestAnAccountIsLinkedByTheEIDTheFirstTime(t *testing.T) {
	w := newWorld(t)
	w.levelled("news", levelLow)
	g := w.withGoogle()
	low := url.Values{"acr_values": {"low"}}
	j := w.newJar()
	page := j.open("news", low)
	at := transactionOn(page)
	post := func(path string, body fields) int {
		body["transactionId"] = at
		return j.send("POST", path, nil, body).Code
	}
	again := func() string {
		return j.send("GET", "/authorize/continue?transaction="+at, nil, nil).Body.String()
	}
	if code := post("/authorize/link", fields{"accept": true}); code != 409 {
		t.Errorf("nothing waits: %d", code)
	}
	if code, _ := g.through(j, "/authorize/accounts/google", at, "bat"); code != 204 {
		t.Fatalf("the account does not wait: %d", code)
	}
	if html := again(); !strings.Contains(html, texts["mn"]["linkTitle"]) || !strings.Contains(html, "bat@gmail.com") || strings.Contains(html, "data-provider") {
		t.Error("the page does not say what is linked")
	}
	if w.count(`SELECT count(*) FROM transactions WHERE position('bat'::bytea IN linking) > 0`) != 0 {
		t.Error("what waits can be read")
	}
	if code := post("/authorize/start", fields{"individualId": person}); code != 403 {
		t.Errorf("the e-ID was asked before the person agreed: %d", code)
	}

	// A phone that was asked about one account does not link another.
	post("/authorize/link", fields{"accept": true})
	if post("/authorize/start", fields{"individualId": person}); w.provider.text != "Google бүртгэл холбох: bat***@gmail.com" {
		t.Errorf("the phone shows %q", w.provider.text)
	}
	g.through(j, "/authorize/accounts/google", at, "thief")
	post("/authorize/link", fields{"accept": true})
	if s := j.page(page, "/authorize/status", fields{}).text("status"); s != "consent" {
		t.Errorf("the page says %s", s)
	}
	if w.count(`SELECT count(*) FROM accounts`) != 0 {
		t.Fatal("an account was linked that the phone did not name")
	}

	link := func(account string, accept bool) (*jar, tree) {
		j = w.newJar()
		page = j.open("news", low)
		at = transactionOn(page)
		g.through(j, "/authorize/accounts/google", at, account)
		post("/authorize/link", fields{"accept": accept})
		post("/authorize/start", fields{"individualId": person})
		return j, j.page(page, "/authorize/status", fields{})
	}
	if link("bat", false); w.count(`SELECT count(*) FROM accounts`) != 0 || w.provider.text != "news" {
		t.Errorf("an account was linked that its person refused; the phone shows %q", w.provider.text)
	}
	if _, s := link("bat", true); s.text("status") != "consent" {
		t.Errorf("the page says %v", s.v)
	}
	if w.count(`SELECT count(*) FROM accounts`) != 1 || w.count(`SELECT count(*) FROM transactions t JOIN attempts a ON a.transaction_hash = t.hash WHERE a.status = 'approved' AND t.expires_at > now() AND a.linking IS NOT NULL`) != 0 {
		t.Fatal("the account was not linked, or still waits")
	}
	// The sign-in itself was one with the e-ID.
	to, _ := url.Parse(j.page(page, "/authorize/consent", fields{"accept": true, "claims": []string{"name"}}).text("goto"))
	if c := w.claimsOf(w.redeem(200, "news", to.Query().Get("code"), nil, clientSecret).text("id_token")); c["acr"] != levelHigh {
		t.Errorf("the ID token says %v", c["acr"])
	}
	if html := j.my("/ways"); !strings.Contains(html, "bat@gmail.com") {
		t.Error("the person's page does not show the account")
	}
	asks := w.provider.asks
	n := w.newJar()
	next := n.open("news", low)
	g.through(n, "/authorize/accounts/google", transactionOn(next), "bat")
	if s := n.page(next, "/authorize/status", fields{}); s.text("status") != "done" && s.text("status") != "consent" || w.provider.asks != asks {
		t.Errorf("the second time the page says %v", s.v)
	}
	// Another account of the same person is one more way.
	if link("dorj", true); w.count(`SELECT count(*) FROM accounts`) != 2 {
		t.Error("a second account was not linked")
	}

	// One who has closed their access has nothing linked.
	j.press("/me/close", nil)
	if link("third", true); w.count(`SELECT count(*) FROM accounts`) != 2 {
		t.Error("an account was linked to one who has closed their access")
	}
}

// The other providers, by what each does its own way.
func TestTheOtherProviders(t *testing.T) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	for name, value := range map[string]string{"FACEBOOK_CLIENT_ID": "fb", "FACEBOOK_CLIENT_SECRET": "s", "X_CLIENT_ID": "x", "X_CLIENT_SECRET": "s",
		"APPLE_CLIENT_ID": "mn.dgov.sso", "APPLE_TEAM_ID": "team", "APPLE_KEY_ID": "kid",
		"APPLE_PRIVATE_KEY": `-----BEGIN PRIVATE KEY-----\n` + base64.StdEncoding.EncodeToString(der) + `\n-----END PRIVATE KEY-----`} {
		t.Setenv("IDENTITY_"+name, value)
	}
	w := newWorld(t)
	w.levelled("news", levelLow)
	var err error
	if w.i.accounts, err = providersFromEnv(); err != nil || len(w.i.accounts) != 3 {
		t.Fatal(err, len(w.i.accounts))
	}
	signer, _ := rsa.GenerateKey(rand.Reader, 2048)
	nonce := ""
	mux := http.NewServeMux()
	mux.HandleFunc("POST /{provider}/token", func(w http.ResponseWriter, r *http.Request) {
		is := r.PathValue("provider")
		id, given, _ := r.BasicAuth()
		if is != "x" {
			id, given = r.PostFormValue("client_id"), r.PostFormValue("client_secret")
		}
		if is == "apple" {
			var c jwt.Claims
			if token, err := jwt.ParseSigned(given, []jose.SignatureAlgorithm{jose.ES256}); err == nil && token.Claims(key.Public(), &c) == nil && token.Headers[0].KeyID == "kid" &&
				c.Issuer == "team" && c.Subject == id && c.Audience.Contains(appleIssuer) {
				given = "s"
			}
		}
		if given != "s" || r.PostFormValue("code") != "c" || r.PostFormValue("redirect_uri") != issuer+"/auth/"+is+"/callback" {
			w.WriteHeader(400)
			return
		}
		sign, _ := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: signer}, (&jose.SignerOptions{}).WithHeader("kid", "k"))
		token, _ := jwt.Signed(sign).Claims(map[string]any{"iss": appleIssuer, "aud": id, "sub": "a1", "nonce": nonce, "exp": time.Now().Add(time.Hour).Unix(), "email": "bat@icloud.com", "email_verified": "true"}).Serialize()
		_ = json.NewEncoder(w).Encode(fields{"access_token": "at", "id_token": token})
	})
	mux.HandleFunc("GET /keys", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: signer.Public(), KeyID: "k", Algorithm: "RS256", Use: "sig"}}})
	})
	mux.HandleFunc("GET /{provider}/me", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Header.Get("Authorization") != "Bearer at":
			w.WriteHeader(401)
		case r.PathValue("provider") == "x":
			_, _ = w.Write([]byte(`{"data":{"id":"1","name":"Бат","username":"bat_x"}}`))
		case r.FormValue("appsecret_proof") == "":
			w.WriteHeader(400)
		default:
			_, _ = w.Write([]byte(`{"id":"1","name":"Бат Болд"}`))
		}
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	want := map[string]string{"apple": "bat@icloud.com", "facebook": "Бат Болд", "x": "@bat_x"}
	phone := map[string]string{"apple": "Apple бүртгэл холбох: bat***@icloud.com", "facebook": "Facebook бүртгэл холбох: Бат***", "x": "X бүртгэл холбох: @ba***"}
	for _, p := range w.i.accounts {
		p.token, p.keys, p.profile = server.URL+"/"+p.Key+"/token", map[bool]string{true: server.URL + "/keys"}[p.keys != ""], server.URL+"/"+p.Key+"/me"
		j := w.newJar()
		page := j.open("news", url.Values{"acr_values": {"low"}})
		at, path := transactionOn(page), "/authorize/accounts/"+p.Key
		to, _ := url.Parse(j.page(page, path, fields{}).text("goto"))
		nonce = to.Query().Get("nonce")
		if other := map[string]string{"apple": "x", "x": "facebook", "facebook": "apple"}[p.Key]; j.send("POST", "/authorize/accounts/"+other, nil, fields{"transactionId": at, "state": to.Query().Get("state"), "code": "c"}).Code != 403 {
			t.Errorf("%s took the answer of %s", other, p.Key)
		}
		to, _ = url.Parse(j.page(page, path, fields{}).text("goto"))
		nonce = to.Query().Get("nonce")
		if code := j.send("POST", path, nil, fields{"transactionId": at, "state": to.Query().Get("state"), "code": "c"}).Code; code != 204 {
			t.Fatalf("%s: %d", p.Key, code)
		}
		j.send("POST", "/authorize/link", nil, fields{"transactionId": at, "accept": true})
		j.page(page, "/authorize/start", fields{"individualId": person})
		if s := j.page(page, "/authorize/status", fields{}); s.text("status") == "consent" { // the next time they agreed already
			j.page(page, "/authorize/consent", fields{"accept": true, "claims": []string{"name"}})
		}
		if w.provider.text != phone[p.Key] {
			t.Errorf("the phone shows %q", w.provider.text)
		}
		if !strings.Contains(j.my("/ways"), want[p.Key]) {
			t.Errorf("%s is not on the person's page", p.Key)
		}
	}

	// Apple comes back with a form, and any other site may send one.
	j := w.newJar()
	rec := j.send("POST", "/auth/apple/callback", url.Values{"state": {"s"}, "code": {"c"}, "user": {"{}"}}, nil)
	if rec.Code != 303 || rec.Header().Get("Location") != "/auth/apple/callback?code=c&state=s" {
		t.Errorf("Apple's form: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	if code := j.send("GET", "/auth/nobody/callback", nil, nil).Code; code != 404 {
		t.Errorf("a provider there is not: %d", code)
	}
}

func TestAProviderTakesAllItsSettingsOrNone(t *testing.T) {
	t.Setenv("IDENTITY_GOOGLE_CLIENT_ID", "id")
	if _, err := providersFromEnv(); err == nil {
		t.Error("an id without a secret was taken")
	}
	t.Setenv("IDENTITY_GOOGLE_CLIENT_SECRET", "s")
	if all, err := providersFromEnv(); err != nil || len(all) != 1 {
		t.Error("both were not taken")
	}
	for _, name := range []string{"CLIENT_ID", "TEAM_ID", "KEY_ID", "PRIVATE_KEY"} {
		t.Setenv("IDENTITY_APPLE_"+name, "x")
	}
	if _, err := providersFromEnv(); err == nil {
		t.Error("a key that is none was taken")
	}
}
