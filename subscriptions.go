package main

import (
	"os"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) subscriptionPage() {
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12, 10, 20, 10), s.Gap(10)).Children(func() {
		// MyGo 1.0 视图只构建一次：档案列表/选中态由 ui 信号驱动重建。
		ui.Dynamic(func() {
			a.revs.ui.Get()
			card(tr("sub.add.title"), func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					a.input(&a.subName).Placeholder(tr("sub.name")).Style(s.Width(150), s.FontSize(12))
					a.input(&a.subURL).Placeholder(tr("sub.url")).Style(s.Grow(1), s.FontSize(12))
					a.input(&a.subInterval).Placeholder(tr("sub.interval")).Style(s.Width(130), s.FontSize(12))
					ui.PrimaryButton(tr("sub.add")).Style(s.FontSize(12)).OnClick(func() {
						a.addSubscription()
					})
				})
			})

			card(tr("sub.list.title"), func() {
				// 每张卡片是一份独立配置；本地配置永远排在第一位。
				ui.Row().Style(s.Wrap(true), s.Gap(10)).Children(func() {
					a.profileCard(localProfile, profile{Name: localProfile})
					for _, p := range a.profiles.Profiles {
						a.profileCard(p.Name, p)
					}
				})
			})
		})
	})
}

// profileCard 画一份配置档案：点击卡片切换并重启 meow；远程档案可刷新/删除。
func (a *app) profileCard(name string, p profile) {
	active := a.profiles.Active == name || (a.profiles.Active == "" && name == localProfile)

	// 和节点卡同款：白容器里用浅灰底区分，不画边框；选中浅蓝底 + 蓝字。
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

	btn := ui.ButtonBase().Label(trf("sub.card.label", profileDisplayName(name))).
		Style(s.Width(240), s.Height(100), s.Padding(12, 12), s.Radius(10), s.Cursor(s.CursorPointer),
			s.Background(cardBg))
	btn.OnHover(func(in bool) { hover.Set(in) })

	btn.Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(8)).Children(func() {
			// 名称 + 使用中标记
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.Text(profileDisplayName(name)).Style(s.FontWeight(s.Bold), s.FontSize(15), s.SingleLine(true), s.Grow(1), s.TextColor(fg))
				if active {
					// “使用中”用醒目绿色强调当前档案，和蓝色卡片标题区分开。
					ui.Text(tr("sub.active")).Style(s.FontSize(12), s.TextColor(s.Palette.Success), s.Background(s.Palette.
						Success.Alpha(0.14)), s.Radius(4), s.Padding(0, 4))
				}
			})

			// 远程/本地 + 更新时间
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				tag := tr("sub.local")
				if p.URL != "" {
					tag = tr("sub.remote")
				}
				ui.Text(tag).Style(s.FontSize(11), s.TextColor(tagFg), s.Background(tagBackground), s.Radius(4), s.Padding(0, 4))
				ui.Text(formatRelative(p.LastUpdated)).Style(s.FontSize(11), s.TextColor(muted))
			})

			// 统计 + 操作按钮
			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Text(trf("sub.counts", p.ProxyCount, p.GroupCount, p.RuleCount)).Style(s.FontSize(11), s.TextColor(muted))
				ui.Box().Style(s.Grow(1), s.Height(1))
				if p.URL != "" {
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
					smallBtn(tr("sub.refresh"), func() { a.refreshSubscription(p.Name) })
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
