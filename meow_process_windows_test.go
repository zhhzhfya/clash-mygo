//go:build windows

package main

import (
	"net"
	"runtime"
	"strings"
	"testing"
)

func TestListenerPIDAndTakeOverSafety(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("netstat/tasklist based process lookup is Windows-only")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	addr := ln.Addr().String()

	pid, err := listenerPID(addr)
	if err != nil {
		t.Fatalf("listenerPID(%s): %v", addr, err)
	}
	if pid <= 0 {
		t.Fatalf("invalid pid %d", pid)
	}
	name, err := processName(pid)
	if err != nil {
		t.Fatalf("processName(%d): %v", pid, err)
	}
	if !strings.HasSuffix(strings.ToLower(name), ".exe") {
		t.Fatalf("unexpected process name %q", name)
	}

	// 占用端口的是测试进程而不是 meow.exe，接管必须拒绝，避免误杀。
	ok, err := takeOverMeowOnPort(addr)
	if err != nil {
		t.Fatalf("takeOverMeowOnPort: %v", err)
	}
	if ok {
		t.Fatal("takeOverMeowOnPort must not take over a non-meow process")
	}
}
