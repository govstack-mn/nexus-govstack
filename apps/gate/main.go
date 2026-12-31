// Command gate is the Gate building block: an administrator opens addresses to
// the internet, and closes them again, without anybody changing the web server
// in front of them. The server asks the block about every request that does
// not come from the inside. README.en.md says how to run it.
package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blockapi"
	"github.com/jackc/pgx/v5"
)

//go:embed migrations/*.sql
var migrations embed.FS

//go:embed web
var web embed.FS

//go:embed openapi.json
var openAPI []byte

const (
	permManage = "gate.manage" // opens and closes doors

	eventChanged = "door.changed"
)

func options() blocksdk.Options {
	sql, _ := fs.Sub(migrations, "migrations")
	tab, _ := fs.Sub(web, "web")
	return blocksdk.Options{
		ID:          "mn.gerege.gate",
		Permissions: []string{permManage},
		Events:      []string{eventChanged},
		Migrations:  sql,
		OpenAPI:     openAPI,
		Web:         tab,
	}
}

// Door is an address that is open to the internet, or only to the inside.
type Door struct {
	Host string `json:"host"`
	Name string `json:"name"`
	// Risk is said to whoever is about to open it.
	Risk string `json:"risk,omitempty"`
	// Open is how it is; in GATE_DOORS, how it is until somebody changes it.
	Open      bool       `json:"open"`
	Note      string     `json:"note,omitempty"`
	ChangedBy string     `json:"changedBy,omitempty"`
	ChangedAt *time.Time `json:"changedAt,omitempty"`
}

var hostName = regexp.MustCompile(`^[a-z0-9-]+(\.[a-z0-9-]+)+$`)

func readDoors(text string) ([]Door, error) {
	var doors []Door
	d := json.NewDecoder(strings.NewReader(text))
	d.DisallowUnknownFields()
	if err := d.Decode(&doors); err != nil {
		return nil, fmt.Errorf("GATE_DOORS is a JSON list of {host, name, risk, open}: %w", err)
	}
	seen := map[string]bool{}
	for _, one := range doors {
		if !hostName.MatchString(one.Host) || one.Name == "" || seen[one.Host] {
			return nil, fmt.Errorf("GATE_DOORS: %q is not a host of its own with a name", one.Host)
		}
		seen[one.Host] = true
	}
	if len(doors) == 0 {
		return nil, errors.New("GATE_DOORS names no door")
	}
	return doors, nil
}

type block struct {
	blockapi.API
	doors []Door
}

func main() {
	doors, err := readDoors(os.Getenv("GATE_DOORS"))
	if err != nil {
		slog.Error("gate cannot start", "error", err)
		os.Exit(1)
	}
	blocksdk.Main(options(), func(b *blocksdk.Block) { setup(b, doors) })
}

func setup(b *blocksdk.Block, doors []Door) {
	g := &block{API: blockapi.API{Block: b, PersonHeader: "X-Gate-Person"}, doors: doors}
	b.Router.Get("/v1/doors", g.Route(permManage, g.list))
	b.Router.Put("/v1/doors/{host}", g.Route(permManage, g.change))
	b.Router.Get("/open/{host}", g.isOpen)
}

func (g *block) door(host string) *Door {
	for i := range g.doors {
		if g.doors[i].Host == host {
			return &g.doors[i]
		}
	}
	return nil
}

// states are the doors as somebody left them.
func (g *block) states(ctx context.Context) ([]Door, error) {
	rows, err := g.DB().Query(ctx, `SELECT host, open, note, changed_by, changed_at FROM doors`)
	if err != nil {
		return nil, err
	}
	kept := map[string]Door{}
	var one Door
	if _, err := pgx.ForEachRow(rows, []any{&one.Host, &one.Open, &one.Note, &one.ChangedBy, &one.ChangedAt}, func() error {
		kept[one.Host] = one
		one.ChangedAt = nil
		return nil
	}); err != nil {
		return nil, err
	}
	out := make([]Door, len(g.doors))
	for i, d := range g.doors {
		if was, changed := kept[d.Host]; changed {
			d.Open, d.Note, d.ChangedBy, d.ChangedAt = was.Open, was.Note, was.ChangedBy, was.ChangedAt
		}
		out[i] = d
	}
	return out, nil
}

func (g *block) list(r blockapi.Request) (any, error) {
	all, err := g.states(r.Context())
	return map[string]any{"doors": all}, err
}

func (g *block) change(r blockapi.Request) (any, error) {
	var body struct {
		Open *bool  `json:"open"`
		Note string `json:"note"`
	}
	if err := r.Read(&body); err != nil {
		return nil, err
	}
	d := g.door(r.Param("host"))
	if d == nil {
		return nil, blockapi.Missing("door")
	}
	body.Note = strings.TrimSpace(body.Note)
	if body.Open == nil || body.Note == "" || utf8.RuneCountInString(body.Note) > 300 {
		return nil, blockapi.Invalid("open is true or false, and note says why in at most 300 characters")
	}
	by := r.By.Person
	if by == "" {
		by = r.By.Actor
	}
	return blockapi.Gone(), g.InTx(r.Context(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), `INSERT INTO doors (host, open, note, changed_by, changed_at) VALUES ($1, $2, $3, $4, now())
			ON CONFLICT (host) DO UPDATE SET open = $2, note = $3, changed_by = $4, changed_at = now()`, d.Host, *body.Open, body.Note, by); err != nil {
			return err
		}
		action := "door.close"
		if *body.Open {
			action = "door.open"
		}
		if err := blocksdk.Audit(r.Context(), tx, blocksdk.Entry{Actor: r.By.Actor, Action: action, Target: d.Host, Detail: map[string]any{"note": body.Note}}); err != nil {
			return err
		}
		return g.Broadcast(r.Context(), tx, permManage, eventChanged, map[string]any{"host": d.Host, "open": *body.Open})
	})
}

// isOpen is what the web server asks: 204 lets the request on, 403 does not. It
// says nothing that somebody would not see by trying the address.
func (g *block) isOpen(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	all, err := g.states(r.Context())
	if err != nil {
		blocksdk.Broken(w, r, err)
		return
	}
	host := blockapi.Request{Request: r}.Param("host")
	for _, d := range all {
		if d.Host == host && d.Open {
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	blocksdk.Fail(w, http.StatusForbidden, "CLOSED", "this address is not open")
}
