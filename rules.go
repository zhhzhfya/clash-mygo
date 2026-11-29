package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

func ruleText(r meowRule) string {
	if r.Type == "MATCH" {
		return fmt.Sprintf("MATCH,%s", r.Proxy)
	}
	if r.Payload == "" {
		return fmt.Sprintf("%s,%s", r.Type, r.Proxy)
	}
	return fmt.Sprintf("%s,%s,%s", r.Type, r.Payload, r.Proxy)
}

func (a *app) ruleTargets() []string {
	// 下拉框每帧都会请求选项；337 个分组 + 62 个节点排序一次就够了。
	if a.targetsVersion == a.rulesVersion && len(a.ruleTargetsList) > 0 {
		return a.ruleTargetsList
	}
	targets := []string{"DIRECT", "REJECT", "REJECT-DROP"}
	seen := map[string]bool{"DIRECT": true, "REJECT": true, "REJECT-DROP": true}
	for _, g := range a.groups {
		if !seen[g.Name] {
			seen[g.Name] = true
			targets = append(targets, g.Name)
		}
	}
	for _, p := range a.sortedProxyNames() {
		if !seen[p] {
			seen[p] = true
			targets = append(targets, p)
		}
	}
	a.ruleTargetsList = targets
	a.targetsVersion = a.rulesVersion
	return targets
}

func (a *app) rulePage(c *ui.Context) {
	t := c.Theme()
	ui.Scroll(c).Fill().Padding(12, 10, 20, 10).Gap(10).Children(func() {
		card(c, tr("rule.add.title"), func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Select(c, &a.ruleType, []string{
					"DOMAIN", "DOMAIN-SUFFIX", "DOMAIN-KEYWORD", "DOMAIN-REGEX",
					"IP-CIDR", "IP-CIDR6", "GEOIP", "PROCESS-NAME", "MATCH",
				}).FontSize(12)
				ui.TextInput(c, &a.rulePayload).Placeholder(tr("rule.payload")).Grow(1).FontSize(12)
				ui.Select(c, &a.ruleTarget, a.ruleTargets()).FontSize(12)
				if ui.PrimaryButton(c, tr("rule.add")).FontSize(12).Clicked() {
					a.addRule()
				}
			})
		})

		card(c, trf("rule.list.title", len(a.rules)), func() {
			filter := strings.ToLower(a.ruleFilter)
			// 过滤结果只在搜索词或数据变化时重算，避免每帧 1 万次字符串格式化。
			if a.filterApplied != filter || a.filterVersion != a.rulesVersion {
				a.filteredRules = a.filteredRules[:0]
				if filter == "" {
					a.filteredRules = append(a.filteredRules, a.rules...)
				} else {
					for _, r := range a.rules {
						if strings.Contains(strings.ToLower(ruleText(r)), filter) {
							a.filteredRules = append(a.filteredRules, r)
						}
					}
				}
				a.filterApplied = filter
				a.filterVersion = a.rulesVersion
			}
			filtered := a.filteredRules

			// 分页：ui.Table 会为每一行建节点，每帧只构建当前页的 100 行。
			const pageSize = 100
			pages := (len(filtered) + pageSize - 1) / pageSize
			if a.rulePageIndex >= pages {
				a.rulePageIndex = pages - 1
			}
			if a.rulePageIndex < 0 {
				a.rulePageIndex = 0
			}
			start := a.rulePageIndex * pageSize
			end := start + pageSize
			if end > len(filtered) {
				end = len(filtered)
			}
			page := filtered[start:end]

			// 搜索框 + 分页合成一行：胶囊搜索框（输入框 138px）→ 页/条数 → 上一页 → 下一页。
			ui.Row(c).Height(30).AlignItems(ui.Center).Gap(8).Padding(0, 0, 8, 0).Children(func() {
				// 胶囊搜索框：浅灰底 + 放大镜图标，输入框自身无边框、无蓝色聚焦环。
				ui.Row(c).Height(30).AlignItems(ui.Center).Gap(4).
					Background(t.SurfaceHover).Radius(999).Padding(0, 10, 0, 10).Children(func() {
					ui.Icon(c, iconSearch).FontSize(13).TextColor(t.TextMuted)
					ui.TextInput(c, &a.ruleFilter).Placeholder(tr("rule.filter")).FontSize(12).
						Background(ui.Color{}).BorderWidth(0, 0, 0, 0).Padding(0, 0).
						FocusRingColor(ui.Color{}).Height(30).Width(138)
				})
				if len(filtered) > 0 {
					ui.Text(c, trf("rule.page", a.rulePageIndex+1, pages, len(filtered))).TextColor(t.TextMuted).FontSize(12)
					if ui.Button(c, tr("rule.prev")).Width(70).FontSize(12).Clicked() && a.rulePageIndex > 0 {
						a.rulePageIndex--
					}
					if ui.Button(c, tr("rule.next")).Width(70).FontSize(12).Clicked() && a.rulePageIndex < pages-1 {
						a.rulePageIndex++
					}
				}
			})
			if len(filtered) == 0 {
				ui.Text(c, tr("rule.empty")).TextColor(t.TextMuted).FontSize(12)
				return
			}
			// 表头文字：ui.Table 内部把 Title 画成粗体(FontWeight 600)，
			// 这里把 Title 留空，改用 HeaderCell 以常规字重自绘，去掉粗体。
			titles := []string{"#", tr("rule.col.rule"), tr("rule.col.actions")}
			cols := []ui.TableColumn{
				{Title: "", ID: "idx", Width: 60},
				{Title: "", ID: "rule", Width: 380},
				{Title: "", ID: "actions", Width: 150},
			}
			// 每帧重设回调，让闭包捕获到当前帧的 context/theme/文案；
			// ListState 本身持久化在 app 上，列宽和滚动位置才不会丢。
			a.ruleListState.HeaderCell = func(cell ui.Element, col int) {
				ui.Text(c, titles[col]).SingleLine().FontSize(12).TextColor(t.TextMuted)
			}
			ui.Table(c, &a.ruleListState, cols, len(page), func(row, col int) {
				r := page[row]
				switch col {
				case 0:
					ui.Text(c, fmt.Sprintf("#%d", r.Index)).TextColor(t.TextMuted).FontSize(12)
				case 1:
					ui.Text(c, ruleText(r)).SingleLine().FontSize(12)
				case 2:
					ui.Row(c).Gap(4).Children(func() {
						idx := r.Index
						// 上移/下移用轻量图标按钮（灰色 hover），到边界时禁用。
						ruleMoveButton(c, t, tr("rule.moveUp"), iconChevronUp, idx > 0, func() {
							a.reorderRule(idx, idx-1)
						})
						ruleMoveButton(c, t, tr("rule.moveDown"), iconChevronDn, idx < len(a.rules)-1, func() {
							a.reorderRule(idx, idx+1)
						})
						// 删除用危险图标按钮（红色 hover）。
						smallDangerIconButton(c, t, tr("rule.delete"), iconClose, func() {
							a.deleteRule(idx)
						})
					})
				}
			}).Grow(1)
		})
	})
}

// ruleMoveButton 是规则行的上移/下移图标按钮：平时透明底 + 灰色箭头，hover 灰底；
// 到边界（第一行不能再上移、末行不能再下移）时禁用，图标变淡且不响应点击。
func ruleMoveButton(c *ui.Context, t *ui.Theme, label string, icon *ui.SVG, enabled bool, fn func()) {
	b := ui.ButtonBase(c).Label(label).Width(24).Height(24).Center().Radius(999).Cursor(ui.CursorPointer)
	if !enabled {
		b.Cursor(ui.CursorDefault)
	}
	if b.Hovered() && enabled {
		b.Background(t.SurfaceHover)
	} else {
		b.Background(ui.Color{})
	}
	fg := t.TextMuted
	if !enabled {
		fg = ui.RGBA(0, 0, 0, 0.2)
	}
	if b.Children(func() {
		ui.Icon(c, icon).FontSize(11).TextColor(fg)
	}).Clicked() && enabled {
		fn()
	}
}

func (a *app) addRule() {
	ruleType, payload, target := a.ruleType, a.rulePayload, a.ruleTarget
	var rule string
	if ruleType == "MATCH" {
		rule = "MATCH," + target
	} else if payload == "" {
		a.setStatus("rule.needPayload")
		return
	} else {
		rule = ruleType + "," + payload + "," + target
	}
	a.runAction(func(cl *meowClient) error {
		return cl.appendRule(rule)
	}, tr("rule.added"))
	a.rulePayload = ""
}

func (a *app) deleteRule(index int) {
	a.runAction(func(cl *meowClient) error {
		return cl.deleteRule(index)
	}, tr("rule.deleted"))
}

func (a *app) reorderRule(from, to int) {
	a.runAction(func(cl *meowClient) error {
		return cl.reorderRule(from, to)
	}, tr("rule.reordered"))
}
