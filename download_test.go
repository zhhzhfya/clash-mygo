package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSpeedTestNamesOnlyMeasured(t *testing.T) {
	g := proxyGroup{Proxies: []string{"A", "B", "C", "DIRECT", "REJECT", ""}}
	proxies := map[string]proxyInfo{
		"A": {Delay: 120}, // 内核还有延迟值
		"B": {Delay: 0},   // 没测过
		"C": {Delay: 0},   // 内核清零但有本地缓存
	}
	measured := map[string]int{"C": 80}
	got := speedTestNames(g, proxies, measured)
	want := []string{"A", "C"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("speedTestNames = %q, want %q", got, want)
	}
}

func TestFormatSpeed(t *testing.T) {
	cases := []struct {
		bps  float64
		want string
	}{
		{512 * 1024, "512 KB/s"},
		{5 * 1024 * 1024, "5.0 MB/s"},
	}
	for _, tc := range cases {
		if got := formatSpeed(tc.bps); got != tc.want {
			t.Errorf("formatSpeed(%v) = %q, want %q", tc.bps, got, tc.want)
		}
	}
}

// 用一个普通 httptest 服务假扮 HTTP 代理：Transport 会发绝对 URL，
// handler 不区分路径直接写固定字节，足以验证计时与字节统计链路。
func TestMeasureDownloadSpeed(t *testing.T) {
	payload := bytes.Repeat([]byte("x"), 128*1024)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer srv.Close()
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}
	bps, err := measureDownloadSpeed(port, srv.URL+"/__down?bytes=131072")
	if err != nil {
		t.Fatalf("measureDownloadSpeed: %v", err)
	}
	if bps <= 0 {
		t.Errorf("speed = %v, want > 0", bps)
	}
	if _, err := measureDownloadSpeed(0, srv.URL); err == nil {
		t.Error("port 0 should fail")
	}
}

func TestDownloadProxyPort(t *testing.T) {
	if got := downloadProxyPort(meowConfig{Port: 7890, MixedPort: 7891}); got != 7890 {
		t.Errorf("HTTP port preference = %d, want 7890", got)
	}
	if got := downloadProxyPort(meowConfig{MixedPort: 7891}); got != 7891 {
		t.Errorf("mixed port fallback = %d, want 7891", got)
	}
}

// 分组标题栏应出现下载测速按钮，节点卡片右上角应显示速度标签。
func TestDownloadSpeedUI(t *testing.T) {
	old := currentLang
	currentLang = langSimplified
	defer func() { currentLang = old }()

	a := &app{
		router:        ui.NewRouter("/proxy"),
		sidebarWidth:  250,
		language:      languageOptions[0],
		groups:        []proxyGroup{{Name: "测试组", Type: "select", Proxies: []string{"节点 A"}, Now: "节点 A"}},
		proxies:       map[string]proxyInfo{"节点 A": {Name: "节点 A", Type: "ss", Delay: 100}},
		measuredDelay: map[string]int{"节点 A": 100},
		nodeSpeeds:    map[string]float64{"节点 A": 5 * 1024 * 1024},
	}
	tt := ui.NewTester(a.view, 1100, 760)
	if _, ok := tt.AccessNamed("测下载速度"); !ok {
		t.Errorf("download speed button missing, texts %q", tt.Texts())
	}
	if !tt.HasText("5.0 MB/s") {
		t.Errorf("node speed label missing, texts %q", tt.Texts())
	}
}

func TestPrepareSpeedRoute(t *testing.T) {
	groups := []proxyGroup{
		{Name: "顶层", Type: "select", Proxies: []string{"手工组", "香港组", "DIRECT"}, Now: "香港组"},
		{Name: "手工组", Type: "select", Proxies: []string{"节点 A"}, Now: "节点 A"},
		{Name: "香港组", Type: "url-test", Proxies: []string{"节点 B"}, Now: "节点 B"},
	}
	top := groups[0]
	r, err := prepareSpeedRoute(groups, top, "节点 A")
	if err != nil {
		t.Fatal(err)
	}
	wantNested := []routeHop{
		{group: "顶层", original: "香港组", target: "手工组"},
		{group: "手工组", original: "节点 A", target: "节点 A"},
	}
	if !reflect.DeepEqual(r.hops, wantNested) {
		t.Errorf("nested route = %+v, want %+v", r.hops, wantNested)
	}
	r, err = prepareSpeedRoute(groups, top, "DIRECT")
	wantDirect := []routeHop{{group: "顶层", original: "香港组", target: "DIRECT"}}
	if err != nil || !reflect.DeepEqual(r.hops, wantDirect) {
		t.Errorf("direct route = %+v, err = %v", r.hops, err)
	}
	if _, err := prepareSpeedRoute(groups, top, "不存在的节点"); err == nil {
		t.Error("unreachable node should fail")
	}
}

func TestSpeedRouteApplyRestore(t *testing.T) {
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name string `json:"name"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		calls = append(calls, r.URL.Path+"="+body.Name)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	cl := newMeowClient(srv.URL, "")
	r := speedRoute{hops: []routeHop{
		{group: "顶层", original: "原顶层", target: "手工组"},
		{group: "手工组", original: "原子组", target: "待测节点"},
	}}
	if err := r.apply(cl, "待测节点"); err != nil {
		t.Fatal(err)
	}
	if err := r.restore(cl); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"/api/proxy-groups/顶层/select=手工组",
		"/api/proxy-groups/手工组/select=待测节点",
		"/api/proxy-groups/手工组/select=原子组",
		"/api/proxy-groups/顶层/select=原顶层",
	}
	if !reflect.DeepEqual(calls, want) {
		t.Errorf("calls = %q, want %q", calls, want)
	}
}

// 队列去重：已在队列/测速中的节点不重复入队，新节点可持续追加。
func TestSpeedQueueDedup(t *testing.T) {
	a := &app{
		client:              newMeowClient("http://127.0.0.1:9090", ""),
		cfg:                 meowConfig{Port: 7890},
		speedWorkersRunning: true, // 只验证入队/去重，不启动 worker 消费队列
		groups: []proxyGroup{
			{Name: "顶层", Type: "select", Proxies: []string{"选组"}, Now: "选组"},
			{Name: "选组", Type: "select", Proxies: []string{"A", "B", "C"}, Now: "A"},
		},
		proxies: map[string]proxyInfo{
			"A": {Delay: 10}, "B": {Delay: 20}, "C": {Delay: 30},
		},
		measuredDelay: map[string]int{},
	}
	group := proxyGroup{Name: "选组", Type: "select", Proxies: []string{"A", "B", "C"}, Now: "A"}
	// 第一次：A/B/C 全部入队。
	a.testGroupDownloadSpeed(group)
	if n := len(a.speedQueue); n != 3 {
		t.Fatalf("queue size = %d, want 3", n)
	}
	for _, name := range []string{"A", "B", "C"} {
		if !a.speedQueued[name] || !a.queuedSpeeds[name] {
			t.Errorf("%s not marked queued", name)
		}
	}
	// 第二次点同一组：全部跳过，队列不变。
	a.testGroupDownloadSpeed(group)
	if n := len(a.speedQueue); n != 3 {
		t.Fatalf("queue size after duplicate click = %d, want 3", n)
	}
	if a.speedTotal != 3 {
		t.Errorf("speedTotal = %d, want 3", a.speedTotal)
	}
	// 新增一个节点后再次点击：只有新节点入队。
	a.proxies["D"] = proxyInfo{Delay: 40}
	group.Proxies = []string{"A", "B", "C", "D"}
	a.testGroupDownloadSpeed(group)
	if n := len(a.speedQueue); n != 4 {
		t.Fatalf("queue size after adding D = %d, want 4", n)
	}
	if !a.speedQueued["D"] {
		t.Error("D not queued")
	}
	if a.speedTotal != 4 {
		t.Errorf("speedTotal = %d, want 4", a.speedTotal)
	}
}

// 排队中/测速中节点在卡片右上角显示对应状态标签。
func TestSpeedQueueStatusUI(t *testing.T) {
	old := currentLang
	currentLang = langSimplified
	defer func() { currentLang = old }()

	a := &app{
		router:       ui.NewRouter("/proxy"),
		sidebarWidth: 250,
		language:     languageOptions[0],
		groups:       []proxyGroup{{Name: "测试组", Type: "select", Proxies: []string{"排队节点", "测速节点"}, Now: "排队节点"}},
		proxies: map[string]proxyInfo{
			"排队节点": {Delay: 100},
			"测速节点": {Delay: 100},
		},
		measuredDelay: map[string]int{"排队节点": 100, "测速节点": 100},
		queuedSpeeds:  map[string]bool{"排队节点": true},
		testingSpeeds: map[string]bool{"测速节点": true},
	}
	tt := ui.NewTester(a.view, 1100, 760)
	if !tt.HasText("排队中") {
		t.Errorf("queued tag missing, texts %q", tt.Texts())
	}
	if !tt.HasText("测速中") {
		t.Errorf("testing tag missing, texts %q", tt.Texts())
	}
}

// 回归：在途测速持有 speedRouteMu 做慢网络请求时，点击另一组下载测速
// 只应入队、不应等待网络锁，否则 UI 线程会被卡住数秒。
func TestEnqueueNotBlockedByRouteLock(t *testing.T) {
	speedRouteMu.Lock()
	defer speedRouteMu.Unlock() // 模拟某 worker 正在“切路由+建连”临界区内

	a := &app{
		cfg:                 meowConfig{Port: 7890},
		speedWorkersRunning: true, // 不启动真实 worker，只验证入队不阻塞
		groups: []proxyGroup{
			{Name: "顶层", Type: "select", Proxies: []string{"选组"}, Now: "选组"},
			{Name: "选组", Type: "select", Proxies: []string{"A"}, Now: "A"},
		},
		proxies:       map[string]proxyInfo{"A": {Delay: 10}},
		measuredDelay: map[string]int{},
	}
	done := make(chan struct{})
	go func() {
		a.testGroupDownloadSpeed(proxyGroup{Name: "选组", Type: "select", Proxies: []string{"A"}, Now: "A"})
		close(done)
	}()
	select {
	case <-done:
		if len(a.speedQueue) != 1 {
			t.Errorf("queue size = %d, want 1", len(a.speedQueue))
		}
	case <-time.After(time.Second):
		t.Fatal("点击另一组下载测速被在途网络锁阻塞，UI 会卡住")
	}
}

// 测速中手动切节点：旧任务作废，但排队/测速中的节点按新代际重新入队，
// 队列与界面标签不消失，状态栏仍保留“已切换到 X”。
func TestRequeuePendingSpeedTestsOnSelect(t *testing.T) {
	a := &app{
		cfg:                 meowConfig{Port: 7890},
		speedWorkersRunning: true, // 不启动真实 worker，只验证重排
		groups: []proxyGroup{
			{Name: "顶层", Type: "select", Proxies: []string{"选组"}, Now: "选组"},
			{Name: "选组", Type: "select", Proxies: []string{"A", "B"}, Now: "A"},
		},
		nodeSpeeds:    map[string]float64{"A": 1024 * 1024},
		speedQueue:    []speedJob{{name: "A", gen: 0}},
		speedQueued:   map[string]bool{"A": true},
		queuedSpeeds:  map[string]bool{"A": true},
		testingSpeeds: map[string]bool{"B": true},
		speedTotal:    2,
	}
	a.setStatus("proxy.switched", "B")

	a.requeuePendingSpeedTests("选组", "B")

	if len(a.speedQueue) != 2 {
		t.Fatalf("queue size = %d, want 2 (A queued + B testing)", len(a.speedQueue))
	}
	for _, job := range a.speedQueue {
		if job.gen != a.speedRun {
			t.Errorf("job %s gen = %d, want %d", job.name, job.gen, a.speedRun)
		}
	}
	if !a.queuedSpeeds["A"] || !a.queuedSpeeds["B"] {
		t.Errorf("queued tags lost: %+v", a.queuedSpeeds)
	}
	if len(a.testingSpeeds) != 0 {
		t.Errorf("testing tags should be reset before requeue: %+v", a.testingSpeeds)
	}
	if a.groups[1].Now != "B" {
		t.Errorf("local group selection = %q, want B", a.groups[1].Now)
	}
	if a.statusKey != "proxy.switched" {
		t.Errorf("status key = %q, want proxy.switched (requeue must be silent)", a.statusKey)
	}
}

// 点击节点右上角的速度标签应重新入队该节点，并清掉旧速度显示。
func TestRetestNodeDownloadSpeed(t *testing.T) {
	a := &app{
		cfg:                 meowConfig{Port: 7890},
		speedWorkersRunning: true, // 只验证入队，不启动真实 worker
		groups: []proxyGroup{
			{Name: "顶层", Type: "select", Proxies: []string{"选组"}, Now: "选组"},
			{Name: "选组", Type: "select", Proxies: []string{"A"}, Now: "A"},
		},
		nodeSpeeds: map[string]float64{"A": 5 * 1024 * 1024},
	}
	a.retestNodeDownloadSpeed("A")
	if len(a.speedQueue) != 1 || a.speedQueue[0].name != "A" {
		t.Fatalf("queue = %+v, want one job for A", a.speedQueue)
	}
	if !a.speedQueued["A"] || !a.queuedSpeeds["A"] {
		t.Error("A not marked queued after retest click")
	}
	if _, ok := a.nodeSpeeds["A"]; ok {
		t.Error("old speed should be cleared while queued")
	}
	// 再点一次（此时标签已变成“排队中”）不应重复入队。
	a.retestNodeDownloadSpeed("A")
	if len(a.speedQueue) != 1 {
		t.Errorf("queue size after duplicate retest = %d, want 1", len(a.speedQueue))
	}
}

// 速度标签应是 accessible 按钮，点击触发单节点重测。
func TestSpeedLabelClickableUI(t *testing.T) {
	old := currentLang
	currentLang = langSimplified
	defer func() { currentLang = old }()

	a := &app{
		router:              ui.NewRouter("/proxy"),
		sidebarWidth:        250,
		language:            languageOptions[0],
		cfg:                 meowConfig{Port: 7890},
		speedWorkersRunning: true,
		groups: []proxyGroup{
			{Name: "顶层", Type: "select", Proxies: []string{"节点 A"}, Now: "节点 A"},
		},
		proxies:    map[string]proxyInfo{"节点 A": {Name: "节点 A", Delay: 100}},
		nodeSpeeds: map[string]float64{"节点 A": 5 * 1024 * 1024},
	}
	tt := ui.NewTester(a.view, 1100, 760)
	if err := tt.Click("重新测下载速度: 节点 A"); err != nil {
		t.Fatalf("click speed label: %v", err)
	}
	if len(a.speedQueue) != 1 || a.speedQueue[0].name != "节点 A" {
		t.Fatalf("queue after click = %+v, want one job for 节点 A", a.speedQueue)
	}
}

// 测速完成后写 nodeSpeeds 并同步节点信号，速度标签应就地更新，
// 不必重建整页（信号驱动的细粒度刷新）。
func TestSpeedResultTriggersViewRefresh(t *testing.T) {
	old := currentLang
	currentLang = langSimplified
	defer func() { currentLang = old }()

	a := &app{
		router:              ui.NewRouter("/proxy"),
		sidebarWidth:        250,
		language:            languageOptions[0],
		cfg:                 meowConfig{Port: 7890},
		speedWorkersRunning: true,
		groups: []proxyGroup{
			{Name: "顶层", Type: "select", Proxies: []string{"节点 A"}, Now: "节点 A"},
		},
		proxies:       map[string]proxyInfo{"节点 A": {Name: "节点 A", Delay: 100}},
		measuredDelay: map[string]int{"节点 A": 100},
		nodeSpeeds:    map[string]float64{},
		failedSpeeds:  map[string]bool{},
		queuedSpeeds:  map[string]bool{},
		testingSpeeds: map[string]bool{},
		speedQueued:   map[string]bool{},
	}
	tt := ui.NewTester(a.view, 1100, 760)
	if tt.HasText("5.0 MB/s") {
		t.Fatalf("unexpected speed label before test, texts %q", tt.Texts())
	}
	// 模拟 worker 完成：写结果并只同步目标节点的信号。
	a.nodeSpeeds["节点 A"] = 5 * 1024 * 1024
	a.syncNodeState("节点 A")
	tt.Frame()
	if !tt.HasText("5.0 MB/s") {
		t.Errorf("speed result not shown after node signal update, texts %q", tt.Texts())
	}
}

// 标题栏（代理页）应有“测全部节点下载速度”按钮。
func TestTitleBarDownloadAllButton(t *testing.T) {
	old := currentLang
	currentLang = langSimplified
	defer func() { currentLang = old }()

	a := &app{
		router:       ui.NewRouter("/proxy"),
		sidebarWidth: 250,
		language:     languageOptions[0],
		groups:       []proxyGroup{{Name: "测试组", Type: "select", Proxies: []string{"节点 A"}, Now: "节点 A"}},
		proxies:      map[string]proxyInfo{"节点 A": {Name: "节点 A", Delay: 100}},
	}
	tt := ui.NewTester(a.view, 1100, 760)
	if _, ok := tt.AccessNamed("测全部节点下载速度"); !ok {
		t.Errorf("title bar download-all button missing, texts %q", tt.Texts())
	}
}

// 用户切节点必须和测速临时路由串行：锁被占用期间不发出 select 请求，
// 等锁释放后才执行，避免被在途 worker 的 apply 覆盖成"测速中的节点"。
func TestSelectProxySerializedWaitsForRouteLock(t *testing.T) {
	called := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name string `json:"name"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		called <- body.Name
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	cl := newMeowClient(srv.URL, "")

	// 模拟 worker 正在临界区里临时切路由：先占住锁。
	speedRouteMu.Lock()
	done := make(chan error, 1)
	go func() { done <- selectProxySerialized(cl, "顶层", "用户选的节点") }()

	select {
	case name := <-called:
		t.Fatalf("select %q fired while route lock held", name)
	case <-time.After(80 * time.Millisecond):
	}
	speedRouteMu.Unlock()

	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("selectProxySerialized did not finish after unlock")
	}
	if name := <-called; name != "用户选的节点" {
		t.Errorf("selected %q, want 用户选的节点", name)
	}
}

// 测速进行中，refresh 拉到的 groups 里 select 组的 Now 应保留本地用户选择，
// 不被临时路由指向的被测节点覆盖；新出现的组保持内核值。
func TestPreserveSelectedNodes(t *testing.T) {
	local := []proxyGroup{
		{Name: "顶层", Type: "select", Now: "用户选的节点"},
		{Name: "手工组", Type: "select", Now: "A"},
		{Name: "DIRECT", Type: "direct", Now: ""},
	}
	fresh := []proxyGroup{
		{Name: "顶层", Type: "select", Now: "被测节点"},
		{Name: "手工组", Type: "select", Now: "被测节点"},
		{Name: "新组", Type: "select", Now: "内核默认"},
	}

	preserveSelectedNodes(fresh, local, true)
	if fresh[0].Now != "用户选的节点" || fresh[1].Now != "A" {
		t.Errorf("overwritten wrong: top=%q sub=%q", fresh[0].Now, fresh[1].Now)
	}
	if fresh[2].Now != "内核默认" {
		t.Errorf("new group should keep kernel value, got %q", fresh[2].Now)
	}

	// 非测速期间不保护，界面跟随内核值。
	fresh2 := []proxyGroup{{Name: "顶层", Type: "select", Now: "内核新值"}}
	preserveSelectedNodes(fresh2, local, false)
	if fresh2[0].Now != "内核新值" {
		t.Errorf("inactive should keep kernel value, got %q", fresh2[0].Now)
	}
}

// speedTestingActive 只统计排队中/测速中的节点。
func TestSpeedTestingActive(t *testing.T) {
	a := &app{}
	if a.speedTestingActive() {
		t.Error("empty state should be inactive")
	}
	a.queuedSpeeds = map[string]bool{"A": true}
	if !a.speedTestingActive() {
		t.Error("queued node should be active")
	}
	a.queuedSpeeds = nil
	a.testingSpeeds = map[string]bool{"B": true}
	if !a.speedTestingActive() {
		t.Error("testing node should be active")
	}
}

// 真实订阅的多级组链：顶层 select → fallback → fallback → url-test → 节点。
// 中间层不再是 select，旧的 prepareSpeedRoute 会失败导致全组测速全红。
func TestPrepareSpeedRouteMultiLevel(t *testing.T) {
	node := "D🔴🇰🇷hos 节点"
	groups := []proxyGroup{
		{Name: "📹", Type: "select", Proxies: []string{"🎬", "📺"}, Now: "🎬"},
		{Name: "🎬", Type: "fallback", Proxies: []string{"🇸🇬", "♻️"}, Now: "🇸🇬"},
		{Name: "🇸🇬", Type: "fallback", Proxies: []string{node, "♻️"}, Now: node},
		{Name: "♻️", Type: "url-test", Proxies: []string{node, "其他节点"}, Now: node},
	}
	top := groups[0]
	route, err := prepareSpeedRoute(groups, top, node)
	if err != nil {
		t.Fatalf("multi-level route should be found: %v", err)
	}
	if !route.valid() {
		t.Fatal("route should be valid")
	}
	// 期望路径：📹→🎬, 🎬→🇸🇬, 🇸🇬→node（在最深可选到 node 的组停下）
	want := []routeHop{
		{group: "📹", original: "🎬", target: "🎬"},
		{group: "🎬", original: "🇸🇬", target: "🇸🇬"},
		{group: "🇸🇬", original: node, target: node},
	}
	if !reflect.DeepEqual(route.hops, want) {
		t.Errorf("hops = %+v, want %+v", route.hops, want)
	}

	// apply/restore 的切换顺序：apply 从外到内，restore 从内到外。
	var applied []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name string `json:"name"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		group := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/proxy-groups/"), "/select")
		if r.Method == http.MethodPut {
			applied = append(applied, group+"→"+body.Name)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	cl := newMeowClient(srv.URL, "")
	if err := route.apply(cl, node); err != nil {
		t.Fatal(err)
	}
	// apply 用 target：从外到内逐级切换，共 3 跳。
	if len(applied) != len(want) {
		t.Errorf("apply calls = %d, want %d: %v", len(applied), len(want), applied)
	}
	if err := route.restore(cl); err != nil {
		t.Fatal(err)
	}
}

// url-test / fallback 中间层且原值与目标不同时，restore 必须用 original 逆序还原。
func TestSpeedRouteRestoreUsesOriginal(t *testing.T) {
	groups := []proxyGroup{
		{Name: "顶层", Type: "select", Proxies: []string{"♻️"}, Now: "♻️"},
		{Name: "♻️", Type: "url-test", Proxies: []string{"目标节点", "原节点"}, Now: "原节点"},
	}
	route, err := prepareSpeedRoute(groups, groups[0], "目标节点")
	if err != nil {
		t.Fatal(err)
	}
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name string `json:"name"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		group := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/proxy-groups/"), "/select")
		calls = append(calls, group+"→"+body.Name)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	cl := newMeowClient(srv.URL, "")
	if err := route.apply(cl, "目标节点"); err != nil {
		t.Fatal(err)
	}
	if err := route.restore(cl); err != nil {
		t.Fatal(err)
	}
	// apply: 顶层→♻️, ♻️→目标节点；restore 逆序: ♻️→原节点, 顶层→♻️
	wanted := []string{
		"顶层→♻️", "♻️→目标节点", // apply
		"♻️→原节点", "顶层→♻️", // restore（逆序，用 original）
	}
	if !reflect.DeepEqual(calls, wanted) {
		t.Errorf("calls = %v, want %v", calls, wanted)
	}
}
