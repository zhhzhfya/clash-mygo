package main

import (
	"bytes"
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
		sidebarWidth: 200,
		groupType:    "select",
		ruleType:     "DOMAIN",
		ruleTarget:   "DIRECT",
		language:     languageOptions[0],
	}
	tt := ui.NewTester(a.view, 1100, 760)
	for _, label := range []string{"概览", "代理", "订阅", "分组", "规则", "设置"} {
		if !tt.HasText(label) {
			t.Errorf("missing sidebar item %q, texts %q", label, tt.Texts())
		}
	}
	for _, label := range []string{"模式", "监听端口", "流量"} {
		if !tt.HasText(label) {
			t.Errorf("overview missing %q, texts %q", label, tt.Texts())
		}
	}
	// 自绘标题栏：三个窗口控制按钮可访问。
	for _, label := range []string{"最小化", "最大化", "关闭"} {
		if _, ok := tt.Access(label); !ok {
			t.Errorf("title bar button %q not accessible", label)
		}
	}
	if err := tt.Click("代理"); err != nil {
		t.Fatal(err)
	}
	if got := a.router.Path(); got != "/proxy" {
		t.Errorf("router path %q after clicking 代理", got)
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
	if err := tt.Click("订阅"); err != nil {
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
	if err := tt.Click("概览"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("订阅"); err != nil {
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

	if err := tt.Click("规则"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("规则 (0)") {
		t.Errorf("rule page not built, texts %q", tt.Texts())
	}
	if err := tt.Click("设置"); err != nil {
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
}
