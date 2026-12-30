package main

import (
	"net/http"
	"time"

	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blockapi"
	"github.com/jackc/pgx/v5"
)

// day is the one that is asked about, from its beginning to the next one's, by
// the clock of PAYMENTS_TIME_ZONE.
func (p *block) day(r *http.Request) (from, to time.Time, err error) {
	from, err = time.ParseInLocation(time.DateOnly, r.URL.Query().Get("day"), p.zone)
	if err != nil {
		return from, to, blockapi.Invalid("day is a date like 2026-12-31")
	}
	return from, from.AddDate(0, 0, 1), nil
}

type receipt struct {
	ID         string    `json:"id"`
	Bill       string    `json:"bill"`
	Number     string    `json:"number"`
	Reference  string    `json:"reference"` // the biller's
	Amount     int64     `json:"amount"`
	Currency   string    `json:"currency"`
	Channel    string    `json:"channel"`
	ChannelRef string    `json:"channelReference"`
	State      string    `json:"state"` // paid, or surplus: to be given back
	ReceivedAt time.Time `json:"receivedAt"`
	// SettledAt is when the treasury had it; nil is that it has not said so yet.
	SettledAt *time.Time `json:"settledAt"`
}

const receipts = 1000

// received are a day's payments of a biller's bills, to hold against its books.
func (p *block) received(r request, c blocksdk.Client) (any, error) {
	from, to, err := p.day(r.Request)
	if err != nil {
		return nil, err
	}
	rows, err := p.DB().Query(r.Context(), `SELECT y.id::text, b.id::text, b.number, b.reference, b.amount, b.currency, y.channel, y.reference, y.state, y.received_at, t.booked_at
		FROM payments y JOIN bills b ON b.id = y.bill_id LEFT JOIN treasury_entries t ON t.payment_id = y.id WHERE b.client_id = $1 AND y.received_at >= $2 AND y.received_at < $3
		AND ($4 = '' OR (y.received_at, y.id) > (SELECT received_at, id FROM payments WHERE id = $5)) ORDER BY y.received_at, y.id LIMIT $6`,
		c.ID, from, to, r.URL.Query().Get("after"), blocksdk.ID(r.URL.Query().Get("after")), receipts)
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[receipt])
	next := ""
	if len(all) == receipts {
		next = all[len(all)-1].ID
	}
	return map[string]any{"payments": all, "next": next}, err
}

type total struct {
	Biller  string `json:"biller"`
	Name    string `json:"name"`
	Channel string `json:"channel"`
	State   string `json:"state"`
	Count   int64  `json:"count"`
	Amount  int64  `json:"amount"`
}

// report is what each biller was paid in a day, and through whom.
func (p *block) report(r request, _ blocksdk.Client) (any, error) {
	from, to, err := p.day(r.Request)
	if err != nil {
		return nil, err
	}
	rows, err := p.DB().Query(r.Context(), `SELECT i.code::text, c.name, y.channel, y.state, count(*), sum(b.amount)::bigint
		FROM payments y JOIN bills b ON b.id = y.bill_id JOIN billers i ON i.client_id = b.client_id JOIN block_clients c ON c.id = b.client_id
		WHERE y.received_at >= $1 AND y.received_at < $2 GROUP BY 1, 2, 3, 4 ORDER BY 1, 3, 4`, from, to)
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[total])
	return map[string]any{"totals": all}, err
}
