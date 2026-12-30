package main

import (
	"context"
	"net/http"

	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blockapi"
)

// A card is paid at the page of the bank that takes cards (the acquirer). The
// block never sees a card's number, and has no field for one. Whoever makes a
// real one writes a provider whose invoice has one link: that page.
const channelCard = "card"

// trialCard is an acquirer without cards: its page asks for nothing and has two
// buttons.
type trialCard struct {
	simulated
	address string
}

func (trialCard) name() string { return channelCard }

func (c trialCard) invoice(_ context.Context, o invoiceOrder) (*invoice, error) {
	return &invoice{Reference: o.payment, Links: []link{{Name: "card", URL: c.address + "/pay/" + o.bill + "/card"}}}, nil
}

// withCard begins to pay by card: the answer has the address of the acquirer's page.
func (p *block) withCard(r request, b *bill) (any, error) {
	if p.card == nil {
		return nil, blockapi.Missing("address")
	}
	if b.State != open {
		return nil, blockapi.Conflict("NOTHING_DUE", "there is nothing to pay now")
	}
	made, err := p.wayOf(r.Context(), b.ID, p.card)
	if err != nil {
		return nil, err
	}
	if made == nil || len(made.Links) == 0 {
		return nil, blockapi.Problem{Status: http.StatusConflict, Code: "MAKING", Message: "it is being made; try again shortly"}
	}
	return map[string]string{"url": made.Links[0].URL}, nil
}
