package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blockapi"
	"github.com/jackc/pgx/v5"
)

const (
	open      = "open"
	paid      = "paid"
	cancelled = "cancelled"
	expired   = "expired"

	maxAmount = 1_000_000_000_000
)

// bill is what its biller sees of it.
type bill struct {
	ID          string     `json:"id"`
	Number      string     `json:"number"`
	Reference   string     `json:"reference"`
	Amount      int64      `json:"amount"`
	Currency    string     `json:"currency"`
	Description string     `json:"description"`
	State       string     `json:"state"`
	CreatedAt   time.Time  `json:"createdAt"`
	ExpiresAt   *time.Time `json:"expiresAt"`
	ClosedAt    *time.Time `json:"closedAt"`
	PayURL      string     `json:"payUrl"`
	Merchant    string     `json:"merchant"` // its number, or ""

	client, biller, account, returnURL, notifyURL string
	payee                                         code // what a QR code says of who is paid
}

const billFrom = `SELECT b.id::text, b.number, b.reference, b.amount, b.currency, b.description, b.state, b.created_at, b.expires_at, b.closed_at,
	b.client_id::text, coalesce(m.name, c.name), b.return_url, b.notify_url, coalesce(nullif(m.account, ''), i.account),
	coalesce(m.number, ''), coalesce(m.category, ''), coalesce(m.latin_name, ''), coalesce(m.city, ''), coalesce(m.register, '')
	FROM bills b JOIN block_clients c ON c.id = b.client_id JOIN billers i ON i.client_id = b.client_id LEFT JOIN merchants m ON m.id = b.merchant_id WHERE `

// billBy is the one bill that where, a condition, finds.
func (p *block) billBy(ctx context.Context, db blockapi.Querier, where string, args ...any) (*bill, error) {
	var b bill
	err := db.QueryRow(ctx, billFrom+where, args...).Scan(&b.ID, &b.Number, &b.Reference, &b.Amount, &b.Currency, &b.Description, &b.State, &b.CreatedAt, &b.ExpiresAt, &b.ClosedAt,
		&b.client, &b.biller, &b.returnURL, &b.notifyURL, &b.account,
		&b.Merchant, &b.payee.category, &b.payee.name, &b.payee.city, &b.payee.register)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, blockapi.Missing("bill")
	}
	if b.Merchant == "" {
		b.payee = treasury
	}
	if b.account == "" {
		b.account = p.account
	}
	b.PayURL = p.address + "/pay/" + b.ID
	return &b, err
}

// locked is the bill, which nobody else changes until tx ends. Whoever changes a
// payment too locks its bill first.
func (p *block) locked(ctx context.Context, tx pgx.Tx, id string) (*bill, error) {
	return p.billBy(ctx, tx, `b.id = $1 FOR UPDATE OF b`, blocksdk.ID(id))
}

type order struct {
	Reference   string `json:"reference"`
	Amount      int64  `json:"amount"`
	Currency    string `json:"currency"`
	Description string `json:"description"`
	ReturnURL   string `json:"returnUrl"`
	NotifyURL   string `json:"notifyUrl"`
	// ValidMinutes is how long it can be paid; 0 is until it is cancelled.
	ValidMinutes int `json:"validMinutes"`
	// Merchant is the number of the organisation that is paid. Without one the
	// biller is.
	Merchant string `json:"merchant"`

	merchant string // its id, when the block itself makes the bill
}

func (o *order) check() error {
	o.Description = strings.TrimSpace(o.Description)
	switch {
	case o.Reference == "" || utf8.RuneCountInString(o.Reference) > 100:
		return blockapi.Invalid("reference is your own number of the bill, up to 100 characters")
	case o.Amount < 1 || o.Amount > maxAmount:
		return blockapi.Invalid("amount is in whole tugriks, more than 0")
	case o.Currency != "MNT":
		return blockapi.Invalid("currency is MNT")
	case o.Description == "" || utf8.RuneCountInString(o.Description) > 200:
		return blockapi.Invalid("description says what is paid for, in up to 200 characters")
	case o.ReturnURL != "" && !webAddress(o.ReturnURL), o.NotifyURL != "" && !webAddress(o.NotifyURL):
		return blockapi.Invalid("returnUrl and notifyUrl are https addresses")
	case o.ValidMinutes < 0 || o.ValidMinutes > 366*24*60:
		return blockapi.Invalid("validMinutes is up to a year")
	}
	return nil
}

// create makes a bill, once: the same order again is answered with the same one.
func (p *block) create(r request, c blocksdk.Client) (any, error) {
	var in order
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	if err := in.check(); err != nil {
		return nil, err
	}
	made, fresh, err := p.make(r.Context(), c, in)
	if err != nil {
		return nil, err
	}
	if fresh {
		return blockapi.Created(made), nil
	}
	return made, nil
}

func (p *block) make(ctx context.Context, c blocksdk.Client, in order) (made *bill, fresh bool, err error) {
	err = p.InTx(ctx, func(tx pgx.Tx) error {
		code, err := p.billerCode(ctx, tx, c.ID)
		if err != nil {
			return err
		}
		before, err := p.billBy(ctx, tx, `b.client_id = $1 AND b.reference = $2`, c.ID, in.Reference)
		var none blockapi.Problem
		switch {
		case err == nil:
			if before.Amount != in.Amount || before.Description != in.Description || in.Merchant != "" && before.Merchant != in.Merchant {
				return blockapi.Conflict("REFERENCE_USED", "another bill has this reference")
			}
			made = before
			return nil
		case !errors.As(err, &none):
			return err
		}
		if in.Merchant != "" {
			err := tx.QueryRow(ctx, `SELECT id::text FROM merchants WHERE number = $1 AND client_id = $2 AND state = 'active'`, in.Merchant, c.ID).Scan(&in.merchant)
			if errors.Is(err, pgx.ErrNoRows) {
				return blockapi.Invalid("merchant is the number of one of your merchants, and it has to be active")
			}
			if err != nil {
				return err
			}
		}
		var serial int64
		if err := tx.QueryRow(ctx, `SELECT nextval('bill_serial')`).Scan(&serial); err != nil {
			return err
		}
		var id string
		if err := tx.QueryRow(ctx, `INSERT INTO bills (number, client_id, reference, amount, currency, description, return_url, notify_url, merchant_id, expires_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $10, CASE WHEN $9 > 0 THEN now() + make_interval(mins => $9) END) RETURNING id::text`,
			billNumber(code, serial), c.ID, in.Reference, in.Amount, in.Currency, in.Description, in.ReturnURL, in.NotifyURL, in.ValidMinutes, blocksdk.ID(in.merchant)).Scan(&id); err != nil {
			return err
		}
		fresh = true
		if made, err = p.billBy(ctx, tx, `b.id = $1`, id); err != nil {
			return err
		}
		return note(ctx, tx, c.Actor(), "bill.created", made, nil)
	})
	return made, fresh, err
}

// billerCode makes a biller of a client that is none yet. The biller's row also
// makes two of the same order at once wait for each other.
func (p *block) billerCode(ctx context.Context, tx pgx.Tx, client string) (code int, err error) {
	if _, err := tx.Exec(ctx, `INSERT INTO billers (client_id) SELECT $1 WHERE NOT EXISTS (SELECT 1 FROM billers WHERE client_id = $1) ON CONFLICT (client_id) DO NOTHING`, client); err != nil {
		return 0, err
	}
	err = tx.QueryRow(ctx, `SELECT code FROM billers WHERE client_id = $1 FOR UPDATE`, client).Scan(&code)
	return code, err
}

// billNumber is the biller's code, a serial number and a digit that shows a
// mistyped one (Luhn, as on bank cards).
func billNumber(code int, serial int64) string {
	number := fmt.Sprintf("%04d%09d", code, serial)
	return number + string(checkDigit(number))
}

func checkDigit(digits string) byte {
	sum := 0
	for i := range digits {
		n := int(digits[len(digits)-1-i] - '0')
		if i%2 == 0 {
			if n *= 2; n > 9 {
				n -= 9
			}
		}
		sum += n
	}
	return byte('0' + (10-sum%10)%10)
}

func note(ctx context.Context, tx pgx.Tx, actor, action string, b *bill, more map[string]any) error {
	detail := map[string]any{"number": b.Number, "amount": b.Amount}
	for k, v := range more {
		detail[k] = v
	}
	return blocksdk.Audit(ctx, tx, blocksdk.Entry{Actor: actor, Action: action, Target: "bill:" + b.ID, Detail: detail})
}

func (p *block) show(r request, c blocksdk.Client) (any, error) {
	return p.billBy(r.Context(), p.DB(), `b.id = $1 AND b.client_id = $2`, blocksdk.ID(r.Param("id")), c.ID)
}

// cancel takes back a bill that nobody paid. Twice is as good as once.
func (p *block) cancel(r request, c blocksdk.Client) (any, error) {
	b, err := p.billBy(r.Context(), p.DB(), `b.id = $1 AND b.client_id = $2`, blocksdk.ID(r.Param("id")), c.ID)
	if err != nil {
		return nil, err
	}
	// Somebody may just have paid. When the provider does not say, the money that
	// comes later is a surplus.
	if err := p.askAbout(r.Context(), b.ID, 0); err != nil {
		slog.WarnContext(r.Context(), "a bill is cancelled without the provider's word", "bill", b.ID, "error", err)
	}
	err = p.InTx(r.Context(), func(tx pgx.Tx) error {
		if b, err = p.locked(r.Context(), tx, b.ID); err != nil {
			return err
		}
		switch b.State {
		case cancelled:
			return nil
		case paid:
			return blockapi.Conflict("PAID", "the bill is paid")
		}
		return p.end(r.Context(), tx, b, cancelled, c.Actor())
	})
	return b, err
}

// end closes a locked bill and tells its biller.
func (p *block) end(ctx context.Context, tx pgx.Tx, b *bill, state, actor string) error {
	if err := tx.QueryRow(ctx, `UPDATE bills SET state = $2, closed_at = now(), notify_tries = 0, notify_at = CASE WHEN notify_url <> '' THEN now() END WHERE id = $1 RETURNING closed_at`,
		b.ID, state).Scan(&b.ClosedAt); err != nil {
		return err
	}
	b.State = state
	// Whatever way to pay is still open is to be closed at the provider.
	if _, err := tx.Exec(ctx, `UPDATE payments SET next_at = now() WHERE bill_id = $1 AND state = 'waiting'`, b.ID); err != nil {
		return err
	}
	if err := note(ctx, tx, actor, "bill."+state, b, nil); err != nil {
		return err
	}
	return p.Publish(ctx, tx, b.client, "bill."+state, map[string]any{"id": b.ID, "number": b.Number, "reference": b.Reference, "amount": b.Amount, "currency": b.Currency})
}

const itself = "payments"

func (p *block) expireDue(ctx context.Context) error {
	for range 100 {
		more := false
		if err := p.InTx(ctx, func(tx pgx.Tx) error {
			b, err := p.billBy(ctx, tx, `b.state = 'open' AND b.expires_at <= now() ORDER BY b.expires_at LIMIT 1 FOR UPDATE OF b SKIP LOCKED`)
			var none blockapi.Problem
			if errors.As(err, &none) {
				return nil
			}
			if err != nil {
				return err
			}
			more = true
			return p.end(ctx, tx, b, expired, itself)
		}); err != nil || !more {
			return err
		}
	}
	return nil
}

// notifyDue calls the address that came with a bill. It says nothing but the
// bill's id, and the biller asks: a biller that wants proof has a webhook.
func (p *block) notifyDue(ctx context.Context) error {
	for range 20 {
		var id, address string
		err := p.DB().QueryRow(ctx, `UPDATE bills SET notify_tries = notify_tries + 1,
				notify_at = CASE WHEN notify_tries < 12 THEN now() + make_interval(secs => 15 * power(2, notify_tries)) END
			WHERE id = (SELECT id FROM bills WHERE notify_at <= now() ORDER BY notify_at LIMIT 1 FOR UPDATE SKIP LOCKED) RETURNING id::text, notify_url`).Scan(&id, &address)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := p.notify(ctx, id, address); err != nil {
			slog.WarnContext(ctx, "a biller was not told", "bill", id, "error", err)
			continue
		}
		if _, err := p.DB().Exec(ctx, `UPDATE bills SET notify_at = NULL WHERE id = $1`, id); err != nil {
			return err
		}
	}
	return nil
}

func (p *block) notify(ctx context.Context, id, address string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, strings.NewReader(`{"id":"`+id+`"}`))
	if err != nil {
		return errors.New("the address is not valid")
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := p.HTTP().Do(req)
	if err != nil {
		return bare(err)
	}
	_ = res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return fmt.Errorf("it answered %d", res.StatusCode)
	}
	return nil
}
