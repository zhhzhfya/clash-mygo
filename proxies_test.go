package main

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
)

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

// 回归：批量延迟测速完成后，状态栏显示“测速完成”，节点卡片也必须从
// “测试/测试中”变成具体延迟数字。v1 保留式视图需要显式 bumpUI。
func TestDelayResultTriggersProxyViewRefresh(t *testing.T) {
	old := currentLang
	currentLang = langSimplified
	defer func() { currentLang = old }()

	a := &app{
		router:       ui.NewRouter("/proxy"),
		sidebarWidth: 250,
		language:     languageOptions[0],
		groups: []proxyGroup{{
			Name: "测试组", Type: "select", Proxies: []string{"节点 A"}, Now: "节点 A",
		}},
		proxies:        map[string]proxyInfo{"节点 A": {Name: "节点 A", Delay: 0}},
		measuredDelay:  map[string]int{},
		failedProxies:  map[string]bool{},
		testingProxies: map[string]bool{"节点 A": true},
		batchRun:       1,
		batchTotal:     1,
	}
	tt := ui.NewTester(a.view, 1100, 760)
	if !tt.HasExactText("测试中") {
		t.Fatalf("testing tag missing before result, texts %q", tt.Texts())
	}

	a.applyDelayResult("节点 A", 123, nil, 1)
	tt.Frame()

	if !tt.HasExactText("123") {
		t.Errorf("delay result not shown after test, texts %q", tt.Texts())
	}
	if tt.HasExactText("测试中") {
		t.Errorf("testing tag still shown after result, texts %q", tt.Texts())
	}
}

// 回归：代理组搜索框每输入一个字符都不能丢焦点。
// 旧实现在 OnChange 里 bumpUI，连输入框一起重建，光标跑到别处。
func TestGroupSearchKeepsFocusWhileTyping(t *testing.T) {
	old := currentLang
	currentLang = langSimplified
	defer func() { currentLang = old }()

	a := &app{
		router:       ui.NewRouter("/proxy"),
		sidebarWidth: 250,
		language:     languageOptions[0],
		groups: []proxyGroup{{
			Name: "测试组", Type: "select", Proxies: []string{"FR 节点", "HK 节点"}, Now: "FR 节点",
		}},
		proxies: map[string]proxyInfo{
			"FR 节点": {Name: "FR 节点", Delay: 100},
			"HK 节点": {Name: "HK 节点", Delay: 120},
		},
	}
	tt := ui.NewTester(a.view, 1100, 760)
	if err := tt.Click("搜索节点"); err != nil {
		t.Fatalf("open group search: %v, texts %q", err, tt.Texts())
	}
	tt.Frame()
	if err := tt.Click(tr("proxy.group.searchHint")); err != nil {
		t.Fatalf("focus group search input: %v, texts %q", err, tt.Texts())
	}
	tt.Type("F")
	if !tt.Focused(tr("proxy.group.searchHint")) {
		t.Fatalf("search input lost focus after first character, texts %q", tt.Texts())
	}
	if got := a.groupSearch["测试组"]; got != "F" {
		t.Fatalf("search text = %q, want F", got)
	}
	tt.Type("R")
	if !tt.Focused(tr("proxy.group.searchHint")) {
		t.Fatalf("search input lost focus after second character, texts %q", tt.Texts())
	}
	if got := a.groupSearch["测试组"]; got != "FR" {
		t.Errorf("search text = %q, want FR", got)
	}
}

// 回归：未选中节点卡的延迟小按钮 hover 必须有可见背景反馈。
// 旧实现用 Palette.SurfaceHover(#e9e9ec) 叠在卡片底色 Surface(#f4f4f5) 上，
// 只差十几级灰，鼠标放上去几乎看不出按钮边界。
func TestDelayButtonHoverVisibleOnUnselectedCard(t *testing.T) {
	old := currentLang
	currentLang = langSimplified
	defer func() { currentLang = old }()

	a := &app{
		router:       ui.NewRouter("/proxy"),
		sidebarWidth: 250,
		language:     languageOptions[0],
		groups: []proxyGroup{{
			Name: "测试组", Type: "select", Proxies: []string{"节点 A", "节点 B"}, Now: "节点 B",
		}},
		proxies: map[string]proxyInfo{
			"节点 A": {Name: "节点 A", Delay: 321}, // 未选中卡
			"节点 B": {Name: "节点 B", Delay: 100},
		},
	}
	tt := ui.NewTester(a.view, 1100, 760)
	r, ok := tt.Find("321")
	if !ok {
		t.Fatalf("delay button 321 not found, texts %q", tt.Texts())
	}
	// 取按钮左内边距处的像素，避开中间的数字文字。
	sample := func() [3]uint32 {
		img := tt.Image()
		p := image.Pt(int(r.X)+2, int(r.Y+r.H/2))
		rr, gg, bb, _ := img.At(p.X, p.Y).RGBA()
		return [3]uint32{rr >> 8, gg >> 8, bb >> 8}
	}
	before := sample()
	if err := tt.Hover("321"); err != nil {
		t.Fatalf("hover delay button: %v", err)
	}
	after := sample()
	diff := func(x, y uint32) uint32 {
		if x > y {
			return x - y
		}
		return y - x
	}
	if diff(before[0], after[0]) < 8 && diff(before[1], after[1]) < 8 && diff(before[2], after[2]) < 8 {
		t.Errorf("hover background barely changed (%d,%d,%d -> %d,%d,%d), not visible to user",
			before[0], before[1], before[2], after[0], after[1], after[2])
	}
}

// GridView：同一分组内卡片等宽铺满，窗口变化时保持等宽（列数按 CellSize 变化）。
func TestProxyCardGridViewEqualWidth(t *testing.T) {
	a := &app{
		router:       ui.NewRouter("/proxy"),
		sidebarWidth: 250,
		language:     languageOptions[0],
		groups: []proxyGroup{{
			Name: "测试组", Type: "select", Proxies: []string{"短", "一个比较长的节点名字用于撑开卡片", "中等长度节点"}, Now: "短",
		}},
		proxies: map[string]proxyInfo{
			"短": {Name: "短"}, "一个比较长的节点名字用于撑开卡片": {Name: "一个比较长的节点名字用于撑开卡片"}, "中等长度节点": {Name: "中等长度节点"},
		},
	}
	names := []string{"短", "一个比较长的节点名字用于撑开卡片", "中等长度节点"}
	tt := ui.NewTester(a.view, 1000, 760)
	infoOf := func(name string) ui.AccessInfo {
		info, ok := tt.AccessNamed(name)
		if !ok {
			t.Fatalf("node card %q not found", name)
		}
		return info
	}
	tt.Frame()
	// 等分宽度有极小浮点差，用 0.01px 容差。
	equalWidth := func(got, want float32) bool {
		d := got - want
		if d < 0 {
			d = -d
		}
		return d < 0.01
	}
	// 所有卡片等宽（GridView 单元格等分铺满），与名字长短无关。
	w0 := infoOf("短").Bounds.W
	for _, name := range names {
		if got := infoOf(name).Bounds.W; !equalWidth(got, w0) {
			t.Errorf("card %q width %.1f != first %.1f; want equal width", name, got, w0)
		}
	}
	// 卡片宽度不小于 CellSize 最小宽度。
	if w0 < proxyCardFixedWidth {
		t.Errorf("card width %.1f < CellSize min %.1f", w0, proxyCardFixedWidth)
	}
	// 窗口变化：可见卡片仍等宽。GridView 是虚拟化列表，列数变化后
	// 行高按 rows 估计可能不足，部分卡片不在视图内（AccessNamed 取不到），跳过。
	for win := 1000; win >= 700; win -= 10 {
		tt.Resize(float32(win), 760)
		tt.Frame()
		first, ok := tt.AccessNamed("短")
		if !ok || first.Bounds.W == 0 {
			continue // 被虚拟化回收（AccessInfo 仍在但宽度为 0）
		}
		w := first.Bounds.W
		for _, name := range names {
			info, ok := tt.AccessNamed(name)
			if !ok || info.Bounds.W == 0 {
				continue // 被虚拟化回收（AccessInfo 仍在但宽度为 0）
			}
			if got := info.Bounds.W; !equalWidth(got, w) {
				t.Fatalf("window %d: card %q width %.1f != %.1f; want equal width", win, name, got, w)
			}
		}
	}
}

// 测速结果写入触发 bumpUI 重建时，GridView 卡片宽度保持稳定。
func TestProxyCardWidthStableOnSpeedUpdate(t *testing.T) {
	a := &app{
		router:       ui.NewRouter("/proxy"),
		sidebarWidth: 250,
		language:     languageOptions[0],
		groups: []proxyGroup{{
			Name: "测试组", Type: "select", Proxies: []string{"A", "B", "C"}, Now: "A",
		}},
		proxies: map[string]proxyInfo{
			"A": {Name: "A"}, "B": {Name: "B"}, "C": {Name: "C"},
		},
	}
	tt := ui.NewTester(a.view, 1000, 760)
	tt.Frame()
	info, ok := tt.AccessNamed("A")
	if !ok {
		t.Fatal("node card not found")
	}
	before := info.Bounds.W

	a.nodeSpeeds = map[string]float64{"A": 12.3, "B": 45.6, "C": 78.9}
	a.bumpUI()
	tt.Frame()
	info, ok = tt.AccessNamed("A")
	if !ok {
		t.Fatal("node card not found after speed update")
	}
	after := info.Bounds.W
	if after != before {
		t.Errorf("card width changed on speed update: %.1f -> %.1f; want stable", before, after)
	}
}

// GridView 高度必须容纳所有行（含顶部 Padding），否则最后一行被裁、出现滚动条。
// 用 18 个节点在多种窗口宽度下验证最后一行卡片完整可见。
func TestProxyGridViewHeightFitsAllRows(t *testing.T) {
	names := []string{"01", "02", "03", "04", "05", "06", "07", "08", "09", "10", "11", "12", "13", "14", "15", "16", "17", "18"}
	a := &app{
		router:       ui.NewRouter("/proxy"),
		sidebarWidth: 250,
		language:     languageOptions[0],
		groups:       []proxyGroup{{Name: "测试组", Type: "select", Proxies: names, Now: "01"}},
		proxies:      map[string]proxyInfo{},
	}
	for _, n := range names {
		a.proxies[n] = proxyInfo{Name: n}
	}
	for _, win := range []float32{900, 1000, 1100, 1200} {
		tt := ui.NewTester(a.view, win, 760)
		tt.Frame()
		// 找到 Y 最大的可见卡片，确认其底部落在窗口内且完整显示。
		var last ui.AccessInfo
		found := false
		for _, n := range names {
			info, ok := tt.AccessNamed(n)
			if !ok || info.Bounds.W == 0 || info.Bounds.H == 0 {
				continue
			}
			if !found || info.Bounds.Y > last.Bounds.Y {
				last, found = info, true
			}
		}
		if !found {
			t.Fatalf("window %.0f: no visible card", win)
		}
		if last.Bounds.Y+last.Bounds.H > 760 {
			t.Errorf("window %.0f: last row bottom %.1f exceeds window 760", win, last.Bounds.Y+last.Bounds.H)
		}
	}
}

// 单节点测速结果只写自己的信号，不 bump 页面信号，也不影响其他节点。
func TestNodeSignalIsolatedPerNode(t *testing.T) {
	old := currentLang
	currentLang = langSimplified
	defer func() { currentLang = old }()

	a := &app{
		router:       ui.NewRouter("/proxy"),
		sidebarWidth: 250,
		language:     languageOptions[0],
		cfg:          meowConfig{Port: 7890},
		groups: []proxyGroup{
			{Name: "顶层", Type: "select", Proxies: []string{"节点 A", "节点 B"}, Now: "节点 A"},
		},
		proxies: map[string]proxyInfo{
			"节点 A": {Name: "节点 A"},
			"节点 B": {Name: "节点 B"},
		},
		failedProxies:  map[string]bool{},
		testingProxies: map[string]bool{},
		measuredDelay:  map[string]int{},
	}
	a.initSignals()
	uiRev := a.revs.ui.Peek()
	tt := ui.NewTester(a.view, 1100, 760)
	tt.Frame()

	// 只给 A 写延迟，B 保持原样。
	a.proxies["节点 A"] = proxyInfo{Name: "节点 A", Delay: 88}
	a.syncNodeState("节点 A")
	tt.Frame()

	if got := a.revs.ui.Peek(); got != uiRev {
		t.Errorf("page signal changed %d -> %d; single-node update must not rebuild the page", uiRev, got)
	}
	if !tt.HasText("88") {
		t.Errorf("target node delay not shown, texts %q", tt.Texts())
	}
	if got := a.nodeState("节点 B").Peek(); got != (nodeViewState{}) {
		t.Errorf("other node state changed to %+v; want zero value", got)
	}
}
