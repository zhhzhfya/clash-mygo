package main

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// tunAutoRouteMode 把 meow-rs 的 auto-route 值归一成界面可读字符串：
// true/global → global，false/空 → off，fake-ip 保持原值。
func tunAutoRouteMode(v any) string {
	switch x := v.(type) {
	case bool:
		if x {
			return "global"
		}
		return "off"
	case string:
		switch strings.ToLower(x) {
		case "", "false":
			return "off"
		case "true":
			return "global"
		default:
			return strings.ToLower(x)
		}
	default:
		return "off"
	}
}

// syncTUNDraft 把内核当前 TUN 配置同步到页面缓冲。用户正在编辑时不覆盖。
func (a *app) syncTUNDraft() {
	a.tunEnabled = a.cfg.TUNEnable
	a.tunDevice = a.cfg.TUN.Device
	a.tunMTU = strconv.Itoa(a.cfg.TUN.MTU)
	a.tunDNSHijack = strings.Join(a.cfg.TUN.DNSHijack, ", ")
	a.tunAutoRoute = tunAutoRouteMode(a.cfg.TUN.AutoRoute) != "off"
	a.tunInterface = strings.TrimSpace(a.cfg.TUN.OutboundInterface)
	a.tunAutoInterface = a.tunInterface == ""
}

// applyTUNPatchLocal 在 PATCH 成功后立即把值写回本地 cfg，
// 避免 refresh 返回前侧栏开关和页面缓冲闪回旧值。
func applyTUNPatchLocal(cfg *meowConfig, patch map[string]any) {
	for k, v := range patch {
		switch k {
		case "enable":
			b, _ := v.(bool)
			cfg.TUNEnable = b
			cfg.TUN.Enable = b
		case "device":
			s, _ := v.(string)
			cfg.TUN.Device = s
		case "mtu":
			cfg.TUN.MTU = kernelInt(v)
		case "auto-route":
			cfg.TUN.AutoRoute = v
		case "outbound-interface":
			s, _ := v.(string)
			cfg.TUN.OutboundInterface = s
		case "dns-hijack":
			if list, ok := v.([]string); ok {
				cfg.TUN.DNSHijack = list
			}
		case "stack":
			s, _ := v.(string)
			cfg.TUN.Stack = s
		}
	}
}

// parseDNSHijack 把输入框里的 "any:53, 1.1.1.1:53" 解析成 meow 需要的数组。
// 留空表示显式关闭 DNS 劫持。
func parseDNSHijack(s string) []string {
	parts := strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == '\n' || r == ' ' || r == ';'
	})
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// tunPage 是虚拟网卡（TUN）设置页，只展示 meow-rs 真正支持的属性。
// 截图里的严格路由、排除自定义网段、gVisor/Mips 堆栈在 meow-rs 中不支持，
// 因此不提供控件，只在页尾说明。
func (a *app) tunPage() {
	c := ui.Current()
	t := c.Theme()

	ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(12, 10, 20, 10), style.Gap(10)).Children(func() {
		// MyGo 1.0 视图只构建一次：后台 refresh 更新草稿后由 ui 信号重建页面。
		ui.Dynamic(func() {
			a.revs.ui.Get()
			if !a.tunDirty {
				a.syncTUNDraft()
			}
			card(tr("tun.section.basic"), func() {
				kernelRow(tr("tun.enable"), func() {
					a.toggle(&a.tunEnabled, tr("tun.enable")).Style(style.Cursor(style.CursorPointer)).
						OnChange(func() {
							a.tunDirty = true
							a.applyTUNEnable(a.tunEnabled)
						})
				})
				kernelRow(tr("tun.stack"), func() {
					stack := a.cfg.TUN.Stack
					if stack == "" {
						stack = "lwip"
					}
					ui.Text(stack+" ("+tr("tun.stack.windows")+")").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				})
			})

			card(tr("tun.section.route"), func() {
				kernelRow(tr("tun.device"), func() {
					a.input(&a.tunDevice).Style(style.Width(130), style.FontSize(12)).
						OnChange(func() { a.tunDirty = true })
					a.kernelApplyButton(t, func() {
						a.applyTUN(map[string]any{"device": strings.TrimSpace(a.tunDevice)}, "tun.applied")
					})
				})
				kernelRow(tr("tun.autoRoute"), func() {
					a.toggle(&a.tunAutoRoute, tr("tun.autoRoute")).Style(style.Cursor(style.CursorPointer)).
						OnChange(func() {
							a.tunDirty = true
							a.applyTUN(map[string]any{"auto-route": a.tunAutoRoute}, "tun.applied")
						})
				})
				kernelRow(tr("tun.autoInterface"), func() {
					a.toggle(&a.tunAutoInterface, tr("tun.autoInterface")).Style(style.Cursor(style.CursorPointer)).
						OnChange(func() {
							a.tunDirty = true
							if a.tunAutoInterface {
								// meow-rs 通过「不设置 outbound-interface」触发自动检测。
								a.applyTUN(map[string]any{"outbound-interface": ""}, "tun.applied")
							} else if strings.TrimSpace(a.tunInterface) == "" {
								a.setStatus("tun.interfaceRequired")
								a.tunDirty = false
							} else {
								a.applyTUN(map[string]any{"outbound-interface": strings.TrimSpace(a.tunInterface)}, "tun.applied")
							}
						})
				})
				// 关闭自动检测时才显示手填网卡名；Show 跟随开关信号增删这一行。
				ui.Show(a.B(&a.tunAutoInterface), func() {}, func() {
					kernelRow(tr("tun.interface"), func() {
						a.input(&a.tunInterface).Style(style.Width(130), style.FontSize(12)).
							OnChange(func() { a.tunDirty = true })
						a.kernelApplyButton(t, func() {
							v := strings.TrimSpace(a.tunInterface)
							if v == "" {
								a.setStatus("tun.interfaceRequired")
								return
							}
							a.applyTUN(map[string]any{"outbound-interface": v}, "tun.applied")
						})
					})
				})
			})

			card(tr("tun.section.dns"), func() {
				kernelRow(tr("tun.mtu"), func() {
					if digitsOnly(a.tunMTU) != a.tunMTU {
						a.tunMTU = digitsOnly(a.tunMTU)
					}
					a.input(&a.tunMTU).MaxLength(5).Style(style.Width(60), style.FontSize(12)).
						OnChange(func() { a.tunDirty = true })
					a.kernelApplyButton(t, func() {
						n, err := strconv.Atoi(a.tunMTU)
						if err != nil || n < 1280 || n > 9000 {
							a.setStatus("tun.invalidMTU")
							return
						}
						a.applyTUN(map[string]any{"mtu": n}, "tun.applied")
					})
				})
				kernelRow(tr("tun.dnsHijack"), func() {
					a.input(&a.tunDNSHijack).Style(style.Width(220), style.FontSize(12)).
						OnChange(func() { a.tunDirty = true })
					a.kernelApplyButton(t, func() {
						a.applyTUN(map[string]any{"dns-hijack": parseDNSHijack(a.tunDNSHijack)}, "tun.applied")
					})
				})
			})

			ui.Text(tr("tun.note")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		})
	})
}

// tunNeedsAdmin 识别 meow-rs 在无管理员权限时创建 Wintun 适配器的失败信息。
// Windows 错误码 5 即 ERROR_ACCESS_DENIED，中文系统显示“拒绝访问”。
func tunNeedsAdmin(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "os error 5") ||
		strings.Contains(s, "access denied") ||
		strings.Contains(s, "拒绝访问") ||
		strings.Contains(s, "拒絕訪問")
}

// applyTUN 把 tun 字段增量 PATCH 给内核并保存配置。成功后立即同步本地状态，
// 失败则保留旧值并让 refresh 把开关拉回内核真实状态。
func (a *app) applyTUN(fields map[string]any, okKey string) {
	c := a.client
	go func() {
		err := c.updateTUN(fields)
		var saveErr error
		if err == nil {
			saveErr = c.saveConfig()
		}
		updateUI(func() {
			if err != nil {
				if tunNeedsAdmin(err) {
					a.setStatus("tun.adminRequired")
				} else {
					a.setStatus("tun.patchFail", err.Error())
				}
			} else {
				applyTUNPatchLocal(&a.cfg, fields)
				if saveErr != nil {
					a.setStatus("tun.saveFail", saveErr.Error())
				} else {
					a.setStatus(okKey)
				}
			}
			a.tunDirty = false
			a.refresh()
		})
	}()
}

// applyTUNEnable 是侧栏和页面共用的开关入口。
func (a *app) applyTUNEnable(enabled bool) {
	a.tunEnabled = enabled
	// 标记编辑中，避免请求在途时后台 refresh 把开关拉回旧值。
	a.tunDirty = true
	a.applyTUN(map[string]any{"enable": enabled}, "tun.applied")
}
