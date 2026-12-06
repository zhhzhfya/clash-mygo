package main

import (
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *app) subscriptionPage(c *ui.Context) {
	ui.Scroll(c).Fill().Padding(12, 10, 20, 10).Gap(10).Children(func() {
		card(c, tr("sub.add.title"), func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.TextInput(c, &a.subName).Placeholder(tr("sub.name")).Width(150).FontSize(12)
				ui.TextInput(c, &a.subURL).Placeholder(tr("sub.url")).Grow(1).FontSize(12)
				ui.TextInput(c, &a.subInterval).Placeholder(tr("sub.interval")).Width(130).FontSize(12)
				if ui.PrimaryButton(c, tr("sub.add")).FontSize(12).Clicked() {
					a.addSubscription()
				}
			})
		})

		card(c, tr("sub.list.title"), func() {
			// 每张卡片是一份独立配置；本地配置永远排在第一位。
			ui.Row(c).Wrap().Gap(10).Children(func() {
				a.profileCard(c, localProfile, profile{Name: localProfile})
				for _, p := range a.profiles.Profiles {
					a.profileCard(c, p.Name, p)
				}
			})
		})
	})
}

// profileCard 画一份配置档案：点击卡片切换并重启 meow；远程档案可刷新/删除。
func (a *app) profileCard(c *ui.Context, name string, p profile) {
	t := c.Theme()
	active := a.profiles.Active == name || (a.profiles.Active == "" && name == localProfile)

	// 和节点卡同款：白容器里用浅灰底区分，不画边框；选中浅蓝底 + 蓝字。
	// hover 时整卡加深，内部小按钮的 hover 底再深一档。
	bg := nodeCardBackground(t)
	fg := t.Text
	muted := t.TextMuted
	tagBg := t.SurfaceHover
	tagFg := t.TextMuted
	hoverBg := t.SurfacePressed
	if active {
		bg = t.Accent.Alpha(0.10)
		fg = t.Accent
		muted = t.Accent
		tagBg = t.Accent.Alpha(0.18)
		tagFg = t.Accent
		hoverBg = t.Accent.Alpha(0.28)
	}

	btn := ui.ButtonBase(c).Label(trf("sub.card.label", profileDisplayName(name))).
		Width(240).Height(100).Padding(12, 12).Radius(10).
		Cursor(ui.CursorPointer)
	if btn.Hovered() {
		if active {
			bg = t.Accent.Alpha(0.18)
			tagBg = t.Accent.Alpha(0.28)
			hoverBg = t.Accent.Alpha(0.35)
		} else {
			bg = t.SurfaceHover
			tagBg = t.SurfacePressed
			hoverBg = t.SurfacePressed
		}
	}
	btn.Background(bg)

	btn.Children(func() {
		ui.Column(c).Fill().Gap(8).Children(func() {
			// 名称 + 使用中标记
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, profileDisplayName(name)).Bold().FontSize(15).SingleLine().Grow(1).TextColor(fg)
					if active {
						// “使用中”用醒目绿色强调当前档案，和蓝色卡片标题区分开。
						ui.Text(c, tr("sub.active")).FontSize(12).TextColor(t.Success).
							Background(t.Success.Alpha(0.14)).Radius(4).Padding(0, 4)
					}
			})

			// 远程/本地 + 更新时间
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				tag := tr("sub.local")
				if p.URL != "" {
					tag = tr("sub.remote")
				}
				ui.Text(c, tag).FontSize(11).TextColor(tagFg).Background(tagBg).Radius(4).Padding(0, 4)
				ui.Text(c, formatRelative(p.LastUpdated)).FontSize(11).TextColor(muted)
			})

			// 统计 + 操作按钮
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, trf("sub.counts", p.ProxyCount, p.GroupCount, p.RuleCount)).FontSize(11).TextColor(muted)
				ui.Box(c).Grow(1).Height(1)
				if p.URL != "" {
					smallBtn := func(label string, fn func()) {
						b := ui.ButtonBase(c).Label(label).Cursor(ui.CursorPointer).Padding(2, 6).Radius(4)
						hovered := b.Hovered()
						if hovered {
							b.Background(hoverBg)
						} else {
							b.Background(ui.Color{})
						}
						// 浅蓝底上操作按钮保持蓝色文字即可，hover 只是底色加深。
						if b.Children(func() {
							ui.Text(c, label).FontSize(11).TextColor(fg)
						}).Clicked() {
							fn()
						}
					}
					smallBtn(tr("sub.refresh"), func() { a.refreshSubscription(p.Name) })
					smallBtn(tr("sub.delete"), func() { a.deleteSubscription(p.Name) })
				}
			})
		})
	})
	if btn.Clicked() {
		a.switchProfile(name, false)
	}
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
