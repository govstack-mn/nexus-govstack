/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 * SPDX-License-Identifier: Apache-2.0
 */

package mcpclient

import (
	"context"
	"sync"
	"time"
)

const (
	listingLife = 5 * time.Minute
	// failureLife is how long a server that did not answer is left alone, and
	// listTimeout how long a question waits for one that is slow.
	failureLife = time.Minute
	listTimeout = 5 * time.Second
)

// Listings remembers the tools servers listed, so a question to the assistant
// does not ask each server again, nor wait each time for one that is down.
type Listings struct {
	mu   sync.Mutex
	seen map[string]listing
}

type listing struct {
	tools []Tool
	err   error
	until time.Time
}

// Tools are the tools under key: remembered, or listed by the client connect
// makes.
func (l *Listings) Tools(ctx context.Context, key string, connect func(context.Context) (*Client, error)) ([]Tool, error) {
	l.mu.Lock()
	held, ok := l.seen[key]
	l.mu.Unlock()
	if ok && time.Now().Before(held.until) {
		return held.tools, held.err
	}
	asked, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	client, err := connect(asked)
	var tools []Tool
	if err == nil {
		tools, err = client.Tools(asked)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err() // the question was called off; the server is not to blame
	}
	now := time.Now()
	held = listing{tools: tools, err: err, until: now.Add(listingLife)}
	if err != nil {
		held.until = now.Add(failureLife)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.seen == nil {
		l.seen = map[string]listing{}
	}
	for k, old := range l.seen {
		if now.After(old.until) {
			delete(l.seen, k)
		}
	}
	l.seen[key] = held
	return tools, err
}

// Forget drops what is remembered under key: its server is worth asking again.
func (l *Listings) Forget(key string) {
	l.mu.Lock()
	delete(l.seen, key)
	l.mu.Unlock()
}
