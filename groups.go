package main

import (
	"strconv"

	"github.com/egoist/mygo/style"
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

func (a *app) groupPage() {
	c := ui.Current()
	t := c.Theme()
	if len(a.proxyNames) == 0 && len(a.proxies) > 0 {
		a.proxyNames = a.sortedProxyNames()
		a.proxyChecked = make([]bool, len(a.proxyNames))
	}
	ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(12, 10, 20, 10), style.Gap(10)).Children(func() {
		ui.Dynamic(func() {
			a.revs.ui.Get()
			a.groupsPageContent(t)
		})
	})
}

func (a *app) groupsPageContent(t *ui.Theme) {
	paleCard(tr("group.create.title"), func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			a.input(&a.groupName).Placeholder(tr("group.name")).Style(style.Width(150), style.FontSize(12))
			a.choice(&a.groupType, []string{"select", "url-test", "fallback"}).Style(style.FontSize(12))
			a.input(&a.groupURL).Placeholder(tr("group.testURL")).Style(style.Width(170), style.FontSize(12))
			a.input(&a.groupInterval).Placeholder(tr("group.interval")).Style(style.Width(90), style.FontSize(12))
			a.input(&a.groupTolerance).Placeholder(tr("group.tolerance")).Style(style.Width(90), style.FontSize(12))
			ui.PrimaryButton(tr("group.create")).Style(style.FontSize(12)).OnClick(func() {
				a.createGroup()
				a.bumpUI()
			})
		})
		ui.Text(tr("group.members")).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(12))
		// 成员区加边框和圆角，和卡片内容区分开；高度放大到 180，能显示更多行。
		ui.ScrollView().Style(style.Height(180), style.Padding(8, 8, 8, 8), style.Radius(8), style.Background(cardBackground()),
			style.BorderWidth(1), style.BorderColor(style.Palette.Border)).Children(func() {
			ui.Row().Style(style.Wrap(true), style.Gap(6)).Children(func() {
				for i := range a.proxyNames {
					if i >= len(a.proxyChecked) {
						break
					}
					a.checkbox(&a.proxyChecked[i], a.proxyNames[i]).Style(style.FontSize(12), style.Width(150))
				}
			})
		})
	})

	paleCard(tr("group.list.title"), func() {
		if len(a.groups) == 0 {
			ui.Text(tr("group.empty")).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(12))
			return
		}
		ui.Column().Style(style.Gap(8)).Children(func() {
			for _, g := range a.groups {
				group := g
				ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
					ui.Text(group.Name).Style(style.Grow(1), style.FontSize(12))
					ui.Badge(group.Type).Style(style.FontSize(11))
					ui.Text(trf("group.memberCount", len(group.Proxies))).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(12))
					ui.Button(tr("sub.delete")).Style(style.FontSize(12)).OnClick(func() {
						a.deleteGroup(group.Name)
						a.bumpUI()
					})
				})
			}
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
