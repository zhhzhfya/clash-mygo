package main

import (
	"log"
	"os"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// quitApp 是可替换的退出入口，让 UI 测试能验证退出按钮在一次点击里生效。
var quitApp = func() { mygo.App.Quit() }

// settingsPage 设置页：主题、语言、开机自启，样式为圆角卡片、项间分隔线。
func (a *app) settingsPage() {
	c := ui.Current()
	t := c.Theme()
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12, 10, 20, 10), s.Gap(10)).Children(func() {
		// 卡片本身只建一次：把会变化的行放进里面一个小 Dynamic，
		// 退出行留在 Dynamic 外。MyGo 的按钮在松开指针时才触发点击，
		// 如果 bumpUI 恰好在按下和松开之间重建整张卡片，按钮会被换掉，
		// 那一次点击就丢了（表现为“要点第二次”）。
		ui.Column().Style(s.Background(paleCardBackground()), s.Radius(t.Radius+4),
			s.BorderWidth(1), s.BorderColor(cardBorder())).Children(func() {
			// 统一行高：固定 40px + 垂直居中，行间用顶边 1px（主题灰线）分割。
			const rowHeight = 40
			ui.Dynamic(func() {
				a.revs.ui.Get()
				// 主题：浅色 / 深色 / 跟随系统
				ui.Row().Style(s.Height(rowHeight), s.Padding(0, 16), s.Align(s.Center)).Children(func() {
					ui.Text(tr("settings.theme")).Style(s.Grow(1), s.FontSize(13))
					ui.RadioGroup(func() {
						themeSig := a.S(&a.theme)
						for _, opt := range []struct{ id, label string }{
							{string(mygo.ThemeLight), tr("settings.theme.light")},
							{string(mygo.ThemeDark), tr("settings.theme.dark")},
							{string(mygo.ThemeSystem), tr("settings.theme.system")},
						} {
							ui.Radio(themeSig, opt.id, opt.label).Style(s.FontSize(13)).OnChange(func() {
								a.theme = themeSig.Peek()
								applyTheme(a.theme)
								savePrefs(a.language, a.autoStart, a.theme)
								a.bumpBar()
							})
						}
					}).Style(s.Direction(s.Horizontal), s.Gap(12))
				})
				// 语言
				ui.Row().Style(s.Height(rowHeight), s.BorderColor(s.Palette.Border), s.Padding(0, 16), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0)).Children(func() {
					ui.Text(tr("settings.language")).Style(s.Grow(1), s.FontSize(13))
					a.choice(&a.language, languageOptions).Style(s.Width(150), s.FontSize(13)).OnChange(func() {
						currentLang = langFromLabel(a.language)
						savePrefs(a.language, a.autoStart, a.theme)
						a.syncTrayMenu()
						a.bumpAll()
					})
				})
				// 开机自启
				ui.Row().Style(s.Height(rowHeight), s.BorderColor(s.Palette.Border), s.Padding(0, 16), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0)).Children(func() {
					ui.Text(tr("settings.autostart")).Style(s.Grow(1), s.FontSize(13))
					a.toggle(&a.autoStart, tr("settings.autostart")).OnChange(func() {
						a.applyAutoStart()
						savePrefs(a.language, a.autoStart, a.theme)
					})
				})
				// 调试工具：快捷键已吞掉，只能从这里打开原生 UI 检查器。
				ui.Row().Style(s.Height(rowHeight), s.BorderColor(s.Palette.Border), s.Padding(0, 16), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0)).Children(func() {
					ui.Text(tr("settings.devtools")).Style(s.Grow(1), s.FontSize(13))
					ui.Button(tr("settings.devtools.open")).Style(s.FontSize(13)).OnClick(func() {
						openDevTools()
					})
				})
				// 检查更新：状态文本 + 按钮（检查 / 立即更新）。
				ui.Row().Style(s.Height(rowHeight), s.BorderColor(s.Palette.Border), s.Padding(0, 16), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0)).Children(func() {
					ui.Text(tr("settings.update")).Style(s.Grow(1), s.FontSize(13))
					// 下载 zip 时显示进度条、百分比和实时速度，让人看得出在下载。
					ui.Dynamic(func() {
						a.revs.ui.Get()
						if a.updateProgress > 0 {
							ui.ProgressBar(a.updateProgress).Style(s.Width(100), s.Height(6))
							ui.Box().Style(s.Width(8))
							ui.Textf("%d%%", int(a.updateProgress*100)).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(12))
							ui.Box().Style(s.Width(8))
							ui.Text(a.updateSpeed).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(12))
							ui.Box().Style(s.Width(8))
						} else {
							ui.Text(a.updateStatusText()).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(13))
							ui.Box().Style(s.Width(8))
						}
					})
					ui.Dynamic(func() {
						a.revs.ui.Get()
						btnLabel := tr("settings.update.check")
						if a.updateInfo.Version != "" {
							btnLabel = trf("settings.update.install")
						}
						ui.Button(btnLabel).Style(s.FontSize(13)).Disabled(a.updateBusy).OnClick(func() {
							if a.updateInfo.Version != "" {
								a.beginUpdate()
							} else {
								a.beginCheckUpdate()
							}
						})
					})
				})
				// 应用版本：右侧显示版本号 + GitHub 按钮（从标题栏移来）。
				ui.Row().Style(s.Height(rowHeight), s.BorderColor(s.Palette.Border), s.Padding(0, 16), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0)).Children(func() {
					ui.Text(tr("settings.version")).Style(s.Grow(1), s.FontSize(13))
					ui.Text(Version).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(13))
					ui.Box().Style(s.Width(8))
					ui.ButtonBase().Label(tr("win.github")).Style(s.Width(28), s.Height(28), s.Align(s.Center),
						s.Justify(s.Center), s.Radius(999), s.Cursor(s.CursorPointer),
						s.Background(themeRoundButtonBg), s.Hover(s.Background(themeRoundButtonHoverBg))).Children(func() {
						ui.Icon(iconGitHub).Style(s.FontSize(13), s.TextColor(s.Palette.Text))
					}).OnClick(func() { _ = openExternalURL(githubURL) })
				})
			})
			// 退出应用：走 App.Quit，退出时的清理（系统代理、托盘）由 OnWillQuit 处理。
			// 这一行不随 revs.ui 重建，避免更新检查/下载进度刷新时吞掉点击。
			ui.Row().Style(s.Height(rowHeight), s.BorderColor(s.Palette.Border), s.Padding(0, 16), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0)).Children(func() {
				ui.Text(func() string { a.revs.ui.Get(); return tr("settings.quit") }).Style(s.Grow(1), s.FontSize(13))
				ui.Button(func() string { a.revs.ui.Get(); return tr("settings.quit.button") }).Style(s.FontSize(13)).OnClick(func() {
					quitApp()
				})
			})
		})
	})
}

// applyTheme 把主题偏好交给 MyGo；它同时影响系统窗口外观和控件配色。
func applyTheme(theme string) {
	switch mygo.ThemeSource(theme) {
	case mygo.ThemeLight:
		mygo.Theme.SetSource(mygo.ThemeLight)
	case mygo.ThemeDark:
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}

// toggleTheme 供标题栏太阳按钮用：在深色和浅色之间切换并保存偏好。
// 跟随系统时按当前实际外观反向切换，保证点一下就能看到变化。
func (a *app) toggleTheme() {
	target := string(mygo.ThemeDark)
	if mygo.Theme.IsDark() {
		target = string(mygo.ThemeLight)
	}
	a.theme = target
	applyTheme(target)
	savePrefs(a.language, a.autoStart, a.theme)
	// 同步设置页的主题单选框；外观本身由 SetThemes 跟随全局主题切换。
	a.bumpAll()
}

// applyAutoStart 把开关状态写入 Windows 注册表 Run 项。
// exe 路径用当前可执行文件的绝对路径；dev 模式下是 go build 的临时 exe，
// 打包后则是正式安装路径，二者都能开机拉起。
func (a *app) applyAutoStart() {
	if a.autoStart {
		exe, err := os.Executable()
		if err != nil {
			log.Printf("autostart: resolve executable: %v", err)
			a.setStatus("settings.autostart.noPath")
			return
		}
		// 加引号，兼容带空格的路径。
		if err := setAutoStart(exe); err != nil {
			log.Printf("autostart: enable: %v", err)
			a.setStatus("settings.autostart.enableFail", err.Error())
			return
		}
		a.setStatus("settings.autostart.on")
		return
	}
	if err := setAutoStart(""); err != nil {
		log.Printf("autostart: disable: %v", err)
		a.setStatus("settings.autostart.disableFail", err.Error())
		return
	}
	a.setStatus("settings.autostart.off")
}
