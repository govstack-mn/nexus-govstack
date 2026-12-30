package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blocktest"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/catalog"
	"github.com/jackc/pgx/v5"
)

// The manifest is what a platform's catalogue takes in.
func TestTheManifestIsValid(t *testing.T) {
	raw, err := os.ReadFile("manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	var m catalog.Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if err := catalog.ValidateManifest(m, "1.0.0"); err != nil {
		t.Fatal(err)
	}
	if m.ID != options().ID {
		t.Errorf("the manifest is of %s and the block is %s", m.ID, options().ID)
	}
}

type fixture struct {
	blocktest.Block
	*block
	t   *testing.T
	key string
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	t.Setenv("INTEGRATION_ALLOW_PRIVATE_TARGETS", "1") // what the tests call is on this machine
	zone, err := time.LoadLocation("Asia/Ulaanbaatar")
	if err != nil {
		t.Fatal(err)
	}
	c := config{address: "http://127.0.0.1", zone: zone, name: "Цаг захиалга", issuer: "http://sso.test", clientID: "tsag", clientSecret: "s"}
	var g *block
	b := blocktest.New(t, options(), func(b *blocksdk.Block) { g = setup(b, c) })
	_, key := b.Key(permManage, "webhooks")
	return fixture{b, g, t, key}
}

func TestTheDocumentDescribesTheRoutes(t *testing.T) {
	if err := newFixture(t).Block.CheckOpenAPI(); err != nil {
		t.Error(err)
	}
}

// gov is a request of GovStack's API.
func (f fixture) gov(status int, key, method, path string, qry any, params ...string) string {
	f.t.Helper()
	q := url.Values{"requestor_id": {"admin1"}, "request_token": {"Organizer"}}
	if qry != nil {
		q.Set("qry", string(encode(qry)))
	}
	for i := 0; i < len(params); i += 2 {
		q.Set(params[i], params[i+1])
	}
	return strings.TrimSpace(f.Do(status, method, path+"?"+q.Encode(), key, "").Body.String())
}

type m = map[string]any

func (f fixture) make(what string, details m) string {
	f.t.Helper()
	said := f.gov(200, f.key, "POST", "/"+what+"/new", m{"details": details})
	var text string
	if err := json.Unmarshal([]byte(said), &text); err != nil {
		f.t.Fatal(said)
	}
	return strings.TrimSuffix(text[strings.LastIndex(text, ":")+1:], "]")
}

func (f fixture) list(what string, filter m) []struct {
	Details m
	ID      string
} {
	f.t.Helper()
	var all []m
	if err := json.Unmarshal([]byte(f.gov(200, f.key, "GET", "/"+what+"/list_details", m{what + "_filter": filter})), &all); err != nil {
		f.t.Fatal(err)
	}
	out := make([]struct {
		Details m
		ID      string
	}, len(all))
	for i, a := range all {
		out[i].ID, out[i].Details = a[what+"_id"].(string), a["details"].(m)
	}
	return out
}

func (f fixture) count(sql string, args ...any) (n int) {
	f.t.Helper()
	if err := f.DB().QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

func (f fixture) sql(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.DB().Exec(context.Background(), sql, args...); err != nil {
		f.t.Fatal(err)
	}
}

func (f fixture) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

// DB and Every are at both: the block's own is meant.
func (f fixture) DB() interface {
	QueryRow(context.Context, string, ...any) pgx.Row
	Exec(context.Context, string, ...any) (tag, error)
} {
	return f.block.DB()
}

// weekday is the next Monday or later at an hour, always at least two days away.
func weekday(day, hour, minute int) time.Time {
	zone, _ := time.LoadLocation("Asia/Ulaanbaatar")
	at := midnight(time.Now().In(zone)).AddDate(0, 0, 2)
	for dayOf(at) != 1 {
		at = at.AddDate(0, 0, 1)
	}
	at = at.AddDate(0, 0, day-1)
	return time.Date(at.Year(), at.Month(), at.Day(), hour, minute, 0, 0, zone)
}

func text(t time.Time) string { return t.Format("2006-01-02T15:04:05") }

var weekHours = []m{{"day_of_week": "Monday", "start_time": "09:00:00", "end_time": "12:00:00"}, {"day_of_week": "monday", "start_time": "13:00:00", "end_time": "17:00:00"}, {"day_of_week": "tuesday", "start_time": "09:00:00", "end_time": "17:00:00"}}

// clinic is an entity with an organizer, a doctor and a patient.
func (f fixture) clinic() (entity, doctor, patient string) {
	f.t.Helper()
	entity = f.make("entity", m{"name": "Жишээ эмнэлэг", "category": "hospital", "phone": "+976 7000 0000", "email": "info@example.mn"})
	boss := f.make("resource", m{"name": "Зохион байгуулагч", "category": "staff", "email": "boss@example.mn"})
	always := []m{}
	for _, d := range days {
		always = append(always, m{"day_of_week": d, "start_time": "00:00", "end_time": "24:00"})
	}
	f.make("affiliation", m{"resource_id": boss, "entity_id": entity, "resource_category": "organizer", "work_days_hours": always})
	doctor = f.make("resource", m{"name": "Эмч", "category": "doctor", "email": "doctor@example.mn"})
	f.make("affiliation", m{"resource_id": doctor, "entity_id": entity, "resource_category": "physician", "work_days_hours": weekHours})
	patient = f.make("subscriber", m{"name": "Өвчтөн", "category": "patient", "phone": "99112233", "email": "patient@example.mn"})
	return entity, doctor, patient
}

func (f fixture) visit(entity, name string, from time.Time, minutes int, more m) string {
	f.t.Helper()
	d := m{"name": name, "category": "consultation", "host_entity_id": entity, "slots": []m{{"from": text(from), "to": text(from.Add(time.Duration(minutes) * time.Minute))}}}
	for k, v := range more {
		d[k] = v
	}
	return f.make("event", d)
}

func TestAnEventFromBeginningToEnd(t *testing.T) {
	f := newFixture(t)
	entity, doctor, patient := f.clinic()
	at := weekday(1, 9, 0)
	visit := f.visit(entity, "Үзлэг", at, 30, m{"subscriber_limit": "1", "venue": m{"city": "Улаанбаатар"}})

	join := func(status int, kind, who string, events ...string) string {
		t.Helper()
		return f.gov(status, f.key, "POST", "/appointment/new", m{"appointment_details": m{"exclusive": true, "event_ids": events, "participant_type": kind, "participant_id": who, "participant_entity_id": entity}})
	}
	join(200, "resource", doctor, visit)
	join(200, "subscriber", patient, visit)
	if said := join(409, "subscriber", patient, visit); !strings.Contains(said, "DUPLICATE") {
		t.Error(said)
	}
	second := f.make("subscriber", m{"name": "Хоёр дахь", "category": "patient", "email": "second@example.mn"})
	if said := join(409, "subscriber", second, visit); !strings.Contains(said, "FULL") {
		t.Error(said)
	}

	// The same name at the same time at the same entity is one event too many.
	same := m{"details": m{"name": "үзлэг", "category": "consultation", "host_entity_id": entity, "slots": []m{{"from": text(at.Add(15 * time.Minute)), "to": text(at.Add(time.Hour))}}}}
	if said := f.gov(409, f.key, "POST", "/event/new", same); !strings.Contains(said, "OVERLAP") {
		t.Error(said)
	}
	// Neither the doctor nor the patient is at two places.
	other := f.visit(entity, "Бусад", at.Add(15*time.Minute), 30, nil)
	for kind, who := range map[string]string{"resource": doctor, "subscriber": patient} {
		if said := join(409, kind, who, other); !strings.Contains(said, "BUSY") {
			t.Error(said)
		}
	}
	// The doctor eats at noon, and is not there on Sunday.
	for i, when := range []time.Time{weekday(1, 11, 45), weekday(7, 10, 0)} {
		if said := join(409, "resource", doctor, f.visit(entity, fmt.Sprint("Гадуур ", i), when, 30, nil)); !strings.Contains(said, "OUTSIDE_HOURS") {
			t.Error(said)
		}
	}

	found := f.list("event", m{"resource_id": doctor, "from": text(at.Add(-time.Hour)), "to": text(at.Add(time.Hour))})
	if len(found) != 1 || found[0].ID != visit || found[0].Details["status"] != "pending" || found[0].Details["subscriber_limit"] != "1" || found[0].Details["from"] != at.Format(time.RFC3339) {
		t.Errorf("found %v", found)
	}
	if open := f.list("event", m{"open": true, "category": "consultation"}); len(open) != 3 {
		t.Errorf("%d events are open", len(open))
	}
	var some []m
	f.must(json.Unmarshal([]byte(f.gov(200, f.key, "GET", "/event/list_details", m{"event_filter": m{"event_id": visit}, "event_details_required": m{"name": true, "terms": false}})), &some))
	if d := some[0]["details"].(m); len(d) != 1 || d["name"] != "Үзлэг" {
		t.Errorf("only the name was asked for: %v", d)
	}

	// Free is what is left of the hours.
	var free []struct {
		Slots []string `json:"free_slots"`
	}
	f.must(json.Unmarshal([]byte(f.gov(200, f.key, "GET", "/resource/availability", m{"free_resource_filter": m{"category": "doctor", "Entity_id": entity, "from": text(midnight(at)), "to": text(midnight(at).AddDate(0, 0, 1))}})), &free))
	if len(free) != 1 || len(free[0].Slots) != 2 || !strings.HasPrefix(free[0].Slots[0], at.Add(30*time.Minute).Format(time.RFC3339)+"to") {
		t.Errorf("free %v", free)
	}

	// An event that moves takes everybody along, where they can.
	if said := f.gov(409, f.key, "PUT", "/event/modifications", m{"details": m{"from": text(weekday(3, 9, 0)), "to": text(weekday(3, 9, 30))}}, "event_id", visit); !strings.Contains(said, "OUTSIDE_HOURS") {
		t.Error(said)
	}
	f.gov(200, f.key, "PUT", "/event/modifications", m{"details": m{"from": text(weekday(2, 9, 0)), "to": text(weekday(2, 9, 30))}}, "event_id", visit)
	if n := f.count(`SELECT count(*) FROM alerts WHERE kind = 'moved'`); n != 2 {
		t.Errorf("%d were told that it moved", n)
	}

	// Deleting it ends the appointments, and the organizer and both hear of it.
	f.gov(200, f.key, "DELETE", "/event", nil, "event_id", visit)
	if a := f.list("appointment", m{"event_id": visit, "status": "cancelled"}); len(a) != 2 {
		t.Errorf("%d appointments were cancelled", len(a))
	}
	if n := f.count(`SELECT count(*) FROM alerts WHERE kind IN ('cancelled', 'event-cancelled') AND event_id = $1`, visit); n != 3 {
		t.Errorf("%d were told", n)
	}
	f.gov(409, f.key, "PUT", "/event/modifications", m{"details": m{"name": "Шинэ"}}, "event_id", visit)
}

func TestWhatIsOverIsNotChanged(t *testing.T) {
	f := newFixture(t)
	entity, doctor, _ := f.clinic()
	visit := f.visit(entity, "Үзлэг", weekday(1, 9, 0), 30, nil)
	f.gov(200, f.key, "POST", "/appointment/new", m{"details": m{"event_ids": []string{visit}, "participant_type": "resource", "participant_id": doctor}})
	a := f.list("appointment", m{"event_id": visit})[0].ID
	f.sql(`UPDATE events SET starts_at = now() - interval '2 days', ends_at = now() - interval '47 hours' WHERE id = $1`, visit)
	f.gov(409, f.key, "PUT", "/event/modifications", m{"details": m{"name": "Шинэ"}}, "event_id", visit)
	f.gov(409, f.key, "DELETE", "/event", nil, "event_id", visit)
	f.gov(409, f.key, "DELETE", "/appointment", nil, "appointment_id", a)
	f.gov(409, f.key, "PUT", "/appointment/modifications", m{"details": m{"status_id": "attended"}}, "appointment_id", a)
	if said := f.gov(400, f.key, "POST", "/event/new", m{"details": m{"name": "Өнгөрсөн", "category": "x", "host_entity_id": entity, "slots": []m{{"from": "2020-01-01T09:00:00", "to": "2020-01-01T10:00:00"}}}}); !strings.Contains(said, "over") {
		t.Error(said)
	}
}

func TestEntitiesAndWhoWorksForThem(t *testing.T) {
	f := newFixture(t)
	entity, doctor, patient := f.clinic()
	if said := f.gov(409, f.key, "POST", "/entity/new", m{"details": m{"name": "жишээ эмнэлэг", "category": "hospital"}}); !strings.Contains(said, entity) {
		t.Errorf("the entity that is there is not named: %s", said)
	}
	if said := f.gov(409, f.key, "POST", "/subscriber/new", m{"subscriber_details": m{"name": "Өвчтөн", "category": "patient", "phone": "+976 9911-2233", "email": "patient@example.mn"}}); !strings.Contains(said, patient) {
		t.Errorf("the subscriber who is there is not named: %s", said)
	}
	if found := f.list("subscriber", m{"phone": "9911 2233"}); len(found) != 1 || found[0].Details["name"] != "Өвчтөн" || found[0].Details["alert_preference"] != "email" {
		t.Errorf("found %v", found)
	}
	if n := f.count(`SELECT count(*) FROM alerts WHERE kind = 'registered' AND participant_id = $1`, patient); n != 1 {
		t.Error("the subscriber was not told the id")
	}
	// Contacts are not readable in the database.
	if n := f.count(`SELECT count(*) FROM participants WHERE contact::text LIKE '%' || encode('example.mn', 'hex') || '%'`); n != 0 {
		t.Error("a contact is in the clear")
	}

	branch := f.make("entity", m{"name": "Салбар", "category": "hospital"})
	if said := f.gov(409, f.key, "POST", "/event/new", m{"details": m{"name": "Үзлэг", "category": "x", "host_entity_id": branch, "slots": []m{{"from": text(weekday(1, 9, 0)), "to": text(weekday(1, 10, 0))}}}}); !strings.Contains(said, "NO_ORGANIZER") {
		t.Error(said)
	}
	hours := func(day, from, to string) m {
		return m{"details": m{"resource_id": doctor, "entity_id": branch, "resource_category": "physician", "work_days_hours": []m{{"day_of_week": day, "start_time": from, "end_time": to}}}}
	}
	if said := f.gov(409, f.key, "POST", "/affiliation/new", hours("monday", "16:00:00", "19:00:00")); !strings.Contains(said, "HOURS") {
		t.Error(said)
	}
	f.gov(200, f.key, "POST", "/affiliation/new", hours("wednesday", "09:00:00", "12:00:00"))
	if both := f.list("affiliation", m{"resource_id": doctor}); len(both) != 2 {
		t.Errorf("the doctor works at %d entities", len(both))
	}

	// Another client reaches none of it; one with scheduler.all reaches all.
	_, stranger := f.Key(permManage)
	_, auditor := f.Key(permAll)
	f.gov(404, stranger, "DELETE", "/entity", nil, "entity_id", entity)
	if said := f.gov(200, stranger, "GET", "/entity/list_details", nil); said != "[]" {
		t.Error(said)
	}
	if said := f.gov(200, auditor, "GET", "/entity/list_details", nil); !strings.Contains(said, entity) {
		t.Error(said)
	}
	f.Do(401, "GET", "/entity/list_details?requestor_id=x", "", "")
	f.Do(400, "GET", "/entity/list_details", f.key, "")

	// Whoever is deleted has nothing ahead, and leaves no contact behind.
	visit := f.visit(entity, "Үзлэг", weekday(1, 9, 0), 30, nil)
	for kind, who := range map[string]string{"resource": doctor, "subscriber": patient} {
		f.gov(200, f.key, "POST", "/appointment/new", m{"details": m{"event_ids": []string{visit}, "participant_type": kind, "participant_id": who}})
		f.gov(200, f.key, "DELETE", "/"+kind, nil, kind+"_id", who)
	}
	if a := f.list("appointment", m{"event_id": visit, "status": "cancelled"}); len(a) != 2 {
		t.Errorf("%d appointments were cancelled", len(a))
	}
	if left := f.list("affiliation", m{"resource_id": doctor}); len(left) != 0 {
		t.Error("the doctor still works somewhere")
	}
	if n := f.count(`SELECT count(*) FROM alerts WHERE kind = 'resource-removed'`); n != 1 { // the branch has no organizer
		t.Errorf("%d organizers were told", n)
	}
	if n := f.count(`SELECT count(*) FROM participants WHERE deleted_at IS NOT NULL AND name_print IS NULL AND email_print IS NULL`); n != 2 {
		t.Error("something is left of who was deleted")
	}
	f.gov(200, f.key, "DELETE", "/entity", nil, "entity_id", entity)
	if left := f.list("event", m{"host_entity_id": entity, "open": true}); len(left) != 0 {
		t.Error("the entity still has events")
	}
}

// messaging takes the place of the Messaging block.
type messaging struct {
	mu     sync.Mutex
	status int
	got    []m
}

func (s *messaging) letters() []m { s.mu.Lock(); defer s.mu.Unlock(); return append([]m{}, s.got...) }

func (f fixture) messaging() *messaging {
	s := &messaging{status: 201}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		var in m
		_ = json.NewDecoder(r.Body).Decode(&in)
		if s.status < 300 {
			s.got = append(s.got, in)
		}
		w.WriteHeader(s.status)
	}))
	f.t.Cleanup(server.Close)
	_, all := f.Key(permAll)
	f.Do(200, "PUT", "/v1/connections/messaging", all, `{"description":"Messaging","url":"`+server.URL+`","headers":{"Authorization":"Bearer x"}}`)
	return s
}

func body(letter m) string { return letter["content"].(m)["body"].(string) }

func TestAnAlertGoesOutOnceAndComesBack(t *testing.T) {
	f := newFixture(t)
	post := f.messaging()
	ctx := context.Background()
	entity, doctor, patient := f.clinic()
	visit := f.visit(entity, "Үзлэг", weekday(1, 9, 0), 30, nil)
	for kind, who := range map[string]string{"resource": doctor, "subscriber": patient} {
		f.gov(200, f.key, "POST", "/appointment/new", m{"details": m{"event_ids": []string{visit}, "participant_type": kind, "participant_id": who}})
	}
	f.must(f.deliver(ctx))
	before := len(post.letters())

	words := f.make("message", m{"entity_id": entity, "category": "Сануулга", "message_body": "Маргааш үзлэгтэй."})
	schedule := func(target string) string {
		return f.make("alert_schedule", m{"event_id": visit, "target_category": target, "message_id": words, "alert_datetime": text(time.Now().In(f.zone).Add(time.Hour))})
	}
	first := schedule("subscriber")
	f.gov(400, f.key, "POST", "/alert_schedule/new", m{"details": m{"event_id": visit, "target_category": "subscriber", "message_id": words, "alert_datetime": "2020-01-01T00:00:00"}})
	f.must(f.fire(ctx))
	f.must(f.deliver(ctx))
	if n := len(post.letters()); n != before {
		t.Fatalf("%d letters went out before the time", n-before)
	}
	f.sql(`UPDATE alert_schedules SET at = now() WHERE id = $1`, first)
	for range 2 {
		f.must(f.fire(ctx))
		f.must(f.deliver(ctx))
	}
	got := post.letters()[before:]
	if len(got) != 1 {
		t.Fatalf("%d letters went out", len(got))
	}
	for _, has := range []string{"Маргааш үзлэгтэй.", "Жишээ эмнэлэг", "Үзлэг", "09:00–09:30", "+976 7000 0000"} {
		if !strings.Contains(body(got[0]), has) {
			t.Errorf("the letter does not have %q:\n%s", has, body(got[0]))
		}
	}
	if said := f.gov(409, f.key, "PUT", "/alert_schedule/modifications", m{"details": m{"target_category": "both"}}, "alert_schedule_id", first); !strings.Contains(said, "SENT") {
		t.Error(said)
	}

	// The token of the letter says that it was read; the ids have to be its own.
	_, token, _ := strings.Cut(body(got[0]), "#/read/")
	token, _, _ = strings.Cut(token, "\n")
	request := func(status int, event string) {
		t.Helper()
		r := httptest.NewRequest("POST", "/v1/acknowledgements", strings.NewReader(`{"token":"`+token+`"}`))
		r.Header.Set("Event-ID", event)
		w := httptest.NewRecorder()
		f.Router.ServeHTTP(w, r)
		if w.Code != status {
			t.Errorf("%d: %s", w.Code, w.Body)
		}
	}
	request(400, patient)
	request(200, visit)
	f.Do(404, "POST", "/v1/acknowledgements", "", `{"token":"made up"}`)
	if n := f.count(`SELECT count(*) FROM alerts WHERE acknowledged_at IS NOT NULL`); n != 1 {
		t.Errorf("%d were acknowledged", n)
	}

	// A message that is deleted takes the alerts ahead with it.
	second := schedule("both")
	f.gov(200, f.key, "DELETE", "/message", nil, "message_id", words)
	if left := f.list("alert_schedule", m{"alert_schedule_id": second}); len(left) != 0 {
		t.Error("the alert is still planned")
	}

	// What does not go out is tried again, later each time, and then given up.
	post.mu.Lock()
	post.status = 500
	post.mu.Unlock()
	f.gov(200, f.key, "DELETE", "/event", nil, "event_id", visit)
	for range usual.Attempts + 1 {
		f.must(f.deliver(ctx))
		f.sql(`UPDATE alerts SET next_at = now() WHERE state = 'waiting'`)
	}
	if n := f.count(`SELECT count(*) FROM alerts WHERE state = 'failed' AND attempts = $1 AND content IS NULL AND problem = 'HTTP_500: messaging answered 500'`, usual.Attempts); n < 3 {
		t.Errorf("%d were given up", n)
	}
	if n := f.count(`SELECT count(*) FROM logs WHERE category = 'alert' AND data LIKE '%status:failed%'`); n < 3 {
		t.Errorf("%d failures are in the log", n)
	}

	// The administrator hears of it, once.
	_, all := f.Key(permAll)
	f.Do(200, "PUT", "/v1/settings", all, `{"alarmEmail":"admin@example.mn","mostWaiting":10,"mostLate":5,"mostFailed":1,"attempts":3}`)
	f.must(f.measure(ctx))
	f.sql(`UPDATE alerts SET next_at = now()`)
	f.must(f.measure(ctx))
	if n := f.count(`SELECT count(*) FROM alerts WHERE kind = 'alarm'`); n != 1 {
		t.Errorf("%d alarms", n)
	}
	if n := f.count(`SELECT count(*) FROM logs WHERE category = 'metrics'`); n != 1 {
		t.Errorf("%d metrics", n)
	}
	report := f.Do(200, "GET", "/v1/report", all, "").Body.String()
	if !strings.Contains(report, `"failedLastHour"`) || strings.Contains(f.Do(200, "GET", "/v1/report", f.key, "").Body.String(), `"failedLastHour"`) {
		t.Error("how the block is, is for scheduler.all: ", report)
	}
}

func TestWhoCame(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	entity, _, patient := f.clinic()
	polled := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("appointment_id") != "" && r.URL.Query().Get("event_id") != "" {
			_, _ = w.Write([]byte(`{"status":"attended"}`))
		}
	}))
	defer polled.Close()
	asked := f.make("subscriber", m{"name": "Асуудаг", "category": "patient", "email": "a@example.mn", "status_poll_url": polled.URL})
	late := f.make("subscriber", m{"name": "Ирээгүй", "category": "patient", "email": "b@example.mn"})
	visit := f.visit(entity, "Уулзалт", weekday(1, 9, 0), 30, m{"deadline": text(weekday(1, 9, 10))})
	is := map[string]string{}
	for _, who := range []string{patient, asked, late} {
		is[who] = strings.Split(f.gov(200, f.key, "POST", "/appointment/new", m{"details": m{"event_ids": []string{visit}, "participant_type": "subscriber", "participant_id": who}}), "appointment_id:")[1][:36]
	}
	status := func(who string) string {
		return f.list("appointment", m{"appointment_id": is[who]})[0].Details["status_id"].(string)
	}
	logged := func(code int) {
		f.gov(code, f.key, "POST", "/log/new", m{"details": m{"logger_role": "resource", "logger_id": "desk", "entity_id": entity, "log_category": "attendance", "log_data": "event_id:" + visit + ",subscriber_id:" + patient + ",status:attended"}})
	}
	logged(409) // it is not the day yet
	f.sql(`UPDATE events SET starts_at = now() - interval '20 minutes', ends_at = now() + interval '20 minutes', deadline = now() + interval '1 minute' WHERE id = $1`, visit)
	logged(200)
	f.must(f.watchAttendance(ctx))
	if status(patient) != "attended" || status(asked) != "attended" || status(late) != "started" {
		t.Error(status(patient), status(asked), status(late))
	}
	f.sql(`UPDATE events SET deadline = now() - interval '1 minute' WHERE id = $1`, visit)
	f.must(f.watchAttendance(ctx))
	if status(late) != "no-show" {
		t.Error(status(late))
	}

	// What was logged stays.
	line := f.list("log", m{"category": "attendance"})
	if len(line) < 3 {
		t.Fatalf("%d lines", len(line))
	}
	f.gov(409, f.key, "PUT", "/log/modifications", m{"details": m{"log_data": "x"}}, "log_id", line[0].ID)
	f.gov(409, f.key, "DELETE", "/log", nil, "log_id", line[0].ID)
	if _, err := f.DB().Exec(ctx, `UPDATE logs SET data = 'x'`); err == nil {
		t.Error("the database lets a log be changed")
	}
}
