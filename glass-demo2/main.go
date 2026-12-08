// Glass 精简示例：只有标题栏（含实时透明度滑杆）和可拖动分隔条。
// 透明感来自窗口级系统毛玻璃（Transparent + VibrancyAcrylic），两侧各一块半透明面板。
//
//	go run ./glass-demo2
package main

import (
	"fmt"
	"log"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	titleBarHeight = 40
	sidebarWidth   = 240
)

var fill = s.Of(s.Width(s.Fill), s.Height(s.Fill))

type demo struct {
	width   *ui.Signal[float32]
	opacity *ui.Signal[float64]
	win     *mygo.Window
}

func main() {
	d := &demo{
		width:   ui.NewSignal[float32](sidebarWidth),
		opacity: ui.NewSignal(1.0),
	}
	mygo.App.WhenReady(func() {
		opts := mygo.WindowOptions{
			Title:          "Glass 精简示例",
			Width:          900,
			Height:         600,
			MinWidth:       600,
			MinHeight:      400,
			TitleBarStyle:  mygo.TitleBarHiddenInset,
			TitleBarHeight: titleBarHeight,
			Transparent:    true,
			Vibrancy:       mygo.VibrancyAcrylic,
			Opacity:        d.opacity.Get(),
			Content:        ui.View(d.view),
		}
		d.win = mygo.NewWindow(opts)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func (d *demo) view() {
	c := ui.Current()
	// 根元素默认画主题背景，不清掉会盖住窗口透明。
	ui.Current().Root().Style(s.Background(s.Transparent))

	// 滑杆实时改整窗透明度（下限 0.2，防拖到全透明找不到窗口）。
	ui.Watch(func() float64 { return d.opacity.Get() }, func(v, _ float64) {
		if d.win != nil {
			d.win.SetOpacity(v)
		}
	})

	ui.Column().Style(fill).Children(func() {
		// 标题栏可拖动；右侧按 TitleBar().Right 留白，避开系统按钮。
		ui.Row().Style(s.Dynamic(func() s.Attr {
			return s.Of(s.Height(titleBarHeight), s.NoShrink(true), s.Gap(10), s.Align(s.Center),
				s.Padding(0, c.TitleBar().Get().Right+20, 0, 20))
		})).DragWindow().Children(func() {
			ui.Text("Glass 精简示例").Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(s.RGB(0, 0, 0)))
			ui.Spacer()
			ui.Text("透明度").Style(s.FontSize(12), s.TextColor(s.RGBA(0, 0, 0, 0.75)))
			ui.Slider(d.opacity, 0.2, 1).Label("主窗体透明度").Style(s.Width(140))
			ui.Text(func() string { return fmt.Sprintf("%.0f%%", d.opacity.Get()*100) }).
				Style(s.FontSize(12), s.Width(34), s.TextColor(s.RGB(0, 0, 0)))
		})

		// 可拖动分隔条：左右各一块半透明面板。
		ui.Split(d.width, func() {
			pane()
		}, func() {
			pane()
		}).Reset(sidebarWidth).Limits(ui.SplitLimits{FirstMin: 160, FirstMax: 400}).
			Style(s.Grow(1), s.MinWidth(0))
	})
}

// pane 一块半透明面板，让窗口级 Acrylic 透出桌面。
func pane() {
	ui.Box().Style(fill, s.Margin(0), s.Radius(0), s.Overflow(s.Clip))
}
