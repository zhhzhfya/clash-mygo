package main

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const testSubscriptionYAML = `proxies:
- name: Node A
  type: ss
  server: example.com
  port: 8388
  cipher: aes-256-gcm
  password: secret
proxy-groups:
- name: Proxy
  type: select
  proxies:
  - Node A
rules:
- DOMAIN,example.com,Proxy
subscriptions:
- name: should-be-removed
  url: http://example.com
`

func TestDownloadProfileBuildsStandaloneYAML(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(testSubscriptionYAML))
	}))
	defer srv.Close()

	p, data, err := downloadProfile("test-profile", srv.URL, 3600)
	if err != nil {
		t.Fatal(err)
	}
	if p.ProxyCount != 1 || p.GroupCount != 1 || p.RuleCount != 1 {
		t.Fatalf("counts = %d/%d/%d, want 1/1/1", p.ProxyCount, p.GroupCount, p.RuleCount)
	}
	if p.LastUpdated <= 0 {
		t.Error("LastUpdated should be set")
	}

	var doc map[string]any
	if err := yaml.Unmarshal(data, &doc); err != nil {
		t.Fatalf("generated YAML invalid: %v", err)
	}
	for _, key := range []string{"port", "socks-port", "mode", "external-controller"} {
		if _, ok := doc[key]; !ok {
			t.Errorf("generated profile missing base setting %q", key)
		}
	}
	if _, ok := doc["subscriptions"]; ok {
		t.Error("subscriptions key must not be kept in a standalone profile")
	}
	proxies, ok := doc["proxies"].([]any)
	if !ok || len(proxies) != 1 {
		t.Errorf("proxies = %#v, want one entry", doc["proxies"])
	}
}

func TestDownloadProfileSupportsBase64(t *testing.T) {
	encoded := base64.StdEncoding.EncodeToString([]byte(testSubscriptionYAML))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(encoded))
	}))
	defer srv.Close()

	p, _, err := downloadProfile("base64-profile", srv.URL, 0)
	if err != nil {
		t.Fatal(err)
	}
	if p.ProxyCount != 1 || p.RuleCount != 1 {
		t.Fatalf("base64 counts = %d/%d, want 1/1", p.ProxyCount, p.RuleCount)
	}
}

func TestProfileFileNameSanitizesName(t *testing.T) {
	a := profileFileName("a/b:c", "http://example.com/1")
	b := profileFileName("a/b:c", "http://example.com/1")
	c := profileFileName("a/b:c", "http://example.com/2")
	if a != b {
		t.Fatalf("name should be stable: %q != %q", a, b)
	}
	if a == c {
		t.Fatalf("different URLs should have different files: %q", a)
	}
	if strings.ContainsAny(a, `\/:*?"<>|`) {
		t.Fatalf("filename contains invalid chars: %q", a)
	}
	if !strings.HasSuffix(a, ".yaml") {
		t.Fatalf("filename should end with .yaml: %q", a)
	}
}

func TestProfileStoreRoundTrip(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())

	want := profileStore{
		Active: "sub-1",
		Profiles: []profile{{
			Name:       "sub-1",
			URL:        "http://example.com/sub",
			File:       "abcd_sub-1.yaml",
			ProxyCount: 12,
			RuleCount:  345,
		}},
	}
	if err := saveProfiles(want); err != nil {
		t.Fatal(err)
	}
	got := loadProfiles()
	if got.Active != want.Active || len(got.Profiles) != 1 {
		t.Fatalf("round trip = %#v, want %#v", got, want)
	}
	if got.Profiles[0].File != want.Profiles[0].File || got.Profiles[0].RuleCount != 345 {
		t.Fatalf("profile not preserved: %#v", got.Profiles[0])
	}
}

func TestProfilesDirUsesUserConfigDir(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	dir := profilesDir()
	if dir == "" {
		t.Fatal("profilesDir should resolve")
	}
	// 必须在用户目录下，不能是 exe 同目录（否则升级会丢订阅）。
	userDir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(filepath.Clean(dir), filepath.Clean(userDir)) {
		t.Fatalf("profilesDir = %q, want under user config dir %q", dir, userDir)
	}
	if !strings.HasSuffix(dir, filepath.Join("MeowGo", "profiles")) {
		t.Fatalf("profilesDir = %q, want .../MeowGo/profiles", dir)
	}
}

func TestMigrateProfilesFrom(t *testing.T) {
	root := t.TempDir()
	oldDir := filepath.Join(root, "old", "profiles")
	newDir := filepath.Join(root, "new", "profiles")
	if err := os.MkdirAll(oldDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// 两份订阅 + 一个非 yaml 文件 + 一个子目录，都应只迁移 yaml。
	for name, content := range map[string]string{
		"aaaa_sub1.yaml": "proxies: [a]\n",
		"bbbb_sub2.YAML": "proxies: [b]\n", // 大小写扩展名也认
		"notes.txt":      "should not migrate",
	} {
		if err := os.WriteFile(filepath.Join(oldDir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(oldDir, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}

	n := migrateProfilesFrom(oldDir, newDir)
	if n != 2 {
		t.Fatalf("migrated %d files, want 2", n)
	}
	for name, want := range map[string]string{
		"aaaa_sub1.yaml": "proxies: [a]\n",
		"bbbb_sub2.YAML": "proxies: [b]\n",
	} {
		b, err := os.ReadFile(filepath.Join(newDir, name))
		if err != nil {
			t.Fatalf("migrated %s missing: %v", name, err)
		}
		if string(b) != want {
			t.Fatalf("migrated %s = %q, want %q", name, b, want)
		}
	}
	if _, err := os.Stat(filepath.Join(newDir, "notes.txt")); !os.IsNotExist(err) {
		t.Fatal("non-yaml file should not be migrated")
	}
	// 源文件保留以便回滚。
	if _, err := os.Stat(filepath.Join(oldDir, "aaaa_sub1.yaml")); err != nil {
		t.Fatal("source file should be kept for rollback")
	}

	// 幂等：再跑一次不应重复迁移。
	if n2 := migrateProfilesFrom(oldDir, newDir); n2 != 0 {
		t.Fatalf("second migration moved %d files, want 0", n2)
	}
}

func TestMigrateProfilesFromDoesNotOverwriteExisting(t *testing.T) {
	root := t.TempDir()
	oldDir := filepath.Join(root, "old")
	newDir := filepath.Join(root, "new")
	if err := os.MkdirAll(oldDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(newDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldDir, "sub.yaml"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(newDir, "sub.yaml"), []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}

	if n := migrateProfilesFrom(oldDir, newDir); n != 0 {
		t.Fatalf("migrated %d files, want 0 (target exists)", n)
	}
	b, _ := os.ReadFile(filepath.Join(newDir, "sub.yaml"))
	if string(b) != "new" {
		t.Fatalf("existing target overwritten: %q", b)
	}
}

func TestMigrateProfilesFromSameDirNoop(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sub.yaml"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if n := migrateProfilesFrom(dir, dir); n != 0 {
		t.Fatalf("same-dir migration moved %d files, want 0", n)
	}
}
