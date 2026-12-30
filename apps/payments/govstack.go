package main

import (
	"errors"
	"net/http"

	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blockapi"
	"github.com/jackc/pgx/v5"
)

// GovStack's API for the banks at which people pay (Payments 3.0, 8.3). There
// the answers to both questions come in a second call; here they are in the
// first one, so that a bank needs no address of its own.

type said struct {
	Code        string       `json:"responseCode"` // 00 is yes and 01 is no
	Reason      string       `json:"reason"`
	RequestID   string       `json:"requestID"`
	BillID      string       `json:"billId,omitempty"`
	BillDetails *billDetails `json:"billDetails,omitempty"`
	// Reject is GovStack's word for why not: Dup is paid already, Und is any other.
	Reject string `json:"rejectReason,omitempty"`
}

type billDetails struct {
	BillerID    string `json:"billerId"`
	BillerName  string `json:"billerName"`
	Status      string `json:"billStatus"`
	DueDate     *int64 `json:"dueDate"` // seconds since 1970
	Amount      int64  `json:"amountonDueDate"`
	AmountAfter int64  `json:"amountAfterDueDate"`
	Currency    string `json:"currency"`
	Description string `json:"description"`
}

func no(id, reject, reason string) blockapi.Status {
	return blockapi.Status{Code: http.StatusBadRequest, Body: said{Code: "01", Reason: reason, RequestID: id, Reject: reject}}
}

func (p *block) inquiry(r request, _ blocksdk.Client) (any, error) {
	id := r.Header.Get("X-CorrelationID")
	b, err := p.billBy(r.Context(), p.DB(), `b.number = $1`, r.Param("billId"))
	var none blockapi.Problem
	if errors.As(err, &none) {
		return no(id, "", "there is no such bill"), nil
	}
	if err != nil {
		return nil, err
	}
	d := &billDetails{BillerID: b.Number[:4], BillerName: b.biller, Status: b.State, Amount: b.Amount, AmountAfter: b.Amount, Currency: b.Currency, Description: b.Description}
	if b.ExpiresAt != nil {
		at := b.ExpiresAt.Unix()
		d.DueDate = &at
	}
	return blockapi.Accepted(said{Code: "00", Reason: "Success", RequestID: id, BillID: b.Number, BillDetails: d}), nil
}

// transferred is a bank's word that a person paid it. A refusal is that the bank
// gives the money back: nothing of it is kept here but a line in the log.
func (p *block) transferred(r request, c blocksdk.Client) (any, error) {
	var in struct {
		RequestID string `json:"requestId"`
		Inquiry   string `json:"billInquiryRequestId"`
		BillID    string `json:"billId"`
		Payment   string `json:"paymentReferenceID"`
	}
	if err := r.ReadLoose(&in); err != nil {
		return nil, err
	}
	if in.RequestID == "" || in.BillID == "" || in.Payment == "" || len(in.Payment) > 100 || len(in.RequestID) > 100 {
		return no(in.RequestID, "Und", "requestId, billId and paymentReferenceID are needed"), nil
	}
	var out any
	err := p.InTx(r.Context(), func(tx pgx.Tx) error {
		b, err := p.billBy(r.Context(), tx, `b.number = $1 FOR UPDATE OF b`, in.BillID)
		var none blockapi.Problem
		if errors.As(err, &none) {
			out = no(in.RequestID, "Und", "there is no such bill")
			return nil
		}
		if err != nil {
			return err
		}
		yes := blockapi.Accepted(said{Code: "00", Reason: "Success", RequestID: in.RequestID, BillID: b.Number})
		// The same word again is answered as it was. One reference is for one bill.
		var payment, of string
		err = tx.QueryRow(r.Context(), `INSERT INTO payments (bill_id, channel, bank_id, reference, state) SELECT $1, 'bank', $2, $3, 'waiting' WHERE $4
			ON CONFLICT (bank_id, reference) WHERE bank_id IS NOT NULL DO NOTHING RETURNING id::text`, b.ID, c.ID, in.Payment, b.State == open || b.State == expired).Scan(&payment)
		if errors.Is(err, pgx.ErrNoRows) {
			err = tx.QueryRow(r.Context(), `SELECT bill_id::text FROM payments WHERE bank_id = $1 AND reference = $2`, c.ID, in.Payment).Scan(&of)
			switch {
			case err == nil && of == b.ID:
				out = yes
				return nil
			case err != nil && !errors.Is(err, pgx.ErrNoRows):
				return err
			case err == nil:
				out = no(in.RequestID, "Dup", "this payment was for another bill")
			case b.State == paid:
				// The treasury may have been quicker than the bank: then it is this very money.
				var came bool
				if err := tx.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM payments WHERE bill_id = $1 AND channel = 'transfer' AND state = 'paid' AND reference = $2)`, b.ID, in.Payment).Scan(&came); err != nil {
					return err
				}
				if came {
					out = yes
					return nil
				}
				out = no(in.RequestID, "Dup", "the bill is paid already: give the money back")
			default:
				out = no(in.RequestID, "Und", "the bill was cancelled: give the money back")
			}
			return note(r.Context(), tx, c.Actor(), "payment.refused", b, map[string]any{"reference": in.Payment})
		}
		if err != nil {
			return err
		}
		out = yes
		return p.take(r.Context(), tx, b, payment, channelBank, c.Actor())
	})
	return out, err
}
