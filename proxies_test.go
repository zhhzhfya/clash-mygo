package main

import "testing"

func TestCurrentProxyGroup(t *testing.T) {
	groups := []proxyGroup{
		{Name: "延迟组", Type: "url-test", Now: "延迟节点"},
		{Name: "主组", Type: "select", Now: "当前节点"},
		{Name: "备用组", Type: "select", Now: "备用节点"},
	}
	g, ok := currentProxyGroup(groups)
	if !ok || g.Name != "主组" || g.Now != "当前节点" {
		t.Fatalf("currentProxyGroup = %+v, %v; want 主组/当前节点", g, ok)
	}
	// 没有 select 组时退回任意有当前节点的组。
	g, ok = currentProxyGroup(groups[:1])
	if !ok || g.Now != "延迟节点" {
		t.Fatalf("fallback currentProxyGroup = %+v, %v; want 延迟节点", g, ok)
	}
	if _, ok := currentProxyGroup(nil); ok {
		t.Error("empty groups should not report a current group")
	}
}

// 用户场景：测出某节点延迟后，切换选中节点让 meow 把 delay 清零，
// refresh 用本地缓存回填，速度不应变回"测试"。
func TestMergeMeasuredDelayRestoresAfterSwitch(t *testing.T) {
	a := &app{}

	// 第一次：meow 返回 delay=82，缓存应记下。
	first := map[string]proxyInfo{
		"sg": {Name: "sg", Delay: 82},
	}
	a.mergeMeasuredDelay(first)
	if a.measuredDelay["sg"] != 82 {
		t.Fatalf("cache = %d, want 82", a.measuredDelay["sg"])
	}

	// 切换节点后 meow 把 delay 清零，应从缓存回填。
	afterSwitch := map[string]proxyInfo{
		"sg": {Name: "sg", Delay: 0},
	}
	a.mergeMeasuredDelay(afterSwitch)
	if got := afterSwitch["sg"].Delay; got != 82 {
		t.Errorf("delay after switch = %d, want 82 (restored from cache)", got)
	}
}

// meow 自己给出新延迟时以它为准并同步缓存。
func TestMergeMeasuredDelayPrefersFreshValue(t *testing.T) {
	a := &app{measuredDelay: map[string]int{"sg": 82}}

	fresh := map[string]proxyInfo{
		"sg": {Name: "sg", Delay: 150},
	}
	a.mergeMeasuredDelay(fresh)
	if a.measuredDelay["sg"] != 150 {
		t.Errorf("cache = %d, want 150", a.measuredDelay["sg"])
	}
	if fresh["sg"].Delay != 150 {
		t.Errorf("fresh delay overwritten: got %d, want 150", fresh["sg"].Delay)
	}
}

// 从未测过的节点保持 0，不会被误填。
func TestMergeMeasuredDelayLeavesUntestedZero(t *testing.T) {
	a := &app{measuredDelay: map[string]int{"sg": 82}}

	proxies := map[string]proxyInfo{
		"jp": {Name: "jp", Delay: 0}, // 从没测过
	}
	a.mergeMeasuredDelay(proxies)
	if got := proxies["jp"].Delay; got != 0 {
		t.Errorf("untested node delay = %d, want 0", got)
	}
}

// 排序控件：默认按名称，可切换按延迟（未测速节点排末尾）。
func TestSortedProxyNames(t *testing.T) {
	in := []string{"sg", "us", "jp", "hk"}
	infos := map[string]proxyInfo{
		"sg": {Delay: 120},
		"us": {Delay: 40},
		"jp": {Delay: 0}, // 未测速
		"hk": {Delay: 40},
	}

	// mode 0：按名称，且不改动原始顺序。
	byName := sortedProxyNames(in, infos, nil, 0)
	wantName := []string{"hk", "jp", "sg", "us"}
	for i := range wantName {
		if byName[i] != wantName[i] {
			t.Errorf("by name[%d] = %q, want %q", i, byName[i], wantName[i])
		}
	}
	if in[0] != "sg" {
		t.Errorf("input slice was mutated: %v", in)
	}

	// mode 1：按延迟升序，相同延迟按名称，未测速排末尾。
	byDelay := sortedProxyNames(in, infos, nil, 1)
	wantDelay := []string{"hk", "us", "sg", "jp"}
	for i := range wantDelay {
		if byDelay[i] != wantDelay[i] {
			t.Errorf("by delay[%d] = %q, want %q", i, byDelay[i], wantDelay[i])
		}
	}
}

// mode 2：按下载速度降序，相同速度按名称，没测过速度的排末尾按名称。
func TestSortedProxyNamesByDownload(t *testing.T) {
	in := []string{"sg", "us", "jp", "hk"}
	infos := map[string]proxyInfo{
		"sg": {Delay: 120}, "us": {Delay: 40}, "jp": {Delay: 0}, "hk": {Delay: 40},
	}
	speeds := map[string]float64{
		"us": 5 * 1024 * 1024,
		"sg": 2 * 1024 * 1024,
		"hk": 2 * 1024 * 1024, // 与 sg 相同速度，按名称排
		// jp 没测过速度，应排末尾
	}
	got := sortedProxyNames(in, infos, speeds, 2)
	want := []string{"us", "hk", "sg", "jp"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("by download[%d] = %q, want %q (full: %v)", i, got[i], want[i], got)
		}
	}
	// 原切片未被改动。
	if in[0] != "sg" {
		t.Errorf("input slice was mutated: %v", in)
	}
	// speeds 为空时退化为按名称（都视为未测速）。
	got2 := sortedProxyNames(in, infos, nil, 2)
	want2 := []string{"hk", "jp", "sg", "us"}
	for i := range want2 {
		if got2[i] != want2[i] {
			t.Errorf("by download(nil speeds)[%d] = %q, want %q", i, got2[i], want2[i])
		}
	}
}

// 批量测速收集：代理组也纳入（顶层 select 组的成员多为子组名），
// 只排除 DIRECT/REJECT、空串、不存在于 /proxies 的名字，且全局去重。
func TestCollectProxyNamesIncludesGroups(t *testing.T) {
	groups := []proxyGroup{
		{Name: "起飞", Type: "select", Proxies: []string{
			"DIRECT", "REJECT", "低延迟", "HK 香港", "节点A", "", "幽灵节点",
		}},
		{Name: "低延迟", Type: "url-test", Proxies: []string{"节点A", "节点B"}},
		{Name: "HK 香港", Type: "url-test", Proxies: []string{"节点C"}},
	}
	proxies := map[string]proxyInfo{
		"低延迟": {}, "HK 香港": {}, // 组名在 /proxies 里也存在
		"节点A": {}, "节点B": {}, "节点C": {},
	}

	got := collectProxyNames(groups, proxies)
	want := []string{"HK 香港", "低延迟", "节点A", "节点B", "节点C"}
	if len(got) != len(want) {
		t.Fatalf("got %v (%d), want %v (%d)", got, len(got), want, len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("[%d] = %q, want %q (full got=%v)", i, got[i], want[i], got)
		}
	}
}

// 失败标记：meow 有值时清掉失败标记。
func TestMergeMeasuredDelayClearsFailedOnFreshDelay(t *testing.T) {
	a := &app{failedProxies: map[string]bool{"sg": true}}

	proxies := map[string]proxyInfo{
		"sg": {Name: "sg", Delay: 90},
	}
	a.mergeMeasuredDelay(proxies)
	if a.failedProxies["sg"] {
		t.Error("failed flag should be cleared when meow reports a delay")
	}
}
