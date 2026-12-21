package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const hubTestHost = "127.0.0.1:65123"
const hubTestToken = "a-local-test-token"

type hubTestClient struct {
	t       *testing.T
	home    string
	h       *Hub
	handler http.Handler
}

// Test the HTTP API entirely in memory against an isolated library.
func newHubTest(t *testing.T) *hubTestClient {
	t.Helper()
	home := t.TempDir()
	c := &hubTestClient{t: t, home: home}
	c.start(filepath.Join(home, "Akasha", "Papers"))
	return c
}

func (c *hubTestClient) start(dir string) {
	c.t.Helper()
	h, e := newHub(dir)
	if e != nil {
		c.t.Fatal(e)
	}
	c.h = h
	c.handler = h.handler(hubTestHost, hubTestToken)
}

func (c *hubTestClient) request(q Request, status int, dst any) []byte {
	c.t.Helper()
	body, e := json.Marshal(q)
	if e != nil {
		c.t.Fatal(e)
	}
	r := httptest.NewRequest(http.MethodPost, "http://"+hubTestHost+"/api", bytes.NewReader(body))
	r.Header.Set("Origin", "http://"+hubTestHost)
	r.Header.Set("X-Akasha", hubTestToken)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c.handler.ServeHTTP(w, r)
	if w.Code != status {
		c.t.Fatalf("%s got %d, expected %d: %s", q.Action, w.Code, status, localClip(w.Body.String(), 200))
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		c.t.Fatal("API reply should not be cacheable")
	}
	if dst != nil {
		if e := json.Unmarshal(w.Body.Bytes(), dst); e != nil {
			c.t.Fatal(e)
		}
	}
	return w.Body.Bytes()
}
func (c *hubTestClient) load(id string) Paper {
	c.t.Helper()
	var p Paper
	c.request(Request{Action: "load", ID: id}, 200, &p)
	return p
}

type hubTestState struct {
	Papers []struct {
		ID          string
		Star, Notes bool
	}
	Config       Settings
	Warnings     []string
	SupportsPlan bool
}

func TestHubLibraryLifecycle(t *testing.T) {
	c := newHubTest(t)
	var index hubTestState
	c.request(Request{Action: "init"}, 200, &index)
	if len(index.Papers) != 2 || index.Config.Engine != "manual" || index.Config.Version != 3 || index.Config.Auto || index.Config.Relate || !index.SupportsPlan || len(index.Warnings) > 0 {
		t.Fatal("unexpected examples, warnings or defaults")
	}
	for _, id := range []string{"barron", "tensor"} {
		sample := c.load(id)
		if sample.Mode != "sample" || len(sample.Data.Branches) != 7 || len(sample.Pages) < 1 {
			t.Fatalf("invalid example %s", id)
		}
	}
	prefs := Request{Action: "settings", Engine: "manual", Focus: "请核对维数依赖", Auto: true, Relate: true}
	c.request(prefs, 200, &index)
	if index.Config.Focus != prefs.Focus || !index.Config.Auto || !index.Config.Relate || index.Config.Engine != "manual" {
		t.Fatal("incorrect settings")
	}
	pages := []string{"Abstract. marker-page-one.\nIntroduction\nWe study Barron approximation.", "Theorem 1. marker-page-two.\nProof. A test."}
	q := Request{Action: "import", Name: "paper.tex", Title: "Barron approximation", Authors: "Example", Pages: pages, File: []byte(strings.Join(pages, "\f"))}
	var add struct {
		ID        string
		Duplicate bool
	}
	c.request(q, 200, &add)
	if add.Duplicate || !paperID.MatchString(add.ID) {
		t.Fatal("bad import response")
	}
	id := add.ID
	q.Name = "renamed.tex"
	q.Title = "wrong metadata"
	c.request(q, 200, &add)
	if !add.Duplicate || add.ID != id {
		t.Fatal("duplicate should reuse the original record")
	}
	p := c.load(id)
	if p.Name != "paper.tex" || p.Data.Title != "Barron approximation" || !reflect.DeepEqual(p.Pages, pages) || p.Mode != "local" || len(p.Data.Branches) != 7 {
		t.Fatal("imported metadata/pages mismatch")
	}
	if !bytes.Equal(c.request(Request{Action: "source", ID: id}, 200, nil), q.File) {
		t.Fatal("changed original")
	}
	note := "需要回头核对第 2 页。"
	c.request(Request{Action: "note", ID: id, Note: note}, 200, nil)
	c.request(Request{Action: "star", ID: id, Star: true}, 200, nil)
	c.request(Request{Action: "init"}, 200, &index)
	found := false
	for _, entry := range index.Papers {
		if entry.ID == id && entry.Star && entry.Notes {
			found = true
		}
	}
	if !found || len(index.Papers) != 3 {
		t.Fatal("index was not updated")
	}

	// Mock a complete structured response with a bad page reference, an
	// unknown target, a duplicate and a self-link. Only one link is valid.
	a := p.Data
	a.Summary = "已核对的测试结论"
	a.Branches[0].Items[0].Page = 300
	for _, dst := range []string{"tensor", "unknown", "tensor", id} {
		a.Links = append(a.Links, Link{ID: dst, Kind: "方法相似", Reason: "共同讨论误差"})
	}
	msg, e := json.Marshal(a)
	if e != nil {
		t.Fatal(e)
	}
	analysis := Request{Action: "apply", ID: id, Raw: string(msg), Revision: p.Revision}
	var parsed Paper
	c.request(analysis, 200, &parsed)
	if parsed.Revision != p.Revision+1 || parsed.Mode != "manual" || !parsed.Star || parsed.Note != note || len(parsed.Data.Links) != 1 || parsed.Data.Links[0].ID != "tensor" {
		t.Fatal("manual analysis merge failed")
	}
	if it := parsed.Data.Branches[0].Items[0]; it.Page != 0 || it.Basis != "待核对" {
		t.Fatal("invalid page was accepted")
	}
	c.request(analysis, 400, nil)
	ask := Request{Action: "answer", ID: id, Question: "为什么可以删去交叉项？", Raw: "根据独立性，中心化之后的交叉项期望为零。", Revision: parsed.Revision}
	var answered Paper
	c.request(ask, 200, &answered)
	if len(answered.Chat) != 1 || answered.Chat[0].Q != ask.Question || answered.Chat[0].A != ask.Raw || answered.Revision != parsed.Revision {
		t.Fatal("follow-up not persisted")
	}
	ask.Question = "请写出具体计算"
	ask.Raw = "右端展开后分别取期望。"
	c.request(ask, 200, &answered)
	if len(answered.Chat) != 2 || answered.Chat[1].A != ask.Raw {
		t.Fatal("second reply not persisted")
	}
	ask.Revision = 0
	c.request(ask, 400, nil)
	c.request(Request{Action: "apply", ID: id, Revision: answered.Revision, Raw: "{\"branches\":[]}"}, 400, nil)
	if !reflect.DeepEqual(c.load(id), answered) {
		t.Fatal("malformed manual import changed record")
	}

	// Check the archive by actually reopening its contents as a library.
	backup := c.request(Request{Action: "backup"}, 200, nil)
	z, e := zip.NewReader(bytes.NewReader(backup), int64(len(backup)))
	if e != nil {
		t.Fatal(e)
	}
	if len(z.File) != 7 {
		t.Fatalf("backup missing files: %d", len(z.File))
	}
	restored := filepath.Join(c.home, "copy")
	if e = os.MkdirAll(filepath.Join(restored, "Papers"), 0700); e != nil {
		t.Fatal(e)
	}
	for _, f := range z.File {
		if !strings.HasPrefix(f.Name, "Papers/") || !filepath.IsLocal(f.Name) {
			t.Fatal("unexpected archive path")
		}
		r, e := f.Open()
		if e != nil {
			t.Fatal(e)
		}
		b, e := io.ReadAll(r)
		r.Close()
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(restored, f.Name), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	c.start(filepath.Join(restored, "Papers"))
	c.request(Request{Action: "init"}, 200, &index)
	if index.Config.Last != id || index.Config.Focus != prefs.Focus || len(index.Papers) != 3 || !reflect.DeepEqual(c.load(id), answered) {
		t.Fatal("restart or backup restore changed data")
	}
	c.request(Request{Action: "remove", ID: id}, 200, &index)
	if len(index.Papers) != 2 {
		t.Fatal("paper was not removed")
	}
	c.request(Request{Action: "source", ID: id}, 404, nil)
	c.request(Request{Action: "load", ID: id}, 400, nil)
	c.request(Request{Action: "remove", ID: "barron"}, 200, nil)
	c.start(c.h.dir)
	c.request(Request{Action: "init"}, 200, &index)
	if len(index.Papers) != 1 || index.Papers[0].ID != "tensor" {
		t.Fatal("removed item reappeared on restart")
	}
}

func TestHubLoopbackIsolation(t *testing.T) {
	c := newHubTest(t)
	self := "http://" + hubTestHost
	for _, tc := range []struct {
		method, host, origin, key, body string
		code                            int
	}{
		{"POST", hubTestHost, self, "", `{"action":"init"}`, 403},
		{"POST", hubTestHost, self, "other", `{"action":"backup"}`, 403},
		{"POST", hubTestHost, "https://example.invalid", hubTestToken, `{"action":"init"}`, 403},
		{"POST", "example.invalid", "", hubTestToken, `{"action":"init"}`, 403},
		{"GET", hubTestHost, self, hubTestToken, `{"action":"init"}`, 403},
		{"POST", hubTestHost, self, hubTestToken, "{", 400},
		{"POST", hubTestHost, self, hubTestToken, `{"action":"load","id":"../preferences"}`, 400},
		{"POST", hubTestHost, self, hubTestToken, `{"action":"init"}`, 200},
	} {
		r := httptest.NewRequest(tc.method, "http://"+tc.host+"/api", strings.NewReader(tc.body))
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("X-Akasha", tc.key)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		c.handler.ServeHTTP(w, r)
		if w.Code != tc.code {
			t.Fatalf("expected %d, got %d: %+v", tc.code, w.Code, tc)
		}
		if w.Header().Get("Access-Control-Allow-Origin") != "" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
			t.Fatal("missing loopback isolation controls")
		}
		if tc.code != 200 && strings.Contains(w.Body.String(), c.home) {
			t.Fatal("path in rejected response")
		}
	}
}

func TestHubRejectsInvalidInput(t *testing.T) {
	c := newHubTest(t)
	for _, q := range []Request{
		{Action: "import", Name: "bad.exe", File: []byte("a"), Pages: []string{"b"}},
		{Action: "import", Name: "empty.txt"},
		{Action: "import", Name: "long.pdf", File: []byte("a"), Pages: make([]string, 501)},
		{Action: "settings", Engine: "unknown"},
		{Action: "apply", ID: "tensor", Raw: "not JSON"},
		{Action: "answer", ID: "tensor", Question: "", Raw: "回复"},
		{Action: "answer", ID: "tensor", Question: "问题", Raw: "   "},
		{Action: "settings", Engine: "codex"},
		{Action: "settings", Engine: "api"},
		{Action: "install"}, {Action: "status"}, {Action: "desktop-launch"}, {Action: "login"},
		{Action: "import", Name: "invalid.pdf", Pages: []string{"x"}, File: []byte("not a pdf")},
		{Action: "import", Name: "invalid.txt", Pages: []string{"x"}, File: []byte{0xff}},
	} {
		c.request(q, 400, nil)
	}
	if len(c.h.records) != 2 {
		t.Fatal("failed operation modified records")
	}
}

func TestHubManualRoundTrip(t *testing.T) {
	c := newHubTest(t)
	const marker = "Private fixture only"

	q := Request{Action: "import", Name: "one.txt", Title: "Test", File: []byte(marker), Pages: []string{marker}}
	var result struct{ ID string }
	c.request(q, 200, &result)
	original := c.load(result.ID)
	raw := original.Data
	raw.Summary = "此处为模拟精读结果"
	b, e := json.Marshal(raw)
	if e != nil {
		t.Fatal(e)
	}
	c.request(Request{Action: "apply", ID: result.ID, Revision: original.Revision, Raw: "\x60\x60\x60json\n" + string(b) + "\n\x60\x60\x60"}, 200, nil)
	applied := c.load(result.ID)
	if applied.Mode != "manual" || applied.Revision != original.Revision+1 || !reflect.DeepEqual(raw, applied.Data) {
		t.Fatal("manual update did not survive reloading")
	}
}

func TestMigratePreviousPreferences(t *testing.T) {
	for _, engine := range []string{"codex", "desktop", "api", "manual", "local"} {
		t.Run(engine, func(t *testing.T) {
			c := newHubTest(t)
			const note = "原有笔记不可丢失"
			c.request(Request{Action: "note", ID: "tensor", Note: note}, 200, nil)
			c.request(Request{Action: "star", ID: "tensor", Star: true}, 200, nil)
			c.request(Request{Action: "remove", ID: "barron"}, 200, nil)
			original := c.load("tensor")
			prefs := Map{"engine": engine, "focus": "假设的来源", "last": "tensor", "model": "old-model", "auto": false, "relate": true}
			if engine == "desktop" {
				prefs["version"] = 2
			}
			b, _ := json.Marshal(prefs)
			if e := writeSafe(c.h.path("preferences", ".json"), b); e != nil {
				t.Fatal(e)
			}
			c.start(c.h.dir)
			var out hubTestState
			c.request(Request{Action: "init"}, 200, &out)
			expected := "manual"
			if engine == "local" {
				expected = "local"
			}
			if out.Config.Engine != expected || out.Config.Model != "" || out.Config.Focus != "假设的来源" || out.Config.Auto || !out.Config.Relate || out.Config.Version != 3 || len(out.Papers) != 1 || !reflect.DeepEqual(c.load("tensor"), original) {
				t.Fatal("migration changed data", out)
			}
			// Explicit opt-in should persist without any network/login side effect.
			c.request(Request{Action: "settings", Engine: "plan", Model: "chosen-model"}, 200, nil)
			c.start(c.h.dir)
			if c.h.cfg.Engine != "plan" || c.h.cfg.Model != "chosen-model" {
				t.Fatal("plan reset on restart")
			}
		})
	}
}
func TestCorruptRecordAndPreferences(t *testing.T) {
	c := newHubTest(t)
	q := Request{Action: "import", Name: "paper.md", Pages: []string{"正文"}, File: []byte("正文")}
	var item struct{ ID string }
	c.request(q, 200, &item)
	for _, id := range []string{"preferences", item.ID} {
		if e := writeSafe(c.h.path(id, ".json"), []byte("{broken")); e != nil {
			t.Fatal(e)
		}
	}
	c.start(c.h.dir)
	if len(c.h.warnings) < 2 || len(c.h.records) != 2 {
		t.Fatal("missing corruption warnings", c.h.warnings)
	}
	c.request(q, 400, nil)
	data, e := os.ReadFile(c.h.path(item.ID, ".json"))
	if e != nil || string(data) != "{broken" {
		t.Fatal("corrupt file not preserved")
	}
}
func TestMissingSourceRepair(t *testing.T) {
	c := newHubTest(t)
	q := Request{Action: "import", Name: "paper.md", Pages: []string{"正文"}, File: []byte("正文")}
	var item struct {
		ID                  string
		Restored, Duplicate bool
	}
	c.request(q, 200, &item)
	c.request(Request{Action: "note", ID: item.ID, Note: "保留笔记"}, 200, nil)
	original := c.load(item.ID)
	if e := os.Remove(c.h.path(item.ID, ".source")); e != nil {
		t.Fatal(e)
	}
	c.start(c.h.dir)
	if len(c.h.warnings) == 0 {
		t.Fatal("missing source warning")
	}
	c.request(Request{Action: "backup"}, 500, nil)
	c.request(Request{Action: "source", ID: item.ID}, 404, nil)
	c.request(q, 200, &item)
	if !item.Restored || !item.Duplicate || !reflect.DeepEqual(c.load(item.ID), original) {
		t.Fatal("reimport should restore original without overwriting notes")
	}
	c.request(Request{Action: "backup"}, 200, nil)
	if !bytes.Equal(q.File, c.request(Request{Action: "source", ID: item.ID}, 200, nil)) {
		t.Fatal("restored mismatch")
	}
}
func TestLibrarySymlinkIsNotRead(t *testing.T) {
	c := newHubTest(t)
	q := Request{Action: "source", ID: "tensor"}
	name := c.h.path(q.ID, ".source")
	if e := os.Remove(name); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(c.h.path("barron", ".source"), name); e != nil {
		t.Fatal(e)
	}
	c.request(q, 404, nil)
	c.request(Request{Action: "backup"}, 500, nil)
}

func TestBackupIncludesOnlyLibraryFiles(t *testing.T) {
	c := newHubTest(t)
	for _, leaf := range []string{"other.json", "other.source", "plan.vault", "../plan.vault", "tensor.json"} {
		if err := writeSafe(filepath.Join(c.h.dir, leaf), []byte("{invalid")); err != nil {
			t.Fatal(err)
		}
	}
	c.start(c.h.dir)
	b := c.request(Request{Action: "backup"}, 200, nil)
	z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if e != nil || len(z.File) != 5 {
		t.Fatal("invalid backup")
	}
	found := false
	for _, f := range z.File {
		if strings.Contains(f.Name, "other") || strings.Contains(f.Name, "vault") {
			t.Fatal("unrelated file in backup")
		}
		if f.Name == "Papers/tensor.json" {
			found = true
		}
	}
	if !found {
		t.Fatal("backup must preserve damaged records for recovery")
	}
}

// Exercise net/http's real header parsing and POST policy through an
// ephemeral loopback socket, entirely against throwaway fixture data.
func TestLoopbackBrowserBoundary(t *testing.T) {
	c := newHubTest(t)
	srv := httptest.NewUnstartedServer(nil)
	if !strings.HasPrefix(srv.Listener.Addr().String(), "127.0.0.1:") {
		srv.Close()
		t.Skip("requires IPv4 loopback")
	}
	srv.Config.Handler = c.h.handler(srv.Listener.Addr().String(), hubTestToken)
	srv.Start()
	defer srv.Close()
	client := srv.Client()
	client.CheckRedirect = func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }
	tests := []struct {
		name, method, path string
		mutate             func(*http.Request)
		code               int
	}{
		{"valid", "POST", "/api", nil, 200},
		{"no-origin", "POST", "/api", func(r *http.Request) { r.Header.Del("Origin") }, 403},
		{"opaque-origin", "POST", "/api", func(r *http.Request) { r.Header.Set("Origin", "null") }, 403},
		{"duplicate-origin", "POST", "/api", func(r *http.Request) { r.Header.Add("Origin", "https://example.invalid") }, 403},
		{"other-port", "POST", "/api", func(r *http.Request) { r.Header.Set("Origin", "http://127.0.0.1:1") }, 403},
		{"extra-key", "POST", "/api", func(r *http.Request) { r.Header.Add("X-Akasha", "second") }, 403},
		{"no-key", "POST", "/api", func(r *http.Request) { r.Header.Del("X-Akasha") }, 403},
		{"other-site", "POST", "/api", func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }, 403},
		{"legacy-browser", "POST", "/api", func(r *http.Request) { r.Header.Del("Sec-Fetch-Site") }, 200},
		{"simple-body", "POST", "/api", func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }, 403},
		{"encoded-body", "POST", "/api", func(r *http.Request) { r.Header.Set("Content-Encoding", "gzip") }, 403},
		{"duplicate-type", "POST", "/api", func(r *http.Request) { r.Header.Add("Content-Type", "text/plain") }, 403},
		{"preflight", "OPTIONS", "/api", nil, 403},
		{"host", "POST", "/api", func(r *http.Request) { r.Host = "example.invalid" }, 403},
		{"query", "POST", "/api?debug=1", nil, 403},
		{"alternate-path", "POST", "/%61pi", nil, 403},
		{"static-get", "GET", "/", func(r *http.Request) { r.Header = make(http.Header) }, 200},
		{"static-post", "POST", "/app.js", nil, 403},
		{"static-no-directory", "GET", "/vendor/", nil, 404},
		{"static-no-vault", "GET", "/plan.vault", nil, 404},
		{"static-no-paper", "GET", "/Papers/tensor.source", nil, 404},
		{"static-no-parent", "GET", "/../sample/tensor.md", nil, 404},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequest(tc.method, srv.URL+tc.path, strings.NewReader(`{"action":"init"}`))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Origin", srv.URL)
			req.Header.Set("Sec-Fetch-Site", "same-origin")
			req.Header.Set("Content-Type", "application/json; charset=utf-8")
			req.Header.Set("X-Akasha", hubTestToken)
			if tc.mutate != nil {
				tc.mutate(req)
			}
			res, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			b, err := io.ReadAll(res.Body)
			if err != nil {
				t.Fatal(err)
			}
			if res.StatusCode != tc.code {
				t.Fatalf("got %d want %d", res.StatusCode, tc.code)
			}
			if res.Header.Get("Access-Control-Allow-Origin") != "" || res.Header.Get("Cache-Control") != "no-store" ||
				res.Header.Get("X-Frame-Options") != "DENY" || res.Header.Get("Cross-Origin-Resource-Policy") != "same-origin" {
				t.Fatal("local privacy headers missing")
			}
			if bytes.Contains(b, []byte(hubTestToken)) || ((tc.code != 200 || tc.method == "GET") && bytes.Contains(b, []byte(c.home))) {
				t.Fatal("sensitive data in reply")
			}
		})
	}
}

func TestLocalDirectoryBoundary(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "Papers")
	if err := localDirectory(path); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "Other")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if localDirectory(link) == nil {
		t.Fatal("followed library link")
	}
	if err := os.Chmod(path, 0777); err != nil {
		t.Fatal(err)
	}
	if localDirectory(path) == nil {
		t.Fatal("accepted world-writable library dir")
	}
}

func TestBackupSettingsAllowlist(t *testing.T) {
	c := newHubTest(t)
	marker := "sensitive-test-field"
	b, err := json.Marshal(c.h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	var obj Map
	if err = json.Unmarshal(b, &obj); err != nil {
		t.Fatal(err)
	}
	obj["legacyToken"] = marker
	b, _ = json.Marshal(obj)
	if err = writeSafe(c.h.path("preferences", ".json"), b); err != nil {
		t.Fatal(err)
	}
	c.start(c.h.dir)
	archive := c.request(Request{Action: "backup"}, 200, nil)
	z, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(data, []byte(marker)) {
			t.Fatal("unknown preference leaked into backup")
		}
	}
}
