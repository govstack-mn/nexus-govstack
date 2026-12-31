package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math/rand/v2"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blockapi"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blocktest"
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

const home = "https://cms.test"

type fixture struct {
	blocktest.Block
	*block
	t   *testing.T
	key string
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	var g *block
	b := blocktest.New(t, options(), func(b *blocksdk.Block) { g = setup(b, config{address: home}) })
	f := fixture{Block: b, block: g, t: t}
	_, f.key = b.Key(permManage)
	f.Do(200, "PUT", "/v1/sites/yam", f.key, `{"name":{"mn":"Жишээ яам","en":"Example ministry"},"languages":["mn","en"],"open":true}`)
	return f
}

func (f fixture) do(status int, method, path string, body any) m {
	f.t.Helper()
	text, ok := body.(string)
	if !ok && body != nil {
		text = string(encode(body))
	}
	out := m{}
	_ = json.Unmarshal(f.Do(status, method, path, f.key, text).Body.Bytes(), &out)
	return out
}

// as is a request of a member of the workspace.
func (f fixture) as(person string, status int, method, path string, body any) m {
	f.t.Helper()
	r := chi.NewRouter()
	f.staffRoutes(r, func(h blockapi.Handler) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			f.Answer(request{Request: r, W: w, By: blockapi.Who{Actor: "user:" + person, Person: person}}, h)
		}
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(method, path, bytes.NewReader(encode(body))))
	out := m{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	if w.Code != status {
		f.t.Errorf("%s: %s %s: %d, not %d: %s", person, method, path, w.Code, status, w.Body)
	}
	return out
}

func say(mn, en string) m { return m{"mn": mn, "en": en} }

// makes a page and publishes it.
func (f fixture) live(slug string, parent any, title m, parts ...m) string {
	f.t.Helper()
	id := f.draft(slug, parent, title, parts...)
	f.do(200, "POST", "/v1/pages/"+id+"/publish", m{"version": 1})
	return id
}

func (f fixture) draft(slug string, parent any, title m, parts ...m) string {
	f.t.Helper()
	return f.do(201, "POST", "/v1/sites/yam/pages", m{"slug": slug, "parent": parent, "content": m{"title": title, "parts": parts}})["id"].(string)
}

func (f fixture) see(status int, path string, headers ...string) *httptest.ResponseRecorder {
	f.t.Helper()
	r := httptest.NewRequest("GET", path, nil)
	for i := 0; i < len(headers); i += 2 {
		if r.Header.Set(headers[i], headers[i+1]); headers[i] == "Host" {
			r.Host = headers[i+1]
		}
	}
	w := httptest.NewRecorder()
	f.Router.ServeHTTP(w, r)
	if w.Code != status {
		f.t.Errorf("GET %s: %d, not %d: %.600s", path, w.Code, status, w.Body)
	}
	return w
}

func (f fixture) has(path string, wanted ...string) string {
	f.t.Helper()
	body := f.see(200, path).Body.String()
	for _, x := range wanted {
		if !strings.Contains(body, x) {
			f.t.Errorf("%s has no %s", path, x)
		}
	}
	return body
}

func (f fixture) upload(status int, name string, body []byte) m {
	f.t.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	part, err := w.CreateFormFile("file", name)
	if err != nil {
		f.t.Fatal(err)
	}
	_, _ = part.Write(body)
	_ = w.Close()
	r := httptest.NewRequest("POST", "/v1/sites/yam/files", &b)
	r.Header.Set("Content-Type", w.FormDataContentType())
	r.Header.Set("Authorization", "Bearer "+f.key)
	got := httptest.NewRecorder()
	f.Router.ServeHTTP(got, r)
	if got.Code != status {
		f.t.Fatalf("%s: %d, not %d: %s", name, got.Code, status, got.Body)
	}
	out := m{}
	_ = json.Unmarshal(got.Body.Bytes(), &out)
	return out
}

func picture(width int) []byte {
	i := image.NewRGBA(image.Rect(0, 0, width, width/2))
	for x := range width {
		for y := range width / 2 {
			i.Set(x, y, color.RGBA{uint8(rand.IntN(256)), uint8(rand.IntN(256)), uint8(rand.IntN(256)), 255}) //nolint:gosec // any colour does
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, i)
	return b.Bytes()
}

func (f fixture) bring(status int, path, zip string) m {
	f.t.Helper()
	r := httptest.NewRequest("POST", path, strings.NewReader(zip))
	r.Header.Set("Content-Type", "application/zip")
	r.Header.Set("Authorization", "Bearer "+f.key)
	w := httptest.NewRecorder()
	f.Router.ServeHTTP(w, r)
	if w.Code != status {
		f.t.Fatalf("%s: %d, not %d: %s", path, w.Code, status, w.Body)
	}
	out := m{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return out
}

func TestTheDocumentDescribesTheRoutes(t *testing.T) {
	if err := newFixture(t).CheckOpenAPI(); err != nil {
		t.Error(err)
	}
}

func TestADraftIsSeenOnlyWhenItIsPublished(t *testing.T) {
	f := newFixture(t)
	id := f.draft("tukhai", nil, say("Бидний тухай", "About us"), m{"type": "text", "text": say("## Зорилго\n\nХүнд **үйлчилнэ**.\n\n- нэг\n- хоёр", "We <script>serve</script>.")})
	f.see(404, "/s/yam/mn/tukhai")
	link := f.do(200, "POST", "/v1/pages/"+id+"/preview", nil)["link"].(string)
	if body := f.has(strings.TrimPrefix(link, home), "Ноорог", "noindex"); !strings.Contains(body, "<h2>Зорилго</h2><p>Хүнд <strong>үйлчилнэ</strong>.</p><ul><li>нэг</li><li>хоёр</li></ul>") {
		t.Error(body)
	}
	f.see(404, "/preview/abc")
	f.do(200, "POST", "/v1/pages/"+id+"/publish", m{"version": 1})
	f.has("/s/yam/mn", "Бидний тухай", `hreflang="en"`) // the first page is the home page
	if body := f.has("/s/yam/en", "&lt;script&gt;serve"); strings.Contains(body, "<script>serve") {
		t.Error("a text became a script")
	}
	// What is saved later waits again, and nobody overwrites what they have not seen.
	next := m{"version": 2, "slug": "tukhai", "content": m{"title": say("Шинэ нэр", "")}}
	f.do(200, "PUT", "/v1/pages/"+id, next)
	if f.do(409, "PUT", "/v1/pages/"+id, next)["code"] != "CHANGED" {
		t.Error("an older version was saved over a newer one")
	}
	f.has("/s/yam/mn", "Бидний тухай")
	f.do(200, "POST", "/v1/pages/"+id+"/publish", m{"version": 3})
	f.has("/s/yam/mn", "Шинэ нэр")
	f.has("/s/yam/en", "Шинэ нэр", "has not been translated", `<h1 lang="mn">`)
	// An earlier version comes back as a draft.
	f.do(200, "POST", "/v1/pages/"+id+"/restore", m{"version": 1})
	f.has("/s/yam/mn", "Шинэ нэр")
	if n := len(f.do(200, "GET", "/v1/pages/"+id+"/versions", nil)["versions"].([]any)); n != 5 {
		t.Errorf("%d versions", n)
	}
	if _, err := f.DB().Exec(t.Context(), `UPDATE versions SET by_whom = 'x'`); err == nil {
		t.Error("a version was changed")
	}
	f.do(200, "POST", "/v1/pages/"+id+"/unpublish", nil)
	f.see(404, "/s/yam/mn")
	f.see(404, "/s/yam/mn/tukhai")
}

func TestAPageGoesThroughReview(t *testing.T) {
	f := newFixture(t)
	section := f.live("medee", nil, say("Мэдээ", "News"))
	other := f.live("alba", nil, say("Алба", "Office"))
	inside := f.draft("neg", section, say("Нэг", "One"))
	f.do(200, "PUT", "/v1/sites/yam/staff", m{"staff": []m{{"person": "Bat@example.mn", "role": "editor", "section": section}, {"person": "dorj@example.mn", "role": "publisher"}, {"person": "oyun@example.mn", "role": "reader"}}})
	const bat, dorj, oyun, stranger = "bat@example.mn", "dorj@example.mn", "oyun@example.mn", "who@example.mn"
	save := func(v int) m {
		return m{"version": v, "slug": "neg", "parent": section, "content": m{"title": say("Нэг!", "One")}}
	}

	f.as(stranger, 404, "GET", "/v1/sites/yam/pages", nil)
	f.as(stranger, 404, "GET", "/v1/pages/"+inside, nil)
	f.as(stranger, 404, "PUT", "/v1/sites/other", m{"name": m{"mn": "Х"}, "languages": []string{"mn"}})
	f.as(oyun, 200, "GET", "/v1/pages/"+inside, nil)
	f.as(oyun, 403, "PUT", "/v1/pages/"+inside, save(1))
	f.as(bat, 200, "PUT", "/v1/pages/"+inside, save(1))
	f.as(bat, 403, "PUT", "/v1/pages/"+other, m{"version": 2, "slug": "alba", "content": m{"title": say("Миний", "")}})
	f.as(bat, 403, "POST", "/v1/sites/yam/pages", m{"slug": "top", "content": m{"title": say("Дээр", "")}})
	f.as(bat, 403, "PUT", "/v1/pages/"+inside, m{"version": 2, "slug": "neg", "parent": other, "content": m{"title": say("Зөөсөн", "")}})
	f.as(bat, 403, "POST", "/v1/pages/"+inside+"/publish", m{"version": 2})
	if f.as(bat, 200, "POST", "/v1/pages/"+inside+"/submit", m{})["state"] != "review" {
		t.Error("it does not wait for review")
	}
	f.as(bat, 403, "GET", "/v1/sites/yam/staff", nil)
	f.as(bat, 403, "PUT", "/v1/kinds/x", m{})
	if f.as(dorj, 200, "POST", "/v1/pages/"+inside+"/return", m{"comment": "Гарчгаа засна уу"})["comment"] != "Гарчгаа засна уу" {
		t.Error("the editor is not told why")
	}
	f.as(bat, 200, "POST", "/v1/pages/"+inside+"/submit", m{})
	f.as(dorj, 200, "POST", "/v1/pages/"+inside+"/publish", m{"version": 2})
	f.has("/s/yam/mn/medee/neg", "Нэг!")
	// Moving what visitors see is for a publisher, and so is deleting it.
	f.as(bat, 403, "PUT", "/v1/pages/"+inside, m{"version": 3, "slug": "khoyor", "parent": section, "content": m{"title": say("Нэг", "")}})
	f.as(bat, 403, "DELETE", "/v1/pages/"+inside, nil)
	if all := f.as(bat, 200, "GET", "/v1/me", nil)["sites"].([]any); len(all) != 1 || all[0].(m)["role"] != "editor" {
		t.Error(all)
	}
}

func TestAPageIsPublishedAtItsTime(t *testing.T) {
	f := newFixture(t)
	id := f.draft("daraa", nil, say("Дараа", "Later"))
	f.do(200, "POST", "/v1/pages/"+id+"/publish", m{"version": 1, "on": "2099-01-01T00:00:00Z"})
	f.must(f.publishDue(context.Background()))
	f.see(404, "/s/yam/mn")
	if _, err := f.DB().Exec(t.Context(), `UPDATE pages SET publish_on = now()`); err != nil {
		t.Fatal(err)
	}
	f.must(f.publishDue(context.Background()))
	f.has("/s/yam/mn", "Дараа")
}

func (f fixture) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

func TestLinksGoOnWorking(t *testing.T) {
	f := newFixture(t)
	f.live("nuur", nil, say("Нүүр", "Home"))
	up := f.live("huuli", nil, say("Хууль", "Law"))
	down := f.live("neg", up, say("Нэг", "One"))
	f.live("zaavar", nil, say("Заавар", "Guide"), m{"type": "text", "text": say("[Хууль](page:"+down+") ба [гадна](https://example.mn/a_b)", "")})
	f.has("/s/yam/mn/zaavar", `<a href="/s/yam/mn/huuli/neg">Хууль</a>`, `<a href="https://example.mn/a_b">гадна</a>`)
	f.do(200, "PUT", "/v1/pages/"+up, m{"version": 2, "slug": "erkh-zui", "content": m{"title": say("Хууль", "Law")}})
	f.has("/s/yam/mn/zaavar", `<a href="/s/yam/mn/erkh-zui/neg">`)
	if to := f.see(301, "/s/yam/mn/huuli/neg").Header().Get("Location"); to != "/s/yam/mn/erkh-zui/neg" {
		t.Error(to)
	}
	if f.do(409, "DELETE", "/v1/pages/"+up, nil)["code"] != "HAS_PAGES" {
		t.Error("a page with others under it was deleted")
	}
	f.do(400, "PUT", "/v1/pages/"+up, m{"version": 3, "slug": "x", "parent": down, "content": m{"title": say("Хууль", "")}})
	f.do(409, "POST", "/v1/sites/yam/pages", m{"slug": "zaavar", "content": m{"title": say("Дахин", "")}})
	f.do(204, "DELETE", "/v1/pages/"+down, nil)
	if body := f.see(200, "/s/yam/mn/zaavar").Body.String(); strings.Contains(body, "erkh-zui/neg") || !strings.Contains(body, "Хууль ба") {
		t.Error("a link leads to a page that is gone")
	}
}

func TestWhatAVisitorCouldNotReadIsNotPublished(t *testing.T) {
	f := newFixture(t)
	file := f.upload(201, "зураг.png", picture(800))["id"].(string)
	video := f.upload(201, "kino.mp4", []byte("\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom"))["id"].(string)
	id := f.draft("aldaa", nil, say("", "Only English"),
		m{"type": "image", "image": file}, m{"type": "video", "file": video}, m{"type": "form"},
		m{"type": "form", "fields": []m{{"name": "a", "type": "text"}}},
		m{"type": "text", "text": say("[энд](javascript:alert) [тэнд](page:00000000-0000-0000-0000-000000000000)", "")}, m{"type": "shared", "shared": "baikhgui"})
	codes := map[string]bool{}
	for _, x := range f.do(409, "POST", "/v1/pages/"+id+"/publish", m{"version": 1})["details"].([]any) {
		codes[x.(m)["code"].(string)] = true
	}
	for _, c := range []string{"NO_TITLE", "NO_ALT", "NO_CAPTIONS", "NO_FIELDS", "NO_LABEL", "BAD_LINK", "NO_PAGE", "NO_SHARED"} {
		if !codes[c] {
			t.Errorf("%s was not found: %v", c, codes)
		}
	}
	f.do(400, "POST", "/v1/sites/yam/pages", m{"slug": "x", "content": m{"title": say("Х", ""), "parts": []m{{"type": "text", "to": "javascript:alert(1)"}}}})
	if f.do(400, "PUT", "/v1/sites/yam", m{"name": m{"mn": "Яам"}, "languages": []string{"mn"}, "color": "#ffdd00"})["code"] != "CONTRAST" {
		t.Error("white on yellow was taken")
	}
}

func TestFilesAreWhatTheySay(t *testing.T) {
	f := newFixture(t)
	big := f.upload(201, "том.png", picture(1500))
	id := big["id"].(string)
	if big["width"] != 1500.0 {
		t.Error(big)
	}
	for _, x := range []struct{ name, body string }{{"a.svg", "<svg/>"}, {"a.html", "<p>"}, {"a.png", "<html><script>"}, {"a.pdf", "PK\x03\x04"}, {"a.docx", "no"}} {
		f.upload(415, x.name, []byte(x.body))
	}
	page := f.live("zurag", nil, say("Зураг", "Picture"), m{"type": "image", "image": id, "alt": say("Уул", "A mountain")})
	f.has("/s/yam/mn", `alt="Уул"`, "?w=640 640w", "1500w", `width="1500"`)
	path := "/s/yam/_/files/" + id + "/x.png"
	full, small := f.see(200, path), f.see(200, path+"?w=640")
	if c, err := png.DecodeConfig(small.Body); err != nil || c.Width != 640 || c.Height != 320 || full.Header().Get("Content-Type") != "image/png" || !strings.Contains(full.Header().Get("Cache-Control"), "immutable") {
		t.Error(c, err, full.Header())
	}
	if f.do(409, "DELETE", "/v1/files/"+id, nil)["code"] != "IN_USE" {
		t.Error("a page lost its picture")
	}
	f.do(204, "DELETE", "/v1/pages/"+page, nil)
	f.do(204, "DELETE", "/v1/files/"+id, nil)
	f.see(404, path)
}

func TestVisitorsFindAndSend(t *testing.T) {
	f := newFixture(t)
	page := f.live("sanal", nil, say("Санал илгээх", "Feedback"), m{"id": "form1", "type": "form", "fields": []m{
		{"name": "name", "type": "text", "label": say("Нэр", "Name"), "required": true}, {"name": "email", "type": "email", "label": say("И-мэйл", "")},
		{"name": "about", "type": "choice", "label": say("Сэдэв", ""), "choices": []m{say("Гомдол", "Complaint")}}}})
	f.live("pasport", nil, say("Паспорт", "Passport"), m{"type": "text", "text": say("Гадаад паспортын хураамж 100%", "Fee")})
	f.has("/s/yam/mn/_/search?q=ПАСПОРТ+хураамж", "/s/yam/mn/pasport")
	f.has("/s/yam/mn/_/search?q=huraamj+pasport", "/s/yam/mn/pasport")
	f.has("/s/yam/mn/_/search?q=%25%25", "олдсонгүй")
	f.has("/s/yam/mn/_/search?q=%3Cb%3E", "&lt;b&gt;")

	send := func(status int, v url.Values, headers ...string) *httptest.ResponseRecorder {
		t.Helper()
		v.Set("_form", "form1")
		r := httptest.NewRequest("POST", "/s/yam/mn", strings.NewReader(v.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		for i := 0; i < len(headers); i += 2 {
			r.Header.Set(headers[i], headers[i+1])
		}
		w := httptest.NewRecorder()
		f.Router.ServeHTTP(w, r)
		if w.Code != status {
			t.Errorf("%v: %d, not %d: %s", v, w.Code, status, w.Body)
		}
		return w
	}
	if body := send(422, url.Values{"email": {"буруу"}, "about": {"Өөр"}}).Body.String(); strings.Count(body, `aria-invalid="true"`) != 3 || !strings.Contains(body, `value="буруу"`) {
		t.Error("the visitor is not told what to correct")
	}
	send(403, url.Values{"name": {"Бат"}}, "Sec-Fetch-Site", "cross-site")
	send(303, url.Values{"name": {"Робот"}, "_website": {"x"}})
	to := send(303, url.Values{"name": {"Бат"}, "email": {"bat@example.mn"}, "about": {"Гомдол"}}).Header().Get("Location")
	f.has(strings.Split(to, "#")[0], "Илгээгдлээ")
	all := f.do(200, "GET", "/v1/sites/yam/answers", nil)["answers"].([]any)
	if len(all) != 1 || all[0].(m)["page"] != page || all[0].(m)["answers"].([]any)[0].(m)["value"] != "Бат" {
		t.Error(all)
	}
	var open int
	f.must(f.DB().QueryRow(t.Context(), `SELECT count(*) FROM answers WHERE position('bat@'::bytea IN data) > 0`).Scan(&open))
	if open != 0 {
		t.Error("what a visitor sent lies open in the database")
	}
}

func TestSitesShareAndAreApart(t *testing.T) {
	f := newFixture(t)
	f.do(200, "PUT", "/v1/sites/gazar", m{"name": m{"mn": "Газар"}, "languages": []string{"mn"}, "address": "https://gazar.test", "phrases": m{"search": m{"mn": "Эрэх"}}})
	f.do(200, "PUT", "/v1/sites/yam/shared/utas", m{"name": "Утас", "part": m{"type": "text", "text": say("Лавлах 1800", "")}})
	f.do(409, "PUT", "/v1/sites/gazar/shared/utas", m{"name": "Утас", "part": m{"type": "text"}})
	from := f.live("kholboo", nil, say("Холбоо барих", "Contact"), m{"type": "shared", "shared": "utas"})
	copied := f.do(201, "POST", "/v1/pages/"+from+"/copy", m{"site": "gazar", "slug": "kholboo"})["id"].(string)
	f.do(200, "POST", "/v1/pages/"+copied+"/publish", m{"version": 1})
	f.do(200, "PUT", "/v1/sites/yam/shared/utas", m{"name": "Утас", "part": m{"type": "text", "text": say("Лавлах 1900", "")}})
	f.has("/s/yam/mn", "Лавлах 1900")
	if f.do(409, "DELETE", "/v1/sites/yam/shared/utas", nil)["code"] != "IN_USE" {
		t.Error("shared content went away under a page")
	}
	// A site with a domain of its own is there, and only there.
	if to := f.see(301, "/s/gazar/mn").Header().Get("Location"); to != "https://gazar.test/mn" {
		t.Error(to)
	}
	body := f.see(200, "/s/gazar/mn", "Host", "gazar.test").Body.String()
	for _, x := range []string{"Лавлах 1900", `href="/_/site.css"`, "Эрэх", `href="https://gazar.test/mn"`} {
		if !strings.Contains(body, x) {
			t.Errorf("no %s in %s", x, body)
		}
	}
	f.do(200, "PUT", "/v1/sites/gazar", m{"name": m{"mn": "Газар"}, "languages": []string{"mn"}, "open": false})
	f.see(404, "/s/gazar/mn")
	f.see(404, "/s/nobody")
}

func TestASiteIsTakenOutAndBroughtIn(t *testing.T) {
	f := newFixture(t)
	file := f.upload(201, "a.png", picture(700))["id"].(string)
	top := f.live("neg", nil, say("Нэг", "One"), m{"type": "image", "image": file, "alt": say("А", "")})
	f.live("khoyor", top, say("Хоёр", "Two"), m{"type": "text", "text": say("[буцах](page:"+top+")", "")})
	f.do(200, "PUT", "/v1/sites/yam", m{"name": m{"mn": "Яам"}, "languages": []string{"mn", "en"}, "menu": []m{{"page": top}}, "home": top})
	z := f.Do(200, "GET", "/v1/sites/yam/export", f.key, "").Body.String()
	if got := f.bring(200, "/v1/sites/shine/import?publish=true", z); got["pages"] != 2.0 || got["files"] != 1.0 {
		t.Fatal(got)
	}
	body := f.has("/s/shine/mn/neg/khoyor", `<a href="/s/shine/mn">буцах</a>`)
	if strings.Contains(body, "/s/yam") {
		t.Error("the new site leads to the old one")
	}
	if strings.Contains(f.has("/s/shine/mn", `alt="А"`), file) {
		t.Error("the new site has the old one's picture")
	}
	f.bring(409, "/v1/sites/shine/import", z)
	f.bring(400, "/v1/sites/shine/import", "zip биш")
	one := f.Do(200, "GET", "/v1/sites/yam/export?page="+top, f.key, "").Body.String()
	at := f.draft("dotor", nil, say("Дотор", ""))
	if got := f.bring(200, "/v1/sites/yam/import?parent="+at, one); got["pages"] != 2.0 {
		t.Error(got)
	}
}

func TestSomebodyAddsAKindOfContent(t *testing.T) {
	f := newFixture(t)
	f.do(400, "PUT", "/v1/kinds/bad", m{"name": "Муу", "fields": []m{{"name": "a", "label": "А", "type": "text"}}, "template": "{{.a"})
	f.do(400, "PUT", "/v1/kinds/bad", m{"name": "Муу", "fields": []m{{"name": "photo", "label": "Зураг", "type": "image"}}, "template": "x"})
	f.do(200, "PUT", "/v1/kinds/darga", m{"name": "Удирдлага", "fields": []m{{"name": "name", "label": "Нэр", "type": "text"}, {"name": "life", "label": "Намтар", "type": "rich"}}, "template": `<div class="who"><strong>{{.name}}</strong>{{.life}}</div>`})
	f.live("darga", nil, say("Дарга", "Head"), m{"type": "custom", "kind": "darga", "values": m{"name": say("<i>Бат</i>", ""), "life": say("**Багш**", "")}})
	f.has("/s/yam/mn", `<div class="who"><strong>&lt;i&gt;Бат&lt;/i&gt;</strong><p><strong>Багш</strong></p></div>`)
}

func TestMachinesReadTheSite(t *testing.T) {
	f := newFixture(t)
	news := f.live("medee", nil, say("Мэдээ", "News"), m{"type": "news", "count": 1, "title": say("Сүүлийн мэдээ", "")})
	for i, day := range []string{"2027-01-01", "2027-02-01"} {
		id := f.do(201, "POST", "/v1/sites/yam/pages", m{"slug": "n" + day, "kind": "news", "parent": news, "content": m{"title": say("Мэдээ "+day, ""), "date": day, "hidden": i == 0}})["id"].(string)
		f.do(200, "POST", "/v1/pages/"+id+"/publish", m{"version": 1})
	}
	if body := f.has("/s/yam/mn", "Мэдээ 2027-02-01", "?from=1", "2027.02.01"); strings.Contains(body, "Мэдээ 2027-01-01") {
		t.Error("more news than were asked for")
	}
	f.has("/s/yam/mn?from=1", "Мэдээ 2027-01-01", "?from=0")
	f.has("/s/yam/mn/medee/n2027-02-01", `"@type":"NewsArticle"`, `rel="canonical" href="https://cms.test/s/yam/mn/medee/n2027-02-01"`)
	if body := f.has("/s/yam/sitemap.xml", "https://cms.test/s/yam/mn/medee/n2027-02-01", `hreflang="en"`); strings.Contains(body, "n2027-01-01") {
		t.Error("a hidden page is in the site map")
	}
	f.has("/s/yam/mn/_/feed.xml", "<title>Мэдээ 2027-02-01</title>")
	f.has("/s/yam/llms.txt", "[Мэдээ](https://cms.test/s/yam/mn/medee)")
	f.has("/s/yam/robots.txt", "Sitemap: https://cms.test/s/yam/sitemap.xml")
	f.has("/s/yam/mn?format=json", `"kind":"page"`, "Сүүлийн мэдээ")
	seen := f.see(200, "/s/yam/mn")
	f.see(304, "/s/yam/mn", "If-None-Match", seen.Header().Get("ETag"))
	if to := f.see(302, "/s/yam", "Accept-Language", "fr, en-US;q=0.8, mn;q=0.5").Header().Get("Location"); to != "/s/yam/en" {
		t.Error(to)
	}
	for _, x := range []string{"look/look.css", "look/head.js", "look/fonts.css", "site.css", "site.js", "color.css"} {
		f.see(200, "/s/yam/_/"+x)
	}
	f.see(404, "/s/yam/mn/baikhgui")
	f.see(404, "/s/yam/xx/medee")
}
