package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 退出按钮必须在一次点击里生效：MyGo 的按钮在松开指针时才触发，
// 如果 UI 刷新恰好发生在按下和松开之间重建了按钮，那次点击就会丢失。
func TestSettingsQuitClickSurvivesUIRefresh(t *testing.T) {
	oldQuit := quitApp
	oldLang := currentLang
	defer func() { quitApp = oldQuit; currentLang = oldLang }()
	quits := 0
	quitApp = func() { quits++ }
	// 中文下「退出应用」同时是行标题和按钮文字，Find 会先找到行标题；
	// 用英文让两者不同，确保点的是按钮。
	currentLang = langEnglish

	a := &app{}
	a.initSignals()

	label := tr("settings.quit.button")
	tt := ui.NewTester(func() { a.settingsPage() }, 900, 700)
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("quit button %q not found", label)
	}
	p := r.Center()

	// 模拟一次跨刷新的点击：按下 → 后台通知刷新 → 松开。
	tt.Press(p, 0)
	a.bumpUI()
	tt.Release(p)

	if quits != 1 {
		t.Fatalf("quit called %d times, want 1", quits)
	}
}
