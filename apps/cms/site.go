package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blockapi"
	"github.com/jackc/pgx/v5"
)

// phrases are the block's own words on a site. A site has others with its
// phrases; a language that has none gets the English ones.
var phrases = map[string]words{
	"skip":          {"mn": "Агуулга руу очих", "en": "Go to the content"},
	"menu":          {"mn": "Цэс", "en": "Menu"},
	"search":        {"mn": "Хайх", "en": "Search"},
	"searchFor":     {"mn": "Юу хайх вэ?", "en": "What are you looking for?"},
	"found":         {"mn": "Олдсон хуудас", "en": "Pages found"},
	"nothing":       {"mn": "Ийм үгтэй хуудас олдсонгүй. Үгээ богиносгож үзнэ үү.", "en": "No page has these words. Try a shorter word."},
	"language":      {"mn": "Хэл", "en": "Language"},
	"home":          {"mn": "Нүүр", "en": "Home"},
	"path":          {"mn": "Та хаана байна", "en": "Where you are"},
	"section":       {"mn": "Энэ хэсэгт", "en": "In this section"},
	"notTranslated": {"mn": "Энэ хуудас одоогоор орчуулагдаагүй байна.", "en": "This page has not been translated yet."},
	"draft":         {"mn": "Ноорог. Зочид үүнийг хараахан харахгүй.", "en": "A draft. Visitors do not see it yet."},
	"trial":         {"mn": "Туршилтын сайт. Энд байгаа мэдээлэл жишээ бөгөөд бодит биш.", "en": "A trial site. What is written here is an example and not real."},
	"required":      {"mn": "заавал", "en": "required"},
	"send":          {"mn": "Илгээх", "en": "Send"},
	"sent":          {"mn": "Илгээгдлээ. Баярлалаа.", "en": "Sent. Thank you."},
	"keep":          {"mn": "Бичсэнийг тань сайтын удирдлага уншина. %d хоногийн дараа устгана.", "en": "Those who run the site read what you write. It is deleted after %d days."},
	"wrong":         {"mn": "Илгээгдсэнгүй. Доорхыг засаад дахин илгээнэ үү.", "en": "It was not sent. Correct what is below and send it again."},
	"mustFill":      {"mn": "Үүнийг бөглөнө үү.", "en": "Fill this in."},
	"notRight":      {"mn": "Бичсэнээ шалгана уу.", "en": "Check what you wrote."},
	"choose":        {"mn": "Сонгоно уу", "en": "Choose"},
	"previous":      {"mn": "Өмнөх", "en": "Previous"},
	"next":          {"mn": "Дараах", "en": "Next"},
	"newer":         {"mn": "Сүүлийн үеийнх", "en": "Newer"},
	"older":         {"mn": "Өмнөх мэдээ", "en": "Older"},
	"notFound":      {"mn": "Хуудас олдсонгүй", "en": "Page not found"},
	"notFoundText":  {"mn": "Хаяг буруу эсвэл хуудсыг авсан байна. Хайж үзнэ үү.", "en": "The address is wrong, or the page was taken away. Try the search."},
	"updated":       {"mn": "Шинэчилсэн", "en": "Updated"},
	"content":       {"mn": "Цэс ба хуудас", "en": "Menu and pages"},
}

var tongues = map[string]string{"mn": "Монгол", "en": "English", "ru": "Русский", "kk": "Қазақша", "zh": "中文", "ko": "한국어", "ja": "日本語", "de": "Deutsch", "fr": "Français"}

var (
	pages       = template.Must(template.ParseFS(siteFiles, "site/*.html"))
	ownFiles, _ = fs.Sub(siteFiles, "site")
	// madeWith is in every ETag, so that a new version of the block is seen at once.
	madeWith = func() string {
		h := sha256.New()
		_ = fs.WalkDir(siteFiles, ".", func(name string, _ fs.DirEntry, _ error) error {
			if b, err := siteFiles.ReadFile(name); err == nil {
				h.Write(b)
			}
			return nil
		})
		return fmt.Sprintf("%x", h.Sum(nil)[:6])
	}()
)

func (g *block) publicRoutes() {
	open := func(h blockapi.Handler) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { g.Answer(request{Request: r, W: w}, h) }
	}
	r := g.Router
	r.Get("/s/{site}", open(g.visit))
	r.Get("/s/{site}/*", open(g.visit))
	r.Post("/s/{site}/*", open(g.send))
	r.Get("/preview/{token}", open(g.showDraft))
}

// ---- What is published ----

type node struct {
	ID     string
	Parent *string
	Kind   string
	Slug   string
	Place  int
	At     time.Time
	Title  words
	About  words
	Date   string
	Image  string
	Hidden bool
	Live   bool
	path   string
	up     *node
	under  []*node
}

type tree struct {
	key     string
	touched int64
	set     settings
	byID    map[string]*node
	byPath  map[string]*node
	top     []*node
	shared  map[string]part
	kinds   map[string]kind
	made    map[string]*template.Template
}

// tree is of what a site has published now.
func (g *block) tree(ctx context.Context, key string) (*tree, error) {
	var touched int64
	err := g.DB().QueryRow(ctx, `SELECT touched FROM sites WHERE key = $1`, key).Scan(&touched)
	if none(err) {
		return nil, missing("site")
	}
	if err != nil {
		return nil, err
	}
	g.mu.Lock()
	t := g.trees[key]
	g.mu.Unlock()
	if t != nil && t.touched >= touched {
		return t, nil
	}
	t = &tree{key: key, touched: touched, byID: map[string]*node{}, byPath: map[string]*node{}, shared: map[string]part{}, kinds: map[string]kind{}, made: map[string]*template.Template{}}
	if t.set, err = g.settingsOf(ctx, g.DB(), key); err != nil {
		return nil, err
	}
	rows, err := g.DB().Query(ctx, `SELECT id::text, parent::text, kind, slug, place, coalesce(published_at, updated_at), coalesce(published -> 'title', '{}'), coalesce(published -> 'about', '{}'),
		coalesce(published ->> 'date', ''), coalesce(published ->> 'image', ''), coalesce((published ->> 'hidden')::bool, false), published IS NOT NULL
		FROM pages WHERE site = $1 AND deleted_at IS NULL ORDER BY place, id`, key)
	if err != nil {
		return nil, err
	}
	var all []*node
	for rows.Next() {
		n := &node{}
		if err := rows.Scan(&n.ID, &n.Parent, &n.Kind, &n.Slug, &n.Place, &n.At, &n.Title, &n.About, &n.Date, &n.Image, &n.Hidden, &n.Live); err != nil {
			return nil, err
		}
		all, t.byID[n.ID] = append(all, n), n
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, n := range all {
		if n.Parent != nil {
			n.up = t.byID[*n.Parent]
		}
		if n.up == nil {
			t.top = append(t.top, n)
		} else {
			n.up.under = append(n.up.under, n)
		}
	}
	var walk func(n *node, at string)
	walk = func(n *node, at string) {
		n.path = at + n.Slug
		t.byPath[n.path] = n
		for _, u := range n.under {
			walk(u, n.path+"/")
		}
	}
	for _, n := range t.top {
		walk(n, "")
	}
	shared, err := sharedParts(ctx, g.DB())
	if err != nil {
		return nil, err
	}
	for _, s := range shared {
		t.shared[s.Key] = s.Part
	}
	own, err := g.kindsOf(ctx, g.DB())
	if err != nil {
		return nil, err
	}
	for _, k := range own {
		if t.made[k.Key], err = k.parse(); err != nil {
			return nil, err
		}
		t.kinds[k.Key] = k
	}
	g.mu.Lock()
	g.trees[key] = t
	g.mu.Unlock()
	return t, nil
}

func (t *tree) home() *node {
	if n := t.byID[t.set.Home]; n != nil && n.Live {
		return n
	}
	for _, n := range t.top {
		if n.Live && n.Kind == "page" {
			return n
		}
	}
	return nil
}

// parse reads the template, and tries it with nothing in it.
func (k kind) parse() (*template.Template, error) {
	t, err := template.New(k.Key).Option("missingkey=zero").Parse(k.Template)
	if err != nil {
		return nil, err
	}
	empty := map[string]any{}
	for _, f := range k.Fields {
		empty[f.Name] = ""
	}
	return t, t.Execute(&bytes.Buffer{}, empty)
}

// ---- A page as a visitor sees it ----

type link struct {
	Text, To, Lang, Short string
	Current               bool
	Under                 []link
}

type view struct {
	t     *tree
	g     *block
	files map[string]*shown
	base  string // of the site's addresses
	from  int    // which news come first

	Lang, Title, TitleLang, About, Canonical, Name, Color string
	Trial, Draft, NoIndex, Foreign                        bool
	Logo                                                  *shown
	Menu, Tongues, Alternate, Path, Section, Footer       []link
	FooterText                                            words
	Data                                                  any // for machines, as schema.org has it
	Day, Updated                                          string
	Parts                                                 []pv
	Picture                                               *shown

	Query string
	Found []link
	What  string // page, search or missing

	sentForm string
	wrong    map[string]string // by the name of a field
	wrote    map[string]string
	wrongIn  string
}

type shown struct {
	file
	Sizes []int
	To    string
}

func (s *shown) Set() string {
	if s.Width == 0 || len(s.Sizes) == 0 {
		return ""
	}
	out := []string{}
	for _, w := range s.Sizes {
		out = append(out, fmt.Sprintf("%s?w=%d %dw", s.To, w, w))
	}
	return strings.Join(append(out, fmt.Sprintf("%s %dw", s.To, s.Width)), ", ")
}

func (s *shown) About() string {
	size := fmt.Sprintf("%d KB", max(1, s.Size/1000))
	if s.Size >= 1_000_000 {
		size = strings.TrimSuffix(fmt.Sprintf("%.1f", float64(s.Size)/1e6), ".0") + " MB"
	}
	return strings.ToUpper(s.Name[strings.LastIndex(s.Name, ".")+1:]) + ", " + size
}

func (v *view) Say(key string) string {
	if own := v.t.set.Phrases[key][v.Lang]; own != "" {
		return own
	}
	if w := phrases[key][v.Lang]; w != "" {
		return w
	}
	return phrases[key]["en"]
}

func (v *view) Asset(name string) string { return v.base + "/_/" + name }
func (v *view) At(path string) string    { return strings.TrimSuffix(v.base+"/"+v.Lang+"/"+path, "/") }
func (v *view) Keep() string             { return fmt.Sprintf(v.Say("keep"), v.t.set.KeepAnswers) }

func (v *view) Foot() template.HTML {
	return template.HTML(rich(v.in(v.FooterText), 1, v.follow)) //nolint:gosec // rich escapes all that it is given
}

func (v *view) in(w words) string { s, _ := w.in(v.Lang, v.t.set.Languages); return s }

func (v *view) to(n *node) string {
	if n == v.t.home() {
		return v.At("")
	}
	return v.At(n.path)
}

// follow is the address that a link leads to, "" when there is nothing there now.
func (v *view) follow(to string) string {
	kind, id, _ := strings.Cut(to, ":")
	switch kind {
	case "page":
		if n := v.t.byID[id]; n != nil && n.Live {
			return v.to(n)
		}
		return ""
	case "file":
		if f := v.files[id]; f != nil {
			return f.To
		}
		return ""
	}
	if !checkTo(to) {
		return ""
	}
	return to
}

// pv is a part of a page on its way out.
type pv struct {
	*view
	P    part
	Down int  // how much lower its headings are
	Bare bool // its title is said already
}

func (p pv) T(w words) string { return p.in(w) }

// Of is the language of a text when it is not the page's.
func (p pv) Of(w words) string {
	if _, l := w.in(p.Lang, p.t.set.Languages); l != p.Lang {
		return l
	}
	return ""
}
func (p pv) Rich(w words) template.HTML { return template.HTML(rich(p.in(w), p.Down, p.follow)) } //nolint:gosec // rich escapes all that it is given
func (p pv) File() *shown               { return p.files[p.P.File] }
func (p pv) Vtt() *shown                { return p.files[p.P.Captions] }
func (p pv) Img() *shown                { return p.files[p.P.Image] }
func (p pv) Link() string               { return p.follow(p.P.To) }
func (p pv) Alt() string {
	if p.P.Decorative {
		return ""
	}
	return p.in(p.P.Alt)
}

func (p pv) Items() []pv { return p.with(p.Down+1, false) }

// Named are the items of which the title is on their tab or lid.
func (p pv) Named() []pv { return p.with(p.Down+1, true) }

func (p pv) with(down int, bare bool) []pv {
	out := []pv{}
	for _, x := range p.P.Items {
		if x, ok := p.t.whole(x); ok {
			out = append(out, pv{p.view, x, min(down, 2), bare})
		}
	}
	return out
}

func (p pv) Head() []words {
	if len(p.P.Rows) == 0 {
		return nil
	}
	return p.P.Rows[0]
}

func (p pv) Body() [][]words {
	if len(p.P.Rows) < 2 {
		return nil
	}
	return p.P.Rows[1:]
}

// H is a heading of the right level.
func (p pv) H(w words) template.HTML {
	text := p.in(w)
	if text == "" || p.Bare {
		return ""
	}
	lang := ""
	if l := p.Of(w); l != "" {
		lang = ` lang="` + l + `"`
	}
	return template.HTML(fmt.Sprintf("<h%d%s>%s</h%[1]d>", 2+p.Down, lang, template.HTMLEscapeString(text))) //nolint:gosec // the text is escaped, and a language is letters
}

// whole puts shared content in its place.
func (t *tree) whole(p part) (part, bool) {
	if p.Type != "shared" {
		return p, true
	}
	s, ok := t.shared[p.Shared]
	s.ID = p.ID
	return s, ok
}

// Own is a kind of content that somebody added.
func (p pv) Own() template.HTML {
	t := p.t.made[p.P.Kind]
	if t == nil {
		return ""
	}
	data := map[string]any{}
	for _, f := range p.t.kinds[p.P.Kind].Fields {
		w := p.P.Values[f.Name]
		switch f.Type {
		case "rich":
			data[f.Name] = p.Rich(w)
		case "image":
			data[f.Name] = ""
			if x := p.files[p.in(w)]; x != nil {
				data[f.Name] = x.To
			}
		case "link":
			data[f.Name] = p.follow(p.in(w))
		default:
			data[f.Name] = p.in(w)
		}
	}
	var b bytes.Buffer
	if t.Execute(&b, data) != nil {
		return ""
	}
	return template.HTML(b.String()) //nolint:gosec // html/template made it
}

type newsItem struct {
	Title, To, About, Day, Date, Lang string
	Img                               *shown
}

type newsList struct {
	Items        []newsItem
	Newer, Older string
}

func (t *tree) news(from string) []*node {
	out := []*node{}
	for _, n := range t.byID {
		if n.Live && n.Kind == "news" && (from == "" || n.Parent != nil && *n.Parent == from) {
			out = append(out, n)
		}
	}
	slices.SortFunc(out, func(a, b *node) int {
		if c := strings.Compare(b.Date, a.Date); c != 0 {
			return c
		}
		return strings.Compare(b.ID, a.ID)
	})
	return out
}

func (p pv) News() newsList {
	all, count := p.t.news(p.P.From), p.P.Count
	if count == 0 {
		count = 6
	}
	from := min(p.from, len(all))
	out := newsList{}
	for _, n := range all[from:min(from+count, len(all))] {
		title, lang := n.Title.in(p.Lang, p.t.set.Languages)
		if lang == p.Lang {
			lang = ""
		}
		out.Items = append(out.Items, newsItem{title, p.to(n), p.in(n.About), day(n.Date), n.Date, lang, p.files[n.Image]})
	}
	if from > 0 {
		out.Newer = fmt.Sprintf("?from=%d", max(0, from-count))
	}
	if from+count < len(all) {
		out.Older = fmt.Sprintf("?from=%d", from+count)
	}
	return out
}

func day(date string) string { return strings.ReplaceAll(date, "-", ".") }

type fieldView struct {
	field
	pv
	ID, Text, Value, Wrong string
}

func (p pv) Form() []fieldView {
	out := []fieldView{}
	for _, f := range p.P.Fields {
		x := fieldView{field: f, pv: p, ID: p.P.ID + "-" + f.Name, Text: p.in(f.Label)}
		if p.wrongIn == p.P.ID {
			x.Value, x.Wrong = p.wrote[f.Name], p.wrong[f.Name]
		}
		out = append(out, x)
	}
	return out
}
func (f fieldView) Options() []string {
	out := []string{}
	for _, c := range f.Choices {
		out = append(out, f.in(c))
	}
	return out
}

func (p pv) Sent() bool   { return p.sentForm == p.P.ID }
func (p pv) Failed() bool { return p.wrongIn == p.P.ID }

var anyID = regexp.MustCompile(`[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}`)

func (v *view) links(m []entry) []link {
	out := []link{}
	for _, e := range m {
		l := link{Text: v.in(e.Label), To: v.follow(e.To), Under: v.links(e.Children)}
		if n := v.t.byID[e.Page]; e.Page != "" {
			if n == nil || !n.Live {
				continue
			}
			l.To = v.to(n)
			if l.Text == "" {
				l.Text = v.in(n.Title)
			}
		}
		if l.To != "" && l.Text != "" {
			out = append(out, l)
		}
	}
	return out
}

// frame is what every page of a site has.
func (g *block) frame(t *tree, lang, base string) *view {
	s := t.set
	v := &view{t: t, g: g, base: base, Lang: lang, Color: s.Color, Trial: g.trial, NoIndex: s.Hidden || g.trial, files: map[string]*shown{}, FooterText: s.Footer, What: "page"}
	v.Name = v.in(s.Name)
	return v
}

// finish fills in what is around the content.
func (g *block) finish(ctx context.Context, v *view, n *node, text string) error {
	s := v.t.set
	text += s.Logo + string(encode(s.Menu)) + string(encode(s.FooterMenu)) + string(encode(v.t.shared))
	each := func(n *node) { text += n.Image }
	for _, n := range v.t.byID {
		if n.Live && n.Kind == "news" {
			each(n)
		}
	}
	rows, err := g.DB().Query(ctx, `SELECT `+fileColumns+`, (SELECT coalesce(array_agg(width ORDER BY width), '{}') FROM file_sizes WHERE file_id = id) FROM files WHERE id::text = ANY ($1)`, anyID.FindAllString(text, -1))
	if err != nil {
		return err
	}
	for rows.Next() {
		f := &shown{}
		if err := rows.Scan(&f.ID, &f.Name, &f.Kind, &f.Size, &f.Width, &f.Height, &f.file.Alt, &f.By, &f.file.At, &f.Sizes); err != nil {
			return err
		}
		f.To = v.base + "/_/files/" + f.ID + "/" + url.PathEscape(f.Name)
		v.files[f.ID] = f
	}
	if err := rows.Err(); err != nil {
		return err
	}
	v.Logo = v.files[s.Logo]
	v.Menu, v.Footer = v.links(s.Menu), v.links(s.FooterMenu)
	at := ""
	if n != nil {
		at = v.to(n)
	}
	for i := range v.Menu {
		m := &v.Menu[i]
		m.Current = at != "" && (at == m.To || m.To != v.At("") && strings.HasPrefix(at, m.To+"/"))
	}
	path := ""
	if n != nil && n != v.t.home() {
		path = n.path
	}
	for _, l := range s.Languages {
		name := tongues[l]
		if name == "" {
			name = strings.ToUpper(l)
		}
		to := strings.TrimSuffix(v.base+"/"+l+"/"+path, "/")
		if v.What == "search" {
			to += "/_/search?q=" + url.QueryEscape(v.Query)
		}
		x := link{Text: name, Short: strings.ToUpper(l[:1]) + l[1:], To: to, Lang: l, Current: l == v.Lang}
		if len(s.Languages) > 1 {
			v.Tongues = append(v.Tongues, x)
		}
		if n != nil && n.Title[l] != "" {
			x.To = g.outside(v.t) + strings.TrimSuffix("/"+l+"/"+path, "/")
			v.Alternate = append(v.Alternate, x)
		}
	}
	v.Canonical = g.outside(v.t) + strings.TrimSuffix("/"+v.Lang+"/"+path, "/")
	if n == nil {
		return nil
	}
	for up := n.up; up != nil; up = up.up {
		if up.Live && up != v.t.home() {
			v.Path = append([]link{{Text: v.in(up.Title), To: v.to(up)}}, v.Path...)
		}
	}
	root := n
	for root.up != nil {
		root = root.up
	}
	for _, u := range root.under {
		if u.Live && u.Kind == "page" {
			v.Section = append(v.Section, link{Text: v.in(u.Title), To: v.to(u), Current: u == n})
		}
	}
	return nil
}

// outside is the address of a site, as others have it.
func (g *block) outside(t *tree) string {
	if t.set.Address != "" {
		return t.set.Address
	}
	return g.address + "/s/" + t.key
}

func (g *block) fill(ctx context.Context, v *view, n *node, c content) error {
	v.Title, v.TitleLang = c.Title.in(v.Lang, v.t.set.Languages)
	v.Foreign = v.TitleLang != v.Lang
	v.About = v.in(c.About)
	v.NoIndex = v.NoIndex || c.Hidden || v.Draft
	v.Day, v.Updated = day(c.Date), n.At.In(ulaanbaatar).Format("2006.01.02")
	if err := g.finish(ctx, v, n, string(encode(c))); err != nil {
		return err
	}
	v.Picture = v.files[c.Image]
	for _, p := range c.Parts {
		if p, ok := v.t.whole(p); ok {
			v.Parts = append(v.Parts, pv{v, p, 0, false})
		}
	}
	about := map[string]any{"@context": "https://schema.org", "@type": "WebPage", "name": v.Title, "url": v.Canonical, "inLanguage": v.TitleLang, "dateModified": n.At.UTC().Format(time.RFC3339), "publisher": map[string]any{"@type": "GovernmentOrganization", "name": v.Name}}
	if n.Kind == "news" {
		about["@type"], about["headline"], about["datePublished"] = "NewsArticle", v.Title, c.Date
	}
	if v.About != "" {
		about["description"] = v.About
	}
	v.Data = about
	return nil
}

var ulaanbaatar = time.FixedZone("Asia/Ulaanbaatar", 8*3600)

const sitePolicy = "default-src 'none'; script-src 'self'; style-src 'self'; font-src 'self'; img-src 'self'; media-src 'self'; connect-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'"

func write(r request, status int, v *view) (any, error) {
	var b bytes.Buffer
	if err := pages.ExecuteTemplate(&b, "page.html", v); err != nil {
		return nil, err
	}
	h := r.W.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", sitePolicy)
	h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	h.Set("Content-Language", v.Lang)
	r.W.WriteHeader(status)
	_, _ = r.W.Write(b.Bytes())
	return blockapi.Sent{}, nil
}

// unchanged answers 304 to a browser that has the page as it is now.
func unchanged(r request, t *tree) bool {
	tag := fmt.Sprintf(`"%s-%d"`, madeWith, t.touched)
	r.W.Header().Set("Cache-Control", "no-cache") // it asks each time, and a page that is published is seen at once
	r.W.Header().Set("ETag", tag)
	if strings.TrimPrefix(r.Header.Get("If-None-Match"), "W/") != tag {
		return false
	}
	r.W.WriteHeader(http.StatusNotModified)
	return true
}

func text(r request, kind, body string) (any, error) {
	r.W.Header().Set("Content-Type", kind+"; charset=utf-8")
	_, _ = r.W.Write([]byte(body))
	return blockapi.Sent{}, nil
}

func sendTo(r request, status int, to string) (any, error) {
	http.Redirect(r.W, r.Request, to, status)
	return blockapi.Sent{}, nil
}

// arrive finds the site and what is asked of it. A site with a domain of its
// own is seen only there: the proxy in front gives https://its.mn/x as /s/its/x.
func (g *block) arrive(r request) (t *tree, base, path string, err error) {
	if t, err = g.tree(r.Context(), r.Param("site")); err != nil {
		return nil, "", "", err
	}
	if !t.set.Open {
		return nil, "", "", missing("site")
	}
	base, path = "/s/"+t.key, strings.Trim(r.Param("*"), "/")
	if u, err := url.Parse(t.set.Address); err == nil && t.set.Address != "" && strings.EqualFold(r.Host, u.Host) {
		base = ""
	}
	return t, base, path, nil
}

func (g *block) visit(r request) (any, error) {
	if name, ok := strings.CutPrefix(r.Param("*"), "_/files/"); ok { // also of a site that is closed: its drafts have them
		id, _, _ := strings.Cut(name, "/")
		return g.serveFile(r, id)
	}
	if name, ok := strings.CutPrefix(r.Param("*"), "_/look/"); ok {
		again, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/look/"+url.PathEscape(name), nil)
		if err != nil {
			return nil, missing("file")
		}
		again.Header = r.Header
		g.Router.ServeHTTP(r.W, again) // what all blocks share, at the site's own address
		return blockapi.Sent{}, nil
	}
	if r.Param("*") == "_/site.css" || r.Param("*") == "_/site.js" {
		r.W.Header().Set("Cache-Control", "no-cache")
		r.W.Header().Set("ETag", `"`+madeWith+`"`)
		http.ServeFileFS(r.W, r.Request, ownFiles, strings.TrimPrefix(r.Param("*"), "_/"))
		return blockapi.Sent{}, nil
	}
	if r.Param("*") == "_/color.css" {
		s, err := g.settingsOf(r.Context(), g.DB(), r.Param("site"))
		if err != nil {
			return nil, err
		}
		return text(r, "text/css", ":root{--site:"+s.Color+"}")
	}
	t, base, path, err := g.arrive(r)
	if err != nil {
		return nil, err
	}
	if base != "" && t.set.Address != "" {
		return sendTo(r, http.StatusMovedPermanently, t.set.Address+"/"+path)
	}
	switch path {
	case "":
		r.W.Header().Set("Vary", "Accept-Language")
		return sendTo(r, http.StatusFound, base+"/"+wanted(r.Header.Get("Accept-Language"), t.set.Languages))
	case "robots.txt":
		if t.set.Hidden || g.trial {
			return text(r, "text/plain", "User-agent: *\nDisallow: /\n")
		}
		return text(r, "text/plain", "User-agent: *\nAllow: /\nSitemap: "+g.outside(t)+"/sitemap.xml\n")
	case "sitemap.xml":
		return g.sitemap(r, t)
	case "llms.txt":
		return g.forModels(r, t)
	}
	lang, path, _ := strings.Cut(path, "/")
	if !slices.Contains(t.set.Languages, lang) {
		v := g.frame(t, t.set.Languages[0], base)
		return g.notThere(r, v)
	}
	v := g.frame(t, lang, base)
	switch path {
	case "_/search":
		return g.search(r, v)
	case "_/feed.xml":
		return g.feed(r, t, lang)
	}
	n := t.byPath[path]
	if path == "" {
		n = t.home()
	}
	if n == nil || !n.Live {
		var id string
		err := g.DB().QueryRow(r.Context(), `SELECT page_id::text FROM moved WHERE site = $1 AND path = $2`, t.key, path).Scan(&id)
		if err != nil && !none(err) {
			return nil, err
		}
		if n = t.byID[id]; n != nil && n.Live {
			return sendTo(r, http.StatusMovedPermanently, v.to(n))
		}
		return g.notThere(r, v)
	}
	if path != "" && n == t.home() {
		return sendTo(r, http.StatusMovedPermanently, v.At(""))
	}
	v.sentForm = r.URL.Query().Get("sent")
	if unchanged(r, t) {
		return blockapi.Sent{}, nil
	}
	c, err := g.publishedContent(r.Context(), n.ID)
	if err != nil {
		return nil, err
	}
	if r.URL.Query().Get("format") == "json" { // the content without how it looks
		r.W.Header().Set("Access-Control-Allow-Origin", "*")
		return map[string]any{"id": n.ID, "kind": n.Kind, "path": n.path, "publishedAt": n.At, "languages": t.set.Languages, "content": c}, nil
	}
	v.from, _ = strconv.Atoi(r.URL.Query().Get("from"))
	v.from = max(0, v.from)
	if err := g.fill(r.Context(), v, n, c); err != nil {
		return nil, err
	}
	return write(r, http.StatusOK, v)
}

func (g *block) publishedContent(ctx context.Context, id string) (c content, err error) {
	err = g.DB().QueryRow(ctx, `SELECT published FROM pages WHERE id = $1 AND published IS NOT NULL`, id).Scan(&c)
	if none(err) {
		err = missing("page")
	}
	return c, err
}

// wanted is the language that a browser asks for first, of those there are.
func wanted(accept string, have []string) string {
	for _, a := range strings.Split(accept, ",") {
		l, _, _ := strings.Cut(strings.TrimSpace(a), ";")
		l, _, _ = strings.Cut(strings.ToLower(l), "-")
		if slices.Contains(have, l) {
			return l
		}
	}
	return have[0]
}

func (g *block) notThere(r request, v *view) (any, error) {
	v.What, v.Title, v.TitleLang, v.NoIndex = "missing", v.Say("notFound"), v.Lang, true
	if err := g.finish(r.Context(), v, nil, ""); err != nil {
		return nil, err
	}
	return write(r, http.StatusNotFound, v)
}

func (g *block) search(r request, v *view) (any, error) {
	v.What, v.Title, v.TitleLang, v.NoIndex = "search", v.Say("search"), v.Lang, true
	v.Query = strings.TrimSpace(r.URL.Query().Get("q"))
	if !utf8.ValidString(v.Query) || len(v.Query) > 200 {
		v.Query = ""
	}
	like := []string{}
	for _, w := range strings.Fields(strings.ToLower(v.Query)) {
		like = append(like, "%"+strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(w)+"%")
	}
	if len(like) > 0 {
		rows, err := g.DB().Query(r.Context(), `SELECT id::text FROM pages WHERE site = $1 AND published IS NOT NULL AND NOT coalesce((published ->> 'hidden')::bool, false)
			AND lower(concat(published -> 'title' ->> $2, ' ', words ->> $2)) LIKE ALL ($3)
			ORDER BY lower(published -> 'title' ->> $2) LIKE ALL ($3) DESC NULLS LAST, published ->> 'date' DESC, id LIMIT 50`, v.t.key, v.Lang, like)
		if err != nil {
			return nil, err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			if n := v.t.byID[id]; n != nil && n.Live {
				v.Found = append(v.Found, link{Text: v.in(n.Title), To: v.to(n), Short: v.in(n.About)})
			}
		}
	}
	if err := g.finish(r.Context(), v, nil, ""); err != nil {
		return nil, err
	}
	return write(r, http.StatusOK, v)
}

func (g *block) showDraft(r request) (any, error) {
	raw, err := base64.RawURLEncoding.DecodeString(r.Param("token"))
	var p previewing
	if err != nil || g.Unseal(raw, "preview", &p) != nil || time.Now().After(p.Until) {
		return nil, missing("draft; ask for a new link")
	}
	at, err := g.page(r.Context(), g.DB(), p.Page, "")
	if err != nil {
		return nil, err
	}
	t, err := g.tree(r.Context(), at.Site)
	if err != nil {
		return nil, err
	}
	n := t.byID[at.ID]
	if n == nil {
		return nil, missing("page")
	}
	lang := r.URL.Query().Get("lang")
	if !slices.Contains(t.set.Languages, lang) {
		lang = t.set.Languages[0]
	}
	v := g.frame(t, lang, "/s/"+t.key)
	v.Draft = true
	if err := g.fill(r.Context(), v, n, at.Content); err != nil {
		return nil, err
	}
	for i := range v.Tongues {
		v.Tongues[i].To = "?lang=" + v.Tongues[i].Lang
	}
	return write(r, http.StatusOK, v)
}

// ---- For machines ----

func (g *block) sitemap(r request, t *tree) (any, error) {
	type alternate struct {
		Rel  string `xml:"rel,attr"`
		Lang string `xml:"hreflang,attr"`
		Href string `xml:"href,attr"`
	}
	type one struct {
		Loc  string      `xml:"loc"`
		Mod  string      `xml:"lastmod"`
		Also []alternate `xml:"http://www.w3.org/1999/xhtml link"`
	}
	set := struct {
		XMLName xml.Name `xml:"http://www.sitemaps.org/schemas/sitemap/0.9 urlset"`
		URLs    []one    `xml:"url"`
	}{}
	if !t.set.Hidden {
		for _, n := range t.inOrder() {
			at, also := []string{}, []alternate{}
			for _, l := range t.set.Languages {
				if n.Title[l] == "" {
					continue
				}
				path := "/" + l + "/" + n.path
				if n == t.home() {
					path = "/" + l
				}
				at, also = append(at, g.outside(t)+path), append(also, alternate{"alternate", l, g.outside(t) + path})
			}
			for _, a := range at {
				set.URLs = append(set.URLs, one{a, n.At.UTC().Format(time.RFC3339), also})
			}
		}
	}
	body, err := xml.Marshal(set)
	if err != nil {
		return nil, err
	}
	return text(r, "application/xml", xml.Header+string(body))
}

// inOrder are the pages that a search engine may have, as the site has them.
func (t *tree) inOrder() []*node {
	out := []*node{}
	var walk func([]*node)
	walk = func(all []*node) {
		for _, n := range all {
			if n.Live && !n.Hidden {
				out = append(out, n)
			}
			walk(n.under)
		}
	}
	walk(t.top)
	return out
}

// forModels is /llms.txt: what there is, for a language model.
func (g *block) forModels(r request, t *tree) (any, error) {
	var b strings.Builder
	line := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	first := t.set.Languages[0]
	fmt.Fprintf(&b, "# %s\n\n", line(t.set.Name[first]))
	if g.trial {
		b.WriteString("> " + phrases["trial"]["en"] + "\n\n")
	}
	b.WriteString("Each page is JSON with ?format=json.\n\n")
	if !t.set.Hidden {
		for _, n := range t.inOrder() {
			title, lang := n.Title.in(first, t.set.Languages)
			about, _ := n.About.in(first, t.set.Languages)
			fmt.Fprintf(&b, "- [%s](%s/%s/%s)", line(title), g.outside(t), lang, n.path)
			if about != "" {
				b.WriteString(": " + line(about))
			}
			b.WriteString("\n")
		}
	}
	return text(r, "text/plain", b.String())
}

func (g *block) feed(r request, t *tree, lang string) (any, error) {
	type item struct {
		Title string `xml:"title"`
		Link  string `xml:"link"`
		ID    string `xml:"guid"`
		About string `xml:"description"`
		Date  string `xml:"pubDate,omitempty"`
	}
	type channel struct {
		Title string `xml:"title"`
		Link  string `xml:"link"`
		About string `xml:"description"`
		Lang  string `xml:"language"`
		Items []item `xml:"item"`
	}
	c := channel{Title: t.set.Name[lang], Link: g.outside(t) + "/" + lang, Lang: lang}
	if c.Title == "" {
		c.Title = t.set.Name[t.set.Languages[0]]
	}
	c.About = c.Title
	for _, n := range t.news("") {
		if n.Hidden || n.Title[lang] == "" || len(c.Items) == 30 {
			continue
		}
		at := g.outside(t) + "/" + lang + "/" + n.path
		i := item{Title: n.Title[lang], Link: at, ID: at, About: n.About[lang]}
		if d, err := time.ParseInLocation(time.DateOnly, n.Date, ulaanbaatar); err == nil {
			i.Date = d.Format(time.RFC1123Z)
		}
		c.Items = append(c.Items, i)
	}
	body, err := xml.Marshal(struct {
		XMLName xml.Name `xml:"rss"`
		Version string   `xml:"version,attr"`
		Channel channel  `xml:"channel"`
	}{Version: "2.0", Channel: c})
	if err != nil {
		return nil, err
	}
	return text(r, "application/rss+xml", xml.Header+string(body))
}

// ---- A form that a visitor sends ----

var telIs = regexp.MustCompile(`^\+?[0-9 ()-]{6,20}$`)

func (f field) right(value string, lang string, all []string) bool {
	switch f.Type {
	case "email":
		a, err := mail.ParseAddress(value)
		return err == nil && a.Address == value
	case "tel":
		return telIs.MatchString(value)
	case "number":
		_, err := strconv.ParseFloat(value, 64)
		return err == nil
	case "date":
		_, err := time.Parse(time.DateOnly, value)
		return err == nil
	case "yes":
		return value == "yes"
	case "choice":
		return slices.ContainsFunc(f.Choices, func(c words) bool { x, _ := c.in(lang, all); return x == value })
	}
	return true
}

func (g *block) send(r request) (any, error) {
	t, base, path, err := g.arrive(r)
	if err != nil {
		return nil, err
	}
	// A page of somebody else sends nothing in a visitor's name.
	if s := r.Header.Get("Sec-Fetch-Site"); s != "" && s != "same-origin" {
		return nil, forbidden("a form is sent from its own page")
	}
	if err := r.ParseForm(); err != nil {
		return nil, blockapi.BadBody(err)
	}
	lang, path, _ := strings.Cut(path, "/")
	n := t.byPath[path]
	if path == "" {
		n = t.home()
	}
	if !slices.Contains(t.set.Languages, lang) || n == nil || !n.Live {
		return nil, missing("page")
	}
	c, err := g.publishedContent(r.Context(), n.ID)
	if err != nil {
		return nil, err
	}
	var form *part
	each(c.Parts, func(p *part) {
		if p.Type == "form" && p.ID == r.PostForm.Get("_form") {
			form = p
		}
	})
	if form == nil {
		return nil, missing("form")
	}
	v := g.frame(t, lang, base)
	done := v.to(n) + "?sent=" + form.ID + "#" + form.ID
	if r.PostForm.Get("_website") != "" { // nobody sees this field: a machine filled it in
		return sendTo(r, http.StatusSeeOther, done)
	}
	v.wrong, v.wrote = map[string]string{}, map[string]string{}
	out := []sent{}
	for _, f := range form.Fields {
		value := strings.TrimSpace(r.PostForm.Get(f.Name))
		label, _ := f.Label.in(lang, t.set.Languages)
		v.wrote[f.Name] = value
		switch {
		case value == "" && f.Required:
			v.wrong[f.Name] = v.Say("mustFill")
		case value != "" && (!utf8.ValidString(value) || utf8.RuneCountInString(value) > 5000 || !f.right(value, lang, t.set.Languages)):
			v.wrong[f.Name] = v.Say("notRight")
		}
		out = append(out, sent{f.Name, label, value})
	}
	if len(v.wrong) > 0 {
		v.wrongIn = form.ID
		if err := g.fill(r.Context(), v, n, c); err != nil {
			return nil, err
		}
		return write(r, http.StatusUnprocessableEntity, v)
	}
	if err := g.InTx(r.Context(), func(tx pgx.Tx) error {
		var lately int
		if err := tx.QueryRow(r.Context(), `SELECT count(*) FROM answers WHERE site = $1 AND at > now() - interval '1 minute'`, t.key).Scan(&lately); err != nil {
			return err
		}
		if lately >= 60 {
			return problem{Status: http.StatusTooManyRequests, Code: "TOO_MANY", Message: "many forms were sent at once: try again in a minute"}
		}
		if _, err := tx.Exec(r.Context(), `INSERT INTO answers (site, page_id, form, data) VALUES ($1, $2, $3, $4)`, t.key, n.ID, form.ID, g.Seal(encode(out), "answer:"+n.ID+form.ID)); err != nil {
			return err
		}
		return g.Broadcast(r.Context(), tx, permManage, eventForm, map[string]any{"site": t.key, "page": n.ID, "form": form.ID})
	}); err != nil {
		return nil, err
	}
	return sendTo(r, http.StatusSeeOther, done)
}
