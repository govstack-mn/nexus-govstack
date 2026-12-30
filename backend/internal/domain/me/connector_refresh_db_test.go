/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 * SPDX-License-Identifier: Apache-2.0
 */

package me_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/govstack-mn/nexus-govstack/backend/internal/domain/me"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/nexus"
)

// A provider that takes a refresh token once (and ends the grant when it sees it
// again) keeps working: the tools of one question, called at the same time, find
// the tokens the first refresh kept.
func TestARefreshTokenIsSpentOnce(t *testing.T) {
	t.Setenv("INTEGRATION_ENCRYPTION_KEY", "a test key that is long enough to hash")
	t.Setenv("ALLOWED_ORIGINS", "https://nexus.example")
	t.Setenv("GOOGLE_OAUTH_CLIENT_ID", "gov-client")
	t.Setenv("GOOGLE_OAUTH_CLIENT_SECRET", "gov-secret")
	var mu sync.Mutex
	n := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/token" {
			mcpAnswer(w, r)
			return
		}
		_ = r.ParseForm()
		mu.Lock()
		defer mu.Unlock()
		if r.Form.Get("grant_type") == "refresh_token" && r.Form.Get("refresh_token") != fmt.Sprint("r", n) {
			t.Errorf("a spent refresh token was presented: %s, the live one is r%d", r.Form.Get("refresh_token"), n)
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": "invalid_grant"})
			return
		}
		n++
		exp := 3600
		if n == 1 {
			exp = 1
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "a", "refresh_token": fmt.Sprint("r", n), "expires_in": exp, "scope": "one"})
	}))
	defer srv.Close()
	defer me.UseMCPHTTP(srv.Client())()
	defer me.UseProvider("google", srv.URL)()
	defer me.UseConnector(me.ConnectorDef{Key: "g", Name: "G", Auth: "oauth", Provider: "google", URL: srv.URL + "/mcp", Scopes: []string{"one"}})()
	pool := openPool(t)
	_, userID := seedUser(t, pool)
	store := me.New(pool)
	ctx := nexus.WithUserScope(nexus.WithUser(context.Background(), nexus.UserClaims{UserID: userID}))
	r := chi.NewRouter()
	r.Post("/connectors/callback", store.HandleConnectCallback)
	r.Post("/connectors/{id}/connect", store.HandleConnect)
	call := func(path, body string) string {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)).WithContext(ctx))
		if rec.Code != 200 {
			t.Fatal(rec.Code, rec.Body)
		}
		return rec.Body.String()
	}
	var st struct {
		URL string `json:"authorization_url"`
	}
	_ = json.Unmarshal([]byte(call("/connectors/catalog%3Ag/connect", `{"redirect":"https://nexus.example/connectors/callback"}`)), &st)
	u, _ := url.Parse(st.URL)
	call("/connectors/callback", `{"state":"`+u.Query().Get("state")+`","code":"c"}`)
	tools := store.AssistantConnectors(ctx, userID)
	if len(tools) != 1 {
		t.Fatal(tools)
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if _, err := tools[0].Call(ctx, map[string]any{"text": "x"}); err != nil {
				t.Errorf("a tool call after the refresh: %v", err)
			}
		})
	}
	wg.Wait()
	// It runs out again, for all of them at once.
	if _, err := pool.Exec(context.Background(), `UPDATE registry.user_connectors SET token_expires_at = NOW() WHERE user_id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		wg.Go(func() {
			if _, err := tools[0].Call(ctx, map[string]any{"text": "x"}); err != nil {
				t.Errorf("a tool call while another refreshes: %v", err)
			}
		})
	}
	wg.Wait()
	if n != 3 {
		t.Errorf("%d token exchanges, want 3: the sign-in and two refreshes", n)
	}
	// Switched off while a question that has its tools is being answered: the
	// refresh does not switch it on again.
	if _, err := pool.Exec(context.Background(), `UPDATE registry.user_connectors SET token_expires_at = NOW(), enabled = false WHERE user_id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	_, _ = tools[0].Call(ctx, map[string]any{"text": "x"})
	var enabled bool
	if err := pool.QueryRow(context.Background(), `SELECT enabled FROM registry.user_connectors WHERE user_id = $1`, userID).Scan(&enabled); err != nil {
		t.Fatal(err)
	}
	if enabled || n != 4 {
		t.Errorf("after a refresh (%d exchanges) a connector switched off is enabled = %v", n, enabled)
	}
}
