package main

import (
	"fmt"
	"sort"
	"strings"
	"time"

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
func (a *app) connectionsPage(c *ui.Context) {
	t := c.Theme()
	ui.Scroll(c).Fill().Padding(12, 10, 20, 10).Gap(10).Children(func() {
		ui.Column(c).Gap(10).Children(func() {
			// 顶部工具栏：活动/已关闭 + 搜索 + 排序 + 关闭全部。
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				active := len(a.connections)
				closed := len(a.closedConnections)
				labels := []string{trf("conn.tab.active", active), trf("conn.tab.closed", closed)}
				parts := segmentedWithPointer(c, &a.connTab, labels...)
				parts.Track.Label("conn.tabs")
				if parts.Track.Changed() {
					a.connPageIndex = 0
				}

				ui.TextInput(c, &a.connFilter).Placeholder(tr("conn.search")).Grow(1).FontSize(12)
				sortOpts := a.connSortOptions()
				// 首次进入或切换语言后，选中项文案会变；按当前排序索引重新取新语言的文案，
				// 这样切语言不会把用户选的排序重置成"时间"。
				if a.connSortIndex(a.connSortLabel) < 0 {
					idx := a.connSort
					if idx < 0 || idx >= len(sortOpts) {
						idx = connSortTime
					}
					a.connSortLabel = sortOpts[idx]
					a.connSortApplied = a.connSortLabel
				}
				ui.Select(c, &a.connSortLabel, sortOpts).Width(110).FontSize(12)
				if a.connSortLabel != a.connSortApplied {
					a.connSortApplied = a.connSortLabel
					a.connSort = a.connSortIndex(a.connSortLabel)
					a.connPageIndex = 0
				}
				if ui.Button(c, tr("conn.closeAll")).Width(80).FontSize(12).Clicked() {
					a.closeAllConnections()
				}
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
				ui.Text(c, tr("conn.empty")).TextColor(t.TextMuted).FontSize(12)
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
			ui.Text(c, trf("conn.page", a.connPageIndex+1, pages, len(filtered))).
				TextColor(t.TextMuted).FontSize(12)
			for _, conn := range filtered[start:end] {
				a.connectionCard(c, conn)
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if ui.Button(c, tr("conn.prev")).Width(70).FontSize(12).Clicked() && a.connPageIndex > 0 {
					a.connPageIndex--
				}
				if ui.Button(c, tr("conn.next")).Width(70).FontSize(12).Clicked() && a.connPageIndex < pages-1 {
					a.connPageIndex++
				}
			})
		})
	})
}

// connectionCard 画一条连接卡片，仿 Verge：首行 "源IP → 目标" + 相对时间 + 关闭，
// 第二行三个气泡：类型(网络) / 节点 / 上传下载。
func (a *app) connectionCard(c *ui.Context, conn connectionInfo) {
	t := c.Theme()
	ui.Column(c).FillWidth().Gap(8).Padding(10, 14).Background(cardBackground(t)).Radius(10).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Icon(c, iconNetwork).FontSize(16).TextColor(t.Accent)
			ui.Text(c, connTitle(conn)).Grow(1).FontSize(13)

			key, args := connRelativeTime(connectionElapsed(conn.Start))
			ui.Text(c, trf(key, args...)).TextColor(t.TextMuted).FontSize(12)
			a.connCloseButton(c, conn)
		})
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			connChip(c, connTypeLabel(conn))
			connChip(c, connNodeLabel(conn))
			connChip(c, fmt.Sprintf("↑ %s ↓ %s", formatBytes(conn.Upload), formatBytes(conn.Download)))
		})
	})
}

// connCloseButton 是连接卡片上的断开按钮：复用通用危险图标按钮。
func (a *app) connCloseButton(c *ui.Context, conn connectionInfo) {
	smallDangerIconButton(c, c.Theme(), tr("conn.closeOne"), iconClose, func() {
		a.closeConnection(conn)
	})
}

// connChip 画连接卡片第二行的小气泡：浅灰底、细边框、圆角。
func connChip(c *ui.Context, text string) {
	t := c.Theme()
	ui.Row(c).Center().Padding(3, 8).Radius(6).
		Background(t.Surface).Border(1, t.Border).Children(func() {
		ui.Text(c, text).FontSize(11).TextColor(t.Text)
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
}

// closeAllConnections 断开全部活动连接。
func (a *app) closeAllConnections() {
	a.runAction(func(cl *meowClient) error {
		return cl.do("DELETE", "/connections", nil, nil, 5*time.Second)
	}, tr("conn.closedAll"))
	a.closedConnections = append(a.closedConnections, a.connections...)
	a.connections = nil
}
