/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 * SPDX-License-Identifier: Apache-2.0
 */

// Package develop is the work Developers hand to an AI assistant: the
// assistant, connected over MCP (mcp.go), takes a task, reads and changes the
// code of a system, and asks for it to be put into use. The platform does the
// rest itself (work.go): it waits for the checks, has the deployer
// (deployer.go) start the new version, and only then moves the main branch.
// Every step is an event of the task, and the report (report.go) is made of
// them.
//
// What an assistant can reach is narrow. The systems and the paths in them are
// the deployment's own setting (DEVELOP_PROJECTS), not an administrator's or
// an assistant's; a database's changes (.sql) are never among them, since they
// run as its owner. Whoever asks must be a Developer at that moment:
// registry.users.is_developer, given by an administrator, read at every call.
package develop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/dbguard"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/nexus"
)

const (
	envProjects = "DEVELOP_PROJECTS"
	envSecret   = "DEVELOP_DEPLOYER_SECRET" // #nosec G101 -- a variable's name
)

// Project is one system that can be developed from here.
type Project struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Repo is owner/name at GitHub.
	Repo string `json:"repo"`
	Site string `json:"site"`
	// Paths are what may be changed: a directory ends in "/", a file does not.
	Paths []string `json:"paths"`
}

// Tokens reads the keys an administrator entered.
type Tokens func(name string) string

// Develop is this deployment's development. Nil where nothing is named to develop.
type Develop struct {
	db       *pgxpool.Pool
	projects map[string]*Project
	secret   string
	origin   string
	github   *github
	telegram *telegram
	notify   nexus.Notifier
	// lastSeen is when the deployer last asked for work, in Unix seconds.
	lastSeen atomic.Int64
}

var (
	projectID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
	repoName  = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
)

// New reads the settings; nil without them. origin is this platform's address.
func New(getenv func(string) string, db *pgxpool.Pool, origin string, tokens Tokens, notify nexus.Notifier) (*Develop, error) {
	raw := strings.TrimSpace(getenv(envProjects))
	if raw == "" {
		return nil, nil
	}
	d := &Develop{db: db, secret: getenv(envSecret), origin: strings.TrimRight(origin, "/"), notify: notify,
		github: newGitHub(tokens), telegram: newTelegram(tokens)}
	in := json.NewDecoder(strings.NewReader(raw))
	in.DisallowUnknownFields()
	if err := in.Decode(&d.projects); err != nil {
		return nil, fmt.Errorf("%s: %w", envProjects, err)
	}
	if len(d.secret) < 32 {
		return nil, fmt.Errorf("%s needs %s of at least 32 characters", envProjects, envSecret)
	}
	for id, p := range d.projects {
		if p == nil || !projectID.MatchString(id) || !repoName.MatchString(p.Repo) || p.Name == "" || len(p.Paths) == 0 {
			return nil, fmt.Errorf("%s: %q needs a name, a repo (owner/name) and paths", envProjects, id)
		}
		if u, err := url.Parse(p.Site); err != nil || u.Scheme != "https" {
			return nil, fmt.Errorf("%s: %s: site must be https://…", envProjects, id)
		}
		p.ID = id
	}
	return d, nil
}

func (d *Develop) listed() []*Project {
	return slices.SortedFunc(maps.Values(d.projects), func(a, b *Project) int { return strings.Compare(a.ID, b.ID) })
}

// refuses says why a file may not be changed; empty when it may.
func (p *Project) refuses(name string) string {
	switch {
	case name == "" || path.Clean(name) != name || path.IsAbs(name) || strings.HasPrefix(name, "../") || name == ".." ||
		strings.ContainsAny(name, "\\\x00\n\r"):
		return fmt.Sprintf("%q is not a path in the repository", name)
	case strings.EqualFold(path.Ext(name), ".sql"):
		return name + " changes a database, which is done by the team, not from here"
	case strings.HasPrefix(name, ".") || strings.Contains(name, "/.") || slices.Contains([]string{"go.mod", "go.sum", "dockerfile"}, strings.ToLower(path.Base(name))):
		return name + " may not be changed from here: how the system is checked and built is the team's"
	}
	for _, allowed := range p.Paths {
		if name == allowed || strings.HasSuffix(allowed, "/") && strings.HasPrefix(name, allowed) {
			return ""
		}
	}
	return name + " may not be changed from here; only: " + strings.Join(p.Paths, ", ")
}

// The states of a task.
const (
	stateOpen      = "open"      // the assistant is at work
	stateChecking  = "checking"  // the repository's own checks run
	stateQueued    = "queued"    // waits for the deployer
	stateDeploying = "deploying" // the deployer is at work
	stateLanding   = "landing"   // it runs; the main branch is being moved
	stateDone      = "done"
	stateCancelled = "cancelled"
)

// Kinds of events.
const (
	eventCreated      = "created"
	eventChanged      = "changed"
	eventSent         = "sent"
	eventUpdated      = "updated"
	eventChecksFailed = "checks_failed"
	eventChecksPassed = "checks_passed"
	eventDeploying    = "deploying"
	eventDeployFailed = "deploy_failed"
	eventDone         = "done"
	eventCancelled    = "cancelled"
)

// Task is one piece of work.
type Task struct {
	ID         string     `json:"id"`
	Number     int64      `json:"number"`
	Project    string     `json:"project"`
	Title      string     `json:"title"`
	Goal       string     `json:"goal"`
	Priority   string     `json:"priority"`
	Source     string     `json:"source"`
	Status     string     `json:"status"`
	Summary    string     `json:"summary"`
	Branch     string     `json:"-"`
	Head       string     `json:"head"`
	Before     string     `json:"-"`
	Pull       int        `json:"pull"`
	Person     string     `json:"person"`
	PersonID   string     `json:"-"`
	Failures   int        `json:"failures"`
	CreatedAt  time.Time  `json:"created_at"`
	ChangedAt  time.Time  `json:"changed_at"`
	FinishedAt *time.Time `json:"finished_at"`
	// System is the project's name.
	System string `json:"system" db:"-"`
}

// Event is one step of a task.
type Event struct {
	ID     int64     `json:"id"`
	At     time.Time `json:"at"`
	Kind   string    `json:"kind"`
	Person string    `json:"person"`
	Detail string    `json:"detail"`
}

const selectTasks = `SELECT t.id::text, t.number, t.project, t.title, t.goal, t.priority, t.source, t.status, t.summary, t.branch, t.head_sha, t.before_sha,
	t.pr_number, coalesce(nullif(u.name, ''), u.email, ''), coalesce(t.created_by::text, ''),
	(SELECT count(*) FROM platform.develop_events e WHERE e.task_id = t.id AND e.kind IN ('checks_failed', 'deploy_failed'))::int,
	t.created_at, t.changed_at, t.finished_at
	FROM platform.develop_tasks t LEFT JOIN registry.users u ON u.id = t.created_by `

var errNoTask = errors.New("there is no such task")

func (d *Develop) tasks(ctx context.Context, where string, args ...any) ([]Task, error) {
	rows, err := d.db.Query(dbguard.OnPlatformPath(ctx), selectTasks+where, args...)
	if err != nil {
		return nil, err
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Task])
	for i := range found {
		found[i].System = found[i].Project
		if p := d.projects[found[i].Project]; p != nil {
			found[i].System = p.Name
		}
	}
	return found, err
}

// task is one by its id, or by its number as people say it.
func (d *Develop) task(ctx context.Context, name string) (Task, error) {
	found, err := d.tasks(ctx, `WHERE t.id::text = $1 OR t.number::text = $1`, strings.TrimPrefix(strings.TrimSpace(name), "#"))
	if err == nil && len(found) == 0 {
		err = errNoTask
	}
	if err != nil {
		return Task{}, err
	}
	return found[0], nil
}

func (d *Develop) events(ctx context.Context, id string) ([]Event, error) {
	rows, err := d.db.Query(dbguard.OnPlatformPath(ctx), `SELECT e.id, e.at, e.kind, coalesce(nullif(u.name, ''), u.email, ''), e.detail
		FROM platform.develop_events e LEFT JOIN registry.users u ON u.id = e.actor WHERE e.task_id = $1 ORDER BY e.id`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Event])
}

// priorities are how soon a task is wanted.
var priorities = []string{"high", "medium", "low"}

// firstWanted orders the tasks to be done.
const firstWanted = ` array_position(ARRAY['high', 'medium', 'low']::varchar[], t.priority), t.number`

const (
	maxTitle  = 200
	maxGoal   = 20000
	maxDetail = 8000
)

const insertEvent = `INSERT INTO platform.develop_events (task_id, kind, actor, detail) VALUES ($1, $2, nullif($3, '')::uuid, $4)`

func (d *Develop) create(ctx context.Context, userID, source string, p *Project, title, goal, priority string) (Task, error) {
	var id string
	ctx = dbguard.OnPlatformPath(ctx)
	err := pgx.BeginFunc(ctx, d.db, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO platform.develop_tasks (project, title, goal, source, created_by, priority) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id::text`,
			p.ID, title, goal, cut(source, 100), userID, priority).Scan(&id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, insertEvent, id, eventCreated, userID, source); err != nil {
			return err
		}
		return d.audit(ctx, tx, userID, "develop.task.created", id, map[string]any{"project": p.ID, "source": source})
	})
	if err != nil {
		return Task{}, err
	}
	return d.task(ctx, id)
}

// step is one move of a task: from where it must stand, to where, and what is
// kept of it. set are columns written with it.
type step struct {
	from   []string
	to     string
	head   string // the commit the task must stand at; empty: any
	kind   string
	detail string
	actor  string
	set    map[string]any
}

var errMoved = errors.New("the task has moved on; read its status")

// move makes the step, or returns errMoved when the task is not where the step
// begins: of two that want to move it, one does.
func (d *Develop) move(ctx context.Context, id string, s step) error {
	ctx = dbguard.OnPlatformPath(ctx)
	return pgx.BeginFunc(ctx, d.db, func(tx pgx.Tx) error {
		query, args := `UPDATE platform.develop_tasks SET status = $2, changed_at = now()`, []any{id, s.to, s.from, s.head}
		for _, column := range slices.Sorted(maps.Keys(s.set)) { // the columns are this package's own words
			args = append(args, s.set[column])
			query += fmt.Sprintf(", %s = $%d", column, len(args))
		}
		if s.to == stateDone || s.to == stateCancelled {
			query += ", finished_at = now()"
		}
		tag, err := tx.Exec(ctx, query+` WHERE id = $1 AND status = ANY ($3) AND ($4 = '' OR head_sha = $4)`, args...)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errMoved
		}
		if s.kind == "" {
			return nil
		}
		if _, err := tx.Exec(ctx, insertEvent, id, s.kind, s.actor, cut(s.detail, maxDetail)); err != nil {
			return err
		}
		return d.audit(ctx, tx, s.actor, "develop.task."+s.kind, id, nil)
	})
}

// developer reports whether the person has the right now.
func (d *Develop) developer(ctx context.Context, userID string) (bool, error) {
	var is bool
	err := d.db.QueryRow(dbguard.OnPlatformPath(ctx),
		`SELECT EXISTS (SELECT 1 FROM registry.users WHERE id::text = $1 AND is_developer AND active)`, userID).Scan(&is)
	return is, err
}

func (d *Develop) address(t Task) string { return fmt.Sprintf("%s/develop/%d", d.origin, t.Number) }

// deployerAway reports that nobody has asked for work for a while.
func (d *Develop) deployerAway() bool {
	return time.Since(time.Unix(d.lastSeen.Load(), 0)) > 2*time.Minute
}

// cut keeps the first n bytes of s, whole characters.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "")
}

// client reaches GitHub and Telegram.
func client() *http.Client { return &http.Client{Timeout: time.Minute} }
