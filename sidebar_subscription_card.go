package main

import (
	"os"

	"github.com/egoist/mygo/ui"
)

// sidebarSubscriptionCard 是流量卡片下方的当前订阅小卡片：
// 第一行订阅名 + 查看 YAML / 刷新 两个圆形图标按钮，第二行类型 + 更新时间。
// 卡片空白处点击跳到订阅页，和侧栏「订阅」项同一个路由。
func (a *app) sidebarSubscriptionCard(c *ui.Context) {
	t := c.Theme()
	name := a.profiles.Active
	if name == "" {
		name = localProfile
	}
	p, ok := findProfile(a.profiles, name)
	if !ok {
		p = profile{Name: name}
	}

	// 顶部留 0，和上方流量卡的底部 8px 叠加后保持统一的 8px 间距；
	// 底部留 0，让下面的导航卡片之间也保持 8px 间距。
	selected := a.sidebarActive("/subscription")
	ui.Row(c).FillWidth().Padding(8, 8, 0, 8).Children(func() {
		card := ui.Column(c).FillWidth().Gap(8).Padding(10, 12).
			Label("/subscription").
			Radius(10).
			BorderWidth(1, 1, 1, 1).
			Cursor(ui.CursorPointer)
		bg, border := sidebarCardNavStyle(t, selected, card.Hovered())
		card.Background(bg).BorderColor(border)
		if card.Clicked() {
			a.router.Push("/subscription")
			a.refresh()
		}
		card.Children(func() {
			fg := sidebarNavTextColor(t, selected, t.Text)
			// 第一行：订阅名称 + 查看内容 / 刷新 圆形按钮。
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Text(c, profileDisplayName(name)).FontSize(12).Grow(1).SingleLine().TextColor(fg)
				a.smallRoundIconButton(c, t, tr("sub.view.title"), iconEye, func() {
					a.openProfileView(name)
				}, selected)
				a.smallRoundIconButton(c, t, tr("sub.refresh"), iconRefresh, func() {
					if p.URL != "" {
						a.refreshSubscription(p.Name)
					} else {
						a.refresh() // 本地配置没有订阅地址，只重新读取 meow 状态
					}
				}, selected)
			})
			// 第二行：订阅类型（本地/远程）+ 更新时间（多久前）。
			kind := tr("sub.local")
			if p.URL != "" {
				kind = tr("sub.remote")
			}
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				muted := sidebarNavTextColor(t, selected, t.TextMuted)
				ui.Text(c, kind).FontSize(11).TextColor(muted).Grow(1)
				ui.Text(c, formatRelative(p.LastUpdated)).FontSize(11).TextColor(muted)
			})
		})
	})
}

// smallRoundIconButton 是订阅小卡片里的圆形图标按钮：浅灰圆底，hover 加深，小手光标。
// 卡片选中时改成淡蓝底蓝图标，浅蓝底上才协调。
func (a *app) smallRoundIconButton(c *ui.Context, t *ui.Theme, label string, icon *ui.SVG, fn func(), selected bool) {
	b := ui.ButtonBase(c).Label(label).Width(22).Height(22).Center().Radius(999).Cursor(ui.CursorPointer)
	switch {
	case selected:
		b.Background(t.Accent.Alpha(0.18))
	case b.Hovered():
		b.Background(t.SurfacePressed)
	default:
		b.Background(t.SurfaceHover)
	}
	if b.Children(func() {
		ui.Icon(c, icon).FontSize(11).TextColor(sidebarNavTextColor(t, selected, t.Text))
	}).Clicked() {
		fn()
	}
}

// openProfileView 读取当前档案的 YAML 并打开查看弹窗。
func (a *app) openProfileView(name string) {
	path, err := configPathFor(a.profiles, name)
	if err != nil {
		a.setStatus("sub.notFound", name)
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		a.setStatus("sub.notFound", name)
		return
	}
	a.subViewContent = string(data)
	a.subViewOpen = true
}

// profileViewDialog 显示当前订阅的 YAML 大文本，带一个关闭按钮。
func (a *app) profileViewDialog(c *ui.Context) {
	ui.Modal(c, &a.subViewOpen, func() {
		// Modal 按内容自适应尺寸，TextArea 无固定宽度时会被长文本挤成一条窄栏；
		// 固定弹窗宽高，让文本区 Fill/Grow 撑满，滚动条在框内滚动。
		ui.Column(c).Width(700).Height(520).Gap(10).Children(func() {
			ui.Text(c, tr("sub.view.title")).FontSize(16).Bold()
			ui.TextArea(c, &a.subViewContent).ReadOnly(true).Fill().Grow(1)
			ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
				if ui.Button(c, tr("sub.view.close")).Clicked() {
					a.subViewOpen = false
				}
			})
		})
	})
}
