package main

import (
	"bytes"
	"encoding/json"
	"image/png"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 托盘图标应是合法 PNG，且尺寸为 32×32。
func TestTrayIcon(t *testing.T) {
	b := appIconBytes(32)
	if len(b) == 0 {
		t.Fatal("appIconBytes returned empty")
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatalf("tray icon is not a valid PNG: %v", err)
	}
	if w, h := img.Bounds().Dx(), img.Bounds().Dy(); w != 32 || h != 32 {
		t.Errorf("tray icon size = %dx%d, want 32x32", w, h)
	}
	// 窗口/任务栏图标应是合法 PNG，且尺寸为 256×256。
	wb := appIconBytes(256)
	if len(wb) == 0 {
		t.Fatal("appIconBytes(256) returned empty")
	}
	wimg, err := png.Decode(bytes.NewReader(wb))
	if err != nil {
		t.Fatalf("window icon is not a valid PNG: %v", err)
	}
	if w, h := wimg.Bounds().Dx(), wimg.Bounds().Dy(); w != 256 || h != 256 {
		t.Errorf("window icon size = %dx%d, want 256x256", w, h)
	}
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
	for _, label := range []string{"概览", "代理", "订阅", "代理组", "分组", "规则", "连接", "内核", "设置"} {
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
	if rule, ok := tt.Access("规则"); ok {
		both := []ui.AccessInfo{rule}
		for _, label := range []string{"全局", "直连"} {
			if seg, ok := tt.Access(label); ok {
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
			tt.Move(seg.Bounds.X+seg.Bounds.W/2, seg.Bounds.Y+seg.Bounds.H/2)
			if cur := tt.Cursor(); cur != ui.CursorPointer {
				t.Errorf("cursor over %q = %v, want pointer", seg.Name, cur)
			}
		}
	}

	// 自绘标题栏：三个窗口控制按钮可访问。
	for _, label := range []string{"最小化", "最大化", "关闭"} {
		if _, ok := tt.Access(label); !ok {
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
	if err := tt.Click("代理"); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"节点 A", "URLTest", "udp", "84"} {
		if !tt.HasText(s) {
			t.Errorf("proxy node missing %q, texts %q", s, tt.Texts())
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
	if err := tt.Click("/overview"); err != nil {
		t.Fatal(err)
	}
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
		ID:       "test-1",
		Metadata: connectionMeta{Network: "tcp", Type: "Https", SourceIP: "127.0.0.1", Host: "www.youtube.com", DestinationPort: 443},
		Upload:   12345,
		Download: 67890,
		Start:    time.Now().Add(-3 * time.Second).UTC().Format(time.RFC3339),
		Chains:   []string{"香港 | HKG 6", "✈️ 起飞"},
		Rule:     "DomainKeyword",
		RulePayload: "youtube",
	}}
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

func TestAppOnIconBytes(t *testing.T) {
	off := appIconBytes(32)
	on := appOnIconBytes(32)
	if len(off) == 0 || len(on) == 0 {
		t.Fatal("托盘图标生成失败")
	}
	if bytes.Equal(off, on) {
		t.Error("系统代理开启/关闭的图标相同，未使用 app-on.png")
	}
	img, err := png.Decode(bytes.NewReader(on))
	if err != nil {
		t.Fatalf("app-on 图标解码失败: %v", err)
	}
	if img.Bounds().Dx() != 32 || img.Bounds().Dy() != 32 {
		t.Errorf("图标尺寸 = %dx%d, want 32x32", img.Bounds().Dx(), img.Bounds().Dy())
	}
	// 托盘尚未创建时不能 panic。
	a := &app{systemProxy: true}
	a.syncTrayIcon()
}
