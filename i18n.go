package main

import "fmt"

// 语言包：所有用户可见文案按 key 索引，三种语言各一份。
// 简体中文 / English / 繁體中文 顺序与 languageOptions 一致。
type langID int

const (
	langSimplified langID = iota
	langEnglish
	langTraditional
)

var languageOptions = []string{"简体中文", "English", "繁體中文"}

// currentLang 是当前界面语言，语言下拉切换时更新。
// 各页面的 tr() 都读它，切换后下一帧即渲染新文案。
var currentLang langID = langSimplified

// langFromLabel 把下拉框显示的文字映射到语言 ID。
func langFromLabel(label string) langID {
	switch label {
	case languageOptions[1]:
		return langEnglish
	case languageOptions[2]:
		return langTraditional
	default:
		return langSimplified
	}
}

// langLabel 把语言 ID 映射回下拉框文字。
func langLabel(id langID) string {
	if int(id) >= 0 && int(id) < len(languageOptions) {
		return languageOptions[id]
	}
	return languageOptions[0]
}

// 文案表：key -> [简体, English, 繁體]
var messages = map[string][3]string{
	// 侧栏 / 路由标题
	"nav.overview":     {"概览", "Overview", "概覽"},
	"nav.proxy":        {"代理", "Proxies", "代理"},
	"nav.subscription": {"订阅", "Subscriptions", "訂閱"},
	"nav.group":        {"分组", "Groups", "分組"},
	"nav.proxyGroup":   {"代理组", "Proxy Groups", "代理組"},
	"nav.rule":         {"规则", "Rules", "規則"},
	"nav.connections":  {"连接", "Connections", "連線"},
	"nav.kernel":       {"内核", "Kernel", "核心"},
	"nav.tun":          {"虚拟网卡", "TUN", "虛擬網卡"},
	"nav.settings":     {"设置", "Settings", "設定"},
	// 标题栏按钮（同时作无障碍名称）
	"win.minimize":         {"最小化", "Minimize", "最小化"},
	"win.restore":          {"还原", "Restore", "還原"},
	"win.maximize":         {"最大化", "Maximize", "最大化"},
	"win.close":            {"关闭", "Close", "關閉"},
	"win.testAll":          {"一键测速所有代理", "Test all proxies", "一鍵測速所有代理"},
	"win.testAllDownload":  {"测全部节点下载速度", "Test download speed of all nodes", "測全部節點下載速度"},
	"win.timeoutFilter":    {"超时", "Timeout", "逾時"},
	"win.saveSnapshot":     {"另存当前配置为本地快照（自动剔除超时节点）", "Save current config as a local snapshot (timed-out nodes removed)", "另存目前設定為本機快照（自動剔除逾時節點）"},
	"win.saveSnapshot.tip": {"点击另存快照，自动剔除超时节点", "Click to save a snapshot, timed-out nodes removed", "點擊另存快照，自動剔除逾時節點"},
	"snapshot.toast.start": {"正在另存快照…", "Saving snapshot…", "正在另存快照…"},
	"win.showTimeout":      {"显示超时节点", "Show timed-out nodes", "顯示逾時節點"},
	"win.github":           {"打开 GitHub 项目主页", "Open GitHub repository", "開啟 GitHub 專案首頁"},
	"win.theme":            {"切换主题", "Toggle theme", "切換主題"},
	"win.sortBy":           {"排序", "Sort by", "排序"},

	// 代理页排序方式（标题栏分段控件）
	"proxy.sort.name":     {"名称", "Name", "名稱"},
	"proxy.sort.delay":    {"延迟", "Latency", "延遲"},
	"proxy.sort.download": {"下载", "Download", "下載"},

	// 代理页节点显示模式（标题栏分段控件）
	"proxy.view.detail":  {"详细", "Detailed", "詳細"},
	"proxy.view.compact": {"精简", "Compact", "精簡"},

	// 占位页
	"page.notFound.title": {"未找到页面", "Page Not Found", "找不到頁面"},
	"page.notFound.desc":  {"当前路径没有对应的页面。", "No page matches the current path.", "目前路徑沒有對應的頁面。"},

	// 概览页
	"overview.mode":             {"模式", "MODE", "模式"},
	"overview.mode.rule":        {"规则", "Rule", "規則"},
	"overview.mode.global":      {"全局", "Global", "全局"},
	"overview.mode.direct":      {"直连", "Direct", "直連"},
	"overview.listeners":        {"监听端口", "LISTENERS", "監聽連接"},
	"overview.socks":            {"SOCKS端口", "SOCKS", "SOCKS 連接"},
	"overview.http":             {"HTTP端口", "HTTP", "HTTP 連接"},
	"overview.mixed":            {"混合端口", "Mixed port", "混合連接"},
	"overview.api":              {"API地址", "API", "API 位址"},
	"overview.traffic":          {"流量", "TRAFFIC", "流量"},
	"overview.upload":           {"上传", "Upload", "上傳"},
	"overview.download":         {"下载", "Download", "下載"},
	"overview.connections":      {"连接数", "Connections", "連接數"},
	"overview.modeChanged":      {"模式已切换为 %s", "Mode switched to %s", "模式已切換為 %s"},
	"overview.systemProxy":      {"系统代理", "System proxy", "系統代理"},
	"overview.systemProxy.on":   {"已启用系统代理", "System proxy enabled", "已啟用系統代理"},
	"overview.systemProxy.off":  {"已关闭系统代理", "System proxy disabled", "已關閉系統代理"},
	"overview.systemProxy.fail": {"系统代理设置失败: %s", "Failed to set system proxy: %s", "系統代理設定失敗: %s"},

	// 代理页
	"proxy.empty":    {"暂无代理组，请先在“订阅”中添加订阅或在“分组”中创建。", "No proxy groups. Add a subscription or create a group first.", "尚無代理群組，請先在「訂閱」中新增訂閱或在「分組」中建立。"},
	"proxy.current":  {"current: %s", "current: %s", "目前: %s"},
	"proxy.switched": {"已切换到 %s", "Switched to %s", "已切換到 %s"},
	"proxy.test":     {"测试", "Test", "測試"},
	"proxy.testing":  {"测试中", "Testing", "測試中"},
	"proxy.tested":   {"%s 延迟 %d ms", "%s latency %d ms", "%s 延遲 %d ms"},
	"proxy.testFail": {"测速失败: %s", "Speed test failed: %s", "測速失敗: %s"},
	"proxy.timeout":  {"超时", "Timeout", "逾時"},
	// 批量测速（标题栏第一个按钮）
	"proxy.batchEmpty":    {"没有可测速的代理节点", "No proxies to test", "沒有可測速的代理節點"},
	"proxy.batchStart":    {"开始测速 %d 个节点", "Testing %d proxies", "開始測速 %d 個節點"},
	"proxy.batchProgress": {"测速中 %d/%d", "Testing %d/%d", "測速中 %d/%d"},
	"proxy.batchDone":     {"测速完成 %d/%d", "Tested %d/%d", "測速完成 %d/%d"},
	// 下载测速：只测已有延迟结果的节点，串行切换顶层组后下载固定文件
	"proxy.speedRunning":   {"下载测速进行中，完成后再试", "Download test running, try again later", "下載測速進行中，完成後再試"},
	"proxy.speedEmpty":     {"本组没有已测延迟的节点，请先测速", "No nodes with latency in this group. Test delay first", "本群組沒有已測延遲的節點，請先測速"},
	"proxy.speedNoRoute":   {"找不到顶层选择组，无法测下载速度", "No top-level selector for download test", "找不到頂層選擇群組，無法測下載速度"},
	"proxy.speedStart":     {"开始下载测速 %d 个节点（会临时切换当前节点）", "Download test %d nodes (current node switches temporarily)", "開始下載測速 %d 個節點（會暫時切換目前節點）"},
	"proxy.speedProgress":  {"下载测速 %d/%d", "Download test %d/%d", "下載測速 %d/%d"},
	"proxy.speedDone":      {"下载测速完成 %d/%d，已还原节点", "Download test done %d/%d, node restored", "下載測速完成 %d/%d，已還原節點"},
	"proxy.speedFail":      {"下载测速失败: %s", "Download test failed: %s", "下載測速失敗: %s"},
	"proxy.speedTesting":   {"测速中", "Testing", "測速中"},
	"proxy.speedQueuedTag": {"排队中", "Queued", "排隊中"},
	"proxy.speedQueued":    {"已加入测速队列 %d 个，跳过重复 %d 个", "Queued %d nodes, %d duplicates skipped", "已加入測速佇列 %d 個，略過重複 %d 個"},
	"proxy.speedAllQueued": {"这些节点已在测速队列中", "These nodes are already queued", "這些節點已在測速佇列中"},
	"proxy.speedFailTag":   {"失败", "Failed", "失敗"},
	"proxy.speedRetest":    {"重新测下载速度: %s", "Retest download speed: %s", "重新測下載速度: %s"},
	// 代理组卡片右上角动作
	"proxy.group.count":      {"%d 个节点", "%d proxies", "%d 個節點"},
	"proxy.group.search":     {"搜索节点", "Search proxies", "搜尋節點"},
	"proxy.group.test":       {"测速本组", "Test this group", "測速本群組"},
	"proxy.group.speedTest":  {"测下载速度", "Test download speed", "測下載速度"},
	"proxy.group.expand":     {"展开", "Expand", "展開"},
	"proxy.group.collapse":   {"合并", "Collapse", "合併"},
	"proxy.group.searchHint": {"搜索节点…", "Search proxies…", "搜尋節點…"},
	"proxy.group.noMatch":    {"没有匹配的节点", "No matching proxies", "沒有符合的節點"},

	// 虚拟网卡（TUN）页：只列 meow-rs 真正支持的字段
	"tun.section.basic":     {"基本", "BASIC", "基本"},
	"tun.section.route":     {"网卡与路由", "ADAPTER & ROUTING", "網卡與路由"},
	"tun.section.dns":       {"MTU 与 DNS", "MTU & DNS", "MTU 與 DNS"},
	"tun.enable":            {"启用虚拟网卡", "Enable TUN", "啟用虛擬網卡"},
	"tun.stack":             {"模式堆栈", "Stack", "模式堆疊"},
	"tun.stack.windows":     {"Windows 固定为 lwip", "lwip only on Windows", "Windows 固定為 lwip"},
	"tun.device":            {"Tun 网卡名称", "TUN adapter name", "Tun 網卡名稱"},
	"tun.autoRoute":         {"自动设置全局路由", "Auto global route", "自動設定全域路由"},
	"tun.autoInterface":     {"自动选择流量出口接口", "Auto outbound interface", "自動選擇流量出口介面"},
	"tun.interface":         {"流量出口接口", "Outbound interface", "流量出口介面"},
	"tun.mtu":               {"MTU", "MTU", "MTU"},
	"tun.dnsHijack":         {"DNS 劫持", "DNS hijack", "DNS 劫持"},
	"tun.applied":           {"虚拟网卡设置已应用", "TUN settings applied", "虛擬網卡設定已套用"},
	"tun.patchFail":         {"虚拟网卡设置失败: %s", "TUN settings failed: %s", "虛擬網卡設定失敗: %s"},
	"tun.adminRequired":     {"启用虚拟网卡需要管理员权限，请以管理员身份重启程序后再试", "Enabling TUN requires administrator rights; restart the app as administrator", "啟用虛擬網卡需要系統管理員權限，請以系統管理員身分重新啟動程式後再試"},
	"tun.saveFail":          {"设置已生效，但保存配置失败: %s", "Applied, but failed to save config: %s", "設定已生效，但儲存設定失敗: %s"},
	"tun.invalidMTU":        {"MTU 需在 1280–9000 之间", "MTU must be between 1280 and 9000", "MTU 需在 1280–9000 之間"},
	"tun.interfaceRequired": {"请先填写流量出口接口", "Enter the outbound interface first", "請先填寫流量出口介面"},
	"tun.note":              {"meow-rs 不支持严格路由、排除自定义网段，以及 gVisor / Mips 堆栈；Windows 上仅使用 lwip。", "meow-rs does not support strict routing, custom excluded routes, or gVisor / Mips stacks; Windows uses lwip only.", "meow-rs 不支援嚴格路由、排除自訂網段，以及 gVisor / Mips 堆疊；Windows 上僅使用 lwip。"},

	// 订阅页：每个订阅是一份独立配置档案
	"sub.add.title":     {"新增订阅", "ADD SUBSCRIPTION", "新增訂閱"},
	"sub.name":          {"名称", "Name", "名稱"},
	"sub.url":           {"订阅地址", "Subscription URL", "訂閱連結"},
	"sub.interval":      {"间隔（秒）", "Interval (sec)", "間隔（秒）"},
	"sub.add":           {"添加", "Add", "新增"},
	"sub.import":        {"导入", "Import", "匯入"},
	"sub.imported":      {"已导入 %d 份配置", "Imported %d profile(s)", "已匯入 %d 份設定"},
	"sub.importedSome":  {"已导入 %d 份，%d 份跳过或失败", "Imported %d, skipped %d", "已匯入 %d 份，略過 %d 份"},
	"sub.importFail":    {"%d 份文件导入失败", "Failed to import %d file(s)", "%d 份檔案導入失敗"},
	"sub.importNoYaml":  {"请拖入 .yaml 或 .yml 文件", "Drop .yaml or .yml files", "請拖入 .yaml 或 .yml 檔案"},
	"sub.list.title":    {"订阅列表", "SUBSCRIPTIONS", "訂閱列表"},
	"sub.local":         {"本地配置", "Local", "本地設定"},
	"sub.remote":        {"远程", "Remote", "遠端"},
	"sub.active":        {"使用中", "Active", "使用中"},
	"sub.card.label":    {"使用配置 %s", "Use profile %s", "使用設定 %s"},
	"sub.counts":        {"节点 %d · 组 %d · 规则 %d", "Nodes %d · Groups %d · Rules %d", "節點 %d · 群組 %d · 規則 %d"},
	"sub.justNow":       {"刚刚", "Just now", "剛剛"},
	"sub.minutesAgo":    {"%d 分钟前", "%d min ago", "%d 分鐘前"},
	"sub.hoursAgo":      {"%d 小时前", "%d hours ago", "%d 小時前"},
	"sub.daysAgo":       {"%d 天前", "%d days ago", "%d 天前"},
	"sub.refresh":       {"刷新", "Refresh", "重新整理"},
	"sub.delete":        {"删除", "Delete", "刪除"},
	"sub.view.title":    {"订阅文件内容", "Profile YAML", "訂閱檔案內容"},
	"sub.view.close":    {"关闭", "Close", "關閉"},
	"sub.added":         {"订阅已添加（独立配置，不会合并）", "Subscription added as a separate profile", "訂閱已新增（獨立設定，不會合併）"},
	"sub.refreshed":     {"订阅已刷新", "Subscription refreshed", "訂閱已重新整理"},
	"sub.refreshAll":    {"全部刷新", "Refresh All", "全部重新整理"},
	"sub.refreshingAll": {"正在刷新全部订阅…", "Refreshing all subscriptions…", "正在重新整理全部訂閱…"},
	"sub.refreshedAll":  {"全部刷新完成：成功 %d，失败 %d", "Refresh all done: %d ok, %d failed", "全部重新整理完成：成功 %d，失敗 %d"},
	"sub.noRemote":      {"没有可刷新的远程订阅", "No remote subscriptions to refresh", "沒有可重新整理的遠端訂閱"},
	"sub.deleted":       {"订阅已删除", "Subscription deleted", "訂閱已刪除"},
	"sub.nameRequired":  {"请填写名称和订阅地址", "Name and URL are required", "請填寫名稱與訂閱連結"},
	"sub.nameExists":    {"配置名称已存在: %s", "Profile name already exists: %s", "設定名稱已存在: %s"},
	"sub.downloadFail":  {"下载订阅失败: %s", "Failed to download subscription: %s", "下載訂閱失敗: %s"},
	"sub.saveFail":      {"保存配置档案失败", "Failed to save profile", "儲存設定檔失敗"},
	"sub.notFound":      {"找不到配置档案: %s", "Profile not found: %s", "找不到設定檔: %s"},
	"sub.noProc":        {"meow 进程尚未初始化", "meow process is not initialized", "meow 處理序尚未初始化"},
	"sub.alreadyActive": {"该配置正在使用", "This profile is already active", "此設定正在使用"},
	"sub.switched":      {"已切换配置: %s", "Profile switched: %s", "已切換設定: %s"},
	"sub.switchFail":    {"切换配置失败: %s", "Failed to switch profile: %s", "切換設定失敗: %s"},
	"sub.snapshot":      {"快照", "Snapshot", "快照"},
	"snapshot.saved":    {"已另存快照: %s", "Snapshot saved: %s", "已另存快照: %s"},
	"snapshot.fail":     {"另存快照失败: %s", "Failed to save snapshot: %s", "另存快照失敗: %s"},
	"snapshot.noConfig": {"没有可另存的配置", "No config to snapshot", "沒有可另存的設定"},
	"sub.invalid":       {"订阅内容不是有效的 Clash YAML", "Subscription is not valid Clash YAML", "訂閱內容不是有效的 Clash YAML"},

	// 分组页
	"group.create.title": {"创建分组", "CREATE GROUP", "建立群組"},
	"group.name":         {"分组名称", "Group name", "群組名稱"},
	"group.testURL":      {"测试地址（选填）", "Test URL (optional)", "測試連結（選填）"},
	"group.interval":     {"间隔", "Interval", "間隔"},
	"group.tolerance":    {"容差", "Tolerance", "容差"},
	"group.create":       {"创建", "Create", "建立"},
	"group.members":      {"选择成员节点：", "Select member nodes:", "選擇成員節點："},
	"group.list.title":   {"代理分组", "PROXY GROUPS", "代理群組"},
	"group.empty":        {"暂无代理组", "No proxy groups", "尚無代理群組"},
	"group.memberCount":  {"%d 个成员", "%d members", "%d 個成員"},
	"group.created":      {"分组已创建: %s", "Group created: %s", "群組已建立: %s"},
	"group.deleted":      {"分组已删除: %s", "Group deleted: %s", "群組已刪除: %s"},

	// 规则页
	"rule.add.title":   {"添加规则", "ADD RULE", "新增規則"},
	"rule.payload":     {"内容（如 google.com）", "Payload (e.g., google.com)", "內容（例如 google.com）"},
	"rule.add":         {"添加", "Add", "新增"},
	"rule.list.title":  {"规则 (%d)", "RULES (%d)", "規則 (%d)"},
	"rule.filter":      {"筛选规则...", "Filter rules...", "篩選規則..."},
	"rule.empty":       {"没有匹配的规则", "No matching rules", "沒有符合的規則"},
	"rule.page":        {"第 %d / %d 页（共 %d 条）", "Page %d / %d (%d rules)", "第 %d / %d 頁（共 %d 條）"},
	"rule.prev":        {"上一页", "Prev", "上一頁"},
	"rule.next":        {"下一页", "Next", "下一頁"},
	"rule.col.rule":    {"规则", "RULE", "規則"},
	"rule.col.actions": {"操作", "ACTIONS", "操作"},
	"rule.needPayload": {"请填写 Payload", "Please fill in Payload", "請填寫 Payload"},
	"rule.added":       {"规则已添加", "Rule added", "規則已新增"},
	"rule.deleted":     {"规则已删除", "Rule deleted", "規則已刪除"},
	"rule.moveUp":      {"上移规则", "Move rule up", "上移規則"},
	"rule.moveDown":    {"下移规则", "Move rule down", "下移規則"},
	"rule.delete":      {"删除规则", "Delete rule", "刪除規則"},
	"rule.reordered":   {"规则顺序已更新", "Rule order updated", "規則順序已更新"},

	// 设置页
	"settings.title":                 {"设置", "Settings", "設定"},
	"settings.theme":                 {"主题", "Theme", "主題"},
	"settings.theme.light":           {"浅色", "Light", "淺色"},
	"settings.theme.dark":            {"深色", "Dark", "深色"},
	"settings.theme.system":          {"跟随系统", "Follow system", "跟隨系統"},
	"settings.language":              {"语言", "Language", "語言"},
	"settings.devtools":              {"调试工具", "Developer Tools", "開發人員工具"},
	"settings.devtools.open":         {"打开", "Open", "開啟"},
	"settings.autostart":             {"开机自启", "Start on login", "開機自動啟動"},
	"settings.autostart.noPath":      {"开机自启设置失败：无法获取程序路径", "Failed to set start on login: cannot resolve executable path", "開機自動啟動設定失敗：無法取得程式路徑"},
	"settings.autostart.enableFail":  {"开机自启设置失败: %s", "Failed to enable start on login: %s", "開機自動啟動設定失敗: %s"},
	"settings.autostart.on":          {"已开启开机自启", "Start on login enabled", "已開啟開機自動啟動"},
	"settings.autostart.disableFail": {"关闭开机自启失败: %s", "Failed to disable start on login: %s", "關閉開機自動啟動失敗: %s"},
	"settings.autostart.off":         {"已关闭开机自启", "Start on login disabled", "已關閉開機自動啟動"},
	"settings.quit":                  {"退出应用", "Quit application", "結束應用程式"},
	"settings.quit.button":           {"退出应用", "Quit", "結束"},
	"settings.version":               {"应用版本", "Version", "應用程式版本"},
	"settings.update":                {"检查更新", "Check for updates", "檢查更新"},
	"settings.update.check":          {"检查", "Check", "檢查"},
	"settings.update.checking":       {"正在检查更新...", "Checking for updates...", "正在檢查更新..."},
	"settings.update.latest":         {"已是最新版本", "You are up to date", "已是最新版本"},
	"settings.update.found":          {"发现新版本 %s", "New version %s available", "發現新版本 %s"},
	"settings.update.downloading":    {"正在下载并校验...", "Downloading and verifying...", "正在下載並校驗..."},
	"settings.update.install":        {"立即更新", "Update now", "立即更新"},
	"settings.update.failed":         {"更新失败: %s", "Update failed: %s", "更新失敗: %s"},
	"settings.update.dev":            {"开发版不支持在线更新", "Dev build does not support updates", "開發版不支援線上更新"},

	// 托盘菜单
	"tray.show":          {"显示 ClashMyGo", "Show ClashMyGo", "顯示 ClashMyGo"},
	"tray.settings":      {"设置...", "Settings...", "設定..."},
	"tray.systemProxy":   {"系统代理", "System proxy", "系統代理"},
	"tray.tun":           {"虚拟网卡", "TUN", "虛擬網卡"},
	"tray.subscriptions": {"订阅配置", "Subscriptions", "訂閱設定"},
	"tray.quit":          {"退出", "Quit", "結束"},

	// 连接页
	"conn.tab.active":         {"活动中 %d", "Active %d", "活動中 %d"},
	"conn.tab.closed":         {"已关闭 %d", "Closed %d", "已關閉 %d"},
	"conn.search":             {"筛选过滤", "Filter", "篩選過濾"},
	"conn.sort.time":          {"时间", "Time", "時間"},
	"conn.sort.upload":        {"上传量", "Upload", "上傳量"},
	"conn.sort.download":      {"下载量", "Download", "下載量"},
	"conn.sort.uploadSpeed":   {"上传速度", "Upload speed", "上傳速度"},
	"conn.sort.downloadSpeed": {"下载速度", "Download speed", "下載速度"},
	"conn.closeAll":           {"关闭全部", "Close all", "關閉全部"},
	"conn.closeOne":           {"关闭连接", "Close connection", "關閉連線"},
	"conn.closed":             {"已断开 %s", "Closed %s", "已中斷 %s"},
	"conn.closedAll":          {"已断开全部连接", "All connections closed", "已中斷全部連線"},
	"conn.empty":              {"没有符合条件的连接", "No matching connections", "沒有符合條件的連線"},
	"conn.page":               {"第 %d/%d 页，共 %d 条", "Page %d/%d, %d total", "第 %d/%d 頁，共 %d 條"},
	"conn.prev":               {"上一页", "Previous", "上一頁"},
	"conn.next":               {"下一页", "Next", "下一頁"},
	"conn.time.seconds":       {"%d 秒前", "%ds ago", "%d 秒前"},
	"conn.time.minutes":       {"%d 分钟前", "%dm ago", "%d 分鐘前"},
	"conn.time.hours":         {"%d 小时前", "%dh ago", "%d 小時前"},
	"conn.time.days":          {"%d 天前", "%dd ago", "%d 天前"},

	// 内核设置页
	"kernel.section.ports":    {"监听端口", "Listeners", "監聽連接"},
	"kernel.section.network":  {"网络与协议", "Network & Protocol", "網路與協定"},
	"kernel.section.storage":  {"存储与日志", "Storage & Logging", "儲存與日誌"},
	"kernel.mixedPort":        {"混合端口", "Mixed port", "混合連接"},
	"kernel.socksPort":        {"SOCKS 端口", "SOCKS port", "SOCKS 連接"},
	"kernel.httpPort":         {"HTTP 端口", "HTTP port", "HTTP 連接"},
	"kernel.bindAddress":      {"监听地址", "Bind address", "監聽位址"},
	"kernel.secret":           {"访问密钥", "Secret", "存取金鑰"},
	"kernel.generate":         {"生成", "Generate", "產生"},
	"kernel.allowLan":         {"允许局域网连接", "Allow LAN", "允許區網連線"},
	"kernel.ipv6":             {"IPv6", "IPv6", "IPv6"},
	"kernel.tcpConcurrent":    {"TCP 并发", "TCP concurrent", "TCP 並行"},
	"kernel.unifiedDelay":     {"使用 1-RTT 延迟测试", "Use 1-RTT delay test", "使用 1-RTT 延遲測試"},
	"kernel.sniffing":         {"流量探测 (Sniffer)", "Sniffing", "流量偵測 (Sniffer)"},
	"kernel.skipAuthPrefixes": {"跳过验证的 IP 段", "Skip-auth IP prefixes", "略過驗證的 IP 區段"},
	"kernel.storeSelected":    {"存储选择节点", "Store selected", "儲存選擇節點"},
	"kernel.storeFakeIP":      {"存储 FakeIP", "Store FakeIP", "儲存 FakeIP"},
	"kernel.disableKeepAlive": {"禁用 Keep-Alive", "Disable keep-alive", "停用 Keep-Alive"},
	"kernel.logLevel":         {"日志等级", "Log level", "日誌等級"},
	"kernel.findProcessMode":  {"查找进程", "Find process mode", "尋找處理程序"},
	"kernel.apply":            {"应用", "Apply", "套用"},
	"kernel.applied":          {"内核配置已应用", "Kernel config applied", "核心設定已套用"},
	"kernel.reloaded":         {"内核配置已保存并重载", "Kernel config saved and reloaded", "核心設定已儲存並重載"},
	"kernel.restartFail":      {"内核重启失败: %s", "Failed to restart kernel: %s", "核心重啟失敗: %s"},
	"kernel.restarted":        {"内核已重启，新配置生效", "Kernel restarted, new config active", "核心已重啟，新設定生效"},
	"kernel.noConfigPath":     {"找不到当前配置文件路径", "Cannot resolve current config file path", "找不到目前的設定檔路徑"},
	"kernel.readFail":         {"读取配置文件失败", "Failed to read config file", "讀取設定檔失敗"},
	"kernel.writeFail":        {"写入配置文件失败", "Failed to write config file", "寫入設定檔失敗"},
	"kernel.patchFail":        {"内核配置应用失败: %s", "Failed to apply kernel config: %s", "核心設定套用失敗: %s"},
	"kernel.invalidPort":      {"端口须为 0-65535 的数字", "Port must be a number between 0 and 65535", "連接需為 0-65535 的數字"},

	// 底部状态栏 / 连接状态
	"status.connectFail":       {"连接 meow 失败: %s", "Failed to connect to meow: %s", "連線 meow 失敗: %s"},
	"status.connected":         {"已连接 %s", "Connected to %s", "已連線 %s"},
	"status.actionFail":        {"操作失败: %s", "Operation failed: %s", "操作失敗: %s"},
	"status.startFail":         {"启动 meow 失败: %s", "Failed to start meow: %s", "啟動 meow 失敗: %s"},
	"status.connectedExisting": {"已连接到正在运行的 meow（%s）", "Connected to running meow (%s)", "已連線到執行中的 meow（%s）"},
	"status.noexe":             {"找不到内置 meow.exe（runtime/meow 目录缺失）", "Bundled meow.exe not found (runtime/meow missing)", "找不到內建 meow.exe（runtime/meow 目錄遺失）"},
	"status.startExeFail":      {"启动 meow.exe 失败", "Failed to start meow.exe", "啟動 meow.exe 失敗"},
	"status.startedBundled":    {"已自动启动内置 meow（runtime/meow）", "Started bundled meow (runtime/meow)", "已自動啟動內建 meow（runtime/meow）"},
	"status.notReady":          {"meow.exe 已启动，但 %s 在 10 秒内未就绪", "meow.exe started, but %s was not ready within 10s", "meow.exe 已啟動，但 %s 在 10 秒內未就緒"},
	"status.externalProfile":   {"无法接管占用控制器端口的进程，请手动关闭后重试", "Cannot take over the process owning the controller port; close it and retry", "無法接管佔用控制器連接埠的處理序，請手動關閉後重試"},
}

// tr 取当前语言的文案。缺失 key 时回退到 key 本身，便于发现遗漏。
func tr(key string) string {
	row, ok := messages[key]
	if !ok {
		return key
	}
	if int(currentLang) < 0 || int(currentLang) >= len(row) {
		return row[0]
	}
	return row[currentLang]
}

// trf 取文案并格式化，用于带参数的文案。
func trf(key string, args ...any) string {
	return fmt.Sprintf(tr(key), args...)
}
