/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 * SPDX-License-Identifier: Apache-2.0
 */

package nexus

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
)

// Link is the direct line between this platform and other Nexus platforms
// (docs/LINK.md). A peer and a service are named as in LINK_PEERS.
type Link interface {
	// Ask waits for the peer's answer and reads it into answer. It fails when
	// the peer is away, so it is for reading; what must arrive is sent.
	Ask(ctx context.Context, peer, service string, question, answer any) error

	// Send keeps the message in tx, with the change it is about, and it goes
	// out once tx is committed. The peer may be off for as long as it likes:
	// the message is removed only when the peer has signed that it has it.
	Send(ctx context.Context, tx pgx.Tx, peer, service string, message any) error
}

// Links returns the line, or an error on a platform that has none.
func Links() (Link, error) { return Capability[Link]() }

// LinkServer is a module that answers other platforms. The map's key is the
// service's name: lowercase letters, digits, '-', '_' and '.', and one module's only.
type LinkServer interface {
	LinkServices() map[string]LinkService
}

// LinkService is one thing a peer may ask for or send. Either may be nil. Both
// run without a workspace, like a Job's Run: the peer has been identified and
// allowed the service, and what it may touch beyond that is the service's to check.
type LinkService struct {
	Answer func(ctx context.Context, m LinkMessage) (any, error)

	// Receive handles a message once: it runs in the transaction that
	// remembers the message, so it writes through tx. After an error the
	// message comes again. Messages come in the order they were sent, except
	// that one Receive failed on does not hold up the ones after it.
	Receive func(ctx context.Context, tx pgx.Tx, m LinkMessage) error
}

// LinkMessage is a question or a message from a peer.
type LinkMessage struct {
	Peer    string          `json:"-"`
	ID      string          `json:"id"`
	Service string          `json:"service"`
	SentAt  time.Time       `json:"sent_at"`
	Body    json.RawMessage `json:"body"`
}

// LinkError is a refusal with a code the other side can act on. An Answer
// returns one to say why; any other error reaches the peer only as FAILED.
type LinkError struct {
	Code    string `json:"code"`
	Message string `json:"message,omitempty"`
}

func (e *LinkError) Error() string { return "link: " + e.Code + ": " + e.Message }
