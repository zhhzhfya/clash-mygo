package main

import (
	"fmt"
	"log"
)

// writeSystemProxy 是可替换的系统代理写入入口，便于测试不碰真实系统设置。
// 各平台文件把它初始化为该平台的实现。
var writeSystemProxy = setSystemProxy

// systemProxyAddress 用 meow 的 HTTP 代理端口作为系统代理地址。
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
	if err := writeSystemProxy(a.systemProxy, a.cfg.Port); err != nil {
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
	if err := writeSystemProxy(false, a.cfg.Port); err != nil {
		log.Printf("system proxy cleanup on quit: %v", err)
		return
	}
	a.systemProxyOwned = false
	a.systemProxy = false
}
