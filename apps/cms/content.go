package main

import (
	"context"
	"fmt"
	"html"
	"math"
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

// words is a text in the languages of a site.
type words map[string]string

// in is the text in a language, or in the first one that has it.
func (w words) in(lang string, all []string) (text, of string) {
	if w[lang] != "" {
		return w[lang], lang
	}
	for _, l := range all {
		if w[l] != "" {
			return w[l], l
		}
	}
	return "", lang
}

type entry struct {
	Page     string  `json:"page,omitempty"` // or To
	To       string  `json:"to,omitempty"`
	Label    words   `json:"label,omitempty"` // the page's title, unless it is given
	Children []entry `json:"children,omitempty"`
}

// settings are of a site: all of it can be given as a file.
type settings struct {
	Name        words            `json:"name"`
	Languages   []string         `json:"languages"` // the first is the one that every text has
	Address     string           `json:"address"`   // https, when the site has a domain of its own
	Color       string           `json:"color"`
	Logo        string           `json:"logo"`
	Menu        []entry          `json:"menu"`
	Footer      words            `json:"footer"`
	FooterMenu  []entry          `json:"footerMenu"`
	Home        string           `json:"home"` // the page that is seen first
	KeepAnswers int              `json:"keepAnswers"`
	Phrases     map[string]words `json:"phrases"` // instead of the block\'s own words, and for languages that it does not have
	Hidden      bool             `json:"hidden"`  // from search engines
	Open        bool             `json:"open"`
}

type field struct {
	Name     string  `json:"name"`
	Label    words   `json:"label"`
	Type     string  `json:"type"` // text, long, email, tel, number, date, choice, yes
	Required bool    `json:"required"`
	Choices  []words `json:"choices,omitempty"`
}

// part is a piece of a page. What of it counts depends on its type.
type part struct {
	ID         string           `json:"id"`
	Type       string           `json:"type"`
	Title      words            `json:"title,omitempty"`
	Text       words            `json:"text,omitempty"`
	Image      string           `json:"image,omitempty"` // a file, as the next ones
	Alt        words            `json:"alt,omitempty"`
	Decorative bool             `json:"decorative,omitempty"` // the picture says nothing that the text does not
	File       string           `json:"file,omitempty"`
	Captions   string           `json:"captions,omitempty"` // of a video, a .vtt
	To         string           `json:"to,omitempty"`
	Button     words            `json:"button,omitempty"`
	Items      []part           `json:"items,omitempty"`
	Columns    int              `json:"columns,omitempty"`
	Rows       [][]words        `json:"rows,omitempty"`
	From       string           `json:"from,omitempty"` // the page under which the news are
	Count      int              `json:"count,omitempty"`
	Fields     []field          `json:"fields,omitempty"`
	Shared     string           `json:"shared,omitempty"`
	Kind       string           `json:"kind,omitempty"`
	Values     map[string]words `json:"values,omitempty"`
}

type content struct {
	Title  words    `json:"title"`
	About  words    `json:"about"` // for search engines and lists
	Image  string   `json:"image"`
	Date   string   `json:"date"` // of news
	Tags   []string `json:"tags"`
	Hidden bool     `json:"hidden"` // from search engines and the site's own search
	Parts  []part   `json:"parts"`
}

var partTypes = []string{"text", "image", "slider", "banner", "table", "accordion", "tabs", "files", "news", "form", "grid", "cards", "video", "shared", "custom"}

var (
	keyIs   = regexp.MustCompile(`^[a-z][a-z0-9-]{1,40}$`)
	slugIs  = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	langIs  = regexp.MustCompile(`^[a-z]{2,3}$`)
	colorIs = regexp.MustCompile(`^#[0-9a-f]{6}$`)
	uuidIs  = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
	nameIs  = regexp.MustCompile(`^[a-z][a-z0-9_]{0,40}$`)
)

// checkTo takes an address that a link may have: a page or a file of the block,
// or somewhere outside.
func checkTo(to string) bool {
	if kind, id, ok := strings.Cut(to, ":"); ok && (kind == "page" || kind == "file") {
		return uuidIs.MatchString(id)
	}
	u, err := url.Parse(to)
	if err != nil || len(to) > 2000 || strings.ContainsAny(to, " \"<>") {
		return false
	}
	return u.Scheme == "https" && u.Host != "" || u.Scheme == "http" && u.Host != "" || (u.Scheme == "mailto" || u.Scheme == "tel") && u.Opaque != ""
}

func (c *content) check() error {
	if len(encode(c)) > 700<<10 {
		return invalid("the page is too long")
	}
	if c.Date != "" {
		if _, err := time.Parse(time.DateOnly, c.Date); err != nil {
			return invalid("date is a day like 2027-03-01")
		}
	}
	if c.Image != "" && !uuidIs.MatchString(c.Image) {
		return invalid("image is a file's id")
	}
	seen := map[string]bool{}
	return checkParts(c.Parts, 0, seen)
}

func checkParts(parts []part, depth int, seen map[string]bool) error {
	if depth > 3 {
		return invalid("parts are inside each other more than three times")
	}
	for i := range parts {
		p := &parts[i]
		if p.ID == "" {
			p.ID = newID()
		}
		if !nameIs.MatchString(p.ID) || seen[p.ID] {
			return invalid("each part has an id of its own")
		}
		seen[p.ID] = true
		if !slices.Contains(partTypes, p.Type) {
			return invalid("a part's type is one of " + strings.Join(partTypes, ", "))
		}
		if p.To != "" && !checkTo(p.To) {
			return invalid(p.To + " is not an address that a link can have")
		}
		for _, id := range []string{p.Image, p.File, p.Captions, p.From} {
			if id != "" && !uuidIs.MatchString(id) {
				return invalid("image, file and from are ids")
			}
		}
		if p.Columns < 0 || p.Columns > 4 || p.Count < 0 || p.Count > 50 || p.Shared != "" && !keyIs.MatchString(p.Shared) || p.Kind != "" && !keyIs.MatchString(p.Kind) {
			return invalid("columns are up to 4, count is up to 50, shared and kind are keys")
		}
		names := map[string]bool{}
		for _, f := range p.Fields {
			if !nameIs.MatchString(f.Name) || names[f.Name] || !slices.Contains([]string{"text", "long", "email", "tel", "number", "date", "choice", "yes"}, f.Type) || f.Type == "choice" && len(f.Choices) == 0 {
				return invalid("a form's fields have each a name and a type")
			}
			names[f.Name] = true
		}
		if err := checkParts(p.Items, depth+1, seen); err != nil {
			return err
		}
	}
	return nil
}

// each goes through all parts, also those inside others.
func each(parts []part, do func(*part)) {
	for i := range parts {
		do(&parts[i])
		each(parts[i].Items, do)
	}
}

type fault struct {
	Part string `json:"part"`
	Code string `json:"code"`
	What string `json:"what"`
}

// faults are what keeps a page from being published: what a visitor could not
// read, or would find broken.
func (g *block) faults(ctx context.Context, q blockapi.Querier, site string, s settings, c content) ([]fault, error) {
	out := []fault{}
	first := s.Languages[0]
	add := func(part, code, what string) { out = append(out, fault{part, code, what}) }
	if strings.TrimSpace(c.Title[first]) == "" {
		add("", "NO_TITLE", first)
	}
	pages, files, shared, kinds := map[string][]string{}, map[string][]string{}, map[string][]string{}, map[string][]string{}
	if c.Image != "" {
		files[c.Image] = append(files[c.Image], "")
	}
	all, err := g.kindsOf(ctx, q)
	if err != nil {
		return nil, err
	}
	own := map[string]kind{}
	for _, k := range all {
		own[k.Key] = k
	}
	link := func(part, to string) {
		kind, id, _ := strings.Cut(to, ":")
		switch kind {
		case "page":
			pages[id] = append(pages[id], part)
		case "file":
			files[id] = append(files[id], part)
		}
	}
	each(c.Parts, func(p *part) {
		if p.Image != "" {
			files[p.Image] = append(files[p.Image], p.ID)
			if !p.Decorative && p.Alt[first] == "" {
				add(p.ID, "NO_ALT", "")
			}
		}
		if p.File != "" {
			files[p.File] = append(files[p.File], p.ID)
		}
		if p.From != "" {
			pages[p.From] = append(pages[p.From], p.ID)
		}
		if p.Type == "shared" {
			shared[p.Shared] = append(shared[p.Shared], p.ID)
		}
		if p.Type == "custom" {
			kinds[p.Kind] = append(kinds[p.Kind], p.ID)
		}
		if p.Captions != "" {
			files[p.Captions] = append(files[p.Captions], p.ID)
		}
		if p.Type == "video" && p.Captions == "" && p.Text[first] == "" {
			add(p.ID, "NO_CAPTIONS", "")
		}
		if p.Type == "image" && p.Image == "" || p.Type == "video" && p.File == "" {
			add(p.ID, "NO_FILE", "")
		}
		if p.Type == "form" {
			if len(p.Fields) == 0 {
				add(p.ID, "NO_FIELDS", "")
			}
			for _, f := range p.Fields {
				if f.Label[first] == "" {
					add(p.ID, "NO_LABEL", f.Name)
				}
			}
		}
		if (p.Type == "accordion" || p.Type == "tabs") && slices.ContainsFunc(p.Items, func(x part) bool { return x.Title[first] == "" }) {
			add(p.ID, "NO_LABEL", "")
		}
		link(p.ID, p.To)
		texts := []words{p.Text}
		if k := own[p.Kind]; p.Type == "custom" {
			for _, f := range k.Fields {
				v := p.Values[f.Name][first]
				switch {
				case v == "":
				case f.Type == "image":
					files[v] = append(files[v], p.ID)
					if p.Values[f.Name+"_alt"][first] == "" {
						add(p.ID, "NO_ALT", f.Name)
					}
				case f.Type == "link":
					if !checkTo(v) {
						add(p.ID, "BAD_LINK", v)
					}
					link(p.ID, v)
				case f.Type == "rich":
					texts = append(texts, p.Values[f.Name])
				}
			}
		}
		for _, r := range p.Rows {
			texts = append(texts, r...)
		}
		for _, w := range texts {
			for _, t := range w {
				for _, m := range linkIs.FindAllStringSubmatch(t, -1) {
					if !checkTo(m[2]) {
						add(p.ID, "BAD_LINK", m[2])
					}
					link(p.ID, m[2])
				}
			}
		}
	})
	for _, x := range []struct {
		used map[string][]string
		sql  string
		code string
	}{
		{pages, `SELECT id::text FROM pages WHERE id::text = ANY ($1) AND site = $2 AND deleted_at IS NULL`, "NO_PAGE"},
		{files, `SELECT id::text FROM files WHERE id::text = ANY ($1) AND $2 <> ''`, "NO_FILE"},
		{shared, `SELECT key FROM shared WHERE key = ANY ($1) AND $2 <> ''`, "NO_SHARED"},
		{kinds, `SELECT key FROM kinds WHERE key = ANY ($1) AND $2 <> ''`, "NO_KIND"},
	} {
		if len(x.used) == 0 {
			continue
		}
		ids := []string{}
		for id := range x.used {
			ids = append(ids, id)
		}
		rows, err := q.Query(ctx, x.sql, ids, site)
		if err != nil {
			return nil, err
		}
		have, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return nil, err
		}
		slices.Sort(ids)
		for _, id := range ids {
			if !slices.Contains(have, id) {
				for _, at := range x.used[id] {
					add(at, x.code, id)
				}
			}
		}
	}
	return out, nil
}

// text is all that a page says in a language, for the search.
func (c *content) text(lang string) string {
	var b strings.Builder
	say := func(w words) {
		if w[lang] != "" {
			b.WriteString(plain(w[lang]) + "\n")
		}
	}
	say(c.About)
	each(c.Parts, func(p *part) {
		say(p.Title)
		say(p.Text)
		say(p.Button)
		for _, r := range p.Rows {
			for _, w := range r {
				say(w)
			}
		}
		for _, w := range p.Values {
			say(w)
		}
	})
	return b.String()
}

// ---- The marks in a text ----

var (
	linkIs   = regexp.MustCompile(`\[([^\]\n]+)\]\(([^)\s]+)\)`)
	strongIs = regexp.MustCompile(`\*\*([^*\n]+)\*\*`)
	weakIs   = regexp.MustCompile(`\*([^*\n]+)\*`)
	numberIs = regexp.MustCompile(`^\d+\. `)
	marks    = regexp.MustCompile(`(?m)^(#{2,3} |- |\d+\. |> )|\*`)
)

// plain is a text without its marks.
func plain(s string) string { return marks.ReplaceAllString(linkIs.ReplaceAllString(s, "$1"), "") }

// rich makes HTML of a text: paragraphs, ## headings, lists, > quotations, **,
// * and links. Everything else in it is only text. link gives the address of a
// link, or "" when it leads nowhere; headings are down lower.
func rich(s string, down int, link func(string) string) string {
	var b strings.Builder
	inline := func(t string) string {
		t = html.EscapeString(t)
		held := []string{}
		t = linkIs.ReplaceAllStringFunc(t, func(m string) string {
			x := linkIs.FindStringSubmatch(m)
			to := link(html.UnescapeString(x[2]))
			if to == "" {
				return x[1]
			}
			held = append(held, `<a href="`+html.EscapeString(to)+`">`+strongIs.ReplaceAllString(x[1], "<strong>$1</strong>")+`</a>`)
			return fmt.Sprintf("\x00%d\x00", len(held)-1) // so that no mark is looked for in an address
		})
		t = weakIs.ReplaceAllString(strongIs.ReplaceAllString(t, "<strong>$1</strong>"), "<em>$1</em>")
		for i, h := range held {
			t = strings.Replace(t, fmt.Sprintf("\x00%d\x00", i), h, 1)
		}
		return strings.ReplaceAll(t, "\n", "<br>")
	}
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r", ""), "\x00", "")
	list := func(tag string, lines []string, cut func(string) string) {
		b.WriteString("<" + tag + ">")
		for _, l := range lines {
			b.WriteString("<li>" + inline(cut(l)) + "</li>")
		}
		b.WriteString("</" + tag + ">")
	}
	all := func(lines []string, is func(string) bool) bool {
		return !slices.ContainsFunc(lines, func(l string) bool { return !is(l) })
	}
	starts := func(p string) func(string) bool { return func(l string) bool { return strings.HasPrefix(l, p) } }
	for _, p := range regexp.MustCompile(`\n\s*\n`).Split(strings.TrimSpace(s), -1) {
		lines := strings.Split(strings.TrimSpace(p), "\n")
		for len(lines) > 0 {
			if h, ok := strings.CutPrefix(lines[0], "## "); ok {
				fmt.Fprintf(&b, "<h%d>%s</h%[1]d>", 2+down, inline(h))
			} else if h, ok := strings.CutPrefix(lines[0], "### "); ok {
				fmt.Fprintf(&b, "<h%d>%s</h%[1]d>", 3+down, inline(h))
			} else {
				break
			}
			lines = lines[1:]
		}
		switch {
		case len(lines) == 0 || len(lines) == 1 && lines[0] == "":
		case all(lines, starts("- ")):
			list("ul", lines, func(l string) string { return l[2:] })
		case all(lines, numberIs.MatchString):
			list("ol", lines, func(l string) string { return numberIs.ReplaceAllString(l, "") })
		case all(lines, starts("> ")):
			for i := range lines {
				lines[i] = lines[i][2:]
			}
			b.WriteString("<blockquote><p>" + inline(strings.Join(lines, "\n")) + "</p></blockquote>")
		default:
			b.WriteString("<p>" + inline(strings.Join(lines, "\n")) + "</p>")
		}
	}
	return b.String()
}

// ---- Settings ----

// contrast is how well white text is read on a colour (WCAG 2.2, 1.4.3).
func contrast(color string) float64 {
	l := 0.0
	for i, weight := range []float64{0.2126, 0.7152, 0.0722} {
		n, _ := strconv.ParseUint(color[1+2*i:3+2*i], 16, 8)
		c := float64(n) / 255
		if c <= 0.04045 {
			c /= 12.92
		} else {
			c = math.Pow((c+0.055)/1.055, 2.4)
		}
		l += weight * c
	}
	return 1.05 / (l + 0.05)
}

func (s *settings) check() error {
	s.Color = strings.ToLower(s.Color)
	if s.Color == "" {
		s.Color = "#0a43e0"
	}
	if s.KeepAnswers == 0 {
		s.KeepAnswers = 90
	}
	switch {
	case len(s.Languages) == 0 || len(s.Languages) > 20 || slices.ContainsFunc(s.Languages, func(l string) bool { return !langIs.MatchString(l) }):
		return invalid("languages are codes like mn")
	case strings.TrimSpace(s.Name[s.Languages[0]]) == "" || utf8.RuneCountInString(s.Name[s.Languages[0]]) > 120:
		return invalid("the site has a name in its first language")
	case !colorIs.MatchString(s.Color):
		return invalid("color is like #0a43e0")
	case contrast(s.Color) < 4.5:
		return problem{Status: 400, Code: "CONTRAST", Message: "white text cannot be read well on this colour"}
	case s.Address != "" && (!webAddress(s.Address) || strings.HasSuffix(s.Address, "/")):
		return invalid("address is https, without a / at the end")
	case s.Logo != "" && !uuidIs.MatchString(s.Logo), s.Home != "" && !uuidIs.MatchString(s.Home):
		return invalid("logo and home are ids")
	case s.KeepAnswers < 1 || s.KeepAnswers > 3650:
		return invalid("keepAnswers is a number of days")
	}
	for i, l := range s.Languages {
		if slices.Contains(s.Languages[:i], l) {
			return invalid("a language is there twice")
		}
	}
	return checkMenu(append(slices.Clone(s.Menu), s.FooterMenu...), 0)
}

func checkMenu(m []entry, depth int) error {
	if len(m) > 60 || depth > 1 && len(m) > 0 {
		return invalid("a menu has up to 60 entries, and one level under them")
	}
	for _, e := range m {
		if e.Page != "" && !uuidIs.MatchString(e.Page) || e.To != "" && !checkTo(e.To) {
			return invalid("an entry of a menu leads to a page or an address")
		}
		if err := checkMenu(e.Children, depth+1); err != nil {
			return err
		}
	}
	return nil
}
