package main

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
)

// batchTestConcurrency 批量测速同时进行的节点数。
// 每个 worker 只是给本机 meow 发一个 API 请求，时间几乎全花在等网络 I/O，
// Go 协程很轻、不占 CPU。上限对齐 meow 内核的 GLOBAL_DELAY_PROBE_CONCURRENCY=32，
// 再高也不会更快，只会让节点间抢带宽、延迟数值失真。
const batchTestConcurrency = 32

// currentProxyGroup 返回侧栏要展示的代理组：优先第一个有当前节点的 select 组
// （订阅里通常是顶层的「起飞」这类主组），没有则退回任意有当前节点的组。
func currentProxyGroup(groups []proxyGroup) (proxyGroup, bool) {
	for _, g := range groups {
		if g.Type == "select" && g.Now != "" {
			return g, true
		}
	}
	for _, g := range groups {
		if g.Now != "" {
			return g, true
		}
	}
	return proxyGroup{}, false
}

func (a *app) proxyPage(c *ui.Context) {
	t := c.Theme()
	ui.Scroll(c).Fill().Padding(12, 10, 20, 10).Gap(10).Children(func() {
		if len(a.groups) == 0 {
			ui.Text(c, tr("proxy.empty")).TextColor(t.TextMuted)
			return
		}
		for _, g := range a.groups {
			a.proxyGroupCard(c, g)
		}
	})
}

// nodeCardBackground 是节点卡片的常规底色：浅色用浅灰 t.Surface（分组容器是白底，
// 必须有色差才能区分）；深色用更深的 t.Background（分组容器是 t.Surface）。
func nodeCardBackground(t *ui.Theme) ui.Color {
	if t.Dark {
		return t.Background
	}
	return t.Surface
}

// proxyNode 画一个节点卡片：第一行节点名，第二行类型 + udp + 延迟/测试。
func (a *app) proxyNode(c *ui.Context, group proxyGroup, name string) {
	t := c.Theme()
	info := a.proxies[name] // 不在 map 里的节点用零值，仍显示名字
	selectable := group.Type == "select"
	selected := selectable && name == group.Now

	// 节点卡片放在白色分组容器内，去边框后不能再白底（会和容器融为一体），
	// 改用浅灰底 t.Surface 区分；深色下容器是 t.Surface，节点用更深的 t.Background。
	// hover 时整卡加深作为高亮，选中的浅蓝卡 hover 则加深蓝。
	bg := nodeCardBackground(t)
	fg := t.Text
	muted := t.TextMuted
	chipBg := t.SurfaceHover
	if selected {
		bg = t.Accent.Alpha(0.10)
		fg = t.Accent
		muted = t.Accent
		chipBg = t.Accent.Alpha(0.18)
	}

	cardBtn := ui.ButtonBase(c).Label(name).Width(180).Padding(6, 10).Radius(10).Cursor(ui.CursorPointer)
	if cardBtn.Hovered() {
		if selected {
			bg = t.Accent.Alpha(0.18)
			chipBg = t.Accent.Alpha(0.28)
		} else {
			bg = t.SurfaceHover
			chipBg = t.SurfacePressed // 卡片变灰后，udp 标签和延迟按钮的底要比卡片更深才看得见
		}
	}
	cardBtn.Background(bg)
	cardBtn.Children(func() {
		ui.Column(c).FillWidth().Gap(6).Children(func() {
			// 第一行：节点名 + 右上角下载速度。速度标签本身是按钮，点击可重新测该节点。
			ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Center).Children(func() {
				ui.Text(c, name).SingleLine().TextColor(fg).Grow(1)
				// 和右下角延迟按钮同一套交互：hover 浅灰底、小手光标；排队/测速中
				// 只允许消费点击（不冒泡到卡片选中节点），不重复入队。
				speedBtn := func(text string, color ui.Color, clickable bool) {
					b := ui.ButtonBase(c).Label(trf("proxy.speedRetest", name)).
						Padding(2, 6).Radius(4)
					if clickable {
						b.Cursor(ui.CursorPointer)
					}
					if clickable && b.Hovered() {
						b.Background(chipBg)
					} else {
						b.Background(ui.Color{})
					}
					if b.Children(func() {
						ui.Text(c, text).FontSize(13).TextColor(color).SingleLine()
					}).Clicked() && clickable {
						a.retestNodeDownloadSpeed(name)
					}
				}
				switch {
				case a.testingSpeeds[name]:
					speedBtn(tr("proxy.speedTesting"), muted, false)
				case a.queuedSpeeds[name]:
					speedBtn(tr("proxy.speedQueuedTag"), muted, false)
				case a.failedSpeeds[name]:
					speedBtn(tr("proxy.speedFailTag"), t.Danger, true)
				default:
					if bps, ok := a.nodeSpeeds[name]; ok {
						color := t.Warning
						if bps >= 1024*1024 {
							color = t.Success
						}
						speedBtn(formatSpeed(bps), color, true)
					}
				}
			})
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				if info.Type != "" {
					ui.Text(c, info.Type).FontSize(11).TextColor(muted)
				}
				if info.UDP {
					// 用和"测试"按钮相同的居中盒子：Row().Center() + 对称 padding。
					// 之前直接给 Text 加背景且垂直 padding=0，字形按基线排布在行盒里偏上，
					// 背景框贴着行盒画，看起来文字没在框里垂直居中。
					ui.Row(c).Center().Background(chipBg).Radius(4).Padding(2, 6).Children(func() {
						ui.Text(c, "udp").FontSize(11).TextColor(muted)
					})
				}
				ui.Box(c).Grow(1).Height(1)
				// 右下角小按钮：小手光标、hover 显示浅灰背景框、点击（重新）测速。
				// 没测过显示“测试”，测过显示延迟数字（绿色快 / 橙色慢），两者行为一致。
				delayBtn := func(text string, color ui.Color) {
					b := ui.ButtonBase(c).Label(text).Cursor(ui.CursorPointer).Padding(2, 6).Radius(4)
					if b.Hovered() {
						b.Background(chipBg)
					} else {
						b.Background(ui.Color{})
					}
					if b.Children(func() {
						ui.Text(c, text).FontSize(13).TextColor(color)
					}).Clicked() {
						a.testProxy(name)
					}
				}
				switch {
				case a.testingProxies[name]:
					// 用和 delayBtn 相同的 padding 占位，避免测速中卡片变矮（纯 Text 少了上下各 2px）。
					// 放在最前：重测时即使还有旧 delay 也先显示"测试中"。
					ui.ButtonBase(c).Label(tr("proxy.testing")).Padding(2, 6).Children(func() {
						ui.Text(c, tr("proxy.testing")).FontSize(13).TextColor(muted)
					})
				case info.Delay > 0:
					// 浅蓝底上保留绿(快)/橙(慢)语义色，比染成蓝/白更易读。
					delayColor := t.Success
					if info.Delay >= 500 {
						delayColor = t.Warning
					}
					delayBtn(fmt.Sprint(info.Delay), delayColor)
				case a.failedProxies[name]:
					// 测速失败（超时/不可达）显式标红，和"从未测过"区分开。
					delayBtn(tr("proxy.timeout"), t.Danger)
				default:
					delayBtn(tr("proxy.test"), t.Accent)
				}
			})
		})
	})
	if selectable && cardBtn.Clicked() {
		a.selectProxy(group.Name, name)
	}
}

func (a *app) selectProxy(group, proxy string) {
	// 旧代际的测速任务必须作废（否则它们会把节点还原成切换前的选择），
	// 但已排队/测速中的节点按新代际重新入队，界面上不会突然清空。
	a.requeuePendingSpeedTests(group, proxy)
	a.runAction(func(cl *meowClient) error {
		return selectProxySerialized(cl, group, proxy)
	}, trf("proxy.switched", proxy))
}

// selectProxySerialized 在 speedRouteMu 保护下切换节点。下载测速的临时路由
// 切换（apply/restore）也持有这把锁，串行后用户切换不会被测速的 apply 覆盖成
// "测速中的节点"。调用发生在 runAction 的后台 goroutine，等锁不阻塞 UI。
func selectProxySerialized(cl *meowClient, group, proxy string) error {
	speedRouteMu.Lock()
	defer speedRouteMu.Unlock()
	return cl.selectProxy(group, proxy)
}

// sortedProxyNames 返回一份排好序的节点名副本，不改动组内原始顺序。
// mode 0 按名称（默认）；mode 1 按延迟从小到大，未测速/失败的节点排在末尾并按名称排；
// mode 2 按下载速度从大到小，没测过速度的排在末尾并按名称排。
func sortedProxyNames(proxiesInGroup []string, infos map[string]proxyInfo, speeds map[string]float64, mode int) []string {
	names := append([]string(nil), proxiesInGroup...)
	if mode == 1 {
		sort.SliceStable(names, func(i, j int) bool {
			di, dj := infos[names[i]].Delay, infos[names[j]].Delay
			// 未测速/不可达（delay<=0）统一排到最后，彼此按名称。
			if di <= 0 || dj <= 0 {
				if di <= 0 && dj <= 0 {
					return names[i] < names[j]
				}
				return di > 0
			}
			if di == dj {
				return names[i] < names[j]
			}
			return di < dj
		})
		return names
	}
	if mode == 2 {
		sort.SliceStable(names, func(i, j int) bool {
			si, oki := speeds[names[i]]
			sj, okj := speeds[names[j]]
			// 没测过速度的统一排到最后，彼此按名称。
			if !oki || !okj {
				if !oki && !okj {
					return names[i] < names[j]
				}
				return oki
			}
			if si == sj {
				return names[i] < names[j]
			}
			return si > sj
		})
		return names
	}
	sort.Strings(names)
	return names
}

// collectProxyNames 收集所有可测速名字：各组成员去重，只排除 DIRECT/REJECT。
// 代理组也纳入测速（如顶层 select 组的成员多为子组名），因此不再按组名过滤。
// 排序保证结果稳定（测试可比、界面顺序一致）。
func collectProxyNames(groups []proxyGroup, proxies map[string]proxyInfo) []string {
	seen := make(map[string]bool)
	var names []string
	for _, g := range groups {
		for _, name := range g.Proxies {
			if name == "" || name == "DIRECT" || name == "REJECT" {
				continue
			}
			// /proxies 里不存在的名字（极少见）不测，避免必然失败的空请求。
			if _, ok := proxies[name]; !ok {
				continue
			}
			if !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
	}
	sort.Strings(names)
	return names
}

// runBatchDelayTest 用固定数量的 worker 测完所有节点。
// onDone 在每个 worker goroutine 中调用（调用方负责切回主线程），onFinish 在所有节点测完后调用一次。
// 并发上限由 worker 数量硬性控制，不会因节点多而压垮 meow / 测速目标站。
func runBatchDelayTest(client *meowClient, names []string, concurrency int, onDone func(name string, delay int, err error), onFinish func()) {
	if concurrency < 1 {
		concurrency = 1
	}
	if len(names) == 0 {
		if onFinish != nil {
			onFinish()
		}
		return
	}
	jobs := make(chan string)
	var wg sync.WaitGroup
	worker := func() {
		defer wg.Done()
		for name := range jobs {
			delay, err := client.testProxyDelay(name)
			if onDone != nil {
				onDone(name, delay, err)
			}
		}
	}
	wg.Add(concurrency)
	for i := 0; i < concurrency; i++ {
		go worker()
	}
	for _, n := range names {
		jobs <- n
	}
	close(jobs)
	wg.Wait()
	if onFinish != nil {
		onFinish()
	}
}

// smallIconButton 是分组卡片右上角的小图标按钮：hover 灰底，平时透明。
func smallIconButton(c *ui.Context, t *ui.Theme, label string, icon *ui.SVG, fn func()) {
	b := ui.ButtonBase(c).Label(label).Width(26).Height(26).Center().Radius(20).Cursor(ui.CursorPointer)
	if b.Hovered() {
		b.Background(t.SurfaceHover)
	} else {
		b.Background(ui.Color{})
	}
	if b.Children(func() {
		ui.Icon(c, icon).FontSize(12).TextColor(t.TextMuted)
	}).Clicked() {
		fn()
	}
}

// smallDangerIconButton 是轻量危险图标按钮：平时透明底 + 灰色图标，
// hover 红底 + 白图标（和标题栏关闭按钮同一套配色）。用于删除/断开等操作。
func smallDangerIconButton(c *ui.Context, t *ui.Theme, label string, icon *ui.SVG, fn func()) {
	b := ui.ButtonBase(c).Label(label).Width(24).Height(24).Center().Radius(999).Cursor(ui.CursorPointer)
	hovered := b.Hovered()
	if hovered {
		b.Background(t.Danger)
	} else {
		b.Background(ui.Color{})
	}
	fg := t.TextMuted
	if hovered {
		fg = ui.RGB(255, 255, 255)
	}
	if b.Children(func() {
		ui.Icon(c, icon).FontSize(11).TextColor(fg)
	}).Clicked() {
		fn()
	}
}

// proxyGroupCard 是代理分组卡片：标题右侧显示节点数、搜索、本组测速、展开/合并。
func (a *app) proxyGroupCard(c *ui.Context, group proxyGroup) {
	t := c.Theme()
	// 测试或非常规启动时 app 可能未走 main 里的初始化，这里兜底建表。
	if a.groupSearch == nil {
		a.groupSearch = make(map[string]string)
	}
	if a.groupSearchOpen == nil {
		a.groupSearchOpen = make(map[string]bool)
	}
	if a.groupCollapsed == nil {
		a.groupCollapsed = make(map[string]bool)
	}
	collapsed := a.groupCollapsed[group.Name]
	ui.Column(c).Gap(0).Padding(5, 5, 10, 10).Background(cardBackground(t)).Radius(t.Radius + 4).Children(func() {
		// 整行可点击折叠/展开，鼠标显示小手；行内按钮会自己消费点击，不会冒泡到这里。
		header := ui.Row(c).AlignItems(ui.Center).Cursor(ui.CursorPointer)
		if header.Clicked() {
			a.groupCollapsed[group.Name] = !collapsed
		}
		header.Children(func() {
			ui.Text(c, group.Name).TextColor(t.Accent).Grow(1)
			ui.Text(c, trf("proxy.group.count", len(group.Proxies))).TextColor(t.TextMuted).FontSize(11)
			ui.Box(c).Width(10)
			// 搜索按钮就在原位变成输入框，不额外占用一行。
			if a.groupSearchOpen[group.Name] {
				keyword := a.groupSearch[group.Name]
				ui.Row(c).Width(170).Height(26).AlignItems(ui.Center).Gap(4).
					Background(t.SurfaceHover).Radius(999).Padding(0, 0, 0, 8).Children(func() {
					// 去掉输入框自身边框和蓝色聚焦环，只保留胶囊底色的提示；高度压到和普通按钮一致。
					if ui.TextInput(c, &keyword).Placeholder(tr("proxy.group.searchHint")).FontSize(12).
						Background(ui.Color{}).BorderWidth(0, 0, 0, 0).Padding(0, 4).
						FocusRingColor(ui.Color{}).Height(30).Grow(1).Changed() {
						a.groupSearch[group.Name] = keyword
					}
					smallIconButton(c, t, tr("proxy.group.search"), iconSearch, func() {
						a.groupSearchOpen[group.Name] = false
						a.groupSearch[group.Name] = ""
					})
				})
			} else {
				smallIconButton(c, t, tr("proxy.group.search"), iconSearch, func() {
					a.groupSearchOpen[group.Name] = true
				})
			}
			ui.Box(c).Width(4)
			smallIconButton(c, t, tr("proxy.group.test"), iconRefresh, func() {
				a.testGroupProxies(group)
			})
			ui.Box(c).Width(4)
			smallIconButton(c, t, tr("proxy.group.speedTest"), iconDownload, func() {
				a.testGroupDownloadSpeed(group)
			})
			ui.Box(c).Width(4)
			collapseIcon, collapseLabel := iconChevronUp, tr("proxy.group.collapse")
			if collapsed {
				collapseIcon, collapseLabel = iconChevronDn, tr("proxy.group.expand")
			}
			smallIconButton(c, t, collapseLabel, collapseIcon, func() {
				a.groupCollapsed[group.Name] = !collapsed
			})
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Badge(c, group.Type)
			if group.Now != "" {
				ui.Text(c, trf("proxy.current", group.Now)).TextColor(t.TextMuted).FontSize(12)
			}
		})
		if collapsed {
			return
		}
		names := sortedProxyNames(group.Proxies, a.proxies, a.nodeSpeeds, a.proxySort)
		// 标题栏“超时”开关关掉时隐藏延迟测速失败的节点；默认显示。
		// 只影响展示，测速/切节点按钮仍可用。
		if a.hideTimeout {
			visible := make([]string, 0, len(names))
			for _, name := range names {
				if a.failedProxies[name] {
					continue
				}
				visible = append(visible, name)
			}
			names = visible
		}
		if q := strings.TrimSpace(a.groupSearch[group.Name]); q != "" {
			q = strings.ToLower(q)
			filtered := make([]string, 0, len(names))
			for _, name := range names {
				if strings.Contains(strings.ToLower(name), q) {
					filtered = append(filtered, name)
				}
			}
			names = filtered
		}
		if len(names) == 0 {
			ui.Text(c, tr("proxy.group.noMatch")).TextColor(t.TextMuted).FontSize(12)
			return
		}
		// 每项固定宽度，Wrap 自动排成整齐的几列。
		ui.Row(c).Wrap().Gap(10).Padding(10, 0, 0, 0).Children(func() {
			for _, name := range names {
				a.proxyNode(c, group, name)
			}
		})
	})
}

// testAllProxies 标题栏按钮触发：批量测速所有节点。
func (a *app) testAllProxies() {
	a.testProxyNames(collectProxyNames(a.groups, a.proxies))
}

// testGroupProxies 分组卡片按钮触发：测该组成员；子组交由 meow 级联测其成员。
func (a *app) testGroupProxies(group proxyGroup) {
	a.testProxyNames(collectProxyNames([]proxyGroup{group}, a.proxies))
}

// testProxyNames 批量测速给定节点，限制并发并在状态栏显示进度。
// 代际 batchRun 用于丢弃切配置后仍在途的旧结果。
func (a *app) testProxyNames(names []string) {
	if a.batchTesting {
		return // 上一轮还没跑完，忽略重复点击
	}
	// 批量测速的目的是比较快慢，自动切到"按延迟"模式：
	// 之前默认按名称，测速虽把延迟数字写回并刷新了卡片，但顺序仍按名称排，
	// 看起来像"排序没执行"。切换后每个结果回来都会实时重排（见 onDone 的 updateUI）。
	a.proxySort = 1
	if len(names) == 0 {
		a.setStatus("proxy.batchEmpty")
		return
	}
	if a.testingProxies == nil {
		a.testingProxies = make(map[string]bool)
	}
	if a.failedProxies == nil {
		a.failedProxies = make(map[string]bool)
	}
	if a.measuredDelay == nil {
		a.measuredDelay = make(map[string]int)
	}

	a.batchRun++
	gen := a.batchRun
	a.batchTesting = true
	a.batchTotal, a.batchDone = len(names), 0
	for _, name := range names {
		a.testingProxies[name] = true
		delete(a.failedProxies, name) // 新一轮测速，先清掉旧的失败标记
	}
	a.setStatus("proxy.batchStart", a.batchTotal)

	client := a.client
	go runBatchDelayTest(client, names, batchTestConcurrency,
		func(name string, delay int, err error) {
			updateUI(func() {
				if gen != a.batchRun {
					return // 期间切了配置，旧结果不再写入
				}
				delete(a.testingProxies, name)
				if err != nil || delay <= 0 {
					a.failedProxies[name] = true
					delete(a.measuredDelay, name)
				} else {
					delete(a.failedProxies, name)
					a.measuredDelay[name] = delay
					if info, ok := a.proxies[name]; ok {
						info.Delay = delay
						a.proxies[name] = info
					}
				}
				a.batchDone++
				a.setStatus("proxy.batchProgress", a.batchDone, a.batchTotal)
			})
		},
		func() {
			updateUI(func() {
				if gen != a.batchRun {
					return
				}
				a.batchTesting = false
				a.setStatus("proxy.batchDone", a.batchDone, a.batchTotal)
			})
		})
}

// testProxy 在后台测速，完成后把延迟写回对应节点并刷新状态栏。
// 每个节点独立占用一个 testingProxies 标记，互不覆盖，支持多个节点同时测速。
func (a *app) testProxy(name string) {
	if a.testingProxies[name] {
		return // 该节点已在测速中，忽略重复点击
	}
	if a.testingProxies == nil {
		a.testingProxies = make(map[string]bool)
	}
	if a.failedProxies == nil {
		a.failedProxies = make(map[string]bool)
	}
	if a.measuredDelay == nil {
		a.measuredDelay = make(map[string]int)
	}
	a.testingProxies[name] = true
	delete(a.failedProxies, name) // 开始重测，先清掉旧的失败标记
	c := a.client
	go func() {
		delay, err := c.testProxyDelay(name)
		updateUI(func() {
			delete(a.testingProxies, name) // 只清除自己，不影响其它正在测速的节点
			if err != nil || delay <= 0 {
				// 超时/不可达：meow 返回 504/503 或 delay=0，显式标记让卡片显示"超时"，
				// 而不是静默变回"测试"让人误以为没测过。同时清掉旧缓存，避免被回填。
				a.failedProxies[name] = true
				delete(a.measuredDelay, name)
				reason := name
				if err != nil {
					reason = err.Error()
				}
				a.setStatus("proxy.testFail", reason)
				return
			}
			delete(a.failedProxies, name)
			a.measuredDelay[name] = delay // 写入缓存，切换节点后 meow 清零 delay 时用它回填
			if info, ok := a.proxies[name]; ok {
				info.Delay = delay
				a.proxies[name] = info
			}
			a.setStatus("proxy.tested", name, delay)
		})
	}()
}
