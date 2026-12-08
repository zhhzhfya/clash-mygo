# 变更说明：macOS 平台拆分（编译验证版）

- 日期：2026-12-08
- 范围：仅做平台代码拆分与交叉编译验证，**不改动 Windows 端既有行为**
- 目标：让项目可以用 `GOOS=darwin` 交叉编译通过，为后续做真正可用的 macOS 版本打地基

## 一、背景

原项目是 Windows 桌面客户端，多个文件直接引用 Windows 专属 API（`golang.org/x/sys/windows`、`registry`、`user32.dll` / `psapi.dll` / `pdh.dll`）和 Windows 进程命令（`netstat` / `tasklist` / `taskkill`），且缺少构建标签保护，导致在 macOS 下必然编译失败。

另外，交叉编译还暴露出三个此前检索遗漏的隐式依赖：`HideWindow`（`syscall.SysProcAttr` 字段）、`syscallSysProcAttr`、`processAlive`。

## 二、拆分方案

统一采用三层结构：

1. **平台无关逻辑留在原文件**（UI、定时器、状态切换等）
2. **Windows 实现放到 `*_windows.go`**（文件名后缀 + `//go:build windows`）
3. **其他平台占位实现放到 `*_other.go`**（`//go:build !windows`），保证能编译、不崩溃，但不篡改系统状态

## 三、具体改动

| 原文件 | 处理结果 |
|---|---|
| `devtools.go` | 删除。拆为 `devtools_windows.go`（F12 注入打开 MyGo 检查器）与 `devtools_other.go`（空实现）。 |
| `memory.go` | 保留通用 `startMemoryTicker`（每 2 秒刷新状态栏）；Windows 的 PSAPI / PDH / 专用工作集实现挪到 `memory_windows.go`；`memory_other.go` 用 `runtime.MemStats.Alloc` 近似，仅作展示。 |
| `memory_test.go` | Windows 专有的 EX2 / PDH 断言挪到 `memory_windows_test.go`（带 `//go:build windows`），通用断言留在原文件。 |
| `settings.go` | 保留设置页 UI 与主题逻辑；注册表开机自启实现挪到 `autostart_windows.go`；`autostart_other.go` 记录日志并返回空实现，`loadAutoStart` 恒为 `false`。 |
| `system_proxy.go` | 保留代理开关通用逻辑与可替换入口 `writeSystemProxy`（测试注入点）；注册表读写与 WinINET 刷新挪到 `system_proxy_windows.go`；`system_proxy_other.go` 提供日志占位实现。 |
| `meow_process.go` | 重命名为 `meow_process_windows.go` 并加构建标签，原逻辑不动；新增 `meow_process_other.go`，内核名改为 `meow`，端口查询改用 `lsof`、进程名用 `ps`、结束进程用 `kill`，对外 API 完全一致。 |
| `meow_process_test.go` | 重命名为 `meow_process_windows_test.go` 并加 `//go:build windows`，避免 mac 端编译测试时引用 Windows 行为。 |
| `updater_windows.go` | 新增 `hideConsoleWindow(cmd)`，把原先散落设置的 `HideWindow` 封装成平台函数；原有的 `syscallSysProcAttr` 和 `processAlive` 保持不变。 |
| `updater_other.go` | 补齐 `syscallSysProcAttr`（空 `SysProcAttr`）、`processAlive`（signal 0 探测）、`hideConsoleWindow`（空实现），解决交叉编译缺符号问题。 |
| `main.go` | 仅 4 行结构体字段注释的空格对齐（运行 `mygo migrate-ui` 时顺带规整），无逻辑变更。 |

### 新增文件清单

`autostart_other.go`、`autostart_windows.go`、`devtools_other.go`、`devtools_windows.go`、`memory_other.go`、`memory_windows.go`、`memory_windows_test.go`、`meow_process_other.go`、`meow_process_windows.go`、`meow_process_windows_test.go`、`system_proxy_other.go`、`system_proxy_windows.go`

## 四、兼容性

- Windows 端所有平台实现均保持原有代码与行为，只是换了文件位置。
- `writeSystemProxy` 仍是通用文件中的可替换变量，`system_proxy_test.go` 的测试注入方式未变。
- 平台占位实现不会写注册表、不会改系统代理、不会创建自启项，只记录日志或返回默认值。

## 五、验证结果

| 检查项 | 结果 |
|---|---|
| `go test ./...`（Windows） | 通过 |
| `go vet ./...`（Windows） | 通过 |
| `go build ./...`（Windows） | 通过 |
| `go tool mygo vet` | 通过，零告警 |
| `GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build ./...` | 通过 |
| `GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 go build ./...` | 通过 |
| `GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go test -c -o /dev/null .` | 通过（测试代码在 darwin 下可编译） |

残留 Windows API 检索：`golang.org/x/sys/windows`、`syscall.NewLazyDLL`、`HideWindow`、`keybd_event`、`psapi.dll`、`wininet.dll` 现在只出现在 `*_windows.go` 文件中。`main.go` 命中的 `HideWindowButtons` 是 MyGo 跨平台窗口选项，与 syscall 无关。

## 六、当前边界与后续工作

这一步交付的是**“能编译、能显示界面”**的验证版，不是完整可用的 macOS 版本。占位实现现在能编译运行，但对应功能尚未生效：

1. 内核：需要 meow-rs 的 darwin 二进制（`meow`，非 `.exe`），并确认 TUN 方案（macOS 用 utun / system extension，`wintun.dll` 不适用）。
2. 系统代理：`system_proxy_other.go` 需改用 `networksetup`。
3. 开机自启：`autostart_other.go` 需改用 `launchd`。
4. 托盘与图标切换：需适配 macOS 状态栏机制。
5. 更新器：更新产物后缀需要从 `_windows_amd64.zip` 扩展到 darwin 架构，并处理对应归档内容。
6. 发布：在 Mac 上构建、Developer ID 签名、公证（notarytool）、制作 DMG；Windows 上交叉编译出的 `.app` 默认 ad hoc 签名，直接发给别人会被 Gatekeeper 拦截。

建议后续按上述顺序逐项推进，每完成一项都同时补一次 `GOOS=darwin` 编译验证。
