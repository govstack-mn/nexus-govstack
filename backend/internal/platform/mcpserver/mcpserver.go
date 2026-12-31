/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 * SPDX-License-Identifier: Apache-2.0
 */

// Package mcpserver answers the Model Context Protocol over HTTP, one JSON-RPC
// request at a time: what an AI assistant calls this platform with. Who is
// calling is the caller's to check first.
package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"

	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/config"
	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/httpx"
)

// Tool is one thing an assistant can do here. Call answers with the text the
// assistant reads.
type Tool struct {
	Name        string
	Title       string
	Description string
	// Properties and Required are the JSON schema of the arguments.
	Properties map[string]any
	Required   []string
	// Annotations tell the assistant what to ask its person about first.
	Annotations map[string]any
	Call        func(ctx context.Context, arguments json.RawMessage) (string, error)
}

// Refusal is an error whose words are for the assistant: it can put it right.
// Any other error is logged, and the assistant is told only that it failed.
type Refusal string

func (r Refusal) Error() string { return string(r) }

// Server is what one address offers.
type Server struct {
	Instructions string
	Tools        []Tool
	// Failed is said when a tool fails for a reason of our own.
	Failed string
}

var versions = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

const maxRequest = 1 << 20

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Serve answers one request.
func (s Server) Serve(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequest)).Decode(&req); err != nil {
		reply(w, nil, nil, &rpcError{-32700, "parse error"})
		return
	}
	if len(req.ID) == 0 { // a notification: nothing to answer
		w.WriteHeader(http.StatusAccepted)
		return
	}
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		version := versions[1]
		if slices.Contains(versions, p.ProtocolVersion) {
			version = p.ProtocolVersion
		}
		reply(w, req.ID, map[string]any{
			"protocolVersion": version,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "gerege-nexus", "title": config.BrandName(), "version": config.PlatformVersion},
			"instructions":    s.Instructions,
		}, nil)
	case "ping":
		reply(w, req.ID, map[string]any{}, nil)
	case "tools/list":
		tools := make([]any, 0, len(s.Tools))
		for _, t := range s.Tools {
			properties := t.Properties
			if properties == nil {
				properties = map[string]any{}
			}
			schema := map[string]any{"type": "object", "properties": properties}
			if len(t.Required) > 0 {
				schema["required"] = t.Required
			}
			tools = append(tools, map[string]any{"name": t.Name, "title": t.Title, "description": t.Description,
				"inputSchema": schema, "annotations": t.Annotations})
		}
		reply(w, req.ID, map[string]any{"tools": tools}, nil)
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		at := -1
		if json.Unmarshal(req.Params, &p) == nil {
			at = slices.IndexFunc(s.Tools, func(t Tool) bool { return t.Name == p.Name })
		}
		if at < 0 {
			reply(w, req.ID, nil, &rpcError{-32602, "unknown tool"})
			return
		}
		if len(p.Arguments) == 0 {
			p.Arguments = json.RawMessage("{}")
		}
		text, err := s.Tools[at].Call(r.Context(), p.Arguments)
		var refusal Refusal
		switch {
		case errors.As(err, &refusal):
			text = string(refusal)
		case err != nil:
			slog.ErrorContext(r.Context(), "an assistant's call failed", "tool", p.Name, "error", err)
			text = s.Failed
		}
		reply(w, req.ID, map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}, "isError": err != nil}, nil)
	default:
		reply(w, req.ID, nil, &rpcError{-32601, "method not found"})
	}
}

func reply(w http.ResponseWriter, id json.RawMessage, result any, rpcErr *rpcError) {
	if id == nil {
		id = json.RawMessage("null")
	}
	out := map[string]any{"jsonrpc": "2.0", "id": id}
	if rpcErr != nil {
		out["error"] = rpcErr
	} else {
		out["result"] = result
	}
	httpx.JSON(w, http.StatusOK, out)
}
