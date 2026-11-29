//go:build !windows

package main

import (
	"net/http"
	"net/url"
)

// 非 Windows 平台：只用环境变量代理（本项目实际只在 Windows 运行）。
func updateProxyFunc(req *http.Request) (*url.URL, error) {
	return http.ProxyFromEnvironment(req)
}

// 非 Windows 平台不需要刷新 Explorer 图标缓存。
func notifyShellIconRefresh(exe string) {}
