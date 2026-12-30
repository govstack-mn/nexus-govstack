/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 *
 * The OAuth2 clients the catalogue declares, registered here without anybody
 * typing them in.
 */

package apps

import (
	"context"
	"log/slog"
	"net/url"
	"slices"

	"github.com/govstack-mn/nexus-govstack/backend/pkg/catalog"
)

// externalClient is one client as an external app's manifest declares it.
type externalClient struct {
	AppID, ClientID, Name, URI string
	Redirects, PostLogout      []string
	Scopes                     []string
}

// externalClients picks the clients out of a catalogue: every external app
// with an sso_client_id and at least one redirect address. A second app
// claiming a client id already taken is skipped — the first keeps it, and the
// log says which lost.
func externalClients(apps []catalog.CatalogApp) []externalClient {
	var out []externalClient
	taken := map[string]string{}
	for _, app := range apps {
		ext := app.Manifest.External
		if !app.Manifest.IsExternal() || ext == nil || ext.SSOClientID == "" || len(ext.RedirectURIs) == 0 {
			continue
		}
		if owner, ok := taken[ext.SSOClientID]; ok {
			slog.Error("catalog: two external apps declare one sso_client_id; the first keeps it",
				"client_id", ext.SSOClientID, "kept", owner, "skipped", app.ID)
			continue
		}
		taken[ext.SSOClientID] = app.ID
		scopes := ext.Scopes
		if len(scopes) == 0 {
			scopes = []string{"openid", "profile", "email"}
		}
		if !slices.Contains(scopes, "openid") {
			scopes = append([]string{"openid"}, scopes...)
		}
		origin := ""
		if u, err := url.Parse(ext.LaunchURL); err == nil {
			origin = u.Scheme + "://" + u.Host
		}
		out = append(out, externalClient{
			AppID: app.ID, ClientID: ext.SSOClientID, Name: app.Name, URI: origin,
			Redirects: ext.RedirectURIs, PostLogout: nonNil(ext.PostLogoutRedirectURIs), Scopes: scopes,
		})
	}
	return out
}

// provisionExternalClients makes workspace.oauth2_clients agree with the
// catalogue's external apps: each declared client is created or brought up to
// its manifest, and one whose app left the catalogue is removed (its codes,
// tokens and consents cascade with it).
//
// Only rows the catalogue owns (app_id set) are touched. A client of the same
// id that a workspace registered by hand stays theirs, and the log says
// the manifest's declaration was not applied.
//
// Registration is not admission: the authorization endpoint still asks
// externalAppGate whether the person's workspace — or the person — has the
// app installed, so a client existing here lets nobody in by itself.
func (h *Handlers) provisionExternalClients(ctx context.Context) {
	apps := h.installer.GetCatalog()
	declared := externalClients(apps)
	// The departed go first, so that an app renamed in the catalogue finds its
	// client id free. An empty catalogue is far likelier a registry that
	// answered nothing than a store that withdrew every app; a lingering client
	// admits only who has its app installed (externalAppGate.AllowClient).
	if len(apps) > 0 {
		clients, owners := make([]string, 0, len(declared)), make([]string, 0, len(declared))
		for _, c := range declared {
			clients, owners = append(clients, c.ClientID), append(owners, c.AppID)
		}
		if _, err := h.db.Exec(ctx, `
			DELETE FROM workspace.oauth2_clients c
			 WHERE c.app_id IS NOT NULL
			   AND NOT EXISTS (SELECT 1 FROM unnest($1::text[], $2::text[]) AS d(client_id, app_id)
			                    WHERE d.client_id = c.client_id AND d.app_id = c.app_id)`, clients, owners); err != nil {
			slog.Error("catalog: could not remove the clients of departed external apps", "error", err)
		}
	}
	for _, c := range declared {
		tag, err := h.db.Exec(ctx, `
			INSERT INTO workspace.oauth2_clients
				(workspace_id, app_id, client_id, client_name, client_uri, client_type,
				 redirect_uris, grant_types, scopes, post_logout_redirect_uris)
			VALUES (NULL, $1, $2, $3, $4, 'public', $5, '{authorization_code}', $6, $7)
			ON CONFLICT (client_id) DO UPDATE
			   SET client_name = EXCLUDED.client_name, client_uri = EXCLUDED.client_uri,
			       redirect_uris = EXCLUDED.redirect_uris, scopes = EXCLUDED.scopes,
			       post_logout_redirect_uris = EXCLUDED.post_logout_redirect_uris, updated_at = NOW()
			 WHERE oauth2_clients.app_id = EXCLUDED.app_id`,
			c.AppID, c.ClientID, c.Name, c.URI, c.Redirects, c.Scopes, c.PostLogout)
		switch {
		case err != nil:
			slog.Error("catalog: could not register an external app's client", "client_id", c.ClientID, "error", err)
		case tag.RowsAffected() == 0:
			slog.Warn("catalog: an external app's client id is registered here by somebody else; left as it is",
				"client_id", c.ClientID, "app_id", c.AppID)
		}
	}
}

func nonNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}
