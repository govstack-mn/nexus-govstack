package main

import (
	"encoding/base64"
	"errors"
	"html/template"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blockapi"
)

// The page has nothing of anybody's: what is paid for, to whom and how much.
// Whoever has its address may pay.

var pageTemplate = template.Must(template.ParseFS(page, "page/pay.html", "page/card.html"))

type pageView struct {
	Bill       *bill // nil when there is no such bill
	Biller     string
	Sum, Until string
	Back       string
	Way        string // the provider's name, or "" when a bank is the only way
	Card       bool
	Account    string       // the treasury's, for whoever sends a transfer
	QR         template.URL // the block's own code, when the provider has none
	Lang       string
	T          map[string]string
}

func (p *block) showPage(w http.ResponseWriter, r *http.Request) {
	v := pageView{Lang: "mn"}
	if r.URL.Query().Get("lang") == "en" {
		v.Lang = "en"
	}
	v.T = texts[v.Lang]
	status := http.StatusOK
	b, err := p.billBy(r.Context(), p.DB(), `b.id = $1`, blocksdk.ID(chi.URLParam(r, "id")))
	var none blockapi.Problem
	switch {
	case errors.As(err, &none):
		status = http.StatusNotFound
	case err != nil:
		blocksdk.Broken(w, r, err)
		return
	default:
		v.Bill, v.Biller, v.Back, v.Sum = b, b.biller, b.returnURL, money(b.Amount)
		if b.ExpiresAt != nil {
			v.Until = b.ExpiresAt.In(p.zone).Format("2006.01.02 15:04")
		}
		if p.way != nil {
			v.Way = p.way.name()
		}
		v.Card, v.Account = p.card != nil, spaced(b.account)
		if p.scheme != "" && b.account != "" && b.State == open && (p.way == nil || p.trial) {
			picture, err := qrPicture(qrText(p.scheme, b))
			if err != nil {
				blocksdk.Broken(w, r, err)
				return
			}
			v.QR = template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(picture)) // #nosec G203 -- letters, digits and +/= only
		}
	}
	p.pageOf(w, "pay.html", status, v)
}

// showCard is the page of the trial's acquirer. It asks for nothing.
func (p *block) showCard(w http.ResponseWriter, r *http.Request) {
	b, err := p.billBy(r.Context(), p.DB(), `b.id = $1`, blocksdk.ID(chi.URLParam(r, "id")))
	var none blockapi.Problem
	if errors.As(err, &none) || err == nil && (!p.cards || b.State != open) {
		http.Redirect(w, r, "/pay/"+url.PathEscape(chi.URLParam(r, "id")), http.StatusSeeOther)
		return
	}
	if err != nil {
		blocksdk.Broken(w, r, err)
		return
	}
	v := pageView{Bill: b, Biller: b.biller, Sum: money(b.Amount), Lang: "mn"}
	if r.URL.Query().Get("lang") == "en" {
		v.Lang = "en"
	}
	v.T = texts[v.Lang]
	p.pageOf(w, "card.html", http.StatusOK, v)
}

func (p *block) pageOf(w http.ResponseWriter, name string, status int, v pageView) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; font-src 'self'; img-src data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	w.WriteHeader(status)
	_ = pageTemplate.ExecuteTemplate(w, name, v) // the browser went away
}

// spaced is an account in fours, as it is printed.
func spaced(account string) string {
	var out []string
	for len(account) > 4 {
		out, account = append(out, account[:4]), account[4:]
	}
	return strings.Join(append(out, account), "\u00a0")
}

// money is 5 000 ₮, with spaces that do not break.
func money(amount int64) string {
	digits := strconv.FormatInt(amount, 10)
	var out strings.Builder
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			out.WriteRune('\u00a0')
		}
		out.WriteRune(d)
	}
	return out.String() + "\u00a0₮"
}

func pageFile(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	if name != "page.js" && name != "page.css" {
		blocksdk.Fail(w, http.StatusNotFound, "NOT_FOUND", "no such file")
		return
	}
	http.ServeFileFS(w, r, page, "page/"+name)
}

// visitor is for whoever has the page open. It has the biller's limit, apart from
// its key's: nobody uses up what the key may do.
func (p *block) visitor(h func(request, *bill) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// The forms of other sites cannot send JSON.
		if kind, _, _ := strings.Cut(r.Header.Get("Content-Type"), ";"); strings.TrimSpace(kind) != "application/json" {
			blocksdk.Fail(w, http.StatusBadRequest, "INVALID", "the body has to be JSON")
			return
		}
		p.Answer(request{Request: r, W: w, By: blockapi.Who{Actor: itself}}, func(r request) (any, error) {
			b, err := p.billBy(r.Context(), p.DB(), `b.id = $1`, blocksdk.ID(r.Param("id")))
			if err != nil {
				return nil, err
			}
			if !p.Within(blocksdk.Client{ID: "page:" + b.client}) {
				blocksdk.TooMany(w)
				return blockapi.Sent{}, nil
			}
			return h(r, b)
		})
	}
}

type pageState struct {
	State string   `json:"state"`
	Way   *invoice `json:"way"` // nil while it is made, or when there is none
}

// status is what the page asks for again and again. The first time it makes the
// way to pay.
func (p *block) status(r request, b *bill) (any, error) {
	if b.State == open && (p.way != nil || p.card != nil) {
		// The QR code can be paid also while the provider does not answer here.
		if err := p.askAbout(r.Context(), b.ID, 3*time.Second); err != nil {
			slog.WarnContext(r.Context(), "a payment was not asked about", "bill", b.ID, "error", err)
		}
	}
	return p.state(r, b)
}

func (p *block) state(r request, b *bill) (any, error) {
	b, err := p.billBy(r.Context(), p.DB(), `b.id = $1`, b.ID)
	if err != nil {
		return nil, err
	}
	out := pageState{State: b.State}
	if b.State == open && p.way != nil {
		out.Way, err = p.wayOf(r.Context(), b.ID, p.way)
	}
	return out, err
}
