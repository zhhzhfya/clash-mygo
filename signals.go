package main

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
)

// MyGo 1.0 是保留式 UI：视图只运行一次，控件直接持有信号。本项目原有的
// 业务逻辑以 app 上的普通字段为数据源，并在后台 goroutine 里更新它们。
// 这里提供一层薄桥接：
//   - 每个页面/状态栏各有一个版本信号，数据更新后 bump，让对应视图重新构建；
//   - 输入控件绑定的信号按字段地址缓存，跨视图重建保持内容；OnChange 把值写回字段；
//   - bumpAll 把已绑定的信号与字段同步，避免后台更新覆盖用户正在编辑的内容。

type appSignals struct {
	strings map[*string]*ui.Signal[string]
	bools   map[*bool]*ui.Signal[bool]
	ints    map[*int]*ui.Signal[int]
	floats  map[*float32]*ui.Signal[float32]
}

// uiRev 驱动主内容区重建；barRev 驱动侧栏与状态栏重建。
// 拆成两个是为了让每秒的流量/连接轮询只刷新栏位，不打断页面里的输入焦点。
type appRevs struct {
	ui     *ui.Signal[uint64]
	bar    *ui.Signal[uint64] // 路由/配置/订阅变化才 bump，驱动侧栏重建
	stats  *ui.Signal[uint64] // 每秒流量/连接轮询 bump，只刷新函数式文本与流量图，不重建侧栏节点
	dialog *ui.Signal[uint64]
}

func (a *app) initSignals() {
	a.revs = appRevs{
		ui:     ui.NewSignal(uint64(0)),
		bar:    ui.NewSignal(uint64(0)),
		stats:  ui.NewSignal(uint64(0)),
		dialog: ui.NewSignal(uint64(0)),
	}
	if a.updateDot == nil {
		a.updateDot = ui.NewSignal(false)
	}
	if a.profileItems == nil {
		a.profileItems = ui.NewSignalFunc([]profile{}, sameProfiles)
		a.syncProfileItems()
	}
}

// sameProfiles 判断两份档案列表是否一致，供 GridView 信号做差量比较。
// 档案数量少，逐个比关键字段即可。
func sameProfiles(a, b []profile) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// syncProfileItems 从 a.profiles 重建订阅列表数据源：本地配置永远排第一。
func (a *app) syncProfileItems() {
	if a.profileItems == nil {
		return
	}
	items := make([]profile, 0, len(a.profiles.Profiles)+1)
	items = append(items, profile{Name: localProfile})
	items = append(items, a.profiles.Profiles...)
	a.profileItems.Set(items)
}

// setUpdateDot 点亮/熄灭版本号的更新提示点。只唤醒这一个信号，
// 不重建状态栏或页面（函数式样式会自己跟随信号重绘）。
func (a *app) setUpdateDot(on bool) {
	if a.updateDot == nil {
		a.updateDot = ui.NewSignal(false)
	}
	a.updateDot.Set(on)
}

// bumpStats 只通知每秒轮询数据（连接数/流量）变化，不重建侧栏卡片节点，
// 避免点击瞬间节点被销毁造成点击丢失。
func (a *app) bumpStats() {
	if a.revs.stats == nil {
		return
	}
	a.revs.stats.Set(a.revs.stats.Peek() + 1)
}

// bumpUI 标记主内容区数据已变，下一帧重新构建页面。
func (a *app) bumpUI() {
	if a.revs.ui == nil {
		return
	}
	a.syncSignals()
	a.revs.ui.Set(a.revs.ui.Peek() + 1)
}

// bumpBar 标记侧栏/状态栏数据已变。
func (a *app) bumpBar() {
	if a.revs.bar == nil {
		return
	}
	a.syncSignals()
	a.revs.bar.Set(a.revs.bar.Peek() + 1)
}

// bumpAll 同时刷新页面与栏位（配置类刷新用）。
func (a *app) bumpAll() {
	if a.revs.ui == nil {
		return
	}
	a.syncSignals()
	a.revs.ui.Set(a.revs.ui.Peek() + 1)
	a.revs.bar.Set(a.revs.bar.Peek() + 1)
}

// modeSig 是侧栏模式分段控件的持久信号，避免 Dynamic 重建导致点击丢失。
func (a *app) modeSignal() *ui.Signal[int] {
	if a.modeSig == nil {
		v := 0
		switch strings.ToLower(a.cfg.Mode) {
		case "global":
			v = 1
		case "direct":
			v = 2
		}
		a.modeSig = ui.NewSignal(v)
	}
	return a.modeSig
}

// syncMode 把内核当前模式同步到分段控件信号（配置刷新后调用）。
func (a *app) syncMode() {
	v := 0
	switch strings.ToLower(a.cfg.Mode) {
	case "global":
		v = 1
	case "direct":
		v = 2
	}
	if a.modeSig != nil && a.modeSig.Peek() != v {
		a.modeSig.Set(v)
	}
}

// showTimeoutSignal 返回标题栏“显示超时节点”开关的持久信号。
// 它与 a.hideTimeout 语义相反，不能直接用 a.B(&a.hideTimeout)，
// 否则开关会显示成反的；也不能用局部变量快照，否则 syncSignals 会把点击弹回。
func (a *app) showTimeoutSignal() *ui.Signal[bool] {
	if a.showTimeoutSig == nil {
		a.showTimeoutSig = ui.NewSignal(!a.hideTimeout)
	}
	return a.showTimeoutSig
}

// groupSearchSignal 返回某个代理组搜索框的持久信号。
// 搜索词存在 map 里，没有可长期取地址的字段，必须按组名缓存信号。
func (a *app) groupSearchSignal(name string) *ui.Signal[string] {
	if a.groupSearchSigs == nil {
		a.groupSearchSigs = make(map[string]*ui.Signal[string])
	}
	if s, ok := a.groupSearchSigs[name]; ok {
		return s
	}
	s := ui.NewSignal(a.groupSearch[name])
	a.groupSearchSigs[name] = s
	return s
}

// syncSignals 把已绑定控件的最新值写回信号，使后台数据更新能在界面上出现。
func (a *app) syncSignals() {
	for p, s := range a.sig.strings {
		s.Set(*p)
	}
	for p, s := range a.sig.bools {
		s.Set(*p)
	}
	for p, s := range a.sig.ints {
		s.Set(*p)
	}
	for p, s := range a.sig.floats {
		s.Set(*p)
	}
	// 这些信号没有可直接取地址的字段，按各自的数据源同步。
	if a.showTimeoutSig != nil {
		a.showTimeoutSig.Set(!a.hideTimeout)
	}
	for name, s := range a.groupSearchSigs {
		s.Set(a.groupSearch[name])
	}
	a.syncProfileItems()
	a.syncMode()
}

// nodeViewState 是单张节点卡片显示所需的全部状态。用值类型信号而不是让
// 卡片直接读 app 的 map：测速结果只 Set 目标节点，GridView 按 key 复用单元格，
// 其他节点的卡片完全不参与重建。
type nodeViewState struct {
	delay        int
	failedDelay  bool
	testingDelay bool
	speed        float64
	hasSpeed     bool
	failedSpeed  bool
	queuedSpeed  bool
	testingSpeed bool
}

// nodeState 返回某个节点的持久显示信号，首次访问时按当前字段建初值。
// 信号按名字缓存：GridView 的 cell 回调只为新 key 调用，卡片闭包和写回点
// 必须拿到同一个信号对象。
func (a *app) nodeState(name string) *ui.Signal[nodeViewState] {
	if a.nodeStates == nil {
		a.nodeStates = make(map[string]*ui.Signal[nodeViewState])
	}
	if sig, ok := a.nodeStates[name]; ok {
		return sig
	}
	sig := ui.NewSignal(a.currentNodeState(name))
	a.nodeStates[name] = sig
	return sig
}

// currentNodeState 从现有字段快照出某节点的显示状态。
func (a *app) currentNodeState(name string) nodeViewState {
	st := nodeViewState{
		failedDelay:  a.failedProxies[name],
		testingDelay: a.testingProxies[name],
		failedSpeed:  a.failedSpeeds[name],
		queuedSpeed:  a.queuedSpeeds[name],
		testingSpeed: a.testingSpeeds[name],
	}
	if info, ok := a.proxies[name]; ok {
		st.delay = info.Delay
	}
	if bps, ok := a.nodeSpeeds[name]; ok {
		st.speed, st.hasSpeed = bps, true
	}
	return st
}

// syncNodeState 把某节点的最新字段写回信号。写回点统一调用它，避免漏 Set。
func (a *app) syncNodeState(name string) {
	a.nodeState(name).Set(a.currentNodeState(name))
}

// syncAllNodeStates 在全量刷新字段后同步所有已建信号。信号按节点名缓存，
// refresh() 换了 a.proxies 后必须同步，否则卡片会一直显示旧状态。
func (a *app) syncAllNodeStates() {
	for name := range a.nodeStates {
		a.nodeStates[name].Set(a.currentNodeState(name))
	}
}

// resetNodeStates 切配置时把已建信号清零。不能丢掉 map：GridView 的 cell
// 闭包仍持有旧信号引用，只能写空值让它们更新。
func (a *app) resetNodeStates() {
	for _, sig := range a.nodeStates {
		if sig.Peek() == (nodeViewState{}) {
			continue
		}
		sig.Set(nodeViewState{})
	}
}

// groupItems 返回某个代理组的节点名列表信号。GridView 用它做数据源后，
// 排序/过滤/测速结果只更新列表，单元格按 key 差量移动，不会整页重建。
func (a *app) groupItems(group proxyGroup) *ui.Signal[[]string] {
	if a.groupItemSigs == nil {
		a.groupItemSigs = make(map[string]*ui.Signal[[]string])
	}
	if sig, ok := a.groupItemSigs[group.Name]; ok {
		return sig
	}
	sig := ui.NewSignalFunc(a.computeGroupItems(group), slices.Equal)
	a.groupItemSigs[group.Name] = sig
	return sig
}

// computeGroupItems 按当前排序、超时开关与搜索词算出某组要显示的节点名。
func (a *app) computeGroupItems(group proxyGroup) []string {
	names := sortedProxyNames(group.Proxies, a.proxies, a.nodeSpeeds, a.proxySort)
	if a.hideTimeout {
		visible := make([]string, 0, len(names))
		for _, name := range names {
			if !a.failedProxies[name] {
				visible = append(visible, name)
			}
		}
		names = visible
	}
	if a.groupSearch != nil {
		if q := strings.TrimSpace(a.groupSearch[group.Name]); q != "" {
			q = strings.ToLower(q)
			filtered := make([]string, 0, len(names))
			for _, name := range names {
				if strings.Contains(strings.ToLower(name), q) {
					filtered = append(filtered, name)
				}
			}
			names = filtered
		}
	}
	if len(names) == 0 {
		return []string{}
	}
	return names
}

// refreshGroupItems 重算单组列表；slices.Equal 让内容没变时不唤醒 GridView。
func (a *app) refreshGroupItems(group proxyGroup) {
	a.groupItems(group).Set(a.computeGroupItems(group))
}

// refreshAllGroupItems 重算所有组（排序/超时开关/配置变化时用）。
func (a *app) refreshAllGroupItems() {
	for _, g := range a.groups {
		a.refreshGroupItems(g)
	}
}

func (a *app) S(p *string) *ui.Signal[string] {
	if a.sig.strings == nil {
		a.sig.strings = make(map[*string]*ui.Signal[string])
	}
	if s, ok := a.sig.strings[p]; ok {
		return s
	}
	s := ui.NewSignal(*p)
	a.sig.strings[p] = s
	return s
}

func (a *app) B(p *bool) *ui.Signal[bool] {
	if a.sig.bools == nil {
		a.sig.bools = make(map[*bool]*ui.Signal[bool])
	}
	if s, ok := a.sig.bools[p]; ok {
		return s
	}
	s := ui.NewSignal(*p)
	a.sig.bools[p] = s
	return s
}

func (a *app) I(p *int) *ui.Signal[int] {
	if a.sig.ints == nil {
		a.sig.ints = make(map[*int]*ui.Signal[int])
	}
	if s, ok := a.sig.ints[p]; ok {
		return s
	}
	s := ui.NewSignal(*p)
	a.sig.ints[p] = s
	return s
}

func (a *app) F(p *float32) *ui.Signal[float32] {
	if a.sig.floats == nil {
		a.sig.floats = make(map[*float32]*ui.Signal[float32])
	}
	if s, ok := a.sig.floats[p]; ok {
		return s
	}
	s := ui.NewSignal(*p)
	a.sig.floats[p] = s
	return s
}

// input 返回一个绑定到字段的文本输入框，用户输入时写回字段。
func (a *app) input(p *string) *ui.TextInputElement {
	sig := a.S(p)
	return ui.TextInput(sig).OnChange(func() { *p = sig.Peek() })
}

// textArea 同 input，用于只读文本框。
func (a *app) textArea(p *string) *ui.TextAreaElement {
	sig := a.S(p)
	return ui.TextArea(sig).OnChange(func() { *p = sig.Peek() })
}

// toggle 返回绑定到字段的开关，用户输入时写回字段。
// v1 的 ui.Switch(sig, label) 会把 label 画成可见文字（在轨道右侧），而各调用点
// 外部已有自己的 ui.Text 标签，所以这里传空 label 只画轨道，再用 Label() 保留
// 无障碍名称，避免标签重复、窄卡片里文字被挤出。
func (a *app) toggle(p *bool, label string) ui.Element {
	sig := a.B(p)
	return ui.Switch(sig, "").Label(label).OnChange(func() { *p = sig.Peek() })
}

// choice 返回绑定到字符串字段的下拉选择。
func (a *app) choice(p *string, options []string) ui.Element {
	sig := a.S(p)
	return ui.Select(sig, options).OnChange(func() { *p = sig.Peek() })
}

// checkbox 返回绑定到布尔字段的多选框。
func (a *app) checkbox(p *bool, label string) ui.Element {
	sig := a.B(p)
	return ui.Checkbox(sig, label).OnChange(func() { *p = sig.Peek() })
}
