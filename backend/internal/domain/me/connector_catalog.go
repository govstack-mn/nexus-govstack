/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 * SPDX-License-Identifier: Apache-2.0
 */

package me

// ConnectorDef is one service Nexus offers to connect: its own remote MCP
// server, and how a person signs in to it.
//
// Auth is "oauth" (signed in to with the service's OAuth — connector_oauth.go)
// or "none" (public tools, nothing to sign in to).
//
// Provider names a service that does not let an app register itself: the
// deployment registers once, and its client is a credential the administrator
// sets (connectorProviders). Without one, the client is discovered and
// registered from the MCP address.
//
// Scopes are asked for as they are here, the least the card promises.
type ConnectorDef struct {
	Key           string
	Name          string
	Description   string
	DescriptionEn string
	URL           string
	Auth          string
	Provider      string
	Scopes        []string
}

const googleScope = "https://www.googleapis.com/auth/"

// connectorCatalog is short on purpose: services a public servant already
// knows, each said as what it does for them. The addresses are Google's own
// (developers.google.com/workspace/guides/configure-mcp-servers). Meet has no
// tools of its own there; a meeting and its link are made in Calendar, so they
// are one card. v1self is Calendar's address for a client without elicitation.
var connectorCatalog = []ConnectorDef{
	{Key: "google-drive", Auth: "oauth", Provider: "google", Name: "Google Drive", URL: "https://drivemcp.googleapis.com/mcp/v1",
		Scopes:      []string{googleScope + "drive.readonly", googleScope + "drive.file"},
		Description: "Drive дэх файлаа хайж, уншуулж, шинэ файл үүсгүүлнэ.", DescriptionEn: "Find and read your Drive files, and create new ones."},
	{Key: "google-meet", Auth: "oauth", Provider: "google", Name: "Google Meet, Calendar", URL: "https://calendarmcp.googleapis.com/mcp/v1self",
		Scopes:      []string{googleScope + "calendar.events", googleScope + "calendar.calendarlist.readonly", googleScope + "calendar.events.freebusy"},
		Description: "Хурал товлож, Meet линк үүсгүүлнэ. Хуваариа харж, сул цагаа олно.", DescriptionEn: "Schedule a meeting with a Meet link, see your calendar and find a free time."},
	{Key: "gmail", Auth: "oauth", Provider: "google", Name: "Gmail", URL: "https://gmailmcp.googleapis.com/mcp/v1",
		Scopes:      []string{googleScope + "gmail.readonly", googleScope + "gmail.compose"},
		Description: "Захидлаа хайж, уншуулж, хариуны ноорог бичүүлнэ.", DescriptionEn: "Find and read your mail, and draft replies."},
	{Key: "google-docs", Auth: "oauth", Provider: "google", Name: "Google Docs", URL: "https://docsmcp.googleapis.com/mcp/v1",
		Scopes:      []string{googleScope + "documents"},
		Description: "Баримтаа уншуулж, засуулна.", DescriptionEn: "Read and edit your documents."},
	{Key: "google-sheets", Auth: "oauth", Provider: "google", Name: "Google Sheets", URL: "https://sheetsmcp.googleapis.com/mcp/v1",
		Scopes:      []string{googleScope + "spreadsheets"},
		Description: "Хүснэгтээ уншуулж, тоо мэдээлэл нэмүүлнэ.", DescriptionEn: "Read your spreadsheets and add data to them."},
}

func catalogConnector(key string) (ConnectorDef, bool) {
	for _, d := range connectorCatalog {
		if d.Key == key {
			return d, true
		}
	}
	return ConnectorDef{}, false
}
