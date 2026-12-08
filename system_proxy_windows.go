//go:build windows

package main

import (
	"encoding/binary"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const systemProxyKey = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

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
