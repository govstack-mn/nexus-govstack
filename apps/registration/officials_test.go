package main

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// attested is a service where an expert signs that everything is right, a bot
// asks whether they may, and an officer decides.
func attested(s *Service) {
	expert, officer := human("expert", "entitled"), human("officer", theEnd)
	expert.Sign, expert.Template = "report", "report"
	expert.Elements = []*Element{{ID: "fine", Type: typeCheck, Label: Text{"": "Fine"}, Required: true}}
	officer.Apart = []string{"expert"}
	officer.SentBack = &Outcome{To: []string{"expert"}}
	simple(expert,
		&Role{ID: "entitled", Name: Text{"": "Entitled"}, Kind: "bot", Action: "ask", Approved: &Outcome{To: []string{"officer"}}, Rejected: &Outcome{To: []string{"expert"}}},
		officer)(s)
	s.Actions = []*Action{{ID: "ask", Name: Text{"": "Ask"}, Steps: []*Step{{Do: doCall, Connection: "registry", Method: "POST", Path: "/entitled",
		Send: []Pair{{"who", "officials.expert.id"}, {"name", "officials.expert.name"}, {"paper", "application.signed.report"}}, OK: "answer.may"}}}}
	s.Documents = []*Document{{ID: "report", Name: Text{"": "Report"}}}
	s.Templates = []*Template{{ID: "report", Name: Text{"": "Report"}, Items: []*Item{{Type: "text", Text: Text{"": "{officials.expert.name}: {number_of}"}}}}}
}

func TestAnExpertSignsAndAnotherDecides(t *testing.T) {
	t.Setenv(envDesk, "https://desk.example.mn/")
	t.Setenv(envDeskClaim, "number")
	m := newMarket(t)
	may := "false"
	m.neighbour("registry", func(_ int, r *http.Request, body string) (int, string) {
		m.calls = append(m.calls, r.URL.Path+" "+body)
		return 200, `{"may":` + may + `}`
	})
	m.publish(attested)
	users := ""
	for _, n := range []string{"2002", "4004", "5005"} {
		users += `,{"value":"` + m.do(201, "POST", "/scim/v2/Users", `{"userName":"`+n+`","displayName":"Expert `+n+`","active":true}`).str("id") + `"}`
	}
	m.do(201, "POST", "/scim/v2/Groups", `{"displayName":"front-desk","members":[`+users[1:]+`]}`)
	m.id = m.read(m.as("", m.seller, 201, "POST", "/portal/api/applications", `{"service":"simple"}`)).str("application", "id")
	m.as("", m.seller, 200, "POST", "/portal/api/applications/"+m.id+"/send", `{"confirmed":true}`)
	m.op.who = "the first"
	first := m.atDesk(m.op, map[string]any{"number": "2002", "name": "First"})
	m.op.who = "the second"
	second := m.atDesk(m.op, map[string]any{"number": "4004", "name": "Second"})
	m.op.who = "the third"
	third := m.atDesk(m.op, map[string]any{"number": "5005", "name": "Third"})
	at := func(role string) string { return "/v1/work/tasks/" + m.task(role) }
	with := func(role string) {
		t.Helper()
		if m.count(`SELECT count(*) FROM tasks WHERE application_id = $1 AND state = 'open' AND role = $2`, m.id, role) != 1 {
			t.Fatalf("%s does not have it: %s", role, m.open())
		}
	}
	yes := `{"decision":"approved","note":"Looked at it","values":{"fine":true}}`

	// Nothing is signed before it is complete, and whoever has no phone signs nothing.
	m.as("", first, 422, "POST", at("expert")+"/decision", `{"decision":"approved"}`)
	m.do(409, "POST", "/tasks/"+m.task("expert")+"/complete", `{"data":{"fine":true}}`)
	if rec := m.as("", first, 200, "GET", at("expert")+"/paper", ""); !strings.HasPrefix(rec.Body.String(), "%PDF") {
		t.Fatal(rec.Body)
	}

	// While the phone is asked the task is open, and nobody changes it.
	m.phone.Store("refused")
	if d := m.read(m.as("", first, 200, "POST", at("expert")+"/decision", yes)); d.str("task", "state") != "open" || d.str("signing", "state") != "asking" || d.get("sign") != true {
		t.Fatal(d)
	}
	m.as("", first, 409, "POST", at("expert")+"/decision", yes)
	m.as("", first, 409, "PATCH", at("expert"), `{"values":{"fine":false}}`)
	m.as("", second, 409, "POST", at("expert")+"/release", "")
	m.signs()
	if d := m.read(m.as("", first, 200, "GET", at("expert"), "")); d.str("signing", "state") != "refused" {
		t.Fatal(d)
	}
	with("expert")

	// They sign, and the register says that they may not: it comes back, and what
	// they signed is not what the next one signs.
	m.phone.Store("signed")
	m.as("", first, 200, "POST", at("expert")+"/decision", yes)
	m.signs()
	with("entitled")
	m.work()
	if last := m.calls[len(m.calls)-1]; !strings.Contains(last, `"who":"2002"`) || !strings.Contains(last, `"name":"Expert 2002"`) || strings.Contains(last, `"paper":null`) {
		t.Fatal(last)
	}
	with("expert")
	may = "true"
	m.as("", second, 200, "POST", at("expert")+"/decision", yes)
	m.signs()
	if last := m.calls[len(m.calls)-1]; last != "sign 4004 1" {
		t.Fatal(last)
	}
	m.work()

	// Whoever attested does not decide, also when it did not count. Another does.
	m.as("", first, 409, "POST", at("officer")+"/decision", `{"decision":"approved"}`)
	m.as("", second, 409, "POST", at("officer")+"/decision", `{"decision":"approved"}`)
	if d := m.read(m.as("", third, 200, "GET", at("officer"), "")); d.len("documents") != 1 {
		t.Fatal(d)
	}
	m.as("", third, 200, "POST", at("officer")+"/decision", `{"decision":"approved"}`)
	m.applicationIs(stateApproved)
	if n := m.count(`SELECT count(*) FROM log WHERE application_id = $1 AND actor = 'desk' AND person = '4004' AND action = 'role approved'`, m.id); n != 1 {
		t.Error("the log does not say who signed")
	}
}

func TestWhatIsWrongWithWhatAnOfficialSigns(t *testing.T) {
	for want, change := range map[string]func(*Service){
		"there is no template":           func(s *Service) { s.Roles[0].Template = "" },
		"signs a document that":          func(s *Service) { s.Roles[0].Sign = "none" },
		"it signs what it approves":      func(s *Service) { s.Roles[0].Approved = nil },
		"is no other role of people":     func(s *Service) { s.Roles[2].Apart = []string{"entitled"} },
		"kept apart from officer, which": func(s *Service) { s.Roles[2].Apart = []string{"officer"} },
	} {
		s := &Service{}
		attested(s)
		s.tidyUp()
		if all := s.check(); len(all) > 0 {
			t.Fatal(all)
		}
		change(s)
		if text := fmt.Sprint(s.check()); !strings.Contains(text, want) {
			t.Errorf("want %q in %s", want, text)
		}
	}
}
