/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 * SPDX-License-Identifier: Apache-2.0
 *
 * Locking an account and unlocking it: registry.users.active. A locked
 * account cannot sign in (auth.ErrAccountInactive) and every session, OAuth2
 * token and device grant it holds ends in the same transaction
 * (auth.RevokeAllForUserIn).
 */

package admin

import (
	"context"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/govstack-mn/nexus-govstack/backend/internal/domain/audit"
	"github.com/govstack-mn/nexus-govstack/backend/internal/domain/auth"
	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/dbguard"
	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/httpx"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/find"
)

// CodeSelf refuses an administrator locking their own account.
const CodeSelf = "self"

// User is one account as the administration lists it.
type User struct {
	ID     string `json:"id"`
	Email  string `json:"email"`
	Name   string `json:"name"`
	Active bool   `json:"active"`
	Admin  bool   `json:"is_admin"`
}

// searchUsers finds accounts by $1, the words of a person's names and
// addresses in either alphabet, or $2, the whole registration number: part of
// one finds nobody, so that numbers cannot be guessed digit by digit.
var searchUsers = `
	SELECT u.id::text, u.email, u.name, u.active, u.is_admin
	  FROM registry.users u
	  LEFT JOIN registry.user_eid_identities e ON e.user_id = u.id
	 WHERE ` + find.Where(`concat_ws(' ', u.name, u.username, u.email, e.surname, e.given_name,
		e.claims->>'last_name_en', e.claims->>'first_name_en',
		(SELECT string_agg(concat_ws(' ', s.name, s.email), ' ') FROM registry.user_sso_identities s WHERE s.user_id = u.id))`, "$1") + `
	    OR ` + find.SQL("e.reg_number") + ` = $2
	 ORDER BY lower(u.email), u.id
	 LIMIT $3`

// HandleSearchUsers: POST /api/v1/admin/users/search {"q"} → {"users":[…]}:
// the accounts searchUsers finds. Never the whole list, and never in the URL:
// what is searched for is a person's name, number or address, and URLs are
// kept in browser histories and proxy logs (govstack-cfr-architecture#req-6).
func (h *Handlers) HandleSearchUsers(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Q string `json:"q"`
	}
	if httpx.DecodeLimited(r, &req, 1<<12) != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	q := strings.TrimSpace(req.Q)
	if q == "" {
		httpx.JSON(w, http.StatusOK, map[string]any{"users": []User{}})
		return
	}
	words := find.Words(q)
	rows, err := h.db.Query(dbguard.OnPlatformPath(r.Context()),
		searchUsers, words, strings.Join(words, ""), listLimit)
	if err != nil {
		httpx.ServerError(w, r, err, "could not read the accounts")
		return
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[User])
	if err != nil {
		httpx.ServerError(w, r, err, "could not read the accounts")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"users": found})
}

// HandleLockUser: POST /api/v1/admin/users/{id}/lock {"reason"} → 204. No fresh
// sign-in: it protects. An administrator may lock another but not themselves —
// which also means the deployment always keeps the one who pressed it.
func (h *Handlers) HandleLockUser(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	if httpx.DecodeLimited(r, &req, 1<<12) != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.Reason = strings.TrimSpace(req.Reason)
	if req.Reason == "" || len(req.Reason) > maxReason {
		httpx.ErrorCode(w, http.StatusBadRequest, CodeReasonRequired, "say why the account is locked")
		return
	}
	id := chi.URLParam(r, "id")
	if id == claims.UserID {
		httpx.ErrorCode(w, http.StatusConflict, CodeSelf, "you cannot lock your own account")
		return
	}
	ctx := dbguard.OnPlatformPath(r.Context())
	err := pgx.BeginFunc(ctx, h.db, func(tx pgx.Tx) error {
		// In turn with every grant and revocation (set), so that two
		// administrators locking each other do not leave nobody.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, int64(lockKey)); err != nil {
			return err
		}
		if err := setActive(ctx, tx, id, false); err != nil {
			return err
		}
		var left bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM registry.users WHERE is_admin AND active)`).Scan(&left); err != nil {
			return err
		}
		if !left {
			return errRefused{http.StatusConflict, CodeLastAdmin, "the last administrator cannot be locked"}
		}
		if err := auth.RevokeAllForUserIn(ctx, tx, id); err != nil {
			return err
		}
		return audit.RecordTx(ctx, tx, audit.NoWorkspace, claims.UserID, "admin.user.locked", id,
			map[string]any{"reason": req.Reason})
	})
	if err != nil {
		answer(w, r, err, "could not lock the account")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// HandleUnlockUser: DELETE /api/v1/admin/users/{id}/lock → 204. The person
// signs in again; nothing that was revoked comes back.
func (h *Handlers) HandleUnlockUser(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	ctx := dbguard.OnPlatformPath(r.Context())
	err := pgx.BeginFunc(ctx, h.db, func(tx pgx.Tx) error {
		if err := setActive(ctx, tx, id, true); err != nil {
			return err
		}
		return audit.RecordTx(ctx, tx, audit.NoWorkspace, claims.UserID, "admin.user.unlocked", id, nil)
	})
	if err != nil {
		answer(w, r, err, "could not unlock the account")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func setActive(ctx context.Context, tx pgx.Tx, id string, active bool) error {
	tag, err := tx.Exec(ctx, `UPDATE registry.users SET active = $2 WHERE id::text = $1`, id, active)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errRefused{http.StatusNotFound, CodeNoSuchUser, "no such account"}
	}
	return nil
}
