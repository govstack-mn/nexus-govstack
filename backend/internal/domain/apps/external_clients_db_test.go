package apps

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"

	"github.com/govstack-mn/nexus-govstack/backend/pkg/catalog"
)

func externalApp(id, clientID string, redirects ...string) catalog.CatalogApp {
	return catalog.CatalogApp{ID: id, Name: id, Manifest: catalog.Manifest{
		ID: id, Type: catalog.TypeExternal,
		External: &catalog.ExternalSpec{LaunchURL: "https://app.test/start", SSOClientID: clientID, RedirectURIs: redirects},
	}}
}

// The catalogue registers, updates and removes its clients, and leaves a
// client of the same id that a workspace registered by hand alone.
func TestTheCatalogueRegistersExternalClients(t *testing.T) {
	pool := historyPool(t)
	ctx := context.Background()
	s := uuid.NewString()[:8]
	ours, theirs := "ours-"+s, "theirs-"+s

	workspaceID, _, _, _ := installedApp(t, pool)
	if _, err := pool.Exec(ctx, `INSERT INTO workspace.oauth2_clients
		(workspace_id, client_id, client_name, client_type, redirect_uris, grant_types, scopes, post_logout_redirect_uris)
		VALUES ($1, $2, 'hand-made', 'public', '{https://hand.test/cb}', '{authorization_code}', '{openid}', '{}')`,
		workspaceID, theirs); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM workspace.oauth2_clients WHERE client_id = ANY($1)`, []string{ours, theirs})
	})

	ai := NewAppInstaller(pool, nil, "1.0.0")
	h := &Handlers{db: pool, installer: ai}
	redirects := func(id string) (owner string, uris []string) {
		if err := pool.QueryRow(ctx, `SELECT COALESCE(app_id, workspace_id::text), redirect_uris
			FROM workspace.oauth2_clients WHERE client_id = $1`, id).Scan(&owner, &uris); err != nil {
			return "", nil
		}
		return owner, uris
	}

	ai.SetCatalog([]catalog.CatalogApp{
		externalApp("app.ours."+s, ours, "https://app.test/cb"),
		externalApp("app.theirs."+s, theirs, "https://app.test/cb"),
	})
	h.provisionExternalClients(ctx)
	if owner, uris := redirects(ours); owner != "app.ours."+s || len(uris) != 1 || uris[0] != "https://app.test/cb" {
		t.Fatalf("declared client = %s %v", owner, uris)
	}
	if owner, uris := redirects(theirs); owner != workspaceID || uris[0] != "https://hand.test/cb" {
		t.Fatalf("a workspace's client was taken over: %s %v", owner, uris)
	}

	ai.SetCatalog([]catalog.CatalogApp{
		externalApp("app.ours."+s, ours, "https://app.test/cb2"),
		externalApp("app.other."+s, "", ""),
	})
	h.provisionExternalClients(ctx)
	if _, uris := redirects(ours); len(uris) != 1 || uris[0] != "https://app.test/cb2" {
		t.Fatalf("a new version's redirect was not applied: %v", uris)
	}

	ai.SetCatalog([]catalog.CatalogApp{externalApp("app.other."+s, "", "")})
	h.provisionExternalClients(ctx)
	if owner, _ := redirects(ours); owner != "" {
		t.Fatal("the client of an app that left the catalogue is still registered")
	}
	if owner, _ := redirects(theirs); owner != workspaceID {
		t.Fatal("a workspace's client was removed with the catalogue's")
	}
}

// A client id that moves to another app of the catalogue goes with it, and one
// whose app the catalogue in memory does not name admits only who has the app.
func TestAClientFollowsItsApp(t *testing.T) {
	pool := historyPool(t)
	ctx := context.Background()
	s := uuid.NewString()[:8]
	client := "moved-" + s
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM workspace.oauth2_clients WHERE client_id = $1`, client) })
	workspaceID, _, _, _ := installedApp(t, pool)
	ai := NewAppInstaller(pool, nil, "1.0.0")
	h := &Handlers{db: pool, installer: ai}

	ai.SetCatalog([]catalog.CatalogApp{externalApp("app.old."+s, client, "https://app.test/cb")})
	h.provisionExternalClients(ctx)
	renamed := externalApp("app.new."+s, client, "https://app.test/cb")
	ai.SetCatalog([]catalog.CatalogApp{renamed})
	h.provisionExternalClients(ctx)
	if owns, err := h.ownsClient(ctx, renamed); err != nil || !owns {
		t.Fatalf("the renamed app does not hold its client: %v", err)
	}

	gate := externalAppGate{
		catalog: func() []catalog.CatalogApp { return nil },
		installed: func(_ context.Context, ws, app string) (bool, error) {
			return ws == "has-it" && app == "app.new."+s, nil
		},
		clientApp: h.clientApp,
	}
	for ws, want := range map[string]bool{workspaceID: false, "has-it": true} {
		if got, err := gate.AllowClient(ctx, ws, "", client); err != nil || got != want {
			t.Errorf("%s: allowed=%v (%v), want %v", ws, got, err, want)
		}
	}
	if got, err := gate.AllowClient(ctx, workspaceID, "", "nobodys-"+s); err != nil || !got {
		t.Errorf("a client that is no app's was refused (%v)", err)
	}
}

// An app whose new version opens at another host is not opened there until an
// administrator takes the update.
func TestAMovedAppWaitsForTheUpdate(t *testing.T) {
	pool := historyPool(t)
	ctx := context.Background()
	workspaceID, _, appID, _ := installedApp(t, pool)
	version := func(v, launch string) catalog.CatalogApp {
		app := externalApp(appID, "")
		app.Version, app.Manifest.Version, app.Manifest.External.LaunchURL = v, v, launch
		return app
	}
	old := version("1.0.0", "https://app.test/start")
	encoded, err := json.Marshal(old.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	h := &Handlers{db: pool, installer: NewAppInstaller(pool, nil, "1.0.0")}
	if _, err := pool.Exec(ctx, `INSERT INTO registry.app_versions (app_id, version, manifest) VALUES ($1, '1.0.0', $2)
		ON CONFLICT (app_id, version) DO UPDATE SET manifest = EXCLUDED.manifest`, appID, encoded); err != nil {
		t.Fatal(err)
	}
	set := func(v string) {
		if _, err := pool.Exec(ctx, `UPDATE workspace.app_installations SET installed_version = $3 WHERE workspace_id = $1 AND app_id = $2`,
			workspaceID, appID, v); err != nil {
			t.Fatal(err)
		}
	}
	set("1.0.0")
	gate := h.NewExternalAppGate()
	gate.installed = func(context.Context, string, string) (bool, error) { return true, nil }
	for _, tc := range []struct {
		what string
		app  catalog.CatalogApp
		want bool
	}{
		{"the installed version", old, true},
		{"a new path on the same host", version("1.1.0", "https://app.test/v2"), true},
		{"another host", version("1.1.0", "https://elsewhere.test/start"), false},
	} {
		if got, err := gate.allowApp(ctx, workspaceID, "", tc.app); err != nil || got != tc.want {
			t.Errorf("%s: allowed=%v (%v), want %v", tc.what, got, err, tc.want)
		}
	}
	set("1.1.0")
	if got, err := gate.allowApp(ctx, workspaceID, "", version("1.1.0", "https://elsewhere.test/start")); err != nil || !got {
		t.Errorf("after the update: allowed=%v (%v)", got, err)
	}
}
