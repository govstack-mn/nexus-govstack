package main

import (
	"cmp"
	"context"
	"encoding/json"
	"net/mail"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/signin"

	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blockapi"
	"github.com/jackc/pgx/v5"
)

// The rules that hold whoever asks: another system by the GovStack API, an
// office or a person on the booking page. Rows are locked in one order, so that
// two requests never wait for each other: participants by id, then events.

const (
	resource   = "resource"
	subscriber = "subscriber"
	// organizer is the category of an affiliation whose resource answers for
	// the entity's events and hears of what is cancelled.
	organizer = "organizer"
)

type entity struct {
	ID, Client                             string
	Key                                    *string
	Name, NameEn, Category                 string
	Phone, Email, Website, Address, AddrEn string
	Open                                   bool
}

const entityColumns = `id::text, client, key, name, name_en, category, phone, email, website, address, address_en, open`

func one[T any](ctx context.Context, q blockapi.Querier, what, sql string, args ...any) (T, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		var zero T
		return zero, err
	}
	v, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[T])
	if none(err) {
		return v, missing(what)
	}
	return v, err
}

func many[T any](ctx context.Context, q blockapi.Querier, sql string, args ...any) ([]T, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[T])
}

// entity is one that the scope reaches.
func (g *block) entity(ctx context.Context, q blockapi.Querier, scope, id string) (entity, error) {
	return one[entity](ctx, q, "entity", `SELECT `+entityColumns+` FROM entities WHERE id = $1 AND deleted_at IS NULL AND ($2 = '' OR client = $2)`, blocksdk.ID(id), scope)
}

// contact is how a participant is reached. It is sealed.
type contact struct {
	Name    string `json:"name"`
	Phone   string `json:"phone"`
	Email   string `json:"email"`
	URL     string `json:"alert_url"`
	Prefers string `json:"alert_preference"` // phone, email or url
	Poll    string `json:"status_poll_url"`
	Lang    string `json:"lang,omitempty"`
	NameEn  string `json:"name_en,omitempty"` // of an office's window
}

type participant struct {
	ID, Client, Kind string
	Key              *string
	Category         string
	Sealed           []byte
	Contact          contact `db:"-"`
}

const participantColumns = `id::text, client, kind, key, category, contact`

func (g *block) opened(p participant, err error) (participant, error) {
	if err != nil {
		return p, err
	}
	return p, g.Unseal(p.Sealed, "participant:"+p.ID, &p.Contact)
}

func (g *block) participant(ctx context.Context, q blockapi.Querier, scope, kind, id string) (participant, error) {
	return g.opened(one[participant](ctx, q, kind, `SELECT `+participantColumns+` FROM participants
		WHERE id = $1 AND deleted_at IS NULL AND ($2 = '' OR client = $2) AND ($3 = '' OR kind = $3)`, blocksdk.ID(id), scope, kind))
}

var phoneNumber = regexp.MustCompile(`^\+?[0-9][0-9 -]{4,18}[0-9]$`)

func short(s string, most int) bool { return utf8.RuneCountInString(s) <= most && utf8.ValidString(s) }

func (c *contact) check() error {
	for _, s := range []*string{&c.Name, &c.Phone, &c.Email, &c.URL, &c.Prefers, &c.Poll} {
		*s = strings.TrimSpace(*s)
	}
	switch {
	case c.Name == "" || !short(c.Name, 200):
		return invalid("name is between 1 and 200 characters")
	case c.Phone != "" && !phoneNumber.MatchString(c.Phone):
		return invalid("phone is digits, with the country's code after a +")
	case c.Email != "" && !mailbox(c.Email):
		return invalid("email is not an address")
	case c.URL != "" && !signin.WebAddress(c.URL), c.Poll != "" && !signin.WebAddress(c.Poll):
		return invalid("alert_url and status_poll_url are https addresses")
	}
	if c.Prefers == "" { // what there is, letters before calls
		switch {
		case c.Email != "":
			c.Prefers = "email"
		case c.Phone != "":
			c.Prefers = "phone"
		case c.URL != "":
			c.Prefers = "url"
		}
	}
	if has, known := map[string]string{"email": c.Email, "phone": c.Phone, "url": c.URL}[c.Prefers]; c.Prefers != "" && (!known || has == "") {
		return invalid("alert_preference is phone, email or url, and that contact has to be given")
	}
	return nil
}

func mailbox(s string) bool {
	a, err := mail.ParseAddress(s)
	return err == nil && a.Address == s && len(s) <= 254
}

// print is for finding the same contact again, however it is written.
func (g *block) print(what, value string) []byte {
	value = strings.ToLower(strings.TrimSpace(value))
	if what == "phone" {
		value = strings.NewReplacer(" ", "", "-", "", "+976", "").Replace(value)
	}
	if value == "" {
		return nil
	}
	return g.Fingerprint([]byte(what + ":" + value))
}

// addParticipant registers one; the same name with the same contact is there
// only once.
func (g *block) addParticipant(ctx context.Context, tx pgx.Tx, client, kind, category string, c contact, key *string, person []byte) (string, error) {
	if err := c.check(); err != nil {
		return "", err
	}
	if category = strings.TrimSpace(category); category == "" || !short(category, 100) {
		return "", invalid("category is between 1 and 100 characters")
	}
	if key == nil && person == nil {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 1))`, client+strings.ToLower(c.Name)); err != nil {
			return "", err
		}
		var old string
		err := tx.QueryRow(ctx, `SELECT id::text FROM participants WHERE client = $1 AND kind = $2 AND name_print = $3
			AND phone_print IS NOT DISTINCT FROM $4 AND email_print IS NOT DISTINCT FROM $5 AND deleted_at IS NULL LIMIT 1`,
			client, kind, g.print("name", c.Name), g.print("phone", c.Phone), g.print("email", c.Email)).Scan(&old)
		if err == nil {
			return "", problem{Status: 409, Code: "REGISTERED", Message: "this " + kind + " is registered already", Details: map[string]any{kind + "_id": old}}
		}
		if !none(err) {
			return "", err
		}
	}
	var id string
	if err := tx.QueryRow(ctx, `INSERT INTO participants (client, kind, category, contact, key, person_print) VALUES ($1, $2, $3, '', $4, $5) RETURNING id::text`, client, kind, category, key, person).Scan(&id); err != nil {
		return "", err
	}
	return id, g.setContact(ctx, tx, id, category, c)
}

func (g *block) setContact(ctx context.Context, tx pgx.Tx, id, category string, c contact) error {
	_, err := tx.Exec(ctx, `UPDATE participants SET category = $2, contact = $3, name_print = $4, phone_print = $5, email_print = $6, polls = $7 WHERE id = $1`,
		id, category, g.Seal(encode(c), "participant:"+id), g.print("name", c.Name), g.print("phone", c.Phone), g.print("email", c.Email), c.Poll != "")
	return err
}

// lock keeps these participants as they are until the transaction ends.
func lock(ctx context.Context, tx pgx.Tx, ids ...string) error {
	slices.Sort(ids)
	_, err := tx.Exec(ctx, `SELECT 1 FROM participants WHERE id = ANY ($1::text[]::uuid[]) ORDER BY id FOR UPDATE`, ids)
	return err
}

// ---- Working hours ----

// shift is a part of a week in which a resource works: the day from Monday = 1,
// the minutes from midnight.
type shift struct {
	Day  int `json:"day"`
	From int `json:"from"`
	To   int `json:"to"`
}

func checkHours(hours []shift) error {
	if len(hours) == 0 || len(hours) > 50 {
		return invalid("there are between 1 and 50 working hours")
	}
	slices.SortFunc(hours, func(a, b shift) int { return cmp.Or(a.Day-b.Day, a.From-b.From) })
	for i, h := range hours {
		if h.Day < 1 || h.Day > 7 || h.From < 0 || h.To > 24*60 || h.From >= h.To {
			return invalid("working hours are a day of the week, and a time that ends after it starts")
		}
		if i > 0 && hours[i-1].Day == h.Day && hours[i-1].To > h.From {
			return invalid("working hours of one day overlap")
		}
	}
	return nil
}

func overlap(a, b []shift) bool {
	for _, x := range a {
		for _, y := range b {
			if x.Day == y.Day && x.From < y.To && y.From < x.To {
				return true
			}
		}
	}
	return false
}

func dayOf(t time.Time) int { return (int(t.Weekday())+6)%7 + 1 }

func midnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// clock is a day's time as people say it, also on a day that the clocks change.
func clock(day time.Time, minutes int) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), 0, minutes, 0, 0, day.Location())
}

type span struct{ From, To time.Time }

// working are the hours between two moments, one after another and joined.
func (g *block) working(hours []shift, from, to time.Time) []span {
	var out []span
	for day := midnight(from.In(g.zone)); day.Before(to); day = day.AddDate(0, 0, 1) {
		for _, h := range hours {
			if h.Day != dayOf(day) {
				continue
			}
			s := span{clock(day, h.From), clock(day, h.To)}
			if s.From.Before(from) {
				s.From = from
			}
			if s.To.After(to) {
				s.To = to
			}
			if !s.From.Before(s.To) {
				continue
			}
			if n := len(out); n > 0 && out[n-1].To.Equal(s.From) {
				out[n-1].To = s.To
			} else {
				out = append(out, s)
			}
		}
	}
	return out
}

// without takes what is busy, in order, out of what is free.
func without(free, busy []span) []span {
	var out []span
	for _, f := range free {
		for _, b := range busy {
			if !b.To.After(f.From) || !b.From.Before(f.To) {
				continue
			}
			if b.From.After(f.From) {
				out = append(out, span{f.From, b.From})
			}
			f.From = b.To
			if !f.From.Before(f.To) {
				break
			}
		}
		if f.From.Before(f.To) {
			out = append(out, f)
		}
	}
	return out
}

type affiliation struct {
	ID, Entity, Resource, Category string
	Hours                          []shift
}

const affiliationColumns = `a.id::text, a.entity_id::text, a.resource_id::text, a.category, a.hours`

// affiliate makes a resource work for an entity, or changes when it does.
func (g *block) affiliate(ctx context.Context, tx pgx.Tx, a affiliation) (string, error) {
	if a.Category = strings.TrimSpace(a.Category); a.Category == "" || !short(a.Category, 100) {
		return "", invalid("resource_category is between 1 and 100 characters")
	}
	if err := checkHours(a.Hours); err != nil {
		return "", err
	}
	if err := lock(ctx, tx, a.Resource); err != nil {
		return "", err
	}
	others, err := many[affiliation](ctx, tx, `SELECT `+affiliationColumns+` FROM affiliations a WHERE resource_id = $1 AND deleted_at IS NULL AND a.id::text <> $2`, a.Resource, a.ID)
	if err != nil {
		return "", err
	}
	for _, o := range others {
		if o.Entity == a.Entity {
			return "", problem{Status: 409, Code: "REGISTERED", Message: "this resource is affiliated with the entity already", Details: map[string]any{"affiliation_id": o.ID}}
		}
		if overlap(o.Hours, a.Hours) {
			return "", conflict("HOURS", "the resource works for another entity in some of these hours")
		}
	}
	if a.ID == "" {
		err = tx.QueryRow(ctx, `INSERT INTO affiliations (entity_id, resource_id, category, hours) VALUES ($1, $2, $3, $4) RETURNING id::text`, a.Entity, a.Resource, a.Category, a.Hours).Scan(&a.ID)
	} else {
		_, err = tx.Exec(ctx, `UPDATE affiliations SET category = $2, hours = $3 WHERE id = $1`, a.ID, a.Category, a.Hours)
	}
	return a.ID, err
}

// ---- Events ----

type event struct {
	ID, Entity, Client          string
	Service, Code               *string
	Name, Description, Category string
	From, To                    time.Time
	Deadline                    *time.Time
	Limit                       *int
	Terms                       string
	Venue                       json.RawMessage
	Status                      string
}

// The states follow from the clock and from who came; nobody sets them.
const (
	eventColumns = `v.id::text, v.entity_id::text, n.client, v.service_id::text, v.code, v.name, v.description, v.category, v.starts_at, v.ends_at, v.deadline, v.subscriber_limit, v.terms, v.venue,
		CASE WHEN v.cancelled_at IS NOT NULL THEN 'cancelled' WHEN now() < v.starts_at THEN 'pending' WHEN now() < v.ends_at THEN 'started'
			WHEN (SELECT count(*) > 0 AND bool_and(x.attendance = 'no-show') FROM appointments x JOIN participants p ON p.id = x.participant_id WHERE x.event_id = v.id AND x.cancelled_at IS NULL AND p.kind = 'subscriber') THEN 'no-show'
			ELSE 'completed' END`
	eventTables = ` FROM events v JOIN entities n ON n.id = v.entity_id `
)

func (g *block) event(ctx context.Context, q blockapi.Querier, scope, id string) (event, error) {
	return one[event](ctx, q, "event", `SELECT `+eventColumns+eventTables+`WHERE v.id = $1 AND ($2 = '' OR n.client = $2)`, blocksdk.ID(id), scope)
}

// changeable is an event that is neither over nor cancelled, and stays so
// until the transaction ends.
func (g *block) changeable(ctx context.Context, tx pgx.Tx, scope, id string) (event, error) {
	if _, err := tx.Exec(ctx, `SELECT 1 FROM events WHERE id = $1 FOR UPDATE`, blocksdk.ID(id)); err != nil {
		return event{}, err
	}
	v, err := g.event(ctx, tx, scope, id)
	if err != nil {
		return v, err
	}
	if v.Status != "pending" && v.Status != "started" {
		return v, conflict("OVER", "the event is "+v.Status+", and nothing of it can be changed")
	}
	return v, nil
}

func (g *block) saveEvent(ctx context.Context, tx pgx.Tx, v event) (string, error) {
	v.Name, v.Category = strings.TrimSpace(v.Name), strings.TrimSpace(v.Category)
	switch {
	case v.Name == "" || !short(v.Name, 300):
		return "", invalid("name is between 1 and 300 characters")
	case v.Category == "" || !short(v.Category, 100):
		return "", invalid("category is between 1 and 100 characters")
	case !short(v.Description, 5000) || !short(v.Terms, 5000):
		return "", invalid("description and terms are at most 5000 characters")
	case !v.From.Before(v.To):
		return "", invalid("an event ends after it starts")
	case !v.To.After(time.Now()):
		return "", invalid("the event would be over already")
	case v.Limit != nil && (*v.Limit < 1 || *v.Limit > 1_000_000):
		return "", invalid("subscriber_limit is at least 1")
	case v.Deadline != nil && v.Deadline.Before(v.From):
		return "", invalid("the deadline for coming is not before the event starts")
	}
	if len(v.Venue) == 0 {
		v.Venue = json.RawMessage(`{}`)
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 2))`, v.Entity+strings.ToLower(v.Name)); err != nil {
		return "", err
	}
	var same string
	err := tx.QueryRow(ctx, `SELECT id::text FROM events WHERE entity_id = $1 AND lower(name) = lower($2) AND cancelled_at IS NULL AND starts_at < $4 AND ends_at > $3 AND id::text <> $5 LIMIT 1`,
		v.Entity, v.Name, v.From, v.To, v.ID).Scan(&same)
	if err == nil {
		return "", problem{Status: 409, Code: "OVERLAP", Message: "the entity has an event of this name at that time", Details: map[string]any{"event_id": same}}
	}
	if !none(err) {
		return "", err
	}
	if v.ID == "" {
		err = tx.QueryRow(ctx, `INSERT INTO events (entity_id, service_id, code, name, description, category, starts_at, ends_at, deadline, subscriber_limit, terms, venue)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12) RETURNING id::text`, v.Entity, v.Service, v.Code, v.Name, v.Description, v.Category, v.From, v.To, v.Deadline, v.Limit, v.Terms, v.Venue).Scan(&v.ID)
		return v.ID, err
	}
	_, err = tx.Exec(ctx, `UPDATE events SET name = $2, description = $3, category = $4, starts_at = $5, ends_at = $6, deadline = $7, subscriber_limit = $8, terms = $9, venue = $10 WHERE id = $1`,
		v.ID, v.Name, v.Description, v.Category, v.From, v.To, v.Deadline, v.Limit, v.Terms, v.Venue)
	return v.ID, err
}

// cancelEvent takes everybody out of it, stops its alerts and says so.
func (g *block) cancelEvent(ctx context.Context, tx pgx.Tx, by blockapi.Who, v event, why string) error {
	if _, err := tx.Exec(ctx, `UPDATE events SET cancelled_at = now() WHERE id = $1`, v.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE alert_schedules SET deleted_at = now() WHERE event_id = $1 AND fired_at IS NULL AND deleted_at IS NULL`, v.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE alerts SET state = 'cancelled', content = NULL, done_at = now() WHERE event_id = $1 AND state = 'waiting'`, v.ID); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `UPDATE appointments SET cancelled_at = now(), cancelled_by = $2 WHERE event_id = $1 AND cancelled_at IS NULL RETURNING id::text, participant_id::text`, v.ID, by.Actor)
	if err != nil {
		return err
	}
	type gone struct{ ID, Participant string }
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[gone])
	if err != nil {
		return err
	}
	about := aboutEvent(v)
	about.Why = why
	told := []string{}
	for _, a := range all {
		about.Appointment = a.ID
		if err := g.tell(ctx, tx, a.Participant, "cancelled", about); err != nil {
			return err
		}
		told = append(told, a.Participant)
	}
	about.Appointment = ""
	if err := g.tellOrganizers(ctx, tx, v.Entity, "event-cancelled", about, told...); err != nil {
		return err
	}
	if err := g.audit(ctx, tx, by, "event.cancelled", "event:"+v.ID, map[string]any{"appointments": len(all)}); err != nil {
		return err
	}
	return g.announce(ctx, tx, v.Client, eventCancelled, map[string]any{"event_id": v.ID, "entity_id": v.Entity, "code": v.Code})
}

// announce is Publish for whoever owns an entity.
func (g *block) announce(ctx context.Context, tx pgx.Tx, owner, kind string, data any) error {
	if id, is := strings.CutPrefix(owner, "client:"); is {
		return g.Publish(ctx, tx, id, kind, data)
	}
	return g.Broadcast(ctx, tx, permAll, kind, data)
}

// ---- Appointments ----

type appointment struct {
	ID, Event, Participant, Kind, Entity string
	Exclusive                            bool
	Status                               string
}

const (
	appointmentColumns = `x.id::text, x.event_id::text, x.participant_id::text, p.kind, x.entity_id::text, x.exclusive,
		CASE WHEN x.cancelled_at IS NOT NULL THEN 'cancelled' WHEN x.attendance <> '' THEN x.attendance WHEN now() < v.starts_at THEN 'confirmed' WHEN now() < v.ends_at THEN 'started' ELSE 'completed' END`
	appointmentTables = ` FROM appointments x JOIN events v ON v.id = x.event_id JOIN entities n ON n.id = v.entity_id JOIN participants p ON p.id = x.participant_id `
)

func (g *block) appointment(ctx context.Context, q blockapi.Querier, scope, id string) (appointment, error) {
	return one[appointment](ctx, q, "appointment", `SELECT `+appointmentColumns+appointmentTables+`WHERE x.id = $1 AND ($2 = '' OR n.client = $2)`, blocksdk.ID(id), scope)
}

// hoursAt are when a resource works for an entity, nil when it does not.
func (g *block) hoursAt(ctx context.Context, q blockapi.Querier, resource, entity string) ([]shift, error) {
	var hours []shift
	err := q.QueryRow(ctx, `SELECT hours FROM affiliations WHERE resource_id = $1 AND entity_id = $2 AND deleted_at IS NULL`, resource, entity).Scan(&hours)
	if none(err) {
		return nil, conflict("NOT_AFFILIATED", "the resource is not affiliated with the entity of the event")
	}
	return hours, err
}

// fits is whether an event lies inside the hours. entry is the appointment
// that is looked at again when an event moves, ” for a new one.
func (g *block) fits(ctx context.Context, tx pgx.Tx, v event, p participant, exclusive bool, entry string) error {
	if p.Kind == resource {
		hours, err := g.hoursAt(ctx, tx, p.ID, v.Entity)
		if err != nil {
			return err
		}
		if at := g.working(hours, v.From, v.To); len(at) != 1 || !at[0].From.Equal(v.From) || !at[0].To.Equal(v.To) {
			return conflict("OUTSIDE_HOURS", "the event is outside the hours in which the resource works for the entity")
		}
	}
	var busy bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM appointments x JOIN events v ON v.id = x.event_id WHERE x.participant_id = $1 AND x.cancelled_at IS NULL AND x.id::text <> $5
		AND v.id::text <> $6 AND (x.exclusive OR $4) AND v.starts_at < $3 AND v.ends_at > $2)`, p.ID, v.From, v.To, exclusive, entry, v.ID).Scan(&busy); err != nil {
		return err
	}
	if busy {
		return conflict("BUSY", "the "+p.Kind+" has another appointment at that time")
	}
	return nil
}

// enrol puts a participant, who is locked, into an event, which is too.
func (g *block) enrol(ctx context.Context, tx pgx.Tx, v event, p participant, exclusive bool) (string, error) {
	var twice bool
	var n int
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM appointments WHERE event_id = $1 AND participant_id = $2 AND cancelled_at IS NULL),
		(SELECT count(*) FROM appointments x JOIN participants p ON p.id = x.participant_id WHERE x.event_id = $1 AND x.cancelled_at IS NULL AND p.kind = 'subscriber')`, v.ID, p.ID).Scan(&twice, &n); err != nil {
		return "", err
	}
	if twice {
		return "", conflict("DUPLICATE", "the "+p.Kind+" has an appointment for this event already")
	}
	if p.Kind == subscriber && v.Limit != nil && n >= *v.Limit {
		return "", conflict("FULL", "the event has as many subscribers as it takes")
	}
	if err := g.fits(ctx, tx, v, p, exclusive, ""); err != nil {
		return "", err
	}
	var id string
	err := tx.QueryRow(ctx, `INSERT INTO appointments (event_id, participant_id, entity_id, exclusive) VALUES ($1, $2, $3, $4) RETURNING id::text`, v.ID, p.ID, v.Entity, exclusive).Scan(&id)
	return id, err
}

// cancelAppointment takes one participant out of an event that goes on.
func (g *block) cancelAppointment(ctx context.Context, tx pgx.Tx, by blockapi.Who, v event, a appointment, why string) error {
	if a.Status == "cancelled" {
		return nil
	}
	if _, err := tx.Exec(ctx, `UPDATE appointments SET cancelled_at = now(), cancelled_by = $2 WHERE id = $1`, a.ID, by.Actor); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE alerts SET state = 'cancelled', content = NULL, done_at = now() WHERE appointment_id = $1 AND state = 'waiting'`, a.ID); err != nil {
		return err
	}
	about := aboutEvent(v)
	about.Appointment, about.Why = a.ID, why
	if err := g.tell(ctx, tx, a.Participant, "cancelled", about); err != nil {
		return err
	}
	if err := g.tellOrganizers(ctx, tx, v.Entity, "appointment-cancelled", about, a.Participant); err != nil {
		return err
	}
	if err := g.audit(ctx, tx, by, "appointment.cancelled", "appointment:"+a.ID, map[string]any{"event": v.ID}); err != nil {
		return err
	}
	return g.announce(ctx, tx, v.Client, eventCancelled, map[string]any{"event_id": v.ID, "appointment_id": a.ID, "entity_id": v.Entity, "code": v.Code})
}

// leave ends every appointment that a participant still has ahead, at one
// entity or at all of them. Bookings go as a whole: a window without a person,
// or a person without a window, is none.
func (g *block) leave(ctx context.Context, tx pgx.Tx, by blockapi.Who, participant, entity, why string) error {
	if err := lock(ctx, tx, participant); err != nil {
		return err
	}
	ahead, err := many[appointment](ctx, tx, `SELECT `+appointmentColumns+appointmentTables+`WHERE x.participant_id = $1 AND ($2 = '' OR v.entity_id::text = $2) AND x.cancelled_at IS NULL AND v.cancelled_at IS NULL AND v.ends_at > now() ORDER BY v.id`, participant, entity)
	if err != nil {
		return err
	}
	for _, a := range ahead {
		v, err := g.changeable(ctx, tx, "", a.Event)
		if err != nil {
			return err
		}
		if v.Service != nil {
			err = g.cancelEvent(ctx, tx, by, v, why)
		} else {
			err = g.cancelAppointment(ctx, tx, by, v, a, why)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// attend notes who came. It may be told until a day after the event.
func (g *block) attend(ctx context.Context, tx pgx.Tx, by blockapi.Who, a appointment, status string) error {
	if status != "attended" && status != "no-show" {
		return invalid("status is attended or no-show")
	}
	v, err := g.event(ctx, tx, "", a.Event)
	if err != nil {
		return err
	}
	now := time.Now()
	if a.Status == "cancelled" || now.After(v.To.Add(24*time.Hour)) || now.Before(midnight(v.From.In(g.zone))) {
		return conflict("NOT_NOW", "who came is noted from the day of the event until a day after it")
	}
	if _, err := tx.Exec(ctx, `UPDATE appointments SET attendance = $2, attendance_at = now() WHERE id = $1`, a.ID, status); err != nil {
		return err
	}
	if err := g.log(ctx, tx, entry{Role: a.Kind, Logger: a.Participant, Entity: v.Entity, Category: "attendance", Data: "event_id:" + v.ID + ",appointment_id:" + a.ID + ",status:" + status}); err != nil {
		return err
	}
	return g.announce(ctx, tx, v.Client, eventAttendance, map[string]any{"event_id": v.ID, "appointment_id": a.ID, "entity_id": v.Entity, "status": status, "by": by.Actor})
}

// ---- The log of the block ----

type entry struct {
	ID, Role, Logger, Entity, Category, Data string
	At                                       time.Time
}

func (g *block) log(ctx context.Context, q blockapi.Execer, e entry) error {
	if e.At.IsZero() {
		e.At = time.Now()
	}
	_, err := q.Exec(ctx, `INSERT INTO logs (role, logger, entity_id, category, data, at) VALUES ($1, $2, $3, $4, $5, $6)`, e.Role, e.Logger, blocksdk.ID(e.Entity), e.Category, e.Data, e.At)
	return err
}

// flexible is a number that some systems write as text.
type flexible int

func (n *flexible) UnmarshalJSON(raw []byte) error {
	v, err := strconv.Atoi(strings.Trim(string(raw), `"`))
	if err != nil {
		return invalid("subscriber_limit is a whole number")
	}
	*n = flexible(v)
	return nil
}

func (n flexible) MarshalJSON() ([]byte, error) { return json.Marshal(strconv.Itoa(int(n))) }
