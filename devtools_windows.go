//go:build windows

package main

import "golang.org/x/sys/windows"

const (
	vkF12          = 0x7B
	keyEventFKeyUp = 0x0002
)

var (
	user32DLL      = windows.NewLazySystemDLL("user32.dll")
	procKeybdEvent = user32DLL.NewProc("keybd_event")
)

// openDevTools 打开 MyGo 原生 UI 的调试面板。
//
// MyGo 没有暴露直接开关检查器的公开 API，F12 是它内置的开关键；
// Ctrl+Shift+C 已在启动时注册为空的全局快捷键，避免误触打开。
func openDevTools() {
	procKeybdEvent.Call(vkF12, 0, 0, 0)
	procKeybdEvent.Call(vkF12, 0, keyEventFKeyUp, 0)
}
