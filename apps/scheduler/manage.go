package main

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blockapi"
	"github.com/jackc/pgx/v5"
)

// An office is an entity that people book a time at: its windows are resources,
// their hours affiliations, and a booking is an event with a window and a
// person. The whole office is written at once, so that a script can keep it.

type office struct {
	Key       string       `json:"key"`
	Name      string       `json:"name"`
	NameEn    string       `json:"nameEn"`
	Category  string       `json:"category"`
	Address   string       `json:"address"`
	AddressEn string       `json:"addressEn"`
	Phone     string       `json:"phone"`
	Email     string       `json:"email"`
	Website   string       `json:"website"`
	Open      bool         `json:"open"` // people see it and can book
	Organizer officePerson `json:"organizer"`
	Windows   []window     `json:"windows"`
	Services  []service    `json:"services"`
	Closures  []closure    `json:"closures"`
	Cancel    bool         `json:"cancelAffected,omitempty"`
	ID        string       `json:"id,omitempty"`
}

type officePerson struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Phone string `json:"phone"`
}

type window struct {
	Key    string     `json:"key"`
	Name   string     `json:"name"`
	NameEn string     `json:"nameEn"`
	Hours  []dayTimes `json:"hours"`
	id     string
	shifts []shift
}

type dayTimes struct {
	Day  int    `json:"day"` // Monday is 1
	From string `json:"from"`
	To   string `json:"to"`
}

type service struct {
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	NameEn      string   `json:"nameEn"`
	About       string   `json:"about"`
	AboutEn     string   `json:"aboutEn"`
	Bring       []string `json:"bring"` // what to have along
	BringEn     []string `json:"bringEn"`
	Minutes     int      `json:"minutes"`
	NoticeHours int      `json:"noticeHours"` // before which nobody can book
	DaysAhead   int      `json:"daysAhead"`
	PerPerson   int      `json:"perPerson"` // bookings ahead that one person can have
	Windows     []string `json:"windows"`   // that do it; all of them, when empty
	id          string
}

type closure struct {
	Day    string `json:"day"`
	Reason string `json:"reason"`
}

var officeKey = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,48}[a-z0-9])?$`)

func (o *office) check() error {
	if o.Category == "" {
		o.Category = "office"
	}
	seen := map[string]bool{}
	for i := range o.Windows {
		w := &o.Windows[i]
		w.Name = strings.TrimSpace(w.Name)
		if !officeKey.MatchString(w.Key) || seen[w.Key] || w.Key == organizer || w.Name == "" || !short(w.Name, 100) || !short(w.NameEn, 100) {
			return invalid("every window has a key of its own, in small Latin letters and digits, and a name")
		}
		seen[w.Key] = true
		w.shifts = make([]shift, len(w.Hours))
		for j, h := range w.Hours {
			from, err1 := minutes(h.From)
			to, err2 := minutes(h.To)
			if err1 != nil || err2 != nil {
				return invalid("hours are from and to, like 09:00")
			}
			w.shifts[j] = shift{h.Day, from, to}
		}
		if err := checkHours(w.shifts); err != nil {
			return err
		}
	}
	keys := map[string]bool{}
	for i := range o.Services {
		s := &o.Services[i]
		s.Name = strings.TrimSpace(s.Name)
		if s.PerPerson == 0 {
			s.PerPerson = 1
		}
		if s.DaysAhead == 0 {
			s.DaysAhead = 30
		}
		switch {
		case !officeKey.MatchString(s.Key) || keys[s.Key]:
			return invalid("every service has a key of its own, in small Latin letters and digits")
		case s.Name == "" || !short(s.Name, 200) || !short(s.NameEn, 200) || !short(s.About, 1000) || !short(s.AboutEn, 1000) || len(s.Bring) > 20 || len(s.BringEn) > 20:
			return invalid("a service has a name of at most 200 characters, about of at most 1000 and at most 20 things to bring")
		case s.Minutes < 5 || s.Minutes > 480:
			return invalid("a service takes between 5 and 480 minutes")
		case s.NoticeHours < 0 || s.NoticeHours > 720 || s.DaysAhead < 1 || s.DaysAhead > 180 || s.PerPerson < 1 || s.PerPerson > 10:
			return invalid("noticeHours is at most 720, daysAhead at most 180 and perPerson at most 10")
		}
		for _, w := range s.Windows {
			if !seen[w] {
				return invalid("the service " + s.Key + " names a window that is not there: " + w)
			}
		}
		keys[s.Key] = true
	}
	for _, c := range o.Closures {
		if _, err := time.Parse(time.DateOnly, c.Day); err != nil || !short(c.Reason, 200) {
			return invalid("a closure is a day like 2027-07-11, with a reason of at most 200 characters")
		}
	}
	if len(o.Windows) > 200 || len(o.Services) > 200 || len(o.Closures) > 400 {
		return invalid("an office has at most 200 windows, 200 services and 400 closures")
	}
	return nil
}

func (g *block) officeOf(r request) (entity, error) {
	return one[entity](r.Context(), g.DB(), "office", `SELECT `+entityColumns+` FROM entities WHERE key = $1 AND deleted_at IS NULL AND ($2 = '' OR client = $2)`, r.Param("key"), scope(r))
}

func (g *block) listOffices(r request) (any, error) {
	all, err := many[entity](r.Context(), g.DB(), `SELECT `+entityColumns+` FROM entities WHERE key IS NOT NULL AND deleted_at IS NULL AND ($1 = '' OR client = $1) ORDER BY name`, scope(r))
	if err != nil {
		return nil, err
	}
	out := make([]office, len(all))
	for i, n := range all {
		if out[i], err = g.whole(r.Context(), n); err != nil {
			return nil, err
		}
	}
	return map[string]any{"offices": out}, nil
}

func (g *block) showOffice(r request) (any, error) {
	n, err := g.officeOf(r)
	if err != nil {
		return nil, err
	}
	return g.whole(r.Context(), n)
}

// windowsOf are the windows of an office, by their names.
func (g *block) windowsOf(ctx context.Context, q blockapi.Querier, entity string) ([]window, error) {
	type row struct {
		ID, Key string
		Sealed  []byte
		Hours   []shift
	}
	all, err := many[row](ctx, q, `SELECT p.id::text, p.key, p.contact, a.hours FROM affiliations a JOIN participants p ON p.id = a.resource_id WHERE a.entity_id = $1 AND a.deleted_at IS NULL AND a.category = 'window' AND p.key IS NOT NULL ORDER BY p.id`, entity)
	if err != nil {
		return nil, err
	}
	out := make([]window, len(all))
	for i, a := range all {
		var c contact
		if err := g.Unseal(a.Sealed, "participant:"+a.ID, &c); err != nil {
			return nil, err
		}
		out[i] = window{Key: a.Key, Name: c.Name, NameEn: c.NameEn, id: a.ID, shifts: a.Hours, Hours: []dayTimes{}}
		for _, h := range a.Hours {
			out[i].Hours = append(out[i].Hours, dayTimes{h.Day, clockText(h.From), clockText(h.To)})
		}
	}
	return out, nil
}

func (g *block) servicesOf(ctx context.Context, q blockapi.Querier, entity string) ([]service, error) {
	rows, err := q.Query(ctx, `SELECT id::text, data FROM services WHERE entity_id = $1 AND enabled ORDER BY position`, entity)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (s service, err error) {
		var id string
		err = row.Scan(&id, &s)
		s.id = id
		return s, err
	})
}

func (g *block) whole(ctx context.Context, n entity) (office, error) {
	o := office{ID: n.ID, Key: *n.Key, Name: n.Name, NameEn: n.NameEn, Category: n.Category, Address: n.Address, AddressEn: n.AddrEn, Phone: n.Phone, Email: n.Email, Website: n.Website, Open: n.Open}
	var err error
	if o.Windows, err = g.windowsOf(ctx, g.DB(), n.ID); err != nil {
		return o, err
	}
	if o.Services, err = g.servicesOf(ctx, g.DB(), n.ID); err != nil {
		return o, err
	}
	if o.Closures, err = many[closure](ctx, g.DB(), `SELECT to_char(day, 'YYYY-MM-DD'), reason FROM closures WHERE entity_id = $1 AND day >= $2 ORDER BY day`, n.ID, g.today()); err != nil {
		return o, err
	}
	if p, err := g.organizerOf(ctx, g.DB(), n.ID); err == nil {
		o.Organizer = officePerson{p.Contact.Name, p.Contact.Email, p.Contact.Phone}
	} else if !isMissing(err) {
		return o, err
	}
	return o, nil
}

func (g *block) today() string { return time.Now().In(g.zone).Format(time.DateOnly) }

func isMissing(err error) bool {
	p, is := err.(problem) //nolint:errorlint // blockapi gives it as it is
	return is && p.Status == 404
}

// organizerOf is the one that the office itself names.
func (g *block) organizerOf(ctx context.Context, q blockapi.Querier, entity string) (participant, error) {
	return g.opened(one[participant](ctx, q, "organizer", `SELECT p.id::text, p.client, p.kind, p.key, p.category, p.contact FROM affiliations a JOIN participants p ON p.id = a.resource_id
		WHERE a.entity_id = $1 AND a.category = '`+organizer+`' AND a.deleted_at IS NULL AND p.key = '`+organizer+`'`, entity))
}

func (g *block) saveOffice(r request) (any, error) {
	var o office
	if err := r.Read(&o); err != nil {
		return nil, err
	}
	key := r.Param("key")
	if !officeKey.MatchString(key) || o.Key != "" && o.Key != key {
		return nil, invalid("the key of an office is small Latin letters, digits and hyphens, and the one in the address")
	}
	if err := o.check(); err != nil {
		return nil, err
	}
	var saved entity
	err := g.InTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 4))`, key); err != nil {
			return err
		}
		n, err := one[entity](ctx, tx, "office", `SELECT `+entityColumns+` FROM entities WHERE key = $1`, key)
		switch {
		case isMissing(err):
			n = entity{Client: owner(r), Key: &key}
		case err != nil:
			return err
		case scope(r) != "" && scope(r) != n.Client:
			return conflict("TAKEN", "another system has an office of this key")
		}
		n.Name, n.NameEn, n.Category, n.Phone, n.Email, n.Website, n.Address, n.AddrEn, n.Open = o.Name, o.NameEn, o.Category, o.Phone, o.Email, o.Website, o.Address, o.AddressEn, o.Open
		if err := n.check(); err != nil {
			return err
		}
		if n.ID, err = g.saveEntity(ctx, tx, n); err != nil {
			return err
		}
		if err := g.saveOrganizer(ctx, tx, n, o.Organizer); err != nil {
			return err
		}
		affected, err := g.saveWindows(r, tx, n, o)
		if err != nil {
			return err
		}
		if err := saveServices(ctx, tx, n.ID, o.Services); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM closures WHERE entity_id = $1 AND day >= $2`, n.ID, g.today()); err != nil {
			return err
		}
		for _, c := range o.Closures {
			if _, err := tx.Exec(ctx, `INSERT INTO closures (entity_id, day, reason) VALUES ($1, $2, $3) ON CONFLICT (entity_id, day) DO UPDATE SET reason = $3`, n.ID, c.Day, c.Reason); err != nil {
				return err
			}
		}
		if err := g.settle(r, tx, n.ID, o, affected); err != nil {
			return err
		}
		saved = n
		return g.audit(ctx, tx, r.By, "office.saved", "office:"+key, map[string]any{"windows": len(o.Windows), "services": len(o.Services), "open": o.Open})
	})
	if err != nil {
		return nil, err
	}
	return g.whole(r.Context(), saved)
}

func (g *block) saveOrganizer(ctx context.Context, tx pgx.Tx, n entity, who officePerson) error {
	c := contact{Name: who.Name, Email: who.Email, Phone: who.Phone}
	if err := c.check(); err != nil || c.Email == "" {
		return invalid("the organizer, who hears of what is cancelled, has a name and an email")
	}
	p, err := g.organizerOf(ctx, tx, n.ID)
	if err == nil {
		return g.setContact(ctx, tx, p.ID, organizer, c)
	}
	if !isMissing(err) {
		return err
	}
	key := organizer
	id, err := g.addParticipant(ctx, tx, n.Client, resource, organizer, c, &key, nil)
	if err != nil {
		return err
	}
	always := make([]shift, 7)
	for i := range always {
		always[i] = shift{i + 1, 0, 24 * 60}
	}
	_, err = g.affiliate(ctx, tx, affiliation{Entity: n.ID, Resource: id, Category: organizer, Hours: always})
	return err
}

// saveWindows answers the bookings of the windows that are no longer there.
func (g *block) saveWindows(r request, tx pgx.Tx, n entity, o office) (map[string]bool, error) {
	ctx := r.Context()
	old, err := g.windowsOf(ctx, tx, n.ID)
	if err != nil {
		return nil, err
	}
	all := make([]string, len(old))
	for i, w := range old {
		all[i] = w.id
	}
	if err := lock(ctx, tx, all...); err != nil {
		return nil, err
	}
	for i := range o.Windows {
		w := &o.Windows[i]
		c := contact{Name: w.Name, NameEn: w.NameEn}
		if at := slices.IndexFunc(old, func(b window) bool { return b.Key == w.Key }); at >= 0 {
			w.id = old[at].id
			if err := g.setContact(ctx, tx, w.id, "window", c); err != nil {
				return nil, err
			}
			if _, err := tx.Exec(ctx, `UPDATE affiliations SET hours = $3 WHERE resource_id = $1 AND entity_id = $2 AND deleted_at IS NULL`, w.id, n.ID, w.shifts); err != nil {
				return nil, err
			}
			continue
		}
		if w.id, err = g.addParticipant(ctx, tx, n.Client, resource, "window", c, &w.Key, nil); err != nil {
			return nil, err
		}
		if _, err := g.affiliate(ctx, tx, affiliation{Entity: n.ID, Resource: w.id, Category: "window", Hours: w.shifts}); err != nil {
			return nil, err
		}
	}
	gone := map[string]bool{}
	for _, w := range old {
		if !slices.ContainsFunc(o.Windows, func(b window) bool { return b.Key == w.Key }) {
			gone[w.id] = true
		}
	}
	return gone, nil
}

func saveServices(ctx context.Context, tx pgx.Tx, entity string, all []service) error {
	if _, err := tx.Exec(ctx, `UPDATE services SET enabled = false WHERE entity_id = $1`, entity); err != nil {
		return err
	}
	for i, s := range all {
		if _, err := tx.Exec(ctx, `INSERT INTO services (entity_id, key, data, position) VALUES ($1, $2, $3, $4) ON CONFLICT (entity_id, key) DO UPDATE SET data = $3, position = $4, enabled = true`, entity, s.Key, s, i); err != nil {
			return err
		}
	}
	return nil
}

// settle looks at every booking ahead: one that the office can no longer keep
// is cancelled when the office says so, and otherwise nothing is saved.
func (g *block) settle(r request, tx pgx.Tx, entity string, o office, gone map[string]bool) error {
	ctx := r.Context()
	type ahead struct{ Event, Window string }
	all, err := many[ahead](ctx, tx, `SELECT v.id::text, x.participant_id::text FROM events v JOIN appointments x ON x.event_id = v.id AND x.cancelled_at IS NULL JOIN participants p ON p.id = x.participant_id AND p.kind = 'resource'
		WHERE v.entity_id = $1 AND v.service_id IS NOT NULL AND v.cancelled_at IS NULL AND v.starts_at > now() ORDER BY v.id FOR UPDATE OF v`, entity)
	if err != nil {
		return err
	}
	closed := map[string]string{}
	for _, c := range o.Closures {
		closed[c.Day] = c.Reason
	}
	type lost struct {
		event
		why string
	}
	var out []lost
	for _, a := range all {
		v, err := g.event(ctx, tx, "", a.Event)
		if err != nil {
			return err
		}
		why, shut := closed[v.From.In(g.zone).Format(time.DateOnly)]
		fits := false
		for _, w := range o.Windows {
			if w.id == a.Window {
				at := g.working(w.shifts, v.From, v.To)
				fits = len(at) == 1 && at[0].From.Equal(v.From) && at[0].To.Equal(v.To)
			}
		}
		if shut || !fits {
			out = append(out, lost{v, why})
		}
	}
	if len(out) > 0 && !o.Cancel {
		return problem{Status: 409, Code: "AFFECTED", Message: "people have booked a time that the office would no longer have; cancelAffected cancels those and tells them", Details: map[string]any{"bookings": len(out)}}
	}
	for _, l := range out {
		if err := g.cancelEvent(ctx, tx, r.By, l.event, l.why); err != nil {
			return err
		}
	}
	for id := range gone {
		p, err := g.participant(ctx, tx, "", resource, id)
		if err != nil {
			return err
		}
		if err := g.dismiss(ctx, tx, r.By, p); err != nil {
			return err
		}
	}
	return nil
}

// ---- The days of an office ----

type booking struct {
	ID          string    `json:"id"`
	Code        string    `json:"code"`
	Service     string    `json:"service"`
	Window      string    `json:"window"`
	Person      string    `json:"person"`
	From        time.Time `json:"from"`
	To          time.Time `json:"to"`
	Status      string    `json:"status"`
	appointment string
}

func (g *block) bookings(ctx context.Context, q blockapi.Querier, where string, args ...any) ([]booking, error) {
	rows, err := q.Query(ctx, `SELECT v.id::text, v.code, s.data ->> 'name', w.id::text, w.contact, p.id::text, p.contact, v.starts_at, v.ends_at, x.id::text,
		CASE WHEN v.cancelled_at IS NOT NULL THEN 'cancelled' WHEN x.attendance <> '' THEN x.attendance WHEN now() < v.starts_at THEN 'confirmed' WHEN now() < v.ends_at THEN 'started' ELSE 'completed' END
		FROM events v JOIN entities n ON n.id = v.entity_id JOIN services s ON s.id = v.service_id
		JOIN LATERAL (SELECT y.id, y.participant_id FROM appointments y JOIN participants z ON z.id = y.participant_id AND z.kind = 'subscriber' WHERE y.event_id = v.id ORDER BY y.id DESC LIMIT 1) xi ON true JOIN appointments x ON x.id = xi.id JOIN participants p ON p.id = x.participant_id
		JOIN LATERAL (SELECT z.id, z.contact FROM appointments y JOIN participants z ON z.id = y.participant_id AND z.kind = 'resource' WHERE y.event_id = v.id ORDER BY y.id DESC LIMIT 1) w ON true `+where, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (b booking, err error) {
		var windowID, personID string
		var w, p []byte
		if err := row.Scan(&b.ID, &b.Code, &b.Service, &windowID, &w, &personID, &p, &b.From, &b.To, &b.appointment, &b.Status); err != nil {
			return b, err
		}
		b.From, b.To = b.From.In(g.zone), b.To.In(g.zone)
		var c contact
		if err := g.Unseal(w, "participant:"+windowID, &c); err != nil {
			return b, err
		}
		b.Window = c.Name
		c = contact{}
		err = g.Unseal(p, "participant:"+personID, &c)
		b.Person = c.Name
		return b, err
	})
}

func (g *block) officeDay(r request) (any, error) {
	n, err := g.officeOf(r)
	if err != nil {
		return nil, err
	}
	from, to, err := g.days(r, 1, 31)
	if err != nil {
		return nil, err
	}
	all, err := g.bookings(r.Context(), g.DB(), `WHERE v.entity_id = $1 AND v.starts_at >= $2 AND v.starts_at < $3 ORDER BY v.starts_at, v.id LIMIT 2000`, n.ID, from, to)
	return map[string]any{"bookings": all}, err
}

// ofOffice is a booking by its id, for the office that it is at.
func (g *block) ofOffice(r request) (booking, error) {
	all, err := g.bookings(r.Context(), g.DB(), `WHERE v.id = $1 AND ($2 = '' OR n.client = $2)`, blocksdk.ID(r.Param("id")), scope(r))
	if err == nil && len(all) == 0 {
		err = missing("booking")
	}
	if err != nil {
		return booking{}, err
	}
	return all[0], nil
}

func (g *block) markAttendance(r request) (any, error) {
	var in struct {
		Status string `json:"status"`
	}
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	b, err := g.ofOffice(r)
	if err != nil {
		return nil, err
	}
	err = g.InTx(r.Context(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), `SELECT 1 FROM events WHERE id = $1 FOR UPDATE`, b.ID); err != nil {
			return err
		}
		a, err := g.appointment(r.Context(), tx, "", b.appointment)
		if err != nil {
			return err
		}
		if err := g.attend(r.Context(), tx, r.By, a, in.Status); err != nil {
			return err
		}
		return g.audit(r.Context(), tx, r.By, "booking.attendance", "event:"+b.ID, map[string]any{"status": in.Status})
	})
	b.Status = in.Status
	return b, err
}

func (g *block) cancelByOffice(r request) (any, error) {
	var in struct {
		Reason string `json:"reason"`
	}
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	if in.Reason = strings.TrimSpace(in.Reason); in.Reason == "" || !short(in.Reason, 300) {
		return nil, invalid("the reason, which the person reads, is between 1 and 300 characters")
	}
	b, err := g.ofOffice(r)
	if err != nil {
		return nil, err
	}
	err = g.InTx(r.Context(), func(tx pgx.Tx) error {
		v, err := g.changeable(r.Context(), tx, scope(r), b.ID)
		if err != nil {
			return err
		}
		return g.cancelEvent(r.Context(), tx, r.By, v, in.Reason)
	})
	b.Status = "cancelled"
	return b, err
}
