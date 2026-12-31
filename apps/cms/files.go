package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	_ "image/gif" // to know their size
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blockapi"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/find"
	"github.com/jackc/pgx/v5"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// taken are the files that a site may have. An SVG is not one: it can have a
// script in it.
var taken = map[string]string{".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".gif": "image/gif", ".webp": "image/webp", ".pdf": "application/pdf", ".mp4": "video/mp4", ".mp3": "audio/mpeg",
	".vtt": "text/vtt", ".csv": "text/csv", ".txt": "text/plain; charset=utf-8", ".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", ".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation"}

// looks is what the bytes themselves have to be.
var looks = map[string]string{"image/jpeg": "image/jpeg", "image/png": "image/png", "image/gif": "image/gif", "image/webp": "image/webp", "application/pdf": "application/pdf", "video/mp4": "video/mp4",
	taken[".docx"]: "application/zip", taken[".xlsx"]: "application/zip", taken[".pptx"]: "application/zip"}

const mostPixels = 40_000_000

type file struct {
	ID     string    `json:"id"`
	Name   string    `json:"name"`
	Kind   string    `json:"kind"`
	Size   int64     `json:"size"`
	Width  int       `json:"width"`
	Height int       `json:"height"`
	Alt    words     `json:"alt"`
	By     string    `json:"addedBy"`
	At     time.Time `json:"addedAt"`
}

const fileColumns = `id::text, name, kind, size, width, height, alt, added_by, added_at`

func (g *block) listFiles(r request) (any, error) {
	if err := g.may(r, r.Param("site"), "reader", ""); err != nil {
		return nil, err
	}
	rows, err := g.DB().Query(r.Context(), `SELECT `+fileColumns+` FROM files WHERE site = $1 AND `+find.Where("name || ' ' || alt::text", "$2")+` ORDER BY added_at DESC LIMIT 500`, r.Param("site"), find.Words(r.URL.Query().Get("q")))
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[file])
	return map[string]any{"files": all}, err
}

// anywhere lets through somebody with a role at the site, also only for a part of it.
func (g *block) anywhere(r request, site, role string) error {
	if everything(r) {
		return nil
	}
	all, err := g.rights(r, g.DB())
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(all, func(x right) bool { return x.Site == site && ranks[x.Role] >= ranks[role] }) {
		return g.may(r, site, role, "")
	}
	return nil
}

func (g *block) addFile(r request) (any, error) {
	site := r.Param("site")
	if err := g.anywhere(r, site, "editor"); err != nil {
		return nil, err
	}
	in, head, err := r.FormFile("file")
	if err != nil {
		return nil, blockapi.BadBody(err)
	}
	defer func() { _ = in.Close(); _ = r.MultipartForm.RemoveAll() }()
	body, err := io.ReadAll(io.LimitReader(in, maxFile+1))
	if err != nil {
		return nil, blockapi.BadBody(err)
	}
	var f file
	if err := g.InTx(r.Context(), func(tx pgx.Tx) (err error) {
		if _, err := g.settingsOf(r.Context(), tx, site); err != nil {
			return err
		}
		if f, err = g.keepFile(r, tx, site, head.Filename, words{}, body); err != nil {
			return err
		}
		if err := touch(r.Context(), tx, site); err != nil {
			return err
		}
		return g.audit(r, tx, "file.add", f.ID, map[string]any{"site": site})
	}); err != nil {
		return nil, err
	}
	return blockapi.Created(f), nil
}

func (g *block) keepFile(r request, tx pgx.Tx, site, name string, alt words, body []byte) (f file, err error) {
	name = strings.TrimSpace(path.Base(strings.ReplaceAll(name, `\`, "/")))
	f = file{Name: name, Kind: taken[strings.ToLower(path.Ext(name))], Size: int64(len(body)), Alt: alt, By: who(r), At: time.Now()}
	switch {
	case !utf8.ValidString(name) || len(name) > 300 || strings.ContainsFunc(name, func(c rune) bool { return c < ' ' }):
		return f, invalid("the file's name cannot be read")
	case f.Kind == "" || looks[f.Kind] != "" && http.DetectContentType(body) != looks[f.Kind]:
		return f, problem{Status: http.StatusUnsupportedMediaType, Code: "FILE_KIND", Message: "a site takes jpg, png, gif, webp, pdf, mp4, mp3, vtt, csv, txt, docx, xlsx and pptx, each with what its name says in it"}
	case len(body) == 0 || len(body) > maxFile:
		return f, problem{Status: http.StatusRequestEntityTooLarge, Code: "TOO_LARGE", Message: "a file has up to 20 MB"}
	}
	var smaller map[int][]byte
	if strings.HasPrefix(f.Kind, "image/") {
		c, _, err := image.DecodeConfig(bytes.NewReader(body))
		if err != nil || c.Width*c.Height > mostPixels {
			return f, problem{Status: http.StatusUnsupportedMediaType, Code: "PICTURE", Message: "the picture cannot be read, or has more than 40 million points"}
		}
		f.Width, f.Height = c.Width, c.Height
		if smaller, err = shrink(body, f.Kind, c.Width); err != nil {
			return f, err
		}
	}
	if err := tx.QueryRow(r.Context(), `INSERT INTO files (site, name, kind, size, width, height, alt, content, added_by) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id::text`,
		site, f.Name, f.Kind, f.Size, f.Width, f.Height, f.Alt, body, f.By).Scan(&f.ID); err != nil {
		return f, err
	}
	for w, b := range smaller {
		if _, err := tx.Exec(r.Context(), `INSERT INTO file_sizes (file_id, width, kind, content) VALUES ($1, $2, $3, $4)`, f.ID, w, f.Kind, b); err != nil {
			return f, err
		}
	}
	return f, nil
}

// shrink makes smaller ones of a picture, so that a phone does not fetch what
// it cannot show.
func shrink(body []byte, kind string, width int) (map[int][]byte, error) {
	out := map[int][]byte{}
	if kind != "image/jpeg" && kind != "image/png" || width <= 640 {
		return out, nil
	}
	src, _, err := image.Decode(bytes.NewReader(body))
	if err != nil {
		return nil, problem{Status: http.StatusUnsupportedMediaType, Code: "PICTURE", Message: "the picture cannot be read"}
	}
	for _, w := range []int{640, 1280} {
		if w >= width {
			break
		}
		dst := image.NewRGBA(image.Rect(0, 0, w, max(1, src.Bounds().Dy()*w/src.Bounds().Dx())))
		draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
		var b bytes.Buffer
		if kind == "image/jpeg" {
			err = jpeg.Encode(&b, dst, &jpeg.Options{Quality: 82})
		} else {
			err = png.Encode(&b, dst)
		}
		if err != nil {
			return nil, err
		}
		if b.Len() < len(body) {
			out[w] = b.Bytes()
		}
	}
	return out, nil
}

func (g *block) changeFile(r request) (any, error) {
	var in struct {
		Alt words `json:"alt"`
	}
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	site, err := g.siteOfFile(r, "editor")
	if err != nil {
		return nil, err
	}
	return blockapi.Gone(), g.InTx(r.Context(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), `UPDATE files SET alt = $2 WHERE id = $1`, r.Param("id"), in.Alt); err != nil {
			return err
		}
		return g.audit(r, tx, "file.change", r.Param("id"), map[string]any{"site": site})
	})
}

func (g *block) siteOfFile(r request, role string) (site string, err error) {
	err = g.DB().QueryRow(r.Context(), `SELECT site FROM files WHERE id = $1`, blocksdk.ID(r.Param("id"))).Scan(&site)
	if none(err) {
		return "", missing("file")
	}
	if err != nil {
		return "", err
	}
	return site, g.anywhere(r, site, role)
}

func (g *block) deleteFile(r request) (any, error) {
	site, err := g.siteOfFile(r, "editor")
	if err != nil {
		return nil, err
	}
	return blockapi.Gone(), g.InTx(r.Context(), func(tx pgx.Tx) error {
		var used int
		if err := tx.QueryRow(r.Context(), `SELECT (SELECT count(*) FROM pages WHERE deleted_at IS NULL AND (draft::text LIKE $1 OR published::text LIKE $1)) + (SELECT count(*) FROM shared WHERE part::text LIKE $1) + (SELECT count(*) FROM sites WHERE settings::text LIKE $1)`,
			"%"+r.Param("id")+"%").Scan(&used); err != nil {
			return err
		}
		if used > 0 {
			return problem{Status: http.StatusConflict, Code: "IN_USE", Message: "pages have this file", Details: map[string]any{"pages": used}}
		}
		if _, err := tx.Exec(r.Context(), `DELETE FROM files WHERE id = $1`, r.Param("id")); err != nil {
			return err
		}
		if err := touch(r.Context(), tx, site); err != nil {
			return err
		}
		return g.audit(r, tx, "file.delete", r.Param("id"), map[string]any{"site": site})
	})
}

// serveFile is a file for visitors. Its address has its id in it, and what is
// at an id never changes.
func (g *block) serveFile(r request, id string) (any, error) {
	var kind, name string
	var at time.Time
	var body []byte
	err := g.DB().QueryRow(r.Context(), `SELECT f.kind, f.name, f.added_at, coalesce(s.content, f.content) FROM files f LEFT JOIN file_sizes s ON s.file_id = f.id AND s.width::text = $2 WHERE f.id = $1`, blocksdk.ID(id), r.URL.Query().Get("w")).Scan(&kind, &name, &at, &body)
	if none(err) {
		return nil, missing("file")
	}
	if err != nil {
		return nil, err
	}
	h := r.W.Header()
	h.Set("Content-Type", kind)
	h.Set("Cache-Control", "public, max-age=31536000, immutable")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; media-src 'self'; img-src 'self'")
	if looks[kind] == "application/zip" || strings.HasPrefix(kind, "text/csv") {
		h.Set("Content-Disposition", "attachment")
	}
	http.ServeContent(r.W, r.Request, "", at, bytes.NewReader(body))
	return blockapi.Sent{}, nil
}

// ---- Taking a site out and bringing one in ----

const format = "mn.gerege.cms/1"

type bundle struct {
	Format   string       `json:"format"`
	Settings settings     `json:"settings"`
	Pages    []page       `json:"pages"` // parents first
	Shared   []sharedPart `json:"shared"`
	Files    []file       `json:"files"` // in the zip under files/<id>
}

// export is a zip of a site, or of one page and what is under it: site.json as
// docs in README.md, and the files.
func (g *block) export(r request) (any, error) {
	site := r.Param("site")
	if err := g.may(r, site, "manager", ""); err != nil {
		return nil, err
	}
	b := bundle{Format: format, Shared: []sharedPart{}}
	var err error
	if b.Settings, err = g.settingsOf(r.Context(), g.DB(), site); err != nil {
		return nil, err
	}
	top := r.URL.Query().Get("page")
	rows, err := g.DB().Query(r.Context(), `WITH RECURSIVE down AS (SELECT id, 0 AS depth FROM pages WHERE site = $1 AND deleted_at IS NULL AND CASE WHEN $2 = '' THEN parent IS NULL ELSE id::text = $2 END
		UNION ALL SELECT p.id, depth + 1 FROM pages p JOIN down ON p.parent = down.id WHERE p.deleted_at IS NULL) SELECT `+pageColumns+` FROM pages JOIN down USING (id) ORDER BY depth, place, id`, site, top)
	if err != nil {
		return nil, err
	}
	if b.Pages, err = pgx.CollectRows(rows, pgx.RowToStructByPos[page]); err != nil {
		return nil, err
	}
	all, err := sharedParts(r.Context(), g.DB())
	if err != nil {
		return nil, err
	}
	text := string(encode(b))
	for _, s := range all {
		if strings.Contains(text, `"shared":"`+s.Key+`"`) || top == "" && s.Site == site {
			b.Shared = append(b.Shared, s)
		}
	}
	text = string(encode(b))
	if rows, err = g.DB().Query(r.Context(), `SELECT `+fileColumns+` FROM files WHERE strpos($1, id::text) > 0 OR site = $2 AND $3 = '' ORDER BY added_at, id`, text, site, top); err != nil {
		return nil, err
	}
	if b.Files, err = pgx.CollectRows(rows, pgx.RowToStructByPos[file]); err != nil {
		return nil, err
	}
	total := int64(0)
	for _, f := range b.Files {
		total += f.Size
	}
	if total > maxImport*9/10 {
		return nil, conflict("TOO_LARGE", "there are more than 180 MB of files: take out one page after the other")
	}
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	w, err := z.Create("site.json")
	if err != nil {
		return nil, err
	}
	e := json.NewEncoder(w)
	e.SetIndent("", "  ")
	e.SetEscapeHTML(false)
	if err := e.Encode(b); err != nil {
		return nil, err
	}
	for _, f := range b.Files {
		var body []byte
		if err := g.DB().QueryRow(r.Context(), `SELECT content FROM files WHERE id = $1`, f.ID).Scan(&body); err != nil {
			return nil, err
		}
		if w, err = z.Create("files/" + f.ID); err != nil {
			return nil, err
		}
		if _, err := w.Write(body); err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	if err := g.InTx(r.Context(), func(tx pgx.Tx) error {
		return g.audit(r, tx, "site.export", site, map[string]any{"pages": len(b.Pages), "files": len(b.Files)})
	}); err != nil {
		return nil, err
	}
	return blockapi.File("application/zip", site+".zip", out.Bytes()), nil
}

// bringIn takes such a zip into a site that has no pages yet, or under one of
// its pages. The pages come as drafts, or published with ?publish=true.
func (g *block) bringIn(r request) (any, error) {
	site, q := r.Param("site"), r.URL.Query()
	if !keyIs.MatchString(site) {
		return nil, invalid("a site's key is small letters, digits and -")
	}
	if err := g.may(r, site, "manager", ""); err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, blockapi.BadBody(err)
	}
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, invalid("the body is a zip that a site was exported to")
	}
	read := func(name string, most int64) ([]byte, error) {
		f, err := z.Open(name)
		if err != nil {
			return nil, invalid("the zip has no " + name)
		}
		defer func() { _ = f.Close() }()
		body, err := io.ReadAll(io.LimitReader(f, most+1))
		if err != nil || int64(len(body)) > most {
			return nil, invalid(name + " cannot be read or is too large")
		}
		return body, nil
	}
	var b bundle
	body, err := read("site.json", 50<<20)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(body, &b); err != nil || b.Format != format {
		return nil, invalid("site.json is not of the format " + format)
	}
	if err := b.Settings.check(); err != nil {
		return nil, err
	}
	var top *string
	if p := q.Get("parent"); p != "" {
		top = &p
	}
	count := 0
	err = g.InTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		if _, err := tx.Exec(ctx, `INSERT INTO sites (key, settings) VALUES ($1, $2) ON CONFLICT DO NOTHING`, site, b.Settings); err != nil {
			return err
		}
		if err := g.parentFits(ctx, tx, site, "", top); err != nil {
			return err
		}
		if top == nil {
			var has bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM pages WHERE site = $1 AND deleted_at IS NULL)`, site).Scan(&has); err != nil {
				return err
			}
			if has {
				return conflict("HAS_PAGES", "the site has pages: say with parent under which one")
			}
		}
		pairs, total := []string{}, 0
		for _, f := range b.Files {
			if !uuidIs.MatchString(f.ID) {
				return invalid("a file has an id")
			}
			body, err := read("files/"+f.ID, maxFile)
			if err != nil {
				return err
			}
			if total += len(body); total > 2*maxImport {
				return invalid("the files are too large")
			}
			kept, err := g.keepFile(r, tx, site, f.Name, f.Alt, body)
			if err != nil {
				return err
			}
			pairs = append(pairs, f.ID, kept.ID)
		}
		swap := strings.NewReplacer(pairs...)
		again := func(v, into any) error { return json.Unmarshal([]byte(swap.Replace(string(encode(v)))), into) }
		for i := range b.Pages {
			p := &b.Pages[i]
			if err := again(p.Content, &p.Content); err != nil {
				return err
			}
			if !uuidIs.MatchString(p.ID) || !okSlug(p.Slug) || p.Kind != "page" && p.Kind != "news" {
				return invalid(fmt.Sprintf("page %d has no good id, slug or kind", i+1))
			}
			if err := p.Content.check(); err != nil {
				return err
			}
		}
		ids, err := g.insertAll(r, tx, site, b.Pages, top, "import")
		if err != nil {
			return err
		}
		count = len(ids)
		for old, id := range ids {
			pairs = append(pairs, old, id)
		}
		swap = strings.NewReplacer(pairs...)
		for _, s := range b.Shared { // one that is there already stays
			parts := []part{{}}
			if err := again(s.Part, &parts[0]); err != nil {
				return err
			}
			if err := checkParts(parts, 0, map[string]bool{}); err != nil {
				return err
			}
			if !keyIs.MatchString(s.Key) {
				return invalid("shared content has a key")
			}
			if _, err := tx.Exec(ctx, `INSERT INTO shared (key, site, name, part, updated_by) VALUES ($1, $2, $3, $4, $5) ON CONFLICT DO NOTHING`, s.Key, site, s.Name, parts[0], who(r)); err != nil {
				return err
			}
		}
		if top == nil {
			var s settings
			if err := again(b.Settings, &s); err != nil {
				return err
			}
			s.Address = "" // the site that it is from has it
			if _, err := tx.Exec(ctx, `UPDATE sites SET settings = $2 WHERE key = $1`, site, s); err != nil {
				return err
			}
		}
		if q.Get("publish") == "true" {
			if err := g.publishAll(ctx, r, tx, ids); err != nil {
				return err
			}
		}
		if err := touch(ctx, tx, ""); err != nil {
			return err
		}
		return g.audit(r, tx, "site.import", site, map[string]any{"pages": count, "files": len(b.Files)})
	})
	return map[string]any{"pages": count, "files": len(b.Files)}, err
}

func (g *block) publishAll(ctx context.Context, r request, tx pgx.Tx, ids map[string]string) error {
	for _, id := range ids {
		p, err := g.page(ctx, tx, id, "")
		if err != nil {
			return err
		}
		if err := g.good(ctx, tx, p); err != nil {
			return err
		}
		if err := g.goLive(r, tx, p); err != nil {
			return err
		}
	}
	return nil
}
