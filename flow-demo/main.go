// flow-demo:一个最小但完整的 mygox-ui/flow 节点画布示例。
//
// 功能:
//   - 顶部工具栏:切换预设图(数据库结构 / AI Agent / ETL 流水线)、运行/停止模拟、
//     自动布局、连线样式、撤销/重做、适应视图、缩放。
//   - 左侧节点面板:点击即可往画布添加节点;支持拖端口连线、框选、删除。
//   - 中间:flow.Canvas 交互式节点画布(GPU 渲染、平移缩放、连线、mini-map)。
//   - 底部状态栏:显示图摘要与操作提示。
//
// 用法:cd flow-demo && go run .
package main

import (
	"fmt"
	"log"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/margbug01/mygox-ui/flow"
)

type preset struct {
	id   string
	name string
	make func() *flow.Graph
}

var presets = []preset{
	{id: "schema", name: "数据库结构", make: flow.PresetDatabaseSchema},
	{id: "agent", name: "AI Agent", make: flow.PresetAIAgent},
	{id: "etl", name: "ETL 流水线", make: flow.PresetDataPipeline},
	{id: "cicd", name: "CI/CD", make: flow.PresetCICD},
}

type app struct {
	graph     *flow.Graph
	presetID  string
	palette   []flow.NodeTemplate
	theme     flow.Theme
	fitted    bool
	zoomLabel string
	msg       string
	msgUntil  time.Time

	// 工作流模拟状态
	running bool
	order   []string
	step    int
	nextAt  time.Time
}

func newApp() *app {
	a := &app{
		palette: flow.DefaultPalette(),
		theme:   flow.LightTheme(),
	}
	a.loadPreset("schema")
	return a
}

func (a *app) loadPreset(id string) {
	for _, p := range presets {
		if p.id == id {
			a.graph = p.make()
			a.presetID = id
			a.fitted = false
			a.running = false
			a.graph.OnConnect = func(e *flow.Edge) {
				a.flash("已连接 " + e.Source + " → " + e.Target)
			}
			return
		}
	}
}

func (a *app) flash(s string) {
	a.msg = s
	a.msgUntil = time.Now().Add(1800 * time.Millisecond)
}

// ---- 工作流模拟:按拓扑序逐个点亮节点 ----

func (a *app) startRun(now time.Time) {
	order := a.graph.TopologicalOrder()
	if len(order) == 0 {
		a.flash("图为空,无法运行")
		return
	}
	for _, n := range a.graph.Nodes {
		n.Status = flow.StatusIdle
	}
	for _, e := range a.graph.Edges {
		e.Animated = false
	}
	a.running = true
	a.order = order
	a.step = 0
	a.nextAt = now
	a.stepOnce(now)
}

func (a *app) stopRun() {
	a.running = false
	for _, n := range a.graph.Nodes {
		if n.Status == flow.StatusRunning {
			n.Status = flow.StatusIdle
		}
	}
	for _, e := range a.graph.Edges {
		e.Animated = false
	}
}

func (a *app) stepOnce(now time.Time) {
	if !a.running {
		return
	}
	if a.step >= len(a.order) {
		for _, n := range a.graph.Nodes {
			if n.Status == flow.StatusRunning {
				n.Status = flow.StatusSuccess
			}
		}
		a.running = false
		a.flash("运行完成 ✓")
		return
	}
	if a.step > 0 {
		if prev := a.graph.NodeByID(a.order[a.step-1]); prev != nil {
			prev.Status = flow.StatusSuccess
		}
	}
	id := a.order[a.step]
	if n := a.graph.NodeByID(id); n != nil {
		n.Status = flow.StatusRunning
	}
	for _, e := range a.graph.Edges {
		if e.Target == id || e.Source == id {
			e.Animated = true
		}
	}
	a.step++
	a.nextAt = now.Add(420 * time.Millisecond)
}

// ---- UI ----

func main() {
	a := newApp()

	mygo.App.WhenReady(func() {
		w := mygo.NewWindow(mygo.WindowOptions{
			Title:   "Flow 节点画布示例 — mygox-ui/flow",
			Width:   1240,
			Height:  820,
			Content: ui.View(a.view),
		})
		w.Center()
		w.Show()
		w.Focus()
		mygo.App.Focus()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func (a *app) view(c *ui.Context) {
	now := c.Now()

	// 模拟推进
	if a.running && !now.Before(a.nextAt) {
		a.stepOnce(now)
		if a.running {
			c.After(90 * time.Millisecond)
		}
	}
	// toast 过期后重绘一次
	if a.msg != "" && !now.Before(a.msgUntil) {
		a.msg = ""
		c.After(60 * time.Millisecond)
	}

	ui.Column(c).WidthPercent(100).HeightPercent(100).Children(func() {
		a.toolbar(c)
		ui.Row(c).WidthPercent(100).Grow(1).MinHeight(0).Children(func() {
			a.palettePanel(c)
			ui.Box(c).Grow(1).MinWidth(0).HeightPercent(100).Children(func() {
				a.canvas(c)
			})
		})
		a.statusBar(c)
	})
}

func (a *app) toolbar(c *ui.Context) {
	ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Padding(10, 12).
		Gap(6).BorderWidth(0, 0, 1, 0).BorderColor(ui.Hex("#e6e6e6")).Children(func() {
		ui.Text(c, "流程画布").FontSize(14).FontWeight(600)
		ui.Box(c).Width(8)
		for _, p := range presets {
			id := p.id
			label := p.name
			b := ui.ButtonBase(c).Padding(6, 11).Radius(7).Cursor(ui.CursorPointer).
				Background(ui.Hex("#f2f3f5")).Border(1, ui.Hex("#e2e3e6"))
			if id == a.presetID {
				b.Background(ui.Hex("#262626")).TextColor(ui.Hex("#ffffff"))
			} else {
				b.TextColor(ui.Hex("#333333"))
			}
			b.Children(func() { ui.Text(c, label).FontSize(12) })
			if b.Clicked() {
				a.loadPreset(id)
			}
		}

		ui.Box(c).Width(12)
		ui.Box(c).Width(1).Height(18).Background(ui.Hex("#dddddd"))
		ui.Box(c).Width(12)

		// 运行 / 停止
		runLabel := "▶ 运行"
		if a.running {
			runLabel = "■ 停止"
		}
		runBtn := ui.ButtonBase(c).Padding(6, 12).Radius(7).Cursor(ui.CursorPointer).
			Background(ui.Hex("#2f6fed")).TextColor(ui.Hex("#ffffff"))
		runBtn.Children(func() { ui.Text(c, runLabel).FontSize(12) })
		if runBtn.Clicked() {
			if a.running {
				a.stopRun()
			} else {
				a.startRun(c.Now())
			}
		}

		toolBtn(c, "自动布局", func() { a.graph.AutoLayout(flow.LayoutLR); a.graph.FitView(0, 0, 48) })
		toolBtn(c, "适应视图", func() { a.graph.FitView(0, 0, 48) })
		toolBtn(c, "撤销", func() {
			if a.graph.Undo() {
				a.flash("撤销")
			}
		})
		toolBtn(c, "重做", func() {
			if a.graph.Redo() {
				a.flash("重做")
			}
		})
		toolBtn(c, "缩放 −", func() { a.graph.ZoomOut() })
		toolBtn(c, "缩放 +", func() { a.graph.ZoomIn() })

		edgeLabel := "曲线"
		if a.graph.EdgeKind == flow.EdgeSmoothStep {
			edgeLabel = "折线"
		} else if a.graph.EdgeKind == flow.EdgeStraight {
			edgeLabel = "直线"
		}
		eLabel := edgeLabel
		toolBtn(c, eLabel, func() {
			switch a.graph.EdgeKind {
			case flow.EdgeBezier:
				a.graph.EdgeKind = flow.EdgeSmoothStep
			case flow.EdgeSmoothStep:
				a.graph.EdgeKind = flow.EdgeStraight
			default:
				a.graph.EdgeKind = flow.EdgeBezier
			}
			for _, e := range a.graph.Edges {
				e.Kind = a.graph.EdgeKind
			}
		})
	})
}

func toolBtn(c *ui.Context, label string, onClick func()) {
	b := ui.ButtonBase(c).Padding(6, 10).Radius(7).Cursor(ui.CursorPointer).
		Background(ui.Hex("#f7f7f8")).Border(1, ui.Hex("#e5e5e7")).TextColor(ui.Hex("#444444"))
	b.Children(func() { ui.Text(c, label).FontSize(12) })
	if b.Clicked() {
		onClick()
	}
}

func (a *app) palettePanel(c *ui.Context) {
	ui.Column(c).Width(208).HeightPercent(100).Shrink(0).
		Background(ui.Hex("#fafafa")).BorderWidth(0, 1, 0, 0).
		BorderColor(ui.Hex("#e8e8e8")).Padding(12, 10).Gap(8).Children(func() {
		ui.Column(c).Gap(2).Children(func() {
			ui.Text(c, "节点面板").FontSize(13).FontWeight(600)
			ui.Text(c, "点击添加 · 拖端口连线").FontSize(11).TextColor(ui.Hex("#888888"))
		})
		ui.Scroll(c).WidthPercent(100).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).WidthPercent(100).Gap(6).Children(func() {
				for i := range a.palette {
					tpl := a.palette[i]
					accent := flow.RGBHex(tpl.AccentHex)
					row := ui.ButtonBase(c).WidthPercent(100).Padding(9, 10).Radius(8).
						Background(ui.Hex("#ffffff")).Border(1, ui.Hex("#e8e8e8")).Cursor(ui.CursorPointer)
					if row.Hovered() {
						row.Border(1, ui.Hex("#9aa7bd"))
					}
					row.Children(func() {
						ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(9).Children(func() {
							ui.Box(c).Width(5).Height(26).Radius(3).Background(accent).Shrink(0)
							ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
								ui.Text(c, tpl.Title).FontSize(12).FontWeight(500).SingleLine()
								ui.Text(c, tpl.Subtitle).FontSize(10.5).TextColor(ui.Hex("#999999")).SingleLine().Ellipsis("…")
							})
						})
					})
					if row.Clicked() {
						n := a.graph.SpawnFromTemplate(tpl)
						a.flash("已添加 " + n.Title)
					}
				}
			})
		})
		ui.Text(c, "滚轮/双指缩放 · 拖背景平移").FontSize(10.5).TextColor(ui.Hex("#aaaaaa"))
		ui.Text(c, "Shift+拖框选 · Del 删除 · Ctrl+Z 撤销").FontSize(10.5).TextColor(ui.Hex("#aaaaaa"))
	})
}

func (a *app) canvas(c *ui.Context) {
	// 首次拿到尺寸后自适应视图
	if !a.fitted {
		w, h := c.Size()
		if w > 0 && h > 0 {
			a.graph.FitView(w-208, h, 48)
			a.fitted = true
		}
	}
	flow.Canvas(c, a.graph, flow.CanvasOptions{Theme: a.theme})

	ui.Box(c).Absolute().Top(12).Right(14).Children(func() {
		ui.Box(c).Padding(6, 10).Radius(7).Background(ui.Hex("#ffffff")).
			Border(1, ui.Hex("#e2e2e2")).Children(func() {
			ui.Text(c, a.graph.SummaryString()).FontSize(11).TextColor(ui.Hex("#666666"))
		})
	})
}

func (a *app) statusBar(c *ui.Context) {
	ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Padding(7, 12).
		Gap(10).BorderWidth(1, 0, 0, 0).BorderColor(ui.Hex("#e6e6e6")).Children(func() {
		if a.msg != "" && !c.Now().After(a.msgUntil) {
			ui.Text(c, a.msg).FontSize(11.5).TextColor(ui.Hex("#2f6fed"))
			c.After(200 * time.Millisecond)
		} else {
			ui.Text(c, "mygox-ui/flow 示例 · 节点画布可拖拽、连线、框选、撤销重做").
				FontSize(11.5).TextColor(ui.Hex("#888888"))
		}
		ui.Box(c).Grow(1)
		zoomPct := int(a.graph.Viewport.Zoom * 100)
		ui.Text(c, "缩放 "+fmt.Sprintf("%d%%", zoomPct)).FontSize(11).TextColor(ui.Hex("#999999"))
	})
}
