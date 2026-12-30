package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blockapi"
	"github.com/jackc/pgx/v5"
)

func secret() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func hashed(s string) []byte { h := sha256.Sum256([]byte(s)); return h[:] }

// about is what a notice tells of.
type about struct {
	Event, Appointment, Entity string
	Name, NameEn, Category     string
	Code                       string
	From, To                   time.Time
	Why                        string
	Title, Body                string    // of an alert that an organizer wrote
	Subject                    string    // the id of whatever was registered or deleted
	At                         time.Time // when it goes out; at once, without it
}

func aboutEvent(v event) about {
	a := about{Event: v.ID, Entity: v.Entity, Name: v.Name, Category: v.Category, From: v.From, To: v.To}
	if v.Code != nil {
		a.Code, a.NameEn = *v.Code, v.Description // book.go puts the English name there
	}
	return a
}

// letter is what waits to be sent. It is sealed until then, and then gone.
type letter struct {
	Token string  `json:"token"`
	To    contact `json:"to"`
	Title string  `json:"title"`
	Body  string  `json:"body"`
	Meta  any     `json:"meta"`
}

func optional(id string) *string {
	if id == "" {
		return nil
	}
	return &id
}

// tell writes a notice for a participant in the transaction of what it is about.
func (g *block) tell(ctx context.Context, tx pgx.Tx, whom, kind string, a about) error {
	p, err := g.opened(one[participant](ctx, tx, "participant", `SELECT `+participantColumns+` FROM participants WHERE id = $1`, whom))
	if err != nil {
		return err
	}
	if p.Key != nil && g.channel(p.Contact) == "" {
		return nil // a window reads nothing
	}
	if a.At.IsZero() {
		a.At = time.Now()
	}
	var n entity
	if a.Entity != "" {
		if n, err = one[entity](ctx, tx, "entity", `SELECT `+entityColumns+` FROM entities WHERE id = $1`, a.Entity); err != nil {
			return err
		}
	}
	token := secret()
	title, body := g.words(p.Contact.Lang, kind, a, n)
	if kind == "alert" || kind == "reminder" {
		body += "\n\n" + pick(p.Contact.Lang, "Хүлээн авснаа мэдэгдэх", "Say that you have read this") + ": " + g.address + "/book#/read/" + token
	}
	l := letter{Token: token, To: p.Contact, Title: title, Body: body, Meta: map[string]any{"kind": kind, "category": a.Category, "entity_id": a.Entity, "entity": n.Name, "phone": n.Phone, "email": n.Email,
		"event_id": a.Event, "appointment_id": a.Appointment, "participant_id": whom, "event": a.Name, "subject_id": a.Subject}}
	state, why := "waiting", ""
	if g.channel(p.Contact) == "" {
		state, why = "failed", "NO_CONTACT"
	}
	var id string
	if err := tx.QueryRow(ctx, `INSERT INTO alerts (entity_id, event_id, appointment_id, participant_id, kind, token, state, problem, due_at, next_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9) RETURNING id::text`,
		optional(a.Entity), optional(a.Event), optional(a.Appointment), whom, kind, hashed(token), state, why, a.At).Scan(&id); err != nil || state == "failed" {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE alerts SET content = $2 WHERE id = $1`, id, g.Seal(encode(l), "alert:"+id))
	return err
}

// tellOrganizers is tell for everybody who answers for the entity, but not for
// who has heard of it already.
func (g *block) tellOrganizers(ctx context.Context, tx pgx.Tx, entity, kind string, a about, not ...string) error {
	rows, err := tx.Query(ctx, `SELECT resource_id::text FROM affiliations WHERE entity_id = $1 AND category = '`+organizer+`' AND deleted_at IS NULL AND NOT (resource_id::text = ANY ($2))`, entity, append([]string{}, not...))
	if err != nil {
		return err
	}
	all, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	a.Entity = entity
	for _, id := range all {
		if err := g.tell(ctx, tx, id, kind, a); err != nil {
			return err
		}
	}
	return nil
}

// channel is by which way somebody is reached, ” when there is none. Whoever
// prefers the phone gets a letter while Messaging has no text messages.
func (g *block) channel(c contact) string {
	switch {
	case c.Prefers == "url" && c.URL != "":
		return "url"
	case c.Prefers == "phone" && c.Phone != "" && g.sms:
		return "sms"
	case c.Email != "":
		return "email"
	case c.URL != "":
		return "url"
	case c.Phone != "" && g.sms:
		return "sms"
	}
	return ""
}

// fire turns the alert schedules whose moment has come into alerts.
func (g *block) fire(ctx context.Context) error {
	for {
		var more bool
		err := g.InTx(ctx, func(tx pgx.Tx) error {
			var id, eventID, target, category, body string
			err := tx.QueryRow(ctx, `SELECT s.id::text, s.event_id::text, s.target, m.category, m.body FROM alert_schedules s JOIN messages m ON m.id = s.message_id
				WHERE s.at <= now() AND s.fired_at IS NULL AND s.deleted_at IS NULL ORDER BY s.at LIMIT 1 FOR UPDATE OF s SKIP LOCKED`).Scan(&id, &eventID, &target, &category, &body)
			if none(err) {
				return nil
			}
			if err != nil {
				return err
			}
			more = true
			if _, err := tx.Exec(ctx, `UPDATE alert_schedules SET fired_at = now() WHERE id = $1`, id); err != nil {
				return err
			}
			v, err := g.event(ctx, tx, "", eventID)
			if err != nil || v.Status == "cancelled" {
				return err
			}
			all, err := many[appointment](ctx, tx, `SELECT `+appointmentColumns+appointmentTables+`WHERE x.event_id = $1 AND x.cancelled_at IS NULL AND ($2 = 'both' OR p.kind = $2)`, eventID, target)
			if err != nil {
				return err
			}
			for _, x := range all {
				a := aboutEvent(v)
				a.Appointment, a.Category, a.Title, a.Body = x.ID, category, category, body
				if err := g.tell(ctx, tx, x.Participant, "alert", a); err != nil {
					return err
				}
			}
			return g.log(ctx, tx, entry{Role: "scheduler", Logger: "alert_schedule:" + id, Entity: v.Entity, Category: "alert", Data: fmt.Sprintf("event_id:%s,recipients:%d", v.ID, len(all))})
		})
		if err != nil || !more {
			return err
		}
	}
}

type waiting struct {
	ID, Entity, Event, Appointment string
	Content                        []byte
	Attempts                       int
}

// deliver sends what waits. A row is taken for five minutes, so that a copy of
// the block that stops in between loses nothing.
func (g *block) deliver(ctx context.Context) error {
	for {
		batch, err := many[waiting](ctx, g.DB(), `UPDATE alerts SET attempts = attempts + 1, next_at = now() + interval '5 minutes'
			WHERE id IN (SELECT id FROM alerts WHERE state = 'waiting' AND next_at <= now() ORDER BY next_at LIMIT 40 FOR UPDATE SKIP LOCKED)
			RETURNING id::text, coalesce(entity_id::text, ''), coalesce(event_id::text, ''), coalesce(appointment_id::text, ''), content, attempts`)
		if err != nil || len(batch) == 0 {
			return err
		}
		set, err := g.settings(ctx)
		if err != nil {
			return err
		}
		var wait sync.WaitGroup
		places := make(chan struct{}, 8)
		for _, w := range batch {
			places <- struct{}{}
			wait.Go(func() {
				defer func() { <-places }()
				if err := g.deliverOne(ctx, w, set); err != nil {
					slog.ErrorContext(ctx, "an alert could not be handled", "alert", w.ID, "error", err)
				}
			})
		}
		wait.Wait()
	}
}

func (g *block) deliverOne(ctx context.Context, w waiting, set settings) error {
	var l letter
	if err := g.Unseal(w.Content, "alert:"+w.ID, &l); err != nil {
		return err
	}
	channel := g.channel(l.To)
	failed := g.send(ctx, w.ID, channel, l)
	return g.InTx(ctx, func(tx pgx.Tx) error {
		state, why := "sent", ""
		if failed != nil {
			why = failed.Error()
			if state = "waiting"; w.Attempts >= set.Attempts {
				state = "failed"
			}
		}
		// Somebody may have cancelled the appointment meanwhile.
		tag, err := tx.Exec(ctx, `UPDATE alerts SET state = $2, channel = $3, problem = $4, next_at = now() + make_interval(mins => $5), done_at = CASE WHEN $2 = 'waiting' THEN NULL ELSE now() END,
			content = CASE WHEN $2 = 'waiting' THEN content END WHERE id = $1 AND state = 'waiting'`, w.ID, state, channel, why, min(1<<(2*(w.Attempts-1)), 720))
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		data := fmt.Sprintf("alert_id:%s,event_id:%s,appointment_id:%s,channel:%s,status:%s,attempt:%d", w.ID, w.Event, w.Appointment, channel, state, w.Attempts)
		if why != "" {
			data += ",problem:" + why
		}
		if err := g.log(ctx, tx, entry{Role: "scheduler", Logger: "alerts", Entity: w.Entity, Category: "alert", Data: data}); err != nil || state == "waiting" {
			return err
		}
		kind := eventAlert
		if state == "failed" {
			kind = eventFailed
		}
		owner := "admin"
		if w.Entity != "" {
			if err := tx.QueryRow(ctx, `SELECT client FROM entities WHERE id = $1`, w.Entity).Scan(&owner); err != nil {
				return err
			}
		}
		return g.announce(ctx, tx, owner, kind, map[string]any{"alert_id": w.ID, "event_id": w.Event, "appointment_id": w.Appointment, "channel": channel})
	})
}

func (g *block) send(ctx context.Context, id, channel string, l letter) error {
	switch channel {
	case "email", "sms":
		to := l.To.Email
		if channel == "sms" {
			to = l.To.Phone
		}
		_, _, err := g.Do(ctx, blockapi.Call{Connection: "messaging", Method: http.MethodPost, Path: "/v1/messages", HasBody: true, Timeout: 20 * time.Second, ID: id, Body: map[string]any{
			"transaction_id": id, "channel": channel, "content": map[string]any{"title": l.Title, "body": l.Body}, "recipients": []any{map[string]any{"address": to}}}})
		return err
	case "url":
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, l.To.URL, strings.NewReader(string(encode(map[string]any{
			"alert_id": id, "token": l.Token, "title": l.Title, "body": l.Body, "about": l.Meta, "acknowledge": g.address + "/v1/acknowledgements"}))))
		if err != nil {
			return errors.New("ADDRESS")
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", id)
		res, err := g.HTTP().Do(req)
		if err != nil {
			return errors.New("CALL_FAILED") // without the address, which is the participant's
		}
		defer func() { _ = res.Body.Close() }()
		if res.StatusCode < 200 || res.StatusCode > 299 {
			return fmt.Errorf("HTTP_%d", res.StatusCode)
		}
		return nil
	}
	return errors.New("NO_CONTACT")
}

// ---- What comes back ----

// acknowledge is for whoever got an alert: its token says who they are. The
// token alone answers what the alert was about.
func (g *block) acknowledge(r request) (any, error) {
	var in struct {
		Token  string `json:"token"`
		Status string `json:"status"` // read, or attended
	}
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	if in.Status == "" {
		in.Status = "read"
	}
	if in.Status != "read" && in.Status != "attended" {
		return nil, invalid("status is read or attended")
	}
	var out map[string]any
	err := g.InTx(r.Context(), func(tx pgx.Tx) error {
		var id, participant, kind string
		var eventID, appointmentID, entityID *string
		err := tx.QueryRow(r.Context(), `UPDATE alerts SET acknowledged_at = coalesce(acknowledged_at, now()) WHERE token = $1 AND due_at > now() - interval '90 days'
			RETURNING id::text, participant_id::text, kind, event_id::text, appointment_id::text, entity_id::text`, hashed(in.Token)).Scan(&id, &participant, &kind, &eventID, &appointmentID, &entityID)
		if none(err) {
			return missing("alert")
		}
		if err != nil {
			return err
		}
		// GovStack has the ids of the event and the appointment in the headers of an answer.
		for name, is := range map[string]*string{"Event-ID": eventID, "Appointment-ID": appointmentID} {
			if said := r.Header.Get(name); said != "" && (is == nil || said != *is) {
				return invalid(name + " is not what the alert was about")
			}
		}
		entity := ""
		if entityID != nil {
			entity = *entityID
		}
		if err := g.log(r.Context(), tx, entry{Role: "participant", Logger: participant, Entity: entity, Category: "acknowledgement", Data: "alert_id:" + id + ",status:" + in.Status}); err != nil {
			return err
		}
		out = map[string]any{"status": in.Status}
		if eventID != nil {
			v, err := g.event(r.Context(), tx, "", *eventID)
			if err != nil {
				return err
			}
			out["event"], out["from"], out["to"] = v.Name, v.From, v.To
		}
		if in.Status == "attended" {
			if appointmentID == nil {
				return invalid("the alert was not about an appointment")
			}
			a, err := g.appointment(r.Context(), tx, "", *appointmentID)
			if err != nil {
				return err
			}
			return g.attend(r.Context(), tx, blockapi.Who{Actor: "participant"}, a, "attended")
		}
		return nil
	})
	return out, err
}

type polled struct {
	Appointment, Participant string
}

// watchAttendance asks those who can be asked whether they came, and notes who
// did not by the deadline of the event.
func (g *block) watchAttendance(ctx context.Context) error {
	late, err := many[polled](ctx, g.DB(), `SELECT x.id::text, x.participant_id::text`+appointmentTables+`WHERE x.cancelled_at IS NULL AND x.attendance = '' AND v.cancelled_at IS NULL AND p.kind = 'subscriber'
		AND v.deadline <= now() AND v.ends_at > now() - interval '23 hours' LIMIT 500`)
	if err != nil {
		return err
	}
	by := blockapi.Who{Actor: "scheduler"}
	for _, x := range late {
		if err := g.InTx(ctx, func(tx pgx.Tx) error {
			var still bool
			if err := tx.QueryRow(ctx, `SELECT attendance = '' AND cancelled_at IS NULL FROM appointments WHERE id = $1 FOR UPDATE`, x.Appointment).Scan(&still); err != nil || !still {
				return err
			}
			a, err := g.appointment(ctx, tx, "", x.Appointment)
			if err != nil {
				return err
			}
			return g.attend(ctx, tx, by, a, "no-show")
		}); err != nil {
			return err
		}
	}

	ask, err := many[polled](ctx, g.DB(), `UPDATE appointments SET polled_at = now() WHERE id IN (SELECT x.id`+appointmentTables+`WHERE p.polls AND x.cancelled_at IS NULL AND x.attendance = '' AND v.cancelled_at IS NULL
		AND v.starts_at <= now() AND v.ends_at > now() AND (x.polled_at IS NULL OR x.polled_at < now() - interval '5 minutes') LIMIT 50 FOR UPDATE OF x SKIP LOCKED) RETURNING id::text, participant_id::text`)
	if err != nil {
		return err
	}
	for _, x := range ask {
		p, err := g.participant(ctx, g.DB(), "", "", x.Participant)
		if err != nil {
			continue // deleted meanwhile
		}
		a, err := g.appointment(ctx, g.DB(), "", x.Appointment)
		if err != nil {
			return err
		}
		if g.poll(ctx, p.Contact.Poll, a) != "attended" {
			continue
		}
		if err := g.InTx(ctx, func(tx pgx.Tx) error { return g.attend(ctx, tx, by, a, "attended") }); err != nil {
			return err
		}
	}
	return nil
}

// poll is what a participant's own system says of the appointment, ” when it
// says nothing.
func (g *block) poll(ctx context.Context, address string, a appointment) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	q := u.Query()
	q.Set("event_id", a.Event)
	q.Set("appointment_id", a.ID)
	u.RawQuery = q.Encode()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return ""
	}
	res, err := g.HTTP().Do(req)
	if err != nil {
		return ""
	}
	defer func() { _ = res.Body.Close() }()
	var said struct {
		Status string `json:"status"`
	}
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&said) != nil {
		return ""
	}
	return said.Status
}

// ---- How the block is ----

type settings struct {
	AlarmEmail  string `json:"alarmEmail"`  // who hears of what is wrong
	MostWaiting int    `json:"mostWaiting"` // alerts in the queue
	MostLate    int    `json:"mostLate"`    // minutes that one waits beyond its time
	MostFailed  int    `json:"mostFailed"`  // in the last hour
	Attempts    int    `json:"attempts"`    // before an alert is given up
}

var usual = settings{MostWaiting: 1000, MostLate: 15, MostFailed: 10, Attempts: 6}

func (g *block) settings(ctx context.Context) (settings, error) {
	s := usual
	err := g.DB().QueryRow(ctx, `SELECT data FROM settings`).Scan(&s)
	if none(err) {
		err = nil
	}
	return s, err
}

func (g *block) showSettings(r request) (any, error) { return g.settings(r.Context()) }

func (g *block) saveSettings(r request) (any, error) {
	s := usual
	if err := r.Read(&s); err != nil {
		return nil, err
	}
	switch {
	case s.AlarmEmail != "" && !mailbox(s.AlarmEmail):
		return nil, invalid("alarmEmail is not an address")
	case s.MostWaiting < 1 || s.MostLate < 1 || s.MostFailed < 1:
		return nil, invalid("the limits are at least 1")
	case s.Attempts < 1 || s.Attempts > 12:
		return nil, invalid("attempts is between 1 and 12")
	}
	return s, g.InTx(r.Context(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), `INSERT INTO settings (data) VALUES ($1) ON CONFLICT (one) DO UPDATE SET data = $1`, s); err != nil {
			return err
		}
		return g.audit(r.Context(), tx, r.By, "settings.saved", "settings", nil)
	})
}

type health struct {
	Waiting int `json:"waiting"`
	Late    int `json:"lateMinutes"`
	Failed  int `json:"failedLastHour"`
	Retried int `json:"retriedLastHour"`
	Sent    int `json:"sentLastHour"`
	InUse   int `json:"connectionsInUse"`
}

func (g *block) health(ctx context.Context) (health, error) {
	h := health{InUse: int(g.DB().Stat().AcquiredConns())}
	return h, g.DB().QueryRow(ctx, `SELECT count(*) FILTER (WHERE state = 'waiting' AND due_at <= now()),
		coalesce(extract(epoch FROM now() - min(due_at) FILTER (WHERE state = 'waiting' AND due_at <= now())) / 60, 0)::int,
		count(*) FILTER (WHERE state = 'failed' AND attempts > 0 AND done_at > now() - interval '1 hour'),
		count(*) FILTER (WHERE attempts > 1 AND due_at > now() - interval '1 hour'),
		count(*) FILTER (WHERE state = 'sent' AND done_at > now() - interval '1 hour') FROM alerts WHERE state = 'waiting' OR done_at > now() - interval '1 hour'`).
		Scan(&h.Waiting, &h.Late, &h.Failed, &h.Retried, &h.Sent)
}

// measure logs how the block is every five minutes, and says so when it is
// not well, at most once an hour.
func (g *block) measure(ctx context.Context) error {
	set, err := g.settings(ctx)
	if err != nil {
		return err
	}
	h, err := g.health(ctx)
	if err != nil {
		return err
	}
	return g.InTx(ctx, func(tx pgx.Tx) error {
		var mine, due bool
		if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(hashtextextended('scheduler metrics', 3)), NOT EXISTS (SELECT 1 FROM logs WHERE category = 'metrics' AND at > now() - interval '290 seconds')`).Scan(&mine, &due); err != nil || !mine || !due {
			return err
		}
		if err := g.log(ctx, tx, entry{Role: "scheduler", Logger: "metrics", Category: "metrics", Data: string(encode(h))}); err != nil {
			return err
		}
		if h.Waiting <= set.MostWaiting && h.Late <= set.MostLate && h.Failed <= set.MostFailed {
			return nil
		}
		tag, err := tx.Exec(ctx, `INSERT INTO settings (data, alarmed_at) VALUES ($1, now()) ON CONFLICT (one) DO UPDATE SET alarmed_at = now() WHERE coalesce(settings.alarmed_at, '-infinity') < now() - interval '1 hour'`, set)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		slog.WarnContext(ctx, "the scheduler is not well", "waiting", h.Waiting, "late_minutes", h.Late, "failed", h.Failed)
		if err := g.log(ctx, tx, entry{Role: "scheduler", Logger: "metrics", Category: "alarm", Data: string(encode(h))}); err != nil {
			return err
		}
		if err := g.Broadcast(ctx, tx, permAll, eventAlarm, h); err != nil || set.AlarmEmail == "" {
			return err
		}
		id := secret()
		l := letter{To: contact{Email: set.AlarmEmail, Prefers: "email"}, Title: "Scheduler: анхаарах зүйл гарлаа",
			Body: fmt.Sprintf("Хүлээгдэж буй мэдэгдэл: %d\nХамгийн удаан хүлээсэн: %d минут\nСүүлийн цагт илгээж чадаагүй: %d", h.Waiting, h.Late, h.Failed)}
		if err := tx.QueryRow(ctx, `INSERT INTO alerts (kind, token) VALUES ('alarm', $1) RETURNING id::text`, hashed(id)).Scan(&id); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE alerts SET content = $2 WHERE id = $1`, id, g.Seal(encode(l), "alert:"+id))
		return err
	})
}

// report is how it went at each office or entity between two days.
func (g *block) report(r request) (any, error) {
	from, to, err := g.days(r, 31, 400)
	if err != nil {
		return nil, err
	}
	type line struct {
		Entity    string `json:"entityId"`
		Name      string `json:"entity"`
		Category  string `json:"category"`
		Events    int    `json:"events"`
		Cancelled int    `json:"cancelled"`
		People    int    `json:"subscribers"`
		Attended  int    `json:"attended"`
		NoShow    int    `json:"noShow"`
		Unknown   int    `json:"unknown"` // over, and nobody noted whether they came
	}
	lines, err := many[line](r.Context(), g.DB(), `SELECT n.id::text, n.name, v.category, count(DISTINCT v.id), count(DISTINCT v.id) FILTER (WHERE v.cancelled_at IS NOT NULL),
		count(p.id), count(p.id) FILTER (WHERE x.attendance = 'attended'), count(p.id) FILTER (WHERE x.attendance = 'no-show'), count(p.id) FILTER (WHERE x.attendance = '' AND v.ends_at < now())
		FROM events v JOIN entities n ON n.id = v.entity_id LEFT JOIN (appointments x JOIN participants p ON p.id = x.participant_id AND p.kind = 'subscriber') ON x.event_id = v.id AND x.cancelled_at IS NULL
		WHERE ($1 = '' OR n.client = $1) AND v.starts_at >= $2 AND v.starts_at < $3 GROUP BY 1, 2, 3 ORDER BY 2, 3`, scope(r), from, to)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"from": from.Format(time.DateOnly), "to": to.AddDate(0, 0, -1).Format(time.DateOnly), "entities": lines}
	type sent struct {
		Kind         string `json:"kind"`
		State        string `json:"state"`
		Alerts       int    `json:"alerts"`
		Acknowledged int    `json:"acknowledged"`
	}
	if out["alerts"], err = many[sent](r.Context(), g.DB(), `SELECT a.kind, a.state, count(*), count(a.acknowledged_at) FROM alerts a LEFT JOIN entities n ON n.id = a.entity_id
		WHERE ($1 = '' OR n.client = $1) AND a.created_at >= $2 AND a.created_at < $3 GROUP BY 1, 2 ORDER BY 1, 2`, scope(r), from, to); err != nil {
		return nil, err
	}
	if scope(r) == "" {
		if out["now"], err = g.health(r.Context()); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// days are ?from and ?to, both included. Without them: the days until today.
func (g *block) days(r request, usual, most int) (from, to time.Time, err error) {
	to = midnight(time.Now().In(g.zone))
	from = to.AddDate(0, 0, -usual+1)
	for name, at := range map[string]*time.Time{"from": &from, "to": &to} {
		if raw := r.URL.Query().Get(name); raw != "" {
			if *at, err = time.ParseInLocation(time.DateOnly, raw, g.zone); err != nil {
				return from, to, invalid(name + " is a day like 2027-03-01")
			}
		}
	}
	to = to.AddDate(0, 0, 1)
	if !from.Before(to) || to.Sub(from) > time.Duration(most+1)*24*time.Hour {
		return from, to, invalid(fmt.Sprintf("from is not after to, and there are at most %d days between them", most))
	}
	return from, to, nil
}
