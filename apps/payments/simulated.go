package main

import (
	"context"
	"net/http"

	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blockapi"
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
	tag, err := p.DB().Exec(r.Context(), `INSERT INTO simulated SELECT id FROM payments WHERE bill_id = $1 AND state = 'waiting' AND channel = 'simulated' ON CONFLICT DO NOTHING`, blocksdk.ID(b.ID))
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, blockapi.Problem{Status: http.StatusConflict, Code: "NOTHING_DUE", Message: "there is nothing to pay now"}
	}
	if err := p.askAbout(r.Context(), b.ID, 0); err != nil {
		return nil, err
	}
	return p.state(r, b)
}
