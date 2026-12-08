//go:build windows

package main

import (
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

const (
	autoStartKey = `Software\Microsoft\Windows\CurrentVersion\Run`
	// 自启项名称保持旧值：改了会留下一个失效的旧自启项，且用户习惯按此名查找。
	autoStartName = "MeowGo"
)

// setAutoStart 开启（command 非空）或关闭（command 空）开机自启。
func setAutoStart(command string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, autoStartKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if command == "" {
		return k.DeleteValue(autoStartName)
	}
	// 路径两端加引号，避免空格被截断。
	return k.SetStringValue(autoStartName, `"`+filepath.Clean(command)+`"`)
}

// loadAutoStart 从注册表读取当前开机自启状态，启动时同步到开关。
func loadAutoStart() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, autoStartKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetStringValue(autoStartName)
	return err == nil && v != ""
}
