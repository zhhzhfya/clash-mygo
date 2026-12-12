package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 语言标签与 ID 双向映射应一致。
func TestLangMapping(t *testing.T) {
	for i, label := range languageOptions {
		id := langFromLabel(label)
		if int(id) != i {
			t.Errorf("langFromLabel(%q) = %d, want %d", label, id, i)
		}
		if got := langLabel(id); got != label {
			t.Errorf("langLabel(%d) = %q, want %q", id, got, label)
		}
	}
	// 未知标签回退到简体中文。
	if id := langFromLabel("unknown"); id != langSimplified {
		t.Errorf("langFromLabel(unknown) = %d, want simplified", id)
	}
}

// tr/trf 应按当前语言返回文案，缺失 key 回退到 key 本身。
func TestTranslation(t *testing.T) {
	old := currentLang
	defer func() { currentLang = old }()

	cases := []struct {
		lang langID
		key  string
		want string
	}{
		{langSimplified, "nav.overview", "概览"},
		{langEnglish, "nav.overview", "Overview"},
		{langTraditional, "nav.overview", "概覽"},
		{langSimplified, "overview.mode", "模式"},
		{langEnglish, "overview.mode", "MODE"},
		{langSimplified, "overview.mode.rule", "规则"},
		{langEnglish, "overview.mode.global", "Global"},
		{langTraditional, "overview.mode.direct", "直連"},
		{langSimplified, "overview.listeners", "监听端口"},
		{langSimplified, "overview.socks", "SOCKS端口"},
		{langEnglish, "overview.http", "HTTP"},
		{langTraditional, "overview.api", "API 位址"},
		{langSimplified, "overview.traffic", "流量"},
		{langSimplified, "overview.upload", "上传"},
		{langEnglish, "overview.download", "Download"},
		{langSimplified, "overview.connections", "连接数"},
		{langSimplified, "overview.systemProxy", "系统代理"},
		{langEnglish, "overview.systemProxy", "System proxy"},
		{langTraditional, "overview.systemProxy.on", "已啟用系統代理"},
		{langSimplified, "settings.theme", "主题"},
		{langSimplified, "settings.theme.light", "浅色"},
		{langEnglish, "settings.theme.dark", "Dark"},
		{langTraditional, "settings.theme.system", "跟隨系統"},
		{langEnglish, "settings.language", "Language"},
		{langTraditional, "settings.autostart", "開機自動啟動"},
		{langSimplified, "settings.devtools", "调试工具"},
		{langEnglish, "settings.devtools", "Developer Tools"},
		{langTraditional, "settings.devtools", "開發人員工具"},
		{langSimplified, "settings.devtools.open", "打开"},
		{langEnglish, "settings.devtools.open", "Open"},
		{langSimplified, "settings.quit", "退出应用"},
		{langEnglish, "settings.quit.button", "Quit"},
		{langSimplified, "settings.version", "应用版本"},
		{langEnglish, "settings.version", "Version"},
		// 订阅页：简体栏不再残留英文，三语各自完整。
		{langSimplified, "sub.add.title", "新增订阅"},
		{langEnglish, "sub.add.title", "ADD SUBSCRIPTION"},
		{langTraditional, "sub.add.title", "新增訂閱"},
		{langSimplified, "sub.name", "名称"},
		{langSimplified, "sub.url", "订阅地址"},
		{langSimplified, "sub.interval", "间隔（秒）"},
		{langSimplified, "sub.add", "添加"},
		{langSimplified, "sub.list.title", "订阅列表"},
		{langSimplified, "sub.refresh", "刷新"},
		{langSimplified, "sub.delete", "删除"},
		{langEnglish, "sub.refresh", "Refresh"},
		{langTraditional, "sub.delete", "刪除"},
		// 分组页：简体栏不残留英文，三语各自完整。
		{langSimplified, "group.create.title", "创建分组"},
		{langEnglish, "group.create.title", "CREATE GROUP"},
		{langSimplified, "group.name", "分组名称"},
		{langSimplified, "group.testURL", "测试地址（选填）"},
		{langSimplified, "group.create", "创建"},
		{langSimplified, "group.list.title", "代理分组"},
		{langSimplified, "group.memberCount", "%d 个成员"},
		{langEnglish, "group.memberCount", "%d members"},
		{langTraditional, "group.list.title", "代理群組"},
		// 规则页：简体栏不残留英文。
		{langSimplified, "rule.add.title", "添加规则"},
		{langEnglish, "rule.add.title", "ADD RULE"},
		{langSimplified, "rule.payload", "内容（如 google.com）"},
		{langSimplified, "rule.add", "添加"},
		{langSimplified, "rule.list.title", "规则 (%d)"},
		{langSimplified, "rule.filter", "筛选规则..."},
		{langSimplified, "rule.col.rule", "规则"},
		{langSimplified, "rule.col.actions", "操作"},
		// 标题栏排序分段控件：三语齐全。
		{langSimplified, "win.sortBy", "排序"},
		{langEnglish, "win.sortBy", "Sort by"},
		{langTraditional, "win.sortBy", "排序"},
		// 标题栏测全部节点下载速度按钮三语齐全。
		{langSimplified, "win.testAllDownload", "测全部节点下载速度"},
		{langEnglish, "win.testAllDownload", "Test download speed of all nodes"},
		{langTraditional, "win.testAllDownload", "測全部節點下載速度"},
		{langSimplified, "proxy.sort.name", "名称"},
		{langEnglish, "proxy.sort.delay", "Latency"},
		{langTraditional, "proxy.sort.name", "名稱"},
		{langSimplified, "proxy.sort.download", "下载"},
		{langEnglish, "proxy.sort.download", "Download"},
		{langTraditional, "proxy.sort.download", "下載"},
		// 切换节点只显示目标节点名，不再带组名。
		{langSimplified, "proxy.switched", "已切换到 %s"},
		{langEnglish, "proxy.switched", "Switched to %s"},
		{langTraditional, "proxy.switched", "已切換到 %s"},
		// 下载测速：按钮/进度/节点右上角标签三语齐全。
		{langSimplified, "proxy.group.speedTest", "测下载速度"},
		{langEnglish, "proxy.group.speedTest", "Test download speed"},
		{langTraditional, "proxy.group.speedTest", "測下載速度"},
		{langSimplified, "proxy.speedTesting", "测速中"},
		{langEnglish, "proxy.speedFailTag", "Failed"},
		{langTraditional, "proxy.speedDone", "下載測速完成 %d/%d，已還原節點"},
		{langSimplified, "proxy.speedQueuedTag", "排队中"},
		{langEnglish, "proxy.speedQueued", "Queued %d nodes, %d duplicates skipped"},
		{langTraditional, "proxy.speedAllQueued", "這些節點已在測速佇列中"},
		// 托盘右键菜单：三语齐全。
		{langSimplified, "tray.show", "显示 ClashMyGo"},
		{langEnglish, "tray.show", "Show ClashMyGo"},
		{langSimplified, "tray.systemProxy", "系统代理"},
		{langEnglish, "tray.tun", "TUN"},
		{langTraditional, "tray.subscriptions", "訂閱設定"},
		{langSimplified, "tray.quit", "退出"},
		{langEnglish, "tray.quit", "Quit"},
		{langTraditional, "tray.quit", "結束"},
	}
	for _, tc := range cases {
		currentLang = tc.lang
		if got := tr(tc.key); got != tc.want {
			t.Errorf("tr(%q) at lang %d = %q, want %q", tc.key, tc.lang, got, tc.want)
		}
	}

	currentLang = langEnglish
	if got := trf("rule.page", 2, 5, 100); got != "Page 2 / 5 (100 rules)" {
		t.Errorf("trf rule.page = %q", got)
	}
	currentLang = langSimplified
	if got := trf("rule.page", 2, 5, 100); got != "第 2 / 5 页（共 100 条）" {
		t.Errorf("trf rule.page = %q", got)
	}
	if got := tr("missing.key"); got != "missing.key" {
		t.Errorf("missing key should fall back to itself, got %q", got)
	}
}

// 另存快照按钮的 tooltip 与 toast 提示文案：三语键存在且值正确。
func TestSnapshotToastAndTipMessages(t *testing.T) {
	checks := []struct {
		key  string
		want [3]string
	}{
		{"win.saveSnapshot.tip", [3]string{"点击另存快照，自动剔除超时节点", "Click to save a snapshot, timed-out nodes removed", "點擊另存快照，自動剔除逾時節點"}},
		{"snapshot.toast.start", [3]string{"正在另存快照…", "Saving snapshot…", "正在另存快照…"}},
	}
	for _, c := range checks {
		row, ok := messages[c.key]
		if !ok {
			t.Errorf("missing message key %q", c.key)
			continue
		}
		for i, want := range c.want {
			if row[i] != want {
				t.Errorf("message %q lang %d = %q, want %q", c.key, i, row[i], want)
			}
		}
	}
	// 成功/失败复用已有 snapshot.* 键，确认它们存在。
	for _, key := range []string{"snapshot.saved", "snapshot.fail", "snapshot.noConfig"} {
		if _, ok := messages[key]; !ok {
			t.Errorf("missing reused message key %q", key)
		}
	}
}

// 所有文案 key 在三种语言下都必须有非空值。
func TestMessagesComplete(t *testing.T) {
	for key, row := range messages {
		for i, v := range row {
			if v == "" {
				t.Errorf("message %q lang %d is empty", key, i)
			}
		}
	}
}

// 切换语言后视图文案应即时变化（无需重启）。
func TestLanguageSwitch(t *testing.T) {
	old := currentLang
	defer func() { currentLang = old }()

	a := &app{
		router:       ui.NewRouter("/overview"),
		sidebarWidth: 250,
		groupType:    "select",
		ruleType:     "DOMAIN",
		ruleTarget:   "DIRECT",
		language:     languageOptions[0],
	}
	currentLang = langSimplified
	tt := ui.NewTester(a.view, 1100, 760)
	if !tt.HasText("概览") {
		t.Errorf("simplified Chinese nav missing, texts %q", tt.Texts())
	}
	if !tt.HasText("监听端口") || !tt.HasText("流量") ||
		!tt.HasText("规则") || !tt.HasText("全局") || !tt.HasText("直连") ||
		!tt.HasText("上传") || !tt.HasText("下载") || !tt.HasText("连接数") ||
		!tt.HasText("SOCKS端口") || !tt.HasText("混合端口") || !tt.HasText("API地址") ||
		!tt.HasText("系统代理") {
		t.Errorf("simplified Chinese overview labels missing, texts %q", tt.Texts())
	}

	// 切到英文，重建视图验证文案变化。
	currentLang = langEnglish
	a.language = languageOptions[1]
	ttEng := ui.NewTester(a.view, 1100, 760)
	if !ttEng.HasText("Overview") || ttEng.HasText("概览") {
		t.Errorf("English nav not applied, texts %q", ttEng.Texts())
	}
	if !ttEng.HasText("LISTENERS") || !ttEng.HasText("Rule") ||
		!ttEng.HasText("Upload") || !ttEng.HasText("Connections") {
		t.Errorf("English overview labels missing, texts %q", ttEng.Texts())
	}

	// 切到繁体，验证设置页文案。
	currentLang = langTraditional
	a.language = languageOptions[2]
	a.router.Push("/settings")
	ttTrad := ui.NewTester(a.view, 1100, 760)
	if !ttTrad.HasText("語言") || !ttTrad.HasText("開機自動啟動") ||
		!ttTrad.HasText("主題") || !ttTrad.HasText("跟隨系統") {
		t.Errorf("Traditional settings not applied, texts %q", ttTrad.Texts())
	}
}
