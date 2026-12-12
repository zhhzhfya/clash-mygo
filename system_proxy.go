package main

import (
	"fmt"
	"log"
)

// writeSystemProxy 是可替换的系统代理写入入口，便于测试不碰真实系统设置。
// 各平台文件把它初始化为该平台的实现。
var writeSystemProxy = setSystemProxy

// localProxyPort 返回本机应用（系统代理、下载测速）应使用的代理端口。
// meow-rs 只为 mixed-port 创建监听；port（纯 HTTP 端口）虽出现在 /configs 里，
// 但实际没有 socket，指向它必然连接被拒。所以优先混合端口，仅在其未开时退回 HTTP 端口。
func localProxyPort(cfg meowConfig) int {
	if cfg.MixedPort > 0 {
		return cfg.MixedPort
	}
	return cfg.Port
}

// systemProxyAddress 用 meow 实际监听的代理端口作为系统代理地址。
func systemProxyAddress(port int) string {
	if port <= 0 {
		port = 7890
	}
	return fmt.Sprintf("127.0.0.1:%d", port)
}

// syncSystemProxyPort 在内核 HTTP 端口变化时同步系统代理地址。
// 只在系统代理当前开启、且端口确实变化时重写，避免误开用户已关闭的代理。
func (a *app) syncSystemProxyPort(oldPort, newPort int) error {
	if !a.systemProxy || oldPort == newPort || newPort <= 0 {
		return nil
	}
	return writeSystemProxy(true, newPort)
}

func (a *app) applySystemProxy() {
	if err := writeSystemProxy(a.systemProxy, localProxyPort(a.cfg)); err != nil {
		log.Printf("system proxy: %v", err)
		a.setStatus("overview.systemProxy.fail", err.Error())
		a.syncAppIcons()
		a.syncTrayMenu()
		return
	}
	// 只有写入成功才算真正“由 MeowGo 开启”，退出时才负责关闭它。
	a.systemProxyOwned = a.systemProxy
	if a.systemProxy {
		a.setStatus("overview.systemProxy.on")
	} else {
		a.setStatus("overview.systemProxy.off")
	}
	a.syncAppIcons()
	a.syncTrayMenu()
}

// closeSystemProxyOnQuit 退出时关闭 MeowGo 开启过的系统代理。
// 只关自己开过的：若系统代理是用户在别处开的（MeowGo 从未成功开启），不擅自关闭。
func (a *app) closeSystemProxyOnQuit() {
	if !a.systemProxyOwned {
		return
	}
	if err := writeSystemProxy(false, localProxyPort(a.cfg)); err != nil {
		log.Printf("system proxy cleanup on quit: %v", err)
		return
	}
	a.systemProxyOwned = false
	a.systemProxy = false
}
