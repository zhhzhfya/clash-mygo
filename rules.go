package main

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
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

func (a *app) rulePage() {
	c := ui.Current()
	t := c.Theme()
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12, 10, 20, 10), s.Gap(10)).Children(func() {
		card(tr("rule.add.title"), func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Dynamic(func() {
					a.revs.ui.Get()
					a.choice(&a.ruleType, []string{
						"DOMAIN", "DOMAIN-SUFFIX", "DOMAIN-KEYWORD", "DOMAIN-REGEX",
						"IP-CIDR", "IP-CIDR6", "GEOIP", "PROCESS-NAME", "MATCH",
					}).Style(s.FontSize(12))
					a.input(&a.rulePayload).Placeholder(tr("rule.payload")).Style(s.Grow(1), s.FontSize(12))
					a.choice(&a.ruleTarget, a.ruleTargets()).Style(s.FontSize(12))
				})
				ui.PrimaryButton(tr("rule.add")).Style(s.FontSize(12)).OnClick(func() {
					a.addRule()
					a.bumpUI()
				})
			})
		})

		ui.Dynamic(func() {
			a.revs.ui.Get()
			a.ruleListSection(t)
		})
	})
}

// ruleListSection 画规则列表卡片，随规则数据、过滤词和分页变化重建。
func (a *app) ruleListSection(t *ui.Theme) {
	card(trf("rule.list.title", len(a.rules)), func() {
		filter := strings.ToLower(a.ruleFilter)
		// 过滤结果只在搜索词或数据变化时重算，避免 1 万次字符串格式化。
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

		// 分页：新 ui.Table 只为当前页建行。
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
		ui.Row().Style(s.Height(30), s.Align(s.Center), s.Gap(8), s.Padding(0, 0, 8, 0)).Children(func() {
			ui.Row().Style(s.Height(30), s.Align(s.Center), s.Gap(4), s.Background(s.Palette.SurfaceHover),
				s.Radius(999), s.Padding(0, 10, 0, 10)).Children(func() {
				ui.Icon(iconSearch).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
				a.input(&a.ruleFilter).Placeholder(tr("rule.filter")).Style(s.FontSize(12), s.Background(s.Transparent),
					s.Padding(0, 0), s.Height(30), s.Width(138), s.BorderWidth(0, 0, 0, 0)).FocusRingColor(s.Color{}).
					OnChange(func() { a.bumpUI() })
			})
			if len(filtered) > 0 {
				ui.Text(trf("rule.page", a.rulePageIndex+1, pages, len(filtered))).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(12))
				ui.Button(tr("rule.prev")).Style(s.Width(70), s.FontSize(12)).Disabled(a.rulePageIndex <= 0).
					OnClick(func() { a.rulePageIndex--; a.bumpUI() })
				ui.Button(tr("rule.next")).Style(s.Width(70), s.FontSize(12)).Disabled(a.rulePageIndex >= pages-1).
					OnClick(func() { a.rulePageIndex++; a.bumpUI() })
			}
		})
		if len(filtered) == 0 {
			ui.Text(tr("rule.empty")).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(12))
			return
		}
		// 表头文字留空，改用 HeaderCell 以常规字重自绘，去掉粗体。
		titles := []string{"#", tr("rule.col.rule"), tr("rule.col.actions")}
		cols := []ui.TableColumn{
			{Title: "", ID: "idx", Width: 60},
			{Title: "", ID: "rule", Width: 380},
			{Title: "", ID: "actions", Width: 150},
		}
		ui.Table(page, func(r meowRule) int { return r.Index }, cols, func(r meowRule, col int) {
			switch col {
			case 0:
				ui.Textf("#%d", r.Index).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(12))
			case 1:
				ui.Text(ruleText(r)).Style(s.SingleLine(true), s.FontSize(12))
			case 2:
				ui.Row().Style(s.Gap(4)).Children(func() {
					idx := r.Index
					ruleMoveButton(t, tr("rule.moveUp"), iconChevronUp, idx > 0, func() {
						a.reorderRule(idx, idx-1)
					})
					ruleMoveButton(t, tr("rule.moveDown"), iconChevronDn, idx < len(a.rules)-1, func() {
						a.reorderRule(idx, idx+1)
					})
					smallDangerIconButton(t, tr("rule.delete"), iconClose, func() {
						a.deleteRule(idx)
					})
				})
			}
		}).HeaderCell(func(cell ui.Element, col int) {
			ui.Text(titles[col]).Style(s.SingleLine(true), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		}).Style(s.Grow(1))
	})
}

// ruleMoveButton 是规则行的上移/下移图标按钮：浅色 #fcfcfc 圆底 + 灰色箭头（深色平时透明），hover 淡灰 #f5f7f9；
// 到边界（第一行不能再上移、末行不能再下移）时禁用，图标变淡且不响应点击。
func ruleMoveButton(_ *ui.Theme, label string, icon *ui.SVG, enabled bool, fn func()) {
	cursor := s.CursorPointer
	attrs := []s.Attr{
		s.Width(24), s.Height(24), s.Align(s.Center), s.Justify(s.Center), s.Radius(999),
		s.Cursor(cursor), s.Background(themeGhostButtonBg),
	}
	fg := s.Palette.TextMuted
	if enabled {
		attrs = append(attrs, s.Hover(s.Background(themeGhostButtonHoverBg)))
	} else {
		attrs = append(attrs, s.Cursor(s.CursorDefault))
		fg = s.Palette.TextMuted.Alpha(0.35)
	}
	b := ui.ButtonBase().Label(label).Style(attrs...).Disabled(!enabled)
	b.Children(func() {
		ui.Icon(icon).Style(s.FontSize(11), s.TextColor(fg))
	}).OnClick(func() {
		if enabled {
			fn()
		}
	})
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
