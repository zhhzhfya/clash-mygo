package main

import (
	"bytes"
	_ "embed"
	"image"
	"image/png"
	"log"

	"github.com/egoist/mygo"
	"golang.org/x/image/draw"
)

//go:embed resources/app.png
var appIconPNG []byte

//go:embed resources/app-on.png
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

// appIconBytes 是系统代理关闭时的普通图标。
func appIconBytes(size int) []byte { return scaledIconPNG(appIconPNG, size) }

// appOnIconBytes 是系统代理开启时的图标。
func appOnIconBytes(size int) []byte { return scaledIconPNG(appOnIconPNG, size) }

// syncTrayIcon 按当前系统代理状态切换托盘图标：开启用 app-on，关闭用普通图标。
func (a *app) syncTrayIcon() {
	if a.tray == nil {
		return // 托盘尚未创建（测试或启动早期）
	}
	icon := appIconBytes(32)
	if a.systemProxy {
		icon = appOnIconBytes(32)
	}
	if err := a.tray.SetIcon(icon, false); err != nil {
		log.Printf("tray icon: %v", err)
	}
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

// setUpTray 创建系统托盘图标和右键菜单：
// 显示应用 / 设置… / 分隔线 / 退出（文案均由语言包提供）。
func (a *app) setUpTray() {
	icon := appIconBytes(32)
	if a.systemProxy {
		icon = appOnIconBytes(32)
	}
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:      appID,
		Icon:    icon,
		ToolTip: appDisplayName,
		Menu: mygo.NewMenu([]*mygo.MenuItem{
			{Label: tr("tray.show"), Click: func(*mygo.MenuItem, *mygo.Window) {
				a.showWindow()
			}},
			{Label: tr("tray.settings"), Click: func(*mygo.MenuItem, *mygo.Window) {
				a.router.Push("/settings")
				a.showWindow()
			}},
			mygo.Separator(),
			{Label: tr("tray.quit"), Click: func(*mygo.MenuItem, *mygo.Window) {
				mygo.App.Quit()
			}},
		}),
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
