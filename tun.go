package main

import (
	"strconv"
	"strings"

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
func (a *app) tunPage(c *ui.Context) {
	t := c.Theme()
	if !a.tunDirty {
		a.syncTUNDraft()
	}

	ui.Scroll(c).Fill().Padding(12, 10, 20, 10).Gap(10).Children(func() {
		card(c, tr("tun.section.basic"), func() {
			kernelRow(c, tr("tun.enable"), func() {
				if ui.Switch(c, &a.tunEnabled).Cursor(ui.CursorPointer).Changed() {
					a.tunDirty = true
					a.applyTUNEnable(a.tunEnabled)
				}
			})
			kernelRow(c, tr("tun.stack"), func() {
				stack := a.cfg.TUN.Stack
				if stack == "" {
					stack = "lwip"
				}
				ui.Text(c, stack+" ("+tr("tun.stack.windows")+")").FontSize(12).TextColor(t.TextMuted)
			})
		})

		card(c, tr("tun.section.route"), func() {
			kernelRow(c, tr("tun.device"), func() {
				ui.TextInput(c, &a.tunDevice).Width(130).FontSize(12).
					OnChange(func() { a.tunDirty = true })
				a.kernelApplyButton(c, t, func() {
					a.applyTUN(map[string]any{"device": strings.TrimSpace(a.tunDevice)}, "tun.applied")
				})
			})
			kernelRow(c, tr("tun.autoRoute"), func() {
				if ui.Switch(c, &a.tunAutoRoute).Cursor(ui.CursorPointer).Changed() {
					a.tunDirty = true
					a.applyTUN(map[string]any{"auto-route": a.tunAutoRoute}, "tun.applied")
				}
			})
			kernelRow(c, tr("tun.autoInterface"), func() {
				if ui.Switch(c, &a.tunAutoInterface).Cursor(ui.CursorPointer).Changed() {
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
				}
			})
			if !a.tunAutoInterface {
				kernelRow(c, tr("tun.interface"), func() {
					ui.TextInput(c, &a.tunInterface).Width(130).FontSize(12).
						OnChange(func() { a.tunDirty = true })
					a.kernelApplyButton(c, t, func() {
						v := strings.TrimSpace(a.tunInterface)
						if v == "" {
							a.setStatus("tun.interfaceRequired")
							return
						}
						a.applyTUN(map[string]any{"outbound-interface": v}, "tun.applied")
					})
				})
			}
		})

		card(c, tr("tun.section.dns"), func() {
			kernelRow(c, tr("tun.mtu"), func() {
				if digitsOnly(a.tunMTU) != a.tunMTU {
					a.tunMTU = digitsOnly(a.tunMTU)
				}
				ui.TextInput(c, &a.tunMTU).Width(60).FontSize(12).MaxLength(5).
					OnChange(func() { a.tunDirty = true })
				a.kernelApplyButton(c, t, func() {
					n, err := strconv.Atoi(a.tunMTU)
					if err != nil || n < 1280 || n > 9000 {
						a.setStatus("tun.invalidMTU")
						return
					}
					a.applyTUN(map[string]any{"mtu": n}, "tun.applied")
				})
			})
			kernelRow(c, tr("tun.dnsHijack"), func() {
				ui.TextInput(c, &a.tunDNSHijack).Width(220).FontSize(12).
					OnChange(func() { a.tunDirty = true })
				a.kernelApplyButton(c, t, func() {
					a.applyTUN(map[string]any{"dns-hijack": parseDNSHijack(a.tunDNSHijack)}, "tun.applied")
				})
			})
		})

		ui.Text(c, tr("tun.note")).FontSize(11).TextColor(t.TextMuted)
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
