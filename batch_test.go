package main

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// 收集节点：去重、排除组自身与 DIRECT/REJECT、排除不在 /proxies 中的名字。
func TestCollectProxyNames(t *testing.T) {
	groups := []proxyGroup{
		{Name: "自动选择", Proxies: []string{"sg", "jp", "自动选择"}},
		{Name: "低延迟", Proxies: []string{"jp", "us", "DIRECT"}},
		{Name: "故障转移", Proxies: []string{"sg", "ghost"}},
	}
	proxies := map[string]proxyInfo{
		"sg":     {Name: "sg", Type: "ss"},
		"jp":     {Name: "jp", Type: "vmess"},
		"us":     {Name: "us", Type: "trojan"},
		"DIRECT": {Name: "DIRECT", Type: "direct"},
	}
	got := collectProxyNames(groups, proxies)
	want := []string{"jp", "sg", "us"}
	if len(got) != len(want) {
		t.Fatalf("names = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("names = %v, want %v", got, want)
		}
	}
}

// 并发控制：16 个节点、上限 4，服务器记录同时在途请求数，不得超过 4。
func TestRunBatchDelayTestLimitsConcurrency(t *testing.T) {
	var inFlight, peak int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cur := atomic.AddInt32(&inFlight, 1)
		for {
			old := atomic.LoadInt32(&peak)
			if cur <= old || atomic.CompareAndSwapInt32(&peak, old, cur) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		atomic.AddInt32(&inFlight, -1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"delay":42}`))
	}))
	defer srv.Close()

	client := newMeowClient(srv.URL, "")
	names := make([]string, 16)
	var mu sync.Mutex
	done := make(map[string]int)
	for i := range names {
		names[i] = "p" + string(rune('a'+i))
	}
	var finished bool
	runBatchDelayTest(client, names, 4,
		func(name string, delay int, err error) {
			if err != nil || delay != 42 {
				t.Errorf("delay %s = %d, err = %v", name, delay, err)
			}
			mu.Lock()
			done[name]++
			mu.Unlock()
		},
		func() { finished = true })

	if !finished {
		t.Error("onFinish not called")
	}
	if len(done) != len(names) {
		t.Errorf("tested %d nodes, want %d", len(done), len(names))
	}
	if p := atomic.LoadInt32(&peak); p > 4 {
		t.Errorf("peak concurrency = %d, want <= 4", p)
	}
}
