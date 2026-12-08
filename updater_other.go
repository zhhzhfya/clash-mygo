//go:build !windows

package main

import (
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"syscall"
)

// 非 Windows 平台不需要隐藏控制台窗口。
var syscallSysProcAttr = syscall.SysProcAttr{}

// 非 Windows 平台：只用环境变量代理（本项目实际只在 Windows 运行）。
func updateProxyFunc(req *http.Request) (*url.URL, error) {
	return http.ProxyFromEnvironment(req)
}

// 非 Windows 平台不需要刷新 Explorer 图标缓存。
func notifyShellIconRefresh(exe string) {}

// processAlive 非 Windows 平台用 signal 0 探测进程是否仍在运行。
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	return p.Signal(syscall.Signal(0)) == nil
}

// hideConsoleWindow 非 Windows 平台无需处理控制台窗口。
func hideConsoleWindow(cmd *exec.Cmd) {}
