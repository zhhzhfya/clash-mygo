package main

import (
	"fmt"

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
func (a *app) sidebarTrafficChart(c *ui.Context) {
	t := c.Theme()
	selected := a.sidebarActive("/connections")
	// 图表外围留 10px 边距；图本身圆角 10px；小手光标，点击跳到连接页。
	// ButtonBase 是横向 Row，内部再套一个 Column，保持标题在上、曲线在下。
	ui.Row(c).FillWidth().Padding(8, 8, 0, 8).Children(func() {
		card := ui.ButtonBase(c).Label("/connections").FillWidth().Height(92).
			Padding(10, 10, 10, 10).Radius(10).
			BorderWidth(1, 1, 1, 1).
			Cursor(ui.CursorPointer)
		bg, border := sidebarCardNavStyle(t, selected, card.Hovered())
		card.Background(bg).BorderColor(border)
		if card.Children(func() {
			ui.Column(c).Fill().Gap(6).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Text(c, tr("nav.connections")).FontSize(11).TextColor(sidebarNavTextColor(t, selected, t.TextMuted))
					// 活动连接数徽标：有连接才显示，样式和原来的连接小卡片一致。
					if a.connCount > 0 {
						badgeBg, badgeFg := t.SurfaceHover, t.TextMuted
						if selected {
							badgeBg, badgeFg = t.Accent.Alpha(0.18), t.Accent
						}
						badge := ui.Row(c).Center().Padding(1, 6).Radius(9).Background(badgeBg)
						badge.Children(func() {
							ui.Text(c, fmt.Sprintf("%d", a.connCount)).FontSize(10).TextColor(badgeFg)
						})
					}
					ui.Box(c).Grow(1).Height(1)
					ui.Text(c, "↓ "+formatBytes(a.traffic.Down)+"/s").FontSize(11).TextColor(sidebarNavTextColor(t, selected, t.Success))
				})
				ui.Box(c).FillWidth().Grow(1).Draw(func(p *ui.Painter, r ui.Rect) {
					// 中位基线，给曲线一个参照；选中时改成淡蓝线。
					baseline := t.Border
					if selected {
						baseline = t.Accent.Alpha(0.35)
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
					line := func(values []float32, color ui.Color) {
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
					upload := ui.RGB(240, 150, 60)
					line(a.trafficDown, t.Success)
					line(a.trafficUp, upload)
				})
			})
		}).Clicked() {
			a.router.Push("/connections")
			a.refresh()
		}
	})
}
