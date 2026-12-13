package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 启动后的静默版本检查要在 5 秒左右触发，不能拖到分钟级。
func TestStartupUpdateCheckDelay(t *testing.T) {
	if startupUpdateCheckDelay != 5*time.Second {
		t.Errorf("startup update check delay = %v, want 5s", startupUpdateCheckDelay)
	}
}

// 侧栏卡片只构建一次（避免轮询重建导致点击丢失），文案必须函数化跟随语言切换。
// 中文启动后切到英文，侧栏的分组/规则/内核/设置/订阅/连接/代理模式都应变英文。
func TestSidebarTextFollowsLanguage(t *testing.T) {
	old := currentLang
	currentLang = langSimplified
	defer func() { currentLang = old }()

	a := &app{
		router:       ui.NewRouter("/proxy"),
		sidebarWidth: 250,
		language:     languageOptions[0],
	}
	tt := ui.NewTester(a.view, 1000, 760)
	tt.Frame()
	// 先确认中文态。
	for _, s := range []string{"分组", "规则", "内核", "设置", "订阅", "连接"} {
		if !tt.HasText(s) {
			t.Fatalf("initial Chinese UI missing %q, texts %q", s, tt.Texts())
		}
	}
	// 切英文并 bumpAll（语言下拉回调所做的）。
	currentLang = langEnglish
	a.language = languageOptions[1]
	a.bumpAll()
	tt.Frame()
	for _, s := range []string{"Groups", "Rules", "Kernel", "Settings", "Subscriptions", "Connections", "Rule", "Global", "Direct"} {
		if !tt.HasText(s) {
			t.Errorf("after switching to English, missing %q, texts %q", s, tt.Texts())
		}
	}
}

// 边框覆盖只改 Border，且浅/深两套色都比 MyGo 默认色更接近各自背景。
func TestSoftBorderTheme(t *testing.T) {
	base := ui.LightTheme()
	got := softBorderTheme(base)
	if got == base {
		t.Fatal("softBorderTheme must return a copy")
	}
	if want := style.Hex("#dcdce0"); got.Border != want {
		t.Errorf("light border = %v, want %v", got.Border, want)
	}
	// 输入框/下拉框/普通按钮底色：浅色 #f4f4f5 → 近白 #fcfcfc。
	if want := style.Hex("#fcfcfc"); got.Surface != want {
		t.Errorf("light surface = %v, want %v", got.Surface, want)
	}
	// tooltip/toast 气泡：跟随界面明暗，浅色白底黑字（非 MyGo 默认反色）。
	if want := style.Hex("#ffffff"); got.Inverse != want {
		t.Errorf("light inverse = %v, want %v", got.Inverse, want)
	}
	if want := style.Hex("#232429"); got.InverseText != want {
		t.Errorf("light inverseText = %v, want %v", got.InverseText, want)
	}
	if got.Background != base.Background || got.Text != base.Text || got.Dark != base.Dark {
		t.Error("softBorderTheme changed unrelated fields")
	}
	if base.Border != style.Hex("#d9d9de") || base.Surface != style.Hex("#f4f4f5") {
		t.Error("base theme mutated")
	}

	darkBase := ui.DarkTheme()
	dark := softBorderTheme(darkBase)
	if want := style.Hex("#303034"); dark.Border != want {
		t.Errorf("dark border = %v, want %v", dark.Border, want)
	}
	// 深色 Surface 不动，输入框在深色下仍是原来的深灰。
	if dark.Surface != darkBase.Surface {
		t.Errorf("dark surface changed: got %v, want %v", dark.Surface, darkBase.Surface)
	}
	// 深色气泡：深底浅字。
	if want := style.Hex("#2b333b"); dark.Inverse != want {
		t.Errorf("dark inverse = %v, want %v", dark.Inverse, want)
	}
	if want := style.Hex("#e8eaed"); dark.InverseText != want {
		t.Errorf("dark inverseText = %v, want %v", dark.InverseText, want)
	}
	if !dark.Dark {
		t.Error("dark theme lost Dark flag")
	}
}

// 订阅档案卡底色纯白，不跟随 Palette.Surface 变化；容器是蓝白 #f7f9fd。
func TestNodeCardBackgroundStaysGray(t *testing.T) {
	if got, want := nodeCardBackground(), style.LightDark(style.Hex("#ffffff"), style.Palette.Background); got != want {
		t.Errorf("nodeCardBackground = %v, want %v", got, want)
	}
	if got, want := themeSubscriptionCardBg, style.LightDark(style.Hex("#f7f9fd"), style.Palette.Surface); got != want {
		t.Errorf("subscription card container bg = %v, want %v", got, want)
	}
	if themeSubscriptionCardBg == paleCardBackground() {
		t.Error("subscription container bg must differ from global pale card bg")
	}
	// 搜索胶囊条浅色也改近白，深色仍是 SurfaceHover。
	if got, want := themeSearchBarBg, style.LightDark(style.Hex("#fcfcfc"), style.Palette.SurfaceHover); got != want {
		t.Errorf("themeSearchBarBg = %v, want %v", got, want)
	}
}

// shellBackground 是标题栏/状态栏/左右列共用的背景：浅色固定 #eff4f9、
// 深色固定 #1a2129，四处用同一函数，避免主题间出现色块断层。
func TestShellBackground(t *testing.T) {
	want := style.LightDark(style.Hex("#eff4f9"), style.Hex("#1a2129"))
	if got := shellBackground(); got != want {
		t.Errorf("shellBackground = %v, want %v", got, want)
	}
}

// paleCardBackground 是右侧页面卡片统一色：浅色 #f9f9f9，深色仍是 Surface；
// 与保留给成员选择框等内层控件的纯白 cardBackground() 区分开。
func TestPaleCardBackground(t *testing.T) {
	want := style.LightDark(style.Hex("#f9f9f9"), style.Palette.Surface)
	if got := paleCardBackground(); got != want {
		t.Errorf("paleCardBackground = %v, want %v", got, want)
	}
	if paleCardBackground() == cardBackground() {
		t.Error("pale card must differ from plain white card in light theme")
	}
}

// 侧栏小卡片三态配色：hover 浅 #e6eaef / 深 #272f35；
// 选中浅 #fcfcfc / 深 #272f35；选中边框浅 #e9e9e9 / 深 #373e43（1 物理像素）。
func TestSidebarCardPalette(t *testing.T) {
	wantHover := style.LightDark(style.Hex("#e6eaef"), style.Hex("#272f35"))
	if got := hoverCardBackground; got != wantHover {
		t.Errorf("hover background = %v, want %v", got, wantHover)
	}
	wantSelected := style.LightDark(style.Hex("#fcfcfc"), style.Hex("#272f35"))
	if got := sidebarCardNavStyle(true, false); got != wantSelected {
		t.Errorf("selected background = %v, want %v", got, wantSelected)
	}
	if got := sidebarDarkCardBg; got != (style.Hex("#272f35")) {
		t.Errorf("dark card bg = %v, want #272f35", got)
	}
	if got := sidebarDarkCardBorder; got != (style.Hex("#373e43")) {
		t.Errorf("dark card border = %v, want #373e43", got)
	}
	if got := sidebarCardNavStyle(false, false); got != (style.Color{}) {
		t.Errorf("unselected background = %v, want transparent", got)
	}
	// 选中态文字/图标色：浅 #232429，深沿用 Accent 蓝。
	wantText := style.LightDark(style.Hex("#232429"), style.Palette.Accent)
	if got := sidebarNavTextColor(true, style.Palette.Text); got != wantText {
		t.Errorf("selected text color = %v, want %v", got, wantText)
	}
	// 未选中态仍用传入的正常色，不受影响。
	if got := sidebarNavTextColor(false, style.Palette.Text); got != style.Palette.Text {
		t.Errorf("unselected text color = %v, want Palette.Text", got)
	}
}

// 小圆按钮常态背景：浅色统一 #fcfcfc；深色保持原样——
// 有底的圆按钮仍是 SurfaceHover，原透明的角标按钮仍透明。
// hover 背景：浅色统一加深灰蓝 #e5eaf1（hover 反馈明显）；深色各自沿用原 hover 色。
func TestSmallRoundButtonPalette(t *testing.T) {
	wantRound := style.LightDark(style.Hex("#fcfcfc"), style.Palette.SurfaceHover)
	if themeRoundButtonBg != wantRound {
		t.Errorf("round button bg = %v, want %v", themeRoundButtonBg, wantRound)
	}
	wantGhost := style.LightDark(style.Hex("#fcfcfc"), style.Transparent)
	if themeGhostButtonBg != wantGhost {
		t.Errorf("ghost button bg = %v, want %v", themeGhostButtonBg, wantGhost)
	}
	wantRoundHover := style.LightDark(style.Hex("#e5eaf1"), style.Palette.SurfacePressed)
	if themeRoundButtonHoverBg != wantRoundHover {
		t.Errorf("round button hover bg = %v, want %v", themeRoundButtonHoverBg, wantRoundHover)
	}
	wantGhostHover := style.LightDark(style.Hex("#e5eaf1"), style.Palette.SurfaceHover)
	if themeGhostButtonHoverBg != wantGhostHover {
		t.Errorf("ghost button hover bg = %v, want %v", themeGhostButtonHoverBg, wantGhostHover)
	}
	// 底部连接卡片固定 #fcfcfc / 深 #242b33。
	wantConn := style.LightDark(style.Hex("#fcfcfc"), style.Hex("#242b33"))
	if themeConnectionCardBg != wantConn {
		t.Errorf("connections card bg = %v, want %v", themeConnectionCardBg, wantConn)
	}
	// 代理节点卡：常态纯白 #ffffff/#d5d6d8，选中 #dae8f5/#0067c0。
	wantNodeBg := style.LightDark(style.Hex("#ffffff"), style.Palette.Background)
	if themeProxyNodeBg != wantNodeBg {
		t.Errorf("proxy node bg = %v, want %v", themeProxyNodeBg, wantNodeBg)
	}
	// 整卡 hover 用淡灰 #f5f7f9，不能退回厚重的 SurfaceHover(#e9e9ec)。
	wantNodeHoverBg := style.LightDark(style.Hex("#f5f7f9"), style.Palette.SurfaceHover)
	if themeProxyNodeHoverBg != wantNodeHoverBg {
		t.Errorf("proxy node hover bg = %v, want %v", themeProxyNodeHoverBg, wantNodeHoverBg)
	}
	wantNodeSelBg := style.LightDark(style.Hex("#dae8f5"), style.Palette.Accent.Alpha(0.10))
	if themeProxyNodeSelectedBg != wantNodeSelBg {
		t.Errorf("proxy node selected bg = %v, want %v", themeProxyNodeSelectedBg, wantNodeSelBg)
	}
	wantNodeBorder := style.LightDark(style.Hex("#d5d6d8"), style.Color{})
	if themeProxyNodeBorder != wantNodeBorder {
		t.Errorf("proxy node border = %v, want %v", themeProxyNodeBorder, wantNodeBorder)
	}
	wantNodeSelBorder := style.LightDark(style.Hex("#0067c0"), style.Color{})
	if themeProxyNodeSelBorder != wantNodeSelBorder {
		t.Errorf("proxy node selected border = %v, want %v", themeProxyNodeSelBorder, wantNodeSelBorder)
	}
	// 代理组容器 #f7f9fd（蓝白）且不污染全站 paleCard 令牌。
	wantGroupBg := style.LightDark(style.Hex("#f7f9fd"), style.Palette.Surface)
	if got := proxyGroupBackground(); got != wantGroupBg {
		t.Errorf("proxy group bg = %v, want %v", got, wantGroupBg)
	}
	if proxyGroupBackground() == paleCardBackground() {
		t.Error("proxy group bg must differ from global pale card bg")
	}
}

// 分段控件配色对齐参考图：track 与未选中段同浅 #fbfcfd + 灰字 #5b5f6d，
// 选中段凸起白按钮（白底 + #dddddf 边框 + 近黑字 #1f2026 + 轻阴影），外围框 #e8e9eb；深色沿用主题令牌。
func TestSegmentPalette(t *testing.T) {
	wantTrack := style.LightDark(style.Hex("#fbfcfd"), style.Palette.Surface)
	if segmentTrackBg != wantTrack {
		t.Errorf("segmentTrackBg = %v, want %v", segmentTrackBg, wantTrack)
	}
	wantIdle := style.LightDark(style.Hex("#fbfcfd"), style.Palette.Surface)
	if segmentIdleBg != wantIdle {
		t.Errorf("segmentIdleBg = %v, want %v", segmentIdleBg, wantIdle)
	}
	wantIdleText := style.LightDark(style.Hex("#5b5f6d"), style.Palette.Text)
	if segmentIdleText != wantIdleText {
		t.Errorf("segmentIdleText = %v, want %v", segmentIdleText, wantIdleText)
	}
	wantChecked := style.LightDark(style.Hex("#ffffff"), style.Palette.SurfacePressed)
	if segmentCheckedBg != wantChecked {
		t.Errorf("segmentCheckedBg = %v, want %v", segmentCheckedBg, wantChecked)
	}
	wantLine := style.LightDark(style.Hex("#e8e9eb"), style.Palette.Border)
	if segmentCheckedLine != wantLine {
		t.Errorf("segmentCheckedLine = %v, want %v", segmentCheckedLine, wantLine)
	}
	wantCheckedText := style.LightDark(style.Hex("#1f2026"), style.Palette.Text)
	if segmentCheckedText != wantCheckedText {
		t.Errorf("segmentCheckedText = %v, want %v", segmentCheckedText, wantCheckedText)
	}
	wantBtnLine := style.LightDark(style.Hex("#dddddf"), style.Palette.Border)
	if segmentCheckedBtnLine != wantBtnLine {
		t.Errorf("segmentCheckedBtnLine = %v, want %v", segmentCheckedBtnLine, wantBtnLine)
	}
}

// cardBorder 是白卡片 1px 边框：浅色 #e6e6e6，深色沿用主题 Border。
func TestCardBorder(t *testing.T) {
	want := style.LightDark(style.Hex("#e6e6e6"), style.Palette.Border)
	if got := cardBorder(); got != want {
		t.Errorf("cardBorder = %v, want %v", got, want)
	}
}

// 侧栏卡片在视图构建时只建一次，不能把 ui.Theme 捕获进背景色，
// 否则从浅色切到深色后卡片仍是白色，文字却变成浅色。
func TestSidebarCardsFollowThemeSwitch(t *testing.T) {
	old := currentLang
	currentLang = langSimplified
	defer func() { currentLang = old }()

	a := &app{
		router:       ui.NewRouter(defaultRoute),
		sidebarWidth: 250,
		language:     languageOptions[0],
	}
	tt := ui.NewTester(a.view, 1100, 760)

	brightnessAt := func(name string) int {
		info, ok := tt.AccessNamed(name)
		if !ok {
			t.Fatalf("card %q not found", name)
		}
		// 取卡片顶部中间，避开文字与圆角。
		x := int(info.Bounds.X + info.Bounds.W/2)
		y := int(info.Bounds.Y + 4)
		r, g, b, _ := tt.Image().At(x, y).RGBA()
		return int((r+g+b)/3) >> 8
	}

	for _, name := range []string{"/settings", "/subscription", "/proxy"} {
		if got := brightnessAt(name); got < 200 {
			t.Errorf("card %q before switch = %d, want light", name, got)
		}
	}

	tt.SetDark(true)
	for _, name := range []string{"/settings", "/subscription", "/proxy"} {
		if got := brightnessAt(name); got > 100 {
			t.Errorf("card %q after switch = %d, want dark", name, got)
		}
	}
}

// 侧栏卡片常态透明：卡片内部底色应等于左列背景色（靠 1px 边框区分边界），
// 且明暗切换时两者都跟随主题，不会出现卡片滞留旧底色。
func TestSidebarCardsTransparentOverColumn(t *testing.T) {
	old := currentLang
	currentLang = langSimplified
	defer func() { currentLang = old }()

	a := &app{
		router:       ui.NewRouter(defaultRoute),
		sidebarWidth: 250,
		language:     languageOptions[0],
	}
	tt := ui.NewTester(a.view, 1100, 760)

	check := func(label string) {
		t.Helper()
		info, ok := tt.AccessNamed("/settings")
		if !ok {
			t.Fatalf("%s: settings nav card not found", label)
		}
		img := tt.Image()
		px := func(x, y int) int {
			r, g, b, _ := img.At(x, y).RGBA()
			return int((r+g+b)/3) >> 8
		}
		// 卡片左侧 padding 区露出的是左列背景；卡片内部顶部避开文字与边框。
		column := px(int(info.Bounds.X)-4, int(info.Bounds.Y)+6)
		card := px(int(info.Bounds.X+info.Bounds.W/2), int(info.Bounds.Y)+6)
		if column != card {
			t.Errorf("%s: sidebar card should be transparent over column, but column=%d card=%d", label, column, card)
		}
	}
	check("light")
	tt.SetDark(true)
	check("dark")
}

// 深色主题下 Split 分隔条不能过亮。
// 边框色对背景的亮度差应与浅色主题相当（约 23~24 阶），之前按旧背景
// #27272a 调的 #3a3a40 在新背景 #18181b 上亮 34 阶，显得很突兀。
// 标题栏底边、状态栏顶边已按要求去掉，不再断言。
func TestDarkBorderLinesNotTooBright(t *testing.T) {
	old := currentLang
	currentLang = langSimplified
	defer func() { currentLang = old }()

	a := &app{
		router:       ui.NewRouter(defaultRoute),
		sidebarWidth: 250,
		language:     languageOptions[0],
	}
	tt := ui.NewTester(a.view, 1000, 760)
	tt.SetDark(true)
	img := tt.Image()
	lum := func(x, y int) int {
		r, g, b, _ := img.At(x, y).RGBA()
		return int((r+g+b)/3) >> 8
	}
	// Split 分隔条在 x=250（sidebarWidth=250），取相邻背景像素作对比。
	for _, tc := range []struct {
		name     string
		line, bg image.Point
	}{
		{"splitter", image.Pt(250, 400), image.Pt(247, 400)},
	} {
		delta := lum(tc.line.X, tc.line.Y) - lum(tc.bg.X, tc.bg.Y)
		if delta < 12 || delta > 30 {
			t.Errorf("%s: border is %d brighter than background, want 12~30", tc.name, delta)
		}
	}
}

// 托盘图标应是合法 PNG，且系统代理开/关使用两张不同的图。
func TestTrayIcon(t *testing.T) {
	off := appIconBytes(32)
	on := appOnIconBytes(32)
	if len(off) == 0 || len(on) == 0 {
		t.Fatal("tray icon bytes empty")
	}
	if bytes.Equal(off, on) {
		t.Error("system proxy on/off tray icons are identical")
	}
	for name, b := range map[string][]byte{"off": off, "on": on} {
		img, err := png.Decode(bytes.NewReader(b))
		if err != nil {
			t.Fatalf("%s tray icon is not a valid PNG: %v", name, err)
		}
		if w, h := img.Bounds().Dx(), img.Bounds().Dy(); w != 32 || h != 32 {
			t.Errorf("%s tray icon size = %dx%d, want 32x32", name, w, h)
		}
	}
	a := &app{systemProxy: true}
	if !bytes.Equal(a.trayIconBytes(), on) {
		t.Error("enabled system proxy must use app_on.png")
	}
	a.systemProxy = false
	if !bytes.Equal(a.trayIconBytes(), off) {
		t.Error("disabled system proxy must use app.png")
	}
	// 界面/窗口/任务栏图标与托盘统一选图：开启用 app_on，关用 app。
	for _, size := range []int{48, 256} {
		if !bytes.Equal(stateIconBytes(true, size), appOnIconBytes(size)) {
			t.Errorf("enabled system proxy must use app_on.png at %dpx", size)
		}
		if !bytes.Equal(stateIconBytes(false, size), appIconBytes(size)) {
			t.Errorf("disabled system proxy must use app.png at %dpx", size)
		}
	}
	// 窗口/任务栏图标应是合法 PNG，且尺寸为 256×256。
	wb := stateIconBytes(true, 256)
	if len(wb) == 0 {
		t.Fatal("stateIconBytes(true, 256) returned empty")
	}
	wimg, err := png.Decode(bytes.NewReader(wb))
	if err != nil {
		t.Fatalf("window icon is not a valid PNG: %v", err)
	}
	if w, h := wimg.Bounds().Dx(), wimg.Bounds().Dy(); w != 256 || h != 256 {
		t.Errorf("window icon size = %dx%d, want 256x256", w, h)
	}
	// 测试环境没有窗口/托盘，状态同步不能 panic。
	a.syncAppIcons()
}

// 视图测试无需真正打开窗口即可运行，也不依赖 meow 正在运行。
func TestPages(t *testing.T) {
	// 显式设为简体中文，避免受其他测试执行顺序影响。
	old := currentLang
	currentLang = langSimplified
	defer func() { currentLang = old }()

	a := &app{
		router:       ui.NewRouter("/overview"),
		sidebarWidth: 250,
		groupType:    "select",
		ruleType:     "DOMAIN",
		ruleTarget:   "DIRECT",
		language:     languageOptions[0],
	}
	tt := ui.NewTester(a.view, 1100, 760)
	for _, label := range []string{"概览", "代理", "订阅", "代理组", "分组", "规则", "连接", "内核", "虚拟网卡", "设置"} {
		if !tt.HasText(label) {
			t.Errorf("missing nav label %q, texts %q", label, tt.Texts())
		}
	}
	for _, label := range []string{"监听端口", "流量"} {
		if !tt.HasText(label) {
			t.Errorf("overview missing %q, texts %q", label, tt.Texts())
		}
	}
	// 侧栏模式按钮必须横向排列（三个 segment 同一行、x 递增），不能竖排。
	if rule, ok := tt.AccessNamed("规则"); ok {
		both := []ui.AccessInfo{rule}
		for _, label := range []string{"全局", "直连"} {
			if seg, ok := tt.AccessNamed(label); ok {
				both = append(both, seg)
			}
		}
		if len(both) == 3 {
			for i := 1; i < len(both); i++ {
				if both[i].Bounds.X <= both[i-1].Bounds.X || both[i].Bounds.Y != both[i-1].Bounds.Y {
					t.Errorf("mode segments not in one horizontal row: %+v", both)
					break
				}
			}
		}
		// 每个 segment 都应显示小手光标（seg 是 clickable radio，不设 cursor 就会被父级截断）。
		for _, seg := range both {
			tt.MoveTo(ui.Point{X: seg.Bounds.X + seg.Bounds.W/2, Y: seg.Bounds.Y + seg.Bounds.H/2})
			if cur := tt.Cursor(); cur != style.CursorPointer {
				t.Errorf("cursor over %q = %v, want pointer", seg.Name, cur)
			}
		}
	}

	// 系统代理与虚拟网卡两张开关卡应竖排成两行（系统代理在上），各占满宽。
	proxyCard, proxyOK := tt.AccessNamed("/overview")
	tunCard, tunOK := tt.AccessNamed("/tun")
	if !proxyOK || !tunOK {
		t.Errorf("switch cards not accessible: system=%v tun=%v, texts %q", proxyOK, tunOK, tt.Texts())
	} else {
		if proxyCard.Bounds.Y >= tunCard.Bounds.Y {
			t.Errorf("switch cards not stacked in two rows: system %+v, tun %+v", proxyCard.Bounds, tunCard.Bounds)
		}
		if proxyCard.Bounds.X != tunCard.Bounds.X {
			t.Errorf("switch cards not left-aligned: system %+v, tun %+v", proxyCard.Bounds, tunCard.Bounds)
		}
		if proxyCard.Bounds.W < 180 || tunCard.Bounds.W < 180 {
			t.Errorf("switch cards not full width: system %.1f, tun %.1f", proxyCard.Bounds.W, tunCard.Bounds.W)
		}
	}

	// 连接卡片固定在侧栏最底部：其纵向位置必须低于最后一张导航卡（设置）。
	if conn, ok := tt.AccessNamed("/connections"); ok {
		if settings, ok := tt.AccessNamed("/settings"); ok {
			if conn.Bounds.Y <= settings.Bounds.Y {
				t.Errorf("connections card not at sidebar bottom: conn y=%.0f, settings y=%.0f",
					conn.Bounds.Y, settings.Bounds.Y)
			}
		}
	}

	// 自绘标题栏：三个窗口控制按钮可访问。
	for _, label := range []string{"最小化", "最大化", "关闭"} {
		if _, ok := tt.AccessNamed(label); !ok {
			t.Errorf("title bar button %q not accessible", label)
		}
	}
	// 流量卡现在跳连接页；代理页改由侧栏「代理组」卡片进入（Label 为路由 id /proxy）。
	if err := tt.Click("/proxy"); err != nil {
		t.Fatal(err)
	}
	if got := a.router.Path(); got != "/proxy" {
		t.Errorf("router path %q after clicking 代理组", got)
	}
	if !tt.HasText("暂无代理组，请先在“订阅”中添加订阅或在“分组”中创建。") {
		t.Errorf("proxy page not built, texts %q", tt.Texts())
	}

	// 代理节点卡片应显示类型、udp 标签与延迟数字，并可触发测速。
	a.groups = []proxyGroup{{Name: "测试组", Type: "select", Proxies: []string{"节点 A"}, Now: "节点 A"}}
	a.proxies = map[string]proxyInfo{
		"节点 A": {Name: "节点 A", Type: "URLTest", UDP: true, Delay: 84},
	}
	// MyGo 1.0 是保留式 UI：测试里直接改字段后要触发信号重建，不能再靠每帧重建。
	a.bumpAll()
	tt.Frame()
	if err := tt.Click("代理"); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"节点 A", "URLTest", "udp", "84"} {
		if !tt.HasText(s) {
			t.Errorf("proxy node missing %q, texts %q", s, tt.Texts())
		}
	}
	// 侧栏代理组卡片的当前节点应贴右边缘，和「代理组」标题同一行。
	card, cardOK := tt.AccessNamed("/proxy")
	now, nowOK := tt.AccessNamed("sidebarProxyGroupNow")
	if !cardOK || !nowOK {
		t.Errorf("sidebar proxy group now not accessible: card=%v now=%v, texts %q", cardOK, nowOK, tt.Texts())
	} else {
		cardRight := card.Bounds.X + card.Bounds.W
		nowRight := now.Bounds.X + now.Bounds.W
		if nowRight < cardRight-24 || nowRight > cardRight-4 {
			t.Errorf("current node not right-aligned: node right %.1f, card right %.1f", nowRight, cardRight)
		}
		if now.Bounds.Y != card.Bounds.Y {
			// 允许不同字号带来的微小基线差异，用中心点比较更稳。
			nowMid, cardMid := now.Bounds.Y+now.Bounds.H/2, card.Bounds.Y+card.Bounds.H/2
			if nowMid-cardMid > 4 || cardMid-nowMid > 4 {
				t.Errorf("current node not on the same row: node %+v, card %+v", now.Bounds, card.Bounds)
			}
		}
	}
	// 侧栏「虚拟网卡」卡片应进入 TUN 页。卡片中心是 Switch，点在文字一侧避免被开关吃掉。
	tunRect, ok := tt.Find("/tun")
	if !ok {
		t.Fatal("tun card not found")
	}
	tt.ClickAt(ui.Point{X: tunRect.X + 12, Y: tunRect.Y + 10})
	if got := a.router.Path(); got != "/tun" {
		t.Errorf("router path %q after clicking 虚拟网卡", got)
	}
	for _, s := range []string{"启用虚拟网卡", "Tun 网卡名称", "自动设置全局路由", "自动选择流量出口接口", "MTU", "DNS 劫持"} {
		if !tt.HasText(s) {
			t.Errorf("TUN page missing %q, texts %q", s, tt.Texts())
		}
	}
	if err := tt.Click("/subscription"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("本地配置") || !tt.HasText("使用中") {
		t.Errorf("subscription page not built, texts %q", tt.Texts())
	}

	// 远程订阅应作为独立卡片出现，点击卡片触发切换（测试中没有 meow 进程，状态会提示未初始化）。
	a.profiles = profileStore{
		Active: localProfile,
		Profiles: []profile{{
			Name: "sub-A", URL: "http://example.com/sub", File: "a.yaml",
			ProxyCount: 3, RuleCount: 9, LastUpdated: time.Now().Unix(),
		}},
	}
	a.bumpAll()
	tt.Frame()
	// 系统代理卡中心是 Switch，点在文字一侧。
	overviewRect, ok := tt.Find("/overview")
	if !ok {
		t.Fatal("overview card not found")
	}
	tt.ClickAt(ui.Point{X: overviewRect.X + 12, Y: overviewRect.Y + 10})
	if err := tt.Click("/subscription"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("sub-A") || !tt.HasText("远程") {
		t.Errorf("remote profile card missing, texts %q", tt.Texts())
	}
	// 查看 YAML / 刷新按钮已从侧栏小卡片挪到每张订阅卡片右上角。
	if !tt.HasText(tr("sub.view.title")) || !tt.HasText(tr("sub.refresh")) {
		t.Errorf("profile card missing view/refresh buttons, texts %q", tt.Texts())
	}
	if err := tt.Click("使用配置 sub-A"); err != nil {
		t.Fatal(err)
	}
	if a.status != tr("sub.noProc") {
		t.Errorf("status after profile click = %q, want %q", a.status, tr("sub.noProc"))
	}

	// 注入一条规则，让表格（含表头）真正构建，验证 HeaderCell 自绘表头。
	a.rules = []meowRule{{Index: 0, Type: "DOMAIN", Payload: "example.com", Proxy: "DIRECT"}}
	a.rulesVersion++
	a.bumpAll()
	tt.Frame()
	if err := tt.Click("/rule"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("规则 (1)") {
		t.Errorf("rule page not built, texts %q", tt.Texts())
	}
	// 表头 Title 留空后靠 HeaderCell 自绘，确认两列表头文字仍在。
	if !tt.HasText("操作") {
		t.Errorf("rule table header missing after custom draw, texts %q", tt.Texts())
	}
	if err := tt.Click("/settings"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("语言") || !tt.HasText("开机自启") || !tt.HasText("主题") {
		t.Errorf("settings page missing items, texts %q", tt.Texts())
	}
	for _, label := range []string{"浅色", "深色", "跟随系统"} {
		if !tt.HasText(label) {
			t.Errorf("settings page missing theme option %q, texts %q", label, tt.Texts())
		}
	}

	// 连接页：侧栏卡片路由 + 真实字段渲染。
	if err := tt.Click("/connections"); err != nil {
		t.Fatal(err)
	}
	if a.router.Path() != "/connections" {
		t.Errorf("router path %q after clicking 连接卡片", a.router.Path())
	}
	a.connections = []connectionInfo{{
		ID:          "test-1",
		Metadata:    connectionMeta{Network: "tcp", Type: "Https", SourceIP: "127.0.0.1", Host: "www.youtube.com", DestinationPort: 443},
		Upload:      12345,
		Download:    67890,
		Start:       time.Now().Add(-3 * time.Second).UTC().Format(time.RFC3339),
		Chains:      []string{"香港 | HKG 6", "✈️ 起飞"},
		Rule:        "DomainKeyword",
		RulePayload: "youtube",
	}}
	a.bumpAll()
	tt.Frame()
	if err := tt.Click("/connections"); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"活动中 1", "127.0.0.1 → www.youtube.com", "Https(TCP)", "香港 | HKG 6", "3 秒前"} {
		if !tt.HasText(s) {
			t.Errorf("connections page missing %q, texts %q", s, tt.Texts())
		}
	}

	// 内核页：侧栏卡片路由 + 全部 API 可读写字段渲染。
	a.cfg = meowConfig{
		Mode: "rule", MixedPort: 7890, SocksPort: 7891, Port: 7892,
		AllowLAN: true, IPv6: false, BindAddress: "0.0.0.0",
		LogLevel: "info", UnifiedDelay: true, TCPConcurrent: true,
		StoreSelected: true, StoreFakeIP: false, FindProcessMode: "strict",
		SkipAuthPrefixes: []string{"127.0.0.1/32"},
	}
	a.kernelDirty = false
	a.kernelMixedPort = ""
	a.bumpAll()
	tt.Frame()
	if err := tt.Click("/kernel"); err != nil {
		t.Fatal(err)
	}
	if a.router.Path() != "/kernel" {
		t.Errorf("router path %q after clicking 内核卡片", a.router.Path())
	}
	for _, s := range []string{
		"监听端口", "网络与协议", "存储与日志", "混合端口", "SOCKS 端口", "HTTP 端口",
		"监听地址", "访问密钥", "允许局域网连接", "IPv6", "TCP 并发",
		"使用 1-RTT 延迟测试", "流量探测 (Sniffer)", "跳过验证的 IP 段",
		"存储选择节点", "存储 FakeIP", "禁用 Keep-Alive", "日志等级", "查找进程",
	} {
		if !tt.HasText(s) {
			t.Errorf("kernel page missing %q, texts %q", s, tt.Texts())
		}
	}
	// 端口缓冲应从内核配置同步（不是空、不是占位）。
	if a.kernelMixedPort != "7890" || a.kernelSocksPort != "7891" || a.kernelHTTPPort != "7892" {
		t.Errorf("kernel draft not synced: %q / %q / %q", a.kernelMixedPort, a.kernelSocksPort, a.kernelHTTPPort)
	}
	if a.kernelSkipAuth != "127.0.0.1/32" {
		t.Errorf("kernel skip-auth draft = %q", a.kernelSkipAuth)
	}
}

// TestKernelConfigFields 确保 meowConfig 覆盖 /configs 实际返回的可读写字段，
// 防止 API 结构漏字段导致内核页读到零值。
func TestKernelConfigFields(t *testing.T) {
	body := `{"mode":"rule","log-level":"info","mixed-port":7890,"socks-port":7891,"port":7890,
		"redir-port":0,"tproxy-port":0,"external-controller":"127.0.0.1:9090","allow-lan":true,
		"bind-address":"0.0.0.0","ipv6":false,"unified-delay":false,"sniffing":false,
		"skip-auth-prefixes":["127.0.0.1/32"],"routing-mark":0,"interface-name":"",
		"global-ua":"","global-client-fingerprint":"","tcp-concurrent":true,
		"find-process-mode":"strict","keep-alive-idle":15,"keep-alive-interval":15,
		"disable-keep-alive":false,"store-selected":true,"store-fake-ip":false,
		"tun-enable":false,"tun":{"enable":false},
		"ntp":{"enable":false,"server":"time.apple.com","port":123,"interval":30,"write-to-system":false}}`
	var cfg meowConfig
	if err := json.Unmarshal([]byte(body), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.MixedPort != 7890 || cfg.SocksPort != 7891 || cfg.Port != 7890 {
		t.Errorf("ports not parsed: %+v", cfg)
	}
	if !cfg.AllowLAN || cfg.BindAddress != "0.0.0.0" || cfg.LogLevel != "info" {
		t.Errorf("network fields not parsed: %+v", cfg)
	}
	if !cfg.TCPConcurrent || !cfg.StoreSelected || cfg.StoreFakeIP || cfg.FindProcessMode != "strict" {
		t.Errorf("storage/process fields not parsed: %+v", cfg)
	}
	if len(cfg.SkipAuthPrefixes) != 1 || cfg.SkipAuthPrefixes[0] != "127.0.0.1/32" {
		t.Errorf("skip-auth-prefixes not parsed: %+v", cfg.SkipAuthPrefixes)
	}
}

// 标题栏“超时”开关默认过滤超时节点，点击后恢复显示。
func TestTimeoutFilterToggle(t *testing.T) {
	old := currentLang
	currentLang = langSimplified
	defer func() { currentLang = old }()

	a := &app{
		router:       ui.NewRouter("/proxy"),
		sidebarWidth: 250,
		language:     languageOptions[0],
		groups: []proxyGroup{{
			Name: "测试组", Type: "select",
			Proxies: []string{"坏节点A", "正常节点"}, Now: "正常节点",
		}},
		proxies: map[string]proxyInfo{
			"坏节点A": {Name: "坏节点A"},
			"正常节点": {Name: "正常节点", Delay: 50},
		},
		failedProxies: map[string]bool{"坏节点A": true},
	}
	// 默认开关开（hideTimeout=false）：超时节点可见。
	tt := ui.NewTester(a.view, 1100, 760)
	if !tt.HasText("坏节点A") {
		t.Errorf("timed-out node should show by default, texts %q", tt.Texts())
	}
	if !tt.HasText("正常节点") {
		t.Errorf("normal node missing, texts %q", tt.Texts())
	}
	if a.hideTimeout {
		t.Error("timeout nodes should be shown by default")
	}
	if _, ok := tt.AccessNamed("超时"); !ok {
		t.Errorf("timeout switch missing, texts %q", tt.Texts())
	}
	// 关掉开关后隐藏超时节点。
	if err := tt.Click("超时"); err != nil {
		t.Fatalf("click timeout switch: %v", err)
	}
	if !a.hideTimeout {
		t.Error("turning off switch should hide timed-out nodes")
	}
	// 同一个 Tester 里也必须立刻生效：旧实现用局部 show 快照，
	// bumpUI 会把它同步回信号，开关弹回开、卡片仍显示超时节点。
	if got := a.showTimeoutSignal().Peek(); got {
		t.Error("switch signal reverted to on after bumpUI")
	}
	tt.Frame()
	if tt.HasText("坏节点A") {
		t.Errorf("timed-out node still shown in same view after toggle off, texts %q", tt.Texts())
	}
	tt2 := ui.NewTester(a.view, 1100, 760)
	if tt2.HasText("坏节点A") {
		t.Errorf("timed-out node should be hidden, texts %q", tt2.Texts())
	}
	if !tt2.HasText("正常节点") {
		t.Errorf("normal node should remain visible, texts %q", tt2.Texts())
	}
	// 再打开开关恢复显示。
	if err := tt2.Click("超时"); err != nil {
		t.Fatalf("click timeout switch again: %v", err)
	}
	if a.hideTimeout {
		t.Error("turning on switch should show timed-out nodes again")
	}
	if got := a.showTimeoutSignal().Peek(); !got {
		t.Error("switch signal reverted to off after bumpUI")
	}
	tt2.Frame()
	if !tt2.HasText("坏节点A") {
		t.Errorf("timed-out node not shown in same view after toggle on, texts %q", tt2.Texts())
	}
	tt3 := ui.NewTester(a.view, 1100, 760)
	if !tt3.HasText("坏节点A") {
		t.Errorf("timed-out node should reappear, texts %q", tt3.Texts())
	}
}

// 设置页“应用版本”行的 GitHub 按钮应调用系统浏览器打开项目主页。
func TestGitHubButton(t *testing.T) {
	old := currentLang
	currentLang = langSimplified
	defer func() { currentLang = old }()

	oldOpen := openExternalURL
	defer func() { openExternalURL = oldOpen }()
	var got string
	openExternalURL = func(raw string) error {
		got = raw
		return nil
	}

	a := &app{
		router:       ui.NewRouter("/settings"),
		sidebarWidth: 250,
		language:     languageOptions[0],
	}
	tt := ui.NewTester(a.view, 1100, 760)
	const label = "打开 GitHub 项目主页"
	if _, ok := tt.AccessNamed(label); !ok {
		t.Fatalf("GitHub button missing, texts %q", tt.Texts())
	}
	if err := tt.Click(label); err != nil {
		t.Fatalf("click GitHub button: %v", err)
	}
	if got != githubURL {
		t.Errorf("opened %q, want %q", got, githubURL)
	}
}

// 默认启动路由应是代理组页 /proxy。
func TestDefaultRoute(t *testing.T) {
	old := currentLang
	currentLang = langSimplified
	defer func() { currentLang = old }()

	if defaultRoute != "/proxy" {
		t.Fatalf("defaultRoute = %q, want /proxy", defaultRoute)
	}
	a := &app{
		router:       ui.NewRouter(defaultRoute),
		sidebarWidth: 250,
		language:     languageOptions[0],
	}
	if got := a.router.Path(); got != "/proxy" {
		t.Errorf("initial path = %q, want /proxy", got)
	}
	tt := ui.NewTester(a.view, 1100, 760)
	if !tt.HasText("暂无代理组，请先在“订阅”中添加订阅或在“分组”中创建。") {
		t.Errorf("proxy page not shown by default, texts %q", tt.Texts())
	}
}

// 回归：标题栏排序分段控件点“延迟”必须写回 a.proxySort。
// v1 的 SegmentedBase 只改自己的 Signal，漏了写回字段时 bumpUI 会把它同步回旧值。
func TestProxySortSegmentedClick(t *testing.T) {
	old := currentLang
	currentLang = langSimplified
	defer func() { currentLang = old }()

	a := &app{
		router:       ui.NewRouter("/proxy"),
		sidebarWidth: 250,
		language:     languageOptions[0],
		groups: []proxyGroup{{
			Name: "测试组", Type: "select", Proxies: []string{"节点 A"}, Now: "节点 A",
		}},
		proxies: map[string]proxyInfo{"节点 A": {Name: "节点 A", Delay: 100}},
	}
	tt := ui.NewTester(a.view, 1100, 760)
	if a.proxySort != 0 {
		t.Fatalf("initial sort = %d, want 0", a.proxySort)
	}
	if err := tt.Click("延迟"); err != nil {
		t.Fatalf("click 延迟: %v, texts %q", err, tt.Texts())
	}
	if a.proxySort != 1 {
		t.Errorf("proxySort after click = %d, want 1", a.proxySort)
	}
	if got := a.I(&a.proxySort).Peek(); got != 1 {
		t.Errorf("sort signal = %d, want 1", got)
	}
}

// 侧栏导航卡 hover 的预期效果：底色换 #e6eaef，且不加阴影（纯色块，不浮起）。
func TestSidebarNavCardHoverColorNoShadow(t *testing.T) {
	old := currentLang
	currentLang = langSimplified
	defer func() { currentLang = old }()

	a := &app{
		router:       ui.NewRouter("/proxy"),
		sidebarWidth: 250,
		language:     languageOptions[0],
	}
	tt := ui.NewTester(a.view, 1100, 760)
	info, ok := tt.AccessNamed("/settings")
	if !ok {
		t.Fatalf("settings nav card not found")
	}
	sample := func(p image.Point) [3]uint32 {
		img := tt.Image()
		r, g, b, _ := img.At(p.X, p.Y).RGBA()
		return [3]uint32{r >> 8, g >> 8, b >> 8}
	}
	// 卡片内部顶部 padding 空白区（避开文字/图标）：hover 后应变成 #e6eaef (230,234,239)。
	inside := image.Pt(int(info.Bounds.X+info.Bounds.W/2), int(info.Bounds.Y)+6)
	// 卡片正下方外侧：hover 后不应出现阴影（纯色块，不浮起）。
	below := image.Pt(int(info.Bounds.X+info.Bounds.W/2), int(info.Bounds.Y+info.Bounds.H)+2)

	insideBefore := sample(inside)
	belowBefore := sample(below)
	tt.MoveTo(info.Bounds.Center())
	insideAfter := sample(inside)
	belowAfter := sample(below)

	// 1) hover 底色应是 #e6eaef，容差 ±3（抗锯齿/取整）。
	for i, want := range [3]uint32{230, 234, 239} {
		if got := insideAfter[i]; got < want-3 || got > want+3 {
			t.Errorf("hover bg channel %d = %d, want ~%d [before (%d,%d,%d)]",
				i, got, want, insideBefore[0], insideBefore[1], insideBefore[2])
		}
	}
	// 2) hover 不应有阴影：外侧像素亮度不变。
	if belowBefore[0] != belowAfter[0] || belowBefore[1] != belowAfter[1] || belowBefore[2] != belowAfter[2] {
		t.Errorf("hover shadow should be absent: below (%d,%d,%d -> %d,%d,%d)",
			belowBefore[0], belowBefore[1], belowBefore[2], belowAfter[0], belowAfter[1], belowAfter[2])
	}

	// 订阅卡也是侧栏导航卡，hover 必须同样是 #e6eaef 无阴影。
	// 连接卡（流量图）已固定在侧栏底部、固定 #fcfcfc 底，不参与三态，下面单独断言。
	for _, name := range []string{"/subscription"} {
		info, ok := tt.AccessNamed(name)
		if !ok {
			t.Errorf("%s card not found", name)
			continue
		}
		bg := image.Pt(int(info.Bounds.X+info.Bounds.W/2), int(info.Bounds.Y)+6)
		sh := image.Pt(int(info.Bounds.X+info.Bounds.W/2), int(info.Bounds.Y+info.Bounds.H)+2)
		bgBefore, shBefore := sample(bg), sample(sh)
		tt.MoveTo(info.Bounds.Center())
		bgAfter, shAfter := sample(bg), sample(sh)
		for i, want := range [3]uint32{230, 234, 239} {
			if got := bgAfter[i]; got < want-3 || got > want+3 {
				t.Errorf("%s hover bg channel %d = %d, want ~%d [before (%d,%d,%d)]",
					name, i, got, want, bgBefore[0], bgBefore[1], bgBefore[2])
			}
		}
		if shBefore[0] != shAfter[0] || shBefore[1] != shAfter[1] || shBefore[2] != shAfter[2] {
			t.Errorf("%s hover shadow should be absent: below (%d,%d,%d -> %d,%d,%d)",
				name, shBefore[0], shBefore[1], shBefore[2], shAfter[0], shAfter[1], shAfter[2])
		}
	}

	// 选中卡片 hover 时保持选中底色（#fcfcfc ≈ 252,252,252）不变，不能变灰。
	selected, ok := tt.AccessNamed("/proxy")
	if !ok {
		t.Fatalf("selected /proxy card not found")
	}
	selPt := image.Pt(int(selected.Bounds.X+selected.Bounds.W/2), int(selected.Bounds.Y)+6)
	selBefore := sample(selPt)
	tt.MoveTo(selected.Bounds.Center())
	selAfter := sample(selPt)
	for i, want := range [3]uint32{252, 252, 252} {
		if got := selAfter[i]; got < want-3 || got > want+3 {
			t.Errorf("selected card hover changed bg channel %d = %d, want ~%d [before (%d,%d,%d)]",
				i, got, want, selBefore[0], selBefore[1], selBefore[2])
		}
	}

	// 底部连接卡片固定 #fcfcfc 底（≈252），hover 也不变灰；未选中态亦如此。
	if conn, ok := tt.AccessNamed("/connections"); ok {
		pt := image.Pt(int(conn.Bounds.X+conn.Bounds.W/2), int(conn.Bounds.Y)+6)
		before := sample(pt)
		tt.MoveTo(conn.Bounds.Center())
		after := sample(pt)
		for i, want := range [3]uint32{252, 252, 252} {
			if got := after[i]; got < want-3 || got > want+3 {
				t.Errorf("connections card hover bg channel %d = %d, want ~%d [before (%d,%d,%d)]",
					i, got, want, before[0], before[1], before[2])
			}
		}
	}
}

// 深色主题下 hover 只提亮卡片底色，不加任何阴影/光晕。
// 白影无论是四周扩散还是窄亮边，观感都像糊了或刻意，用户确认深色不需要阴影。
func TestSidebarNavCardHoverShadowVisibleInDark(t *testing.T) {
	old := currentLang
	currentLang = langSimplified
	defer func() { currentLang = old }()

	a := &app{
		router:       ui.NewRouter("/proxy"),
		sidebarWidth: 250,
		language:     languageOptions[0],
	}
	tt := ui.NewTester(a.view, 1100, 760)
	tt.SetDark(true)

	info, ok := tt.AccessNamed("/settings")
	if !ok {
		t.Fatalf("settings nav card not found")
	}
	sample := func(x, y int) uint32 {
		r, g, b, _ := tt.Image().At(x, y).RGBA()
		return (r + g + b) / 3 >> 8
	}
	cx := int(info.Bounds.X + info.Bounds.W/2)
	inside := image.Pt(cx, int(info.Bounds.Y)+6)
	below := image.Pt(cx, int(info.Bounds.Y+info.Bounds.H)+2)
	above := image.Pt(cx, int(info.Bounds.Y)-2)
	left := image.Pt(int(info.Bounds.X)-2, int(info.Bounds.Y+info.Bounds.H/2))

	insideBefore, belowBefore := sample(inside.X, inside.Y), sample(below.X, below.Y)
	aboveBefore, leftBefore := sample(above.X, above.Y), sample(left.X, left.Y)
	tt.MoveTo(info.Bounds.Center())

	// 1) 卡片内部必须提亮，深色下靠高亮色表达 hover。
	if got := sample(inside.X, inside.Y) - insideBefore; got < 6 {
		t.Errorf("dark hover background not lifted: %d -> %d, want +6 or more",
			insideBefore, sample(inside.X, inside.Y))
	}
	// 2) 四周和下方都不能泛光——深色下不要阴影/光晕。
	for _, tc := range []struct {
		name   string
		before uint32
		pt     image.Point
	}{
		{"below", belowBefore, below},
		{"above", aboveBefore, above},
		{"left", leftBefore, left},
	} {
		if got := int(sample(tc.pt.X, tc.pt.Y)) - int(tc.before); got > 2 {
			t.Errorf("dark hover glows %s card: %d -> %d (+%d), want <=2",
				tc.name, tc.before, sample(tc.pt.X, tc.pt.Y), got)
		}
	}
}

// 选中态侧栏卡：#fcfcfc 底 + 左侧 2px 蓝色标识条；未选中卡透明无蓝条。
func TestSidebarNavCardSelectedWhiteWithBlueBorder(t *testing.T) {
	old := currentLang
	currentLang = langSimplified
	defer func() { currentLang = old }()

	a := &app{
		router:       ui.NewRouter("/proxy"),
		sidebarWidth: 250,
		language:     languageOptions[0],
	}
	tt := ui.NewTester(a.view, 1100, 760)
	img := tt.Image()
	sample := func(info ui.AccessInfo, dx int) [3]uint32 {
		r, g, b, _ := img.At(int(info.Bounds.X)+dx, int(info.Bounds.Y+info.Bounds.H/2)).RGBA()
		return [3]uint32{r >> 8, g >> 8, b >> 8}
	}
	selected, ok := tt.AccessNamed("/proxy")
	if !ok {
		t.Fatalf("selected /proxy card not found")
	}
	normal, ok := tt.AccessNamed("/settings")
	if !ok {
		t.Fatalf("unselected /settings card not found")
	}

	// 选中卡：左侧 2px 是主题蓝，内部是白底。
	blue := sample(selected, 1)
	if blue[2] < 180 || blue[0] > 120 || blue[1] > 160 {
		t.Errorf("selected card left border should be blue, got (%d,%d,%d)", blue[0], blue[1], blue[2])
	}
	inner := sample(selected, 4)
	if inner[0] < 245 || inner[1] < 245 || inner[2] < 245 {
		t.Errorf("selected card background should be white, got (%d,%d,%d)", inner[0], inner[1], inner[2])
	}
	// 蓝条是直角矩形，但要上下各缩进一个圆角半径：圆角处不露蓝，
	// 从圆角内侧开始才是完整的 2px 蓝条，不能像以前那样顶出卡片。
	atY := func(info ui.AccessInfo, dx, dy int) [3]uint32 {
		r, g, b, _ := img.At(int(info.Bounds.X)+dx, int(info.Bounds.Y)+dy).RGBA()
		return [3]uint32{r >> 8, g >> 8, b >> 8}
	}
	isBlue := func(c [3]uint32) bool { return c[2] > 180 && c[0] < 120 && c[1] < 160 }
	for _, dy := range []int{0, 1, 2, int(selected.Bounds.H) - 1} {
		if c := atY(selected, 1, dy); isBlue(c) {
			t.Errorf("selected bar should stay inside rounded corners: at y+%d = (%d,%d,%d), don't want blue", dy, c[0], c[1], c[2])
		}
	}
	inset := int(sidebarCardRadius)
	for _, dy := range []int{inset + 2, int(selected.Bounds.H) - inset - 2} {
		if c := atY(selected, 1, dy); !isBlue(c) {
			t.Errorf("selected bar should be rectangular inside corners: at y+%d = (%d,%d,%d), want blue", dy, c[0], c[1], c[2])
		}
	}
	// 未选中卡：左侧无蓝边，内部白底。
	normalEdge := sample(normal, 1)
	if isBlue(normalEdge) {
		t.Errorf("unselected card should not have blue left border, got (%d,%d,%d)",
			normalEdge[0], normalEdge[1], normalEdge[2])
	}

	// 切换路由后蓝条应跟随选中卡（Watch 触发重绘）。
	a.router.Push("/settings")
	a.bumpBar()
	tt.Frame()
	img = tt.Image()
	atY = func(info ui.AccessInfo, dx, dy int) [3]uint32 {
		r, g, b, _ := img.At(int(info.Bounds.X)+dx, int(info.Bounds.Y)+dy).RGBA()
		return [3]uint32{r >> 8, g >> 8, b >> 8}
	}
	proxyNow, _ := tt.AccessNamed("/proxy")
	settingsNow, _ := tt.AccessNamed("/settings")
	if isBlue(atY(proxyNow, 1, int(proxyNow.Bounds.H)/2)) {
		t.Errorf("bar should leave /proxy after route switch")
	}
	if !isBlue(atY(settingsNow, 1, int(settingsNow.Bounds.H)/2)) {
		t.Errorf("bar should move to /settings after route switch")
	}
}

// 保存按钮的 tooltip 文案走 trLive：语言切换后重新解析，不缓存旧文案。
func TestSnapshotTipFollowsLanguage(t *testing.T) {
	old := currentLang
	currentLang = langSimplified
	defer func() { currentLang = old }()

	a := &app{revs: appRevs{bar: ui.NewSignal(uint64(0))}}
	tip := a.trLive("win.saveSnapshot.tip")
	if got := tip(); got != "点击另存快照，自动剔除超时节点" {
		t.Errorf("chinese tip = %q", got)
	}
	currentLang = langEnglish
	a.revs.bar.Set(a.revs.bar.Get() + 1)
	if got := tip(); got != "Click to save a snapshot, timed-out nodes removed" {
		t.Errorf("english tip = %q", got)
	}
}

// 无窗口上下文（测试桩）时 toast 静默跳过，不 panic。
func TestToastWithoutContext(t *testing.T) {
	a := &app{}
	a.toast(snapshotToastID, "snapshot.toast.start")
}
