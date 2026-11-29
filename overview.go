package main

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

func card(c *ui.Context, title string, body func()) {
	t := c.Theme()
	ui.Column(c).Gap(12).Padding(10, 16, 16, 16).Background(cardBackground(t)).Radius(t.Radius + 4).Children(func() {
		ui.Text(c, title).TextColor(t.Accent)
		body()
	})
}

func statBox(c *ui.Context, value, label string) {
	t := c.Theme()
	ui.Column(c).Gap(4).Children(func() {
		ui.Text(c, value).FontSize(20).TextColor(t.Accent)
		ui.Text(c, label).TextColor(t.TextMuted).FontSize(12)
	})
}

func (a *app) overviewPage(c *ui.Context) {
	ui.Scroll(c).Fill().Padding(12, 10, 20, 10).Gap(10).Children(func() {
		// 系统代理开关、代理模式已移至侧栏底部小卡片，这里不再重复放置。
		card(c, tr("overview.listeners"), func() {
			ui.Row(c).Gap(48).Children(func() {
				statBox(c, fmt.Sprint(a.cfg.SocksPort), tr("overview.socks"))
				statBox(c, fmt.Sprint(a.cfg.Port), tr("overview.http"))
				statBox(c, a.cfg.ExternalController, tr("overview.api"))
			})
		})

		card(c, tr("overview.traffic"), func() {
			ui.Row(c).Gap(48).Children(func() {
				statBox(c, formatBytes(a.traffic.Up), tr("overview.upload"))
				statBox(c, formatBytes(a.traffic.Down), tr("overview.download"))
				statBox(c, fmt.Sprint(a.connCount), tr("overview.connections"))
			})
		})
	})
}
