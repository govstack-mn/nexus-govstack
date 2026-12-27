package main

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
)

// atDesk signs somebody in at the staff's own page.
func (w *world) atDesk(op *signer, claims map[string]any) headers {
	w.t.Helper()
	op.claims = claims
	rec := w.as("", nil, 303, "GET", "/desk/signin", "")
	to, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		w.t.Fatal(err)
	}
	q := to.Query()
	if q.Get("redirect_uri") != "https://desk.example.mn/desk/callback" || !strings.Contains(q.Get("claims"), "staff_number") || strings.Contains(q.Get("claims"), "phone_number") {
		w.t.Fatal(to)
	}
	op.nonce = q.Get("nonce")
	cookie, _, _ := strings.Cut(rec.Header().Get("Set-Cookie"), ";")
	rec = w.as("", headers{"Cookie": cookie}, 303, "GET", "/desk/callback?code=good&state="+q.Get("state"), "")
	if to := rec.Header().Get("Location"); to != "https://desk.example.mn/desk" {
		w.t.Fatal(to)
	}
	for _, c := range rec.Header().Values("Set-Cookie") {
		if strings.HasPrefix(c, "__Host-registration-desk=") {
			session, _, _ := strings.Cut(c, ";")
			return headers{"Cookie": session, headerPortal: "1"}
		}
	}
	w.t.Fatal("nobody is signed in")
	return nil
}

func TestStaffDecideUnderTheirOwnName(t *testing.T) {
	w := newWorld(t)
	w.as("", nil, 404, "GET", "/desk", "")
	w.as("", nil, 401, "GET", "/v1/work/tasks", "")
	t.Setenv(envDesk, "https://desk.example.mn/")
	t.Setenv(envDeskClaim, "staff_number")
	op := w.provider()
	if set := w.do(200, "GET", "/v1/settings", ""); set.str("deskRedirectUri") != "https://desk.example.mn/desk/callback" {
		t.Error(set)
	}
	w.as("", nil, 200, "GET", "/desk", "")
	w.publish(simple(human("desk", theEnd)))
	w.do(201, "POST", "/scim/v2/Groups", `{"displayName":"front-desk","members":[{"value":"`+
		w.do(201, "POST", "/scim/v2/Users", `{"userName":"1007","displayName":"Б. Болд","active":true}`).str("id")+`"}]}`)

	// Whoever is signed in there and was not provisioned gets nothing.
	stranger := w.atDesk(op, map[string]any{"staff_number": "2002", "name": "Зочин"})
	if me := w.read(w.as("", stranger, 200, "GET", "/desk/api/me", "")); me.get("staff") != false || me.str("userName") != "2002" || me.str("name") != "Зочин" {
		t.Error(me)
	}
	w.as("", stranger, 403, "GET", "/v1/work/tasks", "")
	w.as("", w.atDesk(op, map[string]any{}), 403, "GET", "/v1/work/tasks", "")

	officer := w.atDesk(op, map[string]any{"staff_number": "1007", "name": "Болд"})
	if me := w.read(w.as("", officer, 200, "GET", "/desk/api/me", "")); me.get("staff") != true || me.str("name") != "Б. Болд" {
		t.Error(me)
	}
	// The session of one door opens no other, under either name.
	value := strings.TrimPrefix(officer["Cookie"], "__Host-registration-desk=")
	w.as("", headers{"Cookie": "__Host-registration-session=" + value}, 401, "GET", "/portal/api/applications", "")
	portal := w.atPortal(op, map[string]any{})
	value = strings.TrimPrefix(portal["Cookie"], "__Host-registration-session=")
	w.as("", headers{"Cookie": "__Host-registration-desk=" + value}, 401, "GET", "/v1/work/tasks", "")
	// A cookie lets nobody into what is for keys.
	w.as("", officer, 401, "GET", "/v1/applications", "")

	// Somebody else's application is decided, and the log has who did it.
	send := func(who string) (application string) {
		id := w.person(who, 201, "POST", "/v1/my/applications", `{"service":"simple"}`).str("application", "id")
		w.person(who, 200, "POST", "/v1/my/applications/"+id+"/send", `{"confirmed":true}`)
		w.work()
		return id
	}
	send("citizen")
	list := w.read(w.as("", officer, 200, "GET", "/v1/work/tasks", ""))
	if list.len("tasks") != 1 {
		t.Fatal(list)
	}
	at := "/v1/work/tasks/" + list.str("tasks", 0, "id")
	w.as("", headers{"Cookie": officer["Cookie"]}, 403, "POST", at+"/claim", "") // as another site would send it
	w.as("", officer, 200, "POST", at+"/claim", "")
	if d := w.read(w.as("", officer, 200, "GET", at, "")); d.str("task", "operator") != "Б. Болд" || d.str("task", "assignee") != "1007" {
		t.Error(d)
	}
	w.as("", officer, 200, "POST", at+"/decision", `{"decision":"approved"}`)
	if n := w.count(`SELECT count(*) FROM log WHERE actor = 'desk' AND person = '1007' AND action <> 'looked at'`); n == 0 {
		t.Error("the log does not say who decided")
	}

	// Their own application is nobody's to decide but somebody else's.
	o := w.read(w.as("", portal, 201, "POST", "/portal/api/applications", `{"service":"simple"}`))
	w.as("", portal, 200, "POST", "/portal/api/applications/"+o.str("application", "id")+"/send", `{"confirmed":true}`)
	w.work()
	if list := w.read(w.as("", officer, 200, "GET", "/v1/work/tasks", "")); list.len("tasks") != 0 {
		t.Errorf("their own application is in their list: %v", list)
	}
	all := w.person("1007", 200, "GET", "/v1/work/tasks", "")
	if all.len("tasks") != 1 {
		t.Fatal(all)
	}
	w.as("", officer, 404, "GET", "/v1/work/tasks/"+all.str("tasks", 0, "id"), "")
	w.as("", officer, 404, "POST", "/v1/work/tasks/"+all.str("tasks", 0, "id")+"/claim", "")

	// Whoever is taken off the list is out at once, and signing out ends it.
	var out struct{ Goto string }
	if err := json.Unmarshal(w.as("", officer, 200, "POST", "/desk/api/signout", "").Body.Bytes(), &out); err != nil || !strings.Contains(out.Goto, url.QueryEscape("https://desk.example.mn/desk")) {
		t.Error(out, err)
	}
	w.as("", officer, 401, "GET", "/v1/work/tasks", "")
}
