/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 * SPDX-License-Identifier: Apache-2.0
 */

package me

import (
	"net/http"
	"slices"
	"time"
)

// UseMCPHTTP lets a test reach its own TLS server, which the guarded client
// rightly refuses; it answers the undo.
func UseMCPHTTP(c *http.Client) func() {
	before := mcpHTTP
	mcpHTTP = c
	return func() { mcpHTTP = before }
}

// NewConnectorState is a sign-in state as startOAuth issues one, stamped with
// the given moment — so a test can keep one that is already too old.
func NewConnectorState(issued time.Time) string { return newState(issued) }

// UseConnector offers one more service, at a test server; it answers the undo.
func UseConnector(d ConnectorDef) func() {
	before := connectorCatalog
	connectorCatalog = append(slices.Clone(before), d)
	return func() { connectorCatalog = before }
}

// UseProvider has a provider's sign-in at a test server; it answers the undo.
func UseProvider(name, address string) func() {
	before := connectorProviders[name]
	changed := before
	changed.authorize, changed.token = address+"/authorize", address+"/token"
	connectorProviders[name] = changed
	return func() { connectorProviders[name] = before }
}
