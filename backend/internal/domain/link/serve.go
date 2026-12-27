/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 * SPDX-License-Identifier: Apache-2.0
 */

package link

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/flags"
	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/telemetry"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/nexus"
)

// handleFor bounds one batch, well inside the sender's timeout: the messages it
// did not get to are not in the answer, and come again at once.
const handleFor = 10 * time.Second

// result is the answer to a batch.
type result struct {
	Done    []string          `json:"done"`
	Refused map[string]string `json:"refused,omitempty"` // id to a code
}

// Routes are where the peers come. They are open to anybody's request and
// serve only a signed one.
func (l *Link) Routes(r chi.Router) {
	r.Post(pathAsk+"/{service}", l.serve(l.answer))
	r.Post(pathMessages, l.serve(l.receive))
}

// serve checks who asks, and signs what handle answers.
func (l *Link) serve(handle func(ctx context.Context, p *peer, r *http.Request, nonce string, body []byte) (int, any)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if l == nil {
			http.NotFound(w, r)
			return
		}
		p, nonce, body, err := l.from(r)
		if err != nil {
			slog.WarnContext(r.Context(), "link: a request was refused", "reason", err.Error(), "log_type", telemetry.LogTypeSecurity)
			nexus.Error(w, http.StatusUnauthorized, "not a peer's request")
			return
		}
		status, answer := handle(nexus.WithoutWorkspace(r.Context()), p, r, nonce, body)
		raw, err := json.Marshal(answer)
		if err != nil {
			slog.ErrorContext(r.Context(), "link: an answer could not be written", "error", err)
			status, raw = http.StatusInternalServerError, []byte(`{"code":"FAILED"}`)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set(header, l.sign(signed("answer", raw, l.name, p.name, nonce, strconv.Itoa(status))))
		w.WriteHeader(status)
		_, _ = w.Write(raw)
	}
}

// from is the peer that signed the request. What is cheap to refuse is refused
// before the body is read.
func (l *Link) from(r *http.Request) (*peer, string, []byte, error) {
	f := strings.Split(r.Header.Get(header), " ")
	if len(f) != 5 || f[1] != l.name || l.peers[f[0]] == nil {
		return nil, "", nil, errors.New("not from a peer to this platform")
	}
	p, at, nonce := l.peers[f[0]], f[2], f[3]
	unix, err := strconv.ParseInt(at, 10, 64)
	if age := time.Since(time.Unix(unix, 0)); err != nil || age > tolerance || age < -tolerance {
		return nil, "", nil, fmt.Errorf("%s: too old, or the clocks differ", p.name)
	}
	body, err := io.ReadAll(r.Body) // httpx.LimitBody bounds it
	if err != nil {
		return nil, "", nil, fmt.Errorf("%s: %w", p.name, err)
	}
	if !p.signed(signed("request", body, p.name, l.name, at, nonce, r.URL.Path), f[4]) {
		return nil, "", nil, fmt.Errorf("%s: the signature is wrong", p.name)
	}
	return p, nonce, body, nil
}

// service is what the peer named, or why it does not get it.
func (l *Link) service(ctx context.Context, p *peer, name string) (service, string) {
	s, ok := l.services[name]
	switch {
	case !slices.Contains(p.Services, name):
		return s, "NOT_ALLOWED"
	case !ok:
		return s, "NO_SERVICE"
	case flags.Enabled(ctx, flags.ModuleKillSwitch(s.module)):
		return s, "SWITCHED_OFF"
	}
	return s, ""
}

func (l *Link) answer(ctx context.Context, p *peer, r *http.Request, nonce string, body []byte) (int, any) {
	name := chi.URLParam(r, "service")
	s, why := l.service(ctx, p, name)
	if why == "" && s.Answer == nil {
		why = "NO_SERVICE"
	}
	if why != "" {
		return http.StatusForbidden, nexus.LinkError{Code: why}
	}
	var answer any
	err := safely(func() (err error) {
		answer, err = s.Answer(ctx, nexus.LinkMessage{Peer: p.name, ID: nonce, Service: name, SentAt: time.Now(), Body: body})
		return err
	})
	var refusal *nexus.LinkError
	switch {
	case errors.As(err, &refusal):
		return http.StatusUnprocessableEntity, refusal
	case err != nil:
		slog.ErrorContext(ctx, "link: a question was not answered", "peer", p.name, "service", name, "error", err)
		return http.StatusInternalServerError, nexus.LinkError{Code: "FAILED"}
	}
	return http.StatusOK, answer
}

func (l *Link) receive(ctx context.Context, p *peer, _ *http.Request, _ string, body []byte) (int, any) {
	var batch []nexus.LinkMessage
	if err := json.Unmarshal(body, &batch); err != nil {
		return http.StatusBadRequest, nexus.LinkError{Code: "INVALID_BODY"}
	}
	res, until := result{Done: []string{}, Refused: map[string]string{}}, time.Now().Add(handleFor)
	for _, m := range batch {
		if time.Now().After(until) || ctx.Err() != nil {
			break
		}
		m.Peer = p.name
		s, why := l.service(ctx, p, m.Service)
		if why == "" && s.Receive == nil {
			why = "NO_SERVICE"
		}
		if why == "" {
			if err := l.handle(ctx, s, m); err != nil {
				slog.ErrorContext(ctx, "link: a message was not handled", "peer", p.name, "service", m.Service, "id", m.ID, "error", err)
				why = "FAILED"
			}
		}
		if why != "" {
			res.Refused[m.ID] = why
			continue
		}
		res.Done = append(res.Done, m.ID)
	}
	return http.StatusOK, res
}

// handle runs Receive once for a message, however often it comes. A second
// copy that comes meanwhile waits on the row, and finds it done.
func (l *Link) handle(ctx context.Context, s service, m nexus.LinkMessage) error {
	return pgx.BeginFunc(ctx, l.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO platform.link_inbox (peer, id) VALUES ($1, $2::uuid) ON CONFLICT DO NOTHING`, m.Peer, m.ID)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		return safely(func() error { return s.Receive(ctx, tx, m) })
	})
}

// safely turns a module's panic into an error, so that it costs one message.
func safely(run func() error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("panic: %v\n%s", p, debug.Stack())
		}
	}()
	return run()
}
