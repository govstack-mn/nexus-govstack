/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 * SPDX-License-Identifier: Apache-2.0
 */

package oauthserver

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/govstack-mn/nexus-govstack/backend/internal/testutil"
	"github.com/jackc/pgx/v5/pgxpool"
)

// A person sees the applications they let in, in the workspace they are in,
// and taking one back ends the access the application had: its consent and
// every token it holds in their name there — not anybody else's, and not the
// same person's grant in another workspace.
func TestAPersonTakesAnApplicationsAccessBack(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, testutil.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	here, there := makeWorkspace(t, pool), makeWorkspace(t, pool)
	person := func() string {
		var id string
		if err := pool.QueryRow(ctx, `INSERT INTO registry.users (email, password_hash, name)
			VALUES ('grant-'||$1||'@example.com', 'x', 'Grant') RETURNING id::text`, NewIdentifier(8)).Scan(&id); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM registry.users WHERE id = $1::uuid`, id) })
		return id
	}
	me, other := person(), person()
	store := NewStore(pool)
	client, err := store.CreateClient(ctx, &Client{
		WorkspaceID: here, ClientID: "app_grant_" + NewIdentifier(8), ClientName: "Calendar",
		ClientType: clientTypeConfidential, RedirectURIs: []string{"https://client.test/cb"},
		GrantTypes: SupportedGrantTypes, Scopes: []string{"openid", "email"},
	}, HashSecret("sec_"+NewIdentifier(48)), me)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range []struct{ workspace, user string }{{here, me}, {there, me}, {here, other}} {
		if err := store.SaveConsent(ctx, g.workspace, g.user, client.ClientID, []string{"openid", "email"}); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO workspace.oauth2_tokens (token_hash, token_type, client_id, workspace_id, user_id, expires_at)
			VALUES (encode(sha256(gen_random_uuid()::text::bytea), 'hex'), 'refresh', $1, $2, $3, $4)`,
			client.ClientID, g.workspace, g.user, time.Now().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}

	// The code under test runs as a request would: the workspace role, bound
	// to the person and the workspace they are in.
	app := NewStore(testutil.AppPool(t))
	in := testutil.WorkspaceContext(here, me)
	grants, err := app.Grants(in, here, me)
	if err != nil || len(grants) != 1 || grants[0].Name != "Calendar" || len(grants[0].Scopes) != 2 {
		t.Fatalf("the person's grants here: %+v, %v", grants, err)
	}
	if err := app.Withdraw(in, here, me, client.ClientID); err != nil {
		t.Fatal(err)
	}
	if err := app.Withdraw(in, here, me, client.ClientID); !errors.Is(err, ErrNotFound) {
		t.Errorf("withdrawing twice: %v", err)
	}
	live := func(workspace, user string) (consents, tokens int) {
		_ = pool.QueryRow(ctx, `SELECT
			(SELECT count(*) FROM workspace.oauth2_consents WHERE workspace_id = $1 AND user_id = $2 AND client_id = $3),
			(SELECT count(*) FROM workspace.oauth2_tokens WHERE workspace_id = $1 AND user_id = $2 AND client_id = $3 AND revoked_at IS NULL)`,
			workspace, user, client.ClientID).Scan(&consents, &tokens)
		return
	}
	if c, tk := live(here, me); c != 0 || tk != 0 {
		t.Errorf("after withdrawing, the application still has %d consents and %d tokens", c, tk)
	}
	if c, tk := live(there, me); c != 1 || tk != 1 {
		t.Errorf("the same person's grant in another workspace went too: %d, %d", c, tk)
	}
	if c, tk := live(here, other); c != 1 || tk != 1 {
		t.Errorf("somebody else's grant went too: %d, %d", c, tk)
	}
}

// The owner of a client sees and ends what it holds for people signed in
// anywhere, and a person sees and takes back a grant to a client that is
// another workspace's. Both run as a request does: bound to one workspace.
func TestGrantsAcrossWorkspacesAreSeenAndEnded(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	home := makeWorkspace(t, f.pool)
	app := NewStore(testutil.AppPool(t))
	give := func() {
		if err := f.provider.store.SaveConsent(ctx, home, f.userID, f.client.ClientID, []string{"openid"}); err != nil {
			t.Fatal(err)
		}
		row := f.row(tokenTypeRefresh, nil)
		row.WorkspaceID = home
		if _, err := f.provider.store.SaveToken(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	live := func() (n int) {
		if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM workspace.oauth2_tokens
			WHERE client_id = $1 AND revoked_at IS NULL`, f.client.ClientID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	owner := testutil.WorkspaceContext(f.workspaceID, "")
	person := testutil.WorkspaceContext(home, f.userID)

	give()
	if grants, err := app.Grants(person, home, f.userID); err != nil || len(grants) != 1 {
		t.Fatalf("the person's grant to another workspace's client: %v, %v", grants, err)
	}
	if list, err := app.ConsentsByWorkspace(owner, f.workspaceID, 10); err != nil || len(list) != 1 {
		t.Fatalf("the owner's list of consents: %v, %v", list, err)
	}
	if list, err := app.ClientActivityByWorkspace(owner, f.workspaceID); err != nil || len(list) != 1 || list[0].ActiveRefresh != 1 {
		t.Fatalf("the owner's list of clients: %+v, %v", list, err)
	}
	// Nobody else's client, whoever asks.
	if n, err := app.RevokeClientTokens(person, home, f.client.ClientID); err != nil || n != 0 || live() != 1 {
		t.Fatalf("a workspace ended %d tokens of a client that is not its own (%v)", n, err)
	}
	if n, err := app.RevokeClientTokens(owner, f.workspaceID, f.client.ClientID); err != nil || n != 1 || live() != 0 {
		t.Fatalf("ending every token of the client ended %d, %v", n, err)
	}

	give()
	if err := app.WithdrawConsent(owner, f.workspaceID, f.client.ClientID, f.userID); err != nil || live() != 0 {
		t.Fatalf("the owner withdrew a person's consent: %v, %d tokens left", err, live())
	}
}
