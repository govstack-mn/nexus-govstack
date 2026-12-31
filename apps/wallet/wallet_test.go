package main

import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blocktest"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/signin"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/catalog"
)

// The manifest is what a platform's catalogue takes in.
func TestTheManifestIsValid(t *testing.T) {
	raw, err := os.ReadFile("manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	var m catalog.Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if err := catalog.ValidateManifest(m, "1.0.0"); err != nil {
		t.Fatal(err)
	}
	if m.ID != options().ID {
		t.Errorf("the manifest is of %s and the block is %s", m.ID, options().ID)
	}
}

type m = map[string]any

const home = "https://wallet.test"

type fixture struct {
	blocktest.Block
	*block
	t                    *testing.T
	admin, issue, verify string
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	var g *block
	b := blocktest.New(t, options(), func(b *blocksdk.Block) {
		g = setup(b, config{address: home, name: "Цахим хэтэвч", issuer: "https://sso.test", clientID: "wallet", clientSecret: "s"})
	})
	f := fixture{Block: b, block: g, t: t}
	_, f.admin = b.Key(permAll)
	var issuer, verifier blocksdk.Client
	issuer, f.issue = b.Key(permIssue)
	verifier, f.verify = b.Key(permVerify)
	f.Do(200, "PUT", "/v1/types/person", f.admin, `{"name":"Хувийн мэдээлэл","nameEn":"Person","organization":"Жишээ","signIn":true,"validDays":30,"claims":[{"name":"family_name","label":"Овог"},{"name":"given_name","label":"Нэр"},{"name":"birthdate","label":"Төрсөн"},{"name":"age_over_18","label":"18 хүрсэн"}]}`)
	f.Do(200, "PUT", "/v1/types/library", f.admin, `{"client":"`+issuer.ID+`","name":"Номын сангийн карт","organization":"Жишээ номын сан","validDays":365,"claims":[{"name":"number","label":"Дугаар"},{"name":"level","label":"Түвшин"}]}`)
	f.Do(200, "PUT", "/v1/verifiers/shop", f.admin, `{"client":"`+verifier.ID+`","name":"Жишээ дэлгүүр","allowed":{"person":["age_over_18"],"library":[]},"demo":true}`)
	return f
}

func TestTheDocumentDescribesTheRoutes(t *testing.T) {
	if err := newFixture(t).CheckOpenAPI(); err != nil {
		t.Error(err)
	}
}

func read[T any](t *testing.T, raw []byte) (out T) {
	t.Helper()
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("%v: %s", err, raw)
	}
	return out
}

// form is a request of the standards.
func (f fixture) form(status int, path string, v url.Values) m {
	f.t.Helper()
	r := httptest.NewRequest("POST", path, strings.NewReader(v.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	f.Router.ServeHTTP(w, r)
	if w.Code != status {
		f.t.Fatalf("%s: %d, not %d: %s", path, w.Code, status, w.Body)
	}
	if w.Header().Get("Access-Control-Allow-Origin") != "*" {
		f.t.Errorf("%s: another wallet cannot use it", path)
	}
	return read[m](f.t, w.Body.Bytes())
}

// as is a request from the page of somebody who has signed in.
func (f fixture) as(who signin.Person, status int, method, path string) m {
	f.t.Helper()
	id := "session of " + who.Subject
	if _, err := f.DB().Exec(context.Background(), `INSERT INTO sessions (id, claims, expires_at) VALUES ($1, $2, now() + interval '1 hour') ON CONFLICT DO NOTHING`, hashed(id), f.block.Seal(encode(who), "session")); err != nil {
		f.t.Fatal(err)
	}
	r := httptest.NewRequest(method, path, nil)
	r.AddCookie(&http.Cookie{Name: "__Host-wallet-session", Value: id})
	r.Header.Set(f.people.Header, "1")
	w := httptest.NewRecorder()
	f.Router.ServeHTTP(w, r)
	if w.Code != status {
		f.t.Fatalf("%s %s: %d, not %d: %s", method, path, w.Code, status, w.Body)
	}
	return read[m](f.t, w.Body.Bytes())
}

// phone is a wallet as anybody could write one, from the standards.
type phone struct {
	fixture
	keys  []*ecdsa.PrivateKey
	cards []string
}

func newKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func (f fixture) sign(k *ecdsa.PrivateKey, kind string, withKey bool, claims any) string {
	f.t.Helper()
	o := (&jose.SignerOptions{EmbedJWK: withKey}).WithType(jose.ContentType(kind))
	s, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: k}, o)
	if err != nil {
		f.t.Fatal(err)
	}
	out, err := jwt.Signed(s).Claims(claims).Serialize()
	if err != nil {
		f.t.Fatal(err)
	}
	return out
}

func (f fixture) proof(k *ecdsa.PrivateKey, nonce string, change m) string {
	c := m{"aud": home, "iat": time.Now().Unix(), "nonce": nonce}
	for name, v := range change {
		c[name] = v
	}
	return f.sign(k, "openid4vci-proof+jwt", true, c)
}

// open reads the offer that a link has and gets the token for it.
func (f fixture) open(link, pin string) (token, kind string) {
	f.t.Helper()
	_, fragment, _ := strings.Cut(link, "#/offer?")
	q, err := url.ParseQuery(fragment)
	if err != nil {
		f.t.Fatal(err)
	}
	offer := read[struct {
		Issuer string   `json:"credential_issuer"`
		IDs    []string `json:"credential_configuration_ids"`
		Grants map[string]struct {
			Code string `json:"pre-authorized_code"`
		} `json:"grants"`
	}](f.t, f.Do(200, "GET", strings.TrimPrefix(q.Get("credential_offer_uri"), home), "", "").Body.Bytes())
	said := f.form(200, "/token", f.grant(offer.Grants[preAuth].Code, pin))
	return said["access_token"].(string), offer.IDs[0]
}

func (f fixture) grant(code, pin string) url.Values {
	v := url.Values{"grant_type": {preAuth}, "pre-authorized_code": {code}}
	if pin != "" {
		v.Set("tx_code", pin)
	}
	return v
}

func (f fixture) nonceNow() string {
	return read[m](f.t, f.Do(200, "POST", "/nonce", "", "").Body.Bytes())["c_nonce"].(string)
}

func (f fixture) fetch(status int, token, kind string, proofs ...string) *httptest.ResponseRecorder {
	return f.Do(status, "POST", "/credential", token, string(encode(m{"credential_configuration_id": kind, "proofs": m{"jwt": proofs}})))
}

func (f fixture) newPhone(link, pin string, copies int) *phone {
	f.t.Helper()
	p := &phone{fixture: f}
	token, kind := f.open(link, pin)
	nonce := f.nonceNow()
	proofs := []string{}
	for range copies {
		k := newKey(f.t)
		p.keys, proofs = append(p.keys, k), append(proofs, f.proof(k, nonce, nil))
	}
	got := read[struct {
		Credentials []struct{ Credential string }
	}](f.t, f.fetch(200, token, kind, proofs...).Body.Bytes())
	for _, c := range got.Credentials {
		p.cards = append(p.cards, c.Credential)
	}
	if len(p.cards) != copies {
		f.t.Fatalf("%d copies, not %d", len(p.cards), copies)
	}
	return p
}

// claimsOf reads a token of the block with the keys it publishes.
func (f fixture) claimsOf(token, kind string, into any) {
	f.t.Helper()
	keys := read[struct{ JWKS jose.JSONWebKeySet }](f.t, f.Do(200, "GET", "/.well-known/jwt-vc-issuer", "", "").Body.Bytes())
	if strings.Contains(f.Do(200, "GET", "/.well-known/jwt-vc-issuer", "", "").Body.String(), `"d"`) {
		f.t.Fatal("the private key is there for everybody")
	}
	p, err := jwt.ParseSigned(token, es256)
	if err != nil {
		f.t.Fatal(err)
	}
	if p.Headers[0].ExtraHeaders[jose.HeaderType] != kind {
		f.t.Errorf("it is a %v, not a %s", p.Headers[0].ExtraHeaders[jose.HeaderType], kind)
	}
	if err := p.Claims(keys.JWKS, into); err != nil {
		f.t.Fatal(err)
	}
}

type asks struct {
	Client   string `json:"client_id"`
	Nonce    string `json:"nonce"`
	State    string `json:"state"`
	Response string `json:"response_uri"`
	Query    query  `json:"dcql_query"`
}

func (f fixture) read(a asked) (q asks) {
	f.t.Helper()
	f.claimsOf(f.Do(200, "GET", "/requests/"+a.ID, "", "").Body.String(), "oauth-authz-req+jwt", &q)
	return q
}

// shows makes a presentation of copy i with only the claims that names says.
func (p *phone) shows(i int, q asks, change m, names ...string) string {
	p.t.Helper()
	parts := strings.Split(strings.TrimSuffix(p.cards[i], "~"), "~")
	out := parts[0] + "~"
	for _, d := range parts[1:] {
		raw, _ := base64.RawURLEncoding.DecodeString(d)
		if one := read[[]any](p.t, raw); slices.Contains(names, one[1].(string)) {
			out += d + "~"
		}
	}
	c := m{"aud": q.Client, "nonce": q.Nonce, "iat": time.Now().Unix(), "sd_hash": digest(out)}
	for name, v := range change {
		c[name] = v
	}
	return out + p.sign(p.keys[i], "kb+jwt", false, c)
}

func (f fixture) answer(status int, a asked, q asks, id string, card string) m {
	f.t.Helper()
	return f.form(status, "/responses/"+a.ID, url.Values{"state": {q.State}, "vp_token": {string(encode(m{id: []string{card}}))}})
}

func (f fixture) asks(claims string) asked {
	f.t.Helper()
	return read[asked](f.t, f.Do(201, "POST", "/v1/requests", f.verify, `{"verifier":"shop","purpose":"Насаа батлах","claims":`+claims+`,"returnTo":"https://shop.test/back"}`).Body.Bytes())
}

func (f fixture) result(a asked) answered {
	return read[answered](f.t, f.Do(200, "GET", "/v1/requests/"+a.ID, f.verify, "").Body.Bytes())
}

var bat = signin.Person{Subject: "bat", Name: "Бат", Family: "Дорж", Given: "Бат", Born: "1990-01-02"}

func TestSomebodyShowsTheirAgeAndNothingElse(t *testing.T) {
	f := newFixture(t)
	p := f.newPhone(f.as(bat, 200, "POST", "/app/get/person")["link"].(string), "", 3)

	var plain struct {
		credentialClaims
		Until int64 `json:"exp"`
	}
	f.claimsOf(strings.Split(p.cards[0], "~")[0], vcFormat, &plain)
	if plain.Type != home+"/types/person" || len(plain.SD) != 4 || time.Until(time.Unix(plain.Until, 0)) > 31*24*time.Hour {
		t.Errorf("%+v", plain)
	}
	if raw, _ := base64.RawURLEncoding.DecodeString(strings.Split(p.cards[0], ".")[1]); bytes.Contains(raw, []byte("1990")) || bytes.Contains(raw, []byte("birthdate")) {
		t.Errorf("what is not shown can be read: %s", raw)
	}

	a := f.asks(`{"person":["age_over_18"]}`)
	q := f.read(a)
	card := p.shows(0, q, nil, "age_over_18")
	if to := f.answer(200, a, q, "person", card)["redirect_uri"]; to != "https://shop.test/back" {
		t.Errorf("the browser goes to %v", to)
	}
	got := f.result(a)
	saw := read[[]shown](t, got.Shown)
	if got.Status != "shown" || len(saw) != 1 || len(saw[0].Claims) != 1 || saw[0].Claims["age_over_18"] != true || saw[0].Pseudonym == "" {
		t.Errorf("%+v %s", got, got.Shown)
	}
	f.answer(404, a, q, "person", card) // once only

	// The same person again with the same copy is the same; with another copy nobody can tell.
	pseudonym := func(i int) string {
		a := f.asks(`{"person":[]}`)
		q := f.read(a)
		f.answer(200, a, q, "person", p.shows(i, q, nil))
		return read[[]shown](t, f.result(a).Shown)[0].Pseudonym
	}
	if first := pseudonym(0); first != saw[0].Pseudonym || pseudonym(1) == first {
		t.Error("the pseudonym is not one for each copy")
	}
}

func TestWhatIsNotRightIsNotTaken(t *testing.T) {
	f := newFixture(t)
	p := f.newPhone(f.as(bat, 200, "POST", "/app/get/person")["link"].(string), "", 2)
	other := newKey(t)
	for name, make := range map[string]func(q asks) string{
		"for another request": func(q asks) string { return p.shows(0, q, m{"nonce": "x"}, "age_over_18") },
		"for somebody else":   func(q asks) string { return p.shows(0, q, m{"aud": "bank"}, "age_over_18") },
		"long ago":            func(q asks) string { return p.shows(0, q, m{"iat": time.Now().Add(-time.Hour).Unix()}, "age_over_18") },
		"another selection":   func(q asks) string { return p.shows(0, q, m{"sd_hash": "x"}, "age_over_18") },
		"too much":            func(q asks) string { return p.shows(0, q, nil, "age_over_18", "birthdate") },
		"too little":          func(q asks) string { return p.shows(0, q, nil) },
		"without a proof":     func(asks) string { return p.cards[0] },
		"by somebody else": func(q asks) string {
			x := *p
			x.keys = []*ecdsa.PrivateKey{other}
			return x.shows(0, q, nil, "age_over_18")
		},
		"with a changed claim": func(q asks) string {
			x := *p
			x.cards = []string{strings.Split(p.cards[0], "~")[0] + "~" + b64([]byte(`["c2FsdA","age_over_18",true]`)) + "~"}
			return x.shows(0, q, nil, "age_over_18")
		},
		"signed by somebody else": func(q asks) string {
			x := *p
			c := m{"iss": home, "vct": home + "/types/person", "exp": time.Now().Add(time.Hour).Unix(), "_sd_alg": "sha-256", "cnf": m{"jwk": jose.JSONWebKey{Key: p.keys[0].Public()}}}
			x.cards = []string{f.sign(other, vcFormat, false, c) + "~"}
			return x.shows(0, q, nil)
		},
	} {
		a := f.asks(`{"person":["age_over_18"]}`)
		q := f.read(a)
		f.answer(400, a, q, "person", make(q))
		if got := f.result(a); got.Status != "failed" || got.Why == "" || string(got.Shown) != "null" {
			t.Errorf("%s: %+v", name, got)
		}
	}

	a := f.asks(`{"person":["age_over_18"]}`)
	q := f.read(a)
	f.form(400, "/responses/"+a.ID, url.Values{"state": {"x"}, "error": {"access_denied"}})
	f.form(200, "/responses/"+a.ID, url.Values{"state": {q.State}, "error": {"access_denied"}})
	if got := f.result(a); got.Status != "refused" {
		t.Errorf("%+v", got)
	}

	// Whoever lost their phone takes everything back.
	if n := f.as(bat, 200, "POST", "/app/lost")["revoked"]; n != 1.0 {
		t.Errorf("%v were revoked", n)
	}
	a = f.asks(`{"person":["age_over_18"]}`)
	q = f.read(a)
	f.answer(400, a, q, "person", p.shows(1, q, nil, "age_over_18"))
	if got := f.result(a); got.Why != "the credential was revoked" {
		t.Errorf("%+v", got)
	}
	var plain credentialClaims
	f.claimsOf(strings.Split(p.cards[1], "~")[0], vcFormat, &plain)
	var list struct {
		Status struct {
			Bits int
			List string `json:"lst"`
		} `json:"status_list"`
	}
	f.claimsOf(f.Do(200, "GET", strings.TrimPrefix(plain.Status.List.URI, home), "", "").Body.String(), "statuslist+jwt", &list)
	packed, _ := base64.RawURLEncoding.DecodeString(list.Status.List)
	z, err := zlib.NewReader(bytes.NewReader(packed))
	if err != nil {
		t.Fatal(err)
	}
	bits, _ := io.ReadAll(z)
	at, on := plain.Status.List.Place, 0
	for _, b := range bits {
		for ; b != 0; b &= b - 1 {
			on++
		}
	}
	if bits[at/8]>>(at%8)&1 != 1 || on != 2 || len(bits) != listSize/8 {
		t.Errorf("%d are revoked", on)
	}
	f.Do(404, "GET", "/status/9", "", "")
}

func TestAnOrganizationIssues(t *testing.T) {
	f := newFixture(t)
	offer := func() offered {
		return read[offered](t, f.Do(201, "POST", "/v1/offers", f.issue, `{"type":"library","claims":{"number":"A-7","level":2}}`).Body.Bytes())
	}
	f.Do(400, "POST", "/v1/offers", f.issue, `{"type":"library","claims":{"number":"A-7"}}`)
	f.Do(400, "POST", "/v1/offers", f.issue, `{"type":"library","claims":{"number":"A-7","level":2,"more":1}}`)
	f.Do(404, "POST", "/v1/offers", f.issue, `{"type":"person","claims":{}}`) // people get that one themselves
	f.Do(403, "POST", "/v1/offers", f.verify, `{"type":"library","claims":{}}`)
	_, stranger := f.Key(permIssue)
	f.Do(404, "POST", "/v1/offers", stranger, `{"type":"library","claims":{"number":"A-7","level":2}}`)

	o := offer()
	_, code, _ := strings.Cut(o.Link, url.QueryEscape("/offers/"))
	f.form(400, "/token", f.grant(code, ""))
	for range mostTries {
		if said := f.form(400, "/token", f.grant(code, "abc")); said["error"] != "invalid_grant" {
			t.Errorf("%v", said)
		}
	}
	f.form(400, "/token", f.grant(code, o.PIN)) // guessed too often
	if s := f.Do(200, "GET", "/v1/offers/"+o.ID, f.issue, "").Body.String(); !strings.Contains(s, `"over"`) {
		t.Error(s)
	}
	f.Do(404, "GET", "/v1/offers/"+o.ID, stranger, "")

	o = offer()
	token, kind := f.open(o.Link, o.PIN)
	k := newKey(t)
	nonce := f.nonceNow()
	for name, proof := range map[string]string{
		"for another issuer": f.proof(k, nonce, m{"aud": "https://other.test"}),
		"old":                f.proof(k, nonce, m{"iat": time.Now().Add(-time.Hour).Unix()}),
		"without its key":    f.sign(k, "openid4vci-proof+jwt", false, m{"aud": home, "iat": time.Now().Unix(), "nonce": nonce}),
		"another token":      f.sign(k, "JWT", true, m{"aud": home, "iat": time.Now().Unix(), "nonce": nonce}),
	} {
		if said := f.fetch(400, token, kind, proof).Body.String(); !strings.Contains(said, "invalid_proof") {
			t.Errorf("%s: %s", name, said)
		}
	}
	if said := f.fetch(400, token, kind, f.proof(k, "made-up", nil)).Body.String(); !strings.Contains(said, "invalid_nonce") {
		t.Error(said)
	}
	f.fetch(401, "x", kind, f.proof(k, nonce, nil))
	f.fetch(400, token, kind, f.proof(k, nonce, nil), f.proof(k, nonce, nil)) // one key twice
	f.fetch(200, token, kind, f.proof(k, nonce, nil))
	f.fetch(401, token, kind, f.proof(k, f.nonceNow(), nil)) // once only
	var kept int
	if err := f.DB().QueryRow(context.Background(), `SELECT count(claims) FROM offers WHERE id = $1`, o.ID).Scan(&kept); err != nil || kept != 0 {
		t.Errorf("what the credential says is still kept: %d %v", kept, err)
	}

	o = offer()
	p := f.newPhone(o.Link, o.PIN, 1)
	if s := f.Do(200, "POST", "/v1/offers/"+o.ID+"/revoke", f.issue, "").Body.String(); !strings.Contains(s, `"revoked"`) {
		t.Error(s)
	}
	a := f.asks(`{"library":[]}`)
	q := f.read(a)
	f.answer(400, a, q, "library", p.shows(0, q, nil))
}

func TestAVerifierAsksOnlyForWhatItMay(t *testing.T) {
	f := newFixture(t)
	for body, status := range map[string]int{
		`{"verifier":"shop","purpose":"x","claims":{"person":["birthdate"]}}`:                        403,
		`{"verifier":"shop","purpose":"x","claims":{"library":["number"]}}`:                          403,
		`{"verifier":"shop","purpose":"x","claims":{}}`:                                              400,
		`{"verifier":"shop","purpose":"","claims":{"library":[]}}`:                                   400,
		`{"verifier":"shop","purpose":"x","claims":{"library":[]},"returnTo":"javascript:alert(1)"}`: 400,
		`{"verifier":"other","purpose":"x","claims":{"library":[]}}`:                                 404,
	} {
		f.Do(status, "POST", "/v1/requests", f.verify, body)
	}
	_, stranger := f.Key(permVerify)
	f.Do(404, "POST", "/v1/requests", stranger, `{"verifier":"shop","purpose":"x","claims":{"library":[]}}`)
	f.Do(404, "GET", "/v1/requests/"+f.asks(`{"library":[]}`).ID, stranger, "")
	f.Do(400, "PUT", "/v1/verifiers/new", f.admin, `{"name":"x","allowed":{"person":["salary"]}}`)
	f.Do(403, "PUT", "/v1/verifiers/new", f.verify, `{"name":"x","allowed":{"person":[]}}`)
	f.Do(400, "PUT", "/v1/types/new", f.admin, `{"name":"x","organization":"y","validDays":1,"claims":[{"name":"cnf","label":"z"}]}`)
	f.Do(400, "PUT", "/v1/types/new", f.admin, `{"name":"x","organization":"y","validDays":1,"signIn":true,"claims":[{"name":"salary","label":"z"}]}`)

	var trust struct {
		Types     []struct{ VCT string } `json:"types"`
		Verifiers []asker                `json:"verifiers"`
	}
	f.claimsOf(f.Do(200, "GET", "/.well-known/wallet-trust", "", "").Body.String(), "wallet-trust+jwt", &trust)
	if len(trust.Types) != 2 || len(trust.Verifiers) != 1 || trust.Verifiers[0].Client != "" {
		t.Errorf("%+v", trust)
	}

	// Anybody may try the one that is for trying, and sees only their own.
	r := httptest.NewRequest("POST", "/app/try/shop", nil)
	r.Header.Set(f.people.Header, "1")
	w := httptest.NewRecorder()
	f.Router.ServeHTTP(w, r)
	a := read[asked](t, w.Body.Bytes())
	if w.Code != 200 || a.Key == "" || len(a.QR) < 21 || len(a.QR) != len(a.QR[0]) {
		t.Fatalf("%d %+v", w.Code, a)
	}
	f.Do(200, "GET", "/app/tried/"+a.ID+"?key="+a.Key, "", "")
	f.Do(404, "GET", "/app/tried/"+a.ID+"?key=x", "", "")
	f.Do(403, "POST", "/app/try/shop", "", "")
	f.Do(200, "GET", "/v1/report", f.admin, "")
	if err := f.forget(context.Background()); err != nil {
		t.Error(err)
	}
}

func TestSomebodyOfWhomTheSignInKnowsLittle(t *testing.T) {
	f := newFixture(t)
	f.as(signin.Person{Subject: "x", Name: "X"}, 409, "POST", "/app/get/person")
	young := bat
	young.Subject, young.Born = "young", time.Now().AddDate(-18, 0, 1).Format(time.DateOnly)
	p := f.newPhone(f.as(young, 200, "POST", "/app/get/person")["link"].(string), "", 1)
	a := f.asks(`{"person":["age_over_18"]}`)
	q := f.read(a)
	f.answer(200, a, q, "person", p.shows(0, q, nil, "age_over_18"))
	if got := read[[]shown](t, f.result(a).Shown); got[0].Claims["age_over_18"] != false {
		t.Errorf("%+v", got)
	}
}
