package main

import (
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// isYAMLPath 判断是否是可导入的 YAML 文件（.yaml / .yml，大小写不敏感）。
func isYAMLPath(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".yaml" || ext == ".yml"
}

func (a *app) subscriptionPage() {
	// 整页接受拖放：从 Explorer/Finder 拖入 YAML 即导入为本地档案。
	// dragOver 信号驱动函数式边框，拖入时高亮提示可放置。
	dragOver := ui.NewSignal(false)
	page := ui.ScrollView().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Padding(12, 10, 20, 10), s.Gap(10),
		s.BorderWidth(func() float32 {
			if dragOver.Get() {
				return 2
			}
			return 0
		}),
		s.BorderColor(func() s.Color {
			if dragOver.Get() {
				return s.Palette.Accent
			}
			return s.Color{}
		}),
	)
	page.OnFileDragOver(func(over bool) { dragOver.Set(over) })
	page.OnFileDrop(func(files []string) {
		dragOver.Set(false)
		paths := make([]string, 0, len(files))
		for _, f := range files {
			if isYAMLPath(f) {
				paths = append(paths, f)
			}
		}
		if len(paths) == 0 {
			a.setStatus("sub.importNoYaml")
			return
		}
		a.importProfileFiles(paths)
	})
	page.Children(func() {
		// MyGo 1.0 视图只构建一次：档案列表/选中态由 ui 信号驱动重建。
		ui.Dynamic(func() {
			a.revs.ui.Get()
			cardWithActionPadBg(tr("sub.add.title"), nil, func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					a.input(&a.subName).Placeholder(tr("sub.name")).Style(s.Width(150), s.FontSize(12))
					a.input(&a.subURL).Placeholder(tr("sub.url")).Style(s.Grow(1), s.FontSize(12))
					a.input(&a.subInterval).Placeholder(tr("sub.interval")).Style(s.Width(130), s.FontSize(12))
					// 添加/导入用同样的普通按钮样式（不用蓝色主按钮），悬停显示小手。
					ui.Button(tr("sub.add")).Style(s.FontSize(12), s.Cursor(s.CursorPointer)).OnClick(func() {
						a.addSubscription()
					})
					// 导入：选本地 YAML 文件，以文件名（去扩展名）命名档案。
					// 对话框以主窗口为父窗口，主线程内 await 会持续 pump 事件，不会卡死。
					ui.Button(tr("sub.import")).Style(s.FontSize(12), s.Cursor(s.CursorPointer)).OnClick(func() {
						paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
							Parent:   mainWindow(),
							Title:    tr("sub.import"),
							Filters:  []mygo.FileFilter{{Name: "YAML", Extensions: []string{"yaml", "yml"}}},
							Multiple: true,
						})
						if err != nil || len(paths) == 0 {
							return
						}
						a.importProfileFiles(paths)
					})
				})
			}, s.Padding(10, 16, 16, 16), themeSubscriptionCardBg)

			// 标题行右端放「全部刷新」：串行刷新所有远程订阅，避免并发读写档案竞态。
			// 容器 padding 与代理分组卡片对齐（s.Padding(5, 5, 10, 10)）。
			cardWithActionPadBg(tr("sub.list.title"), func() {
				ui.Button(tr("sub.refreshAll")).Style(s.FontSize(11), s.Cursor(s.CursorPointer)).OnClick(func() {
					a.refreshAllSubscriptions()
				})
			}, func() {
				// GridView：档案卡片按 Name 差量复用，单元格等分铺满，虚拟化只建可见行。
				items := a.profileItems
				const cellW, cellH, gap = float32(240), float32(85), float32(10)
				grid := ui.GridView(items, func(p profile) string { return p.Name }, func(p profile, row ui.ListRow) {
					// GridView 单元格自带 Padding(6)+Radius(6)+居中，清掉默认 padding 让卡片铺满。
					row.Element().Style(s.Padding(0))
					a.profileCard(p.Name, p)
				}).CellSize(cellW, cellH)
				size := grid.Size()
				// GridView 默认 Padding(8)（上下各 8），若不覆盖，MyGo 的 v.h 会
				// 把上下 padding 从高度里减掉，导致最后一行被裁、冒出滚动条。
				// 这里清成 0，让下面的高度函数返回值就是实际内容高度。
				grid.Style(s.Width(s.Fill), s.Gap(gap), s.Padding(0), s.Height(func() float32 {
					w := size.Get().Width
					cols := 1
					if w > 0 {
						if c := int((w + gap) / (cellW + gap)); c > 1 {
							cols = c
						}
					}
					count := len(items.Get())
					rows := (count + cols - 1) / cols
					if rows < 1 {
						rows = 1
					}
					return float32(rows)*(cellH+gap) - gap
				}))
			}, s.Padding(5, 5, 10, 10), themeSubscriptionCardBg)
		})
	})
}

// profileCard 画一份配置档案：点击卡片切换并重启 meow；远程档案可刷新/删除。
func (a *app) profileCard(name string, p profile) {
	theme := ui.Current().Theme()
	active := a.profiles.Active == name || (a.profiles.Active == "" && name == localProfile)

	// 白卡不画边框，靠 #f7f9fd 蓝白容器的色差浮起；选中浅蓝底 + 蓝字。
	// hover 时整卡加深，内部小按钮的 hover 底再深一档。
	bg := nodeCardBackground()
	fg := s.Palette.Text
	muted := s.Palette.TextMuted
	tagBg := s.Palette.SurfaceHover
	tagFg := s.Palette.TextMuted
	hoverBg := s.Palette.SurfacePressed
	if active {
		bg = s.Palette.Accent.Alpha(0.10)
		fg = s.Palette.Accent
		muted = s.Palette.Accent
		tagBg = s.Palette.Accent.Alpha(0.18)
		tagFg = s.Palette.Accent
		hoverBg = s.Palette.Accent.Alpha(0.28)
	}

	// v0 每帧读 Hovered() 同时改卡片和内部标签底色；v1 用 hover 信号 + 函数式属性保持联动。
	hover := ui.NewSignal(false)
	cardBg := func() s.Color {
		if hover.Get() {
			if active {
				return s.Palette.Accent.Alpha(0.18)
			}
			return s.Palette.SurfaceHover
		}
		return bg
	}
	tagBackground := func() s.Color {
		if hover.Get() {
			if active {
				return s.Palette.Accent.Alpha(0.28)
			}
			return s.Palette.SurfacePressed
		}
		return tagBg
	}
	// 小按钮自身 hover 时才显示：选中档案用深一档蓝，其余用按下的灰色。
	innerHoverBg := hoverBg
	if active {
		innerHoverBg = s.Palette.Accent.Alpha(0.35)
	}

	// padding 与代理节点卡片保持一致（s.Padding(6, 8)），视觉间距统一。
	btn := ui.ButtonBase().Label(trf("sub.card.label", profileDisplayName(name))).
		Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(6, 8), s.Radius(10), s.Cursor(s.CursorPointer),
			s.Background(cardBg))
	btn.OnHover(func(in bool) { hover.Set(in) })

	btn.Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(8)).Children(func() {
			// 名称 + 使用中标记 + 右上角操作（查看 YAML / 刷新，从侧栏小卡片挪来）。
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text(profileDisplayName(name)).Style(s.FontWeight(s.Bold), s.FontSize(15), s.SingleLine(true), s.Grow(1), s.TextColor(fg))
				if active {
					// “使用中”用醒目绿色强调当前档案，和蓝色卡片标题区分开。
					ui.Text(tr("sub.active")).Style(s.FontSize(12), s.TextColor(s.Palette.Success), s.Background(s.Palette.
						Success.Alpha(0.14)), s.Radius(4), s.Padding(0, 4))
				}
				a.smallRoundIconButton(theme, tr("sub.view.title"), iconEye, func() {
					a.openProfileView(name)
				}, active)
				// 本地配置没有订阅地址，刷新无意义；远程订阅才显示刷新按钮。
				if p.URL != "" {
					a.smallRoundIconButton(theme, tr("sub.refresh"), iconRefresh, func() {
						a.refreshSubscription(name)
					}, active)
				}
			})

			// 远程/快照/本地 + 更新时间
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				tag := tr("sub.local")
				if p.URL != "" {
					tag = tr("sub.remote")
				} else if name != localProfile {
					tag = tr("sub.snapshot")
				}
				ui.Text(tag).Style(s.FontSize(11), s.TextColor(tagFg), s.Background(tagBackground), s.Radius(4), s.Padding(0, 4))
				// 更新时间按新旧渐变着色：刚更新绿、越久越红、中间黄过渡。
				ui.Text(formatRelative(p.LastUpdated)).Style(s.FontSize(11), s.TextColor(freshnessColor(theme, p.LastUpdated)))
			})

			// 统计 + 操作按钮
			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Text(trf("sub.counts", p.ProxyCount, p.GroupCount, p.RuleCount)).Style(s.FontSize(11), s.TextColor(muted))
				ui.Box().Style(s.Grow(1), s.Height(1))
				// 快照（URL 为空但非 local）也能删除，否则存了就清不掉；真正的本地配置不可删。
				// 刷新已改成右上角图标按钮，这里只留删除。
				if p.URL != "" || name != localProfile {
					smallBtn := func(label string, fn func()) {
						b := ui.ButtonBase().Label(label).Style(s.Cursor(s.CursorPointer), s.Padding(2, 6), s.Radius(4),
							s.Background(s.Color{}), s.Hover(s.Background(innerHoverBg)))
						// 浅蓝底上操作按钮保持蓝色文字即可，hover 只是底色加深。
						b.Children(func() {
							ui.Text(label).Style(s.FontSize(11), s.TextColor(fg))
						}).OnClick(func() {
							fn()
						})
					}
					smallBtn(tr("sub.delete"), func() { a.deleteSubscription(p.Name) })
				}
			})
		})
	})
	btn.OnClick(func() {
		a.switchProfile(name, false)
	})
}

func formatRelative(sec int64) string {
	if sec <= 0 {
		return "-"
	}
	d := time.Since(time.Unix(sec, 0))
	switch {
	case d < time.Minute:
		return tr("sub.justNow")
	case d < time.Hour:
		return trf("sub.minutesAgo", int(d.Minutes()))
	case d < 24*time.Hour:
		return trf("sub.hoursAgo", int(d.Hours()))
	default:
		return trf("sub.daysAgo", int(d.Hours()/24))
	}
}

// 更新时间文字的渐变色标：越新越绿，越久越红，中间黄过渡。
// 每档给浅色/深色主题各一个具体 RGB（浅色底用深色字、深色底用亮色字，保证可读）。
var (
	freshGreen  = s.LightDark(s.RGB(22, 163, 74), s.RGB(74, 222, 128))
	freshYellow = s.LightDark(s.RGB(217, 119, 6), s.RGB(251, 191, 36))
	freshRed    = s.LightDark(s.RGB(220, 38, 38), s.RGB(248, 113, 113))

	// 渐变区间：12 小时内绿→黄，12~72 小时黄→红，超过 72 小时保持红。
	freshToYellow = 12 * time.Hour
	freshToRed    = 72 * time.Hour
)

// freshnessStale 返回档案的新旧程度：0=刚更新，1=很旧，sec<=0 返回 -1 表示无效。
// 从绿到黄的插值发生在 stale 0→0.5，黄到红在 0.5→1。
func freshnessStale(sec int64) float32 {
	if sec <= 0 {
		return -1
	}
	d := time.Since(time.Unix(sec, 0))
	if d < 0 {
		d = 0 // 系统时间回拨时按「刚刚」处理
	}
	if d <= freshToYellow {
		return float32(d) / float32(freshToYellow) * 0.5
	}
	if d <= freshToRed {
		return 0.5 + float32(d-freshToYellow)/float32(freshToRed-freshToYellow)*0.5
	}
	return 1
}

// freshnessColor 按更新时间返回绿→黄→红的渐变文字色。
// 先把 LightDark 色标按当前主题 Resolve 成具体 RGB 再 Mix——
// Palette token 直接 Mix 会被当黑色处理，Resolve 后插值才能正确跟随明暗主题。
func freshnessColor(theme *ui.Theme, sec int64) s.Color {
	stale := freshnessStale(sec)
	if stale < 0 {
		return theme.Resolve(s.Palette.TextMuted)
	}
	green := theme.Resolve(freshGreen)
	yellow := theme.Resolve(freshYellow)
	red := theme.Resolve(freshRed)
	if stale <= 0.5 {
		return green.Mix(yellow, stale*2)
	}
	return yellow.Mix(red, (stale-0.5)*2)
}

// addSubscription 下载订阅内容并保存为独立档案，不会合并进本地配置。
func (a *app) addSubscription() {
	name := strings.TrimSpace(a.subName)
	subURL := strings.TrimSpace(a.subURL)
	if name == "" || subURL == "" {
		a.setStatus("sub.nameRequired")
		return
	}
	if name == localProfile || name == tr("sub.local") {
		a.setStatus("sub.nameExists", name)
		return
	}
	interval, _ := strconv.Atoi(a.subInterval)
	go func() {
		p, data, err := downloadProfile(name, subURL, interval)
		if err != nil {
			updateUI(func() { a.setStatus("sub.downloadFail", err.Error()) })
			return
		}
		store := loadProfiles()
		if _, exists := findProfile(store, name); exists {
			updateUI(func() { a.setStatus("sub.nameExists", name) })
			return
		}
		p.File = profileFileName(name, subURL)
		if err := saveProfileFile(p, data); err != nil {
			updateUI(func() { a.setStatus("sub.downloadFail", err.Error()) })
			return
		}
		store.Profiles = append(store.Profiles, p)
		if err := saveProfiles(store); err != nil {
			deleteProfileFile(p)
			updateUI(func() { a.setStatus("sub.downloadFail", err.Error()) })
			return
		}
		updateUI(func() {
			a.profiles = loadProfiles()
			a.subName, a.subURL, a.subInterval = "", "", ""
			a.setStatus("sub.added")
			a.refresh()
		})
	}()
}

// profileApplyDeps 是 applyProfileWith 的外部依赖，测试时替换成桩。
type profileApplyDeps struct {
	readFile         func(string) ([]byte, error)
	controllerOnline func() bool
	reload           func(string) error
	restart          func(string) error
}

// applyProfileWith 把一份档案应用到内核。
// 控制器在线时走热重载（PUT /configs），进程不动——这样既不受进程所有权限制
// （外部 meow / 服务也能切），也避开快速重启时 9090 卡在 TIME_WAIT 导致新内核
// 控制器起不来的问题。重载失败（例如配置改了 secret，meow 要求重启）才回退重启。
func applyProfileWith(configPath string, deps profileApplyDeps) error {
	data, err := deps.readFile(configPath)
	if err != nil {
		return err
	}
	if deps.controllerOnline() && deps.reload(string(data)) == nil {
		return nil
	}
	return deps.restart(configPath)
}

// applyProfile 用真实 meow 依赖应用档案。
func (a *app) applyProfile(configPath string) error {
	// 切档案前把全局端口写进目标 YAML：reload 会带上它，restart 从磁盘读也是同一份。
	// 这样端口不再跟随订阅档案变化，始终以 listeners.json 为准。
	if a.listeners != nil {
		if err := writeListenerOverrides(configPath, *a.listeners); err != nil {
			log.Printf("listeners: apply to %s: %v", configPath, err)
		}
	}
	cl := a.client
	if cl == nil {
		cl = newMeowClient(meowBaseURL, a.secret)
		a.client = cl
	}
	return applyProfileWith(configPath, profileApplyDeps{
		readFile: os.ReadFile,
		// 通过 client 自身的地址探测控制器，而不是写死 9090：测试可以指向 httptest，
		// 实际运行时 client 也总是连着内核控制器（带 secret）。
		controllerOnline: func() bool {
			_, err := cl.config()
			return err == nil
		},
		reload: cl.reloadConfig,
		restart: func(path string) error {
			_, err := a.proc.switchConfig(meowAddr, path)
			return err
		},
	})
}

// switchProfile 把内核切换到指定档案。force=true 时即使档案已选中也重新应用（用于刷新后生效）。
func (a *app) switchProfile(name string, force bool) {
	if a.proc == nil {
		a.setStatus("sub.noProc")
		return
	}
	if !force && a.profiles.Active == name {
		a.setStatus("sub.alreadyActive")
		return
	}
	configPath, err := configPathFor(a.profiles, name)
	if err == nil {
		if _, statErr := os.Stat(configPath); statErr != nil {
			err = statErr
		}
	}
	if err != nil {
		a.setStatus("sub.switchFail", err.Error())
		return
	}
	go func() {
		err := a.applyProfile(configPath)
		updateUI(func() {
			if err != nil {
				a.setStatus("sub.switchFail", err.Error())
				return
			}
			store := loadProfiles()
			store.Active = name
			if err := saveProfiles(store); err != nil {
				a.setStatus("sub.switchFail", err.Error())
				return
			}
			a.profiles = loadProfiles()
			a.configPath = configPath
			a.kernelYAML = "" // 档案变了，内核 YAML 缓存作废，下次按新档案重建
			// 换了一份配置，旧节点的测速结果/失败标记不再适用，清掉避免串到新配置。
			a.measuredDelay = make(map[string]int)
			a.failedProxies = make(map[string]bool)
			a.testingProxies = make(map[string]bool)
			a.nodeSpeeds = make(map[string]float64)
			a.failedSpeeds = make(map[string]bool)
			a.testingSpeeds = make(map[string]bool)
			a.queuedSpeeds = make(map[string]bool)
			a.speedQueued = make(map[string]bool)
			// 节点卡片持有的是持久信号，字段清了还要写回信号，旧卡片不会重建。
			a.resetNodeStates()
			a.groupItemSigs = nil
			// 让在途的测速结果失效，并允许再次点击测速按钮。
			a.batchRun++
			a.batchTesting = false
			speedQueueMu.Lock()
			a.speedRun++
			a.speedQueue = nil
			a.speedTotal, a.speedDone = 0, 0
			speedQueueMu.Unlock()
			a.setStatus("sub.switched", profileDisplayName(name))
			a.refresh()
		})
	}()
}

func (a *app) refreshSubscription(name string) {
	store := loadProfiles()
	p, ok := findProfile(store, name)
	if !ok {
		a.setStatus("sub.notFound", name)
		return
	}
	go func() {
		updated, data, err := downloadProfile(p.Name, p.URL, p.Interval)
		if err != nil {
			updateUI(func() { a.setStatus("sub.downloadFail", err.Error()) })
			return
		}
		updated.File = p.File
		if err := saveProfileFile(updated, data); err != nil {
			updateUI(func() { a.setStatus("sub.downloadFail", err.Error()) })
			return
		}
		for i := range store.Profiles {
			if store.Profiles[i].Name == name {
				store.Profiles[i] = updated
			}
		}
		if err := saveProfiles(store); err != nil {
			updateUI(func() { a.setStatus("sub.saveFail") })
			return
		}
		wasActive := store.Active == name
		updateUI(func() {
			a.profiles = loadProfiles()
			a.setStatus("sub.refreshed")
			if wasActive {
				// 当前正在用的档案更新后立刻重启，让新内容生效。
				a.switchProfile(name, true)
			} else {
				a.refresh()
			}
		})
	}()
}

func (a *app) deleteSubscription(name string) {
	store := loadProfiles()
	p, ok := findProfile(store, name)
	if !ok {
		a.setStatus("sub.notFound", name)
		return
	}
	wasActive := store.Active == name
	for i, item := range store.Profiles {
		if item.Name == name {
			store.Profiles = append(store.Profiles[:i], store.Profiles[i+1:]...)
			break
		}
	}
	deleteProfileFile(p)
	if wasActive {
		store.Active = localProfile
	}
	if err := saveProfiles(store); err != nil {
		a.setStatus("sub.saveFail")
		return
	}
	updateUI(func() {
		a.profiles = loadProfiles()
		a.setStatus("sub.deleted", name)
		if wasActive {
			a.switchProfile(localProfile, true)
		} else {
			a.refresh()
		}
	})
}
