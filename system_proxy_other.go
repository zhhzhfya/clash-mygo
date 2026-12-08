//go:build !windows

package main

import "log"

// loadSystemProxy 非 Windows 平台暂不读取系统代理状态，始终返回未开启。
func loadSystemProxy() bool { return false }

// setSystemProxy 非 Windows 平台暂不实现系统代理切换（需要 networksetup 等机制）。
// 保留签名让开关可用，但不修改系统配置。
func setSystemProxy(enable bool, port int) error {
	if enable {
		log.Printf("system proxy: not supported on this platform, ignoring %s", systemProxyAddress(port))
	}
	return nil
}
