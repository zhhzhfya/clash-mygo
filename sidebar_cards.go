package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// sidebarActive 判断当前路由是否命中卡片对应的路由。
func (a *app) sidebarActive(route string) bool {
	return a.router.Path() == route
}

// sidebarSelected 返回响应式读取的选中态函数：router.Path() 内部会跟踪信号，
// 用在 s.Background(func)/s.TextColor(func) 里，路由变化时属性自动更新，
// 卡片节点本身不必重建——避免每秒 ticker 重建导致的点击丢失。
func (a *app) sidebarSelected(route string) func() bool {
	return func() bool { return a.sidebarActive(route) }
}

// navBg 返回响应式背景色：选中浅蓝、否则卡片底色。
// 闭包里只读 router 信号和 Palette/LightDark 令牌；不能在构建时捕获 ui.Theme，
// 否则小太阳切换主题后侧栏卡片会停留在旧明暗。
func (a *app) navBg(route string) func() s.Color {
	return func() s.Color { return sidebarCardNavStyle(a.sidebarActive(route), false) }
}

// navTextColor 返回响应式文字/图标颜色。
func (a *app) navTextColor(route string, normal s.Color) func() s.Color {
	return func() s.Color { return sidebarNavTextColor(a.sidebarActive(route), normal) }
}

// sidebarCardRadius 是侧栏小卡片的圆角半径。选中蓝条要按这个半径上下缩进，
// 否则会从卡片圆角外侧露出来，看起来像上下各多了一截。
const sidebarCardRadius = 10

// sidebarSelectedBarPixels 是选中标识蓝条的物理像素宽度。
// 用 2/p.Scale() 换算成 DIP，保证在任何 Windows 缩放下都恰好是 2 个物理像素。
const sidebarSelectedBarPixels = 4

// sidebarCardNavStyle 返回导航小卡片的常态背景色：一律白底（主题 Background），
// 选中态不再用浅蓝底。选中标识改由左侧 2px 蓝色直角条 + 蓝色文字/图标承担。
// hover 态由 sidebarCardHoverStyle 统一处理：白底 + 阴影，让卡片浮起。
func sidebarCardNavStyle(selected, hovered bool) s.Color {
	return cardBackground()
}

// sidebarSelectedBar 在卡片左侧画一条 2 个物理像素宽的直角蓝条作为选中标识。
// 不用 BorderWidth/BorderColor 是因为 border 沿卡片圆角绘制，上下端会变成斜尖；
// Draw 在背景之后、子节点之前执行，用 radius=0 的 Fill 画直角矩形，不受圆角影响。
// 但卡片本身有圆角，蓝条必须上下各缩进一个圆角半径，不能顶到卡片外。
// 这些卡片不随 ui.Dynamic 重建，路由变化时用 Watch 主动触发重绘。
func sidebarSelectedBar(a *app, card ui.Element, route string) {
	card.Draw(func(p *ui.Painter, r ui.Rect) {
		if !a.sidebarActive(route) {
			return
		}
		inset := float32(sidebarCardRadius)
		h := r.H - 2*inset
		if h <= 0 {
			return
		}
		scale := p.Scale()
		if scale <= 0 {
			return
		}
		w := float32(sidebarSelectedBarPixels) / scale
		p.Fill(ui.Rect{X: r.X, Y: r.Y + inset, W: w, H: h}, s.Palette.Accent, 1)
	})
	ui.Watch(func() string { return a.router.Path() }, func(_, _ string) { card.Repaint() })
}

// sidebarCardHoverStyle 是左侧导航卡的 hover 态。
// 浅色：白底 + 四周柔和黑阴影，卡片从浅灰侧栏上浮起。
// 深色：只把卡片底色提亮一档，不加任何阴影——白影会向四周扩散成光晕，
// 窄亮边又显得刻意；用户确认深色下靠高亮色就够，干净利落。
// s.Hover 只接受常量属性，颜色一律走 LightDark 令牌。
func sidebarCardHoverStyle() s.Attr {
	return s.Hover(
		s.Background(hoverCardBackground),
		// 深色下阴影色透明，等于没有阴影；浅色维持原来的柔和黑影。
		s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 5, Spread: 0, Color: hoverDarkShadow}),
	)
}

// hoverCardBackground 是卡片 hover 底色：浅色仍纯白，深色提亮一档，
// 让卡片自身从近黑侧栏上“浮起”，不必靠四周发光。
var hoverCardBackground = s.LightDark(s.Palette.Background, s.RGBA(50, 50, 54, 255))

// hoverDarkShadow 是浅色主题的柔和黑影；深色下完全透明，即深色无阴影。
var hoverDarkShadow = s.LightDark(s.RGBA(0, 0, 0, 0.16), s.RGBA(0, 0, 0, 0))

// checkedShadowColor 是分段控件选中段的阴影色，比 hover 阴影更淡一档。
var checkedShadowColor = s.LightDark(s.RGBA(0, 0, 0, 0.12), s.RGBA(255, 255, 255, 0.10))

func sidebarNavTextColor(selected bool, normal s.Color) s.Color {
	if selected {
		return s.Palette.Accent
	}
	return normal
}

// sidebarCard 把内容包成侧栏小卡片：底色跟随主题、圆角 10，无边框，外围留 8px 侧栏底色。
// 底部留 0，让连续卡片之间保持 8px 间距；最后一张流量图自己用四周 8px。
func sidebarCard(fn func()) {
	ui.Row().Style(s.Width(s.Fill), s.Padding(8, 8, 0, 8)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Background(cardBackground()), s.Radius(sidebarCardRadius)).
			Children(fn)
	})
}

// segmentedWithPointer 复刻 MyGo 内置 Segmented 的样式，但给每个 segment 加小手光标。
// 内置 Segmented 的 segment 是 clickable radio，MyGo 的光标逻辑在遍历 hover 栈时
// 遇到 clickable 且没设 cursor 的节点就 break，不会继承 Track 上的 Cursor，
// 所以只能自己用 SegmentedBase 逐个建 segment。外观、选中态、hover 与内置完全一致：
// 选中段用 pressedColor（浅色 t.Background、深色 t.SurfacePressed）+ 阴影，hover 不覆盖；
// 未选中段背景透明，hover 才显示 t.SurfaceHover。
func segmentedWithPointer(selected *ui.Signal[int], onChange func(), fill bool, labels ...string) *ui.SegmentedParts {
	c := ui.Current()
	t := c.Theme()
	parts := ui.SegmentedBase(selected)
	track := parts.Group
	trackStyle := []s.Attr{s.Align(s.Stretch), s.Padding(t.Space(0.5)), s.Gap(t.Space(0.5)),
		s.Radius(t.Radius), s.Background(s.Palette.Surface)}
	if fill {
		trackStyle = append(trackStyle, s.Width(s.Fill))
	}
	track.Style(trackStyle...)
	// segment 必须在 Group.Children 里创建，才会挂到 Group 上横向排列。
	track.Children(func() {
		pressed := themeSegmentPressed
		for _, label := range labels {
			seg := parts.Segment()
			attrs := []s.Attr{
				s.Padding(t.Space(1), t.Space(3)), s.Radius(max(t.Radius-t.Space(0.5), 0)),
				s.Background(s.Color{}), s.TextColor(s.Palette.Text), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(s.Palette.SurfaceHover)),
				// 用 v1 的 state style 跟随信号，而不是构建时 Peek 一次写死：
				// 否则点击后信号变了，高亮仍留在旧段上，看起来“点不动”。
				s.Checked(s.Background(pressed),
					s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 2, Spread: 0, Color: checkedShadowColor})),
			}
			if fill {
				// 等价于 ChoiceElement.FillEqually：段宽从 0 起 Grow 等分父容器。
				attrs = append(attrs, s.Width(0), s.Grow(1), s.MaxLines(1))
			}
			seg.Style(attrs...)
			seg.Children(func() {
				ui.Text(label).Style(s.SingleLine(true))
			})
		}
	})
	// v1 的 choiceBase.choose 用 setByUser(cb.row.id, ...) 触发回调，
	// 所以 OnChange 必须挂在 Group（cb.row）上。挂在单个 Segment 上永远不会触发：
	// 信号会变，但调用方的字段写回、bumpUI 都不执行，点击看起来“点不动”。
	if onChange != nil {
		track.OnChange(onChange)
	}
	return parts
}

// sidebarNavCard 是侧栏底部的导航小卡片：图标 + 文字，小手光标，点击跳到对应路由。
// last 为 true 时底部留 8px，作为侧栏最后一张卡片的留白。
func (a *app) sidebarNavCard(id string, icon *ui.SVG, label string, last bool) {
	bottom := float32(0)
	if last {
		bottom = 8
	}
	ui.Row().Style(s.Width(s.Fill), s.Padding(8, 8, bottom, 8)).Children(func() {
		row := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(10, 12), s.Radius(sidebarCardRadius), s.Cursor(s.CursorPointer),
			s.Background(a.navBg(id)),
			sidebarCardHoverStyle()).Label(id)
		sidebarSelectedBar(a, row, id)

		row.OnClick(func() {
			a.router.Push(id)
			a.refresh()
		})
		row.Children(func() {
			fg := a.navTextColor(id, s.Palette.Text)
			ui.Icon(icon).Style(s.FontSize(16), s.TextColor(fg))
			ui.Text(label).Style(s.TextColor(fg))
		})
	})
}

// sidebarProxyGroupCard 是代理组入口卡片：单行显示图标、标题和当前选中的节点。
// 点击卡片任意空白处跳到代理页；选中/hover 配色与其余导航卡一致。
func (a *app) sidebarProxyGroupCard() {
	ui.Row().Style(s.Width(s.Fill), s.Padding(8, 8, 0, 8)).Children(func() {
		card := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(10, 12), s.Radius(sidebarCardRadius), s.Cursor(s.CursorPointer),
			s.Background(a.navBg("/proxy")),
			sidebarCardHoverStyle()).Label("/proxy")
		sidebarSelectedBar(a, card, "/proxy")

		card.OnClick(func() {
			a.router.Push("/proxy")
			a.refresh()
		})
		card.Children(func() {
			fg := a.navTextColor("/proxy", s.Palette.Text)
			ui.Icon(iconProxy).Style(s.FontSize(16), s.TextColor(fg))
			ui.Text(tr("nav.proxyGroup")).Style(s.TextColor(fg))
			// 当前节点名跟随 groupNow 信号更新（配置/切节点时 bump），不靠整卡重建。
			ui.Row().Style(s.Grow(1), s.Justify(s.End)).Children(func() {
				ui.Text(func() string {
					a.revs.bar.Get() // 群组/节点变化时 bumpBar 会触发本文本重算
					if g, ok := currentProxyGroup(a.groups); ok {
						return g.Now
					}
					return ""
				}).Style(s.FontSize(11), s.TextColor(a.navTextColor("/proxy", s.Palette.TextMuted)),
					s.SingleLine(true)).Label("sidebarProxyGroupNow")
			})
		})
	})
}

// sidebarProxyModeCard 是代理模式小卡片：规则 / 全局 / 直连，和概览页共用同一套 meow API。
func (a *app) sidebarProxyModeCard() {
	sidebarCard(func() {
		modes := []string{"rule", "global", "direct"}
		labels := make([]string, len(modes))
		for i, m := range modes {
			labels[i] = tr("overview.mode." + m)
		}
		selSig := a.modeSignal()
		segmentedWithPointer(selSig, func() {
			mode := modes[selSig.Peek()]
			label := tr("overview.mode." + mode)
			a.runAction(func(cl *meowClient) error { return cl.setMode(mode) }, trf("overview.modeChanged", label))
		}, true, labels...)
	})
}

// sidebarSwitchCards 把「系统代理」和「虚拟网卡」两张开关卡排在侧栏同一行。
// 默认 250px 侧栏里两卡等宽；内边距压到 8px，中文标签和 Switch 都能放下，
// 更长的语言文案由 Text 单行截断，不会把 Switch 挤出去。
func (a *app) sidebarSwitchCards() {
	ui.Row().Style(s.Width(s.Fill), s.Padding(8, 8, 0, 8), s.Gap(8)).Children(func() {
		a.sidebarSystemProxyCard()
		a.sidebarTunCard()
	})
}

// sidebarSystemProxyCard 是系统代理开关小卡片，和概览页共用 a.systemProxy / applySystemProxy。
// 用方案 B 浅蓝底选中态：浅蓝底上 Switch 的蓝轨道仍能看清，不像实心蓝底那样被吞掉。
func (a *app) sidebarSystemProxyCard() {
	card := ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Gap(6), s.Padding(8, 8), s.Radius(sidebarCardRadius), s.Cursor(s.CursorPointer),
		s.Background(a.navBg("/overview")),
		sidebarCardHoverStyle()).Label("/overview")
	sidebarSelectedBar(a, card, "/overview")

	// Switch 自己消费点击，不会冒泡到这里。
	card.OnClick(func() {
		a.router.Push("/overview")
		a.refresh()
	})
	card.Children(func() {
		ui.Text(tr("overview.systemProxy")).Style(s.Grow(1), s.FontSize(12), s.SingleLine(true),
			s.TextColor(a.navTextColor("/overview", s.Palette.Text)))
		a.toggle(&a.systemProxy, tr("overview.systemProxy")).Style(s.Cursor(s.CursorPointer), s.NoShrink(true)).
			OnChange(func() { a.applySystemProxy() })
	})
}

// sidebarTunCard 是虚拟网卡（TUN）开关小卡片，和系统代理卡同款样式。
// 点卡片空白处进入 /tun 设置页，点 Switch 只切换内核 TUN 开关。
func (a *app) sidebarTunCard() {
	card := ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Gap(6), s.Padding(8, 8), s.Radius(sidebarCardRadius), s.Cursor(s.CursorPointer),
		s.Background(a.navBg("/tun")),
		sidebarCardHoverStyle()).Label("/tun")
	sidebarSelectedBar(a, card, "/tun")

	// Switch 自己消费点击，不会冒泡到这里。
	card.OnClick(func() {
		a.router.Push("/tun")
		a.refresh()
	})
	card.Children(func() {
		ui.Text(tr("nav.tun")).Style(s.Grow(1), s.FontSize(12), s.SingleLine(true),
			s.TextColor(a.navTextColor("/tun", s.Palette.Text)))
		a.toggle(&a.tunEnabled, tr("nav.tun")).Style(s.Cursor(s.CursorPointer), s.NoShrink(true)).
			OnChange(func() { a.applyTUNEnable(a.tunEnabled) })
	})
}
