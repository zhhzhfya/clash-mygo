package main

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
)

// trafficHistorySize 是侧边栏流量图保留的采样点数：每秒一个，约覆盖一分钟。
const trafficHistorySize = 60

// pushTrafficSample 把一次 /traffic 采样追加到环形缓冲（保留最近 60 个点）。
func (a *app) pushTrafficSample(tr trafficData) {
	a.trafficUp = append(a.trafficUp, float32(tr.Up))
	a.trafficDown = append(a.trafficDown, float32(tr.Down))
	if len(a.trafficUp) > trafficHistorySize {
		a.trafficUp = a.trafficUp[len(a.trafficUp)-trafficHistorySize:]
	}
	if len(a.trafficDown) > trafficHistorySize {
		a.trafficDown = a.trafficDown[len(a.trafficDown)-trafficHistorySize:]
	}
}

// sidebarTrafficChart 在侧边栏底部画上传 / 下载速率折线图。
// 数据来自概览页同一份 /traffic 轮询结果，纵轴按当前窗口峰值自适应，
// 这样低流量时曲线也能看出起伏，而不是贴着底边一条直线。
func (a *app) sidebarTrafficChart() {
	// 图表外围留 10px 边距；图本身圆角 10px；小手光标，点击跳到连接页。
	// ButtonBase 是横向 Row，内部再套一个 Column，保持标题在上、曲线在下。
	// 不包 ui.Dynamic：节点只建一次，连接数/流量用函数式文本 + Draw 重绘更新，
	// 避免每秒 ticker 重建节点导致点击丢失。选中态用响应式属性跟随路由。
	ui.Row().Style(s.Width(s.Fill), s.Padding(8, 8, 8, 8)).Children(func() {
		// 连接卡片固定在侧栏底部：背景固定 #fcfcfc（深 #242b33），不参与 hover 三态；
		// 边框常驻 1px #e9e9e9，选中时额外画左侧蓝条。
		card := ui.ButtonBase().Label("/connections").Style(s.Width(s.Fill), s.Height(92), s.Padding(10, 10, 10, 10),
			s.Radius(sidebarCardRadius), s.Cursor(s.CursorPointer), s.Background(themeConnectionCardBg))
		sidebarFixedCardDecor(a, card, "/connections")
		card.Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(6)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Text(a.trLive("nav.connections")).Style(s.FontSize(11),
						s.TextColor(a.navTextColor("/connections", s.Palette.TextMuted)))
					// 活动连接数徽标：函数式文本跟随 stats 信号，数量变化立即更新。
					countText := func() string {
						a.revs.stats.Get()
						return strconv.Itoa(a.connCount)
					}
					countVisible := func() bool {
						a.revs.stats.Get()
						return a.connCount > 0
					}
					ui.Show(countVisible, func() {
						badge := ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Padding(1, 6),
							s.Radius(9), s.Background(func() s.Color {
								if a.sidebarActive("/connections") {
									return s.Palette.Accent.Alpha(0.18)
								}
								return s.Palette.SurfaceHover
							}))
						badge.Children(func() {
							ui.Text(countText).Style(s.FontSize(10), s.TextColor(a.navTextColor("/connections", s.Palette.TextMuted)))
						})
					})
					ui.Box().Style(s.Grow(1), s.Height(1))
					ui.Text(func() string {
						a.revs.stats.Get()
						return "↓ " + formatBytes(a.traffic.Down) + "/s"
					}).Style(s.FontSize(11), s.TextColor(a.navTextColor("/connections", s.Palette.Success)))
				})
				chartBox := ui.Box().Style(s.Width(s.Fill), s.Grow(1))
				chartBox.Draw(func(p *ui.Painter, r ui.Rect) {
					// 中位基线，给曲线一个参照；选中时改成淡蓝线。
					baseline := s.Palette.Border
					if a.sidebarActive("/connections") {
						baseline = s.Palette.Accent.Alpha(0.35)
					}
					p.Line(r.X, r.Y+r.H/2, r.X+r.W, r.Y+r.H/2, 1, baseline)

					n := len(a.trafficUp)
					if n < 2 {
						return
					}
					// 纵轴上限取当前窗口内两条曲线的峰值，至少 1KB/s 避免除零。
					max := float32(1024)
					for i := 0; i < n; i++ {
						if a.trafficUp[i] > max {
							max = a.trafficUp[i]
						}
						if a.trafficDown[i] > max {
							max = a.trafficDown[i]
						}
					}
					line := func(values []float32, color s.Color) {
						pts := make([][2]float32, 0, n)
						for i, v := range values {
							pts = append(pts, [2]float32{
								chart.X(r, float32(i)/float32(n-1)),
								chart.Y(r, v/max),
							})
						}
						p.Clip(r, 0, func() {
							p.StrokePolyline(pts, 1.5, color)
						})
					}
					upload := s.RGB(240, 150, 60)
					line(a.trafficDown, s.Palette.Success)
					line(a.trafficUp, upload)
				})
				// 每秒流量更新只重绘曲线，不重建卡片节点。
				ui.Watch(func() uint64 { return a.revs.stats.Get() }, func(_, _ uint64) { chartBox.Repaint() })
			})
		}).OnClick(func() {
			a.router.Push("/connections")
			a.refresh()
		})
	})
}
