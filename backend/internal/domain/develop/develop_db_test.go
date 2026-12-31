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
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/govstack-mn/nexus-govstack/backend/internal/domain/audit"
	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/credentials"
	"github.com/govstack-mn/nexus-govstack/backend/internal/testutil"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/nexus"
)

const token = "github-token-of-the-test"

// hub is as much of GitHub as is asked here: commits are whole trees.
type hub struct {
	sync.Mutex
	trees   map[string]map[string]string // a tree has its commit's name
	parents map[string][]string
	refs    map[string]string
	verdict map[string]string // of the checks, by commit
	pulls   int
	closed  []string
	made    int
}

func (h *hub) add(files map[string]string, parents ...string) string {
	h.made++
	sha := fmt.Sprintf("%040x", h.made)
	h.trees[sha], h.parents[sha] = files, parents
	return sha
}

func (h *hub) holds(sha, old string) bool {
	if sha == old {
		return true
	}
	return slices.ContainsFunc(h.parents[sha], func(p string) bool { return h.holds(p, old) })
}

func (h *hub) routes() http.Handler {
	r := chi.NewRouter()
	answer := func(w http.ResponseWriter, status int, v any) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	object := func(sha string) map[string]any { return map[string]any{"object": map[string]string{"sha": sha}} }
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h.Lock()
			defer h.Unlock()
			if r.Header.Get("Authorization") != "Bearer "+token {
				answer(w, 401, map[string]string{"message": "Bad credentials"})
				return
			}
			next.ServeHTTP(w, r)
		})
	})
	r.Route("/repos/o/plan", func(r chi.Router) {
		r.Get("/git/ref/heads/*", func(w http.ResponseWriter, r *http.Request) {
			if sha := h.refs[chi.URLParam(r, "*")]; sha != "" {
				answer(w, 200, object(sha))
				return
			}
			answer(w, 404, nil)
		})
		r.Post("/git/refs", func(w http.ResponseWriter, r *http.Request) {
			var in struct{ Ref, SHA string }
			_ = json.NewDecoder(r.Body).Decode(&in)
			name := strings.TrimPrefix(in.Ref, "refs/heads/")
			if h.refs[name] != "" {
				answer(w, 422, map[string]string{"message": "Reference already exists"})
				return
			}
			h.refs[name] = in.SHA
			answer(w, 201, nil)
		})
		r.Patch("/git/refs/heads/*", func(w http.ResponseWriter, r *http.Request) {
			var in struct {
				SHA   string
				Force bool
			}
			_ = json.NewDecoder(r.Body).Decode(&in)
			name := chi.URLParam(r, "*")
			if h.refs[name] == "" || !in.Force && !h.holds(in.SHA, h.refs[name]) {
				answer(w, 422, map[string]string{"message": "Update is not a fast forward"})
				return
			}
			h.refs[name] = in.SHA
			answer(w, 200, nil)
		})
		r.Get("/git/commits/{sha}", func(w http.ResponseWriter, r *http.Request) {
			answer(w, 200, map[string]any{"tree": map[string]string{"sha": chi.URLParam(r, "sha")}})
		})
		r.Post("/git/trees", func(w http.ResponseWriter, r *http.Request) {
			var in struct {
				Base string `json:"base_tree"`
				Tree []struct {
					Path    string
					Content *string
				}
			}
			_ = json.NewDecoder(r.Body).Decode(&in)
			files := maps.Clone(h.trees[in.Base])
			for _, e := range in.Tree {
				if e.Content == nil {
					delete(files, e.Path)
				} else {
					files[e.Path] = *e.Content
				}
			}
			answer(w, 201, map[string]string{"sha": h.add(files)})
		})
		r.Post("/git/commits", func(w http.ResponseWriter, r *http.Request) {
			var in struct {
				Tree    string
				Parents []string
			}
			_ = json.NewDecoder(r.Body).Decode(&in)
			answer(w, 201, map[string]string{"sha": h.add(h.trees[in.Tree], in.Parents...)})
		})
		r.Post("/pulls", func(w http.ResponseWriter, _ *http.Request) {
			h.pulls++
			answer(w, 201, map[string]int{"number": h.pulls})
		})
		r.Patch("/pulls/{n}", func(w http.ResponseWriter, r *http.Request) {
			h.closed = append(h.closed, chi.URLParam(r, "n"))
			answer(w, 200, nil)
		})
		r.Post("/merges", func(w http.ResponseWriter, r *http.Request) {
			var in struct{ Base, Head string }
			_ = json.NewDecoder(r.Body).Decode(&in)
			from := in.Head
			if h.refs[from] != "" {
				from = h.refs[from]
			}
			files := maps.Clone(h.trees[from])
			maps.Copy(files, h.trees[h.refs[in.Base]])
			h.refs[in.Base] = h.add(files, h.refs[in.Base], from)
			answer(w, 201, nil)
		})
		r.Get("/compare/{pair}", func(w http.ResponseWriter, r *http.Request) {
			base, head, _ := strings.Cut(chi.URLParam(r, "pair"), "...")
			var files []map[string]string
			for name := range h.trees[head] {
				if old, ok := h.trees[base][name]; !ok || old != h.trees[head][name] {
					files = append(files, map[string]string{"filename": name})
				}
			}
			status, behind := "ahead", 0
			if base == head {
				status = "identical"
			} else if !h.holds(head, base) {
				status, behind = "diverged", 1
			}
			answer(w, 200, map[string]any{"status": status, "behind_by": behind, "files": files})
		})
		r.Get("/tarball/{sha}", func(w http.ResponseWriter, r *http.Request) {
			zip := gzip.NewWriter(w)
			out := tar.NewWriter(zip)
			for name, content := range h.trees[chi.URLParam(r, "sha")] {
				_ = out.WriteHeader(&tar.Header{Name: "o-plan-1/" + name, Mode: 0o644, Size: int64(len(content)), Typeflag: tar.TypeReg})
				_, _ = out.Write([]byte(content))
			}
			_ = out.Close()
			_ = zip.Close()
		})
		r.Get("/actions/runs", func(w http.ResponseWriter, r *http.Request) {
			runs := []any{map[string]any{"id": 6, "status": "completed", "conclusion": "skipped"}}
			if v := h.verdict[r.URL.Query().Get("head_sha")]; v != "" {
				runs = append(runs, map[string]any{"id": 7, "status": "completed", "conclusion": v})
			}
			answer(w, 200, map[string]any{"workflow_runs": runs})
		})
		r.Get("/actions/runs/7/jobs", func(w http.ResponseWriter, _ *http.Request) {
			answer(w, 200, map[string]any{"jobs": []any{map[string]any{"id": 8, "name": "test", "conclusion": "failure",
				"steps": []any{map[string]string{"name": "go test", "conclusion": "failure"}}}}})
		})
		r.Get("/actions/jobs/8/logs", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, "2026-12-31T01:02:03.1234567Z --- FAIL: TestSum\n2026-12-31T01:02:03.2Z ##[error]Process completed with exit code 1.\n2026-12-31T01:02:04.2Z Post job cleanup.\n")
		})
	})
	return r
}

// bench is the whole of it with a GitHub, a Telegram and a bell of the test's.
type bench struct {
	*Develop
	t      *testing.T
	hub    *hub
	db     *pgxpool.Pool
	server *httptest.Server
	userID string
	heard  []string
	rung   []nexus.Notification
	live   string
}

type connector struct{ b *bench }

func (connector) Issuer() string { return "https://nexus.example" }
func (c connector) ConnectorUser(_ context.Context, token, wanted string) (string, string, bool) {
	return c.b.userID, "ChatGPT", token == "assistant" && wanted == "nexus.develop"
}

func (b *bench) Notify(_ context.Context, n nexus.Notification) error {
	b.rung = append(b.rung, n)
	return nil
}

const secret = "a-secret-of-the-deployer-32-chars-long"

func setUp(t *testing.T) *bench {
	t.Helper()
	db := testutil.AppPool(t)
	audit.UseDatabase(db)
	b := &bench{t: t, db: db, hub: &hub{trees: map[string]map[string]string{}, parents: map[string][]string{}, refs: map[string]string{}, verdict: map[string]string{}}}
	b.live = b.hub.add(map[string]string{"go.mod": "module plan\n", "plan/sum.go": "package plan\n\nfunc Sum(a, b int) int { return a - b }\n"})
	b.hub.refs["main"] = b.live
	project := "plan-" + strings.ToLower(time.Now().Format("150405.000000000"))[7:]
	keys := map[string]string{credentials.DevelopGitHubToken: token, credentials.DevelopTelegramToken: "42:bot", credentials.DevelopTelegramChat: "-100"}
	env := map[string]string{envSecret: secret, envProjects: `{"` + project + `":{"name":"Төлөвлөлт","repo":"o/plan","site":"https://plan.example","paths":["plan/","README.md"]}}`}
	d, err := New(func(n string) string { return env[n] }, db, "https://nexus.example", func(n string) string { return keys[n] }, b)
	if err != nil {
		t.Fatal(err)
	}
	b.Develop = d
	github := httptest.NewServer(b.hub.routes())
	telegram := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		var in struct {
			Chat string `json:"chat_id"`
			Text string `json:"text"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if r.URL.Path == "/bot42:bot/sendMessage" && in.Chat == "-100" {
			b.heard = append(b.heard, in.Text)
		}
	}))
	d.github.base, d.telegram.base = github.URL, telegram.URL
	owner := testutil.DB(t)
	if err := owner.QueryRow(t.Context(), `INSERT INTO registry.users (email, password_hash, name, is_developer) VALUES ('dev-' || gen_random_uuid() || '@example.mn', '', 'Хөгжүүлэгч', true) RETURNING id::text`).Scan(&b.userID); err != nil {
		t.Fatal(err)
	}
	r := chi.NewRouter()
	open := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(context.WithValue(testutil.WorkspaceContext("", b.userID), chi.RouteCtxKey, r.Context().Value(chi.RouteCtxKey))))
		})
	}
	d.Routes(r, connector{b}, open, open)
	b.server = httptest.NewServer(r)
	t.Cleanup(func() {
		b.server.Close()
		github.Close()
		telegram.Close()
		_, _ = owner.Exec(context.Background(), `DELETE FROM platform.develop_tasks WHERE project = $1`, project)
		_, _ = owner.Exec(context.Background(), `DELETE FROM registry.users WHERE id = $1`, b.userID)
	})
	return b
}

func (b *bench) http(method, path, bearer string, body any) (int, string) {
	b.t.Helper()
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequestWithContext(b.t.Context(), method, b.server.URL+path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	said, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(said)
}

// ask calls a tool as the assistant does.
func (b *bench) ask(name string, arguments map[string]any) (string, bool) {
	b.t.Helper()
	status, raw := b.http("POST", mcpPath, "assistant", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": name, "arguments": arguments}})
	var out struct {
		Result struct {
			Content []struct{ Text string }
			IsError bool
		}
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil || status != 200 || len(out.Result.Content) != 1 {
		b.t.Fatalf("%s answered %d %s", name, status, raw)
	}
	return out.Result.Content[0].Text, !out.Result.IsError
}

func (b *bench) must(name string, arguments map[string]any) string {
	b.t.Helper()
	said, ok := b.ask(name, arguments)
	if !ok {
		b.t.Fatalf("%s: %s", name, said)
	}
	return said
}

func (b *bench) only() Task {
	b.t.Helper()
	found, err := b.tasks(b.t.Context(), `WHERE t.project = $1 ORDER BY t.number DESC`, b.listed()[0].ID)
	if err != nil || len(found) == 0 {
		b.t.Fatal(found, err)
	}
	return found[0]
}

func (b *bench) works(want string) Task {
	b.t.Helper()
	if err := b.work(b.t.Context()); err != nil {
		b.t.Fatal(err)
	}
	t := b.only()
	if t.Status != want {
		b.t.Fatalf("the task is %s, not %s", t.Status, want)
	}
	return t
}

func (b *bench) next() (job, int) {
	b.t.Helper()
	status, raw := b.http("POST", "/api/v1/develop/deployer/next", secret, map[string]any{"live": map[string]string{b.listed()[0].ID: b.live}})
	var j job
	_ = json.Unmarshal([]byte(raw), &j)
	return j, status
}

// deploys does the deployer's part.
func (b *bench) deploys(ok bool, detail string) {
	b.t.Helper()
	j, status := b.next()
	if status != 200 {
		b.t.Fatalf("no deployment: %d", status)
	}
	if status, _ := b.http("GET", "/api/v1/develop/deployer/source/"+j.Task, secret, nil); status != 200 {
		b.t.Fatalf("no source: %d", status)
	}
	if status, raw := b.http("POST", "/api/v1/develop/deployer/result", secret, map[string]any{"task": j.Task, "ok": ok, "detail": detail}); status != 204 {
		b.t.Fatalf("the result was not taken: %d %s", status, raw)
	}
	if ok {
		b.live = j.Commit
	}
}

func TestATaskFromTheAssistantToTheRunningSystem(t *testing.T) {
	b := setUp(t)
	project := b.listed()[0].ID
	b.must("start_task", map[string]any{"project": project, "title": "Нийлбэр засах", "goal": "Sum нэмдэг болно"})
	n := fmt.Sprint(b.only().Number)

	if got := b.must("search_code", map[string]any{"project": project, "query": "func sum("}); !strings.HasPrefix(got, "plan/sum.go:3:") {
		t.Errorf("the search found %q", got)
	}
	// What may not be touched, and an edit that does not fit.
	for path, why := range map[string]string{"go.mod": "may not be changed", "plan/migrations/2.sql": "changes a database", "plan/../go.mod": "not a path", ".github/workflows/ci.yml": "may not"} {
		if said, ok := b.ask("change_files", map[string]any{"task": n, "message": "x", "files": []any{map[string]any{"path": path, "content": "x"}}}); ok || !strings.Contains(said, why) {
			t.Errorf("%s: %q", path, said)
		}
	}
	edit := func(old, now string) map[string]any {
		return map[string]any{"task": n, "message": "Sum adds", "files": []any{map[string]any{"path": "plan/sum.go", "edits": []any{map[string]string{"old_text": old, "new_text": now}}}}}
	}
	if said, ok := b.ask("change_files", edit("a * b", "a + b")); ok || !strings.Contains(said, "0 times") {
		t.Errorf("an edit that does not fit: %q", said)
	}
	if said, ok := b.ask("deploy_task", map[string]any{"task": n, "summary": "x"}); ok {
		t.Errorf("a task without changes went on: %s", said)
	}
	b.must("change_files", edit("a - b", "a / b"))
	if b.hub.refs["main"] != b.live {
		t.Fatal("a change reached main by itself")
	}

	// The checks fail, and the assistant is told why.
	b.must("deploy_task", map[string]any{"task": n, "summary": "Зассан"})
	first := b.works(stateChecking)
	b.hub.verdict[first.Head] = "failure"
	b.works(stateOpen)
	if said := b.must("follow_task", map[string]any{"task": n, "wait": true}); !strings.Contains(said, "test › go test") || !strings.Contains(said, "--- FAIL: TestSum") || strings.Contains(said, "cleanup") {
		t.Errorf("what failed was not told: %s", said)
	}

	// Corrected. Meanwhile somebody else's commit reached main: it is brought in and checked again.
	b.must("change_files", edit("a / b", "a + b"))
	others := maps.Clone(b.hub.trees[b.live])
	others["README.md"] = "new\n"
	b.hub.refs["main"] = b.hub.add(others, b.live)
	b.must("deploy_task", map[string]any{"task": n, "summary": "Зассан"})
	b.hub.verdict[b.only().Head] = "success"
	merged := b.works(stateChecking)
	if !b.hub.holds(merged.Head, b.hub.refs["main"]) {
		t.Fatal("main was not brought in")
	}
	b.hub.verdict[merged.Head] = "success"
	b.works(stateQueued)

	// The first deployment does not start; main stays as it was.
	main := b.hub.refs["main"]
	b.deploys(false, "not healthy")
	if b.works(stateOpen); b.hub.refs["main"] != main {
		t.Fatal("main has what did not start")
	}
	b.must("deploy_task", map[string]any{"task": n, "summary": "Зассан"})
	b.works(stateQueued)
	b.deploys(true, "")
	done := b.works(stateDone)
	if b.hub.refs["main"] != done.Head || b.hub.refs[releasedBranch] != done.Head || b.hub.pulls != 1 {
		t.Errorf("main %s, released %s, pulls %d", b.hub.refs["main"], b.hub.refs[releasedBranch], b.hub.pulls)
	}
	if done.Failures != 2 || done.FinishedAt == nil {
		t.Errorf("the record: %+v", done)
	}
	if last := b.rung[len(b.rung)-1]; len(b.rung) != 3 || last.Kind != "develop.done" || last.UserID != b.userID {
		t.Errorf("the bell rang %d times: %+v", len(b.rung), last)
	}

	// Telegram hears each step once, and nothing of the code or the logs.
	for range 2 {
		if err := b.tell(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	heard := strings.Join(b.heard, "\n")
	if strings.Count(heard, "🎉") != 1 || strings.Count(heard, "⚠️") != 1 || strings.Contains(heard, "TestSum") || !strings.Contains(heard, "/develop/"+n) {
		t.Errorf("Telegram heard:\n%s", heard)
	}

	if said := b.must("work_report", map[string]any{"project": project}); !strings.Contains(said, "All: begun 1, done 1, cancelled 0, still open 0, sent back 2 times") {
		t.Errorf("the report: %s", said)
	}

	// Undone: what ran before, by the same way.
	b.must("undo_task", map[string]any{"task": n})
	back := b.works(stateChecking)
	b.hub.verdict[back.Head] = "success"
	b.works(stateQueued)
	b.deploys(true, "")
	b.works(stateDone)
	if got := b.hub.trees[b.hub.refs["main"]]["plan/sum.go"]; !strings.Contains(got, "a - b") {
		t.Errorf("it was not put back: %s", got)
	}
	if said, ok := b.ask("undo_task", map[string]any{"task": n}); ok {
		t.Errorf("an earlier task was undone under a later one: %s", said)
	}
}

func TestWhatTheTeamMustReleaseIsNotDeployedFromHere(t *testing.T) {
	b := setUp(t)
	files := maps.Clone(b.hub.trees[b.live])
	files["plan/migrations/2.sql"] = "DROP TABLE x"
	b.hub.refs["main"] = b.hub.add(files, b.live) // merged by a person, not released yet
	b.must("start_task", map[string]any{"project": b.listed()[0].ID, "title": "t", "goal": "g"})
	n := fmt.Sprint(b.only().Number)
	b.must("change_files", map[string]any{"task": n, "message": "m", "files": []any{map[string]any{"path": "README.md", "content": "a"}}})
	b.must("deploy_task", map[string]any{"task": n, "summary": "s"})
	b.hub.verdict[b.only().Head] = "success"
	b.works(stateQueued)
	if j, status := b.next(); status != 204 {
		t.Fatalf("a database change was handed to the deployer: %+v", j)
	}
	if got := b.works(stateOpen); got.Failures != 1 {
		t.Errorf("it was not given back: %+v", got)
	}
}

func TestWhoIsLetIn(t *testing.T) {
	b := setUp(t)
	if status, _ := b.http("POST", mcpPath, "another", nil); status != http.StatusUnauthorized {
		t.Errorf("without a token: %d", status)
	}
	if status, _ := b.http("POST", "/api/v1/develop/deployer/next", "", map[string]any{}); status != http.StatusUnauthorized {
		t.Errorf("a stranger took the deployer's place: %d", status)
	}
	status, raw := b.http("POST", "/api/v1/develop/tasks", "", map[string]string{"project": b.listed()[0].ID, "title": "Гараар", "goal": "g"})
	if status != http.StatusCreated {
		t.Fatalf("a person's task: %d %s", status, raw)
	}
	if said := b.must("list_tasks", nil); !strings.Contains(said, "Гараар") {
		t.Errorf("the assistant does not see it: %s", said)
	}
	if status, raw := b.http("POST", fmt.Sprintf("/api/v1/develop/tasks/%d/cancel", b.only().Number), "", nil); status != 200 || !strings.Contains(raw, `"cancelled"`) {
		t.Errorf("cancelled: %d %s", status, raw)
	}
	if status, _ := b.http("GET", "/api/v1/develop/report?from=2026-12-01&to=2026-11-01", "", nil); status != http.StatusBadRequest {
		t.Errorf("a period backwards: %d", status)
	}

	// The right taken away stops the assistant and the pages at the next call.
	if status, raw := b.http("DELETE", "/api/v1/admin/developers/"+b.userID, "", nil); status != 200 {
		t.Fatalf("revoke: %d %s", status, raw)
	}
	if status, _ := b.http("POST", mcpPath, "assistant", map[string]any{"id": 1, "method": "tools/list"}); status != http.StatusForbidden {
		t.Errorf("an assistant without the right: %d", status)
	}
	if status, _ := b.http("GET", "/api/v1/develop/tasks", "", nil); status != http.StatusForbidden {
		t.Errorf("a person without the right: %d", status)
	}
}

func TestSettings(t *testing.T) {
	read := func(projects, secret string) error {
		_, err := New(func(n string) string { return map[string]string{envProjects: projects, envSecret: secret}[n] }, nil, "", nil, nil)
		return err
	}
	good := `{"plan":{"name":"P","repo":"o/p","site":"https://p","paths":["p/"]}}`
	if err := read(good, secret); err != nil {
		t.Error(err)
	}
	p := &Project{Paths: []string{"p/", "README.md", ".github/", "go.mod", "Dockerfile"}}
	for name, may := range map[string]bool{"p/a.go": true, "README.md": true, "p/web/x.tsx": true, "q/a.go": false, "p/../q": false, "/p/a": false,
		"p/m/1.SQL": false, ".github/workflows/ci.yml": false, "p/.npmrc": false, "go.mod": false, "p/go.sum": false, "Dockerfile": false} {
		if why := p.refuses(name); (why == "") != may {
			t.Errorf("%s: %q", name, why)
		}
	}
	for _, bad := range []string{`{`, `{"plan":null}`, `{"Plan":{"name":"P","repo":"o/p","site":"https://p","paths":["p/"]}}`, strings.Replace(good, "o/p", "../p/x", 1), strings.Replace(good, `["p/"]`, `[]`, 1)} {
		if read(bad, secret) == nil {
			t.Errorf("taken: %s", bad)
		}
	}
	if read(good, "short") == nil {
		t.Error("a short secret was taken")
	}
}
