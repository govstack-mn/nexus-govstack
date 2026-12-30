// Command payments is the Payments building block, its part from people to the
// government: other systems send a bill, a person pays it at the block's page or
// at their bank, and the biller is told. README.en.md says how to run it.
package main

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // the container has no zones of its own

	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blockapi"
)

//go:embed migrations/*.sql
var migrations embed.FS

//go:embed web
var web embed.FS

//go:embed page
var page embed.FS

//go:embed openapi.json
var openAPI []byte

const (
	permBill    = "bills.manage"    // a system that bills people, for its own bills
	permCollect = "bills.collect"   // a bank: any bill by its number
	permReport  = "payments.report" // the totals of every biller
	permSettle  = "payments.settle" // the treasury: what came into its accounts, and which is whose

	eventPaid      = "bill.paid"
	eventCancelled = "bill.cancelled"
	eventExpired   = "bill.expired"
	eventSurplus   = "payment.surplus"
)

func options() blocksdk.Options {
	sql, _ := fs.Sub(migrations, "migrations")
	tab, _ := fs.Sub(web, "web")
	return blocksdk.Options{
		ID:          "mn.gerege.payments",
		Permissions: []string{permBill, permCollect, permReport, permSettle},
		Events:      []string{eventPaid, eventCancelled, eventExpired, eventSurplus, eventMerchant},
		Migrations:  sql,
		OpenAPI:     openAPI,
		Web:         tab,
	}
}

type block struct {
	blockapi.API
	config
	way       provider // nil when bills are paid at banks only
	card      provider // nil when no card is taken
	trialLock sync.Mutex
}

type config struct {
	address string // of the block, for the page's address
	zone    *time.Location
	// provider makes block.way.
	provider func(*blocksdk.Block) provider
	account  string // the treasury's, for billers that have none of their own
	trial    bool   // no real money
	cards    bool
}

func configFromEnv(env func(string) string) (config, error) {
	c := config{address: strings.TrimRight(env("PAYMENTS_ADDRESS"), "/"), zone: time.UTC}
	if u, err := url.Parse(c.address); err != nil || u.Host == "" || !webAddress(c.address) {
		return c, errors.New("PAYMENTS_ADDRESS is the https address at which people reach the block")
	}
	if name := env("PAYMENTS_TIME_ZONE"); name != "" {
		z, err := time.LoadLocation(name)
		if err != nil {
			return c, errors.New("PAYMENTS_TIME_ZONE is a name like Asia/Ulaanbaatar")
		}
		c.zone = z
	}
	// There is no default: a block that takes no real money has to be told so.
	switch name := env("PAYMENTS_PROVIDER"); name {
	case "none":
	case channelSimulated:
		slog.Warn("PAYMENTS_PROVIDER=simulated: whoever has a bill's address can mark it as paid, and no money moves")
		c.provider = func(b *blocksdk.Block) provider { return simulated{b.DB()} }
		c.trial = true
	case channelQPay:
		q, err := newQPay(env)
		if err != nil {
			return c, err
		}
		c.provider = func(*blocksdk.Block) provider { return q }
	default:
		return c, fmt.Errorf("PAYMENTS_PROVIDER is qpay, simulated or none, not %q", name)
	}
	switch name := env("PAYMENTS_CARD"); {
	case name == "":
	case name == channelSimulated && c.trial:
		c.cards = true
	default:
		return c, errors.New("PAYMENTS_CARD is simulated, with PAYMENTS_PROVIDER=simulated, or empty")
	}
	if c.account = env("PAYMENTS_ACCOUNT"); c.account != "" && !c.ours(c.account) {
		return c, errors.New("PAYMENTS_ACCOUNT: " + c.whichAccount())
	}
	return c, nil
}

// webAddress reports whether a browser or the block may be sent there.
func webAddress(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Host != "" && u.User == nil && len(raw) <= 2000 && (u.Scheme == "https" || u.Scheme == "http" && blocksdk.ForTests())
}

func main() {
	c, err := configFromEnv(os.Getenv)
	if err != nil {
		slog.Error("payments cannot start", "error", err)
		os.Exit(1)
	}
	blocksdk.Main(options(), func(b *blocksdk.Block) { setup(b, c) })
}

func setup(b *blocksdk.Block, c config) *block {
	p := &block{API: blockapi.API{Block: b}, config: c}
	if c.provider != nil {
		p.way = c.provider(b)
	}
	if c.cards {
		p.card = trialCard{simulated{b.DB()}, c.address}
	}
	r := b.Router

	r.Post("/v1/bills", p.system(permBill, p.create))
	r.Get("/v1/bills/{id}", p.system(permBill, p.show))
	r.Post("/v1/bills/{id}/cancel", p.system(permBill, p.cancel))
	r.Get("/v1/payments", p.system(permBill, p.received))
	r.Get("/v1/report", p.system(permReport, p.report))

	// The organisations that are paid.
	r.Post("/v1/merchants", p.system(permBill, p.apply))
	r.Get("/v1/merchants", p.system(permBill, p.myMerchants))
	r.Get("/v1/merchants/{number}", p.system(permBill, p.myMerchant))
	r.Get("/v1/merchants/{number}/qr", p.system(permBill, p.merchantQR))
	r.Get("/merchants/{number}", p.showMerchant)
	r.Get("/merchants/lists.json", lists)
	r.Post("/merchants/sample", p.anybody(p.sample))
	r.Post("/merchants/read", p.anybody(p.readCode))

	// The treasury's.
	r.Get("/v1/treasury/merchants", p.Route(permSettle, p.allMerchants))
	r.Post("/v1/treasury/merchants", p.Route(permSettle, p.applyFor))
	r.Post("/v1/treasury/merchants/{number}/decision", p.Route(permSettle, p.decide))
	r.Post("/v1/treasury/entries", p.system(permSettle, p.came))
	r.Get("/v1/settlement", p.system(permSettle, p.settlement))
	r.Get("/v1/billers", p.system(permSettle, p.billers))
	r.Put("/v1/billers/{code}/account", p.system(permSettle, p.setAccount))

	// GovStack's own, for banks.
	r.Get("/bills/{billId}", p.system(permCollect, p.inquiry))
	r.Post("/billTransferRequests", p.system(permCollect, p.transferred))

	// The page, which is open to whoever has a bill's address.
	r.Get("/pay/{id}", p.showPage)
	r.Get("/pay/files/{name}", pageFile)
	r.Post("/pay/{id}/status", p.visitor(p.status))
	r.Post("/pay/{id}/card", p.visitor(p.withCard))
	r.Get("/pay/{id}/card", p.showCard)
	r.Post("/pay/trial", p.trialBill)
	r.Post("/pay/{id}/simulate", p.visitor(p.simulate))
	// The provider calls here when something happened. It is only a reason to ask.
	r.Get("/changed/{id}", p.changed)

	b.Every("payments-ask", 2*time.Second, p.askDue)
	b.Every("payments-match", time.Second, p.matchDue)
	b.Every("payments-expire", 10*time.Second, p.expireDue)
	b.Every("payments-notify", time.Second, p.notifyDue)
	return p
}

type request = blockapi.Request

// system lets through a key with the permission, and says whose it is.
func (p *block) system(permission string, h func(request, blocksdk.Client) (any, error)) http.HandlerFunc {
	return p.For(permission, func(w http.ResponseWriter, r *http.Request, c blocksdk.Client) {
		p.Answer(request{Request: r, W: w, By: blockapi.Who{Actor: c.Actor()}}, func(r request) (any, error) { return h(r, c) })
	})
}
