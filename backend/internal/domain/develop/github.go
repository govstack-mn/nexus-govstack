/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 * SPDX-License-Identifier: Apache-2.0
 */

package develop

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/credentials"
	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/mcpserver"
)

// github is what is asked of GitHub, with the token an administrator entered.
// The token stays here: neither an assistant nor the deployer sees it.
type github struct {
	base   string
	tokens Tokens
	http   *http.Client

	mu    sync.Mutex
	kept  map[string]snapshot // by commit, which never changes
	order []string
}

// snapshot is a repository's files at one commit.
type snapshot map[string][]byte

const (
	maxSnapshot  = 64 << 20
	keptSnapshot = 4
	maxAnswer    = 8 << 20
)

func newGitHub(tokens Tokens) *github {
	return &github{base: "https://api.github.com", tokens: tokens, http: client(), kept: map[string]snapshot{}}
}

func (g *github) token() string { return strings.TrimSpace(g.tokens(credentials.DevelopGitHubToken)) }

const errNoToken = mcpserver.Refusal("no GitHub token has been entered yet: an administrator does that at /admin, among the keys")

// statusError is GitHub's refusal.
type statusError struct {
	status  int
	message string
}

func (e *statusError) Error() string {
	return fmt.Sprintf("GitHub answered %d: %s", e.status, e.message)
}

func refusedWith(err error, status int) bool {
	var e *statusError
	return errors.As(err, &e) && e.status == status
}

func (g *github) open(ctx context.Context, method, path string, body any) (io.ReadCloser, error) {
	token := g.token()
	if token == "" {
		return nil, errNoToken
	}
	var sent io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		sent = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, g.base+path, sent)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token) // not carried to another host by a redirect
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "nexus")
	res, err := g.http.Do(req)
	if err != nil {
		// A redirect's address carries a key of its own.
		var u *url.Error
		if errors.As(err, &u) {
			err = u.Err
		}
		return nil, fmt.Errorf("GitHub cannot be reached: %w", err)
	}
	if res.StatusCode >= 300 {
		defer func() { _ = res.Body.Close() }()
		var said struct {
			Message string `json:"message"`
		}
		_ = json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&said)
		return nil, &statusError{res.StatusCode, said.Message}
	}
	return res.Body, nil
}

func (g *github) call(ctx context.Context, method, path string, body, out any) error {
	answer, err := g.open(ctx, method, path, body)
	if err != nil {
		return err
	}
	defer func() { _ = answer.Close() }()
	if out == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(answer, maxAnswer)).Decode(out)
}

type object struct {
	SHA string `json:"sha"`
}

// head is the commit a branch stands at.
func (g *github) head(ctx context.Context, p *Project, branch string) (string, error) {
	var ref struct {
		Object object `json:"object"`
	}
	err := g.call(ctx, http.MethodGet, "/repos/"+p.Repo+"/git/ref/heads/"+branch, nil, &ref)
	return ref.Object.SHA, err
}

func (g *github) branch(ctx context.Context, p *Project, name, sha string) error {
	return g.call(ctx, http.MethodPost, "/repos/"+p.Repo+"/git/refs", map[string]string{"ref": "refs/heads/" + name, "sha": sha}, nil)
}

// advance moves a branch. Without force only forward: a commit somebody else
// made meanwhile is never lost.
func (g *github) advance(ctx context.Context, p *Project, name, sha string, force bool) error {
	return g.call(ctx, http.MethodPatch, "/repos/"+p.Repo+"/git/refs/heads/"+name, map[string]any{"sha": sha, "force": force}, nil)
}

func (g *github) treeOf(ctx context.Context, p *Project, sha string) (string, error) {
	var c struct {
		Tree object `json:"tree"`
	}
	err := g.call(ctx, http.MethodGet, "/repos/"+p.Repo+"/git/commits/"+sha, nil, &c)
	return c.Tree.SHA, err
}

func (g *github) commitTree(ctx context.Context, p *Project, tree, parent, message string) (string, error) {
	var made object
	err := g.call(ctx, http.MethodPost, "/repos/"+p.Repo+"/git/commits",
		map[string]any{"message": message, "tree": tree, "parents": []string{parent}}, &made)
	return made.SHA, err
}

// commit writes files over parent; nil takes a file away.
func (g *github) commit(ctx context.Context, p *Project, parent, message string, files map[string]*string) (string, error) {
	base, err := g.treeOf(ctx, p, parent)
	if err != nil {
		return "", err
	}
	entries := make([]map[string]any, 0, len(files))
	for name, content := range files {
		e := map[string]any{"path": name, "mode": "100644", "type": "blob"}
		if content == nil {
			e["sha"] = nil
		} else {
			e["content"] = *content
		}
		entries = append(entries, e)
	}
	var tree object
	if err := g.call(ctx, http.MethodPost, "/repos/"+p.Repo+"/git/trees", map[string]any{"base_tree": base, "tree": entries}, &tree); err != nil {
		return "", err
	}
	return g.commitTree(ctx, p, tree.SHA, parent, message)
}

func (g *github) pull(ctx context.Context, p *Project, branch, title, body string) (int, error) {
	var made struct {
		Number int `json:"number"`
	}
	err := g.call(ctx, http.MethodPost, "/repos/"+p.Repo+"/pulls",
		map[string]string{"title": title, "head": branch, "base": "main", "body": body}, &made)
	return made.Number, err
}

func (g *github) closePull(ctx context.Context, p *Project, number int) error {
	return g.call(ctx, http.MethodPatch, fmt.Sprintf("/repos/%s/pulls/%d", p.Repo, number), map[string]string{"state": "closed"}, nil)
}

// merge brings main into a branch.
func (g *github) merge(ctx context.Context, p *Project, into, from, message string) error {
	return g.call(ctx, http.MethodPost, "/repos/"+p.Repo+"/merges", map[string]string{"base": into, "head": from, "commit_message": message}, nil)
}

type comparison struct {
	Status string `json:"status"` // of head to base: ahead, behind, identical, diverged
	Behind int    `json:"behind_by"`
	Files  []struct {
		Name     string `json:"filename"`
		Previous string `json:"previous_filename"`
	} `json:"files"`
}

// maxCompared is how many files GitHub names in one comparison: at that many
// there may be more, unnamed.
const maxCompared = 300

func (g *github) compare(ctx context.Context, p *Project, base, head string) (comparison, error) {
	var c comparison
	err := g.call(ctx, http.MethodGet, "/repos/"+p.Repo+"/compare/"+base+"..."+head, nil, &c)
	return c, err
}

// refused says why these changes may not be put into use from here.
func (c comparison) refused(p *Project) string {
	if len(c.Files) >= maxCompared {
		return "too many files differ at once"
	}
	for _, f := range c.Files {
		for _, name := range []string{f.Name, f.Previous} {
			if name != "" && p.refuses(name) != "" {
				return p.refuses(name)
			}
		}
	}
	return ""
}

type run struct {
	ID         int64  `json:"id"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
}

// checks is how the repository's own checks of a commit stand: "" while they
// run or have not begun, "passed", or "failed" with what they said.
func (g *github) checks(ctx context.Context, p *Project, sha string) (verdict, said string, err error) {
	var answer struct {
		Runs []run `json:"workflow_runs"`
	}
	if err := g.call(ctx, http.MethodGet, "/repos/"+p.Repo+"/actions/runs?per_page=50&head_sha="+sha, nil, &answer); err != nil {
		return "", "", err
	}
	// One that had nothing to do for this commit says nothing of it.
	answer.Runs = slices.DeleteFunc(answer.Runs, func(r run) bool { return r.Status == "completed" && r.Conclusion == "skipped" })
	if len(answer.Runs) == 0 {
		return "", "", nil
	}
	for _, r := range answer.Runs {
		if r.Status != "completed" {
			return "", "", nil
		}
	}
	for _, r := range answer.Runs {
		if r.Conclusion != "success" {
			return "failed", g.whatFailed(ctx, p, r), nil
		}
	}
	return "passed", "", nil
}

func (g *github) whatFailed(ctx context.Context, p *Project, r run) string {
	var answer struct {
		Jobs []struct {
			ID         int64  `json:"id"`
			Name       string `json:"name"`
			Conclusion string `json:"conclusion"`
			Steps      []struct {
				Name       string `json:"name"`
				Conclusion string `json:"conclusion"`
			} `json:"steps"`
		} `json:"jobs"`
	}
	if err := g.call(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/actions/runs/%d/jobs", p.Repo, r.ID), nil, &answer); err != nil {
		return "the checks ended as " + r.Conclusion
	}
	for _, j := range answer.Jobs {
		if j.Conclusion == "success" || j.Conclusion == "skipped" {
			continue
		}
		text := j.Name + ": " + j.Conclusion
		for _, s := range j.Steps {
			if s.Conclusion == "failure" {
				text = j.Name + " › " + s.Name
			}
		}
		log, err := g.open(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/actions/jobs/%d/logs", p.Repo, j.ID), nil)
		if err != nil {
			return text
		}
		raw, _ := io.ReadAll(io.LimitReader(log, maxAnswer))
		_ = log.Close()
		return text + "\n" + tail(string(raw))
	}
	return "the checks ended as " + r.Conclusion
}

var logTime = regexp.MustCompile(`(?m)^\x{FEFF}?\d{4}-\d\d-\d\dT[\d:.]+Z ?`)

// tail is the end of a log up to the step that failed.
func tail(log string) string {
	log = logTime.ReplaceAllString(log, "")
	if at := strings.LastIndex(log, "##[error]"); at >= 0 {
		end := strings.IndexByte(log[at:], '\n')
		if end < 0 {
			end = len(log) - at
		}
		log = log[:at+end]
	}
	lines := strings.Split(strings.TrimSpace(log), "\n")
	lines = lines[max(0, len(lines)-80):]
	log = strings.Join(lines, "\n")
	if over := len(log) - 6000; over > 0 {
		log = strings.ToValidUTF8(log[over:], "")
	}
	return log
}

// archive is a commit's files as GitHub packs them (tar.gz).
func (g *github) archive(ctx context.Context, p *Project, sha string) (io.ReadCloser, error) {
	return g.open(ctx, http.MethodGet, "/repos/"+p.Repo+"/tarball/"+sha, nil)
}

// files are a commit's files, read once.
func (g *github) files(ctx context.Context, p *Project, sha string) (snapshot, error) {
	if g.token() == "" {
		return nil, errNoToken
	}
	key := p.Repo + "@" + sha
	g.mu.Lock()
	kept, ok := g.kept[key]
	g.mu.Unlock()
	if ok {
		return kept, nil
	}
	packed, err := g.archive(ctx, p, sha)
	if err != nil {
		return nil, err
	}
	defer func() { _ = packed.Close() }()
	read, err := unpack(packed)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", p.Repo, err)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if _, ok := g.kept[key]; !ok {
		g.kept[key] = read
		g.order = append(g.order, key)
		if len(g.order) > keptSnapshot {
			delete(g.kept, g.order[0])
			g.order = g.order[1:]
		}
	}
	return read, nil
}

func unpack(packed io.Reader) (snapshot, error) {
	unzipped, err := gzip.NewReader(packed)
	if err != nil {
		return nil, err
	}
	files, in := snapshot{}, tar.NewReader(unzipped)
	for left := int64(maxSnapshot); ; {
		h, err := in.Next()
		if errors.Is(err, io.EOF) {
			return files, nil
		} else if err != nil {
			return nil, err
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		if left -= h.Size; left < 0 {
			return nil, errors.New("the repository is too large to be read here")
		}
		content, err := io.ReadAll(io.LimitReader(in, h.Size))
		if err != nil {
			return nil, err
		}
		_, name, _ := strings.Cut(h.Name, "/") // all of it is in one directory
		files[name] = content
	}
}
