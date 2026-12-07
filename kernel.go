package main

import (
	crand "crypto/rand"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// kernelPage 是内核设置页：把 meow-rs 通过 PATCH /configs 暴露的配置项
// 做成可编辑控件。截图里属于 Clash Verge 客户端自身、内核没有的项
// （日志保留天数 / 日志上限 / 禁止写文件 / 用户验证）不在这里。
func (a *app) kernelPage() {
	c := ui.Current()
	t := c.Theme()

	ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(12, 10, 20, 10), style.Gap(10)).Children(func() {
		// MyGo 1.0 视图只构建一次：后台 refresh 后的配置变化由 ui 信号重建页面。
		ui.Dynamic(func() {
			a.revs.ui.Get()
			// 只要用户没在编辑，就把内核当前值同步到文本缓冲，保证显示的永远是最新配置；
			// 一旦开始输入（kernelDirty=true）就保留用户内容，直到点「应用」发完 PATCH。
			if !a.kernelDirty {
				a.syncKernelDraft()
			}
			// ── 监听端口 ──────────────────────────────────────────
			card(tr("kernel.section.ports"), func() {
				kernelRow(tr("kernel.mixedPort"), func() {
					a.kernelNumberInput(t, &a.kernelMixedPort, func(v int) {
						a.kernelWriteYAML(map[string]string{"mixed-port": strconv.Itoa(v)}, map[string]any{"mixed-port": v})
					})
				})
				kernelRow(tr("kernel.socksPort"), func() {
					a.kernelNumberInput(t, &a.kernelSocksPort, func(v int) {
						a.kernelWriteYAML(map[string]string{"socks-port": strconv.Itoa(v)}, map[string]any{"socks-port": v})
					})
				})
				kernelRow(tr("kernel.httpPort"), func() {
					a.kernelNumberInput(t, &a.kernelHTTPPort, func(v int) {
						a.kernelWriteYAML(map[string]string{"port": strconv.Itoa(v)}, map[string]any{"port": v})
					})
				})
				kernelRow(tr("kernel.bindAddress"), func() {
					a.input(&a.kernelBindAddress).Style(style.Width(130), style.FontSize(12)).
						OnChange(func() { a.kernelDirty = true })
					a.kernelApplyButton(t, func() {
						a.kernelWriteYAML(map[string]string{"bind-address": a.kernelBindAddress}, map[string]any{"bind-address": a.kernelBindAddress})
					})
				})
				kernelRow(tr("kernel.secret"), func() {
					// 生成按钮是圆形图标按钮，放在输入框前面。
					a.smallRoundIconButton(t, tr("kernel.generate"), iconRefresh, func() {
						a.kernelSecret = randomSecret()
						a.S(&a.kernelSecret).Set(a.kernelSecret)
						a.kernelDirty = true
					}, false)
					a.input(&a.kernelSecret).Style(style.Width(130), style.FontSize(12)).
						OnChange(func() { a.kernelDirty = true })
					a.kernelApplyButton(t, func() {
						// meow 源码明确：改 secret 必须重启内核，PATCH 和 PUT 都会被拒。
						a.kernelRestartYAML(map[string]string{"secret": a.kernelSecret},
							map[string]any{"secret": a.kernelSecret}, a.kernelSecret)
					})
				})
			})

			// ── 网络与协议 ────────────────────────────────────────
			card(tr("kernel.section.network"), func() {
				kernelRow(tr("kernel.allowLan"), func() {
					a.toggle(&a.cfg.AllowLAN, tr("kernel.allowLan")).OnChange(func() {
						v := a.cfg.AllowLAN
						a.kernelWriteYAML(map[string]string{"allow-lan": yamlBool(v)}, map[string]any{"allow-lan": v})
					})
				})
				kernelRow(tr("kernel.ipv6"), func() {
					a.toggle(&a.cfg.IPv6, tr("kernel.ipv6")).OnChange(func() {
						v := a.cfg.IPv6
						a.kernelWriteYAML(map[string]string{"ipv6": yamlBool(v)}, map[string]any{"ipv6": v})
					})
				})
				kernelRow(tr("kernel.tcpConcurrent"), func() {
					// tcp-concurrent 在 meow 的 PATCH 白名单里，可直接增量修改、不重载、不断连。
					a.toggle(&a.cfg.TCPConcurrent, tr("kernel.tcpConcurrent")).OnChange(func() {
						a.patchKernel(map[string]any{"tcp-concurrent": a.cfg.TCPConcurrent})
					})
				})
				kernelRow(tr("kernel.unifiedDelay"), func() {
					a.toggle(&a.cfg.UnifiedDelay, tr("kernel.unifiedDelay")).OnChange(func() {
						v := a.cfg.UnifiedDelay
						a.kernelWriteYAML(map[string]string{"unified-delay": yamlBool(v)}, map[string]any{"unified-delay": v})
					})
				})
				kernelRow(tr("kernel.sniffing"), func() {
					a.toggle(&a.cfg.Sniffing, tr("kernel.sniffing")).OnChange(func() {
						v := a.cfg.Sniffing
						a.kernelWriteYAML(map[string]string{"sniffing": yamlBool(v)}, map[string]any{"sniffing": v})
					})
				})
				kernelRow(tr("kernel.skipAuthPrefixes"), func() {
					a.input(&a.kernelSkipAuth).Style(style.Width(280), style.FontSize(12)).
						OnChange(func() { a.kernelDirty = true })
					a.kernelApplyButton(t, func() {
						parts := strings.FieldsFunc(a.kernelSkipAuth, func(r rune) bool {
							return r == ',' || r == '\n' || r == ' '
						})
						a.kernelWriteYAML(map[string]string{"skip-auth-prefixes": yamlStringList(parts)},
							map[string]any{"skip-auth-prefixes": parts})
					})
				})
			})

			// ── 存储与日志 ────────────────────────────────────────
			card(tr("kernel.section.storage"), func() {
				kernelRow(tr("kernel.storeSelected"), func() {
					a.toggle(&a.cfg.StoreSelected, tr("kernel.storeSelected")).OnChange(func() {
						v := a.cfg.StoreSelected
						a.kernelWriteYAML(map[string]string{"store-selected": yamlBool(v)}, map[string]any{"store-selected": v})
					})
				})
				kernelRow(tr("kernel.storeFakeIP"), func() {
					a.toggle(&a.cfg.StoreFakeIP, tr("kernel.storeFakeIP")).OnChange(func() {
						v := a.cfg.StoreFakeIP
						a.kernelWriteYAML(map[string]string{"store-fake-ip": yamlBool(v)}, map[string]any{"store-fake-ip": v})
					})
				})
				kernelRow(tr("kernel.disableKeepAlive"), func() {
					a.toggle(&a.cfg.DisableKeepAlive, tr("kernel.disableKeepAlive")).OnChange(func() {
						a.patchKernel(map[string]any{"disable-keep-alive": a.cfg.DisableKeepAlive})
					})
				})
				kernelRow(tr("kernel.logLevel"), func() {
					a.choice(&a.cfg.LogLevel, kernelLogLevels).Style(style.Width(150), style.FontSize(12)).
						OnChange(func() { a.patchKernel(map[string]any{"log-level": a.cfg.LogLevel}) })
				})
				kernelRow(tr("kernel.findProcessMode"), func() {
					a.choice(&a.cfg.FindProcessMode, kernelProcessModes).Style(style.Width(150), style.FontSize(12)).
						OnChange(func() { a.patchKernel(map[string]any{"find-process-mode": a.cfg.FindProcessMode}) })
				})
			})
		})
	})
}

// 日志等级 / 查找进程的可选值，按 meow-rs（Mihomo 兼容）标准取值。
var (
	kernelLogLevels    = []string{"silent", "error", "warning", "info", "debug"}
	kernelProcessModes = []string{"off", "strict", "always", "auto"}
)

// kernelRow 是一行设置项：左侧标题，右侧控件。
func kernelRow(label string, control func()) {
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(12), style.Padding(2, 0)).Children(func() {
		ui.Text(label).Style(style.Grow(1), style.FontSize(13))
		control()
	})
}

// kernelNumberInput 是端口输入：普通 TextInput，每帧把缓冲清洗成纯数字（MyGo 的
// OnTextKey 只接收不产生字符的按键，拦不住字母），所以只有数字能留在框里；
// 聚焦时按 ↑ / ↓ 让端口数字 +1 / -1（钳制在 0-65535），点「应用」时才 PATCH。
func (a *app) kernelNumberInput(t *ui.Theme, value *string, apply func(int)) {
	if digitsOnly(*value) != *value {
		*value = digitsOnly(*value)
	}
	a.input(value).MaxLength(5).
		OnTextKey(func(k ui.TextKey) bool {
			if k.Mods != 0 || (k.Key != ui.KeyUp && k.Key != ui.KeyDown) {
				return false // 其他按键交给输入框默认处理
			}
			delta := 1
			if k.Key == ui.KeyDown {
				delta = -1
			}
			next := stepPortText(k.Text(), delta)
			if next != k.Text() {
				// SetText 只改控件信号（MyGo 1.0 视为程序写入，不触发 OnChange），
				// 所以要把字段一起写回，否则端口缓冲仍是旧值。
				*value = next
				k.SetText(next)
				a.kernelDirty = true
			}
			return true // ↑/↓ 已消费，避免光标移动
		}).Style(style.Width(60), style.FontSize(12)).
		OnChange(func() { a.kernelDirty = true })

	a.kernelApplyButton(t, func() {
		n, err := strconv.Atoi(*value)
		if err != nil || n < 0 || n > 65535 {
			a.setStatus("kernel.invalidPort")
			return
		}
		apply(n)
	})
}

// stepPortText 把端口文本按 delta 增减，并钳制在 0-65535 的合法端口范围内。
// 空串或非法内容按 0 起算，方便从空白直接按 ↑ 得到 1。
func stepPortText(s string, delta int) string {
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		n = 0
	}
	n += delta
	switch {
	case n < 0:
		n = 0
	case n > 65535:
		n = 65535
	}
	return strconv.Itoa(n)
}

// digitsOnly 只保留 0-9，用于端口输入框：输入字母/符号时当场被剔除。
func digitsOnly(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// randomSecret 生成 16 位随机密码（大小写字母 + 数字），用 crypto/rand 保证不可预测。
func randomSecret() string {
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, 16)
	if _, err := crand.Read(b); err != nil {
		return "" // 极端情况：让用户输入留空，不要给出可预测密码
	}
	for i, v := range b {
		b[i] = alphabet[int(v)%len(alphabet)]
	}
	return string(b)
}

// kernelApplyButton 是每行右侧的「应用」按钮：圆形对勾图标，hover 加深、小手光标。
func (a *app) kernelApplyButton(t *ui.Theme, fn func()) {
	a.smallRoundIconButton(t, tr("kernel.apply"), iconCheck, fn, false)
}

// syncKernelDraft 把内核当前值同步到文本缓冲。
func (a *app) syncKernelDraft() {
	a.kernelMixedPort = strconv.Itoa(a.cfg.MixedPort)
	a.kernelSocksPort = strconv.Itoa(a.cfg.SocksPort)
	a.kernelHTTPPort = strconv.Itoa(a.cfg.Port)
	a.kernelBindAddress = a.cfg.BindAddress
	a.kernelSkipAuth = strings.Join(a.cfg.SkipAuthPrefixes, ", ")
	a.kernelSecret = a.cfg.Secret
}

// patchKernel 把一次修改发给内核，成功后先本地合并 patch 到 a.cfg（让缓冲同步到新值，
// 避免「应用」后到 refresh 返回前短暂闪回旧值），再后台刷新并清除 dirty。
// 失败时同样清 dirty 并 refresh，把 a.cfg 拉回内核真实值。
func (a *app) patchKernel(patch map[string]any) {
	c := a.client
	go func() {
		err := c.updateConfig(patch)
		updateUI(func() {
			if err != nil {
				a.setStatus("kernel.patchFail", err.Error())
			} else {
				applyKernelPatchLocal(&a.cfg, patch)
				// PATCH 只改运行时状态；同步进 YAML 缓存，避免下次 PUT 重载时被旧值冲掉。
				a.syncPatchToYAML(patch)
				a.setStatus("kernel.applied")
			}
			a.kernelDirty = false
			a.refresh()
		})
	}()
}

// applyKernelPatchLocal 把已成功的 patch 值写回本地 cfg，端口类字段是 int，
// skip-auth-prefixes 是 []string，其余按 JSON 类型一一对应。
func applyKernelPatchLocal(cfg *meowConfig, patch map[string]any) {
	for k, v := range patch {
		switch k {
		case "mixed-port":
			cfg.MixedPort = kernelInt(v)
		case "socks-port":
			cfg.SocksPort = kernelInt(v)
		case "port":
			cfg.Port = kernelInt(v)
		case "bind-address":
			cfg.BindAddress, _ = v.(string)
		case "secret":
			cfg.Secret, _ = v.(string)
		case "skip-auth-prefixes":
			if parts, ok := v.([]string); ok {
				cfg.SkipAuthPrefixes = parts
			}
		case "allow-lan":
			cfg.AllowLAN, _ = v.(bool)
		case "ipv6":
			cfg.IPv6, _ = v.(bool)
		case "tcp-concurrent":
			cfg.TCPConcurrent, _ = v.(bool)
		case "unified-delay":
			cfg.UnifiedDelay, _ = v.(bool)
		case "sniffing":
			cfg.Sniffing, _ = v.(bool)
		case "store-selected":
			cfg.StoreSelected, _ = v.(bool)
		case "store-fake-ip":
			cfg.StoreFakeIP, _ = v.(bool)
		case "disable-keep-alive":
			cfg.DisableKeepAlive, _ = v.(bool)
		case "log-level":
			cfg.LogLevel, _ = v.(string)
		case "find-process-mode":
			cfg.FindProcessMode, _ = v.(string)
		}
	}
}

func kernelInt(v any) int {
	if n, ok := v.(int); ok {
		return n
	}
	return 0
}
