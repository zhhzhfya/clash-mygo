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

// 系统代理必须指向 meow 实际监听的混合端口，而不是配置里没监听的 HTTP 端口。
func TestSystemProxyUsesMixedPort(t *testing.T) {
	orig := writeSystemProxy
	defer func() { writeSystemProxy = orig }()
	var ports []int
	writeSystemProxy = func(enable bool, port int) error {
		ports = append(ports, port)
		return nil
	}
	a := &app{systemProxy: true, cfg: meowConfig{MixedPort: 7890, Port: 7892}}
	a.applySystemProxy()
	if len(ports) != 1 || ports[0] != 7890 {
		t.Fatalf("enable ports = %v, want [7890]", ports)
	}
	a.closeSystemProxyOnQuit()
	if len(ports) != 2 || ports[1] != 7890 {
		t.Fatalf("disable ports = %v, want second write 7890", ports)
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

func TestSyncSystemProxyPort(t *testing.T) {
	orig := writeSystemProxy
	defer func() { writeSystemProxy = orig }()

	type call struct {
		enable bool
		port   int
	}
	var calls []call
	writeSystemProxy = func(enable bool, port int) error {
		calls = append(calls, call{enable, port})
		return nil
	}

	a := &app{systemProxy: true}
	// 正常改端口：应重写注册表到新端口
	if err := a.syncSystemProxyPort(7890, 7891); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 || calls[0].enable != true || calls[0].port != 7891 {
		t.Errorf("改端口未同步: %+v", calls)
	}

	// 端口没变：不重复写
	calls = nil
	if err := a.syncSystemProxyPort(7891, 7891); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 0 {
		t.Errorf("端口没变却写了注册表: %+v", calls)
	}

	// 系统代理关闭：不动用户的设置
	a.systemProxy = false
	if err := a.syncSystemProxyPort(7891, 7892); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 0 {
		t.Errorf("系统代理关闭却写了注册表: %+v", calls)
	}

	// 新端口非法：不写
	a.systemProxy = true
	if err := a.syncSystemProxyPort(7891, 0); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 0 {
		t.Errorf("非法端口却写了注册表: %+v", calls)
	}

	// 写入失败要把错误传出去
	writeSystemProxy = func(bool, int) error { return errors.New("denied") }
	if err := a.syncSystemProxyPort(7891, 7893); err == nil {
		t.Error("同步失败没有返回错误")
	}
}
