/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 * SPDX-License-Identifier: Apache-2.0
 */

package apps

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/govstack-mn/nexus-govstack/backend/internal/domain/auth"
	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/httpx"
	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/security"
)

func (h *Handlers) HandleInstallApp(w http.ResponseWriter, r *http.Request) {
	slug, claims, ok := slugActor(w, r)
	if !ok {
		return
	}

	if err := h.installer.InstallApp(r.Context(), claims.WorkspaceID, slug, claims.UserID); err != nil {
		// The failure used to be handed to the browser verbatim. That answered
		// a database outage with "bad request" and described the inside of the
		// server — constraint names, the module registry, the dependency graph
		// — to anyone who could press Install. Only the caller's own mistake is
		// reported as such; the rest goes to the log, where an operator can act
		// on it.
		if errors.Is(err, ErrAppNotFound) {
			httpx.Error(w, http.StatusNotFound, "app not found")
			return
		}
		if errors.Is(err, ErrAppNotAllowed) {
			httpx.Error(w, http.StatusForbidden, errNotAllowedMessage)
			return
		}
		slog.Error("app installation failed", "error", err, "app_slug", slug, "workspace_id", claims.WorkspaceID)
		httpx.Error(w, http.StatusInternalServerError,
			"could not install this app; the failure has been logged for your administrator")
		return
	}
	// The app gate reads a cached copy of this row, so the screen that just
	// pressed the button has to stop being told the old answer.
	h.ForgetGate(claims.WorkspaceID)

	httpx.JSON(w, http.StatusOK, map[string]string{"status": "installed", "app": slug})
}

// HandleUpgradeApp moves this workspace to the version the catalogue carries.
//
// Separate from install rather than folded into it: pressing "Install" on an
// app you already have is a mistake worth ignoring, while pressing "Update"
// when there is nothing to update is a question worth answering — and the
// answer, 409, is what stops a store screen offering the button for ever.
func (h *Handlers) HandleUpgradeApp(w http.ResponseWriter, r *http.Request) {
	slug, claims, ok := slugActor(w, r)
	if !ok {
		return
	}

	from, to, err := h.installer.UpgradeApp(r.Context(), claims.WorkspaceID, slug, claims.UserID)
	switch {
	case errors.Is(err, ErrAppNotFound):
		httpx.Error(w, http.StatusNotFound, "app not found")
		return
	case errors.Is(err, ErrNotInstalled):
		httpx.Error(w, http.StatusNotFound, "this app is not installed for your workspace")
		return
	case errors.Is(err, ErrAppNotAllowed):
		httpx.Error(w, http.StatusForbidden, errNotAllowedMessage)
		return
	case errors.Is(err, ErrAlreadyCurrent):
		httpx.JSON(w, http.StatusConflict, map[string]string{
			"error":             "this app is already on the latest version",
			"installed_version": from,
			"latest_version":    to,
		})
		return
	case err != nil:
		slog.Error("app upgrade failed", "error", err, "app_slug", slug, "workspace_id", claims.WorkspaceID)
		httpx.Error(w, http.StatusInternalServerError,
			"could not update this app; the failure has been logged for your administrator")
		return
	}

	// The app gate reads a cached copy of this row, so the screen that just
	// pressed the button has to stop being told the old answer.
	h.ForgetGate(claims.WorkspaceID)

	httpx.JSON(w, http.StatusOK, map[string]string{
		"status": "upgraded", "app": slug, "from": from, "to": to,
	})
}

// parseHeldFor reads back what holdForApproval recorded.
//
// It was written with fmt.Sprint over a slice — "[a b c]" — because the details
// column is a flat string map. Read here rather than at the point of storage so
// the event keeps the shape everything else in that table has.
func parseHeldFor(recorded string) []string {
	trimmed := strings.Trim(recorded, "[]")
	if trimmed == "" {
		return nil
	}
	return strings.Fields(trimmed)
}

// HandleSetAutoUpdate records whether an app should follow the catalogue.
//
// Turning it on also clears any pin: an administrator saying "keep this current"
// and one saying "hold this version" are the same decision from either end, and
// leaving the pin would make the switch look broken.
func (h *Handlers) HandleSetAutoUpdate(w http.ResponseWriter, r *http.Request) {
	slug, claims, ok := slugActor(w, r)
	if !ok {
		return
	}

	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&body); err != nil {
		httpx.Error(w, http.StatusBadRequest, "malformed request body")
		return
	}

	switch err := h.installer.SetAutoUpdate(r.Context(), claims.WorkspaceID, slug, body.Enabled); {
	case errors.Is(err, ErrAppNotFound):
		httpx.Error(w, http.StatusNotFound, "app not found")
		return
	case errors.Is(err, ErrNotInstalled):
		httpx.Error(w, http.StatusNotFound, "this app is not installed for your workspace")
		return
	case err != nil:
		slog.Error("could not set auto-update", "error", err, "app_slug", slug, "workspace_id", claims.WorkspaceID)
		httpx.Error(w, http.StatusInternalServerError, "could not save that preference")
		return
	}

	httpx.JSON(w, http.StatusOK, map[string]any{"app": slug, "auto_update": body.Enabled})
}

// HandleEnableApp and HandleDisableApp switch an installed app on or off for
// the workspace, without forgetting it.
func (h *Handlers) HandleEnableApp(w http.ResponseWriter, r *http.Request) {
	h.setEnabled(true)(w, r)
}

func (h *Handlers) HandleDisableApp(w http.ResponseWriter, r *http.Request) {
	h.setEnabled(false)(w, r)
}

func (h *Handlers) setEnabled(enabled bool) http.HandlerFunc {
	verb, status := "disable", "disabled"
	if enabled {
		verb, status = "enable", "enabled"
	}
	return func(w http.ResponseWriter, r *http.Request) {
		slug, claims, ok := slugActor(w, r)
		if !ok {
			return
		}
		if err := h.installer.SetEnabled(r.Context(), claims.WorkspaceID, slug, claims.UserID, enabled); err != nil {
			var needed *DependentsError
			switch {
			case errors.As(err, &needed):
				dependentsConflict(w, r, needed)
			case errors.Is(err, ErrAppNotFound):
				httpx.Error(w, http.StatusNotFound, "app not found")
			case errors.Is(err, ErrNotInstalled):
				httpx.Error(w, http.StatusBadRequest, "this app is not installed")
			case errors.Is(err, ErrAppNotAllowed):
				httpx.Error(w, http.StatusForbidden, errNotAllowedMessage)
			case errors.Is(err, ErrCoreApp):
				httpx.Error(w, http.StatusConflict, ErrCoreApp.Error())
			default:
				slog.Error("could not "+verb+" an app", "error", err, "app_slug", slug, "workspace_id", claims.WorkspaceID)
				httpx.Error(w, http.StatusInternalServerError, "could not "+verb+" this app")
			}
			return
		}
		// The app gate reads a cached copy of this row, so the screen that just
		// pressed the button has to stop being told the old answer.
		h.ForgetGate(claims.WorkspaceID)

		httpx.JSON(w, http.StatusOK, map[string]string{"status": status, "app": slug})
	}
}

// slugActor reads the {slug} a store route names and the caller acting on it,
// answering a malformed slug (400) or a missing caller (401) itself.
func slugActor(w http.ResponseWriter, r *http.Request) (string, auth.UserClaims, bool) {
	slug := chi.URLParam(r, "slug")
	if !security.IsValidSlug(slug) {
		httpx.Error(w, http.StatusBadRequest, "invalid app slug format")
		return "", auth.UserClaims{}, false
	}
	claims, ok := auth.RequireUser(w, r)
	return slug, claims, ok
}
