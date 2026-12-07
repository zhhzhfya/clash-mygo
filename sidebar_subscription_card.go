package main

import (
	"os"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// sidebarSubscriptionCard 是流量卡片下方的当前订阅小卡片：
// 第一行订阅名 + 查看 YAML / 刷新 两个圆形图标按钮，第二行类型 + 更新时间。
// 卡片空白处点击跳到订阅页，和侧栏「订阅」项同一个路由。
func (a *app) sidebarSubscriptionCard() {
	t := ui.Current().Theme()
	// 当前订阅名在点击回调里实时读取（订阅切换后 bar 信号会更新）。
	activeName := func() string {
		if a.profiles.Active == "" {
			return localProfile
		}
		return a.profiles.Active
	}
	ui.Row().Style(s.Width(s.Fill), s.Padding(8, 8, 0, 8)).Children(func() {
		card := ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(10, 12), s.Radius(sidebarCardRadius), s.Cursor(s.CursorPointer),
			s.Background(a.navBg("/subscription")),
			sidebarCardHoverStyle()).Label("/subscription")
		sidebarSelectedBar(a, card, "/subscription")
		card.OnClick(func() {
			a.router.Push("/subscription")
			a.refresh()
		})
		card.Children(func() {
			fg := a.navTextColor("/subscription", s.Palette.Text)
			// 第一行：订阅名称 + 查看内容 / 刷新 圆形按钮。
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text(func() string {
					a.revs.bar.Get()
					return profileDisplayName(activeName())
				}).Style(s.FontSize(12), s.Grow(1), s.SingleLine(true), s.TextColor(fg))
				a.smallRoundIconButton(t, tr("sub.view.title"), iconEye, func() {
					a.openProfileView(activeName())
				}, false)
				a.smallRoundIconButton(t, tr("sub.refresh"), iconRefresh, func() {
					p, ok := findProfile(a.profiles, activeName())
					if ok && p.URL != "" {
						a.refreshSubscription(p.Name)
					} else {
						a.refresh() // 本地配置没有订阅地址，只重新读取 meow 状态
					}
				}, false)
			})
			// 第二行：订阅类型（本地/远程）+ 更新时间（多久前），跟随 bar 信号。
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				muted := a.navTextColor("/subscription", s.Palette.TextMuted)
				ui.Text(func() string {
					a.revs.bar.Get()
					p, ok := findProfile(a.profiles, activeName())
					if ok && p.URL != "" {
						return tr("sub.remote")
					}
					return tr("sub.local")
				}).Style(s.FontSize(11), s.TextColor(muted), s.Grow(1))
				ui.Text(func() string {
					a.revs.bar.Get()
					p, ok := findProfile(a.profiles, activeName())
					if !ok {
						return ""
					}
					return formatRelative(p.LastUpdated)
				}).Style(s.FontSize(11), s.TextColor(muted))
			})
		})
	})
}

// smallRoundIconButton 是订阅小卡片里的圆形图标按钮：浅灰圆底，hover 加深，小手光标。
// 卡片选中时改成淡蓝底蓝图标，浅蓝底上才协调。
func (a *app) smallRoundIconButton(_ *ui.Theme, label string, icon *ui.SVG, fn func(), selected bool) {
	// 背景/图标色响应式跟随选中态，节点本身不重建；s.Hover 只接受常量，统一用按压色。
	b := ui.ButtonBase().Label(label).Style(s.Width(22), s.Height(22), s.Align(s.Center), s.Justify(s.Center),
		s.Radius(999), s.Cursor(s.CursorPointer),
		s.Background(func() s.Color {
			if selected {
				return s.Palette.Accent.Alpha(0.18)
			}
			return s.Palette.SurfaceHover
		}),
		s.Hover(s.Background(s.Palette.SurfacePressed)))
	b.Children(func() {
		ui.Icon(icon).Style(s.FontSize(11), s.TextColor(func() s.Color {
			if selected {
				return s.Palette.Accent
			}
			return s.Palette.Text
		}))
	}).OnClick(func() {
		fn()
	})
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
	a.S(&a.subViewContent).Set(a.subViewContent)
	a.subViewOpen = true
	a.B(&a.subViewOpen).Set(true)
}

// profileViewDialog 显示当前订阅的 YAML 大文本，带一个关闭按钮。
func (a *app) profileViewDialog() {
	open := a.B(&a.subViewOpen)
	// 用 DialogBase 复刻 Dialog 外观，但把面板 MaxWidth 从 560 提到 760：
	// ui.Dialog 自带 MaxWidth(560)，装不下这里 700 宽的文本区，长文案会撑出面板。
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Align(s.Center), s.Justify(s.Center), s.Padding(24), s.Background(s.RGBA(0, 0, 0, 0.4)))
		panel.Role(ui.RoleDialog).Style(s.MinWidth(280), s.MaxWidth(760), s.Padding(20), s.Gap(12), s.Radius(12),
			s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Shadow(s.BoxShadow{Y: 12, Blur: 40, Color: s.RGBA(0, 0, 0, 0.25)}))
		ui.Column().Style(s.Width(700), s.Height(520), s.Gap(10)).Children(func() {
			ui.Text(tr("sub.view.title")).Style(s.FontSize(16), s.FontWeight(s.Bold))
			a.textArea(&a.subViewContent).ReadOnly(true).Style(s.Width(s.Fill), s.Height(s.Fill), s.Grow(1))
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
				ui.Button(tr("sub.view.close")).OnClick(func() {
					a.subViewOpen = false
					open.Set(false)
				})
			})
		})
	})
}
