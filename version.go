package main

// Version 是应用版本，默认 "dev" 表示本地直接 go build 的构建。
// 发布时由 GoReleaser 通过 ldflags 注入 git tag：
//
//	go build -ldflags "-X clash-mygo.Version=v0.0.1" -o clash-mygo.exe .
var Version = "dev"

// appDisplayName 是界面上显示的应用名（窗口标题栏、侧栏、状态栏、托盘）。
const appDisplayName = "ClashMyGo"

// appID 是应用内部标识（托盘 ID 等），保持小写稳定值，不随显示名变化。
const appID = "clash-mygo"
