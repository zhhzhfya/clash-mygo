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
	ui.Scroll(c).Fill().Padding(0, 12, 20, 12).Gap(14).Children(func() {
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
			ui.SearchField(c, &a.ruleFilter).Placeholder(tr("rule.filter")).FontSize(12).Padding(0, 0, 10, 0)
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
			if len(filtered) == 0 {
				ui.Text(c, tr("rule.empty")).TextColor(t.TextMuted).FontSize(12)
				return
			}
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

			ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(0, 0, 8, 0).Children(func() {
				ui.Text(c, trf("rule.page", a.rulePageIndex+1, pages, len(filtered))).TextColor(t.TextMuted).FontSize(12)
				if ui.Button(c, tr("rule.prev")).Width(70).FontSize(12).Clicked() && a.rulePageIndex > 0 {
					a.rulePageIndex--
				}
				if ui.Button(c, tr("rule.next")).Width(70).FontSize(12).Clicked() && a.rulePageIndex < pages-1 {
					a.rulePageIndex++
				}
			})
			cols := []ui.TableColumn{
				{Title: "#", Width: 60},
				{Title: tr("rule.col.rule"), Width: 500},
				{Title: tr("rule.col.actions"), Width: 150},
			}
			ui.Table(c, nil, cols, len(page), func(row, col int) {
				r := page[row]
				switch col {
				case 0:
					ui.Text(c, fmt.Sprintf("#%d", r.Index)).TextColor(t.TextMuted).FontSize(12)
				case 1:
					ui.Text(c, ruleText(r)).SingleLine().FontSize(12)
				case 2:
					ui.Row(c).Gap(6).Children(func() {
						idx := r.Index
						if ui.Button(c, "↑").Width(28).FontSize(12).Clicked() && idx > 0 {
							a.reorderRule(idx, idx-1)
						}
						if ui.Button(c, "↓").Width(28).FontSize(12).Clicked() && idx < len(a.rules)-1 {
							a.reorderRule(idx, idx+1)
						}
						if ui.Button(c, "✕").Width(28).FontSize(12).Clicked() {
							a.deleteRule(idx)
						}
					})
				}
			}).Grow(1)
		})
	})
}

func (a *app) addRule() {
	ruleType, payload, target := a.ruleType, a.rulePayload, a.ruleTarget
	var rule string
	if ruleType == "MATCH" {
		rule = "MATCH," + target
	} else if payload == "" {
		a.status = tr("rule.needPayload")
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
