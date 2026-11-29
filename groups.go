package main

import (
	"strconv"

	"github.com/egoist/mygo/ui"
)

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func intPtr(s string) *int {
	if s == "" {
		return nil
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return nil
	}
	return &v
}

func (a *app) groupPage(c *ui.Context) {
	t := c.Theme()
	if len(a.proxyNames) == 0 && len(a.proxies) > 0 {
		a.proxyNames = a.sortedProxyNames()
		a.proxyChecked = make([]bool, len(a.proxyNames))
	}
	ui.Scroll(c).Fill().Padding(12, 10, 20, 10).Gap(10).Children(func() {
		card(c, tr("group.create.title"), func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.TextInput(c, &a.groupName).Placeholder(tr("group.name")).Width(150).FontSize(12)
				ui.Select(c, &a.groupType, []string{"select", "url-test", "fallback"}).FontSize(12)
				ui.TextInput(c, &a.groupURL).Placeholder(tr("group.testURL")).Width(170).FontSize(12)
				ui.TextInput(c, &a.groupInterval).Placeholder(tr("group.interval")).Width(90).FontSize(12)
				ui.TextInput(c, &a.groupTolerance).Placeholder(tr("group.tolerance")).Width(90).FontSize(12)
				if ui.PrimaryButton(c, tr("group.create")).FontSize(12).Clicked() {
					a.createGroup()
				}
			})
			ui.Text(c, tr("group.members")).TextColor(t.TextMuted).FontSize(12)
			// 成员区加边框和圆角，和卡片内容区分开；高度放大到 180，能显示更多行。
			ui.Scroll(c).Height(180).Padding(8, 8, 8, 8).Radius(8).
				Background(cardBackground(t)).Border(1, t.Border).Children(func() {
					// 每项固定宽度 + 自动换行：一行排多个节点，列表高度缩到原来的几分之一，
					// 滚动条变大、滑动更稳。不用动态列数，避免窗口拖动时列数在临界点横跳。
					ui.Row(c).Wrap().Gap(6).Children(func() {
						for i, name := range a.proxyNames {
							ui.Checkbox(c, &a.proxyChecked[i], name).FontSize(12).Width(150)
						}
					})
				})
		})

		card(c, tr("group.list.title"), func() {
			if len(a.groups) == 0 {
				ui.Text(c, tr("group.empty")).TextColor(t.TextMuted).FontSize(12)
				return
			}
			ui.Column(c).Gap(8).Children(func() {
				for _, g := range a.groups {
					group := g
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, group.Name).Grow(1).FontSize(12)
						ui.Badge(c, group.Type).FontSize(11)
						ui.Text(c, trf("group.memberCount", len(group.Proxies))).TextColor(t.TextMuted).FontSize(12)
						if ui.Button(c, tr("sub.delete")).FontSize(12).Clicked() {
							a.deleteGroup(group.Name)
						}
					})
				}
			})
		})
	})
}

func (a *app) createGroup() {
	members := make([]string, 0)
	for i, yes := range a.proxyChecked {
		if yes && i < len(a.proxyNames) {
			members = append(members, a.proxyNames[i])
		}
	}
	g := proxyGroup{
		Name:      a.groupName,
		Type:      a.groupType,
		Proxies:   members,
		URL:       strPtr(a.groupURL),
		Interval:  intPtr(a.groupInterval),
		Tolerance: intPtr(a.groupTolerance),
	}
	name := a.groupName
	a.runAction(func(cl *meowClient) error {
		return cl.createGroup(g)
	}, trf("group.created", name))
	a.groupName, a.groupURL, a.groupInterval, a.groupTolerance = "", "", "", ""
	for i := range a.proxyChecked {
		a.proxyChecked[i] = false
	}
}

func (a *app) deleteGroup(name string) {
	a.runAction(func(cl *meowClient) error {
		return cl.deleteGroup(name)
	}, trf("group.deleted", name))
}
