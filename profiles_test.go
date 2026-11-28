package main

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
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
