/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 * SPDX-License-Identifier: Apache-2.0
 */

package oauthserver

import (
	"net/url"
	"slices"
	"testing"
)

// An assistant registers only a callback of its own or the loopback, and its
// grant is its registration's whatever scope it asks for (connector.go).
func TestAnAssistantRegistersOnlyItsOwnCallback(t *testing.T) {
	for uri, want := range map[string]bool{
		"https://claude.ai/api/mcp/auth_callback":               true,
		"https://chatgpt.com/connector_platform_oauth_redirect": true,
		"http://localhost:7777/oauth/callback":                  true,
		"http://127.0.0.1:33418/callback":                       true,
		"https://oauth-redirect.googleusercontent.com/r/gemini": true,
		"https://evil.example/callback":                         false,
		"http://claude.ai/api/mcp/auth_callback":                false,
		"https://claude.ai.evil.example/cb":                     false,
		"https://user@claude.ai/cb":                             false,
		"https://claude.ai/cb#frag":                             false,
		"javascript:alert(1)":                                   false,
	} {
		if got := connectorRedirectOK(uri); got != want {
			t.Errorf("connectorRedirectOK(%q) = %v, want %v", uri, got, want)
		}
	}

	client := &Client{ClientID: connectorPrefix + "x", Scopes: connectorScopes}
	got, err := resolveScopes(url.Values{"scope": {"claudeai roles"}}, client)
	if err != nil || !slices.Equal(got, connectorScopes) {
		t.Fatalf("an assistant's scopes = %v, %v", got, err)
	}
	for _, q := range []url.Values{{"scope": {"nexus.develop offline_access"}}, {"resource": {"https://nexus.example" + developResource}}} {
		if got, _ := resolveScopes(q, client); !slices.Equal(got, developScopes) {
			t.Errorf("connected for development, %v gave %v", q, got)
		}
	}
	if _, err := resolveScopes(url.Values{"scope": {"roles"}}, &Client{ClientID: "other", Scopes: []string{"openid"}}); err == nil {
		t.Fatal("another client still gets only what it registered")
	}
}
