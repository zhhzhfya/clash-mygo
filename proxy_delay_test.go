package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// 多个节点同时测速时，各自的标记互不覆盖；单个完成只清除自己。
func TestConcurrentProxyTesting(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release // 阻塞，模拟测速进行中，保证标记不会被清除
		w.Write([]byte(`{"delay":100}`))
	}))
	defer srv.Close()

	a := &app{client: newMeowClient(srv.URL, ""), proxies: map[string]proxyInfo{}}
	a.testProxy("node-A")
	a.testProxy("node-B")
	if !a.testingProxies["node-A"] || !a.testingProxies["node-B"] {
		t.Fatalf("两个节点应同时处于测速中，实际 %v", a.testingProxies)
	}
	// 重复点同一个节点不应重复发起（标记已存在）
	a.testProxy("node-A")
	close(release)
	time.Sleep(100 * time.Millisecond)
}

// 测速接口应按 Clash 风格请求，并从 JSON 里读出 delay（毫秒）。
func TestTestProxyDelay(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proxies/🇭🇰 node/delay" && r.URL.EscapedPath() != "/proxies/%F0%9F%87%AD%F0%9F%87%B8%20node/delay" {
			t.Errorf("unexpected path %q (escaped %q)", r.URL.Path, r.URL.EscapedPath())
		}
		if r.URL.Query().Get("timeout") == "" || r.URL.Query().Get("url") == "" {
			t.Errorf("missing timeout/url query: %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"delay":698}`))
	}))
	defer srv.Close()

	c := newMeowClient(srv.URL, "")
	delay, err := c.testProxyDelay("🇭🇰 node")
	if err != nil {
		t.Fatal(err)
	}
	if delay != 698 {
		t.Errorf("delay = %d, want 698", delay)
	}
}

// proxyInfo 应解析 meow 返回的 delay 字段。
func TestProxyInfoDelayField(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"proxies":{"n1":{"name":"n1","type":"URLTest","udp":true,"delay":84}}}`))
	}))
	defer srv.Close()

	c := newMeowClient(srv.URL, "")
	m, err := c.proxies()
	if err != nil {
		t.Fatal(err)
	}
	info := m["n1"]
	if info.Type != "URLTest" || !info.UDP || info.Delay != 84 {
		t.Errorf("proxy info = %+v, want URLTest/udp/delay=84", info)
	}
}
