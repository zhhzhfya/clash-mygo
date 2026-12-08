//go:build !windows

package main

// openDevTools 打开 MyGo 原生 UI 的调试面板。
// 非 Windows 平台暂不实现：MyGo 的检查器快捷键在这类平台上未验证，
// 保留空函数让设置页的按钮存在但无副作用。
func openDevTools() {}
