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

// appIconBytes 把内嵌的应用图标缩放到 size×size，返回 PNG 字节。
// 系统托盘（32px）和窗口/任务栏图标（256px）共用。
func appIconBytes(size int) []byte {
	src, err := png.Decode(bytes.NewReader(appIconPNG))
	if err != nil {
		log.Printf("decode tray icon: %v", err)
		return nil
	}

	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)

	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		log.Printf("encode tray icon: %v", err)
		return nil
	}
	return buf.Bytes()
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
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:      appID,
		Icon:    appIconBytes(32),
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
	// Windows 上左键点击托盘图标触发 OnClick，右键仍弹出上面的菜单。
	tray.OnClick(func() { a.showWindow() })
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { tray.Destroy() })
}
