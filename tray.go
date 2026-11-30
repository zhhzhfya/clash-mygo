package main

import (
	"bytes"
	_ "embed"
	"image"
	"image/png"
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"golang.org/x/image/draw"
)

//go:embed resources/app.png
var appIconPNG []byte

//go:embed resources/app_on.png
var appOnIconPNG []byte

// scaledIconPNG 把内嵌图标缩放到 size×size，返回 PNG 字节。
// 系统托盘（32px）和窗口/任务栏图标（256px）共用。
func scaledIconPNG(src []byte, size int) []byte {
	img, err := png.Decode(bytes.NewReader(src))
	if err != nil {
		log.Printf("decode icon: %v", err)
		return nil
	}

	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Over, nil)

	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		log.Printf("encode icon: %v", err)
		return nil
	}
	return buf.Bytes()
}

// appIconBytes 是系统代理关闭时的普通图标（resources/app.png）。
func appIconBytes(size int) []byte { return scaledIconPNG(appIconPNG, size) }

// appOnIconBytes 是系统代理开启时的图标（resources/app_on.png）。
func appOnIconBytes(size int) []byte { return scaledIconPNG(appOnIconPNG, size) }

// stateIconBytes 按系统代理状态选图：开启用 app_on.png，关闭用 app.png。
// 界面标题栏、窗口/任务栏和托盘统一走这里，避免三处图标不一致。
func stateIconBytes(enabled bool, size int) []byte {
	if enabled {
		return appOnIconBytes(size)
	}
	return appIconBytes(size)
}

func (a *app) appStateIconBytes(size int) []byte { return stateIconBytes(a.systemProxy, size) }

// trayIconBytes 返回当前系统代理状态下应显示的托盘图标。
func (a *app) trayIconBytes() []byte { return a.appStateIconBytes(32) }

// syncTrayIcon 按系统代理状态切换托盘图标：开启用 app_on.png，关闭用 app.png。
func (a *app) syncTrayIcon() {
	if a.tray == nil {
		return // 托盘尚未创建（测试或启动早期）
	}
	if err := a.tray.SetIcon(a.trayIconBytes(), false); err != nil {
		log.Printf("tray icon: %v", err)
	}
}

// syncAppIcons 在系统代理状态变化后同步全部应用图标：
// 界面标题栏小图标、窗口/任务栏图标、托盘图标都换成同一张图。
func (a *app) syncAppIcons() {
	if img, err := ui.DecodeImage(a.appStateIconBytes(48)); err == nil {
		// 界面图片由视图线程读取，状态修改必须切回主线程。
		updateUI(func() { appIconSource = img })
	}
	if w := mainWindow(); w != nil {
		if err := w.SetIcon(a.appStateIconBytes(256)); err != nil {
			log.Printf("window icon: %v", err)
		}
	}
	a.syncTrayIcon()
}

// showWindow 显示并聚焦主窗口（托盘左键点击、托盘菜单“显示应用”用）。
// 先 Restore 取消最小化，再 Show，这样从"最小化"或"隐藏到托盘"两种状态都能恢复。
func (a *app) showWindow() {
	if w := mainWindow(); w != nil {
		w.Restore()
		w.Show()
		w.Focus()
	}
}

// buildTrayMenu 按当前状态生成托盘右键菜单：
// 显示应用 / 设置… / 分隔线 / 系统代理 / 虚拟网卡 / 分隔线 / 订阅配置子菜单 / 分隔线 / 退出。
// 系统代理和虚拟网卡是复选框项，订阅是单选组，当前档案会打勾。
func (a *app) buildTrayMenu() *mygo.Menu {
	active := a.profiles.Active
	if active == "" {
		active = localProfile
	}

	profileItems := []*mygo.MenuItem{{
		ID:      "tray.profile." + localProfile,
		Label:   profileDisplayName(localProfile),
		Type:    mygo.MenuItemRadio,
		Checked: active == localProfile,
		Click: func(*mygo.MenuItem, *mygo.Window) {
			a.switchProfile(localProfile, false)
		},
	}}
	for _, p := range a.profiles.Profiles {
		name := p.Name
		profileItems = append(profileItems, &mygo.MenuItem{
			ID:      "tray.profile." + name,
			Label:   profileDisplayName(name),
			Type:    mygo.MenuItemRadio,
			Checked: active == name,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.switchProfile(name, false)
			},
		})
	}

	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: tr("tray.show"), Click: func(*mygo.MenuItem, *mygo.Window) {
			a.showWindow()
		}},
		{Label: tr("tray.settings"), Click: func(*mygo.MenuItem, *mygo.Window) {
			a.router.Push("/settings")
			a.showWindow()
		}},
		mygo.Separator(),
		{
			ID:      "tray.systemProxy",
			Label:   tr("tray.systemProxy"),
			Type:    mygo.MenuItemCheckbox,
			Checked: a.systemProxy,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.systemProxy = !a.systemProxy
				a.applySystemProxy()
				a.syncTrayMenu()
			},
		},
		{
			ID:      "tray.tun",
			Label:   tr("tray.tun"),
			Type:    mygo.MenuItemCheckbox,
			Checked: a.tunEnabled,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.applyTUNEnable(!a.tunEnabled)
			},
		},
		mygo.Separator(),
		{
			ID:      "tray.subscriptions",
			Label:   tr("tray.subscriptions"),
			Type:    mygo.MenuItemSubmenu,
			Submenu: profileItems,
		},
		mygo.Separator(),
		{Label: tr("tray.quit"), Click: func(*mygo.MenuItem, *mygo.Window) {
			mygo.App.Quit()
		}},
	})
}

// syncTrayMenu 重建并替换托盘菜单，让勾选状态与订阅列表跟随界面变化。
// MyGo 只刷新应用/窗口菜单，托盘菜单必须显式 SetMenu，所以这里不能直接改 item 字段。
func (a *app) syncTrayMenu() {
	if a.tray == nil {
		return // 测试或托盘创建前
	}
	a.tray.SetMenu(a.buildTrayMenu())
}

// setUpTray 创建系统托盘图标和右键菜单，并接管左键点击。
func (a *app) setUpTray() {
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:      appID,
		Icon:    a.trayIconBytes(),
		ToolTip: appDisplayName,
		Menu:    a.buildTrayMenu(),
	})
	if err != nil {
		log.Printf("tray: %v", err)
		return
	}
	a.tray = tray
	// Windows 上左键点击托盘图标触发 OnClick，右键仍弹出上面的菜单。
	tray.OnClick(func() { a.showWindow() })
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { tray.Destroy() })
}
