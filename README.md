# ClashMyGo

ClashMyGo 是一个基于 meow-rs 内核的 Windows 桌面客户端，使用 Go 与 [MyGo](https://github.com/egoist/mygo) 构建原生 GUI。程序启动时会拉起内置的 `meow.exe`，通过本地 HTTP API（`127.0.0.1:9090`）管理代理、订阅、规则与连接。

![ClashMyGo 界面](https://raw.githubusercontent.com/zhhzhfya/clash-mygo/main/resources/up.png)

> 截图源文件：[resources/up.png](https://github.com/zhhzhfya/clash-mygo/blob/main/resources/up.png)
>
> 项目主页：<https://github.com/zhhzhfya/clash-mygo>

## 功能

- **订阅与配置**：管理本地配置和远程订阅档案，支持一键切换、订阅内容查看；订阅数据存放在用户目录，不随发布包分发。
- **代理管理**：按组展示节点，支持搜索、折叠、切换节点、按名称或延迟排序；延迟测速最高 32 并发。
- **下载测速**：分组标题栏和顶部标题栏均可批量测下载速度；20 个 Worker 的持久队列可持续追加，节点右上角显示速度，点击速度标签可重测该节点。切换节点时未完成任务会按新选择重排，不会丢失。
- **超时节点过滤**：标题栏“超时 + Switch”默认开启（显示超时节点），关掉后隐藏延迟测速超时的节点。
- **系统代理 / 虚拟网卡**：侧栏小开关与托盘菜单均可切换；托盘图标、窗口图标随系统代理状态在 `app.png` / `app_on.png` 之间切换。TUN 设置页支持 device、auto-route、outbound-interface、MTU、DNS hijack 等参数；Windows 下使用 lwip，需要管理员权限和 `wintun.dll`。
- **连接与规则**：查看活动连接并按关键字过滤；规则页支持过滤、分页和上/下移动。
- **内核设置**：修改监听端口、允许局域网、IPv6、sniffing、fake-ip 等字段，并按需热更新或重载配置。
- **托盘菜单**：显示窗口、设置；系统代理、虚拟网卡开关；订阅配置单选切换；退出。
- **外观与语言**：浅色 / 深色 / 跟随系统；简体中文、繁体中文、英文。
- **检查更新**：设置页手动检查 GitHub Release，下载后校验 SHA256 并安装；程序不会自动更新。标题栏 GitHub 按钮可直接打开项目主页。

## 默认端口

| 用途 | 地址 |
| --- | --- |
| HTTP 代理 | `127.0.0.1:7890` |
| SOCKS 代理 | `127.0.0.1:7891` |
| 内核 HTTP API | `127.0.0.1:9090` |

可在“设置 / 内核”页面修改。

## 目录与数据

- 程序目录下的 `runtime/meow/`：内置内核 `meow.exe`、`wintun.dll`、`Country.mmdb` 和干净默认配置 `config.yaml`。
- `%APPDATA%\MeowGo\`：`prefs.json`（偏好设置）、`profiles.json` 与 `profiles/`（订阅档案）。卸载程序时这些数据会保留，避免升级后丢失订阅。
- 发布包不包含任何订阅数据；仓库里的 `runtime/meow/config.yaml` 含敏感信息，已被 `.gitignore` 排除。发布打包使用 `dist-staging/runtime/meow/config.yaml`。

## 本地开发

环境：Windows、Go 1.27.3 或更高版本。

```bash
git clone https://github.com/zhhzhfya/clash-mygo.git
cd clash-mygo
go mod download
go test ./...
go build -o clash-mygo.exe .
.\clash-mygo.exe
```

本地构建的 exe 需要与仓库中的 `runtime/meow/` 目录放在一起，程序会从这里找到内核与默认配置。

发布包由 `.goreleaser.yaml` 构建（Windows amd64，GUI 子系统，无控制台窗口），Inno Setup 安装包脚本位于 `installer/setup.iss`。

## 使用提示

- 首次启动可在“订阅”页添加远程订阅，或手动编辑 `runtime/meow/config.yaml` 添加本地节点。
- 启用 TUN 需要管理员权限；程序检测到权限不足时会给出提示。
- 退出时，仅自动关闭由本程序开启过的系统代理；如果用户自己或别的程序先前开启了系统代理，程序不会擅自改动。
