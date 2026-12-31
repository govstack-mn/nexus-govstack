// Command scheduler is the Scheduler building block: organizations plan events,
// who takes part is known and told in time, and people book a time at an office
// themselves. README.en.md says how to run it.
package main

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"
	_ "time/tzdata" // the container has no zones of its own

	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blockapi"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/signin"
	"github.com/jackc/pgx/v5"
)

//go:embed migrations/*.sql
var migrations embed.FS

//go:embed web
var web embed.FS

//go:embed book
var book embed.FS

//go:embed openapi.json
var openAPI []byte

const (
	permManage = "scheduler.manage" // an organizer's system, for its own entities
	permAll    = "scheduler.all"    // everybody's entities, the settings and the alarms

	eventBooked     = "appointment.booked"
	eventCancelled  = "appointment.cancelled"
	eventAttendance = "appointment.attendance"
	eventAlert      = "alert.sent"
	eventFailed     = "alert.failed"
	eventAlarm      = "scheduler.alarm"
)

func options() blocksdk.Options {
	sql, _ := fs.Sub(migrations, "migrations")
	tab, _ := fs.Sub(web, "web")
	return blocksdk.Options{
		ID:          "mn.gerege.scheduler",
		Permissions: []string{permManage, permAll},
		Events:      []string{eventBooked, eventCancelled, eventAttendance, eventAlert, eventFailed, eventAlarm},
		Migrations:  sql,
		Shared:      blockapi.Tables(),
		OpenAPI:     openAPI,
		Web:         tab,
	}
}

type (
	request = blockapi.Request
	handler = blockapi.Handler
	problem = blockapi.Problem
)

var (
	invalid   = blockapi.Invalid
	conflict  = blockapi.Conflict
	forbidden = blockapi.Forbidden
	missing   = blockapi.Missing
	encode    = blockapi.Encode
)

func none(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

type config struct {
	address string // at which people reach the booking page
	zone    *time.Location
	name    string // what the page calls itself
	logo    string
	trial   bool // the page says that nothing on it is real yet
	sms     bool // Messaging has a channel for text messages

	issuer, clientID, clientSecret string // where people sign in
}

func configFromEnv(env func(string) string) (config, error) {
	c := config{address: strings.TrimRight(env("SCHEDULER_ADDRESS"), "/"), name: env("SCHEDULER_NAME"), logo: env("SCHEDULER_LOGO"),
		trial: env("SCHEDULER_TRIAL") == "true", sms: env("SCHEDULER_SMS") == "true",
		issuer: strings.TrimRight(env("SCHEDULER_SIGNIN_ISSUER"), "/"), clientID: env("SCHEDULER_SIGNIN_CLIENT_ID"), clientSecret: env("SCHEDULER_SIGNIN_CLIENT_SECRET")}
	if c.name == "" {
		c.name = "Цаг захиалга"
	}
	if !signin.WebAddress(c.address) {
		return c, errors.New("SCHEDULER_ADDRESS is the https address at which people reach the block")
	}
	if c.issuer != "" && (!signin.WebAddress(c.issuer) || c.clientID == "" || c.clientSecret == "") {
		return c, errors.New("SCHEDULER_SIGNIN_ISSUER is an https address and needs SCHEDULER_SIGNIN_CLIENT_ID and SCHEDULER_SIGNIN_CLIENT_SECRET")
	}
	zone := env("SCHEDULER_TIME_ZONE")
	if zone == "" {
		zone = "Asia/Ulaanbaatar"
	}
	z, err := time.LoadLocation(zone)
	if err != nil {
		return c, errors.New("SCHEDULER_TIME_ZONE is a name like Asia/Ulaanbaatar")
	}
	c.zone = z
	return c, nil
}

type block struct {
	blockapi.API
	config
	people *signin.Site
}

func main() {
	c, err := configFromEnv(os.Getenv)
	if err != nil {
		slog.Error("scheduler cannot start", "error", err)
		os.Exit(1)
	}
	blocksdk.Main(options(), func(b *blocksdk.Block) { setup(b, c) })
}

func setup(b *blocksdk.Block, c config) *block {
	g := &block{API: blockapi.API{Block: b, PersonHeader: "X-Scheduler-Person"}, config: c}
	g.people = &signin.Site{API: g.API, Address: c.address, Home: "/book", Name: "scheduler", Header: "X-Scheduler-Page", Scope: "openid profile", Claims: []string{"name", "email"}, Places: placeAt,
		Issuer: c.issuer, ClientID: c.clientID, ClientSecret: c.clientSecret}
	r := b.Router

	g.govstack()

	r.Get("/v1/offices", g.organizer(g.listOffices))
	r.Get("/v1/offices/{key}", g.organizer(g.showOffice))
	r.Put("/v1/offices/{key}", g.organizer(g.saveOffice))
	r.Get("/v1/offices/{key}/bookings", g.organizer(g.officeDay))
	r.Post("/v1/bookings/{id}/attendance", g.organizer(g.markAttendance))
	r.Post("/v1/bookings/{id}/cancel", g.organizer(g.cancelByOffice))
	r.Get("/v1/report", g.organizer(g.report))
	r.Post("/v1/acknowledgements", g.people.Open(g.acknowledge))
	r.Get("/v1/settings", g.Route(permAll, g.showSettings))
	r.Put("/v1/settings", g.Route(permAll, g.saveSettings))
	g.ConnectionRoutes(permAll)

	g.bookingRoutes()

	b.Every("alert_schedules", 15*time.Second, g.fire)
	b.Every("alerts", 5*time.Second, g.deliver)
	b.Every("attendance", time.Minute, g.watchAttendance)
	b.Every("metrics", time.Minute, g.measure)
	b.Every("sessions", time.Hour, g.people.Sweep)
	return g
}

type everything struct{}

// organizer lets through a system with scheduler.manage, which sees what is its
// own, one with scheduler.all and the administrators.
func (g *block) organizer(h handler) http.HandlerFunc {
	all := g.Route(permAll, func(r request) (any, error) {
		r.Request = r.WithContext(context.WithValue(r.Context(), everything{}, true))
		return h(r)
	})
	own := g.Route(permManage, h)
	return func(w http.ResponseWriter, r *http.Request) {
		key, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if key != "" && !strings.HasPrefix(key, "blk_") {
			all(w, r)
			return
		}
		if c, err := g.Authenticate(r.Context(), key); err == nil && c.Can(permAll) {
			all(w, r)
			return
		}
		own(w, r)
	}
}

// scope is whose data a request reaches: ” is everybody's.
func scope(r request) string {
	if all, _ := r.Context().Value(everything{}).(bool); all {
		return ""
	}
	return r.By.Actor
}

// owner is whose something is that this request makes.
func owner(r request) string {
	if strings.HasPrefix(r.By.Actor, "client:") {
		return r.By.Actor
	}
	return "admin"
}

// person is who did it, for the audit log.
func (g *block) audit(ctx context.Context, tx pgx.Tx, by blockapi.Who, action, target string, detail map[string]any) error {
	if by.Person != "" && strings.HasPrefix(by.Actor, "client:") {
		if detail == nil {
			detail = map[string]any{}
		}
		detail["person"] = by.Person
	}
	return blocksdk.Audit(ctx, tx, blocksdk.Entry{Actor: by.Actor, Action: action, Target: target, Detail: detail})
}
