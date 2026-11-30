package main

import (
	"encoding/binary"
	"fmt"
	"log"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const systemProxyKey = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

// writeSystemProxy 是可替换的注册表写入入口，便于测试不碰真实系统设置。
var writeSystemProxy = setSystemProxy

// systemProxyAddress 用 meow 的 HTTP 代理端口作为系统代理地址。
func systemProxyAddress(port int) string {
	if port <= 0 {
		port = 7890
	}
	return fmt.Sprintf("127.0.0.1:%d", port)
}

// loadSystemProxy 读取当前用户的系统代理开关状态。
func loadSystemProxy() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, systemProxyKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	var buf [4]byte
	typ, n, err := k.GetValue("ProxyEnable", buf[:])
	return err == nil && typ == registry.DWORD && n >= 4 && binary.LittleEndian.Uint32(buf[:4]) == 1
}

// setSystemProxy 写入当前用户的系统代理设置。
func setSystemProxy(enable bool, port int) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, systemProxyKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if enable {
		if err := k.SetStringValue("ProxyServer", systemProxyAddress(port)); err != nil {
			return err
		}
		if err := k.SetDWordValue("ProxyEnable", 1); err != nil {
			return err
		}
	} else {
		if err := k.SetDWordValue("ProxyEnable", 0); err != nil {
			return err
		}
	}
	// 通知 WinINET / 系统设置立即刷新，不必注销重登。
	refreshWinINet()
	return nil
}

func refreshWinINet() {
	wininet := windows.NewLazySystemDLL("wininet.dll")
	proc := wininet.NewProc("InternetSetOptionW")
	// INTERNET_OPTION_SETTINGS_CHANGED = 39, INTERNET_OPTION_REFRESH = 37
	_, _, _ = proc.Call(0, 39, 0, 0)
	_, _, _ = proc.Call(0, 37, 0, 0)
}

// syncSystemProxyPort 在内核 HTTP 端口变化时同步系统代理地址。
// 只在系统代理当前开启、且端口确实变化时重写注册表，避免误开用户已关闭的代理。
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
