package main

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func card(title string, body func()) {
	cardWithAction(title, nil, body)
}

// cardWithAction 在卡片标题行右端放一个可选操作区（如「全部刷新」按钮）。
// action 为 nil 时退化为普通 card，标题独占一行。
func cardWithAction(title string, action func(), body func()) {
	cardWithActionPad(title, action, body, s.Padding(10, 16, 16, 16))
}

// cardWithActionPad 是卡片的通用实现，padding 由调用方指定。
// 背景用 paleCardBackground()：浅色 #f9f9f9（全站右侧卡片统一），深色沿用 Surface。
func cardWithActionPad(title string, action func(), body func(), pad s.Attr) {
	cardWithActionPadBg(title, action, body, pad, paleCardBackground())
}

// paleCard 是与 card 同构的卡片，仅背景色走 paleCardBackground()（浅色 #f9f9f9）。
func paleCard(title string, body func()) {
	paleCardWithActionPad(title, nil, body, s.Padding(10, 16, 16, 16))
}

// paleCardWithActionPad 同 cardWithActionPad，但背景用 paleCardBackground()。
func paleCardWithActionPad(title string, action func(), body func(), pad s.Attr) {
	cardWithActionPadBg(title, action, body, pad, paleCardBackground())
}

// cardWithActionPadBg 是 cardWithActionPad / paleCardWithActionPad 的共享实现，背景色由调用方传入。
func cardWithActionPadBg(title string, action func(), body func(), pad s.Attr, bg s.Color) {
	c := ui.Current()
	t := c.Theme()
	ui.Column().Style(s.Gap(12), pad, s.Background(bg), s.Radius(t.Radius+4),
		s.BorderWidth(1), s.BorderColor(cardBorder())).Children(func() {
		if action == nil {
			ui.Text(title).Style(s.TextColor(s.Palette.Accent))
		} else {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(title).Style(s.TextColor(s.Palette.Accent), s.Grow(1))
				action()
			})
		}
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
					statBox(fmt.Sprint(a.cfg.MixedPort), tr("overview.mixed"))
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
