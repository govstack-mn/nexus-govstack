package main

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"strings"

	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blockapi"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const channelSimulated = "simulated"

// simulated is a bank without money: the page has a button that says it was
// paid. Every other step is as with a real one.
type simulated struct{ db *pgxpool.Pool }

func (simulated) name() string { return channelSimulated }

func (simulated) invoice(_ context.Context, o invoiceOrder) (*invoice, error) {
	return &invoice{Reference: o.payment}, nil
}

func (s simulated) paid(ctx context.Context, reference string, _ int64) (pressed bool, err error) {
	err = s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM simulated WHERE payment_id = $1)`, reference).Scan(&pressed)
	return pressed, err
}

func (simulated) withdraw(context.Context, string) error { return nil }

// simulate is the button.
func (p *block) simulate(r request, b *bill) (any, error) {
	if p.way == nil || p.way.name() != channelSimulated {
		return nil, blockapi.Missing("address")
	}
	var in struct {
		Way string `json:"way"`
	}
	if err := r.ReadLoose(&in); err != nil {
		return nil, err
	}
	if in.Way != channelCard {
		in.Way = channelSimulated
	}
	tag, err := p.DB().Exec(r.Context(), `INSERT INTO simulated SELECT id FROM payments WHERE bill_id = $1 AND state = 'waiting' AND channel = $2 ON CONFLICT DO NOTHING`, blocksdk.ID(b.ID), in.Way)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, blockapi.Problem{Status: http.StatusConflict, Code: "NOTHING_DUE", Message: "there is nothing to pay now"}
	}
	if err := p.askAbout(r.Context(), b.ID, 0); err != nil {
		return nil, err
	}
	if err := p.trialTreasury(r.Context(), b); err != nil {
		return nil, err
	}
	return p.state(r, b)
}

// trialTreasury says, as the treasury would, that the money of the trial came.
func (p *block) trialTreasury(ctx context.Context, b *bill) error {
	if b.account == "" {
		return nil
	}
	_, err := p.DB().Exec(ctx, `INSERT INTO treasury_entries (account, reference, end_to_end, amount, remittance, booked_at)
		SELECT $2, 'trial/' || id, reference, $3, $4, now() FROM payments WHERE bill_id = $1 AND received_at IS NOT NULL AND channel IN ('simulated', 'card') ON CONFLICT DO NOTHING`,
		b.ID, b.account, b.Amount, b.Number)
	return err
}

const trialBiller = "TPay туршилт"

// trialBill is for whoever wants to see how paying is: a bill of nobody's, for a
// quarter of an hour. Only where no money is real.
func (p *block) trialBill(w http.ResponseWriter, r *http.Request) {
	if kind, _, _ := strings.Cut(r.Header.Get("Content-Type"), ";"); strings.TrimSpace(kind) != "application/json" {
		blocksdk.Fail(w, http.StatusBadRequest, "INVALID", "the body has to be JSON")
		return
	}
	p.Answer(request{Request: r, W: w, By: blockapi.Who{Actor: itself}}, func(r request) (any, error) {
		if !p.trial {
			return nil, blockapi.Missing("address")
		}
		if !p.Within(blocksdk.Client{ID: "page:trial"}) {
			blocksdk.TooMany(w)
			return blockapi.Sent{}, nil
		}
		ctx := r.Context()
		id, err := p.trialClient(ctx)
		if err != nil {
			return nil, err
		}
		merchant, err := p.trialMerchant(ctx, id)
		if err != nil {
			return nil, err
		}
		b, _, err := p.make(ctx, blocksdk.Client{ID: id}, order{Reference: "trial-" + rand.Text(), Amount: 5000, Currency: "MNT", Description: "Туршилтын үйлчилгээний хураамж", ReturnURL: p.address + "/", ValidMinutes: 15, Merchant: merchant})
		if err != nil {
			return nil, err
		}
		return blockapi.Created(map[string]string{"payUrl": b.PayURL}), nil
	})
}

// trialClient is the one client of all trial bills. Nobody has its key.
func (p *block) trialClient(ctx context.Context) (id string, err error) {
	p.trialLock.Lock()
	defer p.trialLock.Unlock()
	err = p.DB().QueryRow(ctx, `SELECT id::text FROM block_clients WHERE name = $1 AND revoked_at IS NULL ORDER BY created_at LIMIT 1`, trialBiller).Scan(&id)
	if !errors.Is(err, pgx.ErrNoRows) {
		return id, err
	}
	c, _, err := p.AddKey(ctx, itself, trialBiller, permBill)
	return c.ID, err
}

// trialMerchant is whom the trial bills pay, let in without a decision.
func (p *block) trialMerchant(ctx context.Context, client string) (number string, err error) {
	p.trialLock.Lock()
	defer p.trialLock.Unlock()
	err = p.DB().QueryRow(ctx, `SELECT number FROM merchants WHERE client_id = $1 AND state = 'active' ORDER BY applied_at LIMIT 1`, client).Scan(&number)
	if !errors.Is(err, pgx.ErrNoRows) {
		return number, err
	}
	m, err := p.enrol(ctx, itself, client, application{Register: "0000000", Name: trialBiller, LatinName: "TPAY TURSHILT", Category: treasury.category, City: treasury.city, Contact: "pay.dgov.mn"})
	if err != nil {
		return "", err
	}
	_, err = p.DB().Exec(ctx, `UPDATE merchants SET state = 'active', decided_by = $2, decided_at = now() WHERE number = $1`, m.Number, itself)
	return m.Number, err
}
