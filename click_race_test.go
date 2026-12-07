package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestSidebarClickSurvivesBumpDuringPress 回归：按下卡片期间 ticker 刷新侧栏，
// 不能吞掉这次点击（旧实现里每秒 bumpBar 重建整块侧栏就会丢点击）。
func TestSidebarClickSurvivesBumpDuringPress(t *testing.T) {
	old := currentLang
	currentLang = langSimplified
	defer func() { currentLang = old }()

	a := &app{
		router:       ui.NewRouter("/overview"),
		sidebarWidth: 250,
		language:     languageOptions[0],
	}
	tt := ui.NewTester(a.view, 1100, 760)
	// 找到订阅小卡片，模拟按下。
	card, ok := tt.Find("/subscription")
	if !ok {
		t.Fatal("subscription card not found")
	}
	p := ui.Point{X: card.X + 40, Y: card.Y + card.H/2}
	tt.MoveTo(p)
	tt.PressButton(p, 0, 1)
	// 按下后模拟 ticker 的每秒刷新（bumpStats）与配置刷新（bumpBar）。
	a.bumpStats()
	a.bumpBar()
	tt.Frame()
	// 抬起。
	tt.ReleaseButton(p, 0)
	if got := a.router.Path(); got != "/subscription" {
		t.Errorf("click lost after bumpBar during press: router = %q", got)
	}
}
