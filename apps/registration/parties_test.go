package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

// sale is a service of two people: the buyer reads and agrees, pays and signs,
// and the seller signs last. What was reserved is let go when somebody refuses.
func sale(s *Service) {
	end := &Outcome{To: []string{theEnd}}
	turn := func(id, party, to string, o Role) *Role {
		o.ID, o.Name, o.Kind, o.Party, o.Hours = id, Text{"": id}, kindParty, party, 24
		o.Approved, o.Rejected = &Outcome{To: []string{to}}, &Outcome{To: []string{"release"}}
		return &o
	}
	simple(turn("offer", "buyer", "deal", Role{Elements: []*Element{{ID: "about", Type: typeInfo, Text: Text{"": "No. {number_of} of {applicant.name}"}}}}),
		turn("deal", "buyer", "confirm", Role{Sign: "contract", Template: "contract", Elements: []*Element{{ID: "address", Type: "text", Label: Text{"": "Address"}, Required: true}}}),
		turn("confirm", partyApplicant, "done", Role{Sign: "contract", Template: "contract", Elements: []*Element{{ID: "got_money", Type: typeCheck, Label: Text{"": "Paid"}, Required: true}}}),
		&Role{ID: "done", Name: Text{"": "Done"}, Kind: "bot", Action: "complete", Approved: end, Rejected: end},
		&Role{ID: "release", Name: Text{"": "Release"}, Kind: "bot", Action: "release", Approved: &Outcome{To: []string{theEnd}, Refused: true}})(s)
	s.Actions = []*Action{{ID: "complete", Name: Text{"": "Complete"}, Steps: []*Step{{Do: doCall, Connection: "registry", Method: "POST", Path: "/complete",
		Send: []Pair{{"buyer", "parties.buyer.number"}, {"seller", "applicant.number"}, {"contract", "application.signed.contract"}}}}},
		{ID: "release", Name: Text{"": "Release"}, Steps: []*Step{{Do: doCall, Connection: "registry", Method: "POST", Path: "/release", Send: []Pair{{"number", "application.number"}}}}}}
	s.Documents = []*Document{{ID: "contract", Name: Text{"": "Contract"}}, {ID: "paper", Name: Text{"": "Paper"}}}
	s.Templates = []*Template{{ID: "contract", Name: Text{"": "Contract"}, Items: []*Item{{Type: "text", Text: Text{"": "{applicant.name} {parties.buyer.name} {address}"}}}},
		{ID: "paper", Name: Text{"": "Paper"}, Items: []*Item{{Type: "text", Text: Text{"": "{certificate.number}"}}}}}
	s.Registrations[0].Results = []*Result{{Document: "paper", Template: "paper", Parties: []string{"buyer"}}}
	s.Registrations[0].Fees = []*Fee{{ID: "fee", Name: Text{"": "Fee"}, Currency: "MNT", Amount: 10, At: "deal"}}
}

type market struct {
	*world
	op            *signer
	seller, buyer headers
	id            string
	calls         []string
	phone         atomic.Value // what the phone says: waiting, signed or refused
	asked         atomic.Int32
}

func newMarket(t *testing.T) *market {
	m := &market{world: newWorld(t)}
	t.Setenv(envPersonClaim, "number")
	m.op = m.provider()
	set := m.do(200, "GET", "/v1/settings", "")
	all, _ := set.get("settings").(map[string]any)
	all["signature"] = map[string]any{"connection": "signature", "person": "signer.nothing."}
	m.do(400, "PUT", "/v1/settings", string(encode(all)))
	all["signature"] = map[string]any{"connection": "signature", "person": "signer.number"}
	m.do(200, "PUT", "/v1/settings", string(encode(all)))
	m.phone.Store("signed")
	m.neighbour("signature", func(_ int, r *http.Request, body string) (int, string) {
		switch {
		case r.Method == "POST":
			var in struct {
				IndividualID, Title string
				Document            []byte
			}
			if json.Unmarshal([]byte(body), &in) != nil || in.IndividualID == "" || !strings.HasPrefix(string(in.Document), "%PDF") {
				return 400, `{}`
			}
			m.asked.Add(1)
			// Each signature is added to what was there.
			signatures := strings.Count(string(in.Document), "%signed by") + 1
			m.calls = append(m.calls, fmt.Sprintf("sign %s %d", in.IndividualID, signatures))
			return 201, fmt.Sprintf(`{"id":"%s-%d","status":"waiting","verificationCode":"4321"}`, in.IndividualID, signatures)
		case strings.HasSuffix(r.URL.Path, "/file"):
			by, n, _ := strings.Cut(strings.Split(r.URL.Path, "/")[3], "-")
			return 200, pdf + strings.Repeat("%signed by "+by+"\xff\n", int(n[0]-'0'))
		}
		return 200, fmt.Sprintf(`{"status":%q,"verificationCode":"4321"}`, m.phone.Load())
	})
	m.neighbour("registry", func(_ int, r *http.Request, body string) (int, string) {
		m.calls = append(m.calls, r.URL.Path+" "+body)
		return 200, `{}`
	})
	m.publish(sale)
	m.seller = m.atPortal(m.op, map[string]any{"name": "Seller", "number": "1001"})
	m.id = m.read(m.as("", m.seller, 201, "POST", "/portal/api/applications", `{"service":"simple"}`)).str("application", "id")
	m.as("", m.seller, 200, "PATCH", "/portal/api/applications/"+m.id, `{"values":{"number_of":77}}`)
	m.as("", m.seller, 200, "POST", "/portal/api/applications/"+m.id+"/send", `{"confirmed":true}`)
	return m
}

// signedInAs is somebody else, whose subject is their own.
func (m *market) signedInAs(name, number string) headers {
	m.op.who = "sub-" + number
	defer func() { m.op.who = "" }()
	return m.atPortal(m.op, map[string]any{"name": name, "number": number})
}

func (m *market) at(who headers, status int, method, path, body string) object {
	m.t.Helper()
	return m.read(m.as("", who, status, method, "/portal/api/parts/"+m.id+path, body))
}

func (m *market) code() string {
	m.t.Helper()
	link := m.at(m.seller, 200, "GET", "", "").str("invitations", 0, "link")
	at, code, _ := strings.Cut(link, "/portal#/invitation/")
	if at != "https://register.example.mn" || len(code) < 40 {
		m.t.Fatal(link)
	}
	return code
}

func (m *market) signs() {
	m.t.Helper()
	for range 2 { // it is asked for, and looked at
		m.exec(`UPDATE signings SET next_at = now() WHERE next_at IS NOT NULL`)
		if err := m.g.signings(context.Background()); err != nil {
			m.t.Fatal(err)
		}
	}
}

const agreed = `{"confirmed":true}`

func (m *market) joined() {
	m.t.Helper()
	m.buyer = m.signedInAs("Buyer", "2002")
	m.as("", m.buyer, 200, "POST", "/portal/api/invitations/"+m.code(), "")
}

func (m *market) pays() {
	m.t.Helper()
	m.exec(`INSERT INTO payments (application_id, fees, currency, amount, method, state, created_by, paid_at) VALUES ($1, '[{"fee":"fee","registration":"only","amount":10}]', 'MNT', 10, 'online', 'paid', 'test', now())`, m.id)
}

func (m *market) applicationIs(state string) {
	m.t.Helper()
	if m.count(`SELECT count(*) FROM applications WHERE id = $1 AND state = $2`, m.id, state) != 1 {
		m.t.Fatalf("it is not %s; %s has it", state, m.open())
	}
}

func TestTwoPeopleMakeADeal(t *testing.T) {
	m := newMarket(t)
	code := m.code()
	if o := m.read(m.as("", m.seller, 200, "GET", "/portal/api/invitations/"+code, "")); o.get("own") != true {
		t.Error(o)
	}
	m.as("", m.seller, 409, "POST", "/portal/api/invitations/"+code, "") // nobody buys of themselves
	m.as("", nil, 401, "GET", "/portal/api/invitations/"+code, "")

	m.joined()
	third := m.signedInAs("Third", "3003")
	m.as("", third, 404, "GET", "/portal/api/invitations/"+code, "")
	m.as("", third, 404, "POST", "/portal/api/invitations/"+code, "")
	m.at(third, 404, "GET", "", "")
	m.as("", m.buyer, 200, "POST", "/portal/api/invitations/"+code, "") // the same link again
	m.as("", m.buyer, 404, "GET", "/portal/api/applications/"+m.id, "") // the application itself is not theirs

	o := m.at(m.buyer, 200, "GET", "", "")
	if o.str("turn", "texts", "about") != "No. 77 of Seller" || o.get("invitations") != nil {
		t.Fatal(o)
	}
	if o := m.at(m.seller, 200, "GET", "", ""); o.get("turn") != nil || o.len("invitations") != 0 {
		t.Fatal(o)
	}
	list := m.read(m.as("", m.buyer, 200, "GET", "/portal/api/applications", ""))
	if list.len("applications") != 1 || list.str("applications", 0, "part") != "buyer" || list.get("applications", 0, "turn") != true {
		t.Fatal(list)
	}
	m.at(m.seller, 409, "POST", "/agree", agreed)
	m.at(m.buyer, 400, "POST", "/agree", `{}`)
	m.at(m.buyer, 200, "POST", "/agree", agreed)

	// They fill in, pay and sign.
	if o := m.at(m.buyer, 200, "GET", "", ""); o.get("turn", "due", "amount") != 10.0 || o.get("turn", "sign") != true {
		t.Fatal(o)
	}
	if o := m.read(m.as("", m.seller, 200, "GET", "/portal/api/applications/"+m.id, "")); o.get("due", "amount") != 0.0 || o.len("state", "fees") != 0 {
		t.Fatal("the buyer's fee is not the seller's to pay")
	}
	if o := m.at(m.buyer, 422, "POST", "/agree", agreed); o.len("details") != 2 {
		t.Fatal(o)
	}
	m.at(m.buyer, 400, "PATCH", "", `{"values":{"number_of":1}}`)
	m.at(m.buyer, 200, "PATCH", "", `{"values":{"address":"Somewhere"}}`)
	m.pays()
	m.as("", m.buyer, 200, "GET", "/portal/api/parts/"+m.id+"/paper", "")
	m.at(m.buyer, 200, "POST", "/agree", agreed)
	m.at(m.buyer, 409, "POST", "/agree", agreed)
	m.at(m.buyer, 409, "PATCH", "", `{"values":{"address":"Elsewhere"}}`) // not under a paper that is being signed

	// They say no on the phone, and then yes.
	m.phone.Store("refused")
	m.signs()
	if o := m.at(m.buyer, 200, "GET", "", ""); o.str("turn", "signing", "state") != "refused" || m.open() != "deal" {
		t.Fatal(o)
	}
	m.phone.Store("waiting")
	m.at(m.buyer, 200, "POST", "/agree", agreed)
	m.signs()
	if o := m.at(m.buyer, 200, "GET", "", ""); o.str("turn", "signing", "code") != "4321" {
		t.Fatal(o)
	}
	m.phone.Store("signed")
	m.signs()
	if m.open() != "confirm" {
		t.Fatal(m.open())
	}
	m.at(m.seller, 200, "PATCH", "", `{"values":{"got_money":true}}`)
	m.at(m.seller, 200, "POST", "/agree", agreed)
	m.signs()
	m.work()
	m.applicationIs(stateApproved)

	// The seller signed what the buyer had signed, and the registry got that one.
	last := m.calls[len(m.calls)-1]
	if m.calls[len(m.calls)-2] != "sign 1001 2" || !strings.Contains(last, `"buyer":"2002"`) || !strings.Contains(last, `"seller":"1001"`) || strings.Contains(last, `"contract":null`) {
		t.Fatal(m.calls)
	}
	for _, who := range []headers{m.seller, m.buyer} {
		o := m.at(who, 200, "GET", "", "")
		if o.len("documents") != 2 || o.get("mayRefuse") != false {
			t.Fatal(o)
		}
		for i := range 2 {
			m.as("", who, 200, "GET", "/portal/api/parts/"+m.id+"/documents/"+o.str("documents", i, "id"), "")
		}
		m.at(third, 404, "GET", "/documents/"+o.str("documents", 0, "id"), "")
	}
	if o := m.read(m.as("", m.buyer, 200, "GET", "/portal/api/documents", "")); o.len("documents") != 2 || o.str("documents", 0, "part") != "buyer" {
		t.Fatal(o)
	}
	m.at(m.buyer, 409, "POST", "/refuse", `{}`)
	if n := m.count(`SELECT count(*) FROM log WHERE person LIKE '%001%' OR person LIKE '%002%' OR detail::text LIKE '%2002%'`); n != 0 {
		t.Error("the log has the parties' numbers")
	}
}

func TestADealThatIsRefusedLetsGo(t *testing.T) {
	for name, stop := range map[string]func(*market){
		"by the seller, before anybody came": func(m *market) { m.at(m.seller, 200, "POST", "/refuse", `{"note":"Changed my mind"}`) },
		"by the buyer":                       func(m *market) { m.joined(); m.at(m.buyer, 200, "POST", "/refuse", `{}`) },
		"by nobody in time": func(m *market) {
			m.exec(`UPDATE tasks SET due_at = now() - interval '1 second'`)
			if err := m.g.lateTurns(context.Background()); err != nil {
				m.t.Fatal(err)
			}
		},
		"by the seller, while the buyer signs": func(m *market) {
			m.joined()
			m.at(m.buyer, 200, "POST", "/agree", agreed)
			m.at(m.buyer, 200, "PATCH", "", `{"values":{"address":"Somewhere"}}`)
			m.pays()
			m.at(m.buyer, 200, "POST", "/agree", agreed)
			m.at(m.seller, 200, "POST", "/refuse", `{}`)
			m.signs()
			if m.asked.Load() != 0 {
				m.t.Error("the phone rings for nothing")
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			m := newMarket(t)
			stop(m)
			if m.open() != "release" {
				t.Fatal(m.open())
			}
			m.work()
			m.applicationIs(stateRejected)
			if !strings.HasPrefix(m.calls[len(m.calls)-1], "/release") || m.count(`SELECT count(*) FROM documents WHERE result`) != 0 {
				t.Fatal(m.calls)
			}
		})
	}
}

func TestATurnIsNobodysAtTheDesk(t *testing.T) {
	m := newMarket(t)
	m.people()
	if o := m.person("front@example.mn", 200, "GET", "/v1/work/tasks", ""); o.len("tasks") != 0 {
		t.Fatal(o)
	}
	m.person("front@example.mn", 404, "POST", "/v1/work/tasks/"+m.task("offer")+"/decision", `{"decision":"approved"}`)
	m.person("front@example.mn", 404, "GET", "/v1/work/tasks/"+m.task("offer"), "")
}

func TestAnOfficialDoesNotDecideWhatTheyArePartyTo(t *testing.T) {
	t.Setenv(envDesk, "https://desk.example.mn/")
	t.Setenv(envDeskClaim, "number")
	m := newMarket(t)
	m.publish(func(s *Service) {
		sale(s)
		s.Roles = append(s.Roles, human("desk", theEnd))
		s.Roles[0].Approved.To = []string{"desk"}
	})
	m.id = m.read(m.as("", m.seller, 201, "POST", "/portal/api/applications", `{"service":"simple"}`)).str("application", "id")
	m.as("", m.seller, 200, "PATCH", "/portal/api/applications/"+m.id, `{"values":{"number_of":78}}`)
	m.as("", m.seller, 200, "POST", "/portal/api/applications/"+m.id+"/send", `{"confirmed":true}`)
	m.joined()
	m.at(m.buyer, 200, "POST", "/agree", agreed)
	users := ""
	for _, n := range []string{"2002", "4004"} {
		users += `,{"value":"` + m.do(201, "POST", "/scim/v2/Users", `{"userName":"`+n+`","displayName":"`+n+`","active":true}`).str("id") + `"}`
	}
	m.do(201, "POST", "/scim/v2/Groups", `{"displayName":"front-desk","members":[`+users[1:]+`]}`)
	at := "/v1/work/tasks/" + m.task("desk")
	m.op.who = "at the desk" // where they have another subject
	m.as("", m.atDesk(m.op, map[string]any{"number": "2002", "name": "Buyer"}), 404, "POST", at+"/decision", `{"decision":"approved"}`)
	m.as("", m.atDesk(m.op, map[string]any{"number": "4004", "name": "Other"}), 200, "POST", at+"/decision", `{"decision":"approved"}`)
}

func TestWhatIsWrongWithATurn(t *testing.T) {
	for want, change := range map[string]func(*Service){
		"it does not say whose turn it is":  func(s *Service) { s.Roles[0].Party = "" },
		"a turn lasts from":                 func(s *Service) { s.Roles[0].Hours = 0 },
		"a party agrees or refuses":         func(s *Service) { s.Roles[0].Rejected = nil },
		"nothing of what officials do":      func(s *Service) { s.Roles[0].Groups = []string{"front-desk"} },
		"there is no template":              func(s *Service) { s.Roles[1].Template = "none" },
		"signs a document that the service": func(s *Service) { s.Roles[1].Sign = "none" },
		"which is no party's":               func(s *Service) { s.Registrations[0].Fees[0].At = "done" },
		"whom nobody invites":               func(s *Service) { s.Registrations[0].Results[0].Parties = []string{"witness"} },
		"a refusal is at the end":           func(s *Service) { s.Roles[4].Approved.To = []string{"done"} },
		"no buttons, actions":               func(s *Service) { s.Roles[1].Elements[0].Claim = "name" },
	} {
		s := &Service{}
		sale(s)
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

func TestALinkSurvivesTheSignIn(t *testing.T) {
	for to, kept := range map[string]bool{"invitation/abc_-1": true, "part/00000000-0000-4000-8000-000000000000": true, "invitation/": false, "//evil.example": false, "service/x": false} {
		if placeAt.MatchString(to) != kept {
			t.Error(to)
		}
	}
}
