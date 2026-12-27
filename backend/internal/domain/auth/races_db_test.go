/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 * SPDX-License-Identifier: Apache-2.0
 */

package auth

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/govstack-mn/nexus-govstack/backend/internal/testutil"
)

func racer(t *testing.T) (*Handlers, *SessionStore, string, [2]string) {
	t.Helper()
	pool := testutil.DB(t)
	ctx := context.Background()
	var user string
	var spaces [2]string
	if err := pool.QueryRow(ctx, `INSERT INTO registry.users (email, password_hash, name)
		VALUES ('race-' || gen_random_uuid() || '@example.mn', 'x', 't') RETURNING id::text`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	for i := range spaces {
		if err := pool.QueryRow(ctx, `INSERT INTO registry.workspaces (name, slug)
			VALUES ('race', 'race-' || substr(gen_random_uuid()::text, 1, 13)) RETURNING id::text`).Scan(&spaces[i]); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO workspace.members (workspace_id, user_id) VALUES ($1, $2)`, spaces[i], user); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM registry.workspaces WHERE id = ANY($1::uuid[])`, spaces[:])
		_, _ = pool.Exec(ctx, `DELETE FROM registry.users WHERE id = $1`, user)
	})
	app := testutil.AppPool(t)
	store := NewSessionStore(app, time.Hour)
	return New(Deps{DB: app, Sessions: store}), store, user, spaces
}

// Guesses sent at the same moment are each counted: ten at once lock the
// account as ten in a row do.
func TestGuessesAtOnceAreEachCounted(t *testing.T) {
	h, _, user, _ := racer(t)
	ctx := context.Background()
	var wg sync.WaitGroup
	for range maxLoginFailures {
		wg.Go(func() { h.recordLoginFailure(ctx, user) })
	}
	wg.Wait()
	locked, err := GuessesSpent(ctx, h.db, user)
	if err != nil || !locked {
		t.Fatalf("locked=%v err=%v after %d guesses at once", locked, err, maxLoginFailures)
	}
}

// Signing out everywhere leaves nothing behind, though a switch of workspace
// is making a new session at that moment.
func TestASwitchDoesNotOutliveSigningOutEverywhere(t *testing.T) {
	h, store, user, spaces := racer(t)
	ctx := context.Background()
	for range 40 {
		token, _, err := store.Create(ctx, user, spaces[0], "password", "test", "127.0.0.1")
		if err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		wg.Go(func() { _, _, _ = store.SwitchWorkspace(ctx, token, spaces[1]) })
		wg.Go(func() {
			if _, err := store.RevokeAllForUser(ctx, user); err != nil {
				t.Error(err)
			}
		})
		wg.Wait()
		var live int
		if err := h.db.QueryRow(ctx, `SELECT count(*) FROM workspace.sessions WHERE user_id = $1 AND revoked_at IS NULL`, user).Scan(&live); err != nil {
			t.Fatal(err)
		}
		if live != 0 {
			t.Fatalf("%d sessions outlived signing out everywhere", live)
		}
	}
}
