package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/signin"

	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blockapi"
	"github.com/jackc/pgx/v5"
)

// GovStack's API of the Scheduler: nine things, each with /new, /modifications,
// /list_details and a deletion. A request is JSON in the parameter qry. What the
// document has in one way for one thing and in another for the next is taken
// either way.

type thing struct {
	name   string
	create func(r request, tx pgx.Tx, details json.RawMessage) (string, error)
	change func(r request, tx pgx.Tx, id string, details json.RawMessage) error
	remove func(r request, tx pgx.Tx, id string) error
	list   func(r request, filter json.RawMessage, offset int) ([]item, error)
}

type item struct {
	id      string
	details any
}

// page is how many are answered at a time; offset leads on.
const page = 500

func (g *block) govstack() {
	things := []thing{
		{"event", g.newEvent, g.changeEvent, g.removeEvent, g.listEvents},
		{"appointment", g.newAppointment, g.changeAppointment, g.removeAppointment, g.listAppointments},
		{"entity", g.newEntity, g.changeEntity, g.removeEntity, g.listEntities},
		{"resource", g.newParticipant(resource), g.changeParticipant(resource), g.removeParticipant(resource), g.listParticipants(resource)},
		{"subscriber", g.newParticipant(subscriber), g.changeParticipant(subscriber), g.removeParticipant(subscriber), g.listParticipants(subscriber)},
		{"message", g.newMessage, g.changeMessage, g.removeMessage, g.listMessages},
		{"affiliation", g.newAffiliation, g.changeAffiliation, g.removeAffiliation, g.listAffiliations},
		{"alert_schedule", g.newAlertSchedule, g.changeAlertSchedule, g.removeAlertSchedule, g.listAlertSchedules},
		{"log", g.newLog, logStays, func(r request, tx pgx.Tx, id string) error { return logStays(r, tx, id, nil) }, g.listLogs},
	}
	for _, t := range things {
		at := "/" + t.name
		g.Router.Post(at+"/new", g.organizer(asked(func(r request) (any, error) {
			_, details, err := query(r, t.name)
			if err != nil {
				return nil, err
			}
			var id string
			err = g.InTx(r.Context(), func(tx pgx.Tx) error {
				var err error
				if id, err = t.create(r, tx, details); err != nil {
					return err
				}
				return g.audit(r.Context(), tx, r.By, t.name+".created", t.name+":"+id, nil)
			})
			if strings.Contains(id, "[") { // appointments name their events too
				return id, err
			}
			return t.name + "_id:" + strings.ReplaceAll(id, ",", ","+t.name+"_id:"), err
		})))
		g.Router.Put(at+"/modifications", g.organizer(asked(func(r request) (any, error) {
			_, details, err := query(r, t.name)
			if err != nil {
				return nil, err
			}
			id := r.URL.Query().Get(t.name + "_id")
			return map[string]string{t.name + "_id": id}, g.InTx(r.Context(), func(tx pgx.Tx) error {
				if err := t.change(r, tx, id, details); err != nil {
					return err
				}
				return g.audit(r.Context(), tx, r.By, t.name+".changed", t.name+":"+id, nil)
			})
		})))
		g.Router.Delete(at, g.organizer(asked(func(r request) (any, error) {
			id := r.URL.Query().Get(t.name + "_id")
			return map[string]string{t.name + "_id": id}, g.InTx(r.Context(), func(tx pgx.Tx) error {
				if err := t.remove(r, tx, id); err != nil {
					return err
				}
				return g.audit(r.Context(), tx, r.By, t.name+".deleted", t.name+":"+id, nil)
			})
		})))
		g.Router.Get(at+"/list_details", g.organizer(asked(func(r request) (any, error) {
			q, filter, err := query(r, t.name)
			if err != nil {
				return nil, err
			}
			offset, err := strconv.Atoi("0" + r.URL.Query().Get("offset"))
			if err != nil {
				return nil, invalid("offset is a number")
			}
			found, err := t.list(r, filter, offset)
			if err != nil {
				return nil, err
			}
			return answer(t.name, found, q[t.name+"_details_required"])
		})))
	}
	g.Router.Get("/resource/availability", g.organizer(asked(g.availability)))
}

// asked is what every request of GovStack's API has: requestor_id says who at
// the calling system asks. request_token is not looked at: what a key may do is
// known here, and a secret does not belong in an address.
func asked(h handler) handler {
	return func(r request) (any, error) {
		who := r.URL.Query().Get("requestor_id")
		if who == "" || !short(who, 200) {
			return nil, invalid("requestor_id says who at your system asks, in at most 200 characters")
		}
		if r.By.Person == "" {
			r.By.Person = who
		}
		return h(r)
	}
}

// query reads qry, from the address as in GovStack's document or from the body,
// and the one part of it that the operation is about.
func query(r request, name string) (map[string]json.RawMessage, json.RawMessage, error) {
	raw := []byte(r.URL.Query().Get("qry"))
	if len(raw) == 0 {
		var err error
		if raw, err = io.ReadAll(r.Body); err != nil {
			return nil, nil, blockapi.BadBody(err)
		}
	}
	q := map[string]json.RawMessage{}
	if len(raw) > 0 && json.Unmarshal(raw, &q) != nil {
		return nil, nil, invalid("qry is a JSON object")
	}
	for _, k := range slices.Sorted(maps.Keys(q)) {
		if k == "details" || k == name+"_details" || k == name+"_filter" || k == "free_resource_filter" {
			return q, q[k], nil
		}
		if k != name+"_details_required" {
			return nil, nil, invalid("qry has " + k + ", which this address does not take")
		}
	}
	return q, nil, nil
}

func read(raw json.RawMessage, dst any) error {
	if len(raw) == 0 {
		return invalid("qry has no details")
	}
	return readFilter(raw, dst)
}

func readFilter(raw json.RawMessage, dst any) error {
	if len(raw) == 0 {
		return nil
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	err := d.Decode(dst)
	var p problem
	if err == nil || errors.As(err, &p) {
		return err
	}
	return invalid("qry is not what this address takes: " + strings.TrimPrefix(err.Error(), "json: "))
}

// answer is the list, each with the details that were asked for, or all.
func answer(name string, found []item, required json.RawMessage) (any, error) {
	want := map[string]bool{}
	if len(required) > 0 && json.Unmarshal(required, &want) != nil {
		return nil, invalid(name + "_details_required says true or false of each detail")
	}
	out := make([]map[string]any, len(found))
	for i, f := range found {
		details := f.details
		if len(want) > 0 {
			all := map[string]json.RawMessage{}
			if err := json.Unmarshal(encode(f.details), &all); err != nil {
				return nil, err
			}
			maps.DeleteFunc(all, func(k string, _ json.RawMessage) bool {
				return !want[k] && (!want["period"] || k != "from" && k != "to")
			})
			details = all
		}
		out[i] = map[string]any{name + "_id": f.id, "details": details}
	}
	return out, nil
}

func set[T any](to *T, from *T) {
	if from != nil {
		*to = *from
	}
}

// ids is one id or a list of them.
type ids []string

func (i *ids) UnmarshalJSON(raw []byte) error {
	var single string
	if json.Unmarshal(raw, &single) == nil {
		if single != "" {
			*i = ids{single}
		}
		return nil
	}
	var all []string
	if err := json.Unmarshal(raw, &all); err != nil {
		return invalid("an id is text, or a list of texts")
	}
	*i = slices.DeleteFunc(all, func(s string) bool { return s == "" })
	return nil
}

func (i ids) list() []string { return append([]string{}, i...) }

// moment is a time. One without a zone is the block's own.
type moment struct{ time.Time }

var zoneOfMoments = time.UTC // set once, when the block starts

func (m *moment) UnmarshalJSON(raw []byte) error {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return invalid("a time is text like 2027-03-01T09:00:00")
	}
	if s == "" {
		return nil
	}
	var err error
	if m.Time, err = time.Parse(time.RFC3339, s); err != nil {
		if m.Time, err = time.ParseInLocation("2006-01-02T15:04:05", s, zoneOfMoments); err != nil {
			return invalid("a time is like 2027-03-01T09:00:00, with or without a zone")
		}
	}
	return nil
}

func (m moment) MarshalJSON() ([]byte, error) {
	return json.Marshal(m.In(zoneOfMoments).Format(time.RFC3339))
}

// at is for a filter: nil when nothing was asked.
func (m moment) at() *time.Time {
	if m.IsZero() {
		return nil
	}
	return &m.Time
}

// ---- Entities ----

type entityDetails struct {
	Category *string `json:"category"`
	Name     *string `json:"name"`
	Phone    *string `json:"phone"`
	Email    *string `json:"email"`
	Website  *string `json:"website"`
}

func (d entityDetails) onto(n *entity) error {
	set(&n.Category, d.Category)
	set(&n.Name, d.Name)
	set(&n.Phone, d.Phone)
	set(&n.Email, d.Email)
	set(&n.Website, d.Website)
	return n.check()
}

func (n *entity) check() error {
	n.Name, n.Category = strings.TrimSpace(n.Name), strings.TrimSpace(n.Category)
	switch {
	case n.Name == "" || !short(n.Name, 300) || !short(n.NameEn, 300):
		return invalid("name is between 1 and 300 characters")
	case n.Category == "" || !short(n.Category, 100):
		return invalid("category is between 1 and 100 characters")
	case n.Phone != "" && !phoneNumber.MatchString(n.Phone):
		return invalid("phone is digits, with the country's code after a +")
	case n.Email != "" && !mailbox(n.Email):
		return invalid("email is not an address")
	case n.Website != "" && !signin.WebAddress(n.Website):
		return invalid("website is an https address")
	case !short(n.Address, 500) || !short(n.AddrEn, 500):
		return invalid("an address is at most 500 characters")
	}
	return nil
}

func (g *block) saveEntity(ctx context.Context, tx pgx.Tx, n entity) (string, error) {
	var same string
	err := tx.QueryRow(ctx, `SELECT id::text FROM entities WHERE client = $1 AND lower(name) = lower($2) AND deleted_at IS NULL AND id::text <> $3`, n.Client, n.Name, n.ID).Scan(&same)
	if err == nil {
		return "", problem{Status: 409, Code: "REGISTERED", Message: "an entity of this name is registered already", Details: map[string]any{"entity_id": same}}
	}
	if !none(err) {
		return "", err
	}
	if n.ID == "" {
		err = tx.QueryRow(ctx, `INSERT INTO entities (client, key, name, name_en, category, phone, email, website, address, address_en, open) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) RETURNING id::text`,
			n.Client, n.Key, n.Name, n.NameEn, n.Category, n.Phone, n.Email, n.Website, n.Address, n.AddrEn, n.Open).Scan(&n.ID)
		return n.ID, err
	}
	_, err = tx.Exec(ctx, `UPDATE entities SET name = $2, name_en = $3, category = $4, phone = $5, email = $6, website = $7, address = $8, address_en = $9, open = $10 WHERE id = $1`,
		n.ID, n.Name, n.NameEn, n.Category, n.Phone, n.Email, n.Website, n.Address, n.AddrEn, n.Open)
	return n.ID, err
}

func (g *block) newEntity(r request, tx pgx.Tx, raw json.RawMessage) (string, error) {
	var d entityDetails
	n := entity{Client: owner(r)}
	if err := read(raw, &d); err != nil {
		return "", err
	}
	if err := d.onto(&n); err != nil {
		return "", err
	}
	return g.saveEntity(r.Context(), tx, n)
}

func (g *block) changeEntity(r request, tx pgx.Tx, id string, raw json.RawMessage) error {
	var d entityDetails
	n, err := g.entity(r.Context(), tx, scope(r), id)
	if err != nil {
		return err
	}
	if err := read(raw, &d); err != nil {
		return err
	}
	if err := d.onto(&n); err != nil {
		return err
	}
	_, err = g.saveEntity(r.Context(), tx, n)
	return err
}

func (g *block) removeEntity(r request, tx pgx.Tx, id string) error {
	n, err := g.entity(r.Context(), tx, scope(r), id)
	if err != nil {
		return err
	}
	ahead, err := many[event](r.Context(), tx, `SELECT `+eventColumns+eventTables+`WHERE v.entity_id = $1 AND v.cancelled_at IS NULL AND v.ends_at > now() ORDER BY v.id FOR UPDATE OF v`, n.ID)
	if err != nil {
		return err
	}
	for _, v := range ahead {
		if err := g.cancelEvent(r.Context(), tx, r.By, v, ""); err != nil {
			return err
		}
	}
	for _, sql := range []string{`UPDATE affiliations SET deleted_at = now() WHERE entity_id = $1 AND deleted_at IS NULL`, `UPDATE messages SET deleted_at = now() WHERE entity_id = $1 AND deleted_at IS NULL`,
		`UPDATE entities SET deleted_at = now(), key = NULL, open = false WHERE id = $1`} {
		if _, err := tx.Exec(r.Context(), sql, n.ID); err != nil {
			return err
		}
	}
	return nil
}

func (g *block) listEntities(r request, raw json.RawMessage, offset int) ([]item, error) {
	var f struct {
		ID ids `json:"entity_id"`
		entityDetails
	}
	if err := readFilter(raw, &f); err != nil {
		return nil, err
	}
	all, err := many[entity](r.Context(), g.DB(), `SELECT `+entityColumns+` FROM entities WHERE deleted_at IS NULL AND ($1 = '' OR client = $1) AND ($2::text[] = '{}' OR id::text = ANY ($2))
		AND ($3::text IS NULL OR lower(category) = lower($3)) AND ($4::text IS NULL OR name ILIKE '%' || $4 || '%') AND ($5::text IS NULL OR phone = $5) AND ($6::text IS NULL OR lower(email) = lower($6)) AND ($7::text IS NULL OR website = $7)
		ORDER BY id LIMIT $8 OFFSET $9`, scope(r), f.ID.list(), f.Category, f.Name, f.Phone, f.Email, f.Website, page, offset)
	out := make([]item, len(all))
	for i, n := range all {
		out[i] = item{n.ID, entityDetails{&n.Category, &n.Name, &n.Phone, &n.Email, &n.Website}}
	}
	return out, err
}

// ---- Resources and subscribers ----

type participantDetails struct {
	Name     *string `json:"name"`
	Category *string `json:"category"`
	Phone    *string `json:"phone"`
	Email    *string `json:"email"`
	URL      *string `json:"alert_url"`
	Prefers  *string `json:"alert_preference"`
	Poll     *string `json:"status_poll_url"`
}

func (d participantDetails) onto(p *participant) {
	set(&p.Contact.Name, d.Name)
	set(&p.Category, d.Category)
	set(&p.Contact.Phone, d.Phone)
	set(&p.Contact.Email, d.Email)
	set(&p.Contact.URL, d.URL)
	set(&p.Contact.Prefers, d.Prefers)
	set(&p.Contact.Poll, d.Poll)
}

func (g *block) newParticipant(kind string) func(request, pgx.Tx, json.RawMessage) (string, error) {
	return func(r request, tx pgx.Tx, raw json.RawMessage) (string, error) {
		var d participantDetails
		var p participant
		if err := read(raw, &d); err != nil {
			return "", err
		}
		d.onto(&p)
		if p.Contact.Phone == "" && p.Contact.Email == "" && p.Contact.URL == "" {
			return "", invalid("a " + kind + " has a phone, an email or an alert_url")
		}
		id, err := g.addParticipant(r.Context(), tx, owner(r), kind, p.Category, p.Contact, nil, nil)
		if err != nil {
			return "", err
		}
		return id, g.tell(r.Context(), tx, id, "registered", about{Subject: id})
	}
}

func (g *block) changeParticipant(kind string) func(request, pgx.Tx, string, json.RawMessage) error {
	return func(r request, tx pgx.Tx, id string, raw json.RawMessage) error {
		var d participantDetails
		if err := read(raw, &d); err != nil {
			return err
		}
		p, err := g.participant(r.Context(), tx, scope(r), kind, id)
		if err != nil {
			return err
		}
		d.onto(&p)
		if d.Prefers == nil {
			p.Contact.Prefers = "" // follows what is there now
		}
		if err := p.Contact.check(); err != nil {
			return err
		}
		if p.Category = strings.TrimSpace(p.Category); p.Category == "" || !short(p.Category, 100) {
			return invalid("category is between 1 and 100 characters")
		}
		return g.setContact(r.Context(), tx, p.ID, p.Category, p.Contact)
	}
}

func (g *block) removeParticipant(kind string) func(request, pgx.Tx, string) error {
	return func(r request, tx pgx.Tx, id string) error {
		p, err := g.participant(r.Context(), tx, scope(r), kind, id)
		if err != nil {
			return err
		}
		return g.dismiss(r.Context(), tx, r.By, p)
	}
}

// dismiss ends what a participant has ahead, says so, and forgets the contact.
func (g *block) dismiss(ctx context.Context, tx pgx.Tx, by blockapi.Who, p participant) error {
	if err := g.leave(ctx, tx, by, p.ID, "", ""); err != nil {
		return err
	}
	if err := g.tell(ctx, tx, p.ID, "removed", about{Subject: p.ID}); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `UPDATE affiliations SET deleted_at = now() WHERE resource_id = $1 AND deleted_at IS NULL RETURNING entity_id::text`, p.ID)
	if err != nil {
		return err
	}
	at, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for _, n := range at {
		if err := g.tellOrganizers(ctx, tx, n, "resource-removed", about{Subject: p.ID}); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, `UPDATE participants SET deleted_at = now(), key = NULL, person_print = NULL, name_print = NULL, phone_print = NULL, email_print = NULL, polls = false, contact = $2 WHERE id = $1`,
		p.ID, g.Seal(encode(contact{Name: "—"}), "participant:"+p.ID))
	return err
}

func (g *block) listParticipants(kind string) func(request, json.RawMessage, int) ([]item, error) {
	return func(r request, raw json.RawMessage, offset int) ([]item, error) {
		var f struct {
			Resource   ids `json:"resource_id"`
			Subscriber ids `json:"subscriber_id"`
			participantDetails
		}
		if err := readFilter(raw, &f); err != nil {
			return nil, err
		}
		var c contact
		(&participantDetails{Name: f.Name, Phone: f.Phone, Email: f.Email}).ontoContact(&c)
		if f.URL != nil || f.Prefers != nil || f.Poll != nil {
			return nil, invalid("contacts are kept sealed: search by the id, the category, or the whole name, phone or email")
		}
		all, err := many[participant](r.Context(), g.DB(), `SELECT `+participantColumns+` FROM participants WHERE deleted_at IS NULL AND kind = $1 AND ($2 = '' OR client = $2) AND ($3::text[] = '{}' OR id::text = ANY ($3))
			AND ($4::text IS NULL OR lower(category) = lower($4)) AND ($5::bytea IS NULL OR name_print = $5) AND ($6::bytea IS NULL OR phone_print = $6) AND ($7::bytea IS NULL OR email_print = $7) ORDER BY id LIMIT $8 OFFSET $9`,
			kind, scope(r), append(f.Resource, f.Subscriber...).list(), f.Category, g.print("name", c.Name), g.print("phone", c.Phone), g.print("email", c.Email), page, offset)
		if err != nil {
			return nil, err
		}
		out := make([]item, len(all))
		for i, p := range all {
			if p, err = g.opened(p, nil); err != nil {
				return nil, err
			}
			c := p.Contact
			out[i] = item{p.ID, participantDetails{&c.Name, &p.Category, &c.Phone, &c.Email, &c.URL, &c.Prefers, &c.Poll}}
		}
		return out, nil
	}
}

func (d *participantDetails) ontoContact(c *contact) {
	set(&c.Name, d.Name)
	set(&c.Phone, d.Phone)
	set(&c.Email, d.Email)
}

// ---- Affiliations ----

type dayHours struct {
	Day  string `json:"day_of_week"`
	From string `json:"start_time"`
	To   string `json:"end_time"`
}

var days = []string{"monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"}

func shifts(in []dayHours) ([]shift, error) {
	out := make([]shift, len(in))
	for i, h := range in {
		day := slices.Index(days, strings.ToLower(strings.TrimSpace(h.Day)))
		from, err1 := minutes(h.From)
		to, err2 := minutes(h.To)
		if day < 0 || err1 != nil || err2 != nil {
			return nil, invalid("work_days_hours has a day_of_week like monday, a start_time and an end_time like 09:00:00")
		}
		out[i] = shift{day + 1, from, to}
	}
	return out, nil
}

func minutes(s string) (int, error) {
	if s == "24:00" || s == "24:00:00" {
		return 24 * 60, nil
	}
	t, err := time.Parse(time.TimeOnly, s)
	if err != nil {
		t, err = time.Parse("15:04", s)
	}
	return t.Hour()*60 + t.Minute(), err
}

func clockText(m int) string {
	return strconv.Itoa(m / 600)[:1] + strconv.Itoa(m/60%10) + ":" + strconv.Itoa(m%60/10) + strconv.Itoa(m%10)
}

type affiliationDetails struct {
	Resource *string     `json:"resource_id"`
	Entity   *string     `json:"entity_id"`
	Category *string     `json:"resource_category"`
	Hours    *[]dayHours `json:"work_days_hours"`
}

func (g *block) newAffiliation(r request, tx pgx.Tx, raw json.RawMessage) (string, error) {
	var d affiliationDetails
	if err := read(raw, &d); err != nil {
		return "", err
	}
	if d.Resource == nil || d.Entity == nil || d.Hours == nil {
		return "", invalid("an affiliation has a resource_id, an entity_id and work_days_hours")
	}
	n, err := g.entity(r.Context(), tx, scope(r), *d.Entity)
	if err != nil {
		return "", err
	}
	p, err := g.participant(r.Context(), tx, scope(r), resource, *d.Resource)
	if err != nil {
		return "", err
	}
	a := affiliation{Entity: n.ID, Resource: p.ID, Category: p.Category}
	set(&a.Category, d.Category)
	if a.Hours, err = shifts(*d.Hours); err != nil {
		return "", err
	}
	return g.affiliate(r.Context(), tx, a)
}

func (g *block) affiliation(ctx context.Context, tx pgx.Tx, scope, id string) (affiliation, error) {
	return one[affiliation](ctx, tx, "affiliation", `SELECT `+affiliationColumns+` FROM affiliations a JOIN entities n ON n.id = a.entity_id WHERE a.id = $1 AND a.deleted_at IS NULL AND ($2 = '' OR n.client = $2)`, blocksdk.ID(id), scope)
}

func (g *block) changeAffiliation(r request, tx pgx.Tx, id string, raw json.RawMessage) error {
	var d affiliationDetails
	if err := read(raw, &d); err != nil {
		return err
	}
	a, err := g.affiliation(r.Context(), tx, scope(r), id)
	if err != nil {
		return err
	}
	if d.Resource != nil && *d.Resource != a.Resource || d.Entity != nil && *d.Entity != a.Entity {
		return conflict("FIXED", "an affiliation stays between the same two: make another one")
	}
	set(&a.Category, d.Category)
	if d.Hours != nil {
		if a.Hours, err = shifts(*d.Hours); err != nil {
			return err
		}
	}
	if _, err := g.affiliate(r.Context(), tx, a); err != nil {
		return err
	}
	return g.stillFits(r.Context(), tx, a.Resource, a.Entity)
}

// stillFits is whether what a resource has ahead at an entity lies inside its
// hours, which have just been changed.
func (g *block) stillFits(ctx context.Context, tx pgx.Tx, id, entity string) error {
	out, err := g.outside(ctx, tx, id, entity)
	if err == nil && len(out) > 0 {
		return problem{Status: 409, Code: "AFFECTED", Message: "events ahead would be outside the new hours", Details: map[string]any{"events": out}}
	}
	return err
}

func (g *block) outside(ctx context.Context, tx pgx.Tx, id, entity string) ([]string, error) {
	hours, err := g.hoursAt(ctx, tx, id, entity)
	if err != nil {
		return nil, err
	}
	ahead, err := many[event](ctx, tx, `SELECT `+eventColumns+eventTables+`JOIN appointments x ON x.event_id = v.id WHERE x.participant_id = $1 AND x.cancelled_at IS NULL AND v.entity_id = $2 AND v.starts_at > now()`, id, entity)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, v := range ahead {
		if at := g.working(hours, v.From, v.To); len(at) != 1 || !at[0].From.Equal(v.From) || !at[0].To.Equal(v.To) {
			out = append(out, v.ID)
		}
	}
	return out, nil
}

func (g *block) removeAffiliation(r request, tx pgx.Tx, id string) error {
	a, err := g.affiliation(r.Context(), tx, scope(r), id)
	if err != nil {
		return err
	}
	return g.part(r.Context(), tx, r.By, a)
}

// part ends an affiliation and what the resource had ahead there.
func (g *block) part(ctx context.Context, tx pgx.Tx, by blockapi.Who, a affiliation) error {
	if err := g.leave(ctx, tx, by, a.Resource, a.Entity, ""); err != nil {
		return err
	}
	// Before it is gone: an organizer who leaves hears of it as the resource.
	if err := g.tellOrganizers(ctx, tx, a.Entity, "affiliation-removed", about{Subject: a.Resource}, a.Resource); err != nil {
		return err
	}
	if err := g.tell(ctx, tx, a.Resource, "affiliation-removed", about{Entity: a.Entity, Subject: a.Resource}); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE affiliations SET deleted_at = now() WHERE id = $1`, a.ID)
	return err
}

func (g *block) listAffiliations(r request, raw json.RawMessage, offset int) ([]item, error) {
	var f struct {
		ID       ids     `json:"affiliation_id"`
		Resource ids     `json:"resource_id"`
		Entity   ids     `json:"entity_id"`
		Category *string `json:"category"`
		From     moment  `json:"from"`
		To       moment  `json:"to"`
	}
	if err := readFilter(raw, &f); err != nil {
		return nil, err
	}
	all, err := many[affiliation](r.Context(), g.DB(), `SELECT `+affiliationColumns+` FROM affiliations a JOIN entities n ON n.id = a.entity_id WHERE a.deleted_at IS NULL AND ($1 = '' OR n.client = $1)
		AND ($2::text[] = '{}' OR a.id::text = ANY ($2)) AND ($3::text[] = '{}' OR a.resource_id::text = ANY ($3)) AND ($4::text[] = '{}' OR a.entity_id::text = ANY ($4)) AND ($5::text IS NULL OR lower(a.category) = lower($5))
		ORDER BY a.id LIMIT $6 OFFSET $7`, scope(r), f.ID.list(), f.Resource.list(), f.Entity.list(), f.Category, page, offset)
	if err != nil {
		return nil, err
	}
	out := []item{}
	for _, a := range all {
		if !f.From.IsZero() && !f.To.IsZero() && (f.To.Sub(f.From.Time) > 400*24*time.Hour || len(g.working(a.Hours, f.From.Time, f.To.Time)) == 0) {
			continue // works at no time in between
		}
		hours := make([]dayHours, len(a.Hours))
		for i, h := range a.Hours {
			hours[i] = dayHours{days[h.Day-1], clockText(h.From) + ":00", clockText(h.To) + ":00"}
		}
		out = append(out, item{a.ID, affiliationDetails{&a.Resource, &a.Entity, &a.Category, &hours}})
	}
	return out, nil
}

// availability is when resources are free, inside their hours at an entity.
func (g *block) availability(r request) (any, error) {
	_, raw, err := query(r, "resource")
	if err != nil {
		return nil, err
	}
	var f struct {
		Category *string `json:"category"`
		Entity   ids     `json:"entity_id"`
		Resource ids     `json:"resource_id"`
		From     moment  `json:"from"`
		To       moment  `json:"to"`
	}
	if err := readFilter(raw, &f); err != nil {
		return nil, err
	}
	if !f.From.Before(f.To.Time) || f.To.Sub(f.From.Time) > 93*24*time.Hour {
		return nil, invalid("free_resource_filter has a from and a later to, at most 93 days apart")
	}
	all, err := many[affiliation](r.Context(), g.DB(), `SELECT `+affiliationColumns+` FROM affiliations a JOIN entities n ON n.id = a.entity_id JOIN participants p ON p.id = a.resource_id WHERE a.deleted_at IS NULL AND ($1 = '' OR n.client = $1)
		AND ($2::text[] = '{}' OR a.entity_id::text = ANY ($2)) AND ($3::text[] = '{}' OR a.resource_id::text = ANY ($3)) AND ($4::text IS NULL OR lower($4) IN (lower(a.category), lower(p.category))) ORDER BY a.resource_id, a.id LIMIT $5`,
		scope(r), f.Entity.list(), f.Resource.list(), f.Category, page)
	if err != nil {
		return nil, err
	}
	type free struct {
		ID    string   `json:"resource_id"`
		Name  string   `json:"resource_name"`
		Slots []string `json:"free_slots"`
	}
	out := []*free{}
	for _, a := range all {
		busy, err := g.busy(r.Context(), g.DB(), a.Resource, f.From.Time, f.To.Time)
		if err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].ID != a.Resource {
			p, err := g.participant(r.Context(), g.DB(), "", resource, a.Resource)
			if err != nil {
				return nil, err
			}
			out = append(out, &free{a.Resource, p.Contact.Name, []string{}})
		}
		last := out[len(out)-1]
		for _, s := range without(g.working(a.Hours, f.From.Time, f.To.Time), busy) {
			last.Slots = append(last.Slots, s.From.In(g.zone).Format(time.RFC3339)+"to"+s.To.In(g.zone).Format(time.RFC3339))
		}
	}
	for _, o := range out {
		slices.Sort(o.Slots)
	}
	return out, nil
}

// busy is when a participant has something, in order.
func (g *block) busy(ctx context.Context, q blockapi.Querier, participant string, from, to time.Time) ([]span, error) {
	return many[span](ctx, q, `SELECT v.starts_at, v.ends_at FROM appointments x JOIN events v ON v.id = x.event_id WHERE x.participant_id = $1 AND x.cancelled_at IS NULL AND v.starts_at < $3 AND v.ends_at > $2 ORDER BY 1`, participant, from, to)
}

// ---- Events ----

type venue struct {
	Building string `json:"building,omitempty"`
	Street   string `json:"street,omitempty"`
	Area     string `json:"area,omitempty"`
	City     string `json:"city,omitempty"`
	State    string `json:"state,omitempty"`
	Country  string `json:"country,omitempty"`
	Lat      string `json:"lat,omitempty"`
	Long     string `json:"long,omitempty"`
}

type eventDetails struct {
	Name        *string   `json:"name"`
	Description *string   `json:"description"`
	Category    *string   `json:"category"`
	Entity      *string   `json:"host_entity_id"`
	Slots       []slot    `json:"slots,omitempty"`
	From        *moment   `json:"from"`
	To          *moment   `json:"to"`
	Deadline    *moment   `json:"deadline"`
	Limit       *flexible `json:"subscriber_limit"`
	Terms       *string   `json:"terms"`
	Status      *string   `json:"status"`
	Venue       *venue    `json:"venue"`
}

type slot struct {
	From moment `json:"from"`
	To   moment `json:"to"`
}

func (d eventDetails) onto(v *event) {
	set(&v.Name, d.Name)
	set(&v.Description, d.Description)
	set(&v.Category, d.Category)
	set(&v.Terms, d.Terms)
	if d.From != nil {
		v.From = d.From.Time
	}
	if d.To != nil {
		v.To = d.To.Time
	}
	if d.Deadline != nil {
		v.Deadline = d.Deadline.at()
	}
	if d.Limit != nil {
		n := int(*d.Limit)
		v.Limit = &n
	}
	if d.Venue != nil {
		v.Venue = encode(d.Venue)
	}
}

func (g *block) newEvent(r request, tx pgx.Tx, raw json.RawMessage) (string, error) {
	var d eventDetails
	if err := read(raw, &d); err != nil {
		return "", err
	}
	if len(d.Slots) == 0 && d.From != nil && d.To != nil {
		d.Slots = []slot{{*d.From, *d.To}}
	}
	if d.Entity == nil || len(d.Slots) == 0 || len(d.Slots) > 100 {
		return "", invalid("an event has a host_entity_id and between 1 and 100 slots")
	}
	if d.Status != nil && *d.Status != "open" && *d.Status != "pending" {
		return "", invalid("a new event is open; its status follows from the clock and from who comes")
	}
	n, err := g.entity(r.Context(), tx, scope(r), *d.Entity)
	if err != nil {
		return "", err
	}
	var has bool
	if err := tx.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM affiliations WHERE entity_id = $1 AND category = '`+organizer+`' AND deleted_at IS NULL)`, n.ID).Scan(&has); err != nil {
		return "", err
	}
	if !has {
		return "", conflict("NO_ORGANIZER", "nobody answers for the entity's events: affiliate a resource with the resource_category organizer first")
	}
	var made []string
	for _, s := range d.Slots {
		v := event{Entity: n.ID}
		d.onto(&v)
		v.From, v.To = s.From.Time, s.To.Time
		id, err := g.saveEvent(r.Context(), tx, v)
		if err != nil {
			return "", err
		}
		made = append(made, id)
	}
	return strings.Join(made, ","), nil
}

func (g *block) changeEvent(r request, tx pgx.Tx, id string, raw json.RawMessage) error {
	var d eventDetails
	if err := read(raw, &d); err != nil {
		return err
	}
	v, err := g.event(r.Context(), tx, scope(r), id)
	if err != nil {
		return err
	}
	if v.Service != nil {
		return conflict("BOOKED", "somebody booked this at an office: it is moved or cancelled there")
	}
	// Participants are locked before events. Whoever comes in between is
	// found below.
	in, err := many[appointment](r.Context(), tx, `SELECT `+appointmentColumns+appointmentTables+`WHERE x.event_id = $1 AND x.cancelled_at IS NULL`, blocksdk.ID(id))
	if err != nil {
		return err
	}
	people := make([]string, len(in))
	for i, a := range in {
		people[i] = a.Participant
	}
	if err := lock(r.Context(), tx, people...); err != nil {
		return err
	}
	if v, err = g.changeable(r.Context(), tx, scope(r), id); err != nil {
		return err
	}
	switch {
	case d.Entity != nil && *d.Entity != v.Entity:
		return conflict("FIXED", "an event stays with its entity")
	case len(d.Slots) > 0:
		return invalid("an event that is there has a from and a to, not slots")
	case d.Status != nil && *d.Status == "cancelled":
		return g.cancelEvent(r.Context(), tx, r.By, v, "")
	case d.Status != nil && *d.Status != v.Status && *d.Status != "open":
		return invalid("status can be set to cancelled; the others follow from the clock and from who comes")
	}
	was := v
	d.onto(&v)
	if _, err := g.saveEvent(r.Context(), tx, v); err != nil {
		return err
	}
	now, err := many[appointment](r.Context(), tx, `SELECT `+appointmentColumns+appointmentTables+`WHERE x.event_id = $1 AND x.cancelled_at IS NULL`, v.ID)
	if err != nil {
		return err
	}
	subscribers := 0
	moved := !was.From.Equal(v.From) || !was.To.Equal(v.To)
	for _, a := range now {
		if a.Kind == subscriber {
			subscribers++
		}
		if !moved {
			continue
		}
		if !slices.Contains(people, a.Participant) {
			return conflict("CHANGED", "somebody joined the event just now: try again")
		}
		p, err := g.participant(r.Context(), tx, "", "", a.Participant)
		if err != nil {
			return err
		}
		if err := g.fits(r.Context(), tx, v, p, a.Exclusive, a.ID); err != nil {
			return err
		}
		about := aboutEvent(v)
		about.Appointment = a.ID
		if err := g.tell(r.Context(), tx, a.Participant, "moved", about); err != nil {
			return err
		}
	}
	if v.Limit != nil && subscribers > *v.Limit {
		return conflict("FULL", "more subscribers than that are in the event already")
	}
	return nil
}

func (g *block) removeEvent(r request, tx pgx.Tx, id string) error {
	v, err := g.changeable(r.Context(), tx, scope(r), id)
	if err != nil {
		return err
	}
	return g.cancelEvent(r.Context(), tx, r.By, v, "")
}

func (g *block) listEvents(r request, raw json.RawMessage, offset int) ([]item, error) {
	var f struct {
		ID          ids       `json:"event_id"`
		Name        *string   `json:"name"`
		Description *string   `json:"description"`
		Category    *string   `json:"category"`
		Entity      ids       `json:"host_entity_id"`
		Limit       *flexible `json:"subscriber_limit"`
		Terms       *string   `json:"terms"`
		From        moment    `json:"from"`
		To          moment    `json:"to"`
		Venue       *venue    `json:"venue"`
		// These two are asked for by the requirements and are not in the document.
		Resource ids  `json:"resource_id"`
		Open     bool `json:"open"`
	}
	if err := readFilter(raw, &f); err != nil {
		return nil, err
	}
	at := json.RawMessage(`{}`)
	if f.Venue != nil {
		at = encode(f.Venue)
	}
	all, err := many[event](r.Context(), g.DB(), `SELECT `+eventColumns+eventTables+`WHERE ($1 = '' OR n.client = $1) AND ($2::text[] = '{}' OR v.id::text = ANY ($2)) AND ($3::text IS NULL OR v.name ILIKE '%' || $3 || '%')
		AND ($4::text IS NULL OR v.description ILIKE '%' || $4 || '%') AND ($5::text IS NULL OR lower(v.category) = lower($5)) AND ($6::text[] = '{}' OR v.entity_id::text = ANY ($6)) AND ($7::int IS NULL OR v.subscriber_limit = $7)
		AND ($8::text IS NULL OR v.terms ILIKE '%' || $8 || '%') AND ($9::timestamptz IS NULL OR v.ends_at > $9) AND ($10::timestamptz IS NULL OR v.starts_at < $10) AND v.venue @> $11
		AND ($12::text[] = '{}' OR EXISTS (SELECT 1 FROM appointments x WHERE x.event_id = v.id AND x.cancelled_at IS NULL AND x.participant_id::text = ANY ($12)))
		AND (NOT $13 OR v.cancelled_at IS NULL AND v.ends_at > now() AND (v.subscriber_limit IS NULL OR v.subscriber_limit > (SELECT count(*) FROM appointments x JOIN participants p ON p.id = x.participant_id WHERE x.event_id = v.id AND x.cancelled_at IS NULL AND p.kind = 'subscriber')))
		ORDER BY v.starts_at, v.id LIMIT $14 OFFSET $15`, scope(r), f.ID.list(), f.Name, f.Description, f.Category, f.Entity.list(), (*int)(f.Limit), f.Terms, f.From.at(), f.To.at(), at, f.Resource.list(), f.Open, page, offset)
	out := make([]item, len(all))
	for i, v := range all {
		d := eventDetails{Name: &v.Name, Description: &v.Description, Category: &v.Category, Entity: &v.Entity, From: &moment{v.From}, To: &moment{v.To}, Terms: &v.Terms, Status: &v.Status, Limit: (*flexible)(v.Limit), Venue: &venue{}}
		if v.Deadline != nil {
			d.Deadline = &moment{*v.Deadline}
		}
		if err := json.Unmarshal(v.Venue, d.Venue); err != nil {
			return nil, err
		}
		out[i] = item{v.ID, d}
	}
	return out, err
}

// ---- Appointments ----

func (g *block) newAppointment(r request, tx pgx.Tx, raw json.RawMessage) (string, error) {
	var d struct {
		Exclusive   bool   `json:"exclusive"`
		Events      ids    `json:"event_ids"`
		Event       ids    `json:"event_id"`
		Kind        string `json:"participant_type"`
		Participant string `json:"participant_id"`
		Entity      string `json:"participant_entity_id"`
	}
	if err := read(raw, &d); err != nil {
		return "", err
	}
	events := slices.Compact(slices.Sorted(slices.Values(append(d.Events, d.Event...))))
	if len(events) == 0 || len(events) > 100 {
		return "", invalid("event_ids has between 1 and 100 events")
	}
	if d.Kind != resource && d.Kind != subscriber {
		return "", invalid("participant_type is resource or subscriber")
	}
	p, err := g.participant(r.Context(), tx, scope(r), d.Kind, d.Participant)
	if err != nil {
		return "", err
	}
	if err := lock(r.Context(), tx, p.ID); err != nil {
		return "", err
	}
	var made []string
	for _, id := range events {
		v, err := g.changeable(r.Context(), tx, scope(r), id)
		if err != nil {
			return "", err
		}
		if d.Entity != "" && d.Entity != v.Entity {
			return "", conflict("NOT_AFFILIATED", "participant_entity_id is not the entity of the event")
		}
		if v.Service != nil {
			return "", conflict("BOOKED", "somebody booked this at an office, and nobody else can join")
		}
		a, err := g.enrol(r.Context(), tx, v, p, d.Exclusive)
		if err != nil {
			return "", err
		}
		if err := g.announce(r.Context(), tx, v.Client, eventBooked, map[string]any{"event_id": v.ID, "appointment_id": a, "entity_id": v.Entity}); err != nil {
			return "", err
		}
		made = append(made, "[event_id:"+v.ID+",appointment_id:"+a+"]")
	}
	return strings.Join(made, ","), nil
}

type appointmentDetails struct {
	Exclusive   *bool   `json:"exclusive"`
	Event       *string `json:"event_id"`
	Kind        *string `json:"participant_type"`
	Participant *string `json:"participant_id"`
	Status      *string `json:"status_id"`
	Entity      *string `json:"participant_entity_id"`
}

func (g *block) changeAppointment(r request, tx pgx.Tx, id string, raw json.RawMessage) error {
	var d appointmentDetails
	if err := read(raw, &d); err != nil {
		return err
	}
	a, err := g.appointment(r.Context(), tx, scope(r), id)
	if err != nil {
		return err
	}
	if d.Event != nil && *d.Event != a.Event || d.Participant != nil && *d.Participant != a.Participant || d.Kind != nil && *d.Kind != a.Kind || d.Entity != nil && *d.Entity != a.Entity {
		return conflict("FIXED", "an appointment stays between the same event and participant: cancel it and make another one")
	}
	if d.Status != nil && (*d.Status == "attended" || *d.Status == "no-show") {
		return g.attend(r.Context(), tx, r.By, a, *d.Status)
	}
	if d.Status != nil && *d.Status == "cancelled" {
		return g.removeAppointment(r, tx, id)
	}
	if d.Status != nil && *d.Status != a.Status {
		return invalid("status_id can be set to attended, no-show or cancelled")
	}
	if d.Exclusive == nil || *d.Exclusive == a.Exclusive {
		return nil
	}
	if err := lock(r.Context(), tx, a.Participant); err != nil {
		return err
	}
	v, err := g.changeable(r.Context(), tx, scope(r), a.Event)
	if err != nil {
		return err
	}
	p, err := g.participant(r.Context(), tx, "", "", a.Participant)
	if err != nil {
		return err
	}
	if err := g.fits(r.Context(), tx, v, p, *d.Exclusive, a.ID); err != nil {
		return err
	}
	_, err = tx.Exec(r.Context(), `UPDATE appointments SET exclusive = $2 WHERE id = $1`, a.ID, *d.Exclusive)
	return err
}

func (g *block) removeAppointment(r request, tx pgx.Tx, id string) error {
	a, err := g.appointment(r.Context(), tx, scope(r), id)
	if err != nil {
		return err
	}
	v, err := g.changeable(r.Context(), tx, scope(r), a.Event)
	if err != nil {
		return err
	}
	if v.Service != nil { // a booking is one thing
		return g.cancelEvent(r.Context(), tx, r.By, v, "")
	}
	return g.cancelAppointment(r.Context(), tx, r.By, v, a, "")
}

func (g *block) listAppointments(r request, raw json.RawMessage, offset int) ([]item, error) {
	var f struct {
		ID          ids     `json:"appointment_id"`
		Exclusive   *bool   `json:"exclusive"`
		Event       ids     `json:"event_id"`
		Kind        *string `json:"participant_type"`
		Participant ids     `json:"participant_id"`
		Entity      ids     `json:"participant_entity_id"`
		Status      *string `json:"status"`
		From        moment  `json:"from"`
		To          moment  `json:"to"`
	}
	if err := readFilter(raw, &f); err != nil {
		return nil, err
	}
	all, err := many[appointment](r.Context(), g.DB(), `SELECT * FROM (SELECT `+appointmentColumns+` AS status`+appointmentTables+`WHERE ($1 = '' OR n.client = $1) AND ($2::text[] = '{}' OR x.id::text = ANY ($2)) AND ($3::boolean IS NULL OR x.exclusive = $3)
		AND ($4::text[] = '{}' OR x.event_id::text = ANY ($4)) AND ($5::text IS NULL OR p.kind = $5) AND ($6::text[] = '{}' OR x.participant_id::text = ANY ($6)) AND ($7::text[] = '{}' OR x.entity_id::text = ANY ($7))
		AND ($8::timestamptz IS NULL OR v.ends_at > $8) AND ($9::timestamptz IS NULL OR v.starts_at < $9) ORDER BY v.starts_at, x.id) found WHERE $10::text IS NULL OR status = $10 LIMIT $11 OFFSET $12`,
		scope(r), f.ID.list(), f.Exclusive, f.Event.list(), f.Kind, f.Participant.list(), f.Entity.list(), f.From.at(), f.To.at(), f.Status, page, offset)
	out := make([]item, len(all))
	for i, a := range all {
		out[i] = item{a.ID, appointmentDetails{&a.Exclusive, &a.Event, &a.Kind, &a.Participant, &a.Status, &a.Entity}}
	}
	return out, err
}

// ---- Messages ----

type message struct{ ID, Entity, Category, Body string }

const messageColumns = `m.id::text, m.entity_id::text, m.category, m.body`

type messageDetails struct {
	Entity   *string `json:"entity_id"`
	Category *string `json:"category"`
	Body     *string `json:"message_body"`
}

func (d messageDetails) onto(m *message) error {
	set(&m.Category, d.Category)
	set(&m.Body, d.Body)
	if m.Category = strings.TrimSpace(m.Category); m.Category == "" || !short(m.Category, 100) || strings.TrimSpace(m.Body) == "" || !short(m.Body, 5000) {
		return invalid("a message has a category of at most 100 characters and a message_body of at most 5000")
	}
	return nil
}

func (g *block) message(ctx context.Context, tx pgx.Tx, scope, id string) (message, error) {
	return one[message](ctx, tx, "message", `SELECT `+messageColumns+` FROM messages m JOIN entities n ON n.id = m.entity_id WHERE m.id = $1 AND m.deleted_at IS NULL AND ($2 = '' OR n.client = $2)`, blocksdk.ID(id), scope)
}

func (g *block) newMessage(r request, tx pgx.Tx, raw json.RawMessage) (id string, err error) {
	var d messageDetails
	var m message
	if err := read(raw, &d); err != nil {
		return "", err
	}
	if err := d.onto(&m); err != nil {
		return "", err
	}
	set(&m.Entity, d.Entity)
	n, err := g.entity(r.Context(), tx, scope(r), m.Entity)
	if err != nil {
		return "", err
	}
	err = tx.QueryRow(r.Context(), `INSERT INTO messages (entity_id, category, body) VALUES ($1, $2, $3) RETURNING id::text`, n.ID, m.Category, m.Body).Scan(&id)
	return id, err
}

func (g *block) changeMessage(r request, tx pgx.Tx, id string, raw json.RawMessage) error {
	var d messageDetails
	if err := read(raw, &d); err != nil {
		return err
	}
	m, err := g.message(r.Context(), tx, scope(r), id)
	if err != nil {
		return err
	}
	if d.Entity != nil && *d.Entity != m.Entity {
		return conflict("FIXED", "a message stays with its entity")
	}
	if err := d.onto(&m); err != nil {
		return err
	}
	_, err = tx.Exec(r.Context(), `UPDATE messages SET category = $2, body = $3 WHERE id = $1`, m.ID, m.Category, m.Body)
	return err
}

func (g *block) removeMessage(r request, tx pgx.Tx, id string) error {
	m, err := g.message(r.Context(), tx, scope(r), id)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(r.Context(), `UPDATE messages SET deleted_at = now() WHERE id = $1`, m.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(r.Context(), `UPDATE alert_schedules SET deleted_at = now() WHERE message_id = $1 AND fired_at IS NULL AND deleted_at IS NULL`, m.ID); err != nil {
		return err
	}
	return g.tellOrganizers(r.Context(), tx, m.Entity, "message-removed", about{Subject: m.ID})
}

func (g *block) listMessages(r request, raw json.RawMessage, offset int) ([]item, error) {
	var f struct {
		ID       ids     `json:"message_id"`
		Entity   ids     `json:"entity_id"`
		Category *string `json:"category"`
		Body     *string `json:"message_body"`
	}
	if err := readFilter(raw, &f); err != nil {
		return nil, err
	}
	all, err := many[message](r.Context(), g.DB(), `SELECT `+messageColumns+` FROM messages m JOIN entities n ON n.id = m.entity_id WHERE m.deleted_at IS NULL AND ($1 = '' OR n.client = $1) AND ($2::text[] = '{}' OR m.id::text = ANY ($2))
		AND ($3::text[] = '{}' OR m.entity_id::text = ANY ($3)) AND ($4::text IS NULL OR lower(m.category) = lower($4)) AND ($5::text IS NULL OR m.body ILIKE '%' || $5 || '%') ORDER BY m.id LIMIT $6 OFFSET $7`,
		scope(r), f.ID.list(), f.Entity.list(), f.Category, f.Body, page, offset)
	out := make([]item, len(all))
	for i, m := range all {
		out[i] = item{m.ID, messageDetails{&m.Entity, &m.Category, &m.Body}}
	}
	return out, err
}

// ---- Alert schedules ----

type alertSchedule struct {
	ID, Event, Entity, Message, Target string
	At                                 time.Time
	Fired                              bool
}

const (
	scheduleColumns = `s.id::text, s.event_id::text, v.entity_id::text, s.message_id::text, s.target, s.at, s.fired_at IS NOT NULL`
	scheduleTables  = ` FROM alert_schedules s JOIN events v ON v.id = s.event_id JOIN entities n ON n.id = v.entity_id `
)

type scheduleDetails struct {
	Event   *string `json:"event_id"`
	Target  *string `json:"target_category"`
	Message *string `json:"message_id"`
	At      *moment `json:"alert_datetime"`
}

// check is for a schedule that is new or was changed: the message is of the
// entity whose event it is, and the moment is ahead.
func (g *block) checkSchedule(r request, tx pgx.Tx, s alertSchedule, entity string) error {
	m, err := g.message(r.Context(), tx, scope(r), s.Message)
	if err != nil {
		return err
	}
	switch {
	case m.Entity != entity:
		return conflict("OTHER_ENTITY", "the message is of another entity than the event")
	case s.Target != subscriber && s.Target != resource && s.Target != "both":
		return invalid("target_category is subscriber, resource or both")
	case !s.At.After(time.Now()) || s.At.After(time.Now().AddDate(3, 0, 0)):
		return invalid("alert_datetime is ahead, by at most three years")
	}
	return nil
}

func (g *block) newAlertSchedule(r request, tx pgx.Tx, raw json.RawMessage) (id string, err error) {
	var d scheduleDetails
	if err := read(raw, &d); err != nil {
		return "", err
	}
	if d.Event == nil || d.Message == nil || d.Target == nil || d.At == nil {
		return "", invalid("an alert schedule has an event_id, a message_id, a target_category and an alert_datetime")
	}
	v, err := g.changeable(r.Context(), tx, scope(r), *d.Event)
	if err != nil {
		return "", err
	}
	s := alertSchedule{Event: v.ID, Message: *d.Message, Target: *d.Target, At: d.At.Time}
	if err := g.checkSchedule(r, tx, s, v.Entity); err != nil {
		return "", err
	}
	err = tx.QueryRow(r.Context(), `INSERT INTO alert_schedules (event_id, message_id, target, at) VALUES ($1, $2, $3, $4) RETURNING id::text`, s.Event, s.Message, s.Target, s.At).Scan(&id)
	return id, err
}

func (g *block) alertSchedule(ctx context.Context, tx pgx.Tx, scope, id string) (alertSchedule, error) {
	s, err := one[alertSchedule](ctx, tx, "alert schedule", `SELECT `+scheduleColumns+scheduleTables+`WHERE s.id = $1 AND s.deleted_at IS NULL AND ($2 = '' OR n.client = $2) FOR UPDATE OF s`, blocksdk.ID(id), scope)
	if err == nil && s.Fired {
		return s, conflict("SENT", "the alert was sent already")
	}
	return s, err
}

func (g *block) changeAlertSchedule(r request, tx pgx.Tx, id string, raw json.RawMessage) error {
	var d scheduleDetails
	if err := read(raw, &d); err != nil {
		return err
	}
	s, err := g.alertSchedule(r.Context(), tx, scope(r), id)
	if err != nil {
		return err
	}
	if d.Event != nil && *d.Event != s.Event {
		return conflict("FIXED", "an alert schedule is of one event, and is not used again for another")
	}
	set(&s.Message, d.Message)
	set(&s.Target, d.Target)
	if d.At != nil {
		s.At = d.At.Time
	}
	if err := g.checkSchedule(r, tx, s, s.Entity); err != nil {
		return err
	}
	_, err = tx.Exec(r.Context(), `UPDATE alert_schedules SET message_id = $2, target = $3, at = $4 WHERE id = $1`, s.ID, s.Message, s.Target, s.At)
	return err
}

func (g *block) removeAlertSchedule(r request, tx pgx.Tx, id string) error {
	s, err := g.alertSchedule(r.Context(), tx, scope(r), id)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(r.Context(), `UPDATE alert_schedules SET deleted_at = now() WHERE id = $1`, s.ID); err != nil {
		return err
	}
	v, err := g.event(r.Context(), tx, "", s.Event)
	if err != nil {
		return err
	}
	a := aboutEvent(v)
	a.Subject = s.ID
	return g.tellOrganizers(r.Context(), tx, v.Entity, "alert-schedule-removed", a)
}

func (g *block) listAlertSchedules(r request, raw json.RawMessage, offset int) ([]item, error) {
	var f struct {
		ID      ids     `json:"alert_schedule_id"`
		Event   ids     `json:"event_id"`
		Entity  ids     `json:"entity_id"`
		Target  *string `json:"target_category"`
		Message ids     `json:"message_id"`
		From    moment  `json:"from"`
		To      moment  `json:"to"`
	}
	if err := readFilter(raw, &f); err != nil {
		return nil, err
	}
	all, err := many[alertSchedule](r.Context(), g.DB(), `SELECT `+scheduleColumns+scheduleTables+`WHERE s.deleted_at IS NULL AND ($1 = '' OR n.client = $1) AND ($2::text[] = '{}' OR s.id::text = ANY ($2)) AND ($3::text[] = '{}' OR s.event_id::text = ANY ($3))
		AND ($4::text[] = '{}' OR v.entity_id::text = ANY ($4)) AND ($5::text IS NULL OR s.target = $5) AND ($6::text[] = '{}' OR s.message_id::text = ANY ($6)) AND ($7::timestamptz IS NULL OR s.at >= $7) AND ($8::timestamptz IS NULL OR s.at < $8)
		ORDER BY s.at, s.id LIMIT $9 OFFSET $10`, scope(r), f.ID.list(), f.Event.list(), f.Entity.list(), f.Target, f.Message.list(), f.From.at(), f.To.at(), page, offset)
	out := make([]item, len(all))
	for i, s := range all {
		out[i] = item{s.ID, scheduleDetails{&s.Event, &s.Target, &s.Message, &moment{s.At}}}
	}
	return out, err
}

// ---- Logs ----

type logDetails struct {
	Role     string  `json:"logger_role"`
	Logger   string  `json:"logger_id"`
	Entity   string  `json:"entity_id"`
	Category string  `json:"log_category"`
	At       *moment `json:"datetime"`
	Data     string  `json:"log_data"`
}

// newLog keeps what a participant's system says. Attendance also changes the
// appointment: log_data names it by appointment_id, or by event_id and
// subscriber_id or resource_id, and has a status.
func (g *block) newLog(r request, tx pgx.Tx, raw json.RawMessage) (id string, err error) {
	var d logDetails
	if err := read(raw, &d); err != nil {
		return "", err
	}
	n, err := g.entity(r.Context(), tx, scope(r), d.Entity)
	if err != nil {
		return "", err
	}
	own := []string{"metrics", "alarm", "alert"}
	switch {
	case d.Role == "" || !short(d.Role, 100) || d.Logger == "" || !short(d.Logger, 200):
		return "", invalid("a log has a logger_role and a logger_id")
	case d.Category == "" || !short(d.Category, 100) || slices.Contains(own, d.Category):
		return "", invalid("log_category is of your own, and not " + strings.Join(own, ", "))
	case !short(d.Data, 5000):
		return "", invalid("log_data is at most 5000 characters")
	}
	at := time.Now()
	if d.At != nil && !d.At.IsZero() {
		at = d.At.Time
	}
	if d.Category == "attendance" {
		said := map[string]string{}
		for _, part := range strings.Split(d.Data, ",") {
			if k, v, ok := strings.Cut(part, ":"); ok {
				said[strings.TrimSpace(k)] = strings.TrimSpace(v)
			}
		}
		which := said["appointment_id"]
		if which == "" {
			if err := tx.QueryRow(r.Context(), `SELECT x.id::text FROM appointments x WHERE x.event_id = $1 AND x.participant_id = $2 AND x.cancelled_at IS NULL`,
				blocksdk.ID(said["event_id"]), blocksdk.ID(said["subscriber_id"]+said["resource_id"])).Scan(&which); err != nil && !none(err) {
				return "", err
			}
		}
		a, err := g.appointment(r.Context(), tx, scope(r), which)
		if err != nil {
			return "", err
		}
		if err := g.attend(r.Context(), tx, r.By, a, said["status"]); err != nil {
			return "", err
		}
	}
	err = tx.QueryRow(r.Context(), `INSERT INTO logs (role, logger, entity_id, category, data, at) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id::text`, d.Role, d.Logger, n.ID, d.Category, d.Data, at).Scan(&id)
	return id, err
}

// logStays: GovStack's document has addresses that change and delete a log.
// Then it would prove nothing.
func logStays(request, pgx.Tx, string, json.RawMessage) error {
	return conflict("LOG_STAYS", "what was logged is neither changed nor deleted; add another line that corrects it")
}

func (g *block) listLogs(r request, raw json.RawMessage, offset int) ([]item, error) {
	var f struct {
		ID       ids     `json:"log_id"`
		Role     *string `json:"logger_role"`
		Logger   *string `json:"logger_id"`
		Entity   ids     `json:"entity_id"`
		Category *string `json:"category"`
		From     moment  `json:"from"`
		To       moment  `json:"to"`
	}
	if err := readFilter(raw, &f); err != nil {
		return nil, err
	}
	all, err := many[entry](r.Context(), g.DB(), `SELECT l.id::text, l.role, l.logger, coalesce(l.entity_id::text, ''), l.category, l.data, l.at FROM logs l LEFT JOIN entities n ON n.id = l.entity_id WHERE ($1 = '' OR n.client = $1)
		AND ($2::text[] = '{}' OR l.id::text = ANY ($2)) AND ($3::text IS NULL OR l.role = $3) AND ($4::text IS NULL OR l.logger = $4) AND ($5::text[] = '{}' OR l.entity_id::text = ANY ($5)) AND ($6::text IS NULL OR l.category = $6)
		AND ($7::timestamptz IS NULL OR l.at >= $7) AND ($8::timestamptz IS NULL OR l.at < $8) ORDER BY l.at DESC, l.id DESC LIMIT $9 OFFSET $10`,
		scope(r), f.ID.list(), f.Role, f.Logger, f.Entity.list(), f.Category, f.From.at(), f.To.at(), page, offset)
	out := make([]item, len(all))
	for i, e := range all {
		out[i] = item{e.ID, logDetails{e.Role, e.Logger, e.Entity, e.Category, &moment{e.At}, e.Data}}
	}
	return out, err
}
