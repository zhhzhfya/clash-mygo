package main

import (
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

const snapshotTestYAML = `port: 7890
proxies:
- name: Good Node
  type: ss
  server: good.example.com
  port: 8388
- name: Bad Node
  type: ss
  server: bad.example.com
  port: 8389
- name: Slow Node
  type: vmess
  server: slow.example.com
  port: 443
proxy-groups:
- name: Proxy
  type: select
  proxies:
  - Good Node
  - Bad Node
  - DIRECT
- name: Fallback
  type: fallback
  proxies:
  - Slow Node
  - Good Node
rules:
- DOMAIN,example.com,Proxy
subscriptions:
- name: should-be-removed
  url: http://example.com
`

func TestBuildSnapshotYAMLRemovesFailedNodes(t *testing.T) {
	failed := map[string]bool{"Bad Node": true, "Slow Node": true}
	out, pc, gc, rc, err := buildSnapshotYAML([]byte(snapshotTestYAML), failed)
	if err != nil {
		t.Fatalf("buildSnapshotYAML: %v", err)
	}
	if pc != 1 {
		t.Errorf("proxy count = %d, want 1 (only Good Node survives)", pc)
	}
	if gc != 2 {
		t.Errorf("group count = %d, want 2", gc)
	}
	if rc != 1 {
		t.Errorf("rule count = %d, want 1", rc)
	}

	var doc map[string]any
	if err := yaml.Unmarshal(out, &doc); err != nil {
		t.Fatalf("unmarshal snapshot: %v", err)
	}
	// 顶层 proxies 只剩 Good Node。
	proxies, _ := doc["proxies"].([]any)
	if len(proxies) != 1 {
		t.Fatalf("proxies len = %d, want 1", len(proxies))
	}
	if name, _ := proxies[0].(map[string]any)["name"].(string); name != "Good Node" {
		t.Errorf("surviving proxy = %q, want Good Node", name)
	}
	// 每个 group 的成员里不能再出现被删节点（避免悬空引用）。
	groups, _ := doc["proxy-groups"].([]any)
	for _, g := range groups {
		gm, _ := g.(map[string]any)
		members, _ := gm["proxies"].([]any)
		for _, m := range members {
			if m == "Bad Node" || m == "Slow Node" {
				t.Errorf("group %v still references removed node %v", gm["name"], m)
			}
		}
	}
	// DIRECT 是内建策略，必须保留。
	proxyGroup0, _ := groups[0].(map[string]any)
	members0, _ := proxyGroup0["proxies"].([]any)
	foundDirect := false
	for _, m := range members0 {
		if m == "DIRECT" {
			foundDirect = true
		}
	}
	if !foundDirect {
		t.Error("DIRECT strategy was removed from group")
	}
	// subscriptions 必须被清除，避免快照再合并其它订阅。
	if _, ok := doc["subscriptions"]; ok {
		t.Error("subscriptions field should be removed from snapshot")
	}
	// 规则保留。
	if !strings.Contains(string(out), "DOMAIN,example.com,Proxy") {
		t.Error("rule lost in snapshot")
	}
	// 基础字段保留。
	if doc["port"] != 7890 {
		t.Errorf("port = %v, want 7890", doc["port"])
	}
}

func TestBuildSnapshotYAMLNoFailedNodes(t *testing.T) {
	out, pc, gc, rc, err := buildSnapshotYAML([]byte(snapshotTestYAML), nil)
	if err != nil {
		t.Fatalf("buildSnapshotYAML: %v", err)
	}
	if pc != 3 || gc != 2 || rc != 1 {
		t.Errorf("counts = %d/%d/%d, want 3/2/1", pc, gc, rc)
	}
	var doc map[string]any
	_ = yaml.Unmarshal(out, &doc)
	proxies, _ := doc["proxies"].([]any)
	if len(proxies) != 3 {
		t.Errorf("proxies len = %d, want 3", len(proxies))
	}
}

func TestBuildSnapshotYAMLInvalidInput(t *testing.T) {
	if _, _, _, _, err := buildSnapshotYAML([]byte("not: [valid"), nil); err == nil {
		t.Error("expected error for invalid YAML")
	}
}

func TestSnapshotNameFormat(t *testing.T) {
	now := time.Date(2026, 12, 8, 16, 31, 42, 0, time.UTC)
	got := snapshotName("my-subscription", now)
	want := "my-subscription_20261208163142"
	if got != want {
		t.Errorf("snapshotName = %q, want %q", got, want)
	}
}

func TestSameProfiles(t *testing.T) {
	a := []profile{{Name: "local"}, {Name: "sub1", URL: "http://x", ProxyCount: 3}}
	b := []profile{{Name: "local"}, {Name: "sub1", URL: "http://x", ProxyCount: 3}}
	if !sameProfiles(a, b) {
		t.Error("identical lists should be equal")
	}
	b[1].ProxyCount = 4
	if sameProfiles(a, b) {
		t.Error("different field should not be equal")
	}
	b[1].ProxyCount = 3
	b = append(b, profile{Name: "sub2"})
	if sameProfiles(a, b) {
		t.Error("different length should not be equal")
	}
}

func TestSyncProfileItemsLocalFirst(t *testing.T) {
	a := &app{
		profiles: profileStore{
			Active: "sub1",
			Profiles: []profile{
				{Name: "sub1", URL: "http://x"},
				{Name: "snap1"},
			},
		},
	}
	a.initSignals()
	items := a.profileItems.Get()
	if len(items) != 3 {
		t.Fatalf("items len = %d, want 3", len(items))
	}
	if items[0].Name != localProfile {
		t.Errorf("first item = %q, want local", items[0].Name)
	}
	if items[1].Name != "sub1" || items[2].Name != "snap1" {
		t.Errorf("items order = %q/%q, want sub1/snap1", items[1].Name, items[2].Name)
	}
}
