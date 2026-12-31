// Command cms is the Content Management building block: many websites in many
// languages from one place, written by editors and published by who may.
// README.en.md says how to run it.
package main

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blockapi"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

//go:embed migrations/*.sql
var migrations embed.FS

//go:embed web
var web embed.FS

//go:embed site
var siteFiles embed.FS

//go:embed openapi.json
var openAPI []byte

const (
	permManage = "cms.manage" // a system that may do what an administrator may

	eventPublished = "page.published"
	eventRemoved   = "page.unpublished"
	eventForm      = "form.sent"

	maxFile   = 20 << 20
	maxImport = 200 << 20
)

func options() blocksdk.Options {
	sql, _ := fs.Sub(migrations, "migrations")
	tab, _ := fs.Sub(web, "web")
	return blocksdk.Options{
		ID:          "mn.gerege.cms",
		Permissions: []string{permManage},
		Events:      []string{eventPublished, eventRemoved, eventForm},
		Migrations:  sql,
		Shared:      blockapi.Tables(),
		OpenAPI:     openAPI,
		Web:         tab,
		MaxBody: func(r *http.Request) int64 {
			switch {
			case strings.HasSuffix(r.URL.Path, "/import"):
				return maxImport
			case strings.HasSuffix(r.URL.Path, "/files"):
				return maxFile + 1<<20
			}
			return blocksdk.MaxBody
		},
	}
}

type (
	request = blockapi.Request
	problem = blockapi.Problem
)

var (
	invalid   = blockapi.Invalid
	conflict  = blockapi.Conflict
	forbidden = blockapi.Forbidden
	missing   = blockapi.Missing
	encode    = blockapi.Encode
)

func none(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

type config struct {
	address string // at which visitors reach the block
	trial   bool   // every site says that nothing on it is real
}

func configFromEnv(env func(string) string) (config, error) {
	c := config{address: strings.TrimRight(env("CMS_ADDRESS"), "/"), trial: env("CMS_TRIAL") == "true"}
	if !webAddress(c.address) {
		return c, errors.New("CMS_ADDRESS is the https address at which visitors reach the block")
	}
	return c, nil
}

func webAddress(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Host != "" && u.User == nil && len(raw) <= 2000 && (u.Scheme == "https" || u.Scheme == "http" && blocksdk.ForTests())
}

type block struct {
	blockapi.API
	config
	mu    sync.Mutex
	trees map[string]*tree // of what visitors see, by site
}

func main() {
	c, err := configFromEnv(os.Getenv)
	if err != nil {
		slog.Error("cms cannot start", "error", err)
		os.Exit(1)
	}
	blocksdk.Main(options(), func(b *blocksdk.Block) { setup(b, c) })
}

func setup(b *blocksdk.Block, c config) *block {
	g := &block{API: blockapi.API{Block: b, PersonHeader: "X-Cms-Person", Explain: explain}, config: c, trees: map[string]*tree{}}
	g.staffRoutes(b.Router, func(h blockapi.Handler) http.HandlerFunc { return g.RouteMembers(permManage, h) })
	g.publicRoutes()

	b.Every("publish", 30*time.Second, g.publishDue)
	b.Every("answers", 6*time.Hour, func(ctx context.Context) error {
		_, err := g.DB().Exec(ctx, `DELETE FROM answers a USING sites s WHERE s.key = a.site AND a.at < now() - make_interval(days => (s.settings ->> 'keepAnswers')::int)`)
		return err
	})
	return g
}

// staffRoutes are for systems and for those who work on a site.
func (g *block) staffRoutes(r chi.Router, do func(blockapi.Handler) http.HandlerFunc) {
	r.Get("/v1/me", do(g.me))
	r.Get("/v1/sites/{site}", do(g.showSite))
	r.Put("/v1/sites/{site}", do(g.saveSite))
	r.Get("/v1/sites/{site}/pages", do(g.listPages))
	r.Post("/v1/sites/{site}/pages", do(g.makePage))
	r.Get("/v1/pages/{id}", do(g.showPage))
	r.Put("/v1/pages/{id}", do(g.savePage))
	r.Delete("/v1/pages/{id}", do(g.deletePage))
	r.Get("/v1/pages/{id}/versions", do(g.versions))
	r.Post("/v1/pages/{id}/submit", do(g.submit))
	r.Post("/v1/pages/{id}/return", do(g.giveBack))
	r.Post("/v1/pages/{id}/publish", do(g.publish))
	r.Post("/v1/pages/{id}/unpublish", do(g.unpublish))
	r.Post("/v1/pages/{id}/restore", do(g.restore))
	r.Post("/v1/pages/{id}/copy", do(g.copyPage))
	r.Post("/v1/pages/{id}/preview", do(g.preview))
	r.Get("/v1/sites/{site}/files", do(g.listFiles))
	r.Post("/v1/sites/{site}/files", do(g.addFile))
	r.Put("/v1/files/{id}", do(g.changeFile))
	r.Delete("/v1/files/{id}", do(g.deleteFile))
	r.Get("/v1/shared", do(g.listShared))
	r.Put("/v1/sites/{site}/shared/{key}", do(g.saveShared))
	r.Delete("/v1/sites/{site}/shared/{key}", do(g.deleteShared))
	r.Get("/v1/sites/{site}/staff", do(g.listStaff))
	r.Put("/v1/sites/{site}/staff", do(g.saveStaff))
	r.Get("/v1/sites/{site}/answers", do(g.listAnswers))
	r.Get("/v1/sites/{site}/export", do(g.export))
	r.Post("/v1/sites/{site}/import", do(g.bringIn))
	r.Get("/v1/kinds", do(g.listKinds))
	r.Put("/v1/kinds/{key}", do(g.saveKind))
}

func explain(err error) error {
	var p *pgconn.PgError
	if errors.As(err, &p) && p.ConstraintName == "pages_address" {
		return conflict("ADDRESS_TAKEN", "there is a page at this address")
	}
	return err
}

func (g *block) audit(r request, tx pgx.Tx, action, target string, detail map[string]any) error {
	return blocksdk.Audit(r.Context(), tx, blocksdk.Entry{Actor: r.By.Actor, Action: action, Target: target, Detail: detail})
}

func who(r request) string {
	if r.By.Person != "" {
		return r.By.Person
	}
	return r.By.Actor
}

// ---- Who may do what ----

var ranks = map[string]int{"reader": 1, "editor": 2, "publisher": 3, "manager": 4}

type right struct {
	Site    string  `json:"site"`
	Role    string  `json:"role"`
	Section *string `json:"section"`
}

func everything(r request) bool { return r.Admin || strings.HasPrefix(r.By.Actor, "client:") }

func (g *block) rights(r request, q blockapi.Querier) ([]right, error) {
	rows, err := q.Query(r.Context(), `SELECT site, role, section::text FROM staff WHERE person = lower($1)`, r.By.Person)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[right])
}

// may reports whether somebody has at least a role at a site. page is what they
// do it with, "" for the site as a whole.
func (g *block) may(r request, site, role, page string) error {
	return g.mayIn(r, g.DB(), site, role, page)
}

// mayIn is may in a transaction, which has one connection and must not wait for another.
func (g *block) mayIn(r request, q blockapi.Querier, site, role, page string) error {
	if everything(r) {
		return nil
	}
	all, err := g.rights(r, q)
	if err != nil {
		return err
	}
	known := false
	for _, x := range all {
		if x.Site != site {
			continue
		}
		known = true
		if ranks[x.Role] < ranks[role] {
			continue
		}
		if x.Section == nil || role == "reader" {
			return nil
		}
		if page == "" {
			continue
		}
		var inside bool
		if err := q.QueryRow(r.Context(), `WITH RECURSIVE up AS (SELECT id, parent FROM pages WHERE id = $1 UNION ALL SELECT p.id, p.parent FROM pages p JOIN up ON p.id = up.parent)
			SELECT EXISTS (SELECT FROM up WHERE id = $2)`, page, *x.Section).Scan(&inside); err != nil {
			return err
		}
		if inside {
			return nil
		}
	}
	if !known {
		return missing("site") // it is not theirs to know
	}
	return forbidden("this needs the role " + role + " there")
}

func (g *block) me(r request) (any, error) {
	type mine struct {
		Key       string   `json:"key"`
		Name      words    `json:"name"`
		Languages []string `json:"languages"`
		Role      string   `json:"role"`
	}
	rows, err := g.DB().Query(r.Context(), `SELECT key, settings FROM sites ORDER BY created_at, key`)
	if err != nil {
		return nil, err
	}
	type row struct {
		Key      string
		Settings settings
	}
	sites, err := pgx.CollectRows(rows, pgx.RowToStructByPos[row])
	if err != nil {
		return nil, err
	}
	var has []right
	if !everything(r) {
		if has, err = g.rights(r, g.DB()); err != nil {
			return nil, err
		}
	}
	out := []mine{}
	for _, s := range sites {
		role := ""
		if everything(r) {
			role = "manager"
		}
		for _, x := range has {
			if x.Site == s.Key && ranks[x.Role] > ranks[role] {
				role = x.Role
			}
		}
		if role != "" {
			out = append(out, mine{s.Key, s.Settings.Name, s.Settings.Languages, role})
		}
	}
	return map[string]any{"admin": everything(r), "person": who(r), "sites": out, "address": g.address}, nil
}
