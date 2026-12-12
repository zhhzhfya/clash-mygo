package main

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestListenerConfigFromYAML(t *testing.T) {
	yaml := "mixed-port: 7890\nsocks-port: 7891\nport: 7892\nbind-address: 0.0.0.0\n"
	got := listenerConfigFromYAML([]byte(yaml))
	want := listenerConfig{MixedPort: 7890, SocksPort: 7891, HTTPPort: 7892, BindAddress: "0.0.0.0"}
	if got != want {
		t.Errorf("listenerConfigFromYAML = %+v, want %+v", got, want)
	}
}

func TestListenerConfigFromYAMLNullAndNested(t *testing.T) {
	// null → 0（meow 语义：0 表示不监听）；嵌套 port 不能被当成顶层 HTTP 端口。
	yaml := "mixed-port: null\nport: 0\ndns:\n  listen:\n    port: 1053\n"
	got := listenerConfigFromYAML([]byte(yaml))
	if got.MixedPort != 0 || got.HTTPPort != 0 {
		t.Errorf("null/zero ports = %+v, want zeros", got)
	}
	if got.BindAddress != "0.0.0.0" {
		t.Errorf("missing bind-address = %q, want 0.0.0.0", got.BindAddress)
	}
}

func TestApplyListenerOverrides(t *testing.T) {
	c := listenerConfig{MixedPort: 7890, SocksPort: 7891, HTTPPort: 7892, BindAddress: "0.0.0.0"}
	src := "port: 1111\nmixed-port: null\nsocks-port: 3333\nbind-address: 127.0.0.1\nproxies:\n  - port: 443\n"
	got := applyListenerOverrides(src, c)
	for _, want := range []string{
		"mixed-port: 7890", "socks-port: 7891", "port: 7892", "bind-address: 0.0.0.0",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if !strings.Contains(got, "  - port: 443") {
		t.Errorf("nested port was overwritten:\n%s", got)
	}
}

func TestApplyListenerOverridesAppendsMissing(t *testing.T) {
	c := listenerConfig{MixedPort: 7890, SocksPort: 7891, HTTPPort: 7892}
	got := applyListenerOverrides("mode: rule\n", c)
	for _, want := range []string{"mixed-port: 7890", "socks-port: 7891", "port: 7892", "bind-address: 0.0.0.0"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

func TestListenersSaveLoadRoundTrip(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	want := listenerConfig{MixedPort: 7890, SocksPort: 7891, HTTPPort: 7892, BindAddress: "0.0.0.0"}
	if err := saveListeners(want); err != nil {
		t.Fatal(err)
	}
	got, ok := loadListeners()
	if !ok {
		t.Fatal("loadListeners reported file missing after save")
	}
	if got != want {
		t.Errorf("round trip = %+v, want %+v", got, want)
	}
}

func TestLoadOrSeedListenersSeedsFromProfile(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	dir := t.TempDir()
	path := filepath.Join(dir, "profile.yaml")
	src := "mixed-port: 8123\nsocks-port: 8124\nport: 8125\n"
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	got := loadOrSeedListeners(path)
	want := listenerConfig{MixedPort: 8123, SocksPort: 8124, HTTPPort: 8125, BindAddress: "0.0.0.0"}
	if got != want {
		t.Errorf("seeded = %+v, want %+v", got, want)
	}
	// 播种已落盘，再次加载应命中已保存的值。
	if again, ok := loadListeners(); !ok || again != want {
		t.Errorf("persisted = %+v (ok=%v), want %+v", again, ok, want)
	}
}

// 档案里混合端口为 0（默认订阅的 mixed-port: null）时，播种用默认端口，
// 不能把"混合端口关闭"固化成全局值。
func TestLoadOrSeedListenersFallsBackWhenMixedDisabled(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	dir := t.TempDir()
	path := filepath.Join(dir, "profile.yaml")
	if err := os.WriteFile(path, []byte("mixed-port: null\nport: 7890\nsocks-port: 7891\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got := loadOrSeedListeners(path)
	defaults := defaultBaseConfigValues()
	want := listenerConfig{
		MixedPort:   yamlIntValue(defaults["mixed-port"]),
		SocksPort:   yamlIntValue(defaults["socks-port"]),
		HTTPPort:    yamlIntValue(defaults["port"]),
		BindAddress: "0.0.0.0",
	}
	if got != want {
		t.Errorf("seeded = %+v, want defaults %+v", got, want)
	}
}

func TestLoadOrSeedListenersPrefersExisting(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	want := listenerConfig{MixedPort: 9000, SocksPort: 9001, HTTPPort: 9002, BindAddress: "0.0.0.0"}
	if err := saveListeners(want); err != nil {
		t.Fatal(err)
	}
	got := loadOrSeedListeners("nonexistent.yaml")
	if got != want {
		t.Errorf("existing config not preferred: got %+v, want %+v", got, want)
	}
}

func TestHasListenerPatch(t *testing.T) {
	if !hasListenerPatch(map[string]any{"mixed-port": 7890}) {
		t.Error("mixed-port should count")
	}
	if !hasListenerPatch(map[string]any{"port": 7890}) {
		t.Error("port should count")
	}
	if !hasListenerPatch(map[string]any{"bind-address": "0.0.0.0"}) {
		t.Error("bind-address should count")
	}
	if hasListenerPatch(map[string]any{"mode": "rule", "allow-lan": true}) {
		t.Error("non-listener fields should not count")
	}
}

// 集成：切档案时全局端口覆盖档案自带端口，reload 发出的 payload 必须是覆盖后的 YAML。
func TestApplyProfileUsesGlobalListeners(t *testing.T) {
	var gotPayload string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/configs" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{}`)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Payload string `json:"payload"`
		}
		_ = json.Unmarshal(body, &req)
		decoded, _ := base64.StdEncoding.DecodeString(req.Payload)
		gotPayload = string(decoded)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	path := filepath.Join(t.TempDir(), "profile.yaml")
	// 档案自带 0 / 7890 / 7891，全局层是 7890 / 7892 / 7893。
	if err := os.WriteFile(path, []byte("port: 7890\nsocks-port: 7891\nmixed-port: null\nmode: Rule\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	global := listenerConfig{MixedPort: 7890, SocksPort: 7892, HTTPPort: 7893, BindAddress: "0.0.0.0"}
	a := &app{
		client:    newMeowClient(srv.URL, ""),
		proc:      &meowProcess{},
		listeners: &global,
	}
	if err := a.applyProfile(path); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"mixed-port: 7890", "socks-port: 7892", "port: 7893"} {
		if !strings.Contains(gotPayload, want) {
			t.Errorf("reload payload missing %q:\n%s", want, gotPayload)
		}
	}
	for _, line := range strings.Split(gotPayload, "\n") {
		line = strings.TrimSpace(line)
		if line == "port: 7890" || line == "socks-port: 7891" || line == "mixed-port: null" {
			t.Errorf("reload payload still has profile-local line %q:\n%s", line, gotPayload)
		}
	}
	// 档案文件本身也被写入全局端口，restart 回退路径读磁盘同样拿到正确端口。
	b, _ := os.ReadFile(path)
	if got := listenerConfigFromYAML(b); got != global {
		t.Errorf("profile file after apply = %+v, want %+v", got, global)
	}
}

func TestWriteListenerOverrides(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profile.yaml")
	if err := os.WriteFile(path, []byte("port: 1111\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := listenerConfig{MixedPort: 7890, SocksPort: 7891, HTTPPort: 7892, BindAddress: "0.0.0.0"}
	if err := writeListenerOverrides(path, c); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := listenerConfigFromYAML(b); got != c {
		t.Errorf("file after override = %+v, want %+v", got, c)
	}
}
