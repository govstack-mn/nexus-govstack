/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 * SPDX-License-Identifier: Apache-2.0
 */

package oauthserver

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/govstack-mn/nexus-govstack/backend/internal/domain/auth"
	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/secrethash"
)

func (f *fixture) row(kind string, parent *string) *Token {
	return &Token{
		TokenHash: secrethash.Hex(NewIdentifier(32)), TokenType: kind, ClientID: f.client.ClientID,
		WorkspaceID: f.workspaceID, UserID: &f.userID, Scopes: []string{"openid"}, ParentID: parent,
		ExpiresAt: time.Now().Add(time.Hour),
	}
}

// The sweep takes away retired tokens, never the live one that replaced them,
// and a retired refresh token stays known while it could still be presented.
func TestTheSweepLeavesTheLiveEndOfARefreshChain(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	s := f.provider.store
	old, err := s.SaveToken(ctx, f.row(tokenTypeRefresh, nil))
	if err != nil {
		t.Fatal(err)
	}
	f.consent(t)
	access, live := f.row(tokenTypeAccess, &old.ID), f.row(tokenTypeRefresh, &old.ID)
	if ok, err := s.RotateRefreshToken(ctx, old.ID, access, live); err != nil || !ok {
		t.Fatalf("rotated=%v err=%v", ok, err)
	}
	there := func(id string) (n int) {
		if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM workspace.oauth2_tokens WHERE id = $1`, id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	sweep := func(age string) {
		if _, err := f.pool.Exec(ctx, age, old.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := s.DeleteExpired(ctx); err != nil {
			t.Fatal(err)
		}
	}
	sweep(`UPDATE workspace.oauth2_tokens SET revoked_at = NOW() - INTERVAL '2 days' WHERE id = $1`)
	if there(old.ID) != 1 || there(live.ID) != 1 {
		t.Fatal("a retired refresh token must be known until it would have expired")
	}
	sweep(`UPDATE workspace.oauth2_tokens SET expires_at = NOW() - INTERVAL '2 days' WHERE id = $1`)
	if there(old.ID) != 0 || there(live.ID) != 1 {
		t.Fatalf("after the sweep: old=%d live=%d, want 0 and 1", there(old.ID), there(live.ID))
	}
}

// A code whose person signed out everywhere while it was being exchanged gives
// no tokens.
func TestACodeEndedMeanwhileGivesNoTokens(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	hash := secrethash.Hex(f.codeFromRedirect(t))
	if _, err := f.provider.store.ConsumeAuthCode(ctx, hash); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.NewSessionStore(f.pool, time.Hour).RevokeAllForUser(ctx, f.userID); err != nil {
		t.Fatal(err)
	}
	if err := f.provider.store.SaveTokens(ctx, hash, f.row(tokenTypeAccess, nil), nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err=%v, want ErrNotFound", err)
	}
}

// prompt=login and max_age send somebody who is signed in to sign in again,
// once: the address they come back to accepts the new sign-in.
func TestAClientMayAskForANewSignIn(t *testing.T) {
	f := newFixture(t)
	f.consent(t)
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `INSERT INTO workspace.members (workspace_id, user_id) VALUES ($1, $2)`, f.workspaceID, f.userID); err != nil {
		t.Fatal(err)
	}
	signedIn := func(ago string) {
		if _, err := f.pool.Exec(ctx, `
			INSERT INTO workspace.sessions (token_hash, user_id, workspace_id, auth_method, expires_at, created_at)
			VALUES ($1, $2, $3, 'eid', NOW() + INTERVAL '1 hour', NOW() - $4::interval)
			ON CONFLICT (token_hash) DO UPDATE SET created_at = EXCLUDED.created_at`,
			secrethash.Hex("test-session"), f.userID, f.workspaceID, ago); err != nil {
			t.Fatal(err)
		}
	}
	for _, asked := range []url.Values{{"prompt": {"login"}}, {"max_age": {"60"}}} {
		signedIn("1 hour")
		status, to := f.authorize(t, asked)
		if status != http.StatusFound || !strings.HasPrefix(to, testIssuer+"/login?again=1&next=") {
			t.Fatalf("%v: %d %s", asked, status, to)
		}
		if _, silent := f.authorize(t, url.Values{"prompt": {"none"}, "max_age": {"60"}}); !strings.Contains(silent, "login_required") {
			t.Errorf("prompt=none with an old sign-in went to %s", silent)
		}
		login, _ := url.Parse(to)
		next, _ := url.Parse(login.Query().Get("next"))
		if _, to = f.authorize(t, next.Query()); !strings.Contains(to, "/login?again=1") {
			t.Errorf("%v: coming back without a new sign-in went to %s", asked, to)
		}
		signedIn("0 seconds")
		if _, to = f.authorize(t, next.Query()); !strings.Contains(to, "code=") {
			t.Errorf("%v: coming back after signing in went to %s", asked, to)
		}
	}
	signedIn("1 hour")
	if _, to := f.authorize(t, url.Values{"max_age": {strconv.Itoa(7200)}}); !strings.Contains(to, "code=") {
		t.Errorf("a sign-in young enough went to %s", to)
	}
}
