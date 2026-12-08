package main

import (
	"encoding/base64"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestImportNameFromPath(t *testing.T) {
	cases := []struct{ path, want string }{
		{filepath.Join("some", "dir", "my-sub.yaml"), "my-sub"},
		{filepath.Join("some", "dir", "config.yml"), "config"},
		{"plain.yaml", "plain"},
		{"  spaced name .YAML  ", "spaced name"},
		{filepath.Join("dir", "noext"), "noext"},
	}
	for _, tc := range cases {
		if got := importNameFromPath(tc.path); got != tc.want {
			t.Errorf("importNameFromPath(%q) = %q, want %q", tc.path, got, tc.want)
		}
	}
}

func TestIsYAMLPath(t *testing.T) {
	for _, p := range []string{"a.yaml", "a.yml", "A.YAML", "dir/b.YmL"} {
		if !isYAMLPath(p) {
			t.Errorf("isYAMLPath(%q) = false, want true", p)
		}
	}
	for _, p := range []string{"a.txt", "a.yaml.bak", "noext", ""} {
		if isYAMLPath(p) {
			t.Errorf("isYAMLPath(%q) = true, want false", p)
		}
	}
}

func TestBuildImportedProfile(t *testing.T) {
	src := []byte(`proxies:
  - name: node1
    type: ss
    server: 1.2.3.4
    port: 8388
  - name: node2
    type: ss
    server: 5.6.7.8
    port: 8388
proxy-groups:
  - name: Proxy
    type: select
    proxies: [node1, node2]
rules:
  - DOMAIN,example.com,Proxy
  - MATCH,Proxy
subscriptions:
  - url: http://should-be-removed
`)
	p, data, err := buildImportedProfile("my-config", src)
	if err != nil {
		t.Fatalf("buildImportedProfile: %v", err)
	}
	if p.Name != "my-config" {
		t.Errorf("Name = %q, want my-config", p.Name)
	}
	if p.URL != "" {
		t.Errorf("URL = %q, want empty (local profile)", p.URL)
	}
	if p.ProxyCount != 2 || p.GroupCount != 1 || p.RuleCount != 2 {
		t.Errorf("counts = %d/%d/%d, want 2/1/2", p.ProxyCount, p.GroupCount, p.RuleCount)
	}
	if p.LastUpdated == 0 {
		t.Error("LastUpdated not set")
	}
	var doc map[string]any
	if err := yaml.Unmarshal(data, &doc); err != nil {
		t.Fatalf("unmarshal result: %v", err)
	}
	if _, ok := doc["subscriptions"]; ok {
		t.Error("subscriptions field should be removed from imported config")
	}
	// baseConfigValues 补齐关键启动字段。
	for _, k := range []string{"port", "mode", "external-controller"} {
		if _, ok := doc[k]; !ok {
			t.Errorf("base config field %q not injected", k)
		}
	}
	// 节点/分组/规则都保留。
	if got := countList(doc["proxies"]); got != 2 {
		t.Errorf("result proxies = %d, want 2", got)
	}
	if got := countList(doc["rules"]); got != 2 {
		t.Errorf("result rules = %d, want 2", got)
	}
}

func TestBuildImportedProfileInvalid(t *testing.T) {
	for _, src := range []string{"", "::: not yaml :::\n\tbad"} {
		if _, _, err := buildImportedProfile("bad", []byte(src)); err == nil {
			t.Errorf("expected error for input %q", src)
		}
	}
}

func TestBuildImportedProfileBase64Subscription(t *testing.T) {
	// 少数订阅导出的是 base64 文本，导入也应兼容。
	raw := "proxies:\n  - name: n1\n    type: ss\nrules:\n  - MATCH,DIRECT\n"
	encoded := base64.StdEncoding.EncodeToString([]byte(raw))
	p, _, err := buildImportedProfile("b64", []byte(encoded))
	if err != nil {
		t.Fatalf("buildImportedProfile(base64): %v", err)
	}
	if p.ProxyCount != 1 || p.RuleCount != 1 {
		t.Errorf("counts = %d/%d, want 1/1", p.ProxyCount, p.RuleCount)
	}
}
