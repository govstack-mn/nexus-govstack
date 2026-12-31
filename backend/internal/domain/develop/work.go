/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 * SPDX-License-Identifier: Apache-2.0
 */

package develop

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/govstack-mn/nexus-govstack/backend/internal/domain/audit"
	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/async"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/nexus"
)

const (
	tick = 10 * time.Second
	// checksBegin is how long GitHub may take to begin the checks of a commit.
	checksBegin = 10 * time.Minute
	mainBranch  = "main"
	// releasedBranch stands at what was last put into use from here, for those
	// who release by hand to see that they do not go back behind it.
	releasedBranch = "released"
)

// Start does the platform's own half of the tasks until ctx ends.
func (d *Develop) Start(ctx context.Context) {
	if d == nil {
		return
	}
	async.Every(ctx, "develop", tick, func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
		err := d.work(ctx)
		if err != nil {
			slog.WarnContext(ctx, "develop: a task waits", "error", err)
		}
		if said := d.tell(ctx); said != nil {
			slog.WarnContext(ctx, "develop: the Telegram chat was not told", "error", said)
			err = errors.Join(err, said)
		}
		return err
	})
}

// work moves every task that waits for something outside.
func (d *Develop) work(ctx context.Context) error {
	waiting, err := d.tasks(ctx, `WHERE t.status IN ('checking', 'landing') ORDER BY t.changed_at, t.number`)
	if err != nil || len(waiting) == 0 || d.github.token() == "" {
		return err
	}
	var failed error
	for _, t := range waiting {
		p := d.projects[t.Project]
		if p == nil {
			continue
		}
		var err error
		if t.Status == stateLanding {
			err = d.land(ctx, p, t)
		} else {
			err = d.check(ctx, p, t)
		}
		if err != nil && !errors.Is(err, errMoved) { // moved: a person was quicker
			failed = errors.Join(failed, fmt.Errorf("#%d: %w", t.Number, err))
		}
	}
	return failed
}

// giveBack returns a task to the assistant with what is wrong.
func (d *Develop) giveBack(ctx context.Context, t Task, kind, why string) error {
	if err := d.move(ctx, t.ID, step{from: []string{t.Status}, to: stateOpen, head: t.Head, kind: kind, detail: why}); err != nil {
		return err
	}
	d.ring(ctx, t, kind, "Даалгавар засах шаардлагатай", "A task needs a correction")
	return nil
}

func (d *Develop) check(ctx context.Context, p *Project, t Task) error {
	verdict, said, err := d.github.checks(ctx, p, t.Head)
	switch {
	case err != nil:
		return err
	case verdict == "failed":
		return d.giveBack(ctx, t, eventChecksFailed, said)
	case verdict == "":
		if time.Since(t.ChangedAt) > checksBegin+20*time.Minute { // the checks themselves take 15 at most
			return d.giveBack(ctx, t, eventChecksFailed, "GitHub did not finish the checks in time; send it again")
		}
		return nil
	}
	// The branch must hold all of main, or what was tested is not what will run.
	main, err := d.github.head(ctx, p, mainBranch)
	if err != nil {
		return err
	}
	diff, err := d.github.compare(ctx, p, main, t.Head)
	if err != nil {
		return err
	}
	if diff.Behind > 0 {
		err := d.github.merge(ctx, p, t.Branch, mainBranch, fmt.Sprintf("Bring main into task #%d", t.Number))
		if refusedWith(err, http.StatusConflict) {
			return d.giveBack(ctx, t, eventChecksFailed, "main has changed in the same places: start a new task from it")
		} else if err != nil {
			return err
		}
		merged, err := d.github.head(ctx, p, t.Branch)
		if err != nil {
			return err
		}
		return d.move(ctx, t.ID, step{from: []string{stateChecking}, to: stateChecking, head: t.Head, kind: eventUpdated,
			detail: "main was brought in; the checks run again", set: map[string]any{"head_sha": merged}})
	}
	if why := diff.refused(p); why != "" {
		return d.giveBack(ctx, t, eventChecksFailed, why)
	}
	busy, err := d.tasks(ctx, `WHERE t.project = $1 AND t.status IN ('queued', 'deploying', 'landing')`, t.Project)
	if err != nil || len(busy) > 0 {
		return err // the next look finds main moved, or the other given back
	}
	return d.move(ctx, t.ID, step{from: []string{stateChecking}, to: stateQueued, head: t.Head, kind: eventChecksPassed})
}

// land makes main what runs. It comes after the deployment, so that main never
// holds what did not start.
func (d *Develop) land(ctx context.Context, p *Project, t Task) error {
	err := d.github.advance(ctx, p, mainBranch, t.Head, false)
	if refusedWith(err, http.StatusUnprocessableEntity) {
		// Somebody's commit came first: both are kept.
		err = d.github.merge(ctx, p, mainBranch, t.Head, fmt.Sprintf("Task #%d: %s", t.Number, t.Title))
	}
	if err != nil {
		return err
	}
	err = d.github.advance(ctx, p, releasedBranch, t.Head, true)
	if refusedWith(err, http.StatusUnprocessableEntity) || refusedWith(err, http.StatusNotFound) {
		err = d.github.branch(ctx, p, releasedBranch, t.Head)
	}
	if err != nil {
		return err
	}
	if err := d.move(ctx, t.ID, step{from: []string{stateLanding}, to: stateDone, kind: eventDone, detail: p.Site}); err != nil {
		return err
	}
	d.ring(ctx, t, eventDone, "Даалгавар дууслаа", "A task is done")
	return nil
}

// ring tells the person whose task it is. The task goes on whether or not it rings.
func (d *Develop) ring(ctx context.Context, t Task, kind, mn, en string) {
	if d.notify == nil || t.PersonID == "" {
		return
	}
	body := fmt.Sprintf("#%d %s", t.Number, t.Title)
	if err := d.notify.Notify(nexus.WithoutWorkspace(ctx), nexus.Notification{
		UserID: t.PersonID, App: "develop", Key: fmt.Sprintf("%s-%s-%d", t.ID, kind, t.Failures), Kind: "develop." + kind,
		Title: map[string]string{"mn": mn, "en": en}, Body: map[string]string{"mn": body, "en": body},
		Link: fmt.Sprintf("/develop/%d", t.Number),
	}); err != nil {
		slog.WarnContext(ctx, "develop: the bell did not ring", "error", err)
	}
}

func (d *Develop) audit(ctx context.Context, tx pgx.Tx, actor, action, resource string, details map[string]any) error {
	if actor == "" {
		actor = "system"
	}
	return audit.RecordTx(ctx, tx, audit.NoWorkspace, actor, action, resource, details)
}

// send asks for a task to be put into use: the checks begin with its pull request.
func (d *Develop) send(ctx context.Context, userID string, p *Project, t Task, summary string) error {
	if t.Head == "" {
		return refusal("nothing has been changed in this task yet")
	}
	set := map[string]any{"summary": summary}
	if t.Pull == 0 {
		number, err := d.github.pull(ctx, p, t.Branch, fmt.Sprintf("#%d: %s", t.Number, t.Title), summary+"\n\n"+d.address(t))
		if err != nil {
			return err
		}
		set["pr_number"] = number
	}
	return d.move(ctx, t.ID, step{from: []string{stateOpen}, to: stateChecking, head: t.Head, kind: eventSent, detail: summary, actor: userID, set: set})
}

// change commits files to the task's own branch.
func (d *Develop) change(ctx context.Context, userID string, p *Project, t Task, message string, files map[string]*string) (string, error) {
	parent := t.Head
	if parent == "" {
		var err error
		if parent, err = d.github.head(ctx, p, mainBranch); err != nil {
			return "", err
		}
	}
	sha, err := d.github.commit(ctx, p, parent, message+"\n\nTask: "+d.address(t), files)
	if err != nil {
		return "", err
	}
	return sha, d.stand(ctx, userID, p, t, sha, message)
}

// stand puts the task's branch at a new commit.
func (d *Develop) stand(ctx context.Context, userID string, p *Project, t Task, sha, detail string) error {
	branch := t.Branch
	var err error
	if branch == "" {
		branch = fmt.Sprintf("task/%d-%s", t.Number, t.ID[:8])
		err = d.github.branch(ctx, p, branch, sha)
		if refusedWith(err, http.StatusUnprocessableEntity) { // made before, by a call that did not get to the end
			err = d.github.advance(ctx, p, branch, sha, true)
		}
	} else {
		err = d.github.advance(ctx, p, branch, sha, false)
	}
	if err != nil {
		return err
	}
	return d.move(ctx, t.ID, step{from: []string{stateOpen, stateChecking}, to: stateOpen, kind: eventChanged, actor: userID,
		detail: detail, set: map[string]any{"head_sha": sha, "branch": branch}})
}

func (d *Develop) cancel(ctx context.Context, userID string, t Task, why string) error {
	if err := d.move(ctx, t.ID, step{from: []string{stateOpen, stateChecking, stateQueued}, to: stateCancelled, kind: eventCancelled, detail: why, actor: userID}); err != nil {
		return err
	}
	if p := d.projects[t.Project]; p != nil && t.Pull > 0 {
		if err := d.github.closePull(ctx, p, t.Pull); err != nil {
			slog.WarnContext(ctx, "develop: a cancelled task's pull request is still open", "task", t.Number, "error", err)
		}
	}
	return nil
}

// undo is a new task that puts back what ran before t, by the same way: checked,
// then deployed. Only the last one can be undone; under a later one its files
// are no longer its own.
func (d *Develop) undo(ctx context.Context, userID, source string, t Task) (Task, error) {
	p := d.projects[t.Project]
	if p == nil || t.Status != stateDone || t.Before == "" {
		return Task{}, refusal("only a task that is in use can be undone")
	}
	main, err := d.github.head(ctx, p, mainBranch)
	if err != nil {
		return Task{}, err
	}
	if main != t.Head {
		return Task{}, refusal("main has changed since: undo the later work first, or correct it with a new task")
	}
	diff, err := d.github.compare(ctx, p, t.Before, t.Head)
	if err != nil {
		return Task{}, err
	}
	if why := diff.refused(p); why != "" {
		return Task{}, refusal(why)
	}
	tree, err := d.github.treeOf(ctx, p, t.Before)
	if err != nil {
		return Task{}, err
	}
	summary := fmt.Sprintf("Буцаалт: #%d %s", t.Number, t.Title)
	made, err := d.create(ctx, userID, source, p, cutRunes(summary, maxTitle), summary, "high")
	if err != nil {
		return Task{}, err
	}
	sha, err := d.github.commitTree(ctx, p, tree, main, summary+"\n\nTask: "+d.address(made))
	if err != nil {
		return Task{}, err
	}
	if err := d.stand(ctx, userID, p, made, sha, summary); err != nil {
		return Task{}, err
	}
	if made, err = d.task(ctx, made.ID); err != nil {
		return Task{}, err
	}
	if err := d.send(ctx, userID, p, made, summary); err != nil {
		return Task{}, err
	}
	return d.task(ctx, made.ID)
}

func cutRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return strings.TrimSpace(string(r[:n]))
	}
	return s
}
