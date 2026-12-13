package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	meowBaseURL  = "http://127.0.0.1:9090"
	meowAddr     = "127.0.0.1:9090"
	githubURL    = "https://github.com/zhhzhfya/clash-mygo"
	defaultRoute = "/proxy" // 启动后默认进入代理组页

	// 启动后静默检查新版本的延迟：5 秒内不打断用户操作，太久红点又亮得太慢。
	startupUpdateCheckDelay = 5 * time.Second

	// 已关闭连接列表的上限：本地记录只为查看，留最近若干条即可，
	// 不设上限时长挂机 + 反复断开会无限增长。
	maxClosedConnections = 200
)

// 随便挑的 Lucide 风格图标，只用于示意，可随时替换成自己的 SVG。
func svgIcon(s string) *ui.SVG { return ui.MustParseSVG([]byte(s)) }

// openExternalURL 用系统默认浏览器打开链接。抽成变量，视图测试可替换它断言 URL。
var openExternalURL = openURLWithOS

func openURLWithOS(raw string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", raw)
	case "darwin":
		cmd = exec.Command("open", raw)
	default:
		cmd = exec.Command("xdg-open", raw)
	}
	return cmd.Start()
}

var (
	iconOverview = svgIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="7" height="9" rx="1"/><rect x="14" y="3" width="7" height="5" rx="1"/><rect x="14" y="12" width="7" height="9" rx="1"/><rect x="3" y="16" width="7" height="5" rx="1"/></svg>`)
	iconProxy    = svgIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="6" cy="6" r="2"/><circle cx="18" cy="6" r="2"/><circle cx="12" cy="18" r="2"/><path d="M6 8v2a2 2 0 0 0 2 2h8a2 2 0 0 0 2-2V8M12 12v4"/></svg>`)
	iconSub      = svgIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 11a9 9 0 0 1 9 9"/><path d="M4 4a16 16 0 0 1 16 16"/><circle cx="5" cy="19" r="1"/></svg>`)
	iconGroup    = svgIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/></svg>`)
	iconRule     = svgIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 6h16M7 12h10M4 18h16"/><circle cx="17" cy="12" r="2"/></svg>`)
	iconSetting  = svgIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 21v-7M4 10V3M12 21v-9M12 8V3M20 21v-5M20 12V3M1 14h6M9 8h6M17 16h6"/></svg>`)
	// 窗口控制按钮图标（Lucide 风格）。
	iconMinimize = svgIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M5 12h14"/></svg>`)
	iconMaximize = svgIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="5" y="5" width="14" height="14" rx="1"/></svg>`)
	iconRestore  = svgIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="4" y="7" width="13" height="13" rx="1"/><path d="M8 7V4h12v12h-3"/></svg>`)
	iconClose    = svgIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M6 6l12 12M18 6L6 18"/></svg>`)
	// 标题栏圆形按钮图标。
	iconRefresh = svgIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 2v6h-6"/><path d="M3 12a9 9 0 1 0 3-6.7L3 8"/></svg>`)
	iconSun     = svgIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41"/></svg>`)
	iconGitHub  = svgIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor"><path d="M12 .5C5.37.5 0 5.87 0 12.5c0 5.3 3.44 9.8 8.21 11.39.6.11.82-.26.82-.58 0-.29-.01-1.05-.02-2.06-3.34.73-4.04-1.61-4.04-1.61-.55-1.39-1.34-1.76-1.34-1.76-1.09-.75.08-.73.08-.73 1.21.09 1.84 1.24 1.84 1.24 1.07 1.83 2.81 1.3 3.5.99.11-.78.42-1.3.76-1.6-2.67-.3-5.47-1.34-5.47-5.96 0-1.32.47-2.39 1.24-3.23-.12-.31-.54-1.53.12-3.18 0 0 1.01-.32 3.3 1.23a11.5 11.5 0 0 1 6.01 0c2.29-1.55 3.29-1.23 3.29-1.23.67 1.65.25 2.87.13 3.18.77.84 1.23 1.91 1.23 3.23 0 4.63-2.8 5.65-5.48 5.95.43.37.81 1.1.81 2.22 0 1.6-.01 2.9-.01 3.29 0 .32.22.7.83.58C20.57 22.29 24 17.8 24 12.5 24 5.87 18.63.5 12 .5z"/></svg>`)

	// 代理分组卡片右上角按钮图标。
	iconSearch    = svgIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="7"/><path d="M20 20l-4-4"/></svg>`)
	iconDownload  = svgIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3v12M7 10l5 5 5-5M4 20h16"/></svg>`)
	iconChevronUp = svgIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M6 15l6-6 6 6"/></svg>`)
	iconChevronDn = svgIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M6 9l6 6 6-6"/></svg>`)
	iconEye       = svgIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/></svg>`)
	// 内核（CPU 芯片）图标。
	iconKernel = svgIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="6" y="6" width="12" height="12" rx="2"/><rect x="9" y="9" width="6" height="6" rx="1"/><path d="M9 2v4M15 2v4M9 18v4M15 18v4M2 9h4M2 15h4M18 9h4M18 15h4"/></svg>`)
	// 内核页「应用」圆形按钮的对勾图标。
	iconCheck = svgIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round"><path d="M4 12l5 5L20 6"/></svg>`)
	// 标题栏「另存快照」圆形按钮的保存图标（软盘）。
	iconSave = svgIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z"/><polyline points="17 21 17 13 7 13 7 21"/><polyline points="7 3 7 8 15 8"/></svg>`)
	// 状态栏内存占用前的内存条图标。
	iconMemory = svgIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="2" y="7" width="20" height="10" rx="1"/><path d="M6 11v2M10 11v2M14 11v2M18 11v2"/></svg>`)
	// 系统代理开关卡图标：地球，代表全局/系统级网络代理。
	iconGlobe = svgIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><path d="M2 12h20M12 2a15 15 0 0 1 0 20 15 15 0 0 1 0-20z"/></svg>`)
	// 左侧标题栏应用图标：默认 app.png，系统代理开启时由 syncAppIcons 换成 app_on.png。
	appIconSource, _ = ui.DecodeImage(appIconBytes(48))
)

type app struct {
	router          *ui.Router
	uiCtx           *ui.Context // 视图构建时的 UI 上下文，供异步回调（如另存快照）弹 Toast
	tray            *mygo.Tray  // 系统托盘，按系统代理状态切换图标
	sig             appSignals
	revs            appRevs
	modeSig         *ui.Signal[int]                      // 侧栏模式分段控件信号，持久不重建
	showTimeoutSig  *ui.Signal[bool]                     // 标题栏“超时”开关信号（与 hideTimeout 反义）
	groupSearchSigs map[string]*ui.Signal[string]        // 每个代理组搜索框的持久信号
	nodeStates      map[string]*ui.Signal[nodeViewState] // 每个节点的显示状态：测速结果只唤醒对应卡片
	groupItemSigs   map[string]*ui.Signal[[]string]      // 每个分组的节点列表：GridView 按 key 差量更新
	updateDot       *ui.Signal[bool]                     // 有新版本时点亮状态栏版本号右上角的红点
	profileItems    *ui.Signal[[]profile]                // 订阅列表档案数据源：GridView 按 Name 差量复用卡片
	sidebarWidth    float32
	client          *meowClient
	proc            *meowProcess
	configPath      string          // 当前内核加载的 YAML 绝对路径，供内核设置改写后重载
	listeners       *listenerConfig // 全局监听端口覆盖层；nil 表示未初始化（测试桩 / 播种前）

	secret     string
	status     string
	statusKey  string // status 对应的 i18n key，非空时按当前语言重新渲染
	statusArgs []any  // status 的格式化参数
	connected  bool   // meow API 是否连通，决定状态栏圆点是绿色还是灰色
	memText    string // 左侧栏底部显示的内存占用，如 "356.9 MB"

	cfg         meowConfig
	connCount   int
	connections []connectionInfo // 当前活动连接（每秒刷新）
	traffic     trafficData
	trafficUp   []float32 // 侧边栏流量图：每秒采样的上传速率（字节/秒），保留最近 60 点
	trafficDown []float32 // 侧边栏流量图：每秒采样的下载速率（字节/秒）
	groups      []proxyGroup
	proxies     map[string]proxyInfo
	profiles    profileStore // 独立配置档案（本地配置 + 各订阅）
	rules       []meowRule

	// 侧栏订阅小卡片 / YAML 查看弹窗
	subViewOpen    bool
	subViewContent string

	// 内核设置页：数字/字符串字段用独立缓冲编辑，点「应用」才 PATCH 给内核，
	// 避免每帧刷新 a.cfg 覆盖正在输入的内容。bool / 下拉字段直接改 a.cfg。
	kernelMixedPort, kernelSocksPort, kernelHTTPPort string // 端口字符串缓冲，每帧清洗为纯数字
	kernelBindAddress, kernelSkipAuth, kernelSecret  string // 跳过验证的 IP 段，逗号/换行分隔
	kernelDirty                                      bool   // 是否有待应用的文本修改
	kernelYAML                                       string // 当前生效配置的 YAML 缓存，改字段时基于它累积

	// 表单状态
	subName, subURL, subInterval string
	groupName, groupType         string
	groupURL, groupInterval      string
	groupTolerance               string
	proxyNames                   []string
	proxyChecked                 []bool
	testingProxies               map[string]bool // 正在测速的节点集合，支持多个节点并发测速
	failedProxies                map[string]bool // 测速失败（超时/不可达）的节点，显示"超时"而不是变回"测试"
	measuredDelay                map[string]int  // 本地测得的延迟缓存：meow 切换节点后会清零 delay，用它保住测速结果
	batchTesting                 bool            // 标题栏按钮触发的批量测速是否进行中，防止重复点击
	batchDone, batchTotal        int             // 批量测速进度
	batchRun                     uint64          // 批量测速代际：切换配置后旧任务的结果直接丢弃

	// 下载测速：持久队列 + 20 worker。切路由/建连必须串行（顶层 select 是全局单值），
	// 但连接一旦建立就绑定了当时的节点，所以拿到响应头后立即还原路由并释放锁，
	// body 读取完全并行。
	speedQueue            []speedJob         // 待测节点队列（可持续追加）
	speedQueued           map[string]bool    // 已排队或测速中的节点，用于去重
	speedRun              uint64             // 取消代际：手动切节点/切配置时 +1
	speedTotal, speedDone int                // 累计加入 / 已完成的节点数
	speedWorkersRunning   bool               // worker 池是否已启动
	testingSpeeds         map[string]bool    // 正在下载测速的节点
	queuedSpeeds          map[string]bool    // 排队等待测速的节点
	nodeSpeeds            map[string]float64 // 下载速度，字节/秒
	failedSpeeds          map[string]bool    // 下载测速失败

	proxySort              int               // 代理页排序：0=按名称（默认），1=按延迟，2=按下载速度
	nodeCardCompact        int               // 节点卡显示模式：0=详细（两行），1=精简（一行，默认，构造处赋值）
	hideTimeout            bool              // 代理页是否隐藏测速超时的节点；false=显示（默认）
	groupSearch            map[string]string // 每个代理组的搜索词
	groupSearchOpen        map[string]bool   // 每个代理组的搜索框是否展开
	groupCollapsed         map[string]bool   // 每个代理组是否折叠
	ruleType, rulePayload  string
	ruleTarget, ruleFilter string
	rulePageIndex          int // 规则分页，从 0 开始

	// 连接页状态
	connTab, connSort, connPageIndex int
	connFilter                       string
	connSortLabel, connSortApplied   string
	closedConnections                []connectionInfo // 本地记录的已关闭连接（meow 不保留历史）

	// 规则页缓存：MyGo 每帧重建 UI，1 万条规则不能每帧重新过滤/排序。
	rulesVersion    uint64
	filteredRules   []meowRule
	filterApplied   string
	filterVersion   uint64
	ruleTargetsList []string
	targetsVersion  uint64

	maximized bool // 窗口最大化状态（自绘标题栏图标用）

	// 设置页
	language         string // 界面语言
	autoStart        bool   // 开机自启
	systemProxy      bool   // 系统代理开关（侧栏小卡片）
	systemProxyOwned bool   // 系统代理是否由 MeowGo 开启（退出时只关自己开过的）
	theme            string // 外观主题：light / dark / system

	// 虚拟网卡（TUN）侧栏开关与设置页缓冲
	tunEnabled       bool
	tunAutoRoute     bool
	tunAutoInterface bool
	tunDirty         bool
	tunDevice        string
	tunMTU           string
	tunDNSHijack     string
	tunInterface     string

	// 应用内更新
	updateStatus     string     // 更新检查结果 / 下载进度
	updateStatusKey  string     // updateStatus 对应的 i18n key，非空时按当前语言重新渲染
	updateStatusArgs []any      // updateStatus 的格式化参数
	updateInfo       updateInfo // 检查到的新版本信息
	updateBusy       bool       // 防止重复点击更新
	updateProgress   float64    // zip 下载进度 0~1，配合设置页进度条
	updateSpeed      string     // 当前下载速度文案，如 "1.2 MB/s"
}

// setStatus 记录状态文案的 i18n key 和参数；切换语言后状态栏会按新语言重新渲染。
func (a *app) setStatus(key string, args ...any) {
	a.statusKey = key
	a.statusArgs = args
	a.status = trf(key, args...)
	// MyGo 1.0 视图只构建一次，状态文案靠 bar 信号重建。
	a.bumpBar()
}

// toast 在主线程弹一个气泡提示。id 相同时替换上一条并重新计时，
// 用于"开始→完成"流程（如另存快照：正在另存… → 已另存快照: xxx）。
// uiCtx 为 nil（无窗口的测试桩）时静默跳过。文案走 i18n，随当前语言解析。
func (a *app) toast(id, key string, args ...any) {
	c := a.uiCtx
	if c == nil {
		return
	}
	title := trf(key, args...)
	c.Post(func() { c.AddToast(ui.Toast{ID: id, Title: title}) })
}

// setRawStatus 设置已翻译好的状态文案（如 meow 启动提示），不参与语言切换。
func (a *app) setRawStatus(msg string) {
	a.statusKey = ""
	a.statusArgs = nil
	a.status = msg
	a.bumpBar()
}

// statusText 返回按当前语言渲染的状态栏文案。
func (a *app) statusText() string {
	if a.statusKey != "" {
		return trf(a.statusKey, a.statusArgs...)
	}
	return a.status
}

// setUpdateStatus 记录更新状态文案的 i18n key，切换语言后同步刷新。
// v1 保留式视图下必须显式 bumpUI，否则设置页的 ui.Dynamic 不会重建，
// 用户看不到“正在检查 / 发现新版本 / 下载进度”等状态。
func (a *app) setUpdateStatus(key string, args ...any) {
	a.updateStatusKey = key
	a.updateStatusArgs = args
	a.updateStatus = trf(key, args...)
	a.bumpUI()
}

// updateStatusText 返回按当前语言渲染的更新状态文案。
func (a *app) updateStatusText() string {
	if a.updateStatusKey != "" {
		return trf(a.updateStatusKey, a.updateStatusArgs...)
	}
	return a.updateStatus
}

func mainWindow() *mygo.Window {
	ws := mygo.Windows()
	if len(ws) == 0 {
		return nil
	}
	return ws[0]
}

func (a *app) minimize() {
	if w := mainWindow(); w != nil {
		w.Minimize()
	}
}

func (a *app) maximize() {
	if w := mainWindow(); w != nil {
		w.Maximize()
	}
}

func (a *app) restore() {
	if w := mainWindow(); w != nil {
		w.Unmaximize()
	}
}

func (a *app) toggleMaximize() {
	if a.maximized {
		a.restore()
	} else {
		a.maximize()
	}
}

func (a *app) closeWindow() {
	if w := mainWindow(); w != nil {
		// 关闭按钮隐藏到托盘，进程继续运行，可由托盘菜单重新显示。
		w.Hide()
	}
}

func (a *app) windowMaximized() bool {
	if w := mainWindow(); w != nil {
		return w.IsMaximized()
	}
	return a.maximized
}

// updateUI 把状态修改切回主线程执行。
func updateUI(fn func()) {
	for _, w := range mygo.Windows() {
		w.Update(fn)
	}
}

// refresh 从 meow 拉取全部数据，再在主线程更新界面。
// keepStatus 为 true 时，刷新成功后保留调用方刚设置的状态文案（如“已切换到 X”），
// 不用“已连接 <地址>”覆盖；拉取失败仍会显示连接失败，避免吞掉真实错误。
func (a *app) refresh(keepStatus ...bool) {
	keep := len(keepStatus) > 0 && keepStatus[0]
	c := a.client
	go func() {
		var cfg meowConfig
		var conns []connectionInfo
		var tr trafficData
		var groups []proxyGroup
		var proxies map[string]proxyInfo
		var rules []meowRule
		var errs []string

		if v, err := c.config(); err != nil {
			errs = append(errs, "configs: "+err.Error())
		} else {
			cfg = v
		}
		if v, err := c.connections(); err != nil {
			errs = append(errs, "connections: "+err.Error())
		} else {
			conns = v
		}
		if v, err := c.traffic(); err != nil {
			errs = append(errs, "traffic: "+err.Error())
		} else {
			tr = v
		}
		if v, err := c.groups(); err != nil {
			errs = append(errs, "groups: "+err.Error())
		} else {
			groups = v
		}
		if v, err := c.proxies(); err != nil {
			errs = append(errs, "proxies: "+err.Error())
		} else {
			proxies = v
		}
		if v, err := c.rules(); err != nil {
			errs = append(errs, "rules: "+err.Error())
		} else {
			rules = v
		}

		updateUI(func() {
			a.cfg, a.connections, a.traffic = cfg, conns, tr
			if !a.tunDirty {
				a.tunEnabled = a.cfg.TUNEnable
			}
			a.connCount = len(conns)
			// 下载测速期间 worker 会临时把 select 组切到被测节点，refresh 可能
			// 撞上这个窗口拉回被测节点。用本地用户选择覆盖，避免界面把当前激活
			// 节点跳到正在测速的节点（切配置等新组保持内核值）。
			preserveSelectedNodes(groups, a.groups, a.speedTestingActive())
			a.groups, a.rules = groups, rules
			a.mergeMeasuredDelay(proxies)
			a.proxies = proxies
			// 订阅档案由 MeowGo 自己管理，不再依赖 meow 的 /api/subscriptions（它会合并进主配置）。
			a.profiles = loadProfiles()
			// 托盘菜单的开关勾选与订阅列表跟随刷新同步。
			a.syncTrayMenu()
			// 数据变了就让规则页的过滤/目标缓存失效。
			a.rulesVersion++
			a.connected = len(errs) == 0
			if len(errs) > 0 {
				a.setStatus("status.connectFail", strings.Join(errs[:1], ""))
			} else if !keep {
				// 操作类刷新（切换节点/模式等）保留刚才设置的结果文案，
				// 否则紧接着的“已连接 <地址>”会盖掉用户刚做的操作提示。
				a.setStatus("status.connected", meowBaseURL)
			}
			// 卡片状态与分组列表都改用细粒度信号，全量刷新后必须同步它们，
			// 否则缓存的信号还停留在上一份数据上。
			a.syncAllNodeStates()
			a.refreshAllGroupItems()
			a.bumpAll()
		})
	}()
}

// mergeMeasuredDelay 把本地测速缓存合并进刚拉到的代理数据。
// meow 切换节点/重载配置后会把 delay 清零，若直接用它的返回值覆盖，
// 已测出的速度就会变回"测试"：meow 有值时以它为准并同步缓存，
// meow 归零时用本地缓存回填（手动测速的结果不会丢）。
func (a *app) mergeMeasuredDelay(proxies map[string]proxyInfo) {
	if a.measuredDelay == nil {
		a.measuredDelay = make(map[string]int)
	}
	if a.failedProxies == nil {
		a.failedProxies = make(map[string]bool)
	}
	for name, info := range proxies {
		if info.Delay > 0 {
			a.measuredDelay[name] = info.Delay
			delete(a.failedProxies, name)
		} else if cached := a.measuredDelay[name]; cached > 0 {
			info.Delay = cached
			proxies[name] = info
		}
	}
}

// runAction 在后台执行写操作，完成后刷新数据。
func (a *app) runAction(fn func(c *meowClient) error, okMsg string) {
	c := a.client
	go func() {
		err := fn(c)
		updateUI(func() {
			if err != nil {
				a.setStatus("status.actionFail", err.Error())
			} else {
				a.setRawStatus(okMsg)
			}
			// 保留操作结果文案，别让刷新把它覆盖成“已连接 <地址>”。
			a.refresh(true)
		})
	}()
}

// startConnectionsTicker 每秒拉取活动连接，驱动连接页和侧栏连接卡片数字。
// 规则页有上万行，刷新时跳过 Invalidate（数据照常更新），避免内存暴涨。
func (a *app) startConnectionsTicker() {
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for range ticker.C {
			conns, err := a.client.connections()
			if err != nil {
				continue
			}
			mygo.RunOnMain(func() {
				a.connections = conns
				a.connCount = len(conns)
				// 只刷新连接数/流量文本与图表，不重建侧栏节点（避免点击丢失）。
				a.bumpStats()
			})
		}
	}()
}

func (a *app) startTrafficTicker() {
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for range ticker.C {
			tr, err := a.client.traffic()
			if err != nil {
				continue
			}
			// 侧边栏流量图每秒都要采样；概览页数字和图表都依赖它。
			// 规则页有上万行，不因流量变化触发整棵树重绘（内存暴涨主因），
			// 但数据照常入缓冲，切回其它页时图表就是最新的。
			mygo.RunOnMain(func() {
				a.pushTrafficSample(tr)
				// 缓冲未填满时也要重绘，让曲线逐点长出来；填满后只在数值变化时刷新。
				if a.traffic == tr && len(a.trafficUp) >= trafficHistorySize {
					return
				}
				a.traffic = tr
				// 只刷新侧栏流量图与状态栏，不重建侧栏节点（避免点击丢失）。
				a.bumpStats()
			})
		}
	}()
}

func formatBytes(b int64) string {
	if b < 1024 {
		return fmt.Sprintf("%d B", b)
	}
	if b < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(b)/1024)
	}
	if b < 1024*1024*1024 {
		return fmt.Sprintf("%.1f MB", float64(b)/(1024*1024))
	}
	return fmt.Sprintf("%.2f GB", float64(b)/(1024*1024*1024))
}

func formatUnix(sec int64) string {
	if sec <= 0 {
		return "-"
	}
	return time.Unix(sec, 0).Format("2006-01-02 15:04")
}

func (a *app) sortedProxyNames() []string {
	names := make([]string, 0, len(a.proxies))
	for name := range a.proxies {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (a *app) view() {
	// 测试里的 app 不一定走 main() 的初始化路径，这里兜底建好信号。
	if a.revs.ui == nil {
		a.initSignals()
	}
	// MyGo 1.0 的视图只运行一次。用 SetThemes 提供浅/深两套淡边框主题，
	// 让窗口继续跟随全局外观；不能用 SetTheme，那会让窗口脱离系统外观，
	// 小太阳按钮调用 mygo.Theme.SetSource 后就不会更新这个窗口。
	c := ui.Current()
	a.uiCtx = c
	c.SetThemes(softBorderTheme(ui.LightTheme()), softBorderTheme(ui.DarkTheme()))
	if a.client == nil || a.client.secret != a.secret {
		a.client = newMeowClient(meowBaseURL, a.secret)
	}
	// 整体结构：顶部整条标题栏 + 中间 Split（左右）+ 底部整条状态栏。
	// 标题栏、状态栏贯穿左右各自成整体，Split 只控制中间的左右分栏。
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		// 顶部标题栏：整条可拖动/双击最大化，左侧应用名，右侧排序/工具/窗口按钮。
		a.titleBar()

		// 中间：Split 占满标题栏与状态栏之间的剩余高度。
		// 侧栏宽度用信号保存，拖到 40 DIP 以下时钳到 200，避免三段按钮文字被挤成省略号。
		ui.Split(a.F(&a.sidebarWidth), func() {
			// 左列背景和右列、标题栏、状态栏一样走 shellBackground()：浅色统一 #eff4f9，
			// 深色沿用 Palette.Background，卡片靠自身底色从页面上凸显。
			// 侧栏卡片只建一次：选中态/数据用响应式属性与函数式文本更新，
			// 不再整体重建，避免每秒轮询时点击瞬间节点被销毁造成点击丢失。
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(shellBackground())).Children(func() {
				a.sidebarProxyModeCard()
				a.sidebarSwitchCards()
				a.sidebarSubscriptionCard()
				a.sidebarProxyGroupCard()
				a.sidebarNavCard("/group", iconGroup, "nav.group", false)
				a.sidebarNavCard("/rule", iconRule, "nav.rule", false)
				a.sidebarNavCard("/kernel", iconKernel, "nav.kernel", false)
				a.sidebarNavCard("/settings", iconSetting, "nav.settings", true)
				// 连接卡片固定在侧栏底部：弹性空格吸收剩余高度，卡片总高超窗口时压成 0。
				ui.Box().Style(style.Grow(1), style.Height(1))
				a.sidebarTrafficChart()
			})
		}, func() {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(shellBackground())).Children(func() {
				a.router.View(func(r *ui.Route) {
					switch {
					case r.Match("/overview"):
						r.Title(tr("nav.overview"))
						a.overviewPage()
					case r.Match("/proxy"):
						r.Title(tr("nav.proxy"))
						a.proxyPage()
					case r.Match("/subscription"):
						r.Title(tr("nav.subscription"))
						a.subscriptionPage()
					case r.Match("/group"):
						r.Title(tr("nav.group"))
						a.groupPage()
					case r.Match("/rule"):
						r.Title(tr("nav.rule"))
						a.rulePage()
					case r.Match("/connections"):
						r.Title(tr("nav.connections"))
						a.connectionsPage()
					case r.Match("/kernel"):
						r.Title(tr("nav.kernel"))
						a.kernelPage()
					case r.Match("/tun"):
						r.Title(tr("nav.tun"))
						a.tunPage()
					case r.Match("/settings"):
						r.Title(tr("nav.settings"))
						a.settingsPage()
					default:
						simplePage(tr("page.notFound.title"), tr("page.notFound.desc"))
					}
				}).Style(style.Width(style.Fill), style.Height(style.Fill))
			})
		}).Reset(250).Limits(ui.SplitLimits{FirstMin: 200}).Style(style.Grow(1), style.MinWidth(40)).OnChange(func() {
			if a.sidebarWidth < 200 {
				a.sidebarWidth = 200
				a.F(&a.sidebarWidth).Set(200)
			}
		})

		// 底部状态栏贯穿左右，仿 VS Code 风格：信息之间用细竖线分隔，
		// 连接状态前带圆点（连通绿色、断开灰色）。背景与四处统一，顶边已去掉。
		ui.Row().Style(style.Width(style.Fill), style.Padding(6, 20, 6, 10), style.Align(style.Center), style.Background(shellBackground())).Children(func() {
			// sep 画一根 1px 竖线，两侧留白，用作信息项之间的分隔。
			sep := func() {
				ui.Box().Style(style.Width(10))
				ui.Box().Style(style.Width(1), style.Height(12), style.Background(style.Palette.Border))
				ui.Box().Style(style.Width(10))
			}
			// 版本号做成圆角按钮，点击跳到设置页并触发检查更新。
			// ButtonBase 的 Label 只作无障碍名，文字要放进 Children 才会渲染。
			versionBtn := ui.ButtonBase().Label(Version).Style(style.Padding(2, 7), style.Radius(999),
				style.Background(style.LightDark(style.Hex("#f0f3f9"), style.Palette.Surface)),
				style.BorderWidth(1), style.BorderColor(style.LightDark(style.Hex("#dee1e6"), style.Palette.Border)),
				style.Cursor(style.CursorPointer),
				style.Hover(
					style.Background(style.LightDark(style.Hex("#e7e9ef"), style.Palette.SurfaceHover)),
					style.BorderColor(style.LightDark(style.Hex("#d6d8de"), style.Palette.Border)),
					style.TextColor(style.LightDark(style.Hex("#33333d"), style.Palette.Text))))
			versionBtn.Children(func() {
				ui.Text(Version).Style(style.FontSize(12), style.TextColor(style.LightDark(style.Hex("#606573"), style.Palette.TextMuted)))
				// 有新版本时在版本号右上角点亮一个蓝点。绝对定位不占布局；
				// 背景/边框走函数式样式，跟随 updateDot 信号就地重绘，不重建状态栏。
				// 描边和背景都跟随 updateDot：熄灭时整点透明，不留白圈。
				dotColor := func() style.Color {
					if a.updateDot != nil && a.updateDot.Get() {
						return style.Palette.Accent
					}
					return style.Color{}
				}
				ui.Box().Style(style.Position(style.Absolute), style.Top(-3), style.Right(-3),
					style.Width(9), style.Height(9), style.Radius(999), style.BorderWidth(1.5),
					style.BorderColor(func() style.Color {
						if a.updateDot != nil && a.updateDot.Get() {
							return style.Palette.Background
						}
						return style.Color{}
					}),
					style.Background(dotColor))
			}).OnClick(func() {
				a.router.Push("/settings")
				a.beginCheckUpdate()
			})
			sep()
			ui.Icon(iconMemory).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			ui.Box().Style(style.Width(4))
			// 内存/连接状态随后台轮询变化，用 stats 信号驱动函数式文本更新，
			// 不重建节点（状态栏无卡片点击，但保持一致的消息模型）。
			ui.Text(func() string { a.revs.stats.Get(); a.revs.bar.Get(); return a.memText }).
				Style(style.TextColor(style.Palette.TextMuted), style.FontSize(12))
			ui.Box().Style(style.Grow(1))
			// 连接状态圆点：颜色由 a.connected 决定，用函数式颜色跟随。
			ui.Text("●").Style(style.FontSize(10), style.TextColor(func() style.Color {
				a.revs.stats.Get()
				a.revs.bar.Get()
				if a.connected {
					return style.Palette.Success
				}
				return style.Palette.TextMuted
			}))
			ui.Box().Style(style.Width(6))
			ui.Text(func() string { a.revs.stats.Get(); a.revs.bar.Get(); return a.statusText() }).
				Style(style.TextColor(style.Palette.TextMuted), style.FontSize(12))
		})
	})

	// 订阅 YAML 查看弹窗，盖在整个窗口之上。
	a.profileViewDialog()
}

// titleBar 是贯穿左右的一整条标题栏：左侧应用名，整条可拖动、双击切换最大化，
// 右上角是排序控件、圆形工具按钮和三个窗口按钮。
func (a *app) titleBar() {
	// 背景与左右列、状态栏统一走 shellBackground()，底边已去掉。
	bar := ui.Row().Style(style.Width(style.Fill), style.Height(40), style.Align(style.Center), style.Background(shellBackground())).DragWindow()

	bar.OnWindowDoubleClick(func() { a.toggleMaximize() })
	bar.Children(func() {
		// 左侧应用名：图标 + 应用名。
		ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Padding(0, 12)).Children(func() {
			if appIconSource != nil {
				ui.Image(func() ui.ImageSource { return appIconSource }).Style(style.Width(20), style.Height(20))
			}
			ui.Text(appDisplayName).Style(style.TextColor(style.Palette.Accent))
		})

		ui.Box().Style(style.Grow(1), style.Height(40))

		// 圆形工具按钮（浅色 #fcfcfc 圆底 + 深色图标），悬停加深。
		// tipKey 非空时挂函数式 tooltip，文案随语言切换更新。
		roundBtn := func(label string, icon *ui.SVG, fn func(), tipKey string) {
			b := ui.ButtonBase().Label(label).Style(style.Width(28), style.Height(28), style.Align(style.Center),
				style.Justify(style.Center), style.Radius(999), style.Cursor(style.CursorPointer),
				style.Background(themeRoundButtonBg),
				style.Hover(style.Background(themeRoundButtonHoverBg)))
			if tipKey != "" {
				b.Tooltip(a.trLive(tipKey))
			}
			b.Children(func() {
				ui.Icon(icon).Style(style.FontSize(13), style.TextColor(style.Palette.Text))
			}).OnClick(fn)
		}

		// 排序控件只在代理页显示。路由会变化，用 router 的 Path 作为信号驱动 ui.Show。
		onProxy := func() bool { return a.router.Path() == "/proxy" }
		ui.Show(onProxy, func() {
			// “保存 + 超时开关”：保存按钮把当前配置剔超时节点后另存为本地快照。
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				roundBtn(tr("win.saveSnapshot"), iconSave, func() { a.saveSnapshot() }, "win.saveSnapshot.tip")
				showSig := a.showTimeoutSignal()
				// 完全复刻分段按钮的两层结构：外层 track 画 1 物理像素大框，
				// 内层 ToggleBase 作为「段按钮」，二者之间留 t.Space(0.5)=2px
				// 空隙（露出 track 底色），和右侧分段按钮观感一致。
				// checked 态内层凸起白底 + 阴影 + 1px 段框；unchecked 恒为深灰底
				// （常态与 hover 同色），用颜色明确表示「没选中」。
				t := ui.Current().Theme()
				segRadius := max(t.Radius-t.Space(0.5), 0)
				track := ui.Row().Style(
					style.Align(style.Stretch),
					style.Padding(t.Space(0.5)),
					style.Radius(t.Radius),
					style.Background(segmentTrackBg),
				)
				track.Draw(func(p *ui.Painter, r ui.Rect) {
					scale := p.Scale()
					if scale <= 0 {
						return
					}
					p.Border(r, segmentCheckedLine, float32(1)/scale, t.Radius)
				})
				track.Children(func() {
					toggle := ui.ToggleBase(showSig).Label(tr("win.timeoutFilter"))
					toggle.Style(
						style.Padding(t.Space(1), t.Space(3)),
						style.Radius(segRadius),
						style.Background(style.Palette.SurfaceHover),
						style.TextColor(segmentIdleText),
						style.Cursor(style.CursorPointer),
						style.Checked(style.Background(segmentCheckedBg), style.TextColor(segmentCheckedText),
							style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 2, Spread: 0, Color: segmentCheckedShadow})),
						style.FontSize(12),
					)
					// 选中段的 1 物理像素边框：读信号动态判断，切换后重画。
					toggle.Draw(func(p *ui.Painter, r ui.Rect) {
						if !showSig.Get() {
							return
						}
						scale := p.Scale()
						if scale <= 0 {
							return
						}
						p.Border(r, segmentCheckedBtnLine, float32(1)/scale, segRadius)
					})
					ui.Watch(func() bool { return showSig.Get() }, func(_, _ bool) { toggle.Repaint() })
					toggle.Children(func() {
						ui.Text(func() string { return tr("win.timeoutFilter") }).Style(style.SingleLine(true))
					}).OnChange(func() {
						a.hideTimeout = !showSig.Peek()
						// 只改各组的列表信号，卡片和输入框都不重建。
						a.refreshAllGroupItems()
					})
				})
			})
			// “超时”和“排序”之间的细竖线分隔符。
			ui.Row().Style(style.Padding(0, 8), style.Align(style.Center)).Children(func() {
				ui.Box().Style(style.Width(1), style.Height(12), style.Background(style.Palette.Border))
			})

			ui.Text(tr("win.sortBy")).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(12))
			ui.Box().Style(style.Width(6))
			sortSig := a.I(&a.proxySort)
			sortParts := segmentedWithPointer(sortSig, func() {
				// SegmentedBase 只更新自己的 Signal；排序逻辑读的是字段。
				// 必须在这里写回，否则 syncSignals 会把信号改回旧值。
				a.proxySort = sortSig.Peek()
				// 只重排各组的列表，GridView 按 key 移动卡片，不重建页面。
				a.refreshAllGroupItems()
			}, false, a.trLive("proxy.sort.name"), a.trLive("proxy.sort.delay"), a.trLive("proxy.sort.download"))
			sortParts.Group.Style(style.FontSize(12)).Label(tr("win.sortBy"))
			ui.Box().Style(style.Width(10))
		})

		// 节点显示模式 + 前两个圆形按钮只在代理页显示。
		ui.Show(onProxy, func() {
			// 详细/精简：详细=节点卡两行（含类型+udp），精简=一行。
			// 切换要重建分组卡片（单元格高度随行数变），故 bumpUI。
			detailSig := a.I(&a.nodeCardCompact)
			detailParts := segmentedWithPointer(detailSig, func() {
				a.nodeCardCompact = detailSig.Peek()
				a.bumpUI()
			}, false, a.trLive("proxy.view.detail"), a.trLive("proxy.view.compact"))
			detailParts.Group.Style(style.FontSize(12))
			ui.Box().Style(style.Width(10))

			roundBtn(tr("win.testAll"), iconRefresh, func() { a.testAllProxies() }, "")
			ui.Box().Style(style.Width(10))
			roundBtn(tr("win.testAllDownload"), iconDownload, func() { a.testAllDownloadSpeeds() }, "")
			ui.Box().Style(style.Width(10))
		})
		// 主题切换的小太阳与 GitHub 按钮都已从标题栏移除：
		// 太阳直接删掉，GitHub 移到设置页“应用版本”行。
		ui.Box().Style(style.Width(8))

		// 窗口按钮：平时透明，悬停时最小化/最大化变灰、关闭变红。
		// maximize 为 true 时登记为系统最大化按钮：MyGo 会在其上盖一层透明窗口
		// 接管命中测试，让 Windows 11 悬停时能弹出贴靠布局（snap layouts）。
		// 点击行为不变，仍由各自的 fn（a.maximize 等）处理。
		winBtn := func(label string, icon *ui.SVG, fn func(), danger, maximize bool) {
			bg := style.Transparent
			hoverBg := style.Palette.SurfaceHover
			fg := style.Palette.Text
			if danger {
				hoverBg = style.Palette.Danger
			}
			b := ui.ButtonBase().Label(label).Style(style.Width(46), style.Height(40), style.Align(style.Center),
				style.Justify(style.Center), style.Cursor(style.CursorPointer),
				style.Background(bg), style.Hover(style.Background(hoverBg)))
			el := b.Children(func() {
				iconStyle := []style.Attr{style.FontSize(15), style.TextColor(fg)}
				if danger {
					// 红底上要用明确的白色叉；用 Hover 属性跟随按钮的悬停态。
					iconStyle = append(iconStyle, style.Hover(style.TextColor(style.RGB(255, 255, 255))))
				}
				ui.Icon(icon).Style(iconStyle...)
			}).OnClick(fn)
			if maximize {
				el.MaximizeButton()
			}
		}
		winBtn(tr("win.minimize"), iconMinimize, func() { a.minimize() }, false, false)
		ui.Dynamic(func() {
			a.revs.bar.Get()
			if a.windowMaximized() {
				winBtn(tr("win.restore"), iconRestore, func() { a.restore() }, false, false)
			} else {
				winBtn(tr("win.maximize"), iconMaximize, func() { a.maximize() }, false, true)
			}
		})
		winBtn(tr("win.close"), iconClose, func() { a.closeWindow() }, true, false)
	})
}

// softBorderTheme 基于当前主题做一份副本，调整两处：
//   - Border：MyGo 的 1px 边框是设备无关像素，在高 DPI 屏上会放大到 2 物理像素，
//     换成更接近背景的灰能让线在视觉上变细；浅色 #dcdce0 比原 #e8e8ec 深一档，
//     也缓和 Split 分隔条 hover 时硬编码的 Accent 蓝与常态边框的反差。
//   - Surface（仅浅色）：MyGo 的输入框/文本域/下拉框/普通按钮底色都取 Palette.Surface，
//     原 #f4f4f5 偏灰；改成近白 #fcfcfc 与白底页面协调。深色保持原值不动。
//   - Inverse/InverseText：tooltip 和 toast 都走这对令牌。MyGo 默认是反色
//     （浅色主题黑底白字、深色主题白底黑字），改成跟随界面明暗：浅色浅底黑字、
//     深色深底浅字。
//
// 其余配色与明暗切换全部保留。注意订阅档案卡底色由 themeNodeBackground 单独控制，
// 不借 Palette.Surface，浅色已与代理节点卡统一为纯白 #ffffff。
func softBorderTheme(t *ui.Theme) *ui.Theme {
	copy := *t
	if t.Dark {
		copy.Border = style.Hex("#303034")      // 对 #18181b 亮约 24 阶
		copy.Inverse = style.Hex("#2b333b")     // 深底气泡，比窗口 #1a2129 亮一档
		copy.InverseText = style.Hex("#e8eaed") // 浅字
	} else {
		copy.Border = style.Hex("#dcdce0")      // 比 #e8e8ec 深一档，缓和 hover 蓝的反差
		copy.Surface = style.Hex("#fcfcfc")     // 输入框/下拉框/按钮底色：接近白底
		copy.Inverse = style.Hex("#ffffff")     // 白底气泡，跟随界面浅色（非反色）
		copy.InverseText = style.Hex("#232429") // 黑字，和侧栏选中文字一致
	}
	return &copy
}

// 背景色用 Palette/LightDark，随窗口主题变化。
// MyGo v1 的侧栏视图只构建一次，若在构建时捕获 ui.Theme，小太阳切换主题后
// 卡片会停留在旧明暗；这些颜色由主题令牌在绘制时解析，不需要重建视图。
var (
	themeShellBackground = style.LightDark(style.Hex("#eff4f9"), style.Hex("#1a2129"))
	themeCardBackground  = style.LightDark(style.Palette.Background, style.Palette.Surface)
	themePaleCardBg      = style.LightDark(style.Hex("#f9f9f9"), style.Palette.Surface)
	// 订阅档案卡底色：浅色纯白 #ffffff，与代理节点卡 themeProxyNodeBg 同款。
	// 容器是 #f7f9fd 蓝白，白卡能浮起。深色仍走 Palette.Background。
	// 不借 Palette.Surface：softBorderTheme 把它全局改成近白 #fcfcfc。
	themeNodeBackground = style.LightDark(style.Hex("#ffffff"), style.Palette.Background)
	// 搜索胶囊条（规则页筛选框、代理组搜索框）底色：原本借 SurfaceHover 显灰，
	// 为和近白输入框协调，浅色改 #fcfcfc，深色维持 SurfaceHover 不动。
	themeSearchBarBg = style.LightDark(style.Hex("#fcfcfc"), style.Palette.SurfaceHover)
	themeCardBorder  = style.LightDark(style.Hex("#e6e6e6"), style.Palette.Border)
	// 代理节点卡：常态纯白 #ffffff + 1px #d5d6d8 边框，
	// 选中 #dae8f5 底 + 1px #0067c0 边框；深色沿用原令牌保持可读。
	// 白卡要浮起来，容器必须比它暗——见 themeProxyGroupBg。
	themeProxyNodeBg         = style.LightDark(style.Hex("#ffffff"), style.Palette.Background)
	themeProxyNodeSelectedBg = style.LightDark(style.Hex("#dae8f5"), style.Palette.Accent.Alpha(0.10))
	themeProxyNodeBorder     = style.LightDark(style.Hex("#d5d6d8"), style.Color{})
	themeProxyNodeSelBorder  = style.LightDark(style.Hex("#0067c0"), style.Color{})
	// 节点卡 hover：浅色 #f5f7f9，比纯白暗约 10 级、明显淡于 Palette.SurfaceHover
	// 的 #e9e9ec，避免整卡一放上去就灰得发重；深色沿用 SurfaceHover 保持反馈。
	themeProxyNodeHoverBg = style.LightDark(style.Hex("#f5f7f9"), style.Palette.SurfaceHover)
	// 代理组分组容器底色：浅色 #f7f9fd（蓝白，跟外壳 #eff4f9 同冷蓝家族）。
	// 比外壳亮一档让分组边界清楚，又比纯白节点卡 #ffffff 暗一档、白卡照样浮起。
	// 不发黄、和整体冷色系统一。
	// 不复用 paleCardBackground()（#f9f9f9 全站共用），避免改动波及概览/连接/设置页。
	themeProxyGroupBg = style.LightDark(style.Hex("#f7f9fd"), style.Palette.Surface)
	// 订阅页卡片容器底色（新增订阅区 + 订阅列表区）：浅色 #f7f9fd 蓝白，与代理组容器同款。
	// 单独令牌，不改全站共用的 paleCardBackground()（#f9f9f9），避免波及概览/规则/设置页。
	themeSubscriptionCardBg = style.LightDark(style.Hex("#f7f9fd"), style.Palette.Surface)
	// 小圆按钮常态背景：浅色统一 #fcfcfc，深色沿用各自原色保持可读。
	// 有底的圆按钮（标题栏工具、订阅卡）深色仍是 SurfaceHover；
	// 原本透明的角标按钮（代理卡、规则行）深色仍透明。
	themeRoundButtonBg = style.LightDark(style.Hex("#fcfcfc"), style.Palette.SurfaceHover)
	themeGhostButtonBg = style.LightDark(style.Hex("#fcfcfc"), style.Transparent)
	// 小圆按钮 hover 背景：浅色统一 #e5eaf1（比原先 #f5f7f9 深一档，
	// hover 反馈更明显——原值太淡，鼠标放上去几乎看不出变化），深色沿用各自原色。
	// 有底的圆按钮（标题栏工具、订阅卡）深色仍是 SurfacePressed；
	// 原本透明的角标按钮（代理卡、规则行）深色仍是 SurfaceHover。
	themeRoundButtonHoverBg = style.LightDark(style.Hex("#e5eaf1"), style.Palette.SurfacePressed)
	themeGhostButtonHoverBg = style.LightDark(style.Hex("#e5eaf1"), style.Palette.SurfaceHover)
	// 侧栏底部连接卡片：固定选中态外观——浅 #fcfcfc / 深 #242b33 底，不随 hover/选中变化。
	themeConnectionCardBg = style.LightDark(style.Hex("#fcfcfc"), style.Hex("#242b33"))
)

// shellBackground 是标题栏、状态栏、左右内容区共用的背景：
// 浅色 #eff4f9、深色 #1a2129，四处同色避免明暗切换时出现色块断层。
func shellBackground() style.Color { return themeShellBackground }

// cardBackground 是卡片背景：浅色用纯白，深色沿用主题 Surface。
func cardBackground() style.Color { return themeCardBackground }

// paleCardBackground 是右侧页面卡片的统一背景：浅色 #f9f9f9（比纯白略灰），
// 深色沿用主题 Surface 保持可读。全站右侧卡片（总览/规则/内核/tun/代理/连接/设置/订阅/代理组）统一用它。
func paleCardBackground() style.Color { return themePaleCardBg }

// cardBorder 是卡片 1px 边框色：浅色 #e6e6e6，深色沿用主题 Border（避免浅灰在深色下发亮）。
func cardBorder() style.Color { return themeCardBorder }

// simplePage 是设置页等尚未实现页面的占位内容。
func simplePage(title, desc string) {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20, 24, 24, 24), style.Gap(10)).Children(func() {
		ui.Text(title).Style(style.FontSize(28), style.FontWeight(style.Bold))
		ui.Text(desc).Style(style.TextColor(style.Palette.TextMuted))
	})
}

func main() {
	// 更新器模式：必须最先判断，不能初始化 UI / 拉起 meow，否则会端口冲突。
	// 该进程由主程序用 --__update 启动，只做文件替换再拉起新版本。
	if len(os.Args) > 1 && os.Args[1] == updateFlag {
		if err := runUpdater(os.Args[2:]); err != nil {
			log.Printf("updater failed: %v", err)
		}
		return
	}

	// 原生 UI 每帧重建视图，临时对象多；收紧 GC 目标，避免堆一路涨到 100+ MB。
	debug.SetGCPercent(40)

	// 读取语言偏好；偏好文件内容是下拉框显示的文字，需映射回语言 ID。
	p := loadPrefs()
	lang := p.Language
	if lang == "" {
		lang = languageOptions[0]
	}
	currentLang = langFromLabel(lang)

	theme := p.Theme
	if theme == "" {
		theme = string(mygo.ThemeSystem)
	}
	applyTheme(theme) // 可在 App.Run 前调用，让启动时就是选定外观

	a := &app{
		router:          ui.NewRouter(defaultRoute),
		sidebarWidth:    250,
		groupType:       "select",
		ruleType:        "DOMAIN",
		ruleTarget:      "DIRECT",
		groupSearch:     make(map[string]string),
		groupSearchOpen: make(map[string]bool),
		groupCollapsed:  make(map[string]bool),
		nodeCardCompact: 1, // 节点卡默认精简（一行）
		language:        lang,
		autoStart:       loadAutoStart(),
		systemProxy:     loadSystemProxy(),
		theme:           theme,
	}
	a.initSignals()
	a.client = newMeowClient(meowBaseURL, "")

	// 旧版本的订阅档案存在程序目录里，先搬到用户目录，再加载清单。
	// 必须在 loadProfiles 之前，否则首次升级启动会因找不到档案回退到本地配置。
	migrateProfiles()

	// 启动时使用上次选中的配置档案。档案由 MeowGo 自己维护，与 meow 的订阅 API 无关。
	store := loadProfiles()
	a.profiles = store
	configPath, err := configPathFor(store, store.Active)
	if err == nil {
		if _, statErr := os.Stat(configPath); statErr != nil {
			err = statErr
		}
	}
	if err != nil {
		log.Printf("active profile: %v; falling back to local config", err)
		if dir := meowRuntimeDir(); dir != "" {
			configPath = filepath.Join(dir, "config.yaml")
		}
		store.Active = localProfile
		a.profiles = store
		_ = saveProfiles(store)
	}

	a.configPath = configPath
	// 全局端口覆盖层：首次运行用当前档案端口播种，之后以 listeners.json 为准。
	// 启动前把全局端口写进档案，让 meow 一开始就监听固定端口；切档案时同样写入。
	listeners := loadOrSeedListeners(configPath)
	a.listeners = &listeners
	if err := writeListenerOverrides(configPath, listeners); err != nil {
		log.Printf("listeners: startup apply: %v", err)
	}
	// 控制器未运行时用选中的 YAML 拉起内置 meow.exe；退出时只清理自己启动的进程。
	proc := &meowProcess{}
	a.proc = proc
	defer proc.stop()
	if msg, err := proc.ensureMeow(meowAddr, configPath); err != nil {
		a.setStatus("status.startFail", err.Error())
		log.Print(a.statusText())
	} else {
		a.setRawStatus(msg)
	}

	a.startTrafficTicker()
	a.startConnectionsTicker()
	a.startMemoryTicker()
	mygo.App.WhenReady(func() {
		w := mygo.NewWindow(mygo.WindowOptions{
			Title:             "meow-rs",
			Width:             1100,
			Height:            760,
			MinWidth:          720,
			MinHeight:         520,
			TitleBarStyle:     mygo.TitleBarHidden,
			HideWindowButtons: true,
			TitleBarHeight:    40,
			Content:           ui.View(a.view),
		})
		// 吞掉 Ctrl+Shift+C：MyGo 默认用它打开原生 UI 检查器，容易误触；
		// 需要调试时从设置页的“调试工具”按钮打开（内部走 F12）。
		if err := mygo.GlobalShortcut.Register("Ctrl+Shift+C", func() {}); err != nil {
			log.Printf("disable inspector shortcut: %v", err)
		}
		// 最大化/还原时同步自绘标题栏的图标。
		w.OnMaximize(func() { updateUI(func() { a.maximized = true }) })
		w.OnUnmaximize(func() { updateUI(func() { a.maximized = false }) })
		a.setUpTray()
		// 按启动时的系统代理状态设置标题栏、任务栏和托盘图标（dev 模式同样生效）。
		a.syncAppIcons()
		a.refresh()
		// 启动 5 秒后静默检查一次新版本：只点亮版本号红点，
		// 不打断当前页面，用户点版本号再走完整的检查/更新流程。
		time.AfterFunc(startupUpdateCheckDelay, func() {
			updateUI(func() { a.autoCheckUpdate() })
		})
	})
	// 退出时若系统代理由 MeowGo 开启，自动关闭，避免留下失效的代理设置。
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { a.closeSystemProxyOnQuit() })

	// 最后一个窗口关闭（隐藏）后不退出，保持在系统托盘里。
	mygo.App.OnWindowAllClosed(func() {})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
