# 变更说明：测速结果改为节点级信号刷新

- 日期：2026-12-08
- 范围：代理页测速结果的 UI 刷新机制（延迟测速 / 下载测速 / 排序 / 搜索 / 超时过滤）
- 目标：把「一个节点测完 → 整页重建」改为「只更新目标节点卡片」，减少无谓重建与界面抖动
- 不改变任何测速业务逻辑、网络请求与数据结构；`a.proxies` 等字段仍是数据源，信号只是显示层的订阅入口

## 一、背景

原实现中，测速完成只做两件事：把结果写进 `a.proxies[name]` / `a.nodeSpeeds[name]` 等字段，然后调用 `bumpUI()`。`bumpUI()` 递增的是页面级信号 `revs.ui`，而代理页的外层 `ui.Dynamic`（`proxyPage`）和每个分组的内层 `ui.Dynamic`（`proxyGroupCard`）都读取它，于是：

- 每回来一个测速结果，整个代理页的所有分组、所有可见节点卡片都会重建一次；
- 批量测 81 个节点，就是 81 次整页重建；
- 节点卡片里的延迟/速度文字是构建时读普通字段（不是绑定信号），所以只能靠重建来更新数字。

MyGo 官方文档也提醒 `ui.Dynamic` 应保持精简：它读取的每个信号变化都会重建其中创建的一切。这次改动把卡片内容的更新来源从「页面重建」换成「节点信号」。

## 二、方案

两件事配套，缺一不可：

1. **节点状态信号**：每个节点一个持久信号 `nodeViewState`，卡片里的延迟/速度标签用函数式文字与颜色跟随它。结果写回时只 `Set` 目标节点，其他卡片不参与。
2. **GridView 信号数据源**：GridView 的 items 从切片快照换成 `*ui.Signal[[]string]`。排序、搜索、隐藏超时、测速结果改变列表时，GridView 按 key 差量移动单元格，单元格与卡片闭包不销毁重建。

## 三、具体改动

| 文件 | 改动 |
|---|---|
| `signals.go` | 新增 `nodeViewState`（值类型，字段全可比较）及 `nodeState(name)` / `currentNodeState` / `syncNodeState` / `syncAllNodeStates` / `resetNodeStates`；新增 `groupItems(group)` / `computeGroupItems` / `refreshGroupItems` / `refreshAllGroupItems`（列表信号用 `ui.NewSignalFunc` + `slices.Equal`，内容没变就不唤醒）；删除已无调用点的 `bumpSearch()` 与 `appRevs.search`。 |
| `main.go` | `app` 结构新增 `nodeStates`、`groupItemSigs` 两个缓存 map；每次 `refresh()` 拉到新数据后调用 `syncAllNodeStates()` + `refreshAllGroupItems()`；标题栏的超时开关与排序分段控件改为只调 `refreshAllGroupItems()`。 |
| `proxies.go` | `proxyCardContent` 的两个小标签改成固定结构：新增纯函数 `speedTagText` / `speedTagColor` / `delayTagText` / `delayTagColor`，配合 `ui.Text(func() string {...})`、`s.TextColor(func() s.Color {...})`；速度标签无状态时用 `s.PaddingX/Y(func() float32)` 收零；能否重复入队改在 `OnClick` 里读信号判断。`proxyGroupCardContent` 的 GridView items 换成信号数据源，删掉原 `ui.Dynamic(revs.search)` 整层，高度函数改读 `items.Get()` 长度。各测速函数与搜索输入改为 `syncNodeState` + 列表刷新。 |
| `download.go` | worker 取出任务、测速完成、入队、重测清旧结果四处写回点全部同步节点信号与列表信号。 |
| `subscriptions.go` | 切换配置清空各状态 map 时，补 `resetNodeStates()` 写空已有信号（GridView 卡片闭包仍持有引用，不能只丢 map），并清空 `groupItemSigs`。 |
| `download_test.go` | `TestSpeedResultTriggersViewRefresh` 改为走 `syncNodeState` 新路径。 |
| `proxies_test.go` | 新增 `TestNodeSignalIsolatedPerNode`：断言单节点更新后页面级信号不变、其他节点状态保持零值。 |

## 四、关键框架事实（供后续维护参考）

- `ui.GridView(items, key, cell)` 的 items 支持 `*ui.Signal[[]T]`（属于 `ListValue[T]` 联合类型），内部 `bindItems` 用 `reactive.NewWatch` 订阅，**按 key 差量复用单元格**；`cell` 回调只为新 key 调用。因此卡片里的动态内容必须全部走函数式属性，不能再依赖「重建时重新读 `a.proxies[name]`」。
- `ui.NewSignal` 只接受 comparable 类型；切片要用 `ui.NewSignalFunc(v, slices.Equal)`，否则每次 `Set` 都会唤醒订阅者。
- `ui.Text` / `Element.Label` 接受 `func() string`；`s.TextColor` / `s.Background` / `s.PaddingX` / `s.PaddingY` 均接受 `func()` 函数式值，信号变化时只重绘对应属性，不动元素树。
- 卡片状态信号按**节点名**缓存，写回点与卡片闭包必须拿到同一个信号对象；新增节点路径时要走 `a.nodeState(name)` 访问器，不要直接 `ui.NewSignal`。

## 五、兼容性

- 测速的业务逻辑、并发控制、代际丢弃（切配置后旧结果作废）、`measuredDelay` 回填逻辑全部保持原样。
- 状态栏进度仍走 `setStatus` / `revs.stats`，不受影响。
- 切节点、切配置、路由切换等全局变化仍走 `bumpUI` / `bumpAll`，行为不变。
- 搜索框焦点问题继续解决：输入时只刷新本组列表信号，输入框节点不重建。

## 六、验证结果

| 检查项 | 结果 |
|---|---|
| `go test ./...`（Windows） | 通过 |
| `go vet ./...`（Windows） | 通过 |
| `go build ./...`（Windows） | 通过 |
| `go tool mygo vet` | 通过，零告警 |
| `GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build ./...` | 通过 |
| `GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go test -c -o /dev/null .` | 通过 |

改动规模：7 个文件，+356 / -164 行。

## 七、效果

- 单个节点测速完成：只有该节点的延迟或速度文字就地更新，页面级信号不变，其他节点卡片不重建。
- 批量测速：每个结果只更新一个节点；按延迟/排序模式变化时，GridView 按 key 移动卡片位置，卡片元素本身不销毁。
- 搜索、超时过滤、排序切换：都只更新分组列表信号，输入框和卡片结构保持稳定。

维护注意：以后凡是修改 `a.proxies[name].Delay`、`a.nodeSpeeds[name]`、`a.testingProxies[name]` 等节点状态字段，都要在写回处补一次 `a.syncNodeState(name)`，否则卡片不会更新。
