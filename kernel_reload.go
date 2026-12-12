package main

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
)

// 本文件集中处理 meow 内核设置的「写配置 + 重载」。
//
// 背景：meow-rs 的 PATCH /configs 只支持 UpdateConfigRequest 里定义的少数字段
// （mode、log-level、tcp-concurrent、find-process-mode、disable-keep-alive 等），
// 端口、监听地址、IPv6、allow-lan、skip-auth-prefixes、store-* 等字段 PATCH 会返回
// 204 但实际不生效。要真正改这些字段，必须改 YAML 后用 PUT /configs?force=true 重载。
// 而 secret 连 PUT 都拒绝（源码：changing the controller secret requires a restart），
// 只能写进 YAML 后重启内核。

// kernelWriteYAML 把一份修改通过「改 YAML + PUT 重载」应用到内核。
// fields 是顶层 YAML 字段名到新值的映射，值已格式化成 YAML 标量/数组文本。
// 成功后把新内容写回档案文件（持久化），本地合并 cfg 并刷新。
func (a *app) kernelWriteYAML(fields map[string]string, localPatch map[string]any) {
	go func() {
		if err := a.applyKernelYAML(fields); err != nil {
			updateUI(func() {
				a.setStatus("kernel.patchFail", err.Error())
				a.kernelDirty = false
				a.refresh()
			})
			return
		}
		updateUI(func() {
			oldProxyPort := localProxyPort(a.cfg)
			applyKernelPatchLocal(&a.cfg, localPatch)
			// 端口/监听地址属于全局覆盖层：内核页改完后同步持久化，
			// 之后切到任何订阅档案都会带上这组端口。
			if a.listeners != nil && hasListenerPatch(localPatch) {
				a.listeners = &listenerConfig{
					MixedPort:   a.cfg.MixedPort,
					SocksPort:   a.cfg.SocksPort,
					HTTPPort:    a.cfg.Port,
					BindAddress: a.cfg.BindAddress,
				}
				if err := saveListeners(*a.listeners); err != nil {
					log.Printf("listeners: save after kernel edit: %v", err)
				}
			}
			a.setStatus("kernel.reloaded")
			// 改混合端口时同步系统代理：注册表仍指向旧端口会让系统代理失效。
			if _, ok := localPatch["mixed-port"]; ok {
				if err := a.syncSystemProxyPort(oldProxyPort, localProxyPort(a.cfg)); err != nil {
					a.setStatus("overview.systemProxy.fail", err.Error())
				}
			}
			a.kernelDirty = false
			a.refresh()
		})
	}()
}

// kernelRestartYAML 写 YAML 后重启内核，用于 secret 这类必须重启才生效的字段。
// 注意：不能走 PUT 重载——meow 源码明确拒绝在 PUT 里改 secret，只能写文件后重启。
func (a *app) kernelRestartYAML(fields map[string]string, localPatch map[string]any, newSecret string) {
	go func() {
		yaml, err := a.buildKernelYAML(fields)
		if err == nil {
			err = a.writeKernelYAML(yaml)
		}
		if err != nil {
			updateUI(func() {
				a.setStatus("kernel.patchFail", err.Error())
				a.kernelDirty = false
			})
			return
		}
		msg, restartErr := a.proc.switchConfig(meowAddr, a.configPath)
		_ = msg
		updateUI(func() {
			if restartErr != nil {
				a.setStatus("kernel.restartFail", restartErr.Error())
				a.kernelDirty = false
				return
			}
			a.kernelYAML = yaml // 重启后以新文件为准
			applyKernelPatchLocal(&a.cfg, localPatch)
			a.secret = newSecret // 空串也要同步：清出口令后客户端不再发 Bearer
			a.setStatus("kernel.restarted")
			a.kernelDirty = false
			a.refresh()
		})
	}()
}

// applyKernelYAML 读取（或复用）当前档案 YAML，替换字段，写回文件并 PUT 重载。
func (a *app) applyKernelYAML(fields map[string]string) error {
	yaml, err := a.buildKernelYAML(fields)
	if err != nil {
		return err
	}
	if err := a.writeKernelYAML(yaml); err != nil {
		return err
	}
	if err := a.client.reloadConfig(yaml); err != nil {
		return err
	}
	a.kernelYAML = yaml // 成功后缓存，后续修改基于最新内容累积
	return nil
}

// buildKernelYAML 基于当前 YAML 缓存（或档案文件）替换字段，返回新内容，不落盘。
func (a *app) buildKernelYAML(fields map[string]string) (string, error) {
	yaml, err := a.kernelCurrentYAML()
	if err != nil {
		return "", err
	}
	for key, value := range fields {
		yaml = patchYAMLTopLevel(yaml, key, value)
	}
	return yaml, nil
}

// writeKernelYAML 把 YAML 写回档案文件持久化。
func (a *app) writeKernelYAML(yaml string) error {
	if a.configPath == "" {
		return fmt.Errorf("%s", tr("kernel.noConfigPath"))
	}
	if err := os.WriteFile(a.configPath, []byte(yaml), 0o600); err != nil {
		return fmt.Errorf("%s: %w", tr("kernel.writeFail"), err)
	}
	return nil
}

// syncPatchToYAML 把 PATCH 成功的字段同步进 YAML 缓存，避免下次 PUT 重载时回退。
// PATCH 字段属于运行时状态，这里只更新内存缓存、不写盘，符合 PATCH 不持久化的语义。
func (a *app) syncPatchToYAML(patch map[string]any) {
	fields := make(map[string]string)
	for k, v := range patch {
		switch val := v.(type) {
		case bool:
			switch k {
			case "tcp-concurrent", "disable-keep-alive", "store-selected", "store-fake-ip",
				"allow-lan", "ipv6", "unified-delay", "sniffing":
				fields[k] = yamlBool(val)
			}
		case string:
			switch k {
			case "log-level", "find-process-mode", "mode", "interface-name", "global-ua":
				fields[k] = val
			}
		}
	}
	if len(fields) == 0 {
		return
	}
	yaml, err := a.kernelCurrentYAML()
	if err != nil {
		return // 缓存读不到就跳过，不影响 PATCH 本身已生效
	}
	for key, value := range fields {
		yaml = patchYAMLTopLevel(yaml, key, value)
	}
	a.kernelYAML = yaml
}

// kernelCurrentYAML 返回当前生效的完整配置 YAML：优先用内存缓存，否则从档案文件读。
func (a *app) kernelCurrentYAML() (string, error) {
	if a.kernelYAML != "" {
		return a.kernelYAML, nil
	}
	path := a.configPath
	if path == "" {
		return "", fmt.Errorf("%s", tr("kernel.noConfigPath"))
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("%s: %w", tr("kernel.readFail"), err)
	}
	a.kernelYAML = string(b)
	return a.kernelYAML, nil
}

// patchYAMLTopLevel 替换 YAML 文档顶层的 key 行；不存在则在末尾追加。
// 只处理无缩进的顶层行，不碰 proxies/rules 等嵌套内容。
func patchYAMLTopLevel(yaml, key, value string) string {
	prefix := key + ":"
	lines := strings.Split(yaml, "\n")
	found := false
	for i, line := range lines {
		// 顶层字段：行首无空白，且以 "key:" 开头（后面是值或行尾）。
		if strings.HasPrefix(line, prefix) && !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
			lines[i] = prefix + " " + value
			found = true
			break
		}
	}
	if !found {
		lines = append(lines, prefix+" "+value)
	}
	return strings.Join(lines, "\n")
}

// yamlBool 把 bool 格式化成 YAML 布尔小写。
func yamlBool(v bool) string {
	return strconv.FormatBool(v)
}

// yamlStringList 把字符串切片格式化成 YAML flow 数组，如 ["10.0.0.0/8", "172.16.0.0/12"]。
func yamlStringList(items []string) string {
	parts := make([]string, 0, len(items))
	for _, s := range items {
		s = strings.ReplaceAll(s, `"`, `\"`)
		parts = append(parts, `"`+s+`"`)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}
