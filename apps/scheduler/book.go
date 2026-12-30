package main

import (
	"context"
	"crypto/rand"
	"io/fs"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blockapi"
	"github.com/jackc/pgx/v5"
)

// The booking page, where people take a time at an office themselves. What is
// free anybody can see; to book one signs in.

const (
	mostAhead   = 10 // bookings of one person at all offices
	mostInADay  = 20 // that one person makes, also those cancelled again
	forgetAfter = 90 * 24 * time.Hour
	people      = "people" // whose the subscribers of the page are
)

// placeAt is a place on the page that somebody comes back to after signing in.
var placeAt = regexp.MustCompile(`^(mine|[a-z0-9-]{1,50}/[a-z0-9-]{1,50}(/[0-9T:-]{10,16})?)$`)

func (g *block) bookingRoutes() {
	zoneOfMoments = g.zone
	files, _ := fs.Sub(book, "book")
	r := g.Router
	r.Get("/book", g.bookPage(files))
	served := http.StripPrefix("/book/files/", http.FileServerFS(files))
	r.Get("/book/files/{file}", func(w http.ResponseWriter, q *http.Request) {
		if name := chi.URLParam(q, "file"); !strings.HasSuffix(name, ".js") && !strings.HasSuffix(name, ".css") {
			http.NotFound(w, q)
			return
		}
		served.ServeHTTP(w, q)
	})
	r.Get("/book/sign-in", g.open(g.startSignIn))
	r.Get("/book/callback", g.open(g.finishSignIn))
	r.Post("/book/sign-out", g.personal(func(q request, _ *signedIn) (any, error) { return g.signOut(q) }))
	r.Get("/book/me", g.open(g.me))
	r.Get("/book/offices", g.open(g.openOffices))
	r.Get("/book/offices/{key}/{service}/times", g.open(g.times))
	r.Get("/book/bookings", g.personal(g.mine))
	r.Post("/book/bookings", g.personal(g.take))
	r.Post("/book/bookings/{id}/move", g.personal(g.move))
	r.Post("/book/bookings/{id}/cancel", g.personal(g.giveUp))
	r.Get("/book/bookings/{id}/calendar.ics", g.personal(g.calendar))
	g.Every("forget", 6*time.Hour, g.forget)
}

func (g *block) me(r request) (any, error) {
	who, err := g.session(r.Request)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"signedIn": who != nil, "canSignIn": g.issuer != ""}
	if who != nil {
		out["name"], out["email"] = who.Name, who.Email
	}
	return out, nil
}

func (g *block) openOffices(r request) (any, error) {
	all, err := many[entity](r.Context(), g.DB(), `SELECT `+entityColumns+` FROM entities WHERE open AND key IS NOT NULL AND deleted_at IS NULL ORDER BY name`)
	if err != nil {
		return nil, err
	}
	type offered struct {
		Key       string    `json:"key"`
		Name      string    `json:"name"`
		NameEn    string    `json:"nameEn"`
		Address   string    `json:"address"`
		AddressEn string    `json:"addressEn"`
		Phone     string    `json:"phone"`
		Services  []service `json:"services"`
	}
	out := []offered{}
	for _, n := range all {
		s, err := g.servicesOf(r.Context(), g.DB(), n.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, offered{*n.Key, n.Name, n.NameEn, n.Address, n.AddrEn, n.Phone, s})
	}
	return map[string]any{"offices": out}, nil
}

// ---- What is free ----

// at is an office and one of its services, that people can book.
type at struct {
	entity
	service service
	windows []window // that do it
}

func (g *block) at(ctx context.Context, q blockapi.Querier, office, wanted string) (at, error) {
	n, err := one[entity](ctx, q, "office", `SELECT `+entityColumns+` FROM entities WHERE key = $1 AND open AND deleted_at IS NULL`, office)
	if err != nil {
		return at{}, err
	}
	a := at{entity: n}
	services, err := g.servicesOf(ctx, q, n.ID)
	if err != nil {
		return a, err
	}
	i := slices.IndexFunc(services, func(s service) bool { return s.Key == wanted })
	if i < 0 {
		return a, missing("service")
	}
	a.service = services[i]
	all, err := g.windowsOf(ctx, q, n.ID)
	for _, w := range all {
		if len(a.service.Windows) == 0 || slices.Contains(a.service.Windows, w.Key) {
			a.windows = append(a.windows, w)
		}
	}
	return a, err
}

// free are the times between two days at which a service can begin, with the
// windows that are free then. not is a booking that is about to move.
func (g *block) free(ctx context.Context, q blockapi.Querier, a at, from, to time.Time, not string) (map[time.Time][]int, error) {
	now := time.Now()
	first := now.Add(time.Duration(a.service.NoticeHours) * time.Hour)
	if last := midnight(now.In(g.zone)).AddDate(0, 0, a.service.DaysAhead+1); to.After(last) {
		to = last
	}
	rows, err := q.Query(ctx, `SELECT to_char(day, 'YYYY-MM-DD') FROM closures WHERE entity_id = $1`, a.ID)
	if err != nil {
		return nil, err
	}
	closed, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	windows := make([]string, len(a.windows))
	for i, w := range a.windows {
		windows[i] = w.id
	}
	type taken struct {
		Window   string
		From, To time.Time
	}
	all, err := many[taken](ctx, q, `SELECT x.participant_id::text, v.starts_at, v.ends_at FROM appointments x JOIN events v ON v.id = x.event_id
		WHERE x.participant_id = ANY ($1::text[]::uuid[]) AND x.cancelled_at IS NULL AND v.starts_at < $3 AND v.ends_at > $2 AND v.id::text <> $4 ORDER BY v.starts_at`, windows, from, to, not)
	if err != nil {
		return nil, err
	}
	busy := map[string][]span{}
	for _, t := range all {
		busy[t.Window] = append(busy[t.Window], span{t.From, t.To})
	}
	out := map[time.Time][]int{}
	takes := time.Duration(a.service.Minutes) * time.Minute
	for i, w := range a.windows {
		for _, s := range g.working(w.shifts, from, to) {
			if slices.Contains(closed, s.From.Format(time.DateOnly)) {
				continue
			}
			for start := s.From; !start.Add(takes).After(s.To); start = start.Add(takes) {
				if start.Before(first) || slices.ContainsFunc(busy[w.id], func(b span) bool { return b.From.Before(start.Add(takes)) && b.To.After(start) }) {
					continue
				}
				out[start.UTC()] = append(out[start.UTC()], i)
			}
		}
	}
	return out, nil
}

// times are the free ones of two weeks from a day, or from the first day that
// has any.
func (g *block) times(r request) (any, error) {
	a, err := g.at(r.Context(), g.DB(), chi.URLParam(r.Request, "key"), chi.URLParam(r.Request, "service"))
	if err != nil {
		return nil, err
	}
	today := midnight(time.Now().In(g.zone))
	from := today
	if raw := r.URL.Query().Get("from"); raw != "" {
		if from, err = time.ParseInLocation(time.DateOnly, raw, g.zone); err != nil {
			return nil, invalid("from is a day like 2027-03-01")
		}
	}
	if from.Before(today) {
		from = today
	}
	last := today.AddDate(0, 0, a.service.DaysAhead)
	free, err := g.free(r.Context(), g.DB(), a, from, last.AddDate(0, 0, 1), "")
	if err != nil {
		return nil, err
	}
	type day struct {
		Day   string   `json:"day"`
		Times []string `json:"times"`
	}
	byDay := map[string][]string{}
	for start := range free {
		at := start.In(g.zone)
		byDay[at.Format(time.DateOnly)] = append(byDay[at.Format(time.DateOnly)], at.Format("15:04"))
	}
	days := []day{}
	for d := from; !d.After(last); d = d.AddDate(0, 0, 1) {
		key := d.Format(time.DateOnly)
		slices.Sort(byDay[key])
		days = append(days, day{key, append([]string{}, byDay[key]...)})
	}
	return map[string]any{"days": days, "minutes": a.service.Minutes}, nil
}

// ---- Bookings ----

// subscriberOf is the person as a subscriber, made when they first book, and
// locked: what one person does goes one after another.
func (g *block) subscriberOf(ctx context.Context, tx pgx.Tx, who *signedIn, email, tongue string) (participant, error) {
	print := g.Fingerprint([]byte("person:" + who.Subject))
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(encode($1, 'hex'), 5))`, print); err != nil {
		return participant{}, err
	}
	p, err := g.opened(one[participant](ctx, tx, "person", `SELECT `+participantColumns+` FROM participants WHERE person_print = $1 FOR UPDATE`, print))
	if err != nil && !isMissing(err) {
		return p, err
	}
	is := contact{Name: who.Name, Email: email, Lang: tongue}
	if is.Name == "" {
		is.Name = "—"
	}
	if err := is.check(); err != nil {
		return p, err
	}
	if p.ID == "" {
		id, err := g.addParticipant(ctx, tx, people, subscriber, "person", is, nil, print)
		return participant{ID: id, Client: people, Kind: subscriber, Category: "person", Contact: is}, err
	}
	p.Contact = is
	return p, g.setContact(ctx, tx, p.ID, p.Category, is)
}

const codeLetters = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"

func (g *block) code(ctx context.Context, tx pgx.Tx) (string, error) {
	for {
		b := make([]byte, 6)
		_, _ = rand.Read(b)
		for i := range b {
			b[i] = codeLetters[int(b[i])%len(codeLetters)]
		}
		var used bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM events WHERE code = $1)`, string(b)).Scan(&used); err != nil || !used {
			return string(b), err
		}
	}
}

// choose is a free window at that time, the one with the least to do that day.
func (g *block) choose(ctx context.Context, tx pgx.Tx, a at, start time.Time, not string) (window, error) {
	day := midnight(start.In(g.zone))
	free, err := g.free(ctx, tx, a, day, day.AddDate(0, 0, 1), not)
	if err != nil {
		return window{}, err
	}
	some := free[start.UTC()]
	if len(some) == 0 {
		return window{}, conflict("TAKEN", "this time is no longer free: choose another one")
	}
	best, least := some[0], -1
	for _, i := range some {
		all, err := g.busy(ctx, tx, a.windows[i].id, day, day.AddDate(0, 0, 1))
		if err != nil {
			return window{}, err
		}
		if least < 0 || len(all) < least {
			best, least = i, len(all)
		}
	}
	return a.windows[best], nil
}

func (a at) names(w window) (mn, en string) {
	en, wen := a.service.NameEn, w.NameEn
	if en == "" {
		en = a.service.Name
	}
	if wen == "" {
		wen = w.Name
	}
	return a.service.Name + " · " + w.Name, en + " · " + wen
}

func (g *block) start(raw string) (time.Time, error) {
	t, err := time.ParseInLocation("2006-01-02T15:04", raw, g.zone)
	if err != nil {
		return t, invalid("start is a time like 2027-03-01T09:00")
	}
	return t, nil
}

func lockWindows(ctx context.Context, tx pgx.Tx, a at) error {
	all := make([]string, len(a.windows))
	for i, w := range a.windows {
		all[i] = w.id
	}
	return lock(ctx, tx, all...)
}

func (g *block) take(r request, who *signedIn) (any, error) {
	var in struct {
		Office  string `json:"office"`
		Service string `json:"service"`
		Start   string `json:"start"`
		Email   string `json:"email"`
	}
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	start, err := g.start(in.Start)
	if err != nil {
		return nil, err
	}
	var id string
	err = g.InTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		p, err := g.subscriberOf(ctx, tx, who, strings.TrimSpace(in.Email), lang(r))
		if err != nil {
			return err
		}
		a, err := g.at(ctx, tx, in.Office, in.Service)
		if err != nil {
			return err
		}
		if err := lockWindows(ctx, tx, a); err != nil {
			return err
		}
		// Whoever waited for the lock sees what the office has become meanwhile.
		if a, err = g.at(ctx, tx, in.Office, in.Service); err != nil {
			return err
		}
		var ahead, same, today int
		if err := tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE x.cancelled_at IS NULL AND v.ends_at > now()), count(*) FILTER (WHERE x.cancelled_at IS NULL AND v.ends_at > now() AND v.service_id = $2),
			count(*) FILTER (WHERE x.created_at > now() - interval '1 day') FROM appointments x JOIN events v ON v.id = x.event_id WHERE x.participant_id = $1`, p.ID, a.service.id).Scan(&ahead, &same, &today); err != nil {
			return err
		}
		switch {
		case same >= a.service.PerPerson:
			return conflict("LIMIT", "you have a time for this service already: move it, or cancel it first")
		case ahead >= mostAhead || today >= mostInADay:
			return conflict("TOO_MANY", "you have as many bookings as one person can have")
		}
		w, err := g.choose(ctx, tx, a, start, "")
		if err != nil {
			return err
		}
		mn, en := a.names(w)
		code, err := g.code(ctx, tx)
		if err != nil {
			return err
		}
		only := 1
		v := event{Entity: a.ID, Client: a.Client, Service: &a.service.id, Code: &code, Name: mn, Description: en, Category: a.service.Key, From: start, To: start.Add(time.Duration(a.service.Minutes) * time.Minute), Limit: &only}
		if v.ID, err = g.saveEvent(ctx, tx, v); err != nil {
			return err
		}
		if _, err := g.enrol(ctx, tx, v, participant{ID: w.id, Kind: resource}, true); err != nil {
			return err
		}
		x, err := g.enrol(ctx, tx, v, p, true)
		if err != nil {
			return err
		}
		id = v.ID
		if err := g.confirm(ctx, tx, v, p.ID, x, "booked"); err != nil {
			return err
		}
		if err := g.audit(ctx, tx, r.By, "booking.made", "event:"+v.ID, map[string]any{"office": in.Office, "service": in.Service, "participant": p.ID}); err != nil {
			return err
		}
		return g.announce(ctx, tx, a.Client, eventBooked, map[string]any{"event_id": v.ID, "appointment_id": x, "entity_id": a.ID, "code": code, "service": in.Service, "from": start})
	})
	if err != nil {
		return nil, err
	}
	b, err := g.own(r.Context(), who, id)
	return blockapi.Created(b), err
}

// confirm tells the person, and again before the time comes: a day before, or
// two hours when that is too late.
func (g *block) confirm(ctx context.Context, tx pgx.Tx, v event, participant, appointment, kind string) error {
	about := aboutEvent(v)
	about.Appointment = appointment
	if err := g.tell(ctx, tx, participant, kind, about); err != nil {
		return err
	}
	left := time.Until(v.From)
	switch {
	case left > 26*time.Hour:
		about.At = v.From.Add(-24 * time.Hour)
	case left > 3*time.Hour:
		about.At = v.From.Add(-2 * time.Hour)
	default:
		return nil
	}
	return g.tell(ctx, tx, participant, "reminder", about)
}

// ownBooking is what a person sees of a booking.
type ownBooking struct {
	booking
	Office    string   `json:"office"`
	NameEn    string   `json:"officeEn"`
	Address   string   `json:"address"`
	AddressEn string   `json:"addressEn"`
	Phone     string   `json:"phone"`
	Key       string   `json:"officeKey"`
	Service   string   `json:"serviceKey"`
	Names     []string `json:"names"` // of the service and the window, in Mongolian and in English
	Bring     []string `json:"bring"`
	BringEn   []string `json:"bringEn"`
}

func (g *block) ownBookings(ctx context.Context, who *signedIn, id string) ([]ownBooking, error) {
	all, err := g.bookings(ctx, g.DB(), `WHERE p.person_print = $1 AND ($2 = '' OR v.id::text = $2) ORDER BY v.starts_at DESC LIMIT 100`, g.Fingerprint([]byte("person:"+who.Subject)), id)
	if err != nil {
		return nil, err
	}
	out := make([]ownBooking, len(all))
	for i, b := range all {
		o := ownBooking{booking: b, Names: []string{"", ""}}
		var s service
		if err := g.DB().QueryRow(ctx, `SELECT n.name, n.name_en, n.address, n.address_en, n.phone, coalesce(n.key, ''), v.category, v.name, v.description, s.data FROM events v JOIN entities n ON n.id = v.entity_id JOIN services s ON s.id = v.service_id WHERE v.id = $1`, b.ID).
			Scan(&o.Office, &o.NameEn, &o.Address, &o.AddressEn, &o.Phone, &o.Key, &o.Service, &o.Names[0], &o.Names[1], &s); err != nil {
			return nil, err
		}
		o.Bring, o.BringEn = s.Bring, s.BringEn
		out[i] = o
	}
	return out, nil
}

func (g *block) own(ctx context.Context, who *signedIn, id string) (ownBooking, error) {
	all, err := g.ownBookings(ctx, who, id)
	if err == nil && (len(all) == 0 || id == "") {
		err = missing("booking")
	}
	if err != nil {
		return ownBooking{}, err
	}
	return all[0], nil
}

func (g *block) mine(r request, who *signedIn) (any, error) {
	all, err := g.ownBookings(r.Context(), who, "")
	return map[string]any{"bookings": all}, err
}

func (g *block) move(r request, who *signedIn) (any, error) {
	var in struct {
		Start string `json:"start"`
	}
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	start, err := g.start(in.Start)
	if err != nil {
		return nil, err
	}
	b, err := g.own(r.Context(), who, chi.URLParam(r.Request, "id"))
	if err != nil {
		return nil, err
	}
	err = g.InTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		a, err := g.at(ctx, tx, b.Key, b.Service)
		if err != nil {
			return err
		}
		person, err := one[struct{ ID string }](ctx, tx, "person", `SELECT id::text FROM participants WHERE person_print = $1 FOR UPDATE`, g.Fingerprint([]byte("person:"+who.Subject)))
		if err != nil {
			return err
		}
		if err := lockWindows(ctx, tx, a); err != nil {
			return err
		}
		if a, err = g.at(ctx, tx, b.Key, b.Service); err != nil {
			return err
		}
		v, err := g.changeable(ctx, tx, "", b.ID)
		if err != nil {
			return err
		}
		if v.Status != "pending" {
			return conflict("OVER", "the time has come already")
		}
		w, err := g.choose(ctx, tx, a, start, v.ID)
		if err != nil {
			return err
		}
		v.Name, v.Description = a.names(w)
		v.From, v.To = start, start.Add(time.Duration(a.service.Minutes)*time.Minute)
		if _, err := g.saveEvent(ctx, tx, v); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE appointments x SET participant_id = $2 FROM participants p WHERE p.id = x.participant_id AND p.kind = 'resource' AND x.event_id = $1 AND x.cancelled_at IS NULL`, v.ID, w.id); err != nil {
			return err
		}
		if err := g.fits(ctx, tx, v, participant{ID: person.ID, Kind: subscriber}, true, b.appointment); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE alerts SET state = 'cancelled', content = NULL, done_at = now() WHERE appointment_id = $1 AND state = 'waiting'`, b.appointment); err != nil {
			return err
		}
		if err := g.confirm(ctx, tx, v, person.ID, b.appointment, "moved"); err != nil {
			return err
		}
		return g.audit(ctx, tx, r.By, "booking.moved", "event:"+v.ID, nil)
	})
	if err != nil {
		return nil, err
	}
	return g.own(r.Context(), who, b.ID)
}

func (g *block) giveUp(r request, who *signedIn) (any, error) {
	b, err := g.own(r.Context(), who, chi.URLParam(r.Request, "id"))
	if err != nil {
		return nil, err
	}
	if err := g.InTx(r.Context(), func(tx pgx.Tx) error {
		v, err := g.changeable(r.Context(), tx, "", b.ID)
		if err != nil {
			return err
		}
		if v.Status != "pending" {
			return conflict("OVER", "the time has come already")
		}
		return g.cancelEvent(r.Context(), tx, r.By, v, "")
	}); err != nil {
		return nil, err
	}
	return g.own(r.Context(), who, b.ID)
}

// calendar is the booking for the person's own calendar.
func (g *block) calendar(r request, who *signedIn) (any, error) {
	b, err := g.own(r.Context(), who, chi.URLParam(r.Request, "id"))
	if err != nil {
		return nil, err
	}
	if b.Status == "cancelled" {
		return nil, conflict("OVER", "the booking was cancelled")
	}
	en := 0
	if lang(r) == "en" {
		en = 1
	}
	office, address := b.Office, b.Address
	if en == 1 && b.NameEn != "" {
		office, address = b.NameEn, b.AddressEn
	}
	text := strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\r", "", "\n", `\n`).Replace
	stamp := func(t time.Time) string { return t.UTC().Format("20060102T150405Z") }
	lines := []string{"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//Gerege Nexus//Scheduler//MN", "BEGIN:VEVENT", "UID:" + b.ID, "DTSTAMP:" + stamp(time.Now()), "DTSTART:" + stamp(b.From), "DTEND:" + stamp(b.To),
		"SUMMARY:" + text(b.Names[en]), "LOCATION:" + text(strings.Trim(office+", "+address, ", ")), "DESCRIPTION:" + text(pick(lang(r), "Код", "Code")+": "+b.Code), "URL:" + g.address + "/book#/mine",
		"BEGIN:VALARM", "ACTION:DISPLAY", "DESCRIPTION:" + text(b.Names[en]), "TRIGGER:-PT2H", "END:VALARM", "END:VEVENT", "END:VCALENDAR", ""}
	for i, l := range lines {
		lines[i] = fold(l)
	}
	return blockapi.File("text/calendar; charset=utf-8", "tsag-"+b.Code+".ics", []byte(strings.Join(lines, "\r\n"))), nil
}

// fold breaks a line of a calendar after 75 bytes, never inside a letter.
func fold(l string) string {
	var out strings.Builder
	n := 0
	for _, c := range l {
		size := len(string(c))
		if n+size > 74 {
			out.WriteString("\r\n ")
			n = 1
		}
		out.WriteRune(c)
		n += size
	}
	return out.String()
}

// forget empties the name and the email of whoever has had no booking for three
// months.
func (g *block) forget(ctx context.Context) error {
	old, err := many[participant](ctx, g.DB(), `SELECT `+participantColumns+` FROM participants p WHERE client = $1 AND deleted_at IS NULL AND created_at < $2
		AND NOT EXISTS (SELECT 1 FROM appointments x JOIN events v ON v.id = x.event_id WHERE x.participant_id = p.id AND (v.ends_at > $2 OR x.created_at > $2)) LIMIT 1000`, people, time.Now().Add(-forgetAfter))
	if err != nil {
		return err
	}
	for _, p := range old {
		if _, err := g.DB().Exec(ctx, `UPDATE participants SET deleted_at = now(), person_print = NULL, name_print = NULL, phone_print = NULL, email_print = NULL, contact = $2 WHERE id = $1 AND deleted_at IS NULL
			AND NOT EXISTS (SELECT 1 FROM appointments x WHERE x.participant_id = $1 AND x.created_at > now() - interval '1 day')`, p.ID, g.Seal(encode(contact{Name: "—"}), "participant:"+p.ID)); err != nil {
			return err
		}
	}
	return nil
}
