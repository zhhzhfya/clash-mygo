package main

import (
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
	search *ui.Signal[uint64] // 代理组搜索词变化：只重建节点列表，保留输入框焦点
}

func (a *app) initSignals() {
	a.revs = appRevs{
		ui:     ui.NewSignal(uint64(0)),
		bar:    ui.NewSignal(uint64(0)),
		stats:  ui.NewSignal(uint64(0)),
		dialog: ui.NewSignal(uint64(0)),
		search: ui.NewSignal(uint64(0)),
	}
}

// bumpSearch 只通知节点列表按新搜索词过滤，不重建分组卡片头部，
// 否则 TextInput 会在每输入一个字符后被销毁，焦点随之丢失。
func (a *app) bumpSearch() {
	if a.revs.search == nil {
		return
	}
	a.revs.search.Set(a.revs.search.Peek() + 1)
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
	a.syncMode()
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
