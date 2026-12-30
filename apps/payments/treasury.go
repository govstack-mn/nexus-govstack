package main

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blockapi"
	"github.com/jackc/pgx/v5"
)

// The treasury says what came into its accounts, as an ISO 20022 notification
// (camt.054) or statement (camt.053). Banks and providers say that somebody
// paid; this says that the money is there. Each entry is held against the bills
// by the bill's number, so that a plain transfer from any bank pays one too.

const channelTransfer = "transfer"

// entry is one sum that came in.
type entry struct {
	account, reference, endToEnd, remittance string
	amount                                   int64
	bookedAt                                 time.Time
}

// camt is the part of both messages that is needed. Their namespaces differ by
// version and are not looked at.
type camt struct {
	Notifications []report `xml:"BkToCstmrDbtCdtNtfctn>Ntfctn"`
	Statements    []report `xml:"BkToCstmrStmt>Stmt"`
}

type report struct {
	Account string `xml:"Acct>Id>IBAN"`
	Entries []struct {
		Amount    sum    `xml:"Amt"`
		Direction string `xml:"CdtDbtInd"`
		Reversal  bool   `xml:"RvslInd"`
		Status    struct {
			Code string `xml:"Cd"`
			Text string `xml:",chardata"` // before version 8
		} `xml:"Sts"`
		Date      string `xml:"BookgDt>Dt"`
		Time      string `xml:"BookgDt>DtTm"`
		Reference string `xml:"AcctSvcrRef"`
		Details   []struct {
			Reference  string   `xml:"Refs>AcctSvcrRef"`
			EndToEnd   string   `xml:"Refs>EndToEndId"`
			Amount     *sum     `xml:"Amt"`
			Structured []string `xml:"RmtInf>Strd>CdtrRefInf>Ref"`
			Written    []string `xml:"RmtInf>Ustrd"`
		} `xml:"NtryDtls>TxDtls"`
	} `xml:"Ntry"`
}

type sum struct {
	Value    string `xml:",chardata"`
	Currency string `xml:"Ccy,attr"`
}

var wholeSum = regexp.MustCompile(`^([0-9]{1,13})(\.0{1,5})?$`)

func (s sum) tugriks() (int64, error) {
	m := wholeSum.FindStringSubmatch(strings.TrimSpace(s.Value))
	if m == nil || s.Currency != "MNT" {
		return 0, blockapi.Invalid("an amount is not in whole tugriks: " + s.Value + " " + s.Currency)
	}
	var n int64
	for _, d := range m[1] {
		n = n*10 + int64(d-'0')
	}
	if n == 0 {
		return 0, blockapi.Invalid("an amount is 0")
	}
	return n, nil
}

// readCamt takes all of a message or nothing of it. skipped are the entries that
// are not money that came: what went out, what was taken back and what is not
// booked yet.
func readCamt(body io.Reader, zone *time.Location) (all []entry, skipped int, err error) {
	var in camt
	if err := xml.NewDecoder(body).Decode(&in); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return nil, 0, blockapi.BadBody(err)
		}
		return nil, 0, blockapi.Invalid("the body is not an ISO 20022 message")
	}
	reports := append(in.Notifications, in.Statements...)
	if len(reports) == 0 {
		return nil, 0, blockapi.Invalid("the message is not camt.054 or camt.053")
	}
	for _, r := range reports {
		account := strings.ReplaceAll(strings.TrimSpace(r.Account), " ", "")
		if !rightIBAN(account) {
			return nil, 0, blockapi.Invalid("the account is not a Mongolian IBAN: " + cut(account, 40))
		}
		for _, n := range r.Entries {
			if n.Direction != "CRDT" || n.Reversal || n.Status.Code != "BOOK" && strings.TrimSpace(n.Status.Text) != "BOOK" {
				skipped++
				continue
			}
			at, err := time.Parse(time.RFC3339, n.Time)
			if err != nil {
				at, err = time.ParseInLocation("2006-01-02T15:04:05", n.Time, zone)
			}
			if err != nil {
				at, err = time.ParseInLocation(time.DateOnly, strings.TrimSpace(n.Date), zone)
			}
			if err != nil {
				return nil, 0, blockapi.Invalid("an entry has no booking date")
			}
			whole, err := n.Amount.tugriks()
			if err != nil {
				return nil, 0, err
			}
			e := entry{account: account, reference: strings.TrimSpace(n.Reference), amount: whole, bookedAt: at}
			if len(n.Details) == 0 {
				all = append(all, e)
			}
			var parts int64
			for _, d := range n.Details {
				one := e
				one.endToEnd = strings.TrimSpace(d.EndToEnd)
				if one.endToEnd == "NOTPROVIDED" {
					one.endToEnd = ""
				}
				one.remittance = strings.Join(append(d.Structured, d.Written...), " ")
				if d.Amount != nil {
					if one.amount, err = d.Amount.tugriks(); err != nil {
						return nil, 0, err
					}
				} else if len(n.Details) > 1 {
					return nil, 0, blockapi.Invalid("an entry of several payments does not say how much each was")
				}
				if len(n.Details) > 1 {
					// Many payments that came as one sum, as an acquirer sends them.
					if one.reference = strings.TrimSpace(d.Reference); one.reference == "" {
						one.reference = e.reference + "/" + one.endToEnd
						if one.endToEnd == "" {
							return nil, 0, blockapi.Invalid("a payment within an entry has no reference")
						}
					}
				}
				parts += one.amount
				all = append(all, one)
			}
			if len(n.Details) > 0 && parts != whole {
				return nil, 0, blockapi.Invalid("the payments of an entry do not add up to it")
			}
		}
	}
	for i := range all {
		if e := &all[i]; e.reference == "" || len(e.reference) > 200 || len(e.endToEnd) > 100 {
			return nil, 0, blockapi.Invalid("an entry has no reference of the treasury's (AcctSvcrRef), or too long a one")
		}
		all[i].remittance = cut(all[i].remittance, 500)
	}
	return all, skipped, nil
}

// came is a message of the treasury's. The same entry again changes nothing, so
// a statement at the end of the day may follow the notifications of that day.
func (p *block) came(r request, c blocksdk.Client) (any, error) {
	all, skipped, err := readCamt(r.Body, p.zone)
	if err != nil {
		return nil, err
	}
	fresh := 0
	err = p.InTx(r.Context(), func(tx pgx.Tx) error {
		for _, e := range all {
			n, err := p.book(r.Context(), tx, e)
			if err != nil {
				return err
			}
			fresh += n
		}
		return blocksdk.Audit(r.Context(), tx, blocksdk.Entry{Actor: c.Actor(), Action: "treasury.said", Target: "treasury", Detail: map[string]any{"entries": len(all), "new": fresh}})
	})
	if err != nil {
		return nil, err
	}
	return blockapi.Accepted(map[string]int{"entries": len(all), "new": fresh, "skipped": skipped}), nil
}

func (p *block) book(ctx context.Context, tx pgx.Tx, e entry) (int, error) {
	tag, err := tx.Exec(ctx, `INSERT INTO treasury_entries (account, reference, end_to_end, amount, remittance, booked_at) VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT (account, reference) DO NOTHING`,
		e.account, e.reference, e.endToEnd, e.amount, e.remittance, e.bookedAt)
	if err != nil || tag.RowsAffected() > 0 {
		return int(tag.RowsAffected()), err
	}
	var same bool
	if err := tx.QueryRow(ctx, `SELECT amount = $3 AND end_to_end = $4 FROM treasury_entries WHERE account = $1 AND reference = $2`, e.account, e.reference, e.amount, e.endToEnd).Scan(&same); err != nil {
		return 0, err
	}
	if !same {
		return 0, blockapi.Conflict("ENTRY_CHANGED", "another entry has the reference "+e.reference)
	}
	return 0, nil
}

var digits = regexp.MustCompile(`[0-9]+`)

// numbersIn are the bills' numbers in what a payer wrote. The last digit of each
// shows a mistyped one.
func numbersIn(text string) []string {
	var all []string
	for _, n := range digits.FindAllString(text, -1) {
		if len(n) == 14 && checkDigit(n[:13]) == n[13] {
			all = append(all, n)
		}
	}
	return all
}

// matchDue holds what came against the bills.
func (p *block) matchDue(ctx context.Context) error {
	for range 100 {
		var id string
		err := p.DB().QueryRow(ctx, `UPDATE treasury_entries SET next_at = now() + interval '1 minute' WHERE id = (SELECT id FROM treasury_entries WHERE next_at <= now() ORDER BY next_at LIMIT 1 FOR UPDATE SKIP LOCKED) RETURNING id::text`).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := p.match(ctx, id); err != nil {
			slog.WarnContext(ctx, "an entry of the treasury's waits", "entry", id, "error", err)
		}
	}
	return nil
}

func (p *block) match(ctx context.Context, id string) error {
	var e entry
	if err := p.DB().QueryRow(ctx, `SELECT account, end_to_end, amount, remittance, booked_at FROM treasury_entries WHERE id = $1`, id).Scan(&e.account, &e.endToEnd, &e.amount, &e.remittance, &e.bookedAt); err != nil {
		return err
	}
	var bill string
	problem := "no-number"
	if e.endToEnd != "" {
		// A bank or a provider told of this very payment before.
		rows, err := p.DB().Query(ctx, `SELECT DISTINCT bill_id::text FROM payments WHERE reference = $1 AND state <> 'making' LIMIT 2`, e.endToEnd)
		if err != nil {
			return err
		}
		found, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		if len(found) == 1 {
			bill = found[0]
		}
	}
	if numbers := numbersIn(e.remittance); bill == "" && len(numbers) > 0 {
		problem = "no-bill"
		err := p.DB().QueryRow(ctx, `SELECT id::text FROM bills WHERE number = ANY($1) ORDER BY array_position($1, number) LIMIT 1`, numbers).Scan(&bill)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		for _, n := range numbers {
			if bill != "" || n[0] != '0' {
				continue
			}
			bill, err = p.standing(ctx, id, e, n)
			if errors.Is(err, errOtherAccount) {
				return p.look(ctx, p.DB(), id, "account")
			}
			if err != nil {
				return err
			}
		}
	}
	if bill == "" {
		return p.look(ctx, p.DB(), id, problem)
	}
	// The same money may be a payment that a provider has not been asked about yet.
	if err := p.askAbout(ctx, bill, 0); err != nil {
		return err
	}
	return p.InTx(ctx, func(tx pgx.Tx) error {
		b, err := p.locked(ctx, tx, bill)
		if err != nil {
			return err
		}
		switch {
		case b.Amount != e.amount:
			return p.look(ctx, tx, id, "amount")
		case b.account != e.account:
			return p.look(ctx, tx, id, "account")
		}
		var payment string
		err = tx.QueryRow(ctx, `SELECT y.id::text FROM payments y WHERE y.bill_id = $1 AND y.state IN ('paid', 'surplus') AND NOT EXISTS (SELECT 1 FROM treasury_entries t WHERE t.payment_id = y.id)
			ORDER BY y.reference = $2 DESC, y.received_at LIMIT 1`, b.ID, e.endToEnd).Scan(&payment)
		if errors.Is(err, pgx.ErrNoRows) {
			// The provider has not heard of it yet, or nobody told of it at all: a
			// person sent it from their own bank.
			channel := channelTransfer
			err = tx.QueryRow(ctx, `SELECT id::text, channel FROM payments WHERE bill_id = $1 AND state = 'waiting' AND reference = $2 AND $2 <> ''`, b.ID, e.endToEnd).Scan(&payment, &channel)
			if errors.Is(err, pgx.ErrNoRows) {
				err = tx.QueryRow(ctx, `INSERT INTO payments (bill_id, channel, reference, state) VALUES ($1, 'transfer', $2, 'waiting') RETURNING id::text`, b.ID, e.endToEnd).Scan(&payment)
			}
			if err != nil {
				return err
			}
			err = p.take(ctx, tx, b, payment, channel, itself)
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE treasury_entries SET payment_id = $2, next_at = NULL WHERE id = $1`, id, payment)
		return err
	})
}

// look leaves an entry to a person.
func (p *block) look(ctx context.Context, db blockapi.Execer, id, problem string) error {
	_, err := db.Exec(ctx, `UPDATE treasury_entries SET problem = $2, next_at = NULL WHERE id = $1`, id, problem)
	return err
}

type unmatched struct {
	Account    string    `json:"account"`
	Reference  string    `json:"reference"`
	EndToEnd   string    `json:"endToEndId"`
	Amount     int64     `json:"amount"`
	Remittance string    `json:"remittance"`
	BookedAt   time.Time `json:"bookedAt"`
	Problem    string    `json:"problem"` // "" is that it is being looked at
}

type unsettled struct {
	ID         string    `json:"id"`
	Number     string    `json:"number"`
	Amount     int64     `json:"amount"`
	Channel    string    `json:"channel"`
	ChannelRef string    `json:"channelReference"`
	ReceivedAt time.Time `json:"receivedAt"`
}

type counted struct {
	Count  int64 `json:"count"`
	Amount int64 `json:"amount"`
}

// settlement is a day held against the treasury: what was said to be paid, what
// of it is there, and both kinds of what does not fit.
func (p *block) settlement(r request, _ blocksdk.Client) (any, error) {
	from, to, err := p.day(r.Request)
	if err != nil {
		return nil, err
	}
	var out struct {
		Received  counted     `json:"received"`
		Settled   counted     `json:"settled"`
		Unsettled []unsettled `json:"unsettled"`
		Unmatched []unmatched `json:"unmatched"`
	}
	ctx := r.Context()
	if err := p.DB().QueryRow(ctx, `SELECT count(*), coalesce(sum(b.amount), 0)::bigint, count(t.id), coalesce(sum(t.amount), 0)::bigint
		FROM payments y JOIN bills b ON b.id = y.bill_id LEFT JOIN treasury_entries t ON t.payment_id = y.id WHERE y.received_at >= $1 AND y.received_at < $2`, from, to).
		Scan(&out.Received.Count, &out.Received.Amount, &out.Settled.Count, &out.Settled.Amount); err != nil {
		return nil, err
	}
	rows, err := p.DB().Query(ctx, `SELECT y.id::text, b.number, b.amount, y.channel, y.reference, y.received_at FROM payments y JOIN bills b ON b.id = y.bill_id
		WHERE y.received_at >= $1 AND y.received_at < $2 AND NOT EXISTS (SELECT 1 FROM treasury_entries t WHERE t.payment_id = y.id) ORDER BY y.received_at, y.id LIMIT $3`, from, to, receipts)
	if err != nil {
		return nil, err
	}
	if out.Unsettled, err = pgx.CollectRows(rows, pgx.RowToStructByPos[unsettled]); err != nil {
		return nil, err
	}
	rows, err = p.DB().Query(ctx, `SELECT account, reference, end_to_end, amount, remittance, booked_at, problem FROM treasury_entries
		WHERE booked_at >= $1 AND booked_at < $2 AND payment_id IS NULL ORDER BY booked_at, id LIMIT $3`, from, to, receipts)
	if err != nil {
		return nil, err
	}
	out.Unmatched, err = pgx.CollectRows(rows, pgx.RowToStructByPos[unmatched])
	return out, err
}

type biller struct {
	Code    string `json:"code"`
	Name    string `json:"name"`
	Account string `json:"account"`
}

const billerRows = `SELECT i.code::text, c.name, coalesce(nullif(i.account, ''), $1) FROM billers i JOIN block_clients c ON c.id = i.client_id`

func (p *block) billers(r request, _ blocksdk.Client) (any, error) {
	rows, err := p.DB().Query(r.Context(), billerRows+` ORDER BY i.code`, p.account)
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[biller])
	return map[string]any{"billers": all}, err
}

// setAccount says where a biller's money goes. Bills that wait go there too.
func (p *block) setAccount(r request, c blocksdk.Client) (any, error) {
	var in struct {
		Account string `json:"account"`
	}
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	in.Account = strings.ReplaceAll(in.Account, " ", "")
	if !p.ours(in.Account) {
		return nil, blockapi.Invalid(p.whichAccount())
	}
	var out biller
	err := p.InTx(r.Context(), func(tx pgx.Tx) error {
		var before string
		err := tx.QueryRow(r.Context(), `SELECT account FROM billers WHERE code::text = $1 FOR UPDATE`, r.Param("code")).Scan(&before)
		if errors.Is(err, pgx.ErrNoRows) {
			return blockapi.Missing("biller")
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), `UPDATE billers SET account = $2 WHERE code::text = $1`, r.Param("code"), in.Account); err != nil {
			return err
		}
		if err := blocksdk.Audit(r.Context(), tx, blocksdk.Entry{Actor: c.Actor(), Action: "biller.account", Target: "biller:" + r.Param("code"), Detail: map[string]any{"from": before, "to": in.Account}}); err != nil {
			return err
		}
		return tx.QueryRow(r.Context(), billerRows+` WHERE i.code::text = $2`, p.account, r.Param("code")).Scan(&out.Code, &out.Name, &out.Account)
	})
	return out, err
}
