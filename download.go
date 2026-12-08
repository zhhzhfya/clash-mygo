package main

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"sync"
	"time"
)

const (
	// downloadTestURL 返回固定字节数的小文件。generate_204 没有响应体，测不出吞吐。
	downloadTestURL     = "https://speed.cloudflare.com/__down?bytes=5242880"
	downloadTestTimeout = 12 * time.Second
	// downloadWorkers 并发测速的 worker 数。切路由/建连串行，body 读取并行。
	downloadWorkers = 20
)

// speedJob 是队列里的一个待测节点。groups 是入队时的组结构快照，
// 避免测试期间内核选择变化导致路由路径算错。
type speedJob struct {
	name   string
	groups []proxyGroup
	top    proxyGroup
	gen    uint64
}

// speedRouteMu 只串行保护“切路由 + 建连 + 还原”这段网络操作：顶层 select 是
// 全局单值，并发切换会互相覆盖。临界区里含 HTTP 请求，可能持续数秒，
// 所以 UI 线程绝不等待这把锁，否则点击会被在途网络请求卡住。
var speedRouteMu sync.Mutex

// speedQueueMu 保护队列和测速状态这类纯内存操作，临界区极短（无网络 IO）。
// UI 点击入队/取消与 worker 取任务共用它，避免 UI 被 speedRouteMu 阻塞。
var speedQueueMu sync.Mutex

// newDownloadTransport 构造经本机 meow HTTP 代理的传输层。
func newDownloadTransport(port int) (*http.Transport, error) {
	if port <= 0 {
		return nil, fmt.Errorf("HTTP proxy port unavailable")
	}
	proxyURL, err := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", port))
	if err != nil {
		return nil, err
	}
	return &http.Transport{
		Proxy:                 http.ProxyURL(proxyURL),
		DisableCompression:    true,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 8 * time.Second,
	}, nil
}

// measureDownloadSpeed 经本机 meow 的 HTTP 代理下载固定大小文件，返回字节/秒。
// 计时包含经代理拨号、TLS 握手和读完全部响应体，因此反映的是真实下载吞吐。
func measureDownloadSpeed(port int, testURL string) (float64, error) {
	transport, err := newDownloadTransport(port)
	if err != nil {
		return 0, err
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: downloadTestTimeout}

	start := time.Now()
	resp, err := client.Get(testURL)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	n, err := io.Copy(io.Discard, resp.Body)
	elapsed := time.Since(start)
	if elapsed <= 0 {
		elapsed = time.Nanosecond
	}
	// 读到一部分后连接被断开仍按实际字节算，比如慢节点撞到超时。
	if err != nil && n == 0 {
		return 0, err
	}
	return float64(n) / elapsed.Seconds(), nil
}

// beginDownload 只做“建连 + 拿响应头”，返回响应和计时起点供调用方在锁外读 body。
// 连接一旦建立就绑定了当时路由指向的节点，之后切路由不影响它。
func beginDownload(transport *http.Transport, testURL string) (*http.Response, time.Time, error) {
	client := &http.Client{Transport: transport, Timeout: downloadTestTimeout}
	start := time.Now()
	resp, err := client.Get(testURL)
	if err != nil {
		return nil, start, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		resp.Body.Close()
		return nil, start, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return resp, start, nil
}

// readDownloadBody 在锁外读取响应体并算出速度（字节/秒）。
func readDownloadBody(resp *http.Response, start time.Time) (float64, error) {
	defer resp.Body.Close()
	n, err := io.Copy(io.Discard, resp.Body)
	elapsed := time.Since(start)
	if elapsed <= 0 {
		elapsed = time.Nanosecond
	}
	if err != nil && n == 0 {
		return 0, err
	}
	return float64(n) / elapsed.Seconds(), nil
}

// downloadProxyPort 优先用 meow 的 HTTP 端口；只开了 mixed-port 时退回它。
func downloadProxyPort(cfg meowConfig) int {
	if cfg.Port > 0 {
		return cfg.Port
	}
	return cfg.MixedPort
}

// formatSpeed 把字节/秒格式化成节点右上角的小标签。
func formatSpeed(bytesPerSecond float64) string {
	if bytesPerSecond >= 1024*1024 {
		return fmt.Sprintf("%.1f MB/s", bytesPerSecond/(1024*1024))
	}
	return fmt.Sprintf("%.0f KB/s", bytesPerSecond/1024)
}

// speedTestNames 只保留本组里有延迟结果的节点：已有延迟测试结果的（本地缓存或内核值）。
// 没测过延迟的节点直接跳过，避免把时间浪费在可能不可达的节点上。
func speedTestNames(group proxyGroup, proxies map[string]proxyInfo, measured map[string]int) []string {
	var names []string
	for _, name := range group.Proxies {
		if name == "" || name == "DIRECT" || name == "REJECT" {
			continue
		}
		if measured[name] > 0 || proxies[name].Delay > 0 {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// routeHop 是测速路径上的一次临时切换：把 group 切到 target，记下 original 供还原。
type routeHop struct {
	group    string
	original string
	target   string
}

// speedRoute 记录为测某个节点要临时改动的每一级组及其原值。
// 订阅的组链可能有多层，且中间层不一定是 select（常见 url-test / fallback），
// 例如 📹(select) → 🎬(fallback) → ♻️(url-test) → 节点。每一级都要记下来才能完整还原。
type speedRoute struct {
	hops []routeHop
}

func (r speedRoute) valid() bool { return len(r.hops) > 0 }

func containsName(names []string, name string) bool {
	for _, n := range names {
		if n == name {
			return true
		}
	}
	return false
}

// prepareSpeedRoute 找到能让本机代理流量走 node 的切换路径。
// 从顶层组向下逐层找：某一级直接包含 node 就把该级切到 node；否则沿着它的
// 子组继续下探（子组可以是 select/url-test/fallback 任意可选类型）。记录每一级
// 的原值，测完逆序还原。
func prepareSpeedRoute(groups []proxyGroup, top proxyGroup, node string) (speedRoute, error) {
	path, ok := findRouteToNode(groups, top, node, map[string]bool{})
	if !ok {
		return speedRoute{}, fmt.Errorf("节点不在顶层组的可选路径上，无法定向测速")
	}
	return speedRoute{hops: path}, nil
}

// findRouteToNode 深度优先找 g → ... → node 的切换路径。
// 每级先记录「把 g 切到 child」这一跳，再递归 child；命中直接包含 node 的组时
// 补上最后一跳（切到 node）。visited 防止订阅里成环的组导致无限递归。
func findRouteToNode(groups []proxyGroup, g proxyGroup, node string, visited map[string]bool) ([]routeHop, bool) {
	if visited[g.Name] {
		return nil, false
	}
	visited[g.Name] = true
	defer delete(visited, g.Name)

	// 本级直接可选到 node：切本级即可。
	if containsName(g.Proxies, node) {
		return []routeHop{{group: g.Name, original: g.Now, target: node}}, true
	}
	// 沿子组下探。子组必须是组（出现在 groups 里）且当前有选择值。
	for _, name := range g.Proxies {
		for _, sub := range groups {
			if sub.Name != name || sub.Now == "" {
				continue
			}
			rest, ok := findRouteToNode(groups, sub, node, visited)
			if ok {
				return append([]routeHop{{group: g.Name, original: g.Now, target: name}}, rest...), true
			}
		}
	}
	return nil, false
}

// apply 从顶层往下依次切换每一级组。
func (r speedRoute) apply(cl *meowClient, node string) error {
	for _, hop := range r.hops {
		if err := cl.selectProxy(hop.group, hop.target); err != nil {
			return err
		}
	}
	return nil
}

// restore 从最深层往外逆序还原，避免把上层切回时又把下层带偏。
func (r speedRoute) restore(cl *meowClient) error {
	for i := len(r.hops) - 1; i >= 0; i-- {
		_ = cl.selectProxy(r.hops[i].group, r.hops[i].original)
	}
	return nil
}

// ensureSpeedWorkers 启动 worker 池（只启动一次）。worker 从持久队列取任务，
// 队列空时休眠等待，因此可以随时追加新节点，不必等当前这批跑完。
func (a *app) ensureSpeedWorkers() {
	if a.speedWorkersRunning {
		return
	}
	a.speedWorkersRunning = true
	for i := 0; i < downloadWorkers; i++ {
		go a.speedWorker()
	}
}

// speedWorker 串行完成“切路由 → 建连 → 还原”，然后并行读 body。
func (a *app) speedWorker() {
	for {
		// 取任务（只拿内存锁，瞬间完成），队列空时休眠等待新任务。
		// 绝不能在这里拿 speedRouteMu——那把锁被在途网络请求持有数秒。
		speedQueueMu.Lock()
		if len(a.speedQueue) == 0 {
			speedQueueMu.Unlock()
			time.Sleep(50 * time.Millisecond)
			continue
		}
		job := a.speedQueue[0]
		a.speedQueue = a.speedQueue[1:]
		inTest := job.gen == a.speedRun
		speedQueueMu.Unlock()

		if !inTest {
			continue // 用户切了节点/配置，丢弃旧任务
		}
		updateUI(func() {
			delete(a.queuedSpeeds, job.name)
			a.testingSpeeds[job.name] = true
			a.syncNodeState(job.name) // 卡片从「排队中」切成「测速中」
		})

		// 串行段：切路由 + 建连拿响应头 + 还原路由。
		transport, err := newDownloadTransport(downloadProxyPort(a.cfg))
		var resp *http.Response
		var start time.Time
		var route speedRoute
		speedRouteMu.Lock()
		// 用户切节点后代际已变：旧任务连临时路由都不要再切，
		// 否则会在用户选择之后把节点改回去（restore 也因此被跳过）。
		speedQueueMu.Lock()
		stale := job.gen != a.speedRun
		speedQueueMu.Unlock()
		if stale {
			speedRouteMu.Unlock()
			if transport != nil {
				transport.CloseIdleConnections()
			}
			continue
		}
		if err == nil {
			route, err = prepareSpeedRoute(job.groups, job.top, job.name)
		}
		if err == nil {
			err = route.apply(a.client, job.name)
		}
		if err == nil {
			resp, start, err = beginDownload(transport, downloadTestURL)
		}
		// 代际变了说明用户已另选节点，不能再还原成旧的。
		if job.gen == a.speedRun && route.valid() {
			_ = route.restore(a.client)
		}
		speedRouteMu.Unlock()

		// 并行段：读 body 计时，与其他 worker 同时进行。
		var bps float64
		if err == nil {
			bps, err = readDownloadBody(resp, start)
		}
		if transport != nil {
			transport.CloseIdleConnections()
		}

		updateUI(func() {
			if job.gen != a.speedRun {
				return
			}
			delete(a.queuedSpeeds, job.name)
			delete(a.testingSpeeds, job.name)
			delete(a.speedQueued, job.name)
			if err != nil {
				a.failedSpeeds[job.name] = true
				delete(a.nodeSpeeds, job.name)
				a.setStatus("proxy.speedFail", err.Error())
			} else {
				delete(a.failedSpeeds, job.name)
				a.nodeSpeeds[job.name] = bps
			}
			a.speedDone++
			a.setStatus("proxy.speedProgress", a.speedDone, a.speedTotal)
			a.syncNodeState(job.name)
			a.refreshAllGroupItems() // 按速度排序时列表顺序可能变
		})
	}
}

// testGroupDownloadSpeed 把本组有延迟结果的节点加入测速队列。
func (a *app) testGroupDownloadSpeed(group proxyGroup) {
	a.enqueueSpeedTests(speedTestNames(group, a.proxies, a.measuredDelay))
}

// testAllDownloadSpeeds 把全部有延迟结果的节点加入测速队列（标题栏按钮）。
// 与分组按钮共用同一队列和去重逻辑，可随时追加。
func (a *app) testAllDownloadSpeeds() {
	all := proxyGroup{Proxies: collectProxyNames(a.groups, a.proxies)}
	a.enqueueSpeedTests(speedTestNames(all, a.proxies, a.measuredDelay))
}

// retestNodeDownloadSpeed 点击节点卡片右上角的速度标签：把该节点重新加入测速队列。
// 排队中/测速中时忽略点击并提示；入队成功后清掉旧结果，卡片立即切成“排队中”。
func (a *app) retestNodeDownloadSpeed(name string) {
	if name == "" {
		return
	}
	speedQueueMu.Lock()
	inProgress := a.speedQueued[name] || a.testingSpeeds[name]
	speedQueueMu.Unlock()
	if inProgress {
		a.setStatus("proxy.speedRunning")
		return
	}
	a.enqueueSpeedTests([]string{name})
	speedQueueMu.Lock()
	if a.speedQueued[name] {
		delete(a.nodeSpeeds, name)
		delete(a.failedSpeeds, name)
		a.syncNodeState(name)
		a.refreshAllGroupItems()
	}
	speedQueueMu.Unlock()
}

// requeuePendingSpeedTests 手动切节点后保留下载测速任务。
// 递增代际让在途任务既不还原旧路由也不写入旧结果；把原本排队/测速中的节点
// 用新代际和新的路由快照重新入队，这样队列和界面状态标签不会突然消失。
func (a *app) requeuePendingSpeedTests(group, proxy string) {
	speedQueueMu.Lock()
	a.speedRun++
	seen := make(map[string]bool)
	var pending []string
	for _, job := range a.speedQueue {
		if !seen[job.name] {
			seen[job.name] = true
			pending = append(pending, job.name)
		}
	}
	for name := range a.testingSpeeds {
		if !seen[name] {
			seen[name] = true
			pending = append(pending, name)
		}
	}
	a.speedQueue = nil
	a.speedQueued = make(map[string]bool)
	a.queuedSpeeds = make(map[string]bool)
	a.testingSpeeds = make(map[string]bool)
	a.speedTotal, a.speedDone = 0, 0
	speedQueueMu.Unlock()

	// 立即把本地组选择改到新节点，填补 API 往返窗口：重排任务拿到的路由
	// 快照必须包含用户刚选的节点，"还原"才会还原到新节点而不是旧的。
	for i := range a.groups {
		if a.groups[i].Name == group {
			a.groups[i].Now = proxy
			break
		}
	}
	if len(pending) > 0 {
		// 静默入队：状态栏最终由 runAction 显示"已切换到 X"，别被队列提示盖掉。
		a.enqueueSpeedTests(pending, true)
	}
}

// speedTestingActive 报告下载测速是否有在途任务（排队或测速中）。
// 调用方应只在 UI 线程调用：这些状态字段都在 updateUI 回调里改动。
func (a *app) speedTestingActive() bool {
	return len(a.queuedSpeeds) > 0 || len(a.testingSpeeds) > 0
}

// preserveSelectedNodes 在下载测速进行中，用本地记录的 select 组当前选择覆盖
// 刚从内核拉到的 groups。测速 worker 会临时把顶层/子组切到被测节点建连，refresh
// 若恰好落在这个窗口里，内核返回的 Now 就是被测节点；不保护的话界面会把当前
// 激活节点跳到那个正在测速的节点。本地 a.groups 的 Now 只由用户手动切换改动
// （requeuePendingSpeedTests 里同步更新），因此是可信的选择来源。
// fresh 里不存在于 local 的组（如刚切过配置）保持内核值，不覆盖。
func preserveSelectedNodes(fresh, local []proxyGroup, speedActive bool) {
	if !speedActive {
		return
	}
	nowByName := make(map[string]string, len(local))
	for _, g := range local {
		if g.Type == "select" {
			nowByName[g.Name] = g.Now
		}
	}
	for i := range fresh {
		if fresh[i].Type != "select" {
			continue
		}
		if now, ok := nowByName[fresh[i].Name]; ok {
			fresh[i].Now = now
		}
	}
}

// enqueueSpeedTests 把给定节点加入测速队列。已在队列中或测速中的节点不会
// 重复入队；可以随时再次调用追加新节点，不必等当前批次跑完。
// quiet=true 时只入队、不改状态栏（供切节点后重排使用）。
func (a *app) enqueueSpeedTests(names []string, quiet ...bool) {
	silent := len(quiet) > 0 && quiet[0]
	if len(names) == 0 {
		if !silent {
			a.setStatus("proxy.speedEmpty")
		}
		return
	}
	top, ok := currentProxyGroup(a.groups)
	if !ok || top.Now == "" {
		if !silent {
			a.setStatus("proxy.speedNoRoute")
		}
		return
	}
	groups := append([]proxyGroup(nil), a.groups...) // 快照：测试期间内核选择会变，路径按入队时的组结构算
	if a.speedQueued == nil {
		a.speedQueued = make(map[string]bool)
	}
	if a.testingSpeeds == nil {
		a.testingSpeeds = make(map[string]bool)
	}
	if a.queuedSpeeds == nil {
		a.queuedSpeeds = make(map[string]bool)
	}
	if a.nodeSpeeds == nil {
		a.nodeSpeeds = make(map[string]float64)
	}
	if a.failedSpeeds == nil {
		a.failedSpeeds = make(map[string]bool)
	}

	var added, skipped int
	// 入队只是内存操作，用轻量锁；不要碰 speedRouteMu，否则在途测速的
	// 网络请求会让这里（UI 线程）卡住数秒。
	speedQueueMu.Lock()
	gen := a.speedRun
	for _, name := range names {
		if a.speedQueued[name] {
			skipped++
			continue
		}
		a.speedQueued[name] = true
		a.queuedSpeeds[name] = true
		a.speedQueue = append(a.speedQueue, speedJob{
			name: name, groups: groups, top: top, gen: gen,
		})
		added++
	}
	speedQueueMu.Unlock()

	if added == 0 {
		if !silent {
			a.setStatus("proxy.speedAllQueued")
		}
		return
	}
	a.speedTotal += added
	if !silent {
		a.setStatus("proxy.speedQueued", added, skipped)
	}
	// 只有新入队的节点需要切成「排队中」，其他卡片不动。
	for _, name := range names {
		if a.speedQueued[name] {
			a.syncNodeState(name)
			a.refreshAllGroupItems()
		}
	}
	a.ensureSpeedWorkers()
}
