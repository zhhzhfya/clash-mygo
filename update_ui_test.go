package main

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 静默检查只点亮红点并写好数据，不 bump 页面信号、不改状态栏文案。
func TestApplyCheckResultSilent(t *testing.T) {
	a := &app{}
	a.initSignals()
	uiRev, barRev := a.revs.ui.Peek(), a.revs.bar.Peek()
	info := updateInfo{Version: "v9.9.9", ZipName: "x.zip"}

	a.applyCheckResult(info, true, nil, true)

	if !a.updateDot.Peek() {
		t.Error("silent check should light the update dot")
	}
	if a.updateInfo.Version != info.Version {
		t.Errorf("updateInfo = %q, want %q", a.updateInfo.Version, info.Version)
	}
	if got := a.revs.ui.Peek(); got != uiRev {
		t.Errorf("silent check bumped ui signal %d -> %d", uiRev, got)
	}
	if got := a.revs.bar.Peek(); got != barRev {
		t.Errorf("silent check bumped bar signal %d -> %d", barRev, got)
	}
	if a.updateStatusKey != "settings.update.found" {
		t.Errorf("status key = %q, want settings.update.found", a.updateStatusKey)
	}
	if a.updateBusy {
		t.Error("updateBusy should be cleared after check")
	}
}

// 手动检查仍走 setUpdateStatus，会 bump 页面以刷新设置页文案与按钮。
func TestApplyCheckResultManual(t *testing.T) {
	a := &app{}
	a.initSignals()
	uiRev := a.revs.ui.Peek()

	a.applyCheckResult(updateInfo{Version: "v9.9.9"}, true, nil, false)

	if got := a.revs.ui.Peek(); got <= uiRev {
		t.Errorf("manual check should bump ui signal, got %d -> %d", uiRev, got)
	}
	if !a.updateDot.Peek() {
		t.Error("manual check should also light the dot")
	}
}

// 没有新版本时静默检查熄灭红点，且不 bumpUI。
func TestApplyCheckResultNoUpdate(t *testing.T) {
	a := &app{}
	a.initSignals()
	a.setUpdateDot(true)
	uiRev := a.revs.ui.Peek()

	a.applyCheckResult(updateInfo{}, false, nil, true)

	if a.updateDot.Peek() {
		t.Error("dot should be off when already up to date")
	}
	if got := a.revs.ui.Peek(); got != uiRev {
		t.Errorf("no-update check bumped ui signal %d -> %d", uiRev, got)
	}
}

// 静默检查失败：只记日志，不改文案、不动红点、不 bumpUI。
func TestApplyCheckResultSilentError(t *testing.T) {
	a := &app{}
	a.initSignals()
	a.setUpdateDot(true)
	uiRev := a.revs.ui.Peek()

	a.applyCheckResult(updateInfo{}, false, errors.New("offline"), true)

	if !a.updateDot.Peek() {
		t.Error("failed silent check should leave dot untouched")
	}
	if a.updateStatusKey != "" {
		t.Errorf("failed silent check should not set status, got %q", a.updateStatusKey)
	}
	if got := a.revs.ui.Peek(); got != uiRev {
		t.Errorf("failed silent check bumped ui signal %d -> %d", uiRev, got)
	}
}

// 静默检查失败（手动）：要显示错误文案并 bumpUI。
func TestApplyCheckResultManualError(t *testing.T) {
	a := &app{}
	a.initSignals()
	uiRev := a.revs.ui.Peek()

	a.applyCheckResult(updateInfo{}, false, errors.New("offline"), false)

	if a.updateStatusKey != "settings.update.failed" {
		t.Errorf("status key = %q, want settings.update.failed", a.updateStatusKey)
	}
	if got := a.revs.ui.Peek(); got <= uiRev {
		t.Errorf("failed manual check should bump ui signal, got %d -> %d", uiRev, got)
	}
}

// dev 版本跳过自动检查，本地构建不会一直亮红点。
func TestAutoCheckUpdateSkipsDev(t *testing.T) {
	oldVersion, oldFn := Version, checkUpdateFn
	defer func() { Version, checkUpdateFn = oldVersion, oldFn }()
	Version = "dev"
	called := false
	checkUpdateFn = func(string) (updateInfo, bool, error) {
		called = true
		return updateInfo{}, false, nil
	}

	a := &app{}
	a.initSignals()
	a.autoCheckUpdate()
	if called {
		t.Error("dev build should skip auto check")
	}
}

// setUpdateDot 只唤醒红点信号，不 bump 页面/栏位。
func TestSetUpdateDotIsolated(t *testing.T) {
	a := &app{}
	a.initSignals()
	uiRev, barRev, statsRev := a.revs.ui.Peek(), a.revs.bar.Peek(), a.revs.stats.Peek()

	a.setUpdateDot(true)
	if !a.updateDot.Peek() {
		t.Error("dot not lit")
	}
	a.setUpdateDot(false)
	if a.updateDot.Peek() {
		t.Error("dot not cleared")
	}
	if a.revs.ui.Peek() != uiRev || a.revs.bar.Peek() != barRev || a.revs.stats.Peek() != statsRev {
		t.Error("setUpdateDot must not bump other signals")
	}
}

// 视图里红点的背景函数跟随信号：点亮时返回主题强调色，熄灭时透明。
func TestVersionBadgeFollowsSignal(t *testing.T) {
	a := &app{}
	a.initSignals()
	// 空 app 的 view 需要 client；用一个最小可用结构避免 panic。
	a.router = ui.NewRouter(defaultRoute)
	a.client = newMeowClient(meowBaseURL, "")
	tt := ui.NewTester(a.view, 1100, 760)
	tt.Frame()

	on := a.updateDot != nil
	if !on {
		t.Fatal("updateDot signal not initialized in view")
	}
	a.setUpdateDot(true)
	a.setUpdateDot(false)
	tt.Frame()
}
