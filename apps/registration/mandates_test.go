package main

import (
	"strings"
	"testing"
	"time"
)

func TestSomebodyAppliesForAnother(t *testing.T) {
	w := newWorld(t)
	w.people()
	w.publish(simple(human("desk", theEnd)))

	// Nobody applies for another without their word.
	w.person("b", 403, "POST", "/v1/my/applications", `{"service":"simple","for":"a"}`)
	w.person("a", 400, "POST", "/v1/my/mandates", `{"holder":"a"}`)
	w.person("a", 400, "POST", "/v1/my/mandates", `{"holder":"b","services":["none"]}`)
	w.person("a", 400, "POST", "/v1/my/mandates", `{"holder":"b","until":"`+time.Now().AddDate(4, 0, 0).Format(time.RFC3339)+`"}`)
	m := w.person("a", 201, "POST", "/v1/my/mandates", `{"holder":"b","name":"А. Анар","services":["simple"],"claims":{"birthdate":"1991-02-03"}}`)
	if m.str("kind") != kindRepresentative || m.get("given") != true || m.str("until") == "" {
		t.Fatal(m)
	}
	if mine := w.person("b", 200, "GET", "/v1/my/mandates", ""); mine.len("held") != 1 || mine.len("given") != 0 || mine.str("held", 0, "personName") != "А. Анар" {
		t.Fatal(mine)
	}
	if mine := w.person("a", 200, "GET", "/v1/my/mandates", ""); mine.len("held") != 0 || mine.str("given", 0, "holder") != "b" {
		t.Fatal(mine)
	}

	// It is the other's application, and says who filled it in.
	o := w.person("b", 201, "POST", "/v1/my/applications", `{"service":"simple","for":"a"}`)
	id := o.str("application", "id")
	if o.str("application", "by", "kind") != kindRepresentative {
		t.Fatal(o.get("application"))
	}
	if a, err := w.g.application(t.Context(), w.DB(), id, ""); err != nil || a.Claims["birthdate"] != "1991-02-03" || a.Claims["name"] != "А. Анар" {
		t.Fatal(a, err)
	}
	w.person("b", 200, "PATCH", "/v1/my/applications/"+id, `{"values":{"number_of":3}}`)
	w.person("c", 404, "GET", "/v1/my/applications/"+id, "")
	if list := w.person("b", 200, "GET", "/v1/my/applications", ""); list.len("applications") != 1 || list.str("applications", 0, "for") != "А. Анар" {
		t.Fatal(list)
	}
	if list := w.person("a", 200, "GET", "/v1/my/applications", ""); list.len("applications") != 1 || list.get("applications", 0, "for") != nil || list.str("applications", 0, "by", "kind") != kindRepresentative {
		t.Fatal(list)
	}
	w.person("b", 200, "POST", "/v1/my/applications/"+id+"/send", `{"confirmed":true}`)
	if d := w.person("front@example.mn", 200, "GET", "/v1/work/tasks/"+w.task("desk"), ""); d.str("by", "kind") != kindRepresentative || d.get("values", "number_of") != float64(3) {
		t.Fatal(d.get("by"), d.get("values"))
	}
	if n := w.count(`SELECT count(*) FROM log WHERE application_id = $1 AND action = 'begun' AND detail->>'mandate' = $2`, id, m.str("id")); n != 1 {
		t.Error("the log does not say by which mandate it was begun")
	}

	// For one service only, and only as long as the other wants it.
	w.publish(func(s *Service) { simple(human("desk", theEnd))(s); s.Key = "second" })
	w.person("b", 403, "POST", "/v1/my/applications", `{"service":"second","for":"a"}`)
	w.person("c", 404, "DELETE", "/v1/my/mandates/"+m.str("id"), "")
	w.person("a", 204, "DELETE", "/v1/my/mandates/"+m.str("id"), "")
	w.person("b", 404, "GET", "/v1/my/applications/"+id, "")
	if list := w.person("b", 200, "GET", "/v1/my/applications", ""); list.len("applications") != 0 {
		t.Fatal(list)
	}
	if w.state("a", id) != statePending {
		t.Error("it stays the applicant's own")
	}

	// One that is over counts for nothing.
	m = w.person("a", 201, "POST", "/v1/my/mandates", `{"holder":"b"}`)
	w.person("b", 200, "GET", "/v1/my/applications/"+id, "")
	w.exec(`UPDATE mandates SET until = now() - interval '1 minute' WHERE id = $1`, m.str("id"))
	w.person("b", 404, "GET", "/v1/my/applications/"+id, "")
	w.person("b", 403, "POST", "/v1/my/applications", `{"service":"simple","for":"a"}`)
}

func TestAParentAppliesForAChild(t *testing.T) {
	w := newWorld(t)
	w.people()
	op := w.provider()
	w.publish(func(s *Service) {
		simple(human("desk", theEnd))(s)
		s.Screens[0].Elements = append(s.Screens[0].Elements,
			&Element{ID: "called", Type: "text", Label: Text{"": "Name"}, Claim: "name", Required: true},
			&Element{ID: "born", Type: typeDate, Label: Text{"": "Born"}, Claim: "birthdate", Required: true})
	})

	// Those in charge note it from a register, and the two cannot end it.
	w.do(400, "POST", "/v1/mandates", `{"holder":"person-1","person":"child-1","kind":"parent"}`)
	m := w.do(201, "POST", "/v1/mandates", `{"holder":"person-1","person":"child-1","personName":"Б. Бямба","kind":"parent","basis":"Төрсний бүртгэл 2019/114"}`)
	w.do(400, "POST", "/v1/mandates", `{"holder":"person-1","person":"child-2","kind":"parent","basis":"x","claims":{"about":"`+strings.Repeat("x", 9000)+`"}}`)
	if all := w.do(200, "GET", "/v1/mandates?person=child-1", ""); all.len("mandates") != 1 || all.str("mandates", 0, "basis") == "" {
		t.Fatal(all)
	}
	in := w.atPortal(op, map[string]any{"name": "Б. Болд", "birthdate": "1985-03-02", "email": "bold@example.mn"})
	if mine := w.read(w.as("", in, 200, "GET", "/portal/api/mandates", "")); mine.str("held", 0, "personName") != "Б. Бямба" || mine.str("held", 0, "holderName") != "Б. Болд" {
		t.Fatal(mine)
	}
	w.as("", in, 409, "DELETE", "/portal/api/mandates/"+m.str("id"), "")

	// What the sign-in says is of the parent. Of the child it is what the mandate knows, and nobody
	// types the rest: whoever acts for one person would say it of anybody.
	o := w.read(w.as("", in, 201, "POST", "/portal/api/applications", `{"service":"simple","for":"child-1"}`))
	mine := "/portal/api/applications/" + o.str("application", "id")
	if o.str("state", "values", "called") != "Б. Бямба" || o.get("form", "screens", 0, "elements", 2, "fixed") != true || o.get("form", "screens", 0, "elements", 3, "fixed") != true ||
		o.str("state", "faults", 0, "code") != "NOT_KNOWN" {
		t.Fatalf("%v %v", o.get("state"), o.get("form", "screens", 0, "elements"))
	}
	w.as("", in, 400, "PATCH", mine, `{"values":{"called":"Somebody"}}`)
	w.as("", in, 400, "PATCH", mine, `{"values":{"born":"2019-06-01"}}`)
	w.as("", in, 422, "POST", mine+"/send", `{"confirmed":true}`)
	w.as("", in, 204, "DELETE", mine, "")

	// The register says more, and the parent does not get to read it from the mandate.
	w.do(204, "DELETE", "/v1/mandates/"+m.str("id"), "")
	m = w.do(201, "POST", "/v1/mandates", `{"holder":"person-1","person":"child-1","personName":"Б. Бямба","kind":"parent","basis":"Төрсний бүртгэл 2019/114","claims":{"birthdate":"2019-06-01","sub":"x","nonce":"y"}}`)
	if all := w.do(200, "GET", "/v1/mandates?holder=person-1", ""); all.str("mandates", 0, "claims", "birthdate") != "2019-06-01" || all.get("mandates", 0, "claims", "sub") != nil {
		t.Fatal(all)
	}
	if held := w.read(w.as("", in, 200, "GET", "/portal/api/mandates", "")); held.get("held", 0, "claims") != nil || held.str("held", 0, "holderName") != "Б. Болд" {
		t.Fatal(held)
	}
	if all := w.do(200, "GET", "/v1/mandates?holder=person-1", ""); all.str("mandates", 0, "claims", "birthdate") != "2019-06-01" || all.str("mandates", 0, "holderName") != "Б. Болд" {
		t.Fatal("the name of who holds it took away what is known of the other: ", all)
	}
	o = w.read(w.as("", in, 201, "POST", "/portal/api/applications", `{"service":"simple","for":"child-1"}`))
	mine = "/portal/api/applications/" + o.str("application", "id")
	if o.str("state", "values", "born") != "2019-06-01" || o.get("state", "ready") != true {
		t.Fatalf("%v", o.get("state"))
	}
	w.as("", in, 400, "PATCH", mine, `{"values":{"born":"2001-01-01"}}`)
	w.as("", in, 200, "POST", mine+"/send", `{"confirmed":true}`)
	d := w.person("front@example.mn", 200, "GET", "/v1/work/tasks/"+w.task("desk"), "")
	if d.str("applicant") != "Б. Бямба" || d.str("by", "name") != "Б. Болд" || d.str("by", "basis") != "Төрсний бүртгэл 2019/114" || d.str("values", "born") != "2019-06-01" {
		t.Fatal(d.get("applicant"), d.get("by"), d.get("values"))
	}

	// The answer goes to the parent, and their own application is still their own.
	var a *application
	a, err := w.g.application(t.Context(), w.DB(), o.str("application", "id"), "")
	if err != nil || a.contact("email") != "bold@example.mn" || a.Applicant != "child-1" {
		t.Fatal(a, err)
	}
	own := w.read(w.as("", in, 201, "POST", "/portal/api/applications", `{"service":"simple"}`))
	if own.get("application", "by") != nil || own.str("state", "values", "born") != "1985-03-02" || own.get("form", "screens", 0, "elements", 3, "fixed") != true {
		t.Fatal(own.get("state", "values"))
	}

	// A parent who is an official does not decide what they applied for.
	t.Setenv(envDesk, "https://desk.example.mn/")
	t.Setenv(envDeskClaim, "staff_number")
	w.do(200, "PATCH", "/scim/v2/Groups/"+w.do(200, "GET", `/scim/v2/Groups?filter=displayName%20eq%20%22front-desk%22`, "").str("Resources", 0, "id"),
		`{"schemas":["urn:ietf:params:scim:api:messages:2.0:PatchOp"],"Operations":[{"op":"add","path":"members","value":[{"value":"`+
			w.do(201, "POST", "/scim/v2/Users", `{"userName":"1007","displayName":"Б. Болд","active":true}`).str("id")+`"}]}]}`)
	officer := w.atDesk(op, map[string]any{"staff_number": "1007", "name": "Болд"})
	if list := w.read(w.as("", officer, 200, "GET", "/v1/work/tasks", "")); list.len("tasks") != 0 {
		t.Errorf("what they applied for is in their list: %v", list)
	}
	w.as("", officer, 404, "GET", "/v1/work/tasks/"+w.task("desk"), "")

	w.do(204, "DELETE", "/v1/mandates/"+m.str("id"), "")
	w.as("", in, 404, "GET", mine, "")

	// A power of attorney carries what the giver's own sign-in said of them.
	w.as("", in, 400, "POST", "/portal/api/mandates", `{"holder":"person-2","claims":{"birthdate":"1900-01-01"}}`)
	if given := w.read(w.as("", in, 201, "POST", "/portal/api/mandates", `{"holder":"person-2"}`)); given.get("claims") != nil {
		t.Fatal(given)
	}
	if all := w.do(200, "GET", "/v1/mandates?holder=person-2", ""); all.str("mandates", 0, "claims", "birthdate") != "1985-03-02" || all.str("mandates", 0, "personName") != "Б. Болд" ||
		all.get("mandates", 0, "claims", "sub") != nil {
		t.Fatal(all)
	}
}
