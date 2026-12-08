//go:build !windows

package main

import "log"

// setAutoStart 非 Windows 平台暂不实现开机自启（需要 launchd 等机制）。
// 保留签名让设置页的开关可用，但不写入任何系统配置。
func setAutoStart(command string) error {
	if command != "" {
		log.Printf("autostart: not supported on this platform, ignoring %q", command)
	}
	return nil
}

// loadAutoStart 非 Windows 平台始终返回未开启。
func loadAutoStart() bool { return false }
