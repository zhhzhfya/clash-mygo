package main

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func card(title string, body func()) {
	c := ui.Current()
	t := c.Theme()
	ui.Column().Style(s.Gap(12), s.Padding(10, 16, 16, 16), s.Background(cardBackground()), s.Radius(t.Radius+4)).Children(func() {
		ui.Text(title).Style(s.TextColor(s.Palette.Accent))
		body()
	})
}

func statBox(value, label string) {
	ui.Column().Style(s.Gap(4)).Children(func() {
		ui.Text(value).Style(s.FontSize(20), s.TextColor(s.Palette.Accent))
		ui.Text(label).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(12))
	})
}

func (a *app) overviewPage() {
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12, 10, 20, 10), s.Gap(10)).Children(func() {
		// MyGo 1.0 视图只构建一次：端口/流量/连接数由 ui 信号重建。
		ui.Dynamic(func() {
			a.revs.ui.Get()
			a.revs.bar.Get()
			// 系统代理开关、代理模式已移至侧栏底部小卡片，这里不再重复放置。
			card(tr("overview.listeners"), func() {
				ui.Row().Style(s.Gap(48)).Children(func() {
					statBox(fmt.Sprint(a.cfg.SocksPort), tr("overview.socks"))
					statBox(fmt.Sprint(a.cfg.Port), tr("overview.http"))
					statBox(a.cfg.ExternalController, tr("overview.api"))
				})
			})

			card(tr("overview.traffic"), func() {
				ui.Row().Style(s.Gap(48)).Children(func() {
					statBox(formatBytes(a.traffic.Up), tr("overview.upload"))
					statBox(formatBytes(a.traffic.Down), tr("overview.download"))
					statBox(fmt.Sprint(a.connCount), tr("overview.connections"))
				})
			})
		})
	})
}
