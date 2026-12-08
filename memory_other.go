//go:build !windows

package main

import "runtime"

// processMemoryMB 返回当前进程的内存占用（MB）。
// 非 Windows 平台用 Go runtime 的堆分配量近似，仅用于状态栏展示，
// 不与任务管理器口径对齐（那需要各平台原生 API）。
func processMemoryMB() float64 {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return float64(m.Alloc) / (1024 * 1024)
}
