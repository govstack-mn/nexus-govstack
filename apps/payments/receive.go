package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blockapi"
	"github.com/jackc/pgx/v5"
)

// provider is through whom people pay at the block's page: QPay is one.
type provider interface {
	name() string
	// invoice asks for a way to pay o.
	invoice(ctx context.Context, o invoiceOrder) (*invoice, error)
	// paid asks whether the money, all of it, has come. Only this is believed.
	paid(ctx context.Context, reference string, amount int64) (bool, error)
	// withdraw closes an invoice, so that it is not paid any more.
	withdraw(ctx context.Context, reference string) error
}

type invoiceOrder struct {
	payment, bill, number, description, callback string
	amount                                       int64
}

type invoice struct {
	Reference string `json:"-"`
	QR        []byte `json:"qr,omitempty"` // a PNG
	Links     []link `json:"links,omitempty"`
}

// link opens the invoice in a bank's application.
type link struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

const (
	making  = "making"
	waiting = "waiting"
	surplus = "surplus"
	dropped = "dropped"

	channelBank = "bank"
	// late is how long after a bill's end the provider is still asked.
	late = "3 days"
)

// wayOf is how a person can pay through way: the one that is open, or a new one. Nil is that
// it is being made.
func (p *block) wayOf(ctx context.Context, id string, way provider) (*invoice, error) {
	var b *bill
	var payment string
	var found *invoice
	if err := p.InTx(ctx, func(tx pgx.Tx) (err error) {
		if b, err = p.locked(ctx, tx, id); err != nil || b.State != open || b.ExpiresAt != nil && !b.ExpiresAt.After(time.Now()) {
			return err
		}
		// One that is being made for a minute was forgotten: nobody has seen it.
		if _, err := tx.Exec(ctx, `UPDATE payments SET state = 'dropped' WHERE bill_id = $1 AND channel = $2 AND state = 'making' AND created_at < now() - interval '1 minute'`, id, way.name()); err != nil {
			return err
		}
		var state string
		var shown []byte
		err = tx.QueryRow(ctx, `SELECT state, shown FROM payments WHERE bill_id = $1 AND channel = $2 AND state IN ('making', 'waiting')`, id, way.name()).Scan(&state, &shown)
		if err == nil {
			if state == making {
				return nil
			}
			found = &invoice{}
			return json.Unmarshal(shown, found)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO payments (bill_id, channel, state) VALUES ($1, $2, 'making') RETURNING id::text`, id, way.name()).Scan(&payment)
	}); err != nil || payment == "" {
		return found, err
	}
	made, err := way.invoice(ctx, invoiceOrder{payment: payment, bill: b.ID, number: b.Number, description: b.Description, callback: p.address + "/changed/" + payment, amount: b.Amount})
	// The person may have gone away; what the provider made is written down all the same.
	ctx = context.WithoutCancel(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "the provider gave no invoice", "payment", payment, "error", err)
		if _, err := p.DB().Exec(ctx, `UPDATE payments SET state = 'dropped' WHERE id = $1`, payment); err != nil {
			return nil, err
		}
		return nil, blockapi.Problem{Status: http.StatusBadGateway, Code: "PROVIDER", Message: "the provider does not answer; try again shortly"}
	}
	_, err = p.DB().Exec(ctx, `UPDATE payments SET state = 'waiting', reference = $2, shown = $3, next_at = now() + interval '30 seconds' WHERE id = $1`, payment, made.Reference, blockapi.Encode(made))
	return made, err
}

// take writes down that money came for a locked bill. What was not owed any more
// is a surplus, and has to be given back.
func (p *block) take(ctx context.Context, tx pgx.Tx, b *bill, payment, channel, actor string) error {
	state := paid
	if b.State == paid || b.State == cancelled {
		state = surplus
	}
	tag, err := tx.Exec(ctx, `UPDATE payments SET state = $2, received_at = now(), next_at = NULL WHERE id = $1 AND state = 'waiting'`, payment, state)
	if err != nil || tag.RowsAffected() == 0 {
		return err // somebody else was quicker
	}
	if state == paid {
		return errors.Join(note(ctx, tx, actor, "payment.received", b, map[string]any{"payment": payment, "channel": channel}), p.end(ctx, tx, b, paid, actor))
	}
	slog.WarnContext(ctx, "money came that was not owed", "bill", b.ID, "payment", payment)
	if err := note(ctx, tx, actor, eventSurplus, b, map[string]any{"payment": payment, "channel": channel}); err != nil {
		return err
	}
	return p.Publish(ctx, tx, b.client, eventSurplus, map[string]any{"id": b.ID, "number": b.Number, "reference": b.Reference, "amount": b.Amount, "currency": b.Currency, "payment": payment})
}

// ask asks the provider about one payment.
func (p *block) ask(ctx context.Context, payment string) error {
	var id, state, reference, channel string
	var amount int64
	var withdrawn bool
	err := p.DB().QueryRow(ctx, `SELECT b.id::text, b.state, b.amount, y.reference, y.channel, y.withdrawn FROM payments y JOIN bills b ON b.id = y.bill_id WHERE y.id = $1 AND y.state = 'waiting'`,
		payment).Scan(&id, &state, &amount, &reference, &channel, &withdrawn)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	way := p.through(channel)
	if way == nil {
		return errors.New("the provider " + channel + " is not set any more")
	}
	if state != open && !withdrawn {
		// It fails when somebody has just paid, so the question comes next all the same.
		if err := way.withdraw(ctx, reference); err != nil {
			slog.WarnContext(ctx, "an invoice was not withdrawn", "payment", payment, "error", err)
		} else if _, err := p.DB().Exec(ctx, `UPDATE payments SET withdrawn = true WHERE id = $1`, payment); err != nil {
			return err
		}
	}
	came, err := way.paid(ctx, reference, amount)
	if err != nil || !came {
		return err
	}
	return p.InTx(ctx, func(tx pgx.Tx) error {
		b, err := p.locked(ctx, tx, id)
		if err != nil {
			return err
		}
		return p.take(ctx, tx, b, payment, channel, itself)
	})
}

// through is the provider of a channel, nil when it is not set.
func (p *block) through(channel string) provider {
	for _, way := range []provider{p.way, p.card} {
		if way != nil && way.name() == channel {
			return way
		}
	}
	return nil
}

// askAbout asks about a bill's open payments, unless they were asked within pause.
func (p *block) askAbout(ctx context.Context, id string, pause time.Duration) error {
	rows, err := p.DB().Query(ctx, `UPDATE payments SET asked_at = now() WHERE bill_id = $1 AND state = 'waiting' AND (asked_at IS NULL OR asked_at <= now() - make_interval(secs => $2)) RETURNING id::text`,
		blocksdk.ID(id), pause.Seconds())
	if err != nil {
		return err
	}
	waiting, err := pgx.CollectRows(rows, pgx.RowTo[string])
	for _, payment := range waiting {
		err = errors.Join(err, p.ask(ctx, payment))
	}
	return err
}

// askDue asks about what waits, ever less often: people close the page before
// their bank has finished.
func (p *block) askDue(ctx context.Context) error {
	for range 20 {
		var payment string
		err := p.DB().QueryRow(ctx, `UPDATE payments SET asked_at = now(), next_at = now() + least(greatest(interval '30 seconds', (now() - created_at) / 4), interval '1 hour')
			WHERE id = (SELECT id FROM payments WHERE next_at <= now() AND state = 'waiting' ORDER BY next_at LIMIT 1 FOR UPDATE SKIP LOCKED) RETURNING id::text`).Scan(&payment)
		if errors.Is(err, pgx.ErrNoRows) {
			break
		}
		if err != nil {
			return err
		}
		if err := p.ask(ctx, payment); err != nil {
			slog.WarnContext(ctx, "a payment was not asked about", "payment", payment, "error", err)
		}
	}
	_, err := p.DB().Exec(ctx, `UPDATE payments y SET state = 'dropped', next_at = NULL FROM bills b WHERE b.id = y.bill_id AND y.state = 'waiting' AND b.closed_at < now() - $1::interval`, late)
	return err
}

func (p *block) changed(w http.ResponseWriter, r *http.Request) {
	if _, err := p.DB().Exec(r.Context(), `UPDATE payments SET next_at = now() WHERE id = $1 AND state = 'waiting'`, blocksdk.ID(chi.URLParam(r, "id"))); err != nil {
		blocksdk.Broken(w, r, err)
		return
	}
	w.WriteHeader(http.StatusOK) // QPay takes nothing else for an answer
}

// bare is a failed call without its address, in which there may be a secret.
func bare(err error) error {
	var wrapped *url.Error
	if errors.As(err, &wrapped) {
		return wrapped.Err
	}
	return err
}
