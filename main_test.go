package main

import (
	"bytes"
	"encoding/json"
	"image/png"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 边框覆盖只改 Border，且浅/深两套色都比 MyGo 默认色更接近各自背景。
func TestSoftBorderTheme(t *testing.T) {
	base := ui.LightTheme()
	got := softBorderTheme(base)
	if got == base {
		t.Fatal("softBorderTheme must return a copy")
	}
	if want := style.Hex("#e8e8ec"); got.Border != want {
		t.Errorf("light border = %v, want %v", got.Border, want)
	}
	if got.Background != base.Background || got.Text != base.Text || got.Dark != base.Dark {
		t.Error("softBorderTheme changed fields other than Border")
	}
	if base.Border != style.Hex("#d9d9de") {
		t.Error("base theme mutated")
	}

	darkBase := ui.DarkTheme()
	dark := softBorderTheme(darkBase)
	if want := style.Hex("#3a3a40"); dark.Border != want {
		t.Errorf("dark border = %v, want %v", dark.Border, want)
	}
	if !dark.Dark {
		t.Error("dark theme lost Dark flag")
	}
}

// 侧栏卡片在视图构建时只建一次，不能把 ui.Theme 捕获进背景色，
// 否则从浅色切到深色后卡片仍是白色，文字却变成浅色。
func TestSidebarCardsFollowThemeSwitch(t *testing.T) {
	old := currentLang
	currentLang = langSimplified
	defer func() { currentLang = old }()

	a := &app{
		router:       ui.NewRouter(defaultRoute),
		sidebarWidth: 250,
		language:     languageOptions[0],
	}
	tt := ui.NewTester(a.view, 1100, 760)

	brightnessAt := func(name string) int {
		info, ok := tt.AccessNamed(name)
		if !ok {
			t.Fatalf("card %q not found", name)
		}
		// 取卡片顶部中间，避开文字与圆角。
		x := int(info.Bounds.X + info.Bounds.W/2)
		y := int(info.Bounds.Y + 4)
		r, g, b, _ := tt.Image().At(x, y).RGBA()
		return int((r+g+b)/3) >> 8
	}

	for _, name := range []string{"/settings", "/subscription", "/proxy"} {
		if got := brightnessAt(name); got < 200 {
			t.Errorf("card %q before switch = %d, want light", name, got)
		}
	}

	tt.SetDark(true)
	for _, name := range []string{"/settings", "/subscription", "/proxy"} {
		if got := brightnessAt(name); got > 100 {
			t.Errorf("card %q after switch = %d, want dark", name, got)
		}
	}
}

// 托盘图标应是合法 PNG，且系统代理开/关使用两张不同的图。
func TestTrayIcon(t *testing.T) {
	off := appIconBytes(32)
	on := appOnIconBytes(32)
	if len(off) == 0 || len(on) == 0 {
		t.Fatal("tray icon bytes empty")
	}
	if bytes.Equal(off, on) {
		t.Error("system proxy on/off tray icons are identical")
	}
	for name, b := range map[string][]byte{"off": off, "on": on} {
		img, err := png.Decode(bytes.NewReader(b))
		if err != nil {
			t.Fatalf("%s tray icon is not a valid PNG: %v", name, err)
		}
		if w, h := img.Bounds().Dx(), img.Bounds().Dy(); w != 32 || h != 32 {
			t.Errorf("%s tray icon size = %dx%d, want 32x32", name, w, h)
		}
	}
	a := &app{systemProxy: true}
	if !bytes.Equal(a.trayIconBytes(), on) {
		t.Error("enabled system proxy must use app_on.png")
	}
	a.systemProxy = false
	if !bytes.Equal(a.trayIconBytes(), off) {
		t.Error("disabled system proxy must use app.png")
	}
	// 界面/窗口/任务栏图标与托盘统一选图：开启用 app_on，关用 app。
	for _, size := range []int{48, 256} {
		if !bytes.Equal(stateIconBytes(true, size), appOnIconBytes(size)) {
			t.Errorf("enabled system proxy must use app_on.png at %dpx", size)
		}
		if !bytes.Equal(stateIconBytes(false, size), appIconBytes(size)) {
			t.Errorf("disabled system proxy must use app.png at %dpx", size)
		}
	}
	// 窗口/任务栏图标应是合法 PNG，且尺寸为 256×256。
	wb := stateIconBytes(true, 256)
	if len(wb) == 0 {
		t.Fatal("stateIconBytes(true, 256) returned empty")
	}
	wimg, err := png.Decode(bytes.NewReader(wb))
	if err != nil {
		t.Fatalf("window icon is not a valid PNG: %v", err)
	}
	if w, h := wimg.Bounds().Dx(), wimg.Bounds().Dy(); w != 256 || h != 256 {
		t.Errorf("window icon size = %dx%d, want 256x256", w, h)
	}
	// 测试环境没有窗口/托盘，状态同步不能 panic。
	a.syncAppIcons()
}

// 视图测试无需真正打开窗口即可运行，也不依赖 meow 正在运行。
func TestPages(t *testing.T) {
	// 显式设为简体中文，避免受其他测试执行顺序影响。
	old := currentLang
	currentLang = langSimplified
	defer func() { currentLang = old }()

	a := &app{
		router:       ui.NewRouter("/overview"),
		sidebarWidth: 250,
		groupType:    "select",
		ruleType:     "DOMAIN",
		ruleTarget:   "DIRECT",
		language:     languageOptions[0],
	}
	tt := ui.NewTester(a.view, 1100, 760)
	for _, label := range []string{"概览", "代理", "订阅", "代理组", "分组", "规则", "连接", "内核", "虚拟网卡", "设置"} {
		if !tt.HasText(label) {
			t.Errorf("missing nav label %q, texts %q", label, tt.Texts())
		}
	}
	for _, label := range []string{"监听端口", "流量"} {
		if !tt.HasText(label) {
			t.Errorf("overview missing %q, texts %q", label, tt.Texts())
		}
	}
	// 侧栏模式按钮必须横向排列（三个 segment 同一行、x 递增），不能竖排。
	if rule, ok := tt.AccessNamed("规则"); ok {
		both := []ui.AccessInfo{rule}
		for _, label := range []string{"全局", "直连"} {
			if seg, ok := tt.AccessNamed(label); ok {
				both = append(both, seg)
			}
		}
		if len(both) == 3 {
			for i := 1; i < len(both); i++ {
				if both[i].Bounds.X <= both[i-1].Bounds.X || both[i].Bounds.Y != both[i-1].Bounds.Y {
					t.Errorf("mode segments not in one horizontal row: %+v", both)
					break
				}
			}
		}
		// 每个 segment 都应显示小手光标（seg 是 clickable radio，不设 cursor 就会被父级截断）。
		for _, seg := range both {
			tt.MoveTo(ui.Point{X: seg.Bounds.X + seg.Bounds.W/2, Y: seg.Bounds.Y + seg.Bounds.H/2})
			if cur := tt.Cursor(); cur != style.CursorPointer {
				t.Errorf("cursor over %q = %v, want pointer", seg.Name, cur)
			}
		}
	}

	// 系统代理与虚拟网卡两张开关卡应在同一行并排，且各自能放下标签与 Switch。
	proxyCard, proxyOK := tt.AccessNamed("/overview")
	tunCard, tunOK := tt.AccessNamed("/tun")
	if !proxyOK || !tunOK {
		t.Errorf("switch cards not accessible: system=%v tun=%v, texts %q", proxyOK, tunOK, tt.Texts())
	} else {
		if proxyCard.Bounds.Y != tunCard.Bounds.Y {
			t.Errorf("switch cards not in one row: system %+v, tun %+v", proxyCard.Bounds, tunCard.Bounds)
		}
		if proxyCard.Bounds.X >= tunCard.Bounds.X {
			t.Errorf("switch cards not side by side: system %+v, tun %+v", proxyCard.Bounds, tunCard.Bounds)
		}
		if proxyCard.Bounds.W < 80 || tunCard.Bounds.W < 80 {
			t.Errorf("switch cards too narrow: system %.1f, tun %.1f", proxyCard.Bounds.W, tunCard.Bounds.W)
		}
	}

	// 自绘标题栏：三个窗口控制按钮可访问。
	for _, label := range []string{"最小化", "最大化", "关闭"} {
		if _, ok := tt.AccessNamed(label); !ok {
			t.Errorf("title bar button %q not accessible", label)
		}
	}
	// 流量卡现在跳连接页；代理页改由侧栏「代理组」卡片进入（Label 为路由 id /proxy）。
	if err := tt.Click("/proxy"); err != nil {
		t.Fatal(err)
	}
	if got := a.router.Path(); got != "/proxy" {
		t.Errorf("router path %q after clicking 代理组", got)
	}
	if !tt.HasText("暂无代理组，请先在“订阅”中添加订阅或在“分组”中创建。") {
		t.Errorf("proxy page not built, texts %q", tt.Texts())
	}

	// 代理节点卡片应显示类型、udp 标签与延迟数字，并可触发测速。
	a.groups = []proxyGroup{{Name: "测试组", Type: "select", Proxies: []string{"节点 A"}, Now: "节点 A"}}
	a.proxies = map[string]proxyInfo{
		"节点 A": {Name: "节点 A", Type: "URLTest", UDP: true, Delay: 84},
	}
	// MyGo 1.0 是保留式 UI：测试里直接改字段后要触发信号重建，不能再靠每帧重建。
	a.bumpAll()
	tt.Frame()
	if err := tt.Click("代理"); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"节点 A", "URLTest", "udp", "84"} {
		if !tt.HasText(s) {
			t.Errorf("proxy node missing %q, texts %q", s, tt.Texts())
		}
	}
	// 侧栏代理组卡片的当前节点应贴右边缘，和「代理组」标题同一行。
	card, cardOK := tt.AccessNamed("/proxy")
	now, nowOK := tt.AccessNamed("sidebarProxyGroupNow")
	if !cardOK || !nowOK {
		t.Errorf("sidebar proxy group now not accessible: card=%v now=%v, texts %q", cardOK, nowOK, tt.Texts())
	} else {
		cardRight := card.Bounds.X + card.Bounds.W
		nowRight := now.Bounds.X + now.Bounds.W
		if nowRight < cardRight-24 || nowRight > cardRight-4 {
			t.Errorf("current node not right-aligned: node right %.1f, card right %.1f", nowRight, cardRight)
		}
		if now.Bounds.Y != card.Bounds.Y {
			// 允许不同字号带来的微小基线差异，用中心点比较更稳。
			nowMid, cardMid := now.Bounds.Y+now.Bounds.H/2, card.Bounds.Y+card.Bounds.H/2
			if nowMid-cardMid > 4 || cardMid-nowMid > 4 {
				t.Errorf("current node not on the same row: node %+v, card %+v", now.Bounds, card.Bounds)
			}
		}
	}
	// 侧栏「虚拟网卡」卡片应进入 TUN 页。卡片中心是 Switch，点在文字一侧避免被开关吃掉。
	tunRect, ok := tt.Find("/tun")
	if !ok {
		t.Fatal("tun card not found")
	}
	tt.ClickAt(ui.Point{X: tunRect.X + 12, Y: tunRect.Y + 10})
	if got := a.router.Path(); got != "/tun" {
		t.Errorf("router path %q after clicking 虚拟网卡", got)
	}
	for _, s := range []string{"启用虚拟网卡", "Tun 网卡名称", "自动设置全局路由", "自动选择流量出口接口", "MTU", "DNS 劫持"} {
		if !tt.HasText(s) {
			t.Errorf("TUN page missing %q, texts %q", s, tt.Texts())
		}
	}
	if err := tt.Click("/subscription"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("本地配置") || !tt.HasText("使用中") {
		t.Errorf("subscription page not built, texts %q", tt.Texts())
	}

	// 远程订阅应作为独立卡片出现，点击卡片触发切换（测试中没有 meow 进程，状态会提示未初始化）。
	a.profiles = profileStore{
		Active: localProfile,
		Profiles: []profile{{
			Name: "sub-A", URL: "http://example.com/sub", File: "a.yaml",
			ProxyCount: 3, RuleCount: 9, LastUpdated: time.Now().Unix(),
		}},
	}
	a.bumpAll()
	tt.Frame()
	// 系统代理卡中心是 Switch，点在文字一侧。
	overviewRect, ok := tt.Find("/overview")
	if !ok {
		t.Fatal("overview card not found")
	}
	tt.ClickAt(ui.Point{X: overviewRect.X + 12, Y: overviewRect.Y + 10})
	if err := tt.Click("/subscription"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("sub-A") || !tt.HasText("远程") {
		t.Errorf("remote profile card missing, texts %q", tt.Texts())
	}
	if err := tt.Click("使用配置 sub-A"); err != nil {
		t.Fatal(err)
	}
	if a.status != tr("sub.noProc") {
		t.Errorf("status after profile click = %q, want %q", a.status, tr("sub.noProc"))
	}

	// 注入一条规则，让表格（含表头）真正构建，验证 HeaderCell 自绘表头。
	a.rules = []meowRule{{Index: 0, Type: "DOMAIN", Payload: "example.com", Proxy: "DIRECT"}}
	a.rulesVersion++
	a.bumpAll()
	tt.Frame()
	if err := tt.Click("/rule"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("规则 (1)") {
		t.Errorf("rule page not built, texts %q", tt.Texts())
	}
	// 表头 Title 留空后靠 HeaderCell 自绘，确认两列表头文字仍在。
	if !tt.HasText("操作") {
		t.Errorf("rule table header missing after custom draw, texts %q", tt.Texts())
	}
	if err := tt.Click("/settings"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("语言") || !tt.HasText("开机自启") || !tt.HasText("主题") {
		t.Errorf("settings page missing items, texts %q", tt.Texts())
	}
	for _, label := range []string{"浅色", "深色", "跟随系统"} {
		if !tt.HasText(label) {
			t.Errorf("settings page missing theme option %q, texts %q", label, tt.Texts())
		}
	}

	// 连接页：侧栏卡片路由 + 真实字段渲染。
	if err := tt.Click("/connections"); err != nil {
		t.Fatal(err)
	}
	if a.router.Path() != "/connections" {
		t.Errorf("router path %q after clicking 连接卡片", a.router.Path())
	}
	a.connections = []connectionInfo{{
		ID:          "test-1",
		Metadata:    connectionMeta{Network: "tcp", Type: "Https", SourceIP: "127.0.0.1", Host: "www.youtube.com", DestinationPort: 443},
		Upload:      12345,
		Download:    67890,
		Start:       time.Now().Add(-3 * time.Second).UTC().Format(time.RFC3339),
		Chains:      []string{"香港 | HKG 6", "✈️ 起飞"},
		Rule:        "DomainKeyword",
		RulePayload: "youtube",
	}}
	a.bumpAll()
	tt.Frame()
	if err := tt.Click("/connections"); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"活动中 1", "127.0.0.1 → www.youtube.com", "Https(TCP)", "香港 | HKG 6", "3 秒前"} {
		if !tt.HasText(s) {
			t.Errorf("connections page missing %q, texts %q", s, tt.Texts())
		}
	}

	// 内核页：侧栏卡片路由 + 全部 API 可读写字段渲染。
	a.cfg = meowConfig{
		Mode: "rule", MixedPort: 7890, SocksPort: 7891, Port: 7892,
		AllowLAN: true, IPv6: false, BindAddress: "0.0.0.0",
		LogLevel: "info", UnifiedDelay: true, TCPConcurrent: true,
		StoreSelected: true, StoreFakeIP: false, FindProcessMode: "strict",
		SkipAuthPrefixes: []string{"127.0.0.1/32"},
	}
	a.kernelDirty = false
	a.kernelMixedPort = ""
	a.bumpAll()
	tt.Frame()
	if err := tt.Click("/kernel"); err != nil {
		t.Fatal(err)
	}
	if a.router.Path() != "/kernel" {
		t.Errorf("router path %q after clicking 内核卡片", a.router.Path())
	}
	for _, s := range []string{
		"监听端口", "网络与协议", "存储与日志", "混合端口", "SOCKS 端口", "HTTP 端口",
		"监听地址", "访问密钥", "允许局域网连接", "IPv6", "TCP 并发",
		"使用 1-RTT 延迟测试", "流量探测 (Sniffer)", "跳过验证的 IP 段",
		"存储选择节点", "存储 FakeIP", "禁用 Keep-Alive", "日志等级", "查找进程",
	} {
		if !tt.HasText(s) {
			t.Errorf("kernel page missing %q, texts %q", s, tt.Texts())
		}
	}
	// 端口缓冲应从内核配置同步（不是空、不是占位）。
	if a.kernelMixedPort != "7890" || a.kernelSocksPort != "7891" || a.kernelHTTPPort != "7892" {
		t.Errorf("kernel draft not synced: %q / %q / %q", a.kernelMixedPort, a.kernelSocksPort, a.kernelHTTPPort)
	}
	if a.kernelSkipAuth != "127.0.0.1/32" {
		t.Errorf("kernel skip-auth draft = %q", a.kernelSkipAuth)
	}
}

// TestKernelConfigFields 确保 meowConfig 覆盖 /configs 实际返回的可读写字段，
// 防止 API 结构漏字段导致内核页读到零值。
func TestKernelConfigFields(t *testing.T) {
	body := `{"mode":"rule","log-level":"info","mixed-port":7890,"socks-port":7891,"port":7890,
		"redir-port":0,"tproxy-port":0,"external-controller":"127.0.0.1:9090","allow-lan":true,
		"bind-address":"0.0.0.0","ipv6":false,"unified-delay":false,"sniffing":false,
		"skip-auth-prefixes":["127.0.0.1/32"],"routing-mark":0,"interface-name":"",
		"global-ua":"","global-client-fingerprint":"","tcp-concurrent":true,
		"find-process-mode":"strict","keep-alive-idle":15,"keep-alive-interval":15,
		"disable-keep-alive":false,"store-selected":true,"store-fake-ip":false,
		"tun-enable":false,"tun":{"enable":false},
		"ntp":{"enable":false,"server":"time.apple.com","port":123,"interval":30,"write-to-system":false}}`
	var cfg meowConfig
	if err := json.Unmarshal([]byte(body), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.MixedPort != 7890 || cfg.SocksPort != 7891 || cfg.Port != 7890 {
		t.Errorf("ports not parsed: %+v", cfg)
	}
	if !cfg.AllowLAN || cfg.BindAddress != "0.0.0.0" || cfg.LogLevel != "info" {
		t.Errorf("network fields not parsed: %+v", cfg)
	}
	if !cfg.TCPConcurrent || !cfg.StoreSelected || cfg.StoreFakeIP || cfg.FindProcessMode != "strict" {
		t.Errorf("storage/process fields not parsed: %+v", cfg)
	}
	if len(cfg.SkipAuthPrefixes) != 1 || cfg.SkipAuthPrefixes[0] != "127.0.0.1/32" {
		t.Errorf("skip-auth-prefixes not parsed: %+v", cfg.SkipAuthPrefixes)
	}
}

// 标题栏“超时”开关默认过滤超时节点，点击后恢复显示。
func TestTimeoutFilterToggle(t *testing.T) {
	old := currentLang
	currentLang = langSimplified
	defer func() { currentLang = old }()

	a := &app{
		router:       ui.NewRouter("/proxy"),
		sidebarWidth: 250,
		language:     languageOptions[0],
		groups: []proxyGroup{{
			Name: "测试组", Type: "select",
			Proxies: []string{"坏节点A", "正常节点"}, Now: "正常节点",
		}},
		proxies: map[string]proxyInfo{
			"坏节点A": {Name: "坏节点A"},
			"正常节点": {Name: "正常节点", Delay: 50},
		},
		failedProxies: map[string]bool{"坏节点A": true},
	}
	// 默认开关开（hideTimeout=false）：超时节点可见。
	tt := ui.NewTester(a.view, 1100, 760)
	if !tt.HasText("坏节点A") {
		t.Errorf("timed-out node should show by default, texts %q", tt.Texts())
	}
	if !tt.HasText("正常节点") {
		t.Errorf("normal node missing, texts %q", tt.Texts())
	}
	if a.hideTimeout {
		t.Error("timeout nodes should be shown by default")
	}
	if _, ok := tt.AccessNamed("显示超时节点"); !ok {
		t.Errorf("timeout switch missing, texts %q", tt.Texts())
	}
	// 关掉开关后隐藏超时节点。
	if err := tt.Click("显示超时节点"); err != nil {
		t.Fatalf("click timeout switch: %v", err)
	}
	if !a.hideTimeout {
		t.Error("turning off switch should hide timed-out nodes")
	}
	// 同一个 Tester 里也必须立刻生效：旧实现用局部 show 快照，
	// bumpUI 会把它同步回信号，开关弹回开、卡片仍显示超时节点。
	if got := a.showTimeoutSignal().Peek(); got {
		t.Error("switch signal reverted to on after bumpUI")
	}
	tt.Frame()
	if tt.HasText("坏节点A") {
		t.Errorf("timed-out node still shown in same view after toggle off, texts %q", tt.Texts())
	}
	tt2 := ui.NewTester(a.view, 1100, 760)
	if tt2.HasText("坏节点A") {
		t.Errorf("timed-out node should be hidden, texts %q", tt2.Texts())
	}
	if !tt2.HasText("正常节点") {
		t.Errorf("normal node should remain visible, texts %q", tt2.Texts())
	}
	// 再打开开关恢复显示。
	if err := tt2.Click("显示超时节点"); err != nil {
		t.Fatalf("click timeout switch again: %v", err)
	}
	if a.hideTimeout {
		t.Error("turning on switch should show timed-out nodes again")
	}
	if got := a.showTimeoutSignal().Peek(); !got {
		t.Error("switch signal reverted to off after bumpUI")
	}
	tt2.Frame()
	if !tt2.HasText("坏节点A") {
		t.Errorf("timed-out node not shown in same view after toggle on, texts %q", tt2.Texts())
	}
	tt3 := ui.NewTester(a.view, 1100, 760)
	if !tt3.HasText("坏节点A") {
		t.Errorf("timed-out node should reappear, texts %q", tt3.Texts())
	}
}

// 标题栏 GitHub 按钮应调用系统浏览器打开项目主页。
func TestGitHubButton(t *testing.T) {
	old := currentLang
	currentLang = langSimplified
	defer func() { currentLang = old }()

	oldOpen := openExternalURL
	defer func() { openExternalURL = oldOpen }()
	var got string
	openExternalURL = func(raw string) error {
		got = raw
		return nil
	}

	a := &app{
		router:       ui.NewRouter("/overview"),
		sidebarWidth: 250,
		language:     languageOptions[0],
	}
	tt := ui.NewTester(a.view, 1100, 760)
	const label = "打开 GitHub 项目主页"
	if _, ok := tt.AccessNamed(label); !ok {
		t.Fatalf("GitHub button missing, texts %q", tt.Texts())
	}
	if err := tt.Click(label); err != nil {
		t.Fatalf("click GitHub button: %v", err)
	}
	if got != githubURL {
		t.Errorf("opened %q, want %q", got, githubURL)
	}
}

// 默认启动路由应是代理组页 /proxy。
func TestDefaultRoute(t *testing.T) {
	old := currentLang
	currentLang = langSimplified
	defer func() { currentLang = old }()

	if defaultRoute != "/proxy" {
		t.Fatalf("defaultRoute = %q, want /proxy", defaultRoute)
	}
	a := &app{
		router:       ui.NewRouter(defaultRoute),
		sidebarWidth: 250,
		language:     languageOptions[0],
	}
	if got := a.router.Path(); got != "/proxy" {
		t.Errorf("initial path = %q, want /proxy", got)
	}
	tt := ui.NewTester(a.view, 1100, 760)
	if !tt.HasText("暂无代理组，请先在“订阅”中添加订阅或在“分组”中创建。") {
		t.Errorf("proxy page not shown by default, texts %q", tt.Texts())
	}
}

// 回归：标题栏排序分段控件点“延迟”必须写回 a.proxySort。
// v1 的 SegmentedBase 只改自己的 Signal，漏了写回字段时 bumpUI 会把它同步回旧值。
func TestProxySortSegmentedClick(t *testing.T) {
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
		proxies: map[string]proxyInfo{"节点 A": {Name: "节点 A", Delay: 100}},
	}
	tt := ui.NewTester(a.view, 1100, 760)
	if a.proxySort != 0 {
		t.Fatalf("initial sort = %d, want 0", a.proxySort)
	}
	if err := tt.Click("延迟"); err != nil {
		t.Fatalf("click 延迟: %v, texts %q", err, tt.Texts())
	}
	if a.proxySort != 1 {
		t.Errorf("proxySort after click = %d, want 1", a.proxySort)
	}
	if got := a.I(&a.proxySort).Peek(); got != 1 {
		t.Errorf("sort signal = %d, want 1", got)
	}
}
