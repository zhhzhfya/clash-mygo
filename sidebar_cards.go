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

// trLive 返回函数式文案：先读 bar 信号建立跟踪，再读 currentLang。
// 侧栏卡片只构建一次（避免轮询重建导致点击丢失），静态 tr() 在切换语言后
// 不会重算；语言切换走 bumpAll() 会 bump bar，函数式文本便随之更新。
func (a *app) trLive(key string) func() string {
	return func() string {
		a.revs.bar.Get()
		return tr(key)
	}
}

// sidebarCardRadius 是侧栏小卡片的圆角半径。选中蓝条要按这个半径上下缩进，
// 否则会从卡片圆角外侧露出来，看起来像上下各多了一截。
const sidebarCardRadius = 10

// sidebarSelectedBarPixels 是选中标识蓝条的物理像素宽度。
// 用 N/p.Scale() 换算成 DIP，保证在任何 Windows 缩放下都恰好是 N 个物理像素。
const sidebarSelectedBarPixels = 4

// sidebarCardBorderPixels 是选中卡片边框的物理像素宽度（恒定 1 物理像素）。
const sidebarCardBorderPixels = 1

// 深色主题下侧栏小卡片的选中/hover 配色：卡片底 #272f35、选中边框 #373e43（1px）。
// 浅色不动（选中底 #fcfcfc、hover 底 #e6eaef、选中边框 #e9e9e9）。
var (
	sidebarDarkCardBg     = s.Hex("#272f35")
	sidebarDarkCardBorder = s.Hex("#373e43")
)

// sidebarCardNavStyle 返回导航小卡片在给定选中/hover 状态下的背景色：
// 选中优先——浅 #fcfcfc / 深 #272f35，hover 也不改变（保持白色不动）；
// 未选中时 hover 浅 #e6eaef / 深 #272f35，常态透明露出左列背景。
// 选中标识仍由左侧蓝色直角条 + 蓝色文字/图标承担。
func sidebarCardNavStyle(selected, hovered bool) s.Color {
	if selected {
		return s.LightDark(s.Hex("#fcfcfc"), sidebarDarkCardBg)
	}
	if hovered {
		return hoverCardBackground
	}
	return s.Color{}
}

// sidebarSelectedDecor 在选中的卡片上画两样东西：左侧 4 物理像素直角蓝条 + 1 物理像素圆角边框。
// 两者都走 Draw 回调：Draw 在背景之后、子节点之前执行。
// 蓝条不用 BorderWidth/BorderColor 是因为 border 沿卡片圆角绘制，上下端会变成斜尖；
// 用 radius=0 的 Fill 画直角矩形不受圆角影响，但必须上下各缩进一个圆角半径。
// 边框不用 style.BorderWidth 是因为它按 DIP 绘制，MyGo 会 round(bw*scale) 放大到 2 物理像素；
// 这里把 1 物理像素换算成 1/scale DIP 传给 p.Border，内部再乘回 scale 恒定为 1 像素。
// 这些卡片不随 ui.Dynamic 重建，路由变化时用 Watch 主动触发重绘。
func sidebarSelectedDecor(a *app, card ui.Element, route string) {
	card.Draw(func(p *ui.Painter, r ui.Rect) {
		if !a.sidebarActive(route) {
			return
		}
		scale := p.Scale()
		if scale <= 0 {
			return
		}
		// 圆角边框：浅 #e9e9e9 / 深 #373e43，恒定 1 物理像素。
		borderW := float32(sidebarCardBorderPixels) / scale
		p.Border(r, s.LightDark(s.Hex("#e9e9e9"), sidebarDarkCardBorder), borderW, sidebarCardRadius)
		// 左侧直角蓝条，上下各缩进一个圆角半径。
		inset := float32(sidebarCardRadius)
		h := r.H - 2*inset
		if h <= 0 {
			return
		}
		w := float32(sidebarSelectedBarPixels) / scale
		p.Fill(ui.Rect{X: r.X, Y: r.Y + inset, W: w, H: h}, s.Palette.Accent, 1)
	})
	ui.Watch(func() string { return a.router.Path() }, func(_, _ string) { card.Repaint() })
}

// sidebarFixedCardDecor 画固定样式卡片的装饰：常驻 1 物理像素圆角边框 +
// 选中时左侧蓝条。与 sidebarSelectedDecor 的区别是边框不依赖选中态，始终可见。
// 用于侧栏底部连接卡片——它固定 #fcfcfc 底 + #e9e9e9 边，不参与 hover 三态。
func sidebarFixedCardDecor(a *app, card ui.Element, route string) {
	card.Draw(func(p *ui.Painter, r ui.Rect) {
		scale := p.Scale()
		if scale <= 0 {
			return
		}
		borderW := float32(sidebarCardBorderPixels) / scale
		p.Border(r, s.LightDark(s.Hex("#e9e9e9"), s.Palette.Border), borderW, sidebarCardRadius)
		if !a.sidebarActive(route) {
			return
		}
		inset := float32(sidebarCardRadius)
		h := r.H - 2*inset
		if h <= 0 {
			return
		}
		w := float32(sidebarSelectedBarPixels) / scale
		p.Fill(ui.Rect{X: r.X, Y: r.Y + inset, W: w, H: h}, s.Palette.Accent, 1)
	})
	ui.Watch(func() string { return a.router.Path() }, func(_, _ string) { card.Repaint() })
}

// navBg 返回响应式背景色函数，hover 由传入的信号驱动。
// 选中态优先于 hover：选中卡片 hover 时保持 #fcfcfc 不变。
func (a *app) navBgWithHover(route string, hover *ui.Signal[bool]) func() s.Color {
	return func() s.Color { return sidebarCardNavStyle(a.sidebarActive(route), hover.Get()) }
}

// hoverCardBackground 是未选中卡片 hover 底色：浅色 #e6eaef、深色 #272f35。
var hoverCardBackground = s.LightDark(s.Hex("#e6eaef"), sidebarDarkCardBg)

// 分段控件配色，对齐设置页主题选择器（跟随系统/浅色/深色）的外观：
// 分段控件配色（对齐参考图）：track 与未选中段同为浅 #fbfcfd / 深沿用 Surface，
// 未选中文字浅 #5b5f6d；选中段是凸起白按钮——浅白底 + 1px #dddddf 边框 + 轻阴影 +
// 近黑文字 #1f2026，深色沿用 SurfacePressed/主题色。外围大框浅 #e8e9eb / 深主题 Border。
var (
	segmentTrackBg        = s.LightDark(s.Hex("#fbfcfd"), s.Palette.Surface)
	segmentIdleBg         = s.LightDark(s.Hex("#fbfcfd"), s.Palette.Surface)
	segmentIdleText       = s.LightDark(s.Hex("#5b5f6d"), s.Palette.Text)
	segmentCheckedBg      = s.LightDark(s.Hex("#ffffff"), s.Palette.SurfacePressed)
	segmentCheckedText    = s.LightDark(s.Hex("#1f2026"), s.Palette.Text)
	segmentCheckedLine    = s.LightDark(s.Hex("#e8e9eb"), s.Palette.Border) // 外围大框
	segmentCheckedBtnLine = s.LightDark(s.Hex("#dddddf"), s.Palette.Border) // 选中段凸起边框
	segmentCheckedShadow  = s.LightDark(s.RGBA(0, 0, 0, 0.12), s.RGBA(255, 255, 255, 0.10))
)

// 侧栏列表卡选中态的文字/图标色：浅色用近黑 #232429（用户指定），
// 深色沿用 Accent 蓝保持可读——深底上 #232429 几乎看不见。
var sidebarSelectedTextColor = s.LightDark(s.Hex("#232429"), s.Palette.Accent)

func sidebarNavTextColor(selected bool, normal s.Color) s.Color {
	if selected {
		return sidebarSelectedTextColor
	}
	return normal
}

// sidebarCard 把内容包成侧栏小卡片：常态透明底、1px 边框、圆角 10，外围留 8px 侧栏底色。
// 底部留 0，让连续卡片之间保持 8px 间距；最后一张流量图自己用四周 8px。
func sidebarCard(fn func()) {
	ui.Row().Style(s.Width(s.Fill), s.Padding(8, 8, 0, 8)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Background(s.Color{}), s.Radius(sidebarCardRadius)).Children(fn)
	})
}

// segmentedWithPointer 复刻设置页主题选择器的分段样式，但给每个 segment 加小手光标。
// 内置 Segmented 的 segment 是 clickable radio，MyGo 的光标逻辑在遍历 hover 栈时
// 遇到 clickable 且没设 cursor 的节点就 break，不会继承 Track 上的 Cursor，
// 所以只能自己用 SegmentedBase 逐个建 segment。外观对齐主题选择器：
// 对齐参考图（跟随系统/浅色/深色）：track 与未选中段同色浅 #fbfcfd，外围 1 物理像素框 #e8e9eb；
// 选中段是凸起白按钮（白底 + #dddddf 边框 + 轻阴影 + 近黑字），深色沿用主题令牌。
// labels 是函数式文案：侧栏分段在切语言时要能重算（传 a.trLive(key)）。
func segmentedWithPointer(selected *ui.Signal[int], onChange func(), fill bool, labels ...func() string) *ui.SegmentedParts {
	c := ui.Current()
	t := c.Theme()
	parts := ui.SegmentedBase(selected)
	track := parts.Group
	// track 四周留白 t.Space(0.5)=2px；段间 gap 同为 0.5=2px。
	trackStyle := []s.Attr{s.Align(s.Stretch), s.Padding(t.Space(0.5)), s.Gap(t.Space(0.5)),
		s.Radius(t.Radius), s.Background(segmentTrackBg)}
	if fill {
		trackStyle = append(trackStyle, s.Width(s.Fill))
	}
	track.Style(trackStyle...)
	// 边框画在整个分段控件外围（不是每个 item）：1 物理像素，任何缩放下都是细线。
	track.Draw(func(p *ui.Painter, r ui.Rect) {
		scale := p.Scale()
		if scale <= 0 {
			return
		}
		p.Border(r, segmentCheckedLine, float32(1)/scale, t.Radius)
	})
	// segment 必须在 Group.Children 里创建，才会挂到 Group 上横向排列。
	segRadius := max(t.Radius-t.Space(0.5), 0)
	segs := make([]ui.Element, 0, len(labels))
	track.Children(func() {
		for i, label := range labels {
			seg := parts.Segment()
			segs = append(segs, seg)
			attrs := []s.Attr{
				s.Padding(t.Space(1), t.Space(3)), s.Radius(segRadius),
				s.Align(s.Center), s.Justify(s.Center), // 文字在段内水平垂直居中
				s.Background(segmentIdleBg), s.TextColor(segmentIdleText), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(s.Palette.SurfaceHover)),
				// 用 v1 的 state style 跟随信号，而不是构建时 Peek 一次写死：
				// 否则点击后信号变了，高亮仍留在旧段上，看起来“点不动”。
				// 选中段是凸起白按钮：白底 + 轻阴影 + 近黑文字（对齐参考图）。
				// 边框不用 s.BorderWidth(1)——它按 DIP 画，缩放下会被放大成 2px；
				// 改在下面的 Draw 里画 1 物理像素。
				s.Checked(s.Background(segmentCheckedBg), s.TextColor(segmentCheckedText),
					s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 2, Spread: 0, Color: segmentCheckedShadow})),
			}
			if fill {
				// 等价于 ChoiceElement.FillEqually：段宽从 0 起 Grow 等分父容器。
				attrs = append(attrs, s.Width(0), s.Grow(1), s.MaxLines(1))
			}
			seg.Style(attrs...)
			// 选中段的 1 物理像素边框：读信号动态判断，任何缩放下都是细线。
			idx := i
			seg.Draw(func(p *ui.Painter, r ui.Rect) {
				if selected.Get() != idx {
					return
				}
				scale := p.Scale()
				if scale <= 0 {
					return
				}
				p.Border(r, segmentCheckedBtnLine, float32(1)/scale, segRadius)
			})
			seg.Children(func() {
				ui.Text(label).Style(s.SingleLine(true))
			})
		}
	})
	// 选中段切换时，两个段的 Draw 都要重画（一个画上边框、一个擦掉）。
	ui.Watch(func() int { return selected.Get() }, func(_, _ int) {
		for _, seg := range segs {
			seg.Repaint()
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
// labelKey 是翻译键（不是已翻译的文案），内部用函数式文本，切换语言时自动更新。
// last 为 true 时底部留 8px，作为侧栏最后一张卡片的留白。
func (a *app) sidebarNavCard(id string, icon *ui.SVG, labelKey string, last bool) {
	bottom := float32(0)
	if last {
		bottom = 8
	}
	ui.Row().Style(s.Width(s.Fill), s.Padding(8, 8, bottom, 8)).Children(func() {
		hover := ui.NewSignal(false)
		row := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(10, 12), s.Radius(sidebarCardRadius), s.Cursor(s.CursorPointer),
			s.Background(a.navBgWithHover(id, hover))).Label(id)
		row.OnHover(func(in bool) { hover.Set(in) })
		sidebarSelectedDecor(a, row, id)

		row.OnClick(func() {
			a.router.Push(id)
			a.refresh()
		})
		row.Children(func() {
			fg := a.navTextColor(id, s.Palette.Text)
			ui.Icon(icon).Style(s.FontSize(16), s.TextColor(fg))
			ui.Text(a.trLive(labelKey)).Style(s.TextColor(fg))
		})
	})
}

// sidebarProxyGroupCard 是代理组入口卡片：单行显示图标、标题和当前选中的节点。
// 点击卡片任意空白处跳到代理页；选中/hover 配色与其余导航卡一致。
func (a *app) sidebarProxyGroupCard() {
	ui.Row().Style(s.Width(s.Fill), s.Padding(8, 8, 0, 8)).Children(func() {
		hover := ui.NewSignal(false)
		card := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(10, 12), s.Radius(sidebarCardRadius), s.Cursor(s.CursorPointer),
			s.Background(a.navBgWithHover("/proxy", hover))).Label("/proxy")
		card.OnHover(func(in bool) { hover.Set(in) })
		sidebarSelectedDecor(a, card, "/proxy")

		card.OnClick(func() {
			a.router.Push("/proxy")
			a.refresh()
		})
		card.Children(func() {
			fg := a.navTextColor("/proxy", s.Palette.Text)
			ui.Icon(iconProxy).Style(s.FontSize(16), s.TextColor(fg))
			ui.Text(a.trLive("nav.proxyGroup")).Style(s.TextColor(fg))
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
		labels := make([]func() string, len(modes))
		for i, m := range modes {
			labels[i] = a.trLive("overview.mode." + m)
		}
		selSig := a.modeSignal()
		segmentedWithPointer(selSig, func() {
			mode := modes[selSig.Peek()]
			label := tr("overview.mode." + mode)
			a.runAction(func(cl *meowClient) error { return cl.setMode(mode) }, trf("overview.modeChanged", label))
		}, true, labels...)
	})
}

// sidebarSwitchCards 把「系统代理」和「虚拟网卡」两张开关卡在侧栏竖排成两行。
// 每张卡各占满宽，卡内是「图标 + 名称 + Switch」；更长的语言文案由 Text 单行
// 截断，不会把 Switch 挤出去。
func (a *app) sidebarSwitchCards() {
	ui.Column().Style(s.Width(s.Fill), s.Padding(8, 8, 0, 8), s.Gap(8)).Children(func() {
		a.sidebarSystemProxyCard()
		a.sidebarTunCard()
	})
}

// sidebarSystemProxyCard 是系统代理开关小卡片，和概览页共用 a.systemProxy / applySystemProxy。
// 用方案 B 浅蓝底选中态：浅蓝底上 Switch 的蓝轨道仍能看清，不像实心蓝底那样被吞掉。
func (a *app) sidebarSystemProxyCard() {
	hover := ui.NewSignal(false)
	card := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(10, 12), s.Radius(sidebarCardRadius), s.Cursor(s.CursorPointer),
		s.Background(a.navBgWithHover("/overview", hover))).Label("/overview")
	card.OnHover(func(in bool) { hover.Set(in) })
	sidebarSelectedDecor(a, card, "/overview")

	// Switch 自己消费点击，不会冒泡到这里。
	card.OnClick(func() {
		a.router.Push("/overview")
		a.refresh()
	})
	card.Children(func() {
		fg := a.navTextColor("/overview", s.Palette.Text)
		ui.Icon(iconGlobe).Style(s.FontSize(16), s.TextColor(fg))
		ui.Text(a.trLive("overview.systemProxy")).Style(s.Grow(1), s.FontSize(12), s.SingleLine(true), s.TextColor(fg))
		a.toggle(&a.systemProxy, tr("overview.systemProxy")).Style(s.Cursor(s.CursorPointer), s.NoShrink(true)).
			OnChange(func() { a.applySystemProxy() })
	})
}

// sidebarTunCard 是虚拟网卡（TUN）开关小卡片，和系统代理卡同款样式。
// 点卡片空白处进入 /tun 设置页，点 Switch 只切换内核 TUN 开关。
func (a *app) sidebarTunCard() {
	hover := ui.NewSignal(false)
	card := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(10, 12), s.Radius(sidebarCardRadius), s.Cursor(s.CursorPointer),
		s.Background(a.navBgWithHover("/tun", hover))).Label("/tun")
	card.OnHover(func(in bool) { hover.Set(in) })
	sidebarSelectedDecor(a, card, "/tun")

	// Switch 自己消费点击，不会冒泡到这里。
	card.OnClick(func() {
		a.router.Push("/tun")
		a.refresh()
	})
	card.Children(func() {
		fg := a.navTextColor("/tun", s.Palette.Text)
		ui.Icon(iconNetwork).Style(s.FontSize(16), s.TextColor(fg))
		ui.Text(a.trLive("nav.tun")).Style(s.Grow(1), s.FontSize(12), s.SingleLine(true), s.TextColor(fg))
		a.toggle(&a.tunEnabled, tr("nav.tun")).Style(s.Cursor(s.CursorPointer), s.NoShrink(true)).
			OnChange(func() { a.applyTUNEnable(a.tunEnabled) })
	})
}
