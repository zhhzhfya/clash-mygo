package main

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// sidebarActive 判断当前路由是否命中卡片对应的路由。
func (a *app) sidebarActive(route string) bool {
	return a.router.Path() == route
}

// sidebarCardNavStyle 返回导航小卡片在选中/hover 状态下的背景与边框色。
// 选中态用方案 B：浅蓝底（Accent 10%）+ 淡蓝边（Accent 35%），文字/图标用 Accent 蓝；
// 未选中时白底灰边，hover 浅灰。这样 Switch 的蓝轨道在浅蓝底上仍能看清。
func sidebarCardNavStyle(t *ui.Theme, selected, hovered bool) (bg, border ui.Color) {
	if selected {
		return t.Accent.Alpha(0.10), t.Accent.Alpha(0.35)
	}
	if hovered {
		return t.SurfaceHover, t.Border
	}
	return cardBackground(t), t.Border
}

// sidebarNavTextColor 把卡片内文字/图标在选中时统一染成主题蓝（方案 B）。
func sidebarNavTextColor(t *ui.Theme, selected bool, normal ui.Color) ui.Color {
	if selected {
		return t.Accent
	}
	return normal
}

// sidebarCard 把内容包成侧栏小卡片：白底、统一灰边框、圆角 10，外围留 10px 侧栏灰底。
// 底部留 0，让连续卡片之间保持 10px 间距；最后一张流量图自己用四周 10px。
func sidebarCard(c *ui.Context, fn func()) {
	t := c.Theme()
	ui.Row(c).FillWidth().Padding(8, 8, 0, 8).Children(func() {
		ui.Column(c).FillWidth().Padding(10, 12).
			Background(cardBackground(t)).Radius(10).
			BorderWidth(1, 1, 1, 1).BorderColor(t.Border).
			Children(fn)
	})
}

// segmentedWithPointer 复刻 MyGo 内置 Segmented 的样式，但给每个 segment 加小手光标。
// 内置 Segmented 的 segment 是 clickable radio，MyGo 的光标逻辑在遍历 hover 栈时
// 遇到 clickable 且没设 cursor 的节点就 break，不会继承 Track 上的 Cursor，
// 所以只能自己用 SegmentedBase 逐个建 segment。外观、选中态、hover 与内置完全一致：
// 选中段用 pressedColor（浅色 t.Background、深色 t.SurfacePressed）+ 阴影，hover 不覆盖；
// 未选中段背景透明，hover 才显示 t.SurfaceHover。
func segmentedWithPointer(c *ui.Context, selected *int, labels ...string) ui.SegmentedParts {
	t := c.Theme()
	parts := ui.SegmentedBase(c, selected, len(labels))
	track := parts.Track
	track.AlignItems(ui.Stretch).Padding(t.Space(0.5)).Gap(t.Space(0.5)).
		Radius(t.Radius).Background(t.Surface).Border(1, t.Border)
	// segment 必须在 track.Children 里创建，才会挂到 Track 上横向排列。
	track.Children(func() {
		for i, label := range labels {
			seg := parts.Segment(i)
			seg.Padding(t.Space(1), t.Space(3)).Radius(max(t.Radius-t.Space(0.5), 0)).
				Background(ui.Color{}).TextColor(t.Text).Cursor(ui.CursorPointer)
			if i == *selected {
				// 与 MyGo 内置 pressedColor(segmentButtons) 一致。
				pressed := t.Background
				if t.Dark {
					pressed = t.SurfacePressed
				}
				seg.Background(pressed).Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.12))
			} else if seg.Hovered() {
				seg.Background(t.SurfaceHover)
			}
			seg.Children(func() {
				ui.Text(c, label).SingleLine()
			})
		}
	})
	return parts
}

// sidebarNavCard 是侧栏底部的导航小卡片：图标 + 文字，小手光标，点击跳到对应路由。
// last 为 true 时底部留 8px，作为侧栏最后一张卡片的留白。
func (a *app) sidebarNavCard(c *ui.Context, id string, icon *ui.SVG, label string, last bool) {
	t := c.Theme()
	bottom := float32(0)
	if last {
		bottom = 8
	}
	selected := a.sidebarActive(id)
	ui.Row(c).FillWidth().Padding(8, 8, bottom, 8).Children(func() {
		row := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Padding(10, 12).
			Label(id). // 唯一可访问名，避免和模式卡里的「规则」等文字重名
			Radius(10).
			BorderWidth(1, 1, 1, 1).
			Cursor(ui.CursorPointer)
		bg, border := sidebarCardNavStyle(t, selected, row.Hovered())
		row.Background(bg).BorderColor(border)
		if row.Clicked() {
			a.router.Push(id)
			a.refresh()
		}
		row.Children(func() {
			fg := sidebarNavTextColor(t, selected, t.Text)
			ui.Icon(c, icon).FontSize(16).TextColor(fg)
			ui.Text(c, label).TextColor(fg)
		})
	})
}

// sidebarProxyGroupCard 是代理组入口卡片：单行显示图标、标题和当前选中的节点。
// 点击卡片任意空白处跳到代理页；选中/hover 配色与其余导航卡一致。
func (a *app) sidebarProxyGroupCard(c *ui.Context) {
	t := c.Theme()
	selected := a.sidebarActive("/proxy")
	ui.Row(c).FillWidth().Padding(8, 8, 0, 8).Children(func() {
		card := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Padding(10, 12).
			Label("/proxy").
			Radius(10).
			BorderWidth(1, 1, 1, 1).
			Cursor(ui.CursorPointer)
		bg, border := sidebarCardNavStyle(t, selected, card.Hovered())
		card.Background(bg).BorderColor(border)
		if card.Clicked() {
			a.router.Push("/proxy")
			a.refresh()
		}
		card.Children(func() {
			fg := sidebarNavTextColor(t, selected, t.Text)
			ui.Icon(c, iconProxy).FontSize(16).TextColor(fg)
			ui.Text(c, tr("nav.proxyGroup")).TextColor(fg)
			if g, ok := currentProxyGroup(a.groups); ok {
				// 右侧容器 Grow + Justify(End)，让节点名贴卡片右边缘；名称过长时在容器内单行截断。
				ui.Row(c).Grow(1).Justify(ui.End).Children(func() {
					ui.Text(c, g.Now).FontSize(11).Label("sidebarProxyGroupNow").
						TextColor(sidebarNavTextColor(t, selected, t.TextMuted)).
						SingleLine()
				})
			}
		})
	})
}

// sidebarProxyModeCard 是代理模式小卡片：规则 / 全局 / 直连，和概览页共用同一套 meow API。
func (a *app) sidebarProxyModeCard(c *ui.Context) {
	sidebarCard(c, func() {
		modes := []string{"rule", "global", "direct"}
		labels := make([]string, len(modes))
		for i, m := range modes {
			labels[i] = tr("overview.mode." + m)
		}
		selected := 0
		switch strings.ToLower(a.cfg.Mode) {
		case "global":
			selected = 1
		case "direct":
			selected = 2
		}
		parts := segmentedWithPointer(c, &selected, labels...)
		track := parts.Track
		track.FillEqually()
		if track.Changed() {
			mode := modes[selected]
			label := tr("overview.mode." + mode)
			a.runAction(func(cl *meowClient) error { return cl.setMode(mode) }, trf("overview.modeChanged", label))
		}
	})
}

// sidebarSwitchCards 把「系统代理」和「虚拟网卡」两张开关卡排在侧栏同一行。
// 默认 250px 侧栏里两卡等宽；内边距压到 8px，中文标签和 Switch 都能放下，
// 更长的语言文案由 Text 单行截断，不会把 Switch 挤出去。
func (a *app) sidebarSwitchCards(c *ui.Context) {
	ui.Row(c).FillWidth().Padding(8, 8, 0, 8).Gap(8).Children(func() {
		a.sidebarSystemProxyCard(c)
		a.sidebarTunCard(c)
	})
}

// sidebarSystemProxyCard 是系统代理开关小卡片，和概览页共用 a.systemProxy / applySystemProxy。
// 用方案 B 浅蓝底选中态：浅蓝底上 Switch 的蓝轨道仍能看清，不像实心蓝底那样被吞掉。
func (a *app) sidebarSystemProxyCard(c *ui.Context) {
	t := c.Theme()
	selected := a.sidebarActive("/overview")
	card := ui.Row(c).Grow(1).AlignItems(ui.Center).Gap(6).Padding(8, 8).
		Label("/overview").
		Radius(10).
		BorderWidth(1, 1, 1, 1).
		Cursor(ui.CursorPointer)
	bg, border := sidebarCardNavStyle(t, selected, card.Hovered())
	card.Background(bg).BorderColor(border)
	// Switch 自己消费点击，不会冒泡到这里。
	if card.Clicked() {
		a.router.Push("/overview")
		a.refresh()
	}
	card.Children(func() {
		ui.Text(c, tr("overview.systemProxy")).Grow(1).FontSize(12).SingleLine().
			TextColor(sidebarNavTextColor(t, selected, t.Text))
		if ui.Switch(c, &a.systemProxy).Cursor(ui.CursorPointer).Shrink(0).Changed() {
			a.applySystemProxy()
		}
	})
}

// sidebarTunCard 是虚拟网卡（TUN）开关小卡片，和系统代理卡同款样式。
// 点卡片空白处进入 /tun 设置页，点 Switch 只切换内核 TUN 开关。
func (a *app) sidebarTunCard(c *ui.Context) {
	t := c.Theme()
	selected := a.sidebarActive("/tun")
	card := ui.Row(c).Grow(1).AlignItems(ui.Center).Gap(6).Padding(8, 8).
		Label("/tun").
		Radius(10).
		BorderWidth(1, 1, 1, 1).
		Cursor(ui.CursorPointer)
	bg, border := sidebarCardNavStyle(t, selected, card.Hovered())
	card.Background(bg).BorderColor(border)
	// Switch 自己消费点击，不会冒泡到这里。
	if card.Clicked() {
		a.router.Push("/tun")
		a.refresh()
	}
	card.Children(func() {
		ui.Text(c, tr("nav.tun")).Grow(1).FontSize(12).SingleLine().
			TextColor(sidebarNavTextColor(t, selected, t.Text))
		if ui.Switch(c, &a.tunEnabled).Cursor(ui.CursorPointer).Shrink(0).Changed() {
			a.applyTUNEnable(a.tunEnabled)
		}
	})
}
