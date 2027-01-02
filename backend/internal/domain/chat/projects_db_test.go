/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 * SPDX-License-Identifier: Apache-2.0
 */

package chat_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/govstack-mn/nexus-govstack/backend/internal/domain/chat"
)

// A project is its member's own in one workspace; a conversation goes into it,
// out of it, and outlives it.
func TestProjectsHoldTheMembersOwnConversations(t *testing.T) {
	f := newFixture(t)
	do := func(method, path, body string) chat.Conversation {
		t.Helper()
		want := http.StatusOK
		if method == http.MethodPost {
			want = http.StatusCreated
		}
		return decode[chat.Conversation](t, f.do(t, f.workspace, f.author, method, path, body), want)
	}
	p := decode[chat.Project](t, f.do(t, f.workspace, f.author, http.MethodPost, "/me/projects", `{"name":"  X-Road  холболт "}`), http.StatusCreated)
	if p.Name != "X-Road холболт" {
		t.Fatalf("made %+v", p)
	}
	for _, bad := range []string{`{"name":" "}`, `{"name":"` + strings.Repeat("я", chat.MaxProjectName+1) + `"}`} {
		code(t, f.do(t, f.workspace, f.author, http.MethodPost, "/me/projects", bad), http.StatusBadRequest, chat.CodeInvalid)
	}

	in := do(http.MethodPost, "/conversations", `{"project_id":"`+p.ID+`"}`)
	moved := do(http.MethodPost, "/conversations", "")
	if in.ProjectID == nil || *in.ProjectID != p.ID || moved.ProjectID != nil {
		t.Fatalf("begun in %v and %v", in.ProjectID, moved.ProjectID)
	}
	if got := do(http.MethodPatch, "/conversations/"+moved.ID, `{"project_id":"`+p.ID+`"}`); got.ProjectID == nil || *got.ProjectID != p.ID {
		t.Fatalf("not moved in: %+v", got)
	}
	if got := do(http.MethodPatch, "/conversations/"+moved.ID, `{"pinned":true}`); got.ProjectID == nil {
		t.Error("pinning took it out of the project")
	}
	if got := do(http.MethodPatch, "/conversations/"+moved.ID, `{"project_id":""}`); got.ProjectID != nil {
		t.Errorf("not taken out: %+v", got)
	}

	// Nobody else sees the project, changes it or puts a conversation in it.
	for _, who := range [][2]string{{f.workspace, f.colleague}, {f.other, f.author}} {
		if got := decode[struct{ Projects []chat.Project }](t, f.do(t, who[0], who[1], http.MethodGet, "/me/projects", ""), http.StatusOK); len(got.Projects) != 0 {
			t.Errorf("%v sees %+v", who, got.Projects)
		}
		code(t, f.do(t, who[0], who[1], http.MethodPut, "/me/projects/"+p.ID, `{"name":"x"}`), http.StatusNotFound, chat.CodeNoProject)
		code(t, f.do(t, who[0], who[1], http.MethodDelete, "/me/projects/"+p.ID, ""), http.StatusNotFound, chat.CodeNoProject)
		code(t, f.do(t, who[0], who[1], http.MethodPost, "/conversations", `{"project_id":"`+p.ID+`"}`), http.StatusNotFound, chat.CodeNoProject)
		own := decode[chat.Conversation](t, f.do(t, who[0], who[1], http.MethodPost, "/conversations", ""), http.StatusCreated)
		code(t, f.do(t, who[0], who[1], http.MethodPatch, "/conversations/"+own.ID, `{"project_id":"`+p.ID+`"}`), http.StatusNotFound, chat.CodeNoProject)
	}
	code(t, f.do(t, f.workspace, f.author, http.MethodPatch, "/conversations/"+in.ID, `{"project_id":"x"}`), http.StatusNotFound, chat.CodeNoProject)

	if got := decode[chat.Project](t, f.do(t, f.workspace, f.author, http.MethodPut, "/me/projects/"+p.ID, `{"name":"X-Road"}`), http.StatusOK); got.Name != "X-Road" {
		t.Errorf("renamed %+v", got)
	}
	if rec := f.do(t, f.workspace, f.author, http.MethodDelete, "/me/projects/"+p.ID, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete answered %d", rec.Code)
	}
	if got := do(http.MethodGet, "/conversations/"+in.ID, ""); got.ProjectID != nil {
		t.Errorf("the conversation is still in %v", *got.ProjectID)
	}
}
