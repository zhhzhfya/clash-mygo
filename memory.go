package main

import (
	"fmt"
	"time"

	"github.com/egoist/mygo"
)

// startMemoryTicker 每 2 秒更新一次底部状态栏的内存显示。
// 只有格式化后的文本变化才请求重绘，避免规则页等大页面无谓刷新。
func (a *app) startMemoryTicker() {
	// 立即取一次初值，避免状态栏开头 2 秒空白。
	a.memText = fmt.Sprintf("%.1f MB", processMemoryMB())
	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			text := fmt.Sprintf("%.1f MB", processMemoryMB())
			mygo.RunOnMain(func() {
				if a.memText == text {
					return
				}
				a.memText = text
				a.bumpStats()
			})
		}
	}()
}
