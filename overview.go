package main

import (
	"fmt"
	"strings"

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
	t := c.Theme()
	ui.Scroll(c).Fill().Padding(12, 10, 20, 10).Gap(10).Children(func() {
		// 系统代理开关：放在 MODE 卡片上方，和 meow 的 HTTP 端口联动。
		ui.Row(c).Padding(10, 16).Background(cardBackground(t)).Radius(t.Radius + 4).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, tr("overview.systemProxy"))
			if ui.Switch(c, &a.systemProxy).Changed() {
				a.applySystemProxy()
			}
		})

		card(c, tr("overview.mode"), func() {
			ui.Row(c).Gap(8).Children(func() {
				for _, m := range []string{"rule", "global", "direct"} {
					mode := m
					label := tr("overview.mode." + mode)
					clicked := func() {
						a.runAction(func(cl *meowClient) error { return cl.setMode(mode) }, trf("overview.modeChanged", label))
					}
					if strings.EqualFold(a.cfg.Mode, mode) {
						if ui.PrimaryButton(c, label).Clicked() {
							clicked()
						}
					} else if ui.Button(c, label).Clicked() {
						clicked()
					}
				}
			})
		})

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
