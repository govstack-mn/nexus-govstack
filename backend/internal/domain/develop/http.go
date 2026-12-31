/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 * SPDX-License-Identifier: Apache-2.0
 */

package develop

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/govstack-mn/nexus-govstack/backend/internal/domain/auth"
	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/dbguard"
	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/httpx"
	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/mcpserver"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/nexus"
)

// The stable codes a refusal carries.
const (
	CodeNotDeveloper = "developer_required"
	CodeRefused      = "develop_refused"
	CodeNoSuchUser   = "no_such_user"
	CodeNotSetUp     = "develop_not_set_up"
)

// freshWindow is how recently an administrator signed in to give the right.
const freshWindow = 10 * time.Minute

// Routes mounts all of it: for the people here, for their assistants, for the
// deployer, and for the administrators who say who is a Developer. d may be nil:
// then there is nothing behind them.
func (d *Develop) Routes(r chi.Router, c Connector, session, admin func(http.Handler) http.Handler) {
	r.Get(mcpPath+"/metadata", d.handleMetadata(c))
	r.Post(mcpPath, d.handleMCP(c))

	r.Post("/api/v1/develop/deployer/next", d.byDeployer(d.handleNext))
	r.Get("/api/v1/develop/deployer/source/{id}", d.byDeployer(d.handleSource))
	r.Post("/api/v1/develop/deployer/result", d.byDeployer(d.handleResult))

	people := r.With(session, d.require)
	people.Get("/api/v1/develop/tasks", d.handleOverview)
	people.Post("/api/v1/develop/tasks", d.handleCreate)
	people.Get("/api/v1/develop/tasks/{number}", d.handleTask)
	people.Post("/api/v1/develop/tasks/{number}/cancel", d.handleCancel)
	people.Post("/api/v1/develop/tasks/{number}/undo", d.handleUndo)
	people.Get("/api/v1/develop/report", d.handleReport)

	admins := r.With(session, admin, d.setUp)
	admins.Get("/api/v1/admin/developers", d.handleDevelopers)
	admins.With(nexus.RequireFreshSignIn(freshWindow)).Post("/api/v1/admin/developers", d.handleGrant)
	admins.Delete("/api/v1/admin/developers/{id}", d.handleRevoke)
}

func (d *Develop) setUp(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if d == nil {
			httpx.ErrorCode(w, http.StatusNotFound, CodeNotSetUp, "nothing is developed from this platform")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// require lets a Developer through.
func (d *Develop) require(next http.Handler) http.Handler {
	return d.setUp(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims, ok := auth.RequireUser(w, r)
		if !ok {
			return
		}
		is, err := d.developer(r.Context(), claims.UserID)
		if err != nil {
			httpx.ServerError(w, r, err, "could not check the Developer right")
			return
		}
		if !is {
			httpx.ErrorCode(w, http.StatusForbidden, CodeNotDeveloper, "forbidden: Developer required")
			return
		}
		next.ServeHTTP(w, r)
	}))
}

// failed answers for an error, in words where it has some.
func failed(w http.ResponseWriter, r *http.Request, err error) {
	var refusal mcpserver.Refusal
	var github *statusError
	switch {
	case errors.Is(err, errNoTask):
		httpx.Error(w, http.StatusNotFound, "not found")
	case errors.Is(err, errMoved):
		httpx.ErrorCode(w, http.StatusConflict, CodeRefused, "the task has moved on")
	case errors.As(err, &refusal):
		httpx.ErrorCode(w, http.StatusBadRequest, CodeRefused, string(refusal))
	case errors.As(err, &github):
		httpx.LogFailure(r, "GitHub refused", err)
		httpx.ErrorCode(w, http.StatusBadGateway, CodeRefused, "GitHub refused it")
	default:
		httpx.ServerError(w, r, err, "it could not be done")
	}
}

// handleOverview: GET /api/v1/develop/tasks → the last tasks, the projects and what is still missing.
func (d *Develop) handleOverview(w http.ResponseWriter, r *http.Request) {
	tasks, err := d.tasks(r.Context(), `ORDER BY t.finished_at IS NOT NULL, CASE WHEN t.finished_at IS NOT NULL THEN -t.number END,`+firstWanted+` LIMIT 200`)
	if err != nil {
		failed(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"tasks": tasks, "projects": d.listed(), "connect_url": d.origin + mcpPath,
		"github": d.github.token() != "", "deployer": !d.deployerAway(), "telegram": d.telegram.on(),
	})
}

func (d *Develop) answer(w http.ResponseWriter, r *http.Request, t Task, status int) {
	events, err := d.events(r.Context(), t.ID)
	if err != nil {
		failed(w, r, err)
		return
	}
	repo, site, last := "", "", false
	if p := d.projects[t.Project]; p != nil {
		repo, site = p.Repo, p.Site
		newer, err := d.tasks(r.Context(), `WHERE t.project = $1 AND t.finished_at > $2 AND t.status = 'done'`, t.Project, t.FinishedAt)
		last = err == nil && t.Status == stateDone && len(newer) == 0
	}
	httpx.JSON(w, status, map[string]any{"task": t, "events": events, "repo": repo, "site": site, "can_undo": last})
}

func (d *Develop) handleTask(w http.ResponseWriter, r *http.Request) {
	t, err := d.task(r.Context(), chi.URLParam(r, "number"))
	if err != nil {
		failed(w, r, err)
		return
	}
	d.answer(w, r, t, http.StatusOK)
}

// handleCreate: POST /api/v1/develop/tasks {"project", "title", "goal", "priority"} → the task, for an assistant to take.
func (d *Develop) handleCreate(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	var req struct {
		Project  string `json:"project"`
		Title    string `json:"title"`
		Goal     string `json:"goal"`
		Priority string `json:"priority"`
	}
	if httpx.DecodeLimited(r, &req, 1<<16) != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	t, err := d.newTask(r.Context(), claims.UserID, "", req.Project, req.Title, req.Goal, req.Priority)
	if err != nil {
		failed(w, r, err)
		return
	}
	d.answer(w, r, t, http.StatusCreated)
}

func (d *Develop) handleCancel(w http.ResponseWriter, r *http.Request) {
	d.act(w, r, func(ctx context.Context, userID string, t Task) (Task, error) {
		return t, d.cancel(ctx, userID, t, "")
	})
}

func (d *Develop) handleUndo(w http.ResponseWriter, r *http.Request) {
	d.act(w, r, func(ctx context.Context, userID string, t Task) (Task, error) { return d.undo(ctx, userID, "", t) })
}

// act does something with a task and answers with the task it left.
func (d *Develop) act(w http.ResponseWriter, r *http.Request, do func(context.Context, string, Task) (Task, error)) {
	claims, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	t, err := d.task(r.Context(), chi.URLParam(r, "number"))
	if err == nil {
		t, err = do(r.Context(), claims.UserID, t)
	}
	if err == nil {
		t, err = d.task(r.Context(), t.ID)
	}
	if err != nil {
		failed(w, r, err)
		return
	}
	d.answer(w, r, t, http.StatusOK)
}

// handleReport: GET /api/v1/develop/report?from=2026-12-01&to=2026-12-31&project=
func (d *Develop) handleReport(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	report, err := d.report(r.Context(), q.Get("from"), q.Get("to"), q.Get("project"))
	if err != nil {
		failed(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, report)
}

// Developer is one person with the right, as the administration lists them.
type Developer struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
}

func (d *Develop) handleDevelopers(w http.ResponseWriter, r *http.Request) {
	rows, err := d.db.Query(dbguard.OnPlatformPath(r.Context()),
		`SELECT id::text, email, name FROM registry.users WHERE is_developer AND active ORDER BY lower(email), id`)
	if err != nil {
		httpx.ServerError(w, r, err, "could not read the Developers")
		return
	}
	people, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Developer])
	if err != nil {
		httpx.ServerError(w, r, err, "could not read the Developers")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"developers": people})
}

// handleGrant: POST /api/v1/admin/developers {"email"} → {"id"}, for somebody with an active account.
func (d *Develop) handleGrant(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}
	if httpx.DecodeLimited(r, &req, 1<<12) != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	d.set(w, r, `lower(email) = lower($1)`, strings.TrimSpace(req.Email), true, "develop.developer.granted")
}

// handleRevoke: DELETE /api/v1/admin/developers/{id}. An assistant of theirs is refused from its next call.
func (d *Develop) handleRevoke(w http.ResponseWriter, r *http.Request) {
	d.set(w, r, `id::text = $1`, chi.URLParam(r, "id"), false, "develop.developer.revoked")
}

func (d *Develop) set(w http.ResponseWriter, r *http.Request, who, name string, is bool, action string) {
	claims, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	ctx, id := dbguard.OnPlatformPath(r.Context()), ""
	err := pgx.BeginFunc(ctx, d.db, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `UPDATE registry.users SET is_developer = $2 WHERE `+who+` AND active RETURNING id::text`, name, is).Scan(&id); err != nil {
			return err
		}
		return d.audit(ctx, tx, claims.UserID, action, id, nil)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.ErrorCode(w, http.StatusNotFound, CodeNoSuchUser, "no active account by that name")
		return
	} else if err != nil {
		httpx.ServerError(w, r, err, "could not change who is a Developer")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"id": id})
}
