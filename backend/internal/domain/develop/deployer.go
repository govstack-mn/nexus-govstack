/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 * SPDX-License-Identifier: Apache-2.0
 */

package develop

import (
	"crypto/subtle"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/httpx"
	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/telemetry"
)

// The deployer is a program of its own on the server where the systems run. It
// comes here for work with a secret of its own; nothing here reaches it. It is
// given a commit and its files and knows by itself how each system is started.

// byDeployer lets the deployer through.
func (d *Develop) byDeployer(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d == nil {
			http.NotFound(w, r)
			return
		}
		given, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if subtle.ConstantTimeCompare([]byte(given), []byte(d.secret)) != 1 {
			slog.WarnContext(r.Context(), "develop: not the deployer", "log_type", telemetry.LogTypeSecurity)
			httpx.Error(w, http.StatusUnauthorized, "not the deployer")
			return
		}
		next(w, r)
	}
}

// job is one deployment.
type job struct {
	Task    string `json:"task"`
	Project string `json:"project"`
	Commit  string `json:"commit"`
}

// handleNext: POST /api/v1/develop/deployer/next {"live": {project: commit}} →
// 204, or the job. One it was given and did not answer for is given again.
func (d *Develop) handleNext(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Live map[string]string `json:"live"`
	}
	if httpx.DecodeLimited(r, &req, 1<<14) != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	d.lastSeen.Store(time.Now().Unix())
	ctx := r.Context()
	waiting, err := d.tasks(ctx, `WHERE t.status IN ('deploying', 'queued') ORDER BY t.status, t.changed_at`) // deploying first
	if err != nil {
		httpx.ServerError(w, r, err, "could not read the tasks")
		return
	}
	for _, t := range waiting {
		p, live := d.projects[t.Project], req.Live[t.Project]
		if p == nil || live == "" {
			continue // not a system of this deployer
		}
		if t.Status == stateQueued {
			// What runs may be older than main: whatever lies between them comes
			// along, so all of it must be what may be changed from here.
			diff, err := d.github.compare(ctx, p, live, t.Head)
			if err != nil {
				slog.WarnContext(ctx, "develop: a deployment waits", "task", t.Number, "error", err)
				continue
			}
			why := diff.refused(p)
			if diff.Status != "ahead" && diff.Status != "identical" {
				why = "what runs is not in main"
			}
			if why != "" {
				why = "The team has to release what is in main first: " + why
				if err := d.giveBack(ctx, t, eventDeployFailed, why); err != nil && !errors.Is(err, errMoved) {
					httpx.ServerError(w, r, err, "could not give the task back")
					return
				}
				continue
			}
			if err := d.move(ctx, t.ID, step{from: []string{stateQueued}, to: stateDeploying, head: t.Head, kind: eventDeploying,
				set: map[string]any{"before_sha": live}}); errors.Is(err, errMoved) {
				continue
			} else if err != nil {
				httpx.ServerError(w, r, err, "could not begin the deployment")
				return
			}
		}
		httpx.JSON(w, http.StatusOK, job{t.ID, t.Project, t.Head})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleSource: GET /api/v1/develop/deployer/source/{id} → the commit's files, tar.gz.
func (d *Develop) handleSource(w http.ResponseWriter, r *http.Request) {
	t, err := d.task(r.Context(), chi.URLParam(r, "id"))
	if errors.Is(err, errNoTask) || err == nil && (t.Status != stateDeploying || d.projects[t.Project] == nil) {
		httpx.Error(w, http.StatusNotFound, "not a deployment under way")
		return
	} else if err != nil {
		httpx.ServerError(w, r, err, "could not read the task")
		return
	}
	files, err := d.github.archive(r.Context(), d.projects[t.Project], t.Head)
	if err != nil {
		httpx.ServerError(w, r, err, "could not get the source")
		return
	}
	defer func() { _ = files.Close() }()
	w.Header().Set("Content-Type", "application/gzip")
	if _, err := io.Copy(w, io.LimitReader(files, maxSnapshot)); err != nil {
		slog.WarnContext(r.Context(), "develop: the source did not get through", "error", err)
	}
}

// handleResult: POST /api/v1/develop/deployer/result {"task", "ok", "detail"} → 204.
func (d *Develop) handleResult(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Task   string `json:"task"`
		OK     bool   `json:"ok"`
		Detail string `json:"detail"`
	}
	if httpx.DecodeLimited(r, &req, 1<<16) != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	d.lastSeen.Store(time.Now().Unix())
	t, err := d.task(r.Context(), req.Task)
	if err == nil {
		if t.Status != stateDeploying {
			err = errMoved
		} else if req.OK {
			err = d.move(r.Context(), t.ID, step{from: []string{stateDeploying}, to: stateLanding})
		} else {
			err = d.giveBack(r.Context(), t, eventDeployFailed, req.Detail)
		}
	}
	if errors.Is(err, errNoTask) || errors.Is(err, errMoved) {
		httpx.Error(w, http.StatusConflict, "not a deployment under way")
		return
	} else if err != nil {
		httpx.ServerError(w, r, err, "could not keep the result")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
