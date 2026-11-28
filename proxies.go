package main

import (
	"fmt"
	"sort"
	"sync"

	"github.com/egoist/mygo/ui"
)

// batchTestConcurrency 批量测速同时进行的节点数。节点逐个请求 meow，
// 并发太高会打爆 meow 和测速目标站，太低则 80+ 节点要等很久，5 是折中值。
const batchTestConcurrency = 5

func (a *app) proxyPage(c *ui.Context) {
	t := c.Theme()
	ui.Scroll(c).Fill().Padding(0, 12, 20, 12).Gap(14).Children(func() {
		if len(a.groups) == 0 {
			ui.Text(c, tr("proxy.empty")).TextColor(t.TextMuted)
			return
		}
		for _, g := range a.groups {
			group := g
			card(c, group.Name, func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Badge(c, group.Type)
					if group.Now != "" {
						ui.Text(c, trf("proxy.current", group.Now)).TextColor(t.TextMuted).FontSize(12)
					}
				})
				// 每项固定宽度，Wrap 自动排成整齐的几列。
				// 按标题栏选择的顺序展示：默认按名称，可切换按延迟（未测速的排末尾）。
				names := sortedProxyNames(group.Proxies, a.proxies, a.proxySort)
				ui.Row(c).Wrap().Gap(8).Padding(10, 0, 0, 0).Children(func() {
					for _, name := range names {
						a.proxyNode(c, group, name)
					}
				})
			})
		}
	})
}

// proxyNode 画一个节点卡片：第一行节点名，第二行类型 + udp + 延迟/测试。
func (a *app) proxyNode(c *ui.Context, group proxyGroup, name string) {
	t := c.Theme()
	info := a.proxies[name] // 不在 map 里的节点用零值，仍显示名字
	selectable := group.Type == "select"
	selected := selectable && name == group.Now

	bg := t.Surface
	fg := t.Text
	muted := t.TextMuted
	// udp 标签底色 / 测试按钮 hover 底色：蓝底卡片上用半透明黑（白字对比更清晰、框更明显），
	// 浅灰卡片上用主题浅灰。
	chipBg := t.SurfaceHover
	if selected {
		bg = t.Accent
		fg = t.AccentText
		muted = t.AccentText
		chipBg = ui.RGBA(0, 0, 0, 0.20)
	}

	cardBtn := ui.ButtonBase(c).Label(name).Width(180).Padding(6, 10).Radius(10).Background(bg).Cursor(ui.CursorPointer)
	// 未选中项用描边区分边界，选中项已是蓝底无需边框。
	if !selected {
		cardBtn = cardBtn.Border(1, t.Border)
	}
	cardBtn.Children(func() {
		ui.Column(c).FillWidth().Gap(6).Children(func() {
			ui.Text(c, name).SingleLine().TextColor(fg)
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
					delayColor := t.Success
					if info.Delay >= 500 {
						delayColor = t.Warning
					}
					if selected {
						delayColor = t.AccentText // 蓝底上用白字保证可读
					}
					delayBtn(fmt.Sprint(info.Delay), delayColor)
				case a.failedProxies[name]:
					// 测速失败（超时/不可达）显式标红，和"从未测过"区分开。
					timeoutColor := t.Danger
					if selected {
						timeoutColor = t.AccentText
					}
					delayBtn(tr("proxy.timeout"), timeoutColor)
				default:
					testColor := t.Accent
					if selected {
						testColor = t.AccentText
					}
					delayBtn(tr("proxy.test"), testColor)
				}
			})
		})
	})
	if selectable && cardBtn.Clicked() {
		a.selectProxy(group.Name, name)
	}
}

func (a *app) selectProxy(group, proxy string) {
	a.runAction(func(cl *meowClient) error {
		return cl.selectProxy(group, proxy)
	}, trf("proxy.switched", group, proxy))
}

// sortedProxyNames 返回一份排好序的节点名副本，不改动组内原始顺序。
// mode 0 按名称（默认）；mode 1 按延迟从小到大，未测速/失败的节点排在末尾并按名称排。
func sortedProxyNames(proxiesInGroup []string, infos map[string]proxyInfo, mode int) []string {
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

// testAllProxies 标题栏按钮触发：批量测速所有节点，限制并发并在状态栏显示进度。
// 代际 batchRun 用于丢弃切配置后仍在途的旧结果。
func (a *app) testAllProxies() {
	if a.batchTesting {
		return // 上一轮还没跑完，忽略重复点击
	}
	// 批量测速的目的是比较快慢，自动切到"按延迟"模式：
	// 之前默认按名称，测速虽把延迟数字写回并刷新了卡片，但顺序仍按名称排，
	// 看起来像"排序没执行"。切换后每个结果回来都会实时重排（见 onDone 的 updateUI）。
	a.proxySort = 1
	names := collectProxyNames(a.groups, a.proxies)
	if len(names) == 0 {
		a.status = tr("proxy.batchEmpty")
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
	a.status = trf("proxy.batchStart", a.batchTotal)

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
				a.status = trf("proxy.batchProgress", a.batchDone, a.batchTotal)
			})
		},
		func() {
			updateUI(func() {
				if gen != a.batchRun {
					return
				}
				a.batchTesting = false
				a.status = trf("proxy.batchDone", a.batchDone, a.batchTotal)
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
				a.status = trf("proxy.testFail", reason)
				return
			}
			delete(a.failedProxies, name)
			a.measuredDelay[name] = delay // 写入缓存，切换节点后 meow 清零 delay 时用它回填
			if info, ok := a.proxies[name]; ok {
				info.Delay = delay
				a.proxies[name] = info
			}
			a.status = trf("proxy.tested", name, delay)
		})
	}()
}
