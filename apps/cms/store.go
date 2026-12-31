package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blockapi"
	"github.com/jackc/pgx/v5"
)

// newID is for a part of a page.
func newID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b) // it never fails
	return "p" + hex.EncodeToString(b)
}

// touch says that visitors may see something else now. "" is for every site.
func touch(ctx context.Context, tx pgx.Tx, site string) error {
	_, err := tx.Exec(ctx, `UPDATE sites SET touched = touched + 1 WHERE $1 = '' OR key = $1`, site)
	return err
}

// ---- Sites ----

func (g *block) settingsOf(ctx context.Context, q blockapi.Querier, site string) (s settings, err error) {
	err = q.QueryRow(ctx, `SELECT settings FROM sites WHERE key = $1`, site).Scan(&s)
	if none(err) {
		err = missing("site")
	}
	return s, err
}

func (g *block) showSite(r request) (any, error) {
	if err := g.may(r, r.Param("site"), "reader", ""); err != nil {
		return nil, err
	}
	return g.settingsOf(r.Context(), g.DB(), r.Param("site"))
}

func (g *block) saveSite(r request) (any, error) {
	key, s := r.Param("site"), settings{Open: true}
	if !keyIs.MatchString(key) {
		return nil, invalid("a site's key is small letters, digits and -")
	}
	if err := r.Read(&s); err != nil {
		return nil, err
	}
	if err := g.may(r, key, "manager", ""); err != nil {
		return nil, err
	}
	if err := s.check(); err != nil {
		return nil, err
	}
	return s, g.InTx(r.Context(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), `INSERT INTO sites (key, settings) VALUES ($1, $2) ON CONFLICT (key) DO UPDATE SET settings = $2, touched = sites.touched + 1`, key, s); err != nil {
			return err
		}
		return g.audit(r, tx, "site.save", key, nil)
	})
}

// ---- Pages ----

type page struct {
	ID          string     `json:"id"`
	Site        string     `json:"site"`
	Parent      *string    `json:"parent"`
	Kind        string     `json:"kind"`
	Slug        string     `json:"slug"`
	Place       int        `json:"place"`
	State       string     `json:"state"`
	Comment     string     `json:"comment"`
	Version     int        `json:"version"`
	Live        bool       `json:"live"`
	PublishOn   *time.Time `json:"publishOn"`
	PublishedAt *time.Time `json:"publishedAt"`
	By          string     `json:"updatedBy"`
	At          time.Time  `json:"updatedAt"`
	Content     content    `json:"content"`
}

const pageColumns = `id::text, site, parent::text, kind, slug, place, state, comment, version, published IS NOT NULL, publish_on, published_at, updated_by, updated_at, draft`

func (g *block) page(ctx context.Context, q blockapi.Querier, id, lock string) (page, error) {
	rows, err := q.Query(ctx, `SELECT `+pageColumns+` FROM pages WHERE id = $1 AND deleted_at IS NULL`+lock, blocksdk.ID(id))
	if err != nil {
		return page{}, err
	}
	p, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[page])
	if none(err) {
		err = missing("page")
	}
	return p, err
}

func (g *block) listPages(r request) (any, error) {
	site := r.Param("site")
	if err := g.may(r, site, "reader", ""); err != nil {
		return nil, err
	}
	rows, err := g.DB().Query(r.Context(), `SELECT id::text, site, parent::text, kind, slug, place, state, comment, version, published IS NOT NULL, publish_on, published_at, updated_by, updated_at,
		jsonb_build_object('title', draft -> 'title', 'date', draft -> 'date') FROM pages WHERE site = $1 AND deleted_at IS NULL ORDER BY place, draft ->> 'date' DESC, id`, site)
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[page])
	return map[string]any{"pages": all}, err
}

func (g *block) showPage(r request) (any, error) {
	p, err := g.page(r.Context(), g.DB(), r.Param("id"), "")
	if err != nil {
		return nil, err
	}
	if err := g.may(r, p.Site, "reader", p.ID); err != nil {
		return nil, err
	}
	return g.withFaults(r, p)
}

// withFaults is a page and what keeps it from being published.
func (g *block) withFaults(r request, p page) (any, error) {
	s, err := g.settingsOf(r.Context(), g.DB(), p.Site)
	if err != nil {
		return nil, err
	}
	f, err := g.faults(r.Context(), g.DB(), p.Site, s, p.Content)
	return struct {
		page
		Faults []fault `json:"faults"`
	}{p, f}, err
}

type writing struct {
	Version int      `json:"version"` // of the page that is changed: somebody else may have saved it since
	Parent  *string  `json:"parent"`
	Kind    string   `json:"kind"`
	Slug    string   `json:"slug"`
	Place   *int     `json:"place"`
	Content *content `json:"content"`
}

// okSlug reports whether a page may be at this address. One with _ is the site's own.
func okSlug(s string) bool { return slugIs.MatchString(s) && len(s) <= 100 }

func (g *block) parentFits(ctx context.Context, tx pgx.Tx, site, id string, parent *string) error {
	if parent == nil {
		return nil
	}
	var ok, loop bool
	if err := tx.QueryRow(ctx, `WITH RECURSIVE up AS (SELECT id, parent FROM pages WHERE id = $1 AND site = $2 AND deleted_at IS NULL UNION SELECT p.id, p.parent FROM pages p JOIN up ON p.id = up.parent)
		SELECT EXISTS (SELECT FROM up), EXISTS (SELECT FROM up WHERE id = $3)`, blocksdk.ID(*parent), site, blocksdk.ID(id)).Scan(&ok, &loop); err != nil {
		return err
	}
	if !ok || loop {
		return invalid("a page is under another one of its site, and not under itself")
	}
	return nil
}

func (g *block) makePage(r request) (any, error) {
	site, in := r.Param("site"), writing{Kind: "page"}
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	at := ""
	if in.Parent != nil {
		at = *in.Parent
	}
	if err := g.may(r, site, "editor", at); err != nil {
		return nil, err
	}
	if in.Content == nil || !okSlug(in.Slug) || in.Kind != "page" && in.Kind != "news" {
		return nil, invalid("a page has a kind, a slug of small letters, digits and -, and content")
	}
	if err := in.Content.check(); err != nil {
		return nil, err
	}
	place := 0
	if in.Place != nil {
		place = *in.Place
	}
	var p page
	if err := g.InTx(r.Context(), func(tx pgx.Tx) error {
		if _, err := g.settingsOf(r.Context(), tx, site); err != nil {
			return err
		}
		if err := g.parentFits(r.Context(), tx, site, "", in.Parent); err != nil {
			return err
		}
		id, err := g.insertPage(r, tx, site, in.Parent, in.Kind, in.Slug, place, *in.Content, "make")
		if err != nil {
			return err
		}
		if p, err = g.page(r.Context(), tx, id, ""); err != nil {
			return err
		}
		return g.audit(r, tx, "page.make", id, map[string]any{"site": site})
	}); err != nil {
		return nil, err
	}
	out, err := g.withFaults(r, p)
	return blockapi.Created(out), err
}

func (g *block) insertPage(r request, tx pgx.Tx, site string, parent *string, kind, slug string, place int, c content, action string) (id string, err error) {
	if err = tx.QueryRow(r.Context(), `INSERT INTO pages (site, parent, kind, slug, place, draft, updated_by) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id::text`, site, parent, kind, slug, place, c, who(r)).Scan(&id); err != nil {
		return "", err
	}
	return id, version(r, tx, id, 1, action, c)
}

func version(r request, tx pgx.Tx, id string, n int, action string, c content) error {
	_, err := tx.Exec(r.Context(), `INSERT INTO versions (page_id, version, action, content, by_whom) VALUES ($1, $2, $3, $4, $5)`, id, n, action, c, who(r))
	return err
}

// change runs do on a page that somebody may change, and answers how it is then.
func (g *block) change(r request, role, action string, do func(tx pgx.Tx, p page) error) (any, error) {
	before, err := g.page(r.Context(), g.DB(), r.Param("id"), "")
	if err != nil {
		return nil, err
	}
	if err := g.may(r, before.Site, role, before.ID); err != nil {
		return nil, err
	}
	var after page
	if err := g.InTx(r.Context(), func(tx pgx.Tx) error {
		p, err := g.page(r.Context(), tx, before.ID, " FOR UPDATE")
		if err != nil {
			return err
		}
		if err := do(tx, p); err != nil {
			return err
		}
		if err := touch(r.Context(), tx, p.Site); err != nil {
			return err
		}
		if after, err = g.page(r.Context(), tx, p.ID, ""); err != nil {
			return err
		}
		return g.audit(r, tx, action, p.ID, map[string]any{"site": p.Site, "version": after.Version})
	}); err != nil {
		return nil, err
	}
	return g.withFaults(r, after)
}

func (g *block) savePage(r request) (any, error) {
	var in writing
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	if in.Content == nil || !okSlug(in.Slug) {
		return nil, invalid("a page has a slug of small letters, digits and -, and content")
	}
	if err := in.Content.check(); err != nil {
		return nil, err
	}
	return g.change(r, "editor", "page.save", func(tx pgx.Tx, p page) error {
		if in.Version != p.Version {
			return problem{Status: http.StatusConflict, Code: "CHANGED", Message: "somebody has saved this page since you opened it", Details: map[string]any{"by": p.By, "version": p.Version}}
		}
		place := p.Place
		if in.Place != nil {
			place = *in.Place
		}
		same := func(a, b *string) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }
		if in.Slug != p.Slug || !same(in.Parent, p.Parent) || place != p.Place {
			// Where a page is, visitors see at once: whoever moves it could publish it there.
			for _, at := range []*string{&p.ID, in.Parent} {
				role, id := "editor", ""
				if p.Live {
					role = "publisher"
				}
				if at != nil {
					id = *at
				}
				if at == nil && same(in.Parent, p.Parent) {
					continue
				}
				if err := g.mayIn(r, tx, p.Site, role, id); err != nil {
					return err
				}
			}
			if err := g.parentFits(r.Context(), tx, p.Site, p.ID, in.Parent); err != nil {
				return err
			}
			if p.Live && (in.Slug != p.Slug || !same(in.Parent, p.Parent)) {
				if err := rememberPaths(r.Context(), tx, p); err != nil {
					return err
				}
			}
		}
		if _, err := tx.Exec(r.Context(), `UPDATE pages SET slug = $2, parent = $3, place = $4, draft = $5, version = version + 1, state = 'draft', comment = '', publish_on = NULL, updated_by = $6, updated_at = now() WHERE id = $1`,
			p.ID, in.Slug, in.Parent, place, in.Content, who(r)); err != nil {
			return err
		}
		return version(r, tx, p.ID, p.Version+1, "save", *in.Content)
	})
}

// rememberPaths keeps the addresses that a page and all under it have now.
func rememberPaths(ctx context.Context, tx pgx.Tx, p page) error {
	_, err := tx.Exec(ctx, `WITH RECURSIVE up AS (SELECT parent, slug AS path FROM pages WHERE id = $1 UNION ALL SELECT p.parent, p.slug || '/' || up.path FROM pages p JOIN up ON p.id = up.parent),
		down AS (SELECT $1::uuid AS id, (SELECT path FROM up WHERE parent IS NULL) AS path UNION ALL SELECT p.id, down.path || '/' || p.slug FROM pages p JOIN down ON p.parent = down.id WHERE p.deleted_at IS NULL)
		INSERT INTO moved (site, path, page_id) SELECT $2, path, id FROM down ON CONFLICT (site, path) DO UPDATE SET page_id = excluded.page_id`, p.ID, p.Site)
	return err
}

func (g *block) deletePage(r request) (any, error) {
	p, err := g.page(r.Context(), g.DB(), r.Param("id"), "")
	if err != nil {
		return nil, err
	}
	role := "editor"
	if p.Live {
		role = "publisher"
	}
	if err := g.may(r, p.Site, role, p.ID); err != nil {
		return nil, err
	}
	return blockapi.Gone(), g.InTx(r.Context(), func(tx pgx.Tx) error {
		var under int
		if err := tx.QueryRow(r.Context(), `SELECT count(*) FROM pages WHERE parent = $1 AND deleted_at IS NULL`, p.ID).Scan(&under); err != nil {
			return err
		}
		if under > 0 {
			return conflict("HAS_PAGES", "there are pages under this one")
		}
		// The versions stay: what the site once said can still be shown.
		if _, err := tx.Exec(r.Context(), `UPDATE pages SET deleted_at = now(), published = NULL, publish_on = NULL, words = '{}' WHERE id = $1`, p.ID); err != nil {
			return err
		}
		if err := touch(r.Context(), tx, p.Site); err != nil {
			return err
		}
		return g.audit(r, tx, "page.delete", p.ID, map[string]any{"site": p.Site})
	})
}

func (g *block) versions(r request) (any, error) {
	p, err := g.page(r.Context(), g.DB(), r.Param("id"), "")
	if err != nil {
		return nil, err
	}
	if err := g.may(r, p.Site, "reader", p.ID); err != nil {
		return nil, err
	}
	type one struct {
		Version int       `json:"version"`
		Action  string    `json:"action"`
		By      string    `json:"by"`
		At      time.Time `json:"at"`
	}
	rows, err := g.DB().Query(r.Context(), `SELECT version, action, by_whom, at FROM versions WHERE page_id = $1 ORDER BY version DESC LIMIT 500`, p.ID)
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[one])
	return map[string]any{"versions": all}, err
}

func (g *block) restore(r request) (any, error) {
	var in struct {
		Version int `json:"version"`
	}
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	return g.change(r, "editor", "page.restore", func(tx pgx.Tx, p page) error {
		var c content
		err := tx.QueryRow(r.Context(), `SELECT content FROM versions WHERE page_id = $1 AND version = $2`, p.ID, in.Version).Scan(&c)
		if none(err) {
			return missing("version")
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), `UPDATE pages SET draft = $2, version = version + 1, state = 'draft', publish_on = NULL, updated_by = $3, updated_at = now() WHERE id = $1`, p.ID, c, who(r)); err != nil {
			return err
		}
		return version(r, tx, p.ID, p.Version+1, "restore", c)
	})
}

func (g *block) submit(r request) (any, error) {
	return g.change(r, "editor", "page.submit", func(tx pgx.Tx, p page) error {
		if p.State != "draft" {
			return conflict("STATE", "only a draft is sent for review")
		}
		if err := g.good(r.Context(), tx, p); err != nil {
			return err
		}
		_, err := tx.Exec(r.Context(), `UPDATE pages SET state = 'review', comment = '' WHERE id = $1`, p.ID)
		return err
	})
}

func (g *block) giveBack(r request) (any, error) {
	var in struct {
		Comment string `json:"comment"`
	}
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Comment) == "" || len(in.Comment) > 4000 {
		return nil, invalid("say in comment what has to change")
	}
	return g.change(r, "publisher", "page.return", func(tx pgx.Tx, p page) error {
		if p.State != "review" {
			return conflict("STATE", "it is not waiting for review")
		}
		_, err := tx.Exec(r.Context(), `UPDATE pages SET state = 'draft', comment = $2, publish_on = NULL WHERE id = $1`, p.ID, in.Comment)
		return err
	})
}

// good refuses a page that a visitor could not read.
func (g *block) good(ctx context.Context, tx pgx.Tx, p page) error {
	s, err := g.settingsOf(ctx, tx, p.Site)
	if err != nil {
		return err
	}
	f, err := g.faults(ctx, tx, p.Site, s, p.Content)
	if err == nil && len(f) > 0 {
		err = problem{Status: http.StatusConflict, Code: "FAULTS", Message: "a visitor could not read all of this page", Details: f}
	}
	return err
}

func (g *block) publish(r request) (any, error) {
	var in struct {
		Version int        `json:"version"`
		On      *time.Time `json:"on"`
	}
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	return g.change(r, "publisher", "page.publish", func(tx pgx.Tx, p page) error {
		if in.Version != p.Version {
			return conflict("CHANGED", "somebody has saved this page since you opened it")
		}
		if err := g.good(r.Context(), tx, p); err != nil {
			return err
		}
		if in.On != nil && in.On.After(time.Now()) {
			_, err := tx.Exec(r.Context(), `UPDATE pages SET state = 'review', publish_on = $2, comment = '' WHERE id = $1`, p.ID, in.On)
			return err
		}
		return g.goLive(r, tx, p)
	})
}

func (g *block) goLive(r request, tx pgx.Tx, p page) error {
	s, err := g.settingsOf(r.Context(), tx, p.Site)
	if err != nil {
		return err
	}
	texts := words{}
	for _, l := range s.Languages {
		texts[l] = p.Content.text(l)
	}
	if _, err := tx.Exec(r.Context(), `UPDATE pages SET published = draft, words = $2, published_at = now(), publish_on = NULL, state = 'published', comment = '', version = version + 1 WHERE id = $1`, p.ID, texts); err != nil {
		return err
	}
	if err := version(r, tx, p.ID, p.Version+1, "publish", p.Content); err != nil {
		return err
	}
	return g.Broadcast(r.Context(), tx, permManage, eventPublished, map[string]any{"site": p.Site, "page": p.ID, "version": p.Version + 1})
}

// publishDue publishes what was put off until now.
func (g *block) publishDue(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "/", nil)
	if err != nil {
		return err
	}
	r := request{Request: req, By: blockapi.Who{Actor: "cms", Person: "CMS"}}
	for {
		again := false
		if err := g.InTx(ctx, func(tx pgx.Tx) error {
			var id string
			err := tx.QueryRow(ctx, `SELECT id::text FROM pages WHERE publish_on <= now() AND deleted_at IS NULL ORDER BY publish_on LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&id)
			if none(err) {
				return nil
			}
			if err != nil {
				return err
			}
			again = true
			p, err := g.page(ctx, tx, id, "")
			if err != nil {
				return err
			}
			if err := g.good(ctx, tx, p); err != nil { // a picture was deleted since
				_, err := tx.Exec(ctx, `UPDATE pages SET publish_on = NULL, state = 'draft', comment = $2 WHERE id = $1`, id, err.Error())
				return err
			}
			if err := g.goLive(r, tx, p); err != nil {
				return err
			}
			if err := touch(ctx, tx, p.Site); err != nil {
				return err
			}
			return g.audit(r, tx, "page.publish", id, map[string]any{"site": p.Site, "version": p.Version + 1})
		}); err != nil || !again {
			return err
		}
	}
}

func (g *block) unpublish(r request) (any, error) {
	return g.change(r, "publisher", "page.unpublish", func(tx pgx.Tx, p page) error {
		if !p.Live {
			return conflict("STATE", "it is not published")
		}
		if _, err := tx.Exec(r.Context(), `UPDATE pages SET published = NULL, published_at = NULL, words = '{}', state = 'draft' WHERE id = $1`, p.ID); err != nil {
			return err
		}
		return g.Broadcast(r.Context(), tx, permManage, eventRemoved, map[string]any{"site": p.Site, "page": p.ID})
	})
}

// copyPage makes drafts of a page and all under it, also at another site.
func (g *block) copyPage(r request) (any, error) {
	var in struct {
		Site   string  `json:"site"`
		Parent *string `json:"parent"`
		Slug   string  `json:"slug"`
	}
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	p, err := g.page(r.Context(), g.DB(), r.Param("id"), "")
	if err != nil {
		return nil, err
	}
	if err := g.may(r, p.Site, "reader", p.ID); err != nil {
		return nil, err
	}
	to := ""
	if in.Parent != nil {
		to = *in.Parent
	}
	if err := g.may(r, in.Site, "editor", to); err != nil {
		return nil, err
	}
	if !okSlug(in.Slug) {
		return nil, invalid("slug is small letters, digits and -")
	}
	var made page
	if err := g.InTx(r.Context(), func(tx pgx.Tx) error {
		if err := g.parentFits(r.Context(), tx, in.Site, "", in.Parent); err != nil {
			return err
		}
		rows, err := tx.Query(r.Context(), `WITH RECURSIVE down AS (SELECT id, 0 AS depth FROM pages WHERE id = $1 UNION ALL SELECT p.id, depth + 1 FROM pages p JOIN down ON p.parent = down.id WHERE p.deleted_at IS NULL)
			SELECT `+pageColumns+` FROM pages JOIN down USING (id) ORDER BY depth`, p.ID)
		if err != nil {
			return err
		}
		all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[page])
		if err != nil {
			return err
		}
		all[0].Slug, all[0].Parent = in.Slug, in.Parent
		ids, err := g.insertAll(r, tx, in.Site, all, in.Parent, "copy")
		if err != nil {
			return err
		}
		if made, err = g.page(r.Context(), tx, ids[p.ID], ""); err != nil {
			return err
		}
		return g.audit(r, tx, "page.copy", made.ID, map[string]any{"site": in.Site, "from": p.ID, "pages": len(all)})
	}); err != nil {
		return nil, err
	}
	out, err := g.withFaults(r, made)
	return blockapi.Created(out), err
}

// insertAll makes pages of others, parents first. Links between them lead to
// the new ones.
func (g *block) insertAll(r request, tx pgx.Tx, site string, all []page, top *string, action string) (map[string]string, error) {
	ids, pairs := map[string]string{}, []string{}
	for _, p := range all {
		var id string
		if err := tx.QueryRow(r.Context(), `SELECT uuidv7()::text`).Scan(&id); err != nil {
			return nil, err
		}
		ids[p.ID], pairs = id, append(pairs, p.ID, id)
	}
	swap := strings.NewReplacer(pairs...)
	for i, p := range all {
		var c content
		if err := json.Unmarshal([]byte(swap.Replace(string(encode(p.Content)))), &c); err != nil {
			return nil, err
		}
		parent := top
		if p.Parent != nil && ids[*p.Parent] != "" {
			at := ids[*p.Parent]
			parent = &at
		} else if i > 0 && top != nil && p.Parent != nil {
			return nil, invalid("a page comes after the one it is under")
		}
		if _, err := tx.Exec(r.Context(), `INSERT INTO pages (id, site, parent, kind, slug, place, draft, updated_by) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, ids[p.ID], site, parent, p.Kind, p.Slug, p.Place, c, who(r)); err != nil {
			return nil, err
		}
		if err := version(r, tx, ids[p.ID], 1, action, c); err != nil {
			return nil, err
		}
	}
	return ids, nil
}

type previewing struct {
	Page  string    `json:"page"`
	Until time.Time `json:"until"`
}

// preview is an address at which the draft is seen for an hour, without signing in.
func (g *block) preview(r request) (any, error) {
	p, err := g.page(r.Context(), g.DB(), r.Param("id"), "")
	if err != nil {
		return nil, err
	}
	if err := g.may(r, p.Site, "reader", p.ID); err != nil {
		return nil, err
	}
	return map[string]any{"link": g.address + "/preview/" + base64.RawURLEncoding.EncodeToString(g.Seal(encode(previewing{p.ID, time.Now().Add(time.Hour)}), "preview"))}, nil
}

// ---- Shared content and kinds of content ----

type sharedPart struct {
	Key  string    `json:"key"`
	Site string    `json:"site"`
	Name string    `json:"name"`
	Part part      `json:"part"`
	By   string    `json:"updatedBy"`
	At   time.Time `json:"updatedAt"`
}

func sharedParts(ctx context.Context, q blockapi.Querier) ([]sharedPart, error) {
	rows, err := q.Query(ctx, `SELECT key, site, name, part, updated_by, updated_at FROM shared ORDER BY name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[sharedPart])
}

func (g *block) listShared(r request) (any, error) {
	if !everything(r) {
		if all, err := g.rights(r, g.DB()); err != nil || len(all) == 0 {
			return nil, orForbidden(err)
		}
	}
	all, err := sharedParts(r.Context(), g.DB())
	return map[string]any{"shared": all}, err
}

func orForbidden(err error) error {
	if err != nil {
		return err
	}
	return forbidden("you have no site here")
}

func (g *block) saveShared(r request) (any, error) {
	site, key := r.Param("site"), r.Param("key")
	if err := g.may(r, site, "publisher", ""); err != nil {
		return nil, err
	}
	var in struct {
		Name string `json:"name"`
		Part part   `json:"part"`
	}
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	if !keyIs.MatchString(key) || strings.TrimSpace(in.Name) == "" || len(in.Name) > 300 {
		return nil, invalid("shared content has a key of small letters, digits and -, and a name")
	}
	parts := []part{in.Part}
	if err := checkParts(parts, 0, map[string]bool{}); err != nil {
		return nil, err
	}
	inside := false
	each(parts, func(p *part) { inside = inside || p.Type == "shared" || p.Type == "form" })
	if inside {
		return nil, invalid("shared content has no other shared content and no form in it")
	}
	s, err := g.settingsOf(r.Context(), g.DB(), site)
	if err != nil {
		return nil, err
	}
	f, err := g.faults(r.Context(), g.DB(), site, s, content{Title: words{s.Languages[0]: in.Name}, Parts: parts})
	if err != nil {
		return nil, err
	}
	if len(f) > 0 { // it is seen at once
		return nil, problem{Status: http.StatusConflict, Code: "FAULTS", Message: "a visitor could not read all of it", Details: f}
	}
	return map[string]any{"key": key}, g.InTx(r.Context(), func(tx pgx.Tx) error {
		done, err := tx.Exec(r.Context(), `INSERT INTO shared (key, site, name, part, updated_by) VALUES ($1, $2, $3, $4, $5) ON CONFLICT (key) DO UPDATE SET name = $3, part = $4, updated_by = $5, updated_at = now() WHERE shared.site = $2`, key, site, in.Name, parts[0], who(r))
		if err != nil {
			return err
		}
		if done.RowsAffected() == 0 {
			return conflict("KEY_TAKEN", "another site has shared content with this key")
		}
		if err := touch(r.Context(), tx, ""); err != nil {
			return err
		}
		return g.audit(r, tx, "shared.save", key, map[string]any{"site": site})
	})
}

func (g *block) deleteShared(r request) (any, error) {
	site, key := r.Param("site"), r.Param("key")
	if err := g.may(r, site, "publisher", ""); err != nil {
		return nil, err
	}
	return blockapi.Gone(), g.InTx(r.Context(), func(tx pgx.Tx) error {
		var used int
		if err := tx.QueryRow(r.Context(), `SELECT count(*) FROM pages WHERE deleted_at IS NULL AND (draft::text LIKE $1 OR published::text LIKE $1)`, `%"shared": "`+key+`"%`).Scan(&used); err != nil {
			return err
		}
		if used > 0 {
			return problem{Status: http.StatusConflict, Code: "IN_USE", Message: "pages have it", Details: map[string]any{"pages": used}}
		}
		done, err := tx.Exec(r.Context(), `DELETE FROM shared WHERE key = $1 AND site = $2`, key, site)
		if err != nil {
			return err
		}
		if done.RowsAffected() == 0 {
			return missing("shared content")
		}
		return g.audit(r, tx, "shared.delete", key, map[string]any{"site": site})
	})
}

// ---- Staff ----

type member struct {
	Person  string  `json:"person"`
	Role    string  `json:"role"`
	Section *string `json:"section"`
}

func (g *block) listStaff(r request) (any, error) {
	if err := g.may(r, r.Param("site"), "manager", ""); err != nil {
		return nil, err
	}
	rows, err := g.DB().Query(r.Context(), `SELECT person, role, section::text FROM staff WHERE site = $1 ORDER BY person, role`, r.Param("site"))
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[member])
	return map[string]any{"staff": all}, err
}

func (g *block) saveStaff(r request) (any, error) {
	site := r.Param("site")
	if err := g.may(r, site, "manager", ""); err != nil {
		return nil, err
	}
	var in struct {
		Staff []member `json:"staff"`
	}
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	for i, m := range in.Staff {
		in.Staff[i].Person = strings.ToLower(strings.TrimSpace(m.Person))
		if ranks[m.Role] == 0 || !strings.Contains(m.Person, "@") || len(m.Person) > 254 || m.Role == "manager" && m.Section != nil {
			return nil, invalid("somebody has an e-mail address and a role; a manager has it for the whole site")
		}
	}
	if err := g.InTx(r.Context(), func(tx pgx.Tx) error {
		if _, err := g.settingsOf(r.Context(), tx, site); err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), `DELETE FROM staff WHERE site = $1`, site); err != nil {
			return err
		}
		for _, m := range in.Staff {
			if err := g.parentFits(r.Context(), tx, site, "", m.Section); err != nil {
				return err
			}
			if _, err := tx.Exec(r.Context(), `INSERT INTO staff (site, person, role, section) VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`, site, m.Person, m.Role, m.Section); err != nil {
				return err
			}
		}
		return g.audit(r, tx, "staff.save", site, map[string]any{"people": len(in.Staff)})
	}); err != nil {
		return nil, err
	}
	return g.listStaff(r)
}

// ---- What visitors sent ----

func (g *block) listAnswers(r request) (any, error) {
	if err := g.may(r, r.Param("site"), "manager", ""); err != nil {
		return nil, err
	}
	rows, err := g.DB().Query(r.Context(), `SELECT id::text, page_id::text, form, data, at FROM answers WHERE site = $1 ORDER BY at DESC LIMIT 1000`, r.Param("site"))
	if err != nil {
		return nil, err
	}
	type sealed struct {
		ID, Page, Form string
		Data           []byte
		At             time.Time
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[sealed])
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, a := range all {
		var data []sent
		if err := g.Unseal(a.Data, "answer:"+a.Page+a.Form, &data); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"id": a.ID, "page": a.Page, "form": a.Form, "at": a.At, "answers": data})
	}
	return map[string]any{"answers": out}, g.InTx(r.Context(), func(tx pgx.Tx) error {
		return g.audit(r, tx, "answers.read", r.Param("site"), map[string]any{"answers": len(out)})
	})
}

type sent struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	Value string `json:"value"`
}

// ---- Kinds of content that somebody adds ----

type kind struct {
	Key    string      `json:"key"`
	Name   string      `json:"name"`
	Fields []kindField `json:"fields"`
	// Template is one of Go's html/template: {{.title}}. What is put in is escaped.
	Template string `json:"template"`
}

type kindField struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	Type  string `json:"type"` // text, rich, image, link
}

func (g *block) kindsOf(ctx context.Context, q blockapi.Querier) ([]kind, error) {
	rows, err := q.Query(ctx, `SELECT key, name, fields, template FROM kinds ORDER BY name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[kind])
}

func (g *block) listKinds(r request) (any, error) {
	all, err := g.kindsOf(r.Context(), g.DB())
	return map[string]any{"kinds": all}, err
}

func (g *block) saveKind(r request) (any, error) {
	if !everything(r) {
		return nil, forbidden("only an administrator adds a kind of content")
	}
	var k kind
	if err := r.Read(&k); err != nil {
		return nil, err
	}
	k.Key = r.Param("key")
	names := []string{}
	for _, f := range k.Fields {
		if !nameIs.MatchString(f.Name) || slices.Contains(names, f.Name) || f.Label == "" || !slices.Contains([]string{"text", "rich", "image", "link"}, f.Type) {
			return nil, invalid("fields have each a name, a label and a type: text, rich, image or link")
		}
		names = append(names, f.Name)
	}
	for _, f := range k.Fields {
		if f.Type == "image" && !slices.Contains(names, f.Name+"_alt") {
			return nil, invalid("what is in the picture " + f.Name + " is said in a field " + f.Name + "_alt")
		}
	}
	if !keyIs.MatchString(k.Key) || k.Name == "" || len(names) == 0 || len(k.Template) > 20000 {
		return nil, invalid("a kind has a key, a name, fields and a template")
	}
	if _, err := k.parse(); err != nil {
		return nil, invalid("the template cannot be read: " + err.Error())
	}
	return k, g.InTx(r.Context(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), `INSERT INTO kinds (key, name, fields, template) VALUES ($1, $2, $3, $4) ON CONFLICT (key) DO UPDATE SET (name, fields, template) = ($2, $3, $4)`, k.Key, k.Name, k.Fields, k.Template); err != nil {
			return err
		}
		if err := touch(r.Context(), tx, ""); err != nil {
			return err
		}
		return g.audit(r, tx, "kind.save", k.Key, nil)
	})
}
