package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"golang.org/x/sys/windows/registry"
)

const (
	autoStartKey = `Software\Microsoft\Windows\CurrentVersion\Run`
	// 自启项名称保持旧值：改了会留下一个失效的旧自启项，且用户习惯按此名查找。
	autoStartName = "MeowGo"
)

// settingsPage 设置页：主题、语言、开机自启，样式为圆角卡片、项间分隔线。
func (a *app) settingsPage(c *ui.Context) {
	t := c.Theme()
	ui.Scroll(c).Fill().Padding(12, 10, 20, 10).Gap(10).Children(func() {
		ui.Column(c).Background(cardBackground(t)).Radius(t.Radius + 4).Children(func() {
			// 三项统一行高：固定 40px + 垂直居中，行间用顶边 1px（主题灰线）分割。
			const rowHeight = 40
			// 主题：浅色 / 深色 / 跟随系统
			ui.Row(c).Height(rowHeight).Padding(0, 16).AlignItems(ui.Center).Children(func() {
				ui.Text(c, tr("settings.theme")).Grow(1).FontSize(13)
				ui.RadioGroup(c, func() {
					for _, opt := range []struct{ id, label string }{
						{string(mygo.ThemeLight), tr("settings.theme.light")},
						{string(mygo.ThemeDark), tr("settings.theme.dark")},
						{string(mygo.ThemeSystem), tr("settings.theme.system")},
					} {
						if ui.Radio(c, &a.theme, opt.id, opt.label).FontSize(13).Changed() {
							applyTheme(a.theme)
							savePrefs(a.language, a.autoStart, a.theme)
						}
					}
				}).Row().Gap(12)
			})
			// 语言
			ui.Row(c).Height(rowHeight).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Padding(0, 16).AlignItems(ui.Center).Children(func() {
				ui.Text(c, tr("settings.language")).Grow(1).FontSize(13)
				lang := ui.Select(c, &a.language, languageOptions).Width(150).FontSize(13)
				// MyGo 视图每帧重建：语言变化后同步全局语言并保存偏好，下一帧即渲染新文案。
				if lang.Changed() {
					currentLang = langFromLabel(a.language)
					savePrefs(a.language, a.autoStart, a.theme)
					a.syncTrayMenu()
				}
			})
			// 开机自启
			ui.Row(c).Height(rowHeight).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Padding(0, 16).AlignItems(ui.Center).Children(func() {
				ui.Text(c, tr("settings.autostart")).Grow(1).FontSize(13)
				if ui.Switch(c, &a.autoStart).Changed() {
					a.applyAutoStart()
					savePrefs(a.language, a.autoStart, a.theme)
				}
			})
			// 调试工具：快捷键已吞掉，只能从这里打开原生 UI 检查器。
			ui.Row(c).Height(rowHeight).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Padding(0, 16).AlignItems(ui.Center).Children(func() {
				ui.Text(c, tr("settings.devtools")).Grow(1).FontSize(13)
				if ui.Button(c, tr("settings.devtools.open")).FontSize(13).Clicked() {
					openDevTools()
				}
			})
			// 检查更新：状态文本 + 按钮（检查 / 立即更新）。
			ui.Row(c).Height(rowHeight).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Padding(0, 16).AlignItems(ui.Center).Children(func() {
				ui.Text(c, tr("settings.update")).Grow(1).FontSize(13)
				// 下载 zip 时显示进度条、百分比和实时速度，让人看得出在下载。
				if a.updateProgress > 0 {
					ui.Progress(c, a.updateProgress).Width(100).Height(6)
					ui.Box(c).Width(8)
					ui.Text(c, fmt.Sprintf("%d%%", int(a.updateProgress*100))).TextColor(t.TextMuted).FontSize(12)
					ui.Box(c).Width(8)
					ui.Text(c, a.updateSpeed).TextColor(t.TextMuted).FontSize(12)
					ui.Box(c).Width(8)
				} else {
					ui.Text(c, a.updateStatusText()).TextColor(t.TextMuted).FontSize(13)
					ui.Box(c).Width(8)
				}
				btnLabel := tr("settings.update.check")
				if a.updateInfo.Version != "" {
					btnLabel = trf("settings.update.install")
				}
				if ui.Button(c, btnLabel).FontSize(13).Clicked() && !a.updateBusy {
					if a.updateInfo.Version != "" {
						a.beginUpdate()
					} else {
						a.beginCheckUpdate()
					}
				}
			})
			// 应用版本：右侧只读显示版本号。
			ui.Row(c).Height(rowHeight).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Padding(0, 16).AlignItems(ui.Center).Children(func() {
				ui.Text(c, tr("settings.version")).Grow(1).FontSize(13)
				ui.Text(c, Version).TextColor(t.TextMuted).FontSize(13)
			})
			// 退出应用：走 App.Quit，退出时的清理（系统代理、托盘）由 OnWillQuit 处理。
			ui.Row(c).Height(rowHeight).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Padding(0, 16).AlignItems(ui.Center).Children(func() {
				ui.Text(c, tr("settings.quit")).Grow(1).FontSize(13)
				if ui.Button(c, tr("settings.quit.button")).FontSize(13).Clicked() {
					mygo.App.Quit()
				}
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

// setAutoStart 开启（command 非空）或关闭（command 空）开机自启。
func setAutoStart(command string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, autoStartKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if command == "" {
		return k.DeleteValue(autoStartName)
	}
	// 路径两端加引号，避免空格被截断。
	return k.SetStringValue(autoStartName, `"`+filepath.Clean(command)+`"`)
}

// loadAutoStart 从注册表读取当前开机自启状态，启动时同步到开关。
func loadAutoStart() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, autoStartKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetStringValue(autoStartName)
	return err == nil && v != ""
}
