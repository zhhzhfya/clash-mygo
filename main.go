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
	"github.com/egoist/mygo/ui"
)

const (
	meowBaseURL  = "http://127.0.0.1:9090"
	meowAddr     = "127.0.0.1:9090"
	githubURL    = "https://github.com/zhhzhfya/clash-mygo"
	defaultRoute = "/proxy" // 启动后默认进入代理组页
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

	// 左侧标题栏应用图标：默认 app.png，系统代理开启时由 syncAppIcons 换成 app_on.png。
	appIconSource, _ = ui.DecodeImage(appIconBytes(48))
)

type app struct {
	router       *ui.Router
	tray         *mygo.Tray // 系统托盘，按系统代理状态切换图标
	sidebarWidth float32
	client       *meowClient
	proc         *meowProcess
	configPath   string // 当前内核加载的 YAML 绝对路径，供内核设置改写后重载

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
	hideTimeout            bool              // 代理页是否隐藏测速超时的节点；false=显示（默认）
	groupSearch            map[string]string // 每个代理组的搜索词
	groupSearchOpen        map[string]bool   // 每个代理组的搜索框是否展开
	groupCollapsed         map[string]bool   // 每个代理组是否折叠
	ruleType, rulePayload  string
	ruleTarget, ruleFilter string
	rulePageIndex          int          // 规则分页，从 0 开始
	ruleListState          ui.ListState // 规则表格状态：列宽、滚动位置等，必须持久化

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
}

// setRawStatus 设置已翻译好的状态文案（如 meow 启动提示），不参与语言切换。
func (a *app) setRawStatus(msg string) {
	a.statusKey = ""
	a.statusArgs = nil
	a.status = msg
}

// statusText 返回按当前语言渲染的状态栏文案。
func (a *app) statusText() string {
	if a.statusKey != "" {
		return trf(a.statusKey, a.statusArgs...)
	}
	return a.status
}

// setUpdateStatus 记录更新状态文案的 i18n key，切换语言后同步刷新。
func (a *app) setUpdateStatus(key string, args ...any) {
	a.updateStatusKey = key
	a.updateStatusArgs = args
	a.updateStatus = trf(key, args...)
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
				if a.router.Path() != "/rule" {
					for _, w := range mygo.Windows() {
						w.Invalidate()
					}
				}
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
				if a.router.Path() != "/rule" {
					for _, w := range mygo.Windows() {
						w.Invalidate()
					}
				}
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

func (a *app) view(c *ui.Context) {
	// 每帧基于 MyGo 默认主题复制一份，只调淡边框色：默认 #d9d9de 在白卡片上
	// 对比过强，1px 边框看起来偏粗。MyGo 每帧重建主题，不影响深/浅色切换。
	c.SetTheme(softBorderTheme(c.Theme()))
	t := c.Theme()
	if a.client == nil || a.client.secret != a.secret {
		a.client = newMeowClient(meowBaseURL, a.secret)
	}
	// 整体结构：顶部整条标题栏 + 中间 Split（左右）+ 底部整条状态栏。
	// 标题栏、状态栏贯穿左右各自成整体，Split 只控制中间的左右分栏。
	ui.Column(c).Fill().Children(func() {
		// 顶部标题栏：整条可拖动/双击最大化，左侧应用名，右侧排序/工具/窗口按钮。
		a.titleBar(c)

		// 中间：Split 占满标题栏与状态栏之间的剩余高度。
		// MyGo Split 自身只保证拖到 40 DIP；这里钳到 200，避免三段模式按钮的文字被挤成省略号。
		ui.Split(c, &a.sidebarWidth, func() {
			// 左列整列用和 Sidebar 一致的灰底，卡片外围才不会露出窗口白底。
			// 原侧栏导航项已全部改造成下方的小卡片，这里不再渲染 Sidebar。
			ui.Column(c).Fill().Background(t.Surface).Children(func() {
				// 侧边栏小卡片：模式切换、系统代理 / 虚拟网卡（同一行）、当前订阅。
				a.sidebarProxyModeCard(c)
				a.sidebarSwitchCards(c)
				a.sidebarSubscriptionCard(c)
				// 替代原侧栏导航项：代理组（带当前节点）、分组、规则、设置。
				a.sidebarProxyGroupCard(c)
				// 实时流量折线图（标题「连接」并显示活动连接数），紧跟在代理组卡片下面。
				a.sidebarTrafficChart(c)
				a.sidebarNavCard(c, "/group", iconGroup, tr("nav.group"), false)
				a.sidebarNavCard(c, "/rule", iconRule, tr("nav.rule"), false)
				a.sidebarNavCard(c, "/kernel", iconKernel, tr("nav.kernel"), false)
				a.sidebarNavCard(c, "/settings", iconSetting, tr("nav.settings"), true)
			})
		}, func() {
			ui.Column(c).Fill().Background(pageBackground(t)).Children(func() {
				a.router.View(c, func(r *ui.Route) {
					switch {
					case r.Match("/overview"):
						r.Title(tr("nav.overview"))
						a.overviewPage(c)
					case r.Match("/proxy"):
						r.Title(tr("nav.proxy"))
						a.proxyPage(c)
					case r.Match("/subscription"):
						r.Title(tr("nav.subscription"))
						a.subscriptionPage(c)
					case r.Match("/group"):
						r.Title(tr("nav.group"))
						a.groupPage(c)
					case r.Match("/rule"):
						r.Title(tr("nav.rule"))
						a.rulePage(c)
					case r.Match("/connections"):
						r.Title(tr("nav.connections"))
						a.connectionsPage(c)
					case r.Match("/kernel"):
						r.Title(tr("nav.kernel"))
						a.kernelPage(c)
					case r.Match("/tun"):
						r.Title(tr("nav.tun"))
						a.tunPage(c)
					case r.Match("/settings"):
						r.Title(tr("nav.settings"))
						a.settingsPage(c)
					default:
						simplePage(c, tr("page.notFound.title"), tr("page.notFound.desc"))
					}
				}).Fill()
			})
		}).Grow(1).SplitReset(250).OnChange(func() {
			if a.sidebarWidth < 200 {
				a.sidebarWidth = 200
			}
		})

		// 底部状态栏贯穿左右，仿 VS Code 风格：信息之间用细竖线分隔，
		// 连接状态前带圆点（连通绿色、断开灰色）。顶部 1px 灰边、背景跟随主题。
		ui.Row(c).FillWidth().Padding(6, 20, 6, 10).AlignItems(ui.Center).Background(t.Background).
			BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
			// sep 画一根 1px 竖线，两侧留白，用作信息项之间的分隔。
			sep := func() {
				ui.Box(c).Width(10)
				ui.Box(c).Width(1).Height(12).Background(t.Border)
				ui.Box(c).Width(10)
			}
			ui.Text(c, appDisplayName).TextColor(t.TextMuted).FontSize(12)
			sep()
			ui.Text(c, Version).TextColor(t.TextMuted).FontSize(12)
			sep()
			ui.Text(c, a.memText).TextColor(t.TextMuted).FontSize(12)
			ui.Box(c).Grow(1)
			// 连接状态：圆点颜色由 a.connected 决定，文字沿用 a.status（会被测速/订阅等操作临时覆盖）。
			dotColor := t.TextMuted
			if a.connected {
				dotColor = t.Success
			}
			ui.Text(c, "●").FontSize(10).TextColor(dotColor)
			ui.Box(c).Width(6)
			ui.Text(c, a.statusText()).TextColor(t.TextMuted).FontSize(12)
		})
	})

	// 订阅 YAML 查看弹窗，盖在整个窗口之上。
	a.profileViewDialog(c)
}

// titleBar 是贯穿左右的一整条标题栏：左侧应用名，整条可拖动、双击切换最大化，
// 右上角是排序控件、圆形工具按钮和三个窗口按钮。
func (a *app) titleBar(c *ui.Context) {
	t := c.Theme()

	// 底部 1px 灰线和状态栏顶边保持一致，把标题栏和内容区分开。
	bar := ui.Row(c).FillWidth().Height(40).AlignItems(ui.Center).DragWindow().
		BorderWidth(0, 0, 1, 0).BorderColor(t.Border)
	if bar.WindowDoubleClicked() {
		a.toggleMaximize()
	}
	bar.Children(func() {
		// 左侧应用名：图标 + 应用名。
		ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(0, 12).Children(func() {
			if appIconSource != nil {
				ui.Image(c, appIconSource).Width(20).Height(20)
			}
			ui.Text(c, appDisplayName).TextColor(t.Accent)
		})

		ui.Box(c).Grow(1).Height(40)

		// 排序控件只在代理页显示：超时开关 + 描述 + 名称/延迟分段，默认按名称。
		if a.router.Path() == "/proxy" {
			// “超时 + Switch”：开关默认开＝显示超时节点，关掉则隐藏。
			show := !a.hideTimeout
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, tr("win.timeoutFilter")).FontSize(12).TextColor(t.TextMuted).SingleLine()
				if ui.Switch(c, &show).Label(tr("win.showTimeout")).Changed() {
					a.hideTimeout = !show
				}
			})
			ui.Box(c).Width(10)

			ui.Text(c, tr("win.sortBy")).TextColor(t.TextMuted).FontSize(12)
			ui.Box(c).Width(6)
			// 用共用分段控件（外观同内置 Segmented，但每个 segment 加小手光标）。
			sortParts := segmentedWithPointer(c, &a.proxySort, tr("proxy.sort.name"), tr("proxy.sort.delay"), tr("proxy.sort.download"))
			sortParts.Track.FontSize(12).Label(tr("win.sortBy"))
			ui.Box(c).Width(10)
		}

		// 圆形工具按钮（浅灰圆底 + 深色图标），悬停加深。
		roundBtn := func(label string, icon *ui.SVG, fn func()) {
			b := ui.ButtonBase(c).Label(label).Width(28).Height(28).Center().Radius(999).Cursor(ui.CursorPointer)
			if b.Hovered() {
				b.Background(t.SurfacePressed)
			} else {
				b.Background(t.SurfaceHover)
			}
			if b.Children(func() {
				ui.Icon(c, icon).FontSize(13).TextColor(t.Text)
			}).Clicked() {
				fn()
			}
		}
		// 前两个圆形按钮只在代理页显示：一键测延迟、测全部节点下载速度。
		if a.router.Path() == "/proxy" {
			roundBtn(tr("win.testAll"), iconRefresh, func() { a.testAllProxies() })
			ui.Box(c).Width(10)
			roundBtn(tr("win.testAllDownload"), iconDownload, func() { a.testAllDownloadSpeeds() })
			ui.Box(c).Width(10)
		}
		// 太阳按钮：在深色/浅色主题间切换；右侧 GitHub 按钮打开项目主页。
		roundBtn(tr("win.theme"), iconSun, func() { a.toggleTheme() })
		ui.Box(c).Width(10)
		roundBtn(tr("win.github"), iconGitHub, func() { _ = openExternalURL(githubURL) })
		ui.Box(c).Width(8)

		// 窗口按钮：平时透明，悬停时最小化/最大化变灰、关闭变红。
		winBtn := func(label string, icon *ui.SVG, fn func(), danger bool) {
			b := ui.ButtonBase(c).Label(label).Width(46).Height(40).Center().Cursor(ui.CursorPointer)
			hovered := b.Hovered()
			switch {
			case danger && hovered:
				b.Background(t.Danger)
			case danger:
				b.Background(ui.Color{})
			case hovered:
				b.Background(t.SurfaceHover)
			default:
				b.Background(ui.Color{})
			}
			fg := t.Text
			if danger && hovered {
				// t.InverseText 在默认浅色主题里是零值（透明），不能当白色用。
				// 红底上要用明确的白色叉。
				fg = ui.RGB(255, 255, 255)
			}
			if b.Children(func() {
				ui.Icon(c, icon).FontSize(15).TextColor(fg)
			}).Clicked() {
				fn()
			}
		}
		winBtn(tr("win.minimize"), iconMinimize, func() { a.minimize() }, false)
		if a.windowMaximized() {
			winBtn(tr("win.restore"), iconRestore, func() { a.restore() }, false)
		} else {
			winBtn(tr("win.maximize"), iconMaximize, func() { a.maximize() }, false)
		}
		winBtn(tr("win.close"), iconClose, func() { a.closeWindow() }, true)
	})
}

// softBorderTheme 基于当前主题做一份浅边框副本。
// 只改 Border 颜色：MyGo 的 1px 边框是设备无关像素，在高 DPI 屏上会放大到 2 物理像素，
// 换成更接近背景的灰能让线在视觉上变细，同时保留主题其余配色与明暗切换。
func softBorderTheme(t *ui.Theme) *ui.Theme {
	copy := *t
	if t.Dark {
		copy.Border = ui.Hex("#3a3a40") // 原 #3f3f46，略向背景 #27272a 靠拢
	} else {
		copy.Border = ui.Hex("#e8e8ec") // 原 #d9d9de，接近白卡片 #ffffff
	}
	return &copy
}

// pageBackground 是右侧内容区背景：浅色用 #f4f4f5（主题 Surface），
// 深色保持深色主题的底色，避免卡片比页面还暗。
func pageBackground(t *ui.Theme) ui.Color {
	if t.Dark {
		return t.Background
	}
	return t.Surface
}

// cardBackground 是卡片背景：浅色用纯白，深色沿用主题 Surface。
func cardBackground(t *ui.Theme) ui.Color {
	if t.Dark {
		return t.Surface
	}
	return t.Background
}

// simplePage 是设置页等尚未实现页面的占位内容。
func simplePage(c *ui.Context, title, desc string) {
	ui.Column(c).Fill().Padding(20, 24, 24, 24).Gap(10).Children(func() {
		ui.Text(c, title).FontSize(28).Bold()
		ui.Text(c, desc).TextColor(c.Theme().TextMuted)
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
		language:        lang,
		autoStart:       loadAutoStart(),
		systemProxy:     loadSystemProxy(),
		theme:           theme,
	}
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
	})
	// 退出时若系统代理由 MeowGo 开启，自动关闭，避免留下失效的代理设置。
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { a.closeSystemProxyOnQuit() })

	// 最后一个窗口关闭（隐藏）后不退出，保持在系统托盘里。
	mygo.App.OnWindowAllClosed(func() {})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
