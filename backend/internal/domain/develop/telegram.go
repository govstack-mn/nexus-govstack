/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 * SPDX-License-Identifier: Apache-2.0
 */

package develop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/credentials"
	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/dbguard"
)

// telegram tells one chat how the tasks go. What it says leaves the country's
// own systems: a number, a title and a stage, never code or a log.
type telegram struct {
	base   string
	tokens Tokens
	http   *http.Client
}

func newTelegram(tokens Tokens) *telegram {
	return &telegram{base: "https://api.telegram.org", tokens: tokens, http: client()}
}

func (t *telegram) keys() (token, chat string) {
	return strings.TrimSpace(t.tokens(credentials.DevelopTelegramToken)), strings.TrimSpace(t.tokens(credentials.DevelopTelegramChat))
}

func (t *telegram) on() bool {
	token, chat := t.keys()
	return token != "" && chat != ""
}

func (t *telegram) send(ctx context.Context, text string) error {
	token, chat := t.keys()
	raw, err := json.Marshal(map[string]any{"chat_id": chat, "text": text, "link_preview_options": map[string]bool{"is_disabled": true}})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.base+"/bot"+token+"/sendMessage", bytes.NewReader(raw))
	if err != nil {
		return errors.New("telegram: the token is not one") // the error would hold it
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := t.http.Do(req)
	if err != nil {
		var u *url.Error // its text holds the address, and that the token
		if errors.As(err, &u) {
			err = u.Err
		}
		return fmt.Errorf("telegram cannot be reached: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode == http.StatusOK {
		return nil
	}
	var said struct {
		Description string `json:"description"`
	}
	_ = json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&said)
	return fmt.Errorf("telegram answered %d: %s", res.StatusCode, said.Description)
}

// told are the events the chat hears of, in its words.
var told = map[string]string{
	eventCreated:      "🆕 Шинэ даалгавар",
	eventSent:         "🔎 Код бэлэн, шалгаж байна",
	eventChecksFailed: "⚠️ Шалгалтад тэнцсэнгүй, засаж байна",
	eventChecksPassed: "✅ Шалгалтад тэнцлээ",
	eventDeploying:    "🚀 Deploy хийж байна",
	eventDeployFailed: "❌ Deploy амжилтгүй. Өмнөх хувилбар ажиллаж байгаа",
	eventDone:         "🎉 Дууслаа, ажиллаж байна",
	eventCancelled:    "⏹ Цуцаллаа",
}

// tell sends the chat what it has not heard. The mark moves after each message,
// so that one that did not go is sent again; what happened while there was no
// chat is passed over.
func (d *Develop) tell(ctx context.Context) error {
	ctx = dbguard.OnPlatformPath(ctx)
	if !d.telegram.on() {
		_, err := d.db.Exec(ctx, `UPDATE platform.develop_tasks t SET told_event = e.last
			FROM (SELECT task_id, max(id) AS last FROM platform.develop_events GROUP BY task_id) e WHERE e.task_id = t.id AND t.told_event < e.last`)
		return err
	}
	type news struct {
		event         int64
		kind          string
		task          string
		number        int64
		project, name string
	}
	rows, err := d.db.Query(ctx, `SELECT e.id, e.kind, t.id::text, t.number, t.project, t.title
		FROM platform.develop_events e JOIN platform.develop_tasks t ON t.id = e.task_id WHERE e.id > t.told_event ORDER BY e.id LIMIT 20`)
	if err != nil {
		return err
	}
	var all []news
	for rows.Next() {
		var n news
		if err := rows.Scan(&n.event, &n.kind, &n.task, &n.number, &n.project, &n.name); err != nil {
			rows.Close()
			return err
		}
		all = append(all, n)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, n := range all {
		if words := told[n.kind]; words != "" {
			system := n.project
			if p := d.projects[n.project]; p != nil {
				system = p.Name
			}
			if err := d.telegram.send(ctx, fmt.Sprintf("%s\n#%d · %s\n%s\n%s/develop/%d", words, n.number, system, n.name, d.origin, n.number)); err != nil {
				return err
			}
		}
		if _, err := d.db.Exec(ctx, `UPDATE platform.develop_tasks SET told_event = $2 WHERE id = $1`, n.task, n.event); err != nil {
			return err
		}
	}
	return nil
}
