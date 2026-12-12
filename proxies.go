package main

import (
	"fmt"
	"sort"
	"sync"

	s "github.com/egoist/mygo/style"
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

func (a *app) proxyPage() {
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12, 10, 20, 10), s.Gap(10)).Children(func() {
		ui.Dynamic(func() {
			a.revs.ui.Get()
			if len(a.groups) == 0 {
				ui.Text(tr("proxy.empty")).Style(s.TextColor(s.Palette.TextMuted))
				return
			}
			for _, g := range a.groups {
				a.proxyGroupCard(g)
			}
		})
	})
}

// nodeCardBackground 是订阅档案卡的常规底色：浅色 #f7f9fd（蓝白，与代理组容器同款）；
// 深色走 Palette.Background。
// 用主题令牌而不是捕获的 ui.Theme，切换深浅色时无需重建卡片即可变色。
func nodeCardBackground() s.Color { return themeNodeBackground }

// proxyGroupBackground 是代理组分组容器的底色：浅色 #f7f9fd（蓝白，跟外壳同冷蓝家族，
// 比外壳亮一档、比纯白节点卡暗一档，两头都拉开）。深色沿用 Surface，与全站卡片一致。
func proxyGroupBackground() s.Color { return themeProxyGroupBg }

const (
	// 节点卡片固定宽度：窗口变化时卡片宽度恒定，只改变每行能放几个，右侧留白。
	// 这样拖动窗口时卡片文字不重排，彻底不闪。
	proxyCardFixedWidth = float32(180)
	// 节点列表的行/列间距。GridView 单元格自带 Padding(6)，会和 Gap 叠加
	// 放大视觉间隙，所以这里减小 Gap，并在 cell 里清掉默认 padding。
	proxyCardGap = float32(6)
)

// proxyCardColors 返回节点卡片的配色：常态纯白底、选中 #dae8f5 底，
// hover 用淡灰/深蓝反馈。边框另由 proxyCardBorderColor 提供（常态灰、选中蓝）。
func proxyCardColors(selected bool) (bg, fg, muted, chipBg, chipHoverBg, cardHoverBg s.Color) {
	bg = themeProxyNodeBg
	fg = s.Palette.Text
	muted = s.Palette.TextMuted
	chipBg = s.Palette.SurfaceHover
	// 延迟/速度小按钮的 hover 反馈要比卡片底色明显：若沿用 SurfaceHover
	// 与浅底只差十几级灰，鼠标放上去几乎看不出按钮边界（选中卡用更深的蓝）。
	chipHoverBg = s.Palette.Accent.Alpha(0.16)
	// 整卡 hover 用专用淡灰令牌，不用 Palette.SurfaceHover（#e9e9ec 太重）。
	cardHoverBg = themeProxyNodeHoverBg
	if selected {
		bg = themeProxyNodeSelectedBg
		fg = s.Palette.Accent
		muted = s.Palette.Accent
		chipBg = s.Palette.Accent.Alpha(0.18)
		chipHoverBg = s.Palette.Accent.Alpha(0.26)
		cardHoverBg = s.Palette.Accent.Alpha(0.18)
	}
	return
}

// proxyCardBorderColor 返回节点卡边框色：常态 #d5d6d8、选中 #0067c0；深色透明（不画边框）。
func proxyCardBorderColor(selected bool) s.Color {
	if selected {
		return themeProxyNodeSelBorder
	}
	return themeProxyNodeBorder
}

// proxyCardBorderDecor 用 Draw 画 1 物理像素圆角边框，代替 s.BorderWidth(1)。
// MyGo 的 BorderWidth 按 DIP 绘制，缩放 >1 时会被 round 放大成 2 物理像素，
// 边框明显偏粗；这里和侧栏卡一样用 1/scale 换成 DIP，任何缩放下都是 1 物理像素。
func proxyCardBorderDecor(card ui.Element, selected bool) {
	card.Draw(func(p *ui.Painter, r ui.Rect) {
		scale := p.Scale()
		if scale <= 0 {
			return
		}
		w := float32(proxyCardBorderPixels) / scale
		p.Border(r, proxyCardBorderColor(selected), w, 10)
	})
}

const proxyCardBorderPixels = 1

// speedTagText 返回下载速度标签文字。空串表示还没测过，此时按钮 padding 收零，
// 不占宽度；结构仍是固定的一个按钮，状态变化只重绘文字不动元素树。
func speedTagText(v nodeViewState) string {
	switch {
	case v.testingSpeed:
		return tr("proxy.speedTesting")
	case v.queuedSpeed:
		return tr("proxy.speedQueuedTag")
	case v.failedSpeed:
		return tr("proxy.speedFailTag")
	case v.hasSpeed:
		return formatSpeed(v.speed)
	}
	return ""
}

// speedTagColor 返回下载速度标签颜色。
func speedTagColor(v nodeViewState, muted s.Color) s.Color {
	switch {
	case v.failedSpeed:
		return s.Palette.Danger
	case v.hasSpeed:
		if v.speed >= 1024*1024 {
			return s.Palette.Success
		}
		return s.Palette.Warning
	}
	return muted
}

// delayTagText 返回延迟标签文字。
func delayTagText(v nodeViewState) string {
	switch {
	case v.testingDelay:
		return tr("proxy.testing")
	case v.failedDelay:
		return tr("proxy.timeout")
	case v.delay > 0:
		return fmt.Sprint(v.delay)
	}
	return tr("proxy.test")
}

// delayTagColor 返回延迟标签颜色。
func delayTagColor(v nodeViewState) s.Color {
	switch {
	case v.failedDelay:
		return s.Palette.Danger
	case v.delay > 0:
		if v.delay >= 500 {
			return s.Palette.Warning
		}
		return s.Palette.Success
	}
	return s.Palette.Accent
}

// proxyCardContent 画节点卡片的内部内容：
// 第一行 = 节点名（左）+ 延迟 + 下载速度（右上角并排）；
// 第二行 = 类型 + udp。测速结果都集中到右上角，方便以后切「一行精简」时
// 直接隐藏第二行即可。Wrap 卡片和 GridView 单元格共用。
//
// 测速结果通过节点信号驱动：两个小标签都是固定结构，文字/颜色/padding 用
// 函数式属性跟随信号，卡片本身不重建。OnClick 里读信号判断能否重复入队。
func (a *app) proxyCardContent(group proxyGroup, name string, selected bool, fg, muted, chipBg, chipHoverBg s.Color) {
	info := a.proxies[name] // 类型/udp 是静态配置，切配置时整页重建即可
	state := a.nodeState(name)
	compact := a.nodeCardCompact == 1
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		// 第一行：节点名 + 右上角 [延迟][下载速度]，两个都是可点击重测的按钮。
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Text(name).Style(s.SingleLine(true), s.TextColor(fg), s.Grow(1))

			// 延迟按钮：小手光标、hover 显示浅灰背景框、点击（重新）测延迟。
			// 结构固定，padding 恒定，测速中也不会让卡片变高。
			delayBtn := ui.ButtonBase().Label(func() string { return delayTagText(state.Get()) }).Style(
				s.Cursor(s.CursorPointer), s.Padding(2, 4), s.Radius(4),
				s.Background(s.Color{}), s.Hover(s.Background(chipHoverBg)))
			delayBtn.Children(func() {
				ui.Text(func() string { return delayTagText(state.Get()) }).Style(
					s.FontSize(13), s.TextColor(func() s.Color { return delayTagColor(state.Get()) }),
					s.SingleLine(true))
			}).OnClick(func() { a.testProxy(name) })

			// 下载速度按钮：点击可重新测该节点速度；未测过时 padding 收零不占宽度。
			speedBtn := ui.ButtonBase().Label(trf("proxy.speedRetest", name)).Style(
				s.Radius(4), s.Background(s.Color{}), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(chipHoverBg)),
				s.PaddingX(func() float32 {
					if speedTagText(state.Get()) == "" {
						return 0
					}
					return 6
				}),
				s.PaddingY(func() float32 {
					if speedTagText(state.Get()) == "" {
						return 0
					}
					return 2
				}),
			)
			speedBtn.Children(func() {
				ui.Text(func() string { return speedTagText(state.Get()) }).Style(
					s.FontSize(13), s.TextColor(func() s.Color { return speedTagColor(state.Get(), muted) }),
					s.SingleLine(true))
			}).OnClick(func() {
				// 排队/测速中只允许消费点击，不冒泡到卡片选中节点，也不重复入队。
				v := state.Get()
				if v.testingSpeed || v.queuedSpeed {
					return
				}
				a.retestNodeDownloadSpeed(name)
			})
		})
		// 第二行：类型 + udp。精简模式隐藏这一行，只保留右上角测速标签。
		ui.Show(func() bool { return !compact }, func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
				if info.Type != "" {
					ui.Text(info.Type).Style(s.FontSize(11), s.TextColor(muted))
				}
				if info.UDP {
					// 用和"测试"按钮相同的居中盒子：Row().Center() + 对称 padding。
					// 之前直接给 Text 加背景且垂直 padding=0，字形按基线排布在行盒里偏上，
					// 背景框贴着行盒画，看起来文字没在框里垂直居中。
					ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Background(chipBg), s.Radius(4), s.Padding(2, 6)).Children(func() {
						ui.Text("udp").Style(s.FontSize(11), s.TextColor(muted))
					})
				}
			})
		})
	})
}

// proxyNode 画一张固定宽度的节点卡（Wrap Row 用）。GridView 单元格用 proxyCardContent 直接画。
func (a *app) proxyNode(group proxyGroup, name string) {
	selectable := group.Type == "select"
	selected := selectable && name == group.Now
	bg, _, _, _, _, cardHoverBg := proxyCardColors(selected)
	cardBtn := ui.ButtonBase().Label(name).Style(s.Width(proxyCardFixedWidth), s.Padding(6, 10), s.Radius(10), s.Cursor(s.CursorPointer),
		s.Background(bg), s.Hover(s.Background(cardHoverBg)))
	proxyCardBorderDecor(cardBtn, selected)
	fg, muted, chipBg, chipHoverBg := proxyCardFg(selected)
	cardBtn.Children(func() {
		a.proxyCardContent(group, name, selected, fg, muted, chipBg, chipHoverBg)
	})
	if selectable {
		cardBtn.OnClick(func() { a.selectProxy(group.Name, name) })
	}
}

// proxyCardFg 返回卡片内部文字/小按钮的配色（proxyCardColors 的后四项）。
func proxyCardFg(selected bool) (fg, muted, chipBg, chipHoverBg s.Color) {
	_, fg, muted, chipBg, chipHoverBg, _ = proxyCardColors(selected)
	return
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

// smallIconButton 是分组卡片右上角的小图标按钮：浅色 #fcfcfc 圆底，hover 淡灰 #f5f7f9；深色平时透明。
func smallIconButton(_ *ui.Theme, label string, icon *ui.SVG, fn func()) {
	b := ui.ButtonBase().Label(label).Style(s.Width(26), s.Height(26), s.Align(s.Center), s.Justify(s.Center), s.Radius(20),
		s.Cursor(s.CursorPointer), s.Background(themeGhostButtonBg), s.Hover(s.Background(themeGhostButtonHoverBg)))
	b.Children(func() {
		ui.Icon(icon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	}).OnClick(fn)
}

// smallDangerIconButton 是轻量危险图标按钮：浅色 #fcfcfc 圆底 + 灰色图标（深色平时透明），
// hover 红底 + 白图标（和标题栏关闭按钮同一套配色）。用于删除/断开等操作。
func smallDangerIconButton(_ *ui.Theme, label string, icon *ui.SVG, fn func()) {
	b := ui.ButtonBase().Label(label).Style(s.Width(24), s.Height(24), s.Align(s.Center), s.Justify(s.Center), s.Radius(999),
		s.Cursor(s.CursorPointer), s.Background(themeGhostButtonBg), s.Hover(s.Background(s.Palette.Danger)))
	b.Children(func() {
		ui.Icon(icon).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted),
			s.Hover(s.TextColor(s.RGB(255, 255, 255))))
	}).OnClick(fn)
}

// proxyGroupCard 是代理分组卡片：标题右侧显示节点数、搜索、本组测速、展开/合并。
func (a *app) proxyGroupCard(group proxyGroup) {
	c := ui.Current()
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
	ui.Column().Style(s.Gap(0), s.Padding(5, 5, 10, 10), s.Background(proxyGroupBackground()), s.Radius(t.Radius+4),
		s.BorderWidth(1), s.BorderColor(cardBorder())).Children(func() {
		ui.Dynamic(func() {
			a.revs.ui.Get()
			a.proxyGroupCardContent(group, t)
		})
	})
}

// proxyGroupCardContent 画分组卡片内容，随测速/排序/折叠/搜索状态重建。
func (a *app) proxyGroupCardContent(group proxyGroup, t *ui.Theme) {
	collapsed := a.groupCollapsed[group.Name]
	// 整行可点击折叠/展开，鼠标显示小手；行内按钮会自己消费点击，不会冒泡到这里。
	header := ui.Row().Style(s.Align(s.Center), s.Cursor(s.CursorPointer))
	toggleCollapse := func() {
		a.groupCollapsed[group.Name] = !collapsed
		a.bumpUI()
	}
	header.OnClick(toggleCollapse)
	header.Children(func() {
		ui.Text(group.Name).Style(s.TextColor(s.Palette.Accent))
		// 分组类型 + 当前选中节点从原来的第二行挪到表头，紧跟组名。
		// 这样折叠后只剩表头一行，不再额外占一行信息。
		ui.Box().Style(s.Width(8))
		ui.Badge(group.Type)
		if group.Now != "" {
			ui.Box().Style(s.Width(8))
			ui.Text(trf("proxy.current", group.Now)).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(12), s.SingleLine(true))
		}
		// 撑开剩余空间，把节点数和工具按钮推到最右。
		ui.Box().Style(s.Grow(1), s.Height(1))
		ui.Text(trf("proxy.group.count", len(group.Proxies))).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(11))
		ui.Box().Style(s.Width(10))
		// 搜索按钮就在原位变成输入框，不额外占用一行。
		if a.groupSearchOpen[group.Name] {
			keySig := a.groupSearchSignal(group.Name)
			ui.Row().Style(s.Width(170), s.Height(26), s.Align(s.Center), s.Gap(4), s.Background(themeSearchBarBg),
				s.Radius(999), s.Padding(0, 0, 0, 8)).Children(func() {
				ui.TextInput(keySig).Placeholder(tr("proxy.group.searchHint")).Label(tr("proxy.group.searchHint")).
					Style(s.FontSize(12), s.Background(s.Transparent),
						s.Padding(0, 4), s.Height(30), s.Grow(1), s.BorderWidth(0, 0, 0, 0)).FocusRingColor(s.Color{}).
					OnChange(func() {
						a.groupSearch[group.Name] = keySig.Peek()
						// 只过滤这一组的节点列表；输入框不重建，焦点保住。
						a.refreshGroupItems(group)
					})
				smallIconButton(t, tr("proxy.group.search"), iconSearch, func() {
					a.groupSearchOpen[group.Name] = false
					a.groupSearch[group.Name] = ""
					a.bumpUI()
				})
			})
		} else {
			smallIconButton(t, tr("proxy.group.search"), iconSearch, func() {
				a.groupSearchOpen[group.Name] = true
				a.bumpUI()
			})
		}
		ui.Box().Style(s.Width(4))
		smallIconButton(t, tr("proxy.group.test"), iconRefresh, func() { a.testGroupProxies(group) })
		ui.Box().Style(s.Width(4))
		smallIconButton(t, tr("proxy.group.speedTest"), iconDownload, func() { a.testGroupDownloadSpeed(group) })
		ui.Box().Style(s.Width(4))
		collapseIcon, collapseLabel := iconChevronUp, tr("proxy.group.collapse")
		if collapsed {
			collapseIcon, collapseLabel = iconChevronDn, tr("proxy.group.expand")
		}
		smallIconButton(t, collapseLabel, collapseIcon, toggleCollapse)
	})
	if collapsed {
		return
	}
	// 节点列表是信号数据源：排序、搜索、隐藏超时、测速结果只改这个列表，
	// GridView 按 key 差量移动单元格，单元格里的卡片闭包不会被销毁重建。
	items := a.groupItems(group)
	// GridView 实验版：单元格等分铺满，列数按 CellSize 最小宽度和容器宽度算。
	// 高度必须按「实际列数」算，不能写死估计列数——否则列数变化时行数估多，
	// 分组卡片底部会多出一大片留白。用 grid.Size().Width 响应式重算。
	// 详细模式两行（节点名+测速 / 类型+udp），精简模式只一行（节点名+测速）。
	gridCellH := float32(58)
	if a.nodeCardCompact == 1 {
		gridCellH = 40
	}
	const gridTopPad = float32(10) // GridView 顶部留白，需计入元素高度
	grid := ui.GridView(items, func(name string) string { return name }, func(name string, row ui.ListRow) {
		// GridView 单元格自带 Padding(6) + Radius(6) + 居中，会和 Gap 叠加把卡片间隙
		// 撑大（实测 6+6+10=22 DIP）。清掉默认 padding 并让卡片铺满单元格，
		// 间隙就只剩 GridView 的 Gap。
		row.Element().Style(s.Padding(0))
		selectable := group.Type == "select"
		selected := selectable && name == group.Now
		bg, fg, muted, chipBg, chipHoverBg, cardHoverBg := proxyCardColors(selected)
		card := ui.ButtonBase().Label(name).Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(6, 8), s.Radius(10), s.Cursor(s.CursorPointer),
			s.Background(bg), s.Hover(s.Background(cardHoverBg)))
		proxyCardBorderDecor(card, selected)
		card.Children(func() {
			a.proxyCardContent(group, name, selected, fg, muted, chipBg, chipHoverBg)
		})
		if selectable {
			card.OnClick(func() { a.selectProxy(group.Name, name) })
		}
	}).CellSize(proxyCardFixedWidth, gridCellH)
	size := grid.Size()
	grid.Style(s.Width(s.Fill), s.Gap(proxyCardGap), s.Padding(gridTopPad, 0, 0, 0), s.Height(func() float32 {
		// GridView 的列数和 v.sized 一致：cols = floor((w+gap)/(minW+gap))。
		// 宽度首帧为 0 时按 1 列兜底，布局后会自动重算。
		w := size.Get().Width
		cols := 1
		if w > 0 {
			if c := int((w + proxyCardGap) / (proxyCardFixedWidth + proxyCardGap)); c > 1 {
				cols = c
			}
		}
		count := len(items.Get())
		rows := (count + cols - 1) / cols
		if rows < 1 {
			rows = 1
		}
		// 行高 = 单元格高 + Gap，再补上顶部 Padding(10)：MyGo 的 v.h 会把
		// 上下 padding 减掉，高度不含这 10 会导致最后一行被裁、冒出滚动条。
		return float32(rows)*(gridCellH+proxyCardGap) - proxyCardGap + gridTopPad
	}))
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
		a.syncNodeState(name)
	}
	a.setStatus("proxy.batchStart", a.batchTotal)
	// 自动切到按延迟排序：只更新各组的列表信号，GridView 按 key 移动卡片。
	a.refreshAllGroupItems()

	client := a.client
	go runBatchDelayTest(client, names, batchTestConcurrency,
		func(name string, delay int, err error) {
			updateUI(func() { a.applyDelayResult(name, delay, err, gen) })
		},
		func() {
			updateUI(func() {
				if gen != a.batchRun {
					return
				}
				a.batchTesting = false
				a.setStatus("proxy.batchDone", a.batchDone, a.batchTotal)
				a.bumpUI()
			})
		})
}

// applyDelayResult 把一次延迟测速结果写回本地状态并刷新代理页。
// 调用方必须保证在 UI 线程执行；gen 与当前批次不符时丢弃旧配置的结果。
func (a *app) applyDelayResult(name string, delay int, err error, gen uint64) {
	if gen != a.batchRun {
		return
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
	// 只唤醒目标节点卡片；按延迟排序时列表顺序可能变，更新列表信号让
	// GridView 按 key 差量移动，其他节点的卡片不受影响。
	a.syncNodeState(name)
	a.refreshAllGroupItems()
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
	a.syncNodeState(name)         // 卡片先切成“测试中”
	c := a.client
	go func() {
		delay, err := c.testProxyDelay(name)
		updateUI(func() {
			// 成功/失败都要写回该节点的信号，不能让旧“测试”文字留在屏幕上。
			defer func() {
				a.syncNodeState(name)
				a.refreshAllGroupItems()
			}()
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
