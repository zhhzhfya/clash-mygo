package main

import (
	"errors"
	"testing"
)

func TestSystemProxyAddress(t *testing.T) {
	if got := systemProxyAddress(7890); got != "127.0.0.1:7890" {
		t.Errorf("systemProxyAddress(7890) = %q", got)
	}
	if got := systemProxyAddress(0); got != "127.0.0.1:7890" {
		t.Errorf("systemProxyAddress(0) fallback = %q", got)
	}
}

// MeowGo 开启系统代理后，退出时应关闭它。
func TestCloseSystemProxyOnQuitOwned(t *testing.T) {
	orig := writeSystemProxy
	defer func() { writeSystemProxy = orig }()
	var calls []bool
	writeSystemProxy = func(enable bool, port int) error {
		calls = append(calls, enable)
		return nil
	}

	a := &app{systemProxy: true, systemProxyOwned: true} // 模拟已由 MeowGo 开启
	a.closeSystemProxyOnQuit()

	if len(calls) != 1 || calls[0] != false {
		t.Fatalf("writes = %v, want one disable call", calls)
	}
	if a.systemProxy || a.systemProxyOwned {
		t.Error("state should be reset after cleanup")
	}
}

// 系统代理是用户自己开的（MeowGo 没开过），退出时不能擅自关闭。
func TestCloseSystemProxyOnQuitNotOwned(t *testing.T) {
	orig := writeSystemProxy
	defer func() { writeSystemProxy = orig }()
	called := false
	writeSystemProxy = func(enable bool, port int) error {
		called = true
		return nil
	}

	a := &app{systemProxy: true, systemProxyOwned: false}
	a.closeSystemProxyOnQuit()
	if called {
		t.Error("must not disable a proxy MeowGo did not enable")
	}
}

// applySystemProxy 写入成功才标记 owned，失败不标记；关闭时清除标记。
func TestApplySystemProxySetsOwnershipOnlyOnSuccess(t *testing.T) {
	orig := writeSystemProxy
	defer func() { writeSystemProxy = orig }()

	writeSystemProxy = func(enable bool, port int) error { return errors.New("denied") }
	a := &app{systemProxy: true}
	a.applySystemProxy()
	if a.systemProxyOwned {
		t.Error("failed write must not mark ownership")
	}

	writeSystemProxy = func(enable bool, port int) error { return nil }
	a.applySystemProxy()
	if !a.systemProxyOwned {
		t.Error("successful enable must mark ownership")
	}
	a.systemProxy = false
	a.applySystemProxy()
	if a.systemProxyOwned {
		t.Error("disabling must clear ownership")
	}
}
