package main

import (
	"fmt"
	"sort"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 连接页排序方式，和截图下拉一致：时间 / 上传量 / 下载量 / 上传速度 / 下载速度。
const (
	connSortTime = iota
	connSortUpload
	connSortDownload
	connSortUploadSpeed
	connSortDownloadSpeed
)

const connPageSize = 50 // 每页 50 条，避免几百条连接每帧建整棵树

var iconNetwork = svgIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="2" y="4" width="20" height="6" rx="1"/><rect x="2" y="14" width="20" height="6" rx="1"/><line x1="6" y1="7" x2="6.01" y2="7"/><line x1="6" y1="17" x2="6.01" y2="17"/></svg>`)

// connectionElapsed 解析 meow 的 RFC3339 开始时间，返回在线时长；解析失败返回 0。
func connectionElapsed(start string) time.Duration {
	if start == "" {
		return 0
	}
	t, err := time.Parse(time.RFC3339, start)
	if err != nil {
		return 0
	}
	d := time.Since(t)
	if d < 0 {
		return 0
	}
	return d
}

// connRelativeTime 把在线时长转成相对文案 key + 参数，跟随界面语言。
func connRelativeTime(d time.Duration) (string, []any) {
	switch {
	case d < time.Minute:
		return "conn.time.seconds", []any{int(d.Seconds())}
	case d < time.Hour:
		return "conn.time.minutes", []any{int(d.Minutes())}
	case d < 24*time.Hour:
		return "conn.time.hours", []any{int(d.Hours())}
	default:
		return "conn.time.days", []any{int(d.Hours() / 24)}
	}
}

// connTitle 是卡片首行："源IP → 目标"。host 为空时用 destinationIP:port 兜底。
func connTitle(conn connectionInfo) string {
	m := conn.Metadata
	dst := m.Host
	if dst == "" {
		dst = m.DestinationIP
		if dst == "" || dst == "None" {
			dst = "—"
		}
		if m.DestinationPort > 0 {
			dst = fmt.Sprintf("%s:%d", dst, m.DestinationPort)
		}
	}
	return fmt.Sprintf("%s → %s", m.SourceIP, dst)
}

// connTypeLabel 是气泡文案："HTTPS(TCP)"。type 首字母大写，network 全大写。
func connTypeLabel(conn connectionInfo) string {
	m := conn.Metadata
	typ := m.Type
	if typ == "" {
		typ = "—"
	}
	net := strings.ToUpper(m.Network)
	if net == "" {
		return typ
	}
	return fmt.Sprintf("%s(%s)", typ, net)
}

// connNodeLabel 是命中的节点名：Chains 第一项是实际出口节点（如 "香港 | HKG 6"），
// 后面是依次命中的策略组（如 "✈️ 起飞"），和截图里显示的一致。
func connNodeLabel(conn connectionInfo) string {
	if len(conn.Chains) == 0 {
		return "—"
	}
	return conn.Chains[0]
}

// sortConnections 按用户选的方式排序。速度用 流量/在线秒数 计算（B/s）。
func sortConnections(list []connectionInfo, mode int) {
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		switch mode {
		case connSortUpload:
			return a.Upload > b.Upload
		case connSortDownload:
			return a.Download > b.Download
		case connSortUploadSpeed:
			ea, eb := connectionElapsed(a.Start).Seconds(), connectionElapsed(b.Start).Seconds()
			if ea < 1 {
				ea = 1
			}
			if eb < 1 {
				eb = 1
			}
			return float64(a.Upload)/ea > float64(b.Upload)/eb
		case connSortDownloadSpeed:
			ea, eb := connectionElapsed(a.Start).Seconds(), connectionElapsed(b.Start).Seconds()
			if ea < 1 {
				ea = 1
			}
			if eb < 1 {
				eb = 1
			}
			return float64(a.Download)/ea > float64(b.Download)/eb
		default: // 时间：最近的在前
			return a.Start > b.Start
		}
	})
}

// connMatches 搜索匹配：目标 host、源 IP、节点链、规则都参与。
func connMatches(conn connectionInfo, q string) bool {
	if q == "" {
		return true
	}
	q = strings.ToLower(q)
	if strings.Contains(strings.ToLower(connTitle(conn)), q) ||
		strings.Contains(strings.ToLower(connNodeLabel(conn)), q) ||
		strings.Contains(strings.ToLower(conn.Metadata.SourceIP), q) ||
		strings.Contains(strings.ToLower(conn.Rule), q) ||
		strings.Contains(strings.ToLower(conn.RulePayload), q) {
		return true
	}
	for _, c := range conn.Chains {
		if strings.Contains(strings.ToLower(c), q) {
			return true
		}
	}
	return false
}

// connectionsPage 连接管理页：活动/已关闭标签、搜索、排序、连接卡片列表。
func (a *app) connectionsPage() {
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12, 10, 20, 10), s.Gap(10)).Children(func() {
		ui.Dynamic(func() {
			a.revs.ui.Get()
			a.connectionsContent()
		})
	})
}

func (a *app) connectionsContent() {
	ui.Column().Style(s.Gap(10)).Children(func() {
		// 顶部工具栏：活动/已关闭 + 搜索 + 排序 + 关闭全部。
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			active := len(a.connections)
			closed := len(a.closedConnections)
			labels := []func() string{
				func() string { return trf("conn.tab.active", active) },
				func() string { return trf("conn.tab.closed", closed) },
			}
			tabSig := a.I(&a.connTab)
			parts := segmentedWithPointer(tabSig, func() {
				// 同标题栏排序控件：Signal 的新值要写回字段，
				// 否则随后的 bumpUI 会把选中项同步回旧值，点击看起来无效。
				a.connTab = tabSig.Peek()
				a.connPageIndex = 0
				a.bumpUI()
			}, false, labels...)
			parts.Group.Label("conn.tabs")

			a.input(&a.connFilter).Placeholder(tr("conn.search")).Style(s.Grow(1), s.FontSize(12)).
				OnChange(func() { a.bumpUI() })
			sortOpts := a.connSortOptions()
			// 首次进入或切换语言后，选中项文案会变；按当前排序索引重新取新语言的文案。
			if a.connSortIndex(a.connSortLabel) < 0 {
				idx := a.connSort
				if idx < 0 || idx >= len(sortOpts) {
					idx = connSortTime
				}
				a.connSortLabel = sortOpts[idx]
				a.connSortApplied = a.connSortLabel
			}
			a.choice(&a.connSortLabel, sortOpts).Style(s.Width(110), s.FontSize(12)).
				OnChange(func() {
					a.connSortApplied = a.connSortLabel
					a.connSort = a.connSortIndex(a.connSortLabel)
					a.connPageIndex = 0
					a.bumpUI()
				})
			ui.Button(tr("conn.closeAll")).Style(s.Width(80), s.FontSize(12)).OnClick(func() {
				a.closeAllConnections()
				a.bumpUI()
			})
		})

		// 当前标签的数据源：活动连接或本地记录的已关闭连接。
		list := a.connections
		if a.connTab == 1 {
			list = a.closedConnections
		}
		filtered := make([]connectionInfo, 0, len(list))
		q := strings.TrimSpace(a.connFilter)
		for _, conn := range list {
			if connMatches(conn, q) {
				filtered = append(filtered, conn)
			}
		}
		sortConnections(filtered, a.connSort)

		if len(filtered) == 0 {
			ui.Text(tr("conn.empty")).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(12))
			return
		}

		pages := (len(filtered) + connPageSize - 1) / connPageSize
		if a.connPageIndex >= pages {
			a.connPageIndex = pages - 1
		}
		if a.connPageIndex < 0 {
			a.connPageIndex = 0
		}
		start := a.connPageIndex * connPageSize
		end := start + connPageSize
		if end > len(filtered) {
			end = len(filtered)
		}
		ui.Text(trf("conn.page", a.connPageIndex+1, pages, len(filtered))).
			Style(s.TextColor(s.Palette.TextMuted), s.FontSize(12))
		for _, conn := range filtered[start:end] {
			a.connectionCard(conn)
		}
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Button(tr("conn.prev")).Style(s.Width(70), s.FontSize(12)).Disabled(a.connPageIndex <= 0).
				OnClick(func() { a.connPageIndex--; a.bumpUI() })
			ui.Button(tr("conn.next")).Style(s.Width(70), s.FontSize(12)).Disabled(a.connPageIndex >= pages-1).
				OnClick(func() { a.connPageIndex++; a.bumpUI() })
		})
	})
}

// connectionCard 画一条连接卡片，仿 Verge：首行 "源IP → 目标" + 相对时间 + 关闭，
// 第二行三个气泡：类型(网络) / 节点 / 上传下载。
func (a *app) connectionCard(conn connectionInfo) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(10, 14), s.Background(paleCardBackground()), s.Radius(10),
		s.BorderWidth(1), s.BorderColor(cardBorder())).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Icon(iconNetwork).Style(s.FontSize(16), s.TextColor(s.Palette.Accent))
			ui.Text(connTitle(conn)).Style(s.Grow(1), s.FontSize(13))

			key, args := connRelativeTime(connectionElapsed(conn.Start))
			ui.Text(trf(key, args...)).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(12))
			a.connCloseButton(conn)
		})
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			connChip(connTypeLabel(conn))
			connChip(connNodeLabel(conn))
			connChip(fmt.Sprintf("↑ %s ↓ %s", formatBytes(conn.Upload), formatBytes(conn.Download)))
		})
	})
}

// connCloseButton 是连接卡片上的断开按钮：复用通用危险图标按钮。
func (a *app) connCloseButton(conn connectionInfo) {
	c := ui.Current()
	smallDangerIconButton(c.Theme(), tr("conn.closeOne"), iconClose, func() {
		a.closeConnection(conn)
	})
}

// connChip 画连接卡片第二行的小气泡：浅灰底、细边框、圆角。
func connChip(text string) {
	ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Padding(3, 8), s.Radius(6), s.Background(s.Palette.
		Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border)).Children(func() {
		ui.Text(text).Style(s.FontSize(11), s.TextColor(s.Palette.Text))
	})
}

// connSortOptions 返回排序下拉的文案列表（跟随语言）。
func (a *app) connSortOptions() []string {
	return []string{
		tr("conn.sort.time"),
		tr("conn.sort.upload"),
		tr("conn.sort.download"),
		tr("conn.sort.uploadSpeed"),
		tr("conn.sort.downloadSpeed"),
	}
}

// connSortIndex 把下拉选中的文案映射回排序常量；找不到返回 -1（首次进入或语言刚切换）。
func (a *app) connSortIndex(label string) int {
	for i, opt := range a.connSortOptions() {
		if opt == label {
			return i
		}
	}
	return -1
}

// closeConnection 断开一条连接，并从活动列表移到已关闭列表（meow 不保留历史）。
func (a *app) closeConnection(conn connectionInfo) {
	a.runAction(func(cl *meowClient) error {
		return cl.closeConnection(conn.ID)
	}, trf("conn.closed", connTitle(conn)))
	// 本地记录到已关闭列表；下一轮刷新活动列表时它就不在了。
	a.closedConnections = append([]connectionInfo{conn}, a.closedConnections...)
	if len(a.closedConnections) > maxClosedConnections {
		a.closedConnections = a.closedConnections[:maxClosedConnections]
	}
}

// closeAllConnections 断开全部活动连接。
func (a *app) closeAllConnections() {
	a.runAction(func(cl *meowClient) error {
		return cl.do("DELETE", "/connections", nil, nil, 5*time.Second)
	}, tr("conn.closedAll"))
	a.closedConnections = append(a.closedConnections, a.connections...)
	if len(a.closedConnections) > maxClosedConnections {
		a.closedConnections = a.closedConnections[len(a.closedConnections)-maxClosedConnections:]
	}
	a.connections = nil
}
