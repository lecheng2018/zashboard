package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const fixture = `# keep this setting
mixed-port: 17890
dns:
  enable: false
proxy-groups:
  - name: Main
    type: select
    proxies: [DIRECT]
rules:
  - MATCH,DIRECT
`

func TestCompose(t *testing.T) {
	record, err := importRecord([]byte(fixture))
	if err != nil {
		t.Fatal(err)
	}
	model := record.Model
	model.Rules = []Rule{{Type: "DOMAIN-SUFFIX", Value: "example.com", Target: "Main", Enabled: true}, {Type: "DOMAIN", Value: "disabled.test", Target: "missing", Enabled: false}}
	model.RuleProviders["AI"] = Object{"type": "inline", "behavior": "domain", "payload": []string{"+.example.org"}}
	model.Categories = []Category{{Name: "AI", Provider: "AI", Target: "Main", Enabled: true}}
	raw, err := compose(record, model)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "# keep this setting") || !strings.Contains(string(raw), "enable: false") {
		t.Fatal("unmanaged configuration was lost")
	}
	doc, err := decodeConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	var rules []string
	field(doc, "rules").Decode(&rules)
	if strings.Join(rules, ";") != "DOMAIN-SUFFIX,example.com,Main;RULE-SET,AI,Main;MATCH,DIRECT" {
		t.Fatal(rules)
	}
	again, err := compose(record, model)
	if err != nil || string(again) != string(raw) {
		t.Fatal("composition is not repeatable")
	}
	for _, value := range []string{"https://example.com", "example.com,REJECT", "*.example.com", "127.0.0.1"} {
		model.Rules[0].Value = value
		if _, err := compose(record, model); err == nil {
			t.Fatalf("accepted invalid domain %q", value)
		}
	}
	model.Rules = nil
	model.Groups[0]["use"] = []string{"missing"}
	if _, err := compose(record, model); err == nil {
		t.Fatal("accepted missing provider reference")
	}
	for _, raw := range []string{"a: 1\na: 2", "a: 1\n---\nb: 2", "[]"} {
		if _, err := importRecord([]byte(raw)); err == nil {
			t.Fatalf("accepted invalid config %q", raw)
		}
	}
}

func testManager(t *testing.T, core http.HandlerFunc) *Manager {
	t.Helper()
	server := httptest.NewServer(core)
	t.Cleanup(server.Close)
	u, _ := url.Parse(server.URL)
	dir := t.TempDir()
	config := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(config, []byte(fixture), 0600); err != nil {
		t.Fatal(err)
	}
	m := &Manager{config: config, workdir: dir, state: filepath.Join(dir, "state"), core: u, token: "manager-test-secret", coreToken: "core-test-value", client: server.Client()}
	if err := m.initialize(); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestAuthenticationAndDraft(t *testing.T) {
	m := testManager(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+"core-test-value" {
			t.Error("core authentication not rewritten")
		}
		w.WriteHeader(204)
	})
	handler := m.handler(t.TempDir())
	request := func(method, path, token, origin, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	if w := request("GET", "/manager/state", "", "", ""); w.Code != 401 {
		t.Fatal(w.Code)
	}
	if w := request("GET", "/manager/state?token="+m.token, "", "", ""); w.Code != 401 {
		t.Fatal(w.Code)
	}
	if w := request("GET", "/manager/state", m.token, "http://other.test", ""); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if w := request("GET", "/version", m.token, "", ""); w.Code != 204 {
		t.Fatal(w.Code)
	}
	state, _, before, err := m.load()
	if err != nil {
		t.Fatal(err)
	}
	state.Model.Rules = []Rule{{Type: "DOMAIN", Value: "example.com", Target: "DIRECT", Enabled: true}}
	body := string(marshal(Request{Revision: state.Revision, Model: state.Model}))
	if w := request("POST", "/manager/draft", m.token, "", body); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request("POST", "/manager/draft", m.token, "", body); w.Code != 409 {
		t.Fatal("stale revision accepted", w.Code)
	}
	after, _ := m.snapshot()
	if string(before.Config) != string(after.Config) {
		t.Fatal("draft changed running file")
	}
	info, _ := os.Stat(m.path("draft"))
	if info.Mode().Perm() != 0600 {
		t.Fatal(info.Mode())
	}
	state, _, _, _ = m.load()
	if !state.Dirty {
		t.Fatal("draft not loaded")
	}
	os.WriteFile(m.config, append(before.Config, []byte("\n# external edit\n")...), 0600)
	state, _, _, _ = m.load()
	if !state.Conflict {
		t.Fatal("external edit not detected")
	}
}

func TestTransactionRecovery(t *testing.T) {
	reject := false
	m := testManager(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		if body["path"] == "" {
			t.Error("reload missing path")
		}
		if reject {
			reject = false
			w.WriteHeader(500)
			return
		}
		w.WriteHeader(204)
	})
	before, _ := m.snapshot()
	record, _ := importRecord([]byte(fixture + "\n# after\n"))
	after := Snapshot{Config: []byte(record.Base), Record: marshal(record)}
	if err := m.transaction(before, after); err != nil {
		t.Fatal(err)
	}
	got, _ := m.snapshot()
	if string(got.Config) != string(after.Config) {
		t.Fatal("not applied")
	}
	reject = true
	if err := m.transaction(after, before); err == nil {
		t.Fatal("reload failure ignored")
	}
	got, _ = m.snapshot()
	if string(got.Config) != string(after.Config) {
		t.Fatal("failed apply was not restored")
	}
	if _, err := os.Stat(m.path("pending")); !os.IsNotExist(err) {
		t.Fatal("completed recovery left journal")
	}
	atomicWrite(m.path("pending"), marshal(before))
	if err := m.initialize(); err != nil {
		t.Fatal(err)
	}
	got, _ = m.snapshot()
	if string(got.Config) != string(before.Config) {
		t.Fatal("startup recovery failed")
	}
}
