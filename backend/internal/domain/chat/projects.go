/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 * SPDX-License-Identifier: Apache-2.0
 */

package chat

import (
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/httpx"
)

const (
	// MaxProjectName is workspace.projects' width.
	MaxProjectName = 80
	// MaxProjects is how many projects one member keeps in a workspace.
	MaxProjects = 100
	// CodeTooManyProjects refuses a project past MaxProjects.
	CodeTooManyProjects = "too_many_projects"
	// CodeNoProject refuses a conversation in a project that is not the caller's.
	CodeNoProject = "no_such_project"
)

// Project is a folder a member keeps conversations in.
type Project struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

const projectColumns = `id::text, name, created_at`

// noProject is whether a write named a project that is not the member's own.
func noProject(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.ConstraintName == "conversations_project_fk"
}

// projectName reads {name}; it has answered when it is not ok.
func projectName(w http.ResponseWriter, r *http.Request) (string, bool) {
	var body struct {
		Name string `json:"name"`
	}
	err := httpx.DecodeLimited(r, &body, 4<<10)
	name := strings.Join(strings.Fields(body.Name), " ")
	if err != nil || name == "" || utf8.RuneCountInString(name) > MaxProjectName {
		httpx.ErrorCode(w, http.StatusBadRequest, CodeInvalid, "a project needs a name of at most 80 characters")
		return "", false
	}
	return name, true
}

// HandleProjects answers GET /me/projects: the caller's own in this workspace,
// by name.
func (h *Handlers) HandleProjects(w http.ResponseWriter, r *http.Request) {
	workspaceID, userID, ok := caller(w, r)
	if !ok {
		return
	}
	rows, err := h.db.Query(r.Context(),
		`SELECT `+projectColumns+` FROM workspace.projects WHERE workspace_id = $1 AND user_id = $2 ORDER BY lower(name), id LIMIT $3`,
		workspaceID, userID, MaxProjects)
	if err != nil {
		httpx.ServerError(w, r, err, "failed to read the projects")
		return
	}
	projects, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Project])
	if err != nil {
		httpx.ServerError(w, r, err, "failed to read the projects")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"projects": projects})
}

// HandleCreateProject answers POST /me/projects {name}.
func (h *Handlers) HandleCreateProject(w http.ResponseWriter, r *http.Request) {
	workspaceID, userID, ok := caller(w, r)
	if !ok {
		return
	}
	name, ok := projectName(w, r)
	if !ok {
		return
	}
	var p Project
	err := h.db.QueryRow(r.Context(),
		`INSERT INTO workspace.projects (workspace_id, user_id, name)
		 SELECT $1, $2, $3 WHERE (SELECT count(*) FROM workspace.projects WHERE workspace_id = $1 AND user_id = $2) < $4
		 RETURNING `+projectColumns, workspaceID, userID, name, MaxProjects).Scan(&p.ID, &p.Name, &p.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.ErrorCode(w, http.StatusConflict, CodeTooManyProjects, "at most 100 projects")
		return
	} else if err != nil {
		httpx.ServerError(w, r, err, "failed to keep the project")
		return
	}
	httpx.JSON(w, http.StatusCreated, p)
}

// HandleUpdateProject answers PUT /me/projects/{id} {name}.
func (h *Handlers) HandleUpdateProject(w http.ResponseWriter, r *http.Request) {
	workspaceID, userID, ok := caller(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	name, ok := projectName(w, r)
	if !ok {
		return
	}
	var p Project
	err := h.db.QueryRow(r.Context(),
		`UPDATE workspace.projects SET name = $4 WHERE id = $1 AND workspace_id = $2 AND user_id = $3 RETURNING `+projectColumns,
		id, workspaceID, userID, name).Scan(&p.ID, &p.Name, &p.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.ErrorCode(w, http.StatusNotFound, CodeNoProject, "not found")
		return
	} else if err != nil {
		httpx.ServerError(w, r, err, "failed to keep the project")
		return
	}
	httpx.JSON(w, http.StatusOK, p)
}

// HandleDeleteProject answers DELETE /me/projects/{id}. The conversations in
// it stay, in no project.
func (h *Handlers) HandleDeleteProject(w http.ResponseWriter, r *http.Request) {
	workspaceID, userID, ok := caller(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	tag, err := h.db.Exec(r.Context(),
		`DELETE FROM workspace.projects WHERE id = $1 AND workspace_id = $2 AND user_id = $3`, id, workspaceID, userID)
	if err != nil {
		httpx.ServerError(w, r, err, "failed to delete the project")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.ErrorCode(w, http.StatusNotFound, CodeNoProject, "not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
