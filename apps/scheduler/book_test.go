package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/signin"
	"github.com/jackc/pgx/v5/pgconn"
)

type tag = pgconn.CommandTag

const officeJSON = `{"name":"Жишээ үйлчилгээний төв","nameEn":"Example centre","address":"Улаанбаатар","open":true,"organizer":{"name":"Ахлах","email":"boss@example.mn"},
	"windows":[{"key":"w1","name":"1-р цонх","nameEn":"Window 1","hours":[{"day":1,"from":"09:00","to":"10:00"}]},{"key":"w2","name":"2-р цонх","hours":[{"day":1,"from":"09:00","to":"10:00"}]}],
	"services":[{"key":"passport","name":"Паспорт захиалах","nameEn":"Order a passport","minutes":20,"bring":["Хуучин паспорт"]},{"key":"stamp","name":"Лавлагаа","minutes":30,"windows":["w2"],"perPerson":2}]CLOSED}`

func (f fixture) office(closed string) {
	f.Do(200, "PUT", "/v1/offices/centre", f.key, strings.Replace(officeJSON, "CLOSED", closed, 1))
}

// as is a request from the page of somebody who has signed in.
func (f fixture) as(who string, status int, method, path, body string) m {
	f.t.Helper()
	id := "session of " + who
	f.sql(`INSERT INTO sessions (id, claims, expires_at) VALUES ($1, $2, now() + interval '1 hour') ON CONFLICT DO NOTHING`, hashed(id), f.block.Seal(encode(signin.Person{Subject: who, Name: who, Email: who + "@example.mn"}), "session"))
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.AddCookie(&http.Cookie{Name: "scheduler-session", Value: id})
	r.Header.Set(f.people.Header, "1")
	w := httptest.NewRecorder()
	f.Router.ServeHTTP(w, r)
	if w.Code != status {
		f.t.Errorf("%s %s: %d, not %d: %s", method, path, w.Code, status, w.Body)
	}
	out := m{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return out
}

func (f fixture) freeAt(service string, day time.Time) []string {
	f.t.Helper()
	var said struct {
		Days []struct {
			Day   string
			Times []string
		}
	}
	f.must(json.Unmarshal(f.Do(200, "GET", "/book/offices/centre/"+service+"/times", "", "").Body.Bytes(), &said))
	for _, d := range said.Days {
		if d.Day == day.Format(time.DateOnly) {
			return d.Times
		}
	}
	f.t.Fatalf("%s is not among the days", day)
	return nil
}

func wish(service string, at time.Time) string {
	return `{"office":"centre","service":"` + service + `","start":"` + at.Format("2006-01-02T15:04") + `","email":"p@example.mn"}`
}

func TestPeopleBookATime(t *testing.T) {
	f := newFixture(t)
	post := f.messaging()
	f.office("")
	monday := weekday(1, 9, 0)
	if free := f.freeAt("passport", monday); strings.Join(free, " ") != "09:00 09:20 09:40" {
		t.Fatalf("free: %v", free)
	}
	f.Do(401, "GET", "/book/bookings", "", "")
	made := f.as("bat", 201, "POST", "/book/bookings", wish("passport", monday))
	if made["status"] != "confirmed" || len(made["code"].(string)) != 6 || made["office"] != "Жишээ үйлчилгээний төв" {
		t.Errorf("made %v", made)
	}
	if said := f.as("bat", 409, "POST", "/book/bookings", wish("passport", monday.Add(20*time.Minute))); said["code"] != "LIMIT" {
		t.Error(said)
	}
	if said := f.as("bat", 409, "POST", "/book/bookings", wish("stamp", monday)); said["code"] != "BUSY" {
		t.Error(said)
	}
	if said := f.as("bat", 409, "POST", "/book/bookings", wish("passport", monday.Add(5*time.Minute))); said["code"] != "LIMIT" {
		t.Error(said)
	}
	if said := f.as("dorj", 409, "POST", "/book/bookings", wish("passport", monday.Add(5*time.Minute))); said["code"] != "TAKEN" {
		t.Error("a time that is not offered was booked: ", said)
	}

	// Nobody else reaches it, and a page of another site changes nothing.
	id := made["id"].(string)
	f.as("dorj", 404, "POST", "/book/bookings/"+id+"/cancel", `{}`)
	r := httptest.NewRequest("POST", "/book/bookings/"+id+"/cancel", strings.NewReader(`{}`))
	r.AddCookie(&http.Cookie{Name: "scheduler-session", Value: "session of bat"})
	w := httptest.NewRecorder()
	f.Router.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Errorf("without the header: %d", w.Code)
	}

	// It is an event of the GovStack API like any other.
	if all := f.list("appointment", m{"event_id": id}); len(all) != 2 {
		t.Errorf("%d appointments", len(all))
	}
	f.must(f.deliver(context.Background()))
	letters := post.letters()
	if len(letters) != 1 || !strings.Contains(body(letters[0]), made["code"].(string)) || !strings.Contains(body(letters[0]), "Паспорт захиалах") {
		t.Fatalf("letters: %v", letters)
	}
	if n := f.count(`SELECT count(*) FROM alerts WHERE kind = 'reminder' AND state = 'waiting' AND due_at > now()`); n != 1 {
		t.Errorf("%d reminders wait", n)
	}

	moved := f.as("bat", 200, "POST", "/book/bookings/"+id+"/move", `{"start":"`+monday.Add(40*time.Minute).Format("2006-01-02T15:04")+`"}`)
	if moved["code"] != made["code"] || !strings.Contains(moved["from"].(string), "T09:40") {
		t.Errorf("moved %v", moved)
	}
	if n := f.count(`SELECT count(*) FROM alerts WHERE kind = 'reminder' AND state = 'waiting'`); n != 1 {
		t.Errorf("%d reminders wait after moving", n)
	}
	r = httptest.NewRequest("GET", "/book/bookings/"+id+"/calendar.ics?lang=en", nil)
	r.AddCookie(&http.Cookie{Name: "scheduler-session", Value: "session of bat"})
	w = httptest.NewRecorder()
	f.Router.ServeHTTP(w, r)
	if !strings.Contains(w.Body.String(), "SUMMARY:Order a passport") || !strings.Contains(w.Body.String(), "DTSTART:"+monday.Add(40*time.Minute).UTC().Format("20060102T150405Z")) {
		t.Errorf("calendar: %s", w.Body)
	}
	f.as("bat", 200, "POST", "/book/bookings/"+id+"/cancel", `{}`)
	if free := f.freeAt("passport", monday); len(free) != 3 {
		t.Errorf("free again: %v", free)
	}
	if all := f.as("bat", 200, "GET", "/book/bookings", "")["bookings"].([]any); len(all) != 1 || all[0].(m)["status"] != "cancelled" {
		t.Errorf("theirs: %v", all)
	}
}

func TestATimeIsGivenOnce(t *testing.T) {
	f := newFixture(t)
	f.office("")
	monday := weekday(1, 9, 0)
	var wait sync.WaitGroup
	var mu sync.Mutex
	codes := map[int]int{}
	for i := range 12 { // two windows for twelve people
		who := string(rune('a' + i))
		f.sql(`INSERT INTO sessions (id, claims, expires_at) VALUES ($1, $2, now() + interval '1 hour')`, hashed("session of "+who), f.block.Seal(encode(signin.Person{Subject: who, Name: who}), "session"))
		wait.Go(func() {
			r := httptest.NewRequest("POST", "/book/bookings", strings.NewReader(wish("passport", monday)))
			r.AddCookie(&http.Cookie{Name: "scheduler-session", Value: "session of " + who})
			r.Header.Set(f.people.Header, "1")
			w := httptest.NewRecorder()
			f.Router.ServeHTTP(w, r)
			mu.Lock()
			codes[w.Code]++
			mu.Unlock()
		})
	}
	wait.Wait()
	if codes[201] != 2 || codes[409] != 10 {
		t.Errorf("answers: %v", codes)
	}
}

func TestAnOfficeThatChanges(t *testing.T) {
	f := newFixture(t)
	f.office("")
	monday := weekday(1, 9, 0)
	made := f.as("bat", 201, "POST", "/book/bookings", wish("passport", monday))
	f.as("dorj", 201, "POST", "/book/bookings", wish("stamp", monday.Add(7*24*time.Hour)))

	_, stranger := f.Key(permManage)
	f.Do(409, "PUT", "/v1/offices/centre", stranger, strings.Replace(officeJSON, "CLOSED", "", 1))
	f.Do(404, "GET", "/v1/offices/centre", stranger, "")

	closed := `,"closures":[{"day":"` + monday.Format(time.DateOnly) + `","reason":"Баярын өдөр"}]`
	if said := f.Do(409, "PUT", "/v1/offices/centre", f.key, strings.Replace(officeJSON, "CLOSED", closed, 1)).Body.String(); !strings.Contains(said, `"bookings":1`) {
		t.Error(said)
	}
	f.office(closed + `,"cancelAffected":true`)
	if free := f.freeAt("passport", monday); len(free) != 0 {
		t.Errorf("free on a holiday: %v", free)
	}
	if b := f.as("bat", 200, "GET", "/book/bookings", "")["bookings"].([]any)[0].(m); b["id"] != made["id"] || b["status"] != "cancelled" {
		t.Errorf("the booking: %v", b)
	}

	// The window of the other booking goes.
	one := strings.Replace(strings.Replace(officeJSON, `,{"key":"w2","name":"2-р цонх","hours":[{"day":1,"from":"09:00","to":"10:00"}]}`, "", 1), `"windows":["w2"],`, "", 1)
	f.Do(409, "PUT", "/v1/offices/centre", f.key, strings.Replace(one, "CLOSED", "", 1))
	f.Do(200, "PUT", "/v1/offices/centre", f.key, strings.Replace(one, "CLOSED", `,"cancelAffected":true`, 1))
	if n := f.count(`SELECT count(*) FROM events WHERE cancelled_at IS NULL`); n != 0 {
		t.Errorf("%d bookings are left", n)
	}
	if free := f.freeAt("passport", monday); len(free) != 3 {
		t.Errorf("open again: %v", free)
	}

	// The day at the window.
	made = f.as("bat", 201, "POST", "/book/bookings", wish("passport", monday))
	id := made["id"].(string)
	f.Do(409, "POST", "/v1/bookings/"+id+"/attendance", f.key, `{"status":"attended"}`)
	f.sql(`UPDATE events SET starts_at = now() - interval '5 minutes', ends_at = now() + interval '15 minutes' WHERE id = $1`, id)
	if day := f.Do(200, "GET", "/v1/offices/centre/bookings", f.key, "").Body.String(); !strings.Contains(day, `"person":"bat"`) || !strings.Contains(day, `"status":"started"`) {
		t.Error(day)
	}
	f.Do(404, "POST", "/v1/bookings/"+id+"/attendance", stranger, `{"status":"attended"}`)
	f.Do(200, "POST", "/v1/bookings/"+id+"/attendance", f.key, `{"status":"attended"}`)
	if said := f.Do(200, "GET", "/v1/report", f.key, "").Body.String(); !strings.Contains(said, `"attended":1`) {
		t.Error(said)
	}

	// Three months later nothing is left of who they were.
	f.sql(`UPDATE events SET starts_at = now() - interval '100 days', ends_at = now() - interval '100 days' + interval '20 minutes'`)
	f.sql(`UPDATE participants SET created_at = now() - interval '101 days'`)
	f.sql(`UPDATE appointments SET created_at = now() - interval '101 days'`)
	f.must(f.forget(context.Background()))
	if n := f.count(`SELECT count(*) FROM participants WHERE client = 'people' AND person_print IS NOT NULL`); n != 0 {
		t.Errorf("%d people are remembered", n)
	}
}

// TestSigningIn goes to a provider and back, and refuses what is not from it.
func TestSigningIn(t *testing.T) {
	f := newFixture(t)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	f.must(err)
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: key, KeyID: "1"}}, nil)
	f.must(err)
	var nonce, subject, audience string
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		say := func(v any) { w.Header().Set("Content-Type", "application/json"); _, _ = w.Write(encode(v)) }
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			at := server.URL
			say(m{"issuer": at, "authorization_endpoint": at + "/auth", "token_endpoint": at + "/token", "userinfo_endpoint": at + "/me", "jwks_uri": at + "/keys", "end_session_endpoint": at + "/end"})
		case "/keys":
			say(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: key.Public(), KeyID: "1", Algorithm: "RS256"}}})
		case "/token":
			if id, secret, _ := r.BasicAuth(); id != "tsag" || secret != "s" || r.FormValue("code_verifier") == "" {
				w.WriteHeader(401)
				return
			}
			raw, _ := jwt.Signed(signer).Claims(jwt.Claims{Issuer: server.URL, Subject: "bat", Audience: jwt.Audience{audience}, Expiry: jwt.NewNumericDate(time.Now().Add(time.Minute))}).Claims(m{"nonce": nonce}).Serialize()
			say(m{"id_token": raw, "access_token": "x"})
		case "/me":
			say(m{"sub": subject, "name": "Бат", "email": "bat@example.mn", "individual_id": "АА00000000"})
		}
	}))
	defer server.Close()
	f.people.Issuer = server.URL

	try := func(sub, aud string, change func(url.Values)) (*httptest.ResponseRecorder, []*http.Cookie) {
		t.Helper()
		subject, audience = sub, aud
		w := httptest.NewRecorder()
		f.Router.ServeHTTP(w, httptest.NewRequest("GET", "/book/sign-in?to=mine", nil))
		at, err := url.Parse(w.Header().Get("Location"))
		if err != nil || w.Code != 303 {
			t.Fatal(w.Code, w.Body)
		}
		nonce = at.Query().Get("nonce")
		q := url.Values{"code": {"c"}, "state": {at.Query().Get("state")}}
		change(q)
		r := httptest.NewRequest("GET", "/book/callback?"+q.Encode(), nil)
		for _, c := range w.Result().Cookies() {
			r.AddCookie(c)
		}
		w = httptest.NewRecorder()
		f.Router.ServeHTTP(w, r)
		return w, w.Result().Cookies()
	}
	same := func(url.Values) {}
	for name, wrong := range map[string]*httptest.ResponseRecorder{
		"another state":    first(try("bat", "tsag", func(q url.Values) { q.Set("state", "x") })),
		"another person":   first(try("dorj", "tsag", same)),
		"another audience": first(try("bat", "drive", same)),
		"refused":          first(try("bat", "tsag", func(q url.Values) { q.Set("error", "access_denied") })),
	} {
		if !strings.Contains(wrong.Header().Get("Location"), "/book?signin=") {
			t.Errorf("%s: %d to %s", name, wrong.Code, wrong.Header().Get("Location"))
		}
	}
	if n := f.count(`SELECT count(*) FROM sessions`); n != 0 {
		t.Fatalf("%d sessions of nobody", n)
	}
	w, cookies := try("bat", "tsag", same)
	if w.Header().Get("Location") != "http://127.0.0.1/book#/mine" {
		t.Fatal(w.Header().Get("Location"))
	}
	ask := func(method, path string) string {
		r := httptest.NewRequest(method, path, nil)
		r.Header.Set(f.people.Header, "1")
		for _, c := range cookies {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		f.Router.ServeHTTP(w, r)
		return w.Body.String()
	}
	if me := ask("GET", "/book/me"); !strings.Contains(me, `"name":"Бат"`) || strings.Contains(me, "АА00000000") {
		t.Error(me)
	}
	if out := ask("POST", "/book/sign-out"); !strings.Contains(out, server.URL+"/end") {
		t.Error(out)
	}
	if me := ask("GET", "/book/me"); !strings.Contains(me, `"signedIn":false`) {
		t.Error(me)
	}
}

func first(w *httptest.ResponseRecorder, _ []*http.Cookie) *httptest.ResponseRecorder { return w }
