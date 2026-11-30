package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// meowClient 调用 meow-rs 的 REST API。
type meowClient struct {
	base   string
	secret string
	http   *http.Client
}

func newMeowClient(base, secret string) *meowClient {
	return &meowClient{
		base:   strings.TrimRight(base, "/"),
		secret: secret,
		http:   &http.Client{Timeout: 5 * time.Second},
	}
}

func (c *meowClient) do(method, path string, body, out any, timeout time.Duration) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.secret != "" {
		req.Header.Set("Authorization", "Bearer "+c.secret)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		data, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("%s %s: %s", method, path, strings.TrimSpace(string(data)))
	}
	if out == nil || resp.StatusCode == http.StatusNoContent {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (c *meowClient) get(path string, out any) error {
	return c.do(http.MethodGet, path, nil, out, 5*time.Second)
}

func escaped(s string) string { return url.PathEscape(s) }

// ── 数据结构 ──────────────────────────────────────────────────────

// meowConfig 是 GET /configs 返回的完整内核配置。
// 字段对应 meow-rs（Mihomo 兼容）通过 REST API 暴露的可读写项；
// 没被 API 暴露的（如 authentication）只能改 YAML 文件，不在此结构里。
type meowConfig struct {
	Mode               string   `json:"mode"`
	MixedPort          int      `json:"mixed-port"`
	SocksPort          int      `json:"socks-port"`
	Port               int      `json:"port"` // HTTP 端口
	RedirPort          int      `json:"redir-port"`
	TProxyPort         int      `json:"tproxy-port"`
	ExternalController string   `json:"external-controller"`
	AllowLAN           bool     `json:"allow-lan"`
	BindAddress        string   `json:"bind-address"`
	IPv6               bool     `json:"ipv6"`
	LogLevel           string   `json:"log-level"`
	UnifiedDelay       bool     `json:"unified-delay"`
	Sniffing           bool     `json:"sniffing"`
	SkipAuthPrefixes   []string `json:"skip-auth-prefixes"`
	RoutingMark        int      `json:"routing-mark"`
	InterfaceName      string   `json:"interface-name"`
	GlobalUA           string   `json:"global-ua"`
	GlobalClientFP     string   `json:"global-client-fingerprint"`
	TCPConcurrent      bool     `json:"tcp-concurrent"`
	FindProcessMode    string   `json:"find-process-mode"`
	KeepAliveIdle      int      `json:"keep-alive-idle"`
	KeepAliveInterval  int      `json:"keep-alive-interval"`
	DisableKeepAlive   bool     `json:"disable-keep-alive"`
	StoreSelected      bool     `json:"store-selected"`
	StoreFakeIP        bool     `json:"store-fake-ip"`
	TUNEnable          bool     `json:"tun-enable"`

	// Secret 是控制面板口令。meow 的 /configs 会返回它，但改动需要写配置文件并重启内核，
	// 内核页只读展示，不通过 PATCH 修改。
	Secret string `json:"secret"`

	// TUN / 虚拟网卡配置。meow-rs 的 GET /configs 会把 tun.enable 报为运行状态，
	// 其余字段回显已提交的 tun: 配置；PATCH /configs 只接受 tun 对象，不接受 tun-enable。
	TUN tunFields `json:"tun"`
}

// tunFields 对应 meow-rs 的 tun: 配置段。AutoRoute 用 any 接收，
// 因为它既可能是 bool（true/false），也可能是字符串（fake-ip / global）。
type tunFields struct {
	Enable            bool     `json:"enable"`
	Device            string   `json:"device"`
	MTU               int      `json:"mtu"`
	AutoRoute         any      `json:"auto-route"`
	OutboundInterface string   `json:"outbound-interface"`
	DNSHijack         []string `json:"dns-hijack"`
	Stack             string   `json:"stack"`
	Inet4Address      string   `json:"inet4-address"`
	Inet6Address      string   `json:"inet6-address"`
	UDPTimeout        int      `json:"udp-timeout"`
}

// connectionMeta 是 meow /connections 返回的元数据。destinationIP 在少数
// 连接里会是字符串 "None"（无目标 IP，只有域名），所以用 string 而不是 json.RawMessage。
type connectionMeta struct {
	Network          string   `json:"network"`
	Type             string   `json:"type"`
	SourceIP         string   `json:"sourceIP"`
	DestinationIP    string   `json:"destinationIP"`
	SourcePort       int      `json:"sourcePort"`
	DestinationPort  int      `json:"destinationPort"`
	Host             string   `json:"host"`
	DNSMode          string   `json:"dnsMode"`
	Process          string   `json:"process"`
	ProcessPath      string   `json:"processPath"`
	SniffHost        string   `json:"sniffHost"`
	SourceGeoIP      []string `json:"sourceGeoIP"`
	DestinationGeoIP []string `json:"destinationGeoIP"`
}

// connectionInfo 是一条活动连接。Start 是 RFC3339 字符串，如 "2026-11-29T10:41:48Z"；
// Chains 是命中节点链（最后一项通常是策略组，前面是实际节点）。
type connectionInfo struct {
	ID          string         `json:"id"`
	Metadata    connectionMeta `json:"metadata"`
	Upload      int64          `json:"upload"`
	Download    int64          `json:"download"`
	Start       string         `json:"start"`
	Chains      []string       `json:"chains"`
	Rule        string         `json:"rule"`
	RulePayload string         `json:"rulePayload"`
}

type connectionsData struct {
	UploadTotal   int64            `json:"uploadTotal"`
	DownloadTotal int64            `json:"downloadTotal"`
	Memory        int64            `json:"memory"`
	Connections   []connectionInfo `json:"connections"`
}

type trafficData struct {
	Up        int64 `json:"up"`
	Down      int64 `json:"down"`
	UpTotal   int64 `json:"upTotal"`
	DownTotal int64 `json:"downTotal"`
}

type proxyInfo struct {
	Name         string   `json:"name"`
	Type         string   `json:"type"`
	Alive        bool     `json:"alive"`
	UDP          bool     `json:"udp"`
	Delay        int      `json:"delay"` // 最近一次测速结果，毫秒；0 表示未测过或不可达
	ProviderName string   `json:"provider-name"`
	All          []string `json:"all"`
	Now          string   `json:"now"`
}

type proxiesData struct {
	Proxies map[string]proxyInfo `json:"proxies"`
}

type proxyGroup struct {
	Name      string   `json:"name"`
	Type      string   `json:"type"`
	Proxies   []string `json:"proxies"`
	Now       string   `json:"now"`
	URL       *string  `json:"url"`
	Interval  *int     `json:"interval"`
	Tolerance *int     `json:"tolerance"`
}

// subscription 是 meow 自带的“合并进主配置”订阅模型保留类型。
// MeowGo 现在使用 profiles.go 的独立档案模型，下面的订阅接口仅作兼容参考，UI 不再调用。
type subscription struct {
	Name        string `json:"name"`
	URL         string `json:"url"`
	ProxyCount  int    `json:"proxy_count"`
	GroupCount  int    `json:"group_count"`
	RuleCount   int    `json:"rule_count"`
	LastUpdated int64  `json:"last_updated"`
}

type meowRule struct {
	Index   int    `json:"index"`
	Type    string `json:"type"`
	Payload string `json:"payload"`
	Proxy   string `json:"proxy"`
	Size    int    `json:"size"`
}

type rulesData struct {
	Rules []meowRule `json:"rules"`
}

// ── 接口 ──────────────────────────────────────────────────────────

func (c *meowClient) config() (meowConfig, error) {
	var out meowConfig
	err := c.get("/configs", &out)
	return out, err
}

func (c *meowClient) connectionCount() (int, error) {
	var out connectionsData
	err := c.get("/connections", &out)
	return len(out.Connections), err
}

// connections 返回全部活动连接详情，供连接页展示。
func (c *meowClient) connections() ([]connectionInfo, error) {
	var out connectionsData
	if err := c.get("/connections", &out); err != nil {
		return nil, err
	}
	return out.Connections, nil
}

// closeConnection 断开单条连接；id 来自 /connections 的 id 字段。
func (c *meowClient) closeConnection(id string) error {
	if id == "" {
		return fmt.Errorf("empty connection id")
	}
	return c.do(http.MethodDelete, "/connections/"+escaped(id), nil, nil, 5*time.Second)
}

func (c *meowClient) traffic() (trafficData, error) {
	var out trafficData
	err := c.get("/traffic", &out)
	return out, err
}

func (c *meowClient) proxies() (map[string]proxyInfo, error) {
	var out proxiesData
	err := c.get("/proxies", &out)
	return out.Proxies, err
}

func (c *meowClient) groups() ([]proxyGroup, error) {
	var out []proxyGroup
	err := c.get("/api/proxy-groups", &out)
	return out, err
}

func (c *meowClient) subscriptions() ([]subscription, error) {
	var out []subscription
	err := c.get("/api/subscriptions", &out)
	return out, err
}

func (c *meowClient) rules() ([]meowRule, error) {
	var out rulesData
	err := c.get("/rules", &out)
	return out.Rules, err
}

func (c *meowClient) setMode(mode string) error {
	return c.do(http.MethodPatch, "/configs", map[string]string{"mode": mode}, nil, 5*time.Second)
}

// updateConfig 通过 PATCH /configs 修改一个或多个内核配置项。
// meow-rs 对支持的字段返回 204；传错的字段名则忽略，所以只传上面结构里确认支持的 key。
func (c *meowClient) updateConfig(patch map[string]any) error {
	return c.do(http.MethodPatch, "/configs", patch, nil, 5*time.Second)
}

// updateTUN 通过 PATCH /configs 的 tun 对象修改虚拟网卡配置。
// meow-rs 会合并字段并热更新 TUN listener（stop → spawn），不需要重启进程；
// tun-enable 只是 GET 响应里的运行状态，不是可写字段。
func (c *meowClient) updateTUN(fields map[string]any) error {
	return c.do(http.MethodPatch, "/configs", map[string]any{"tun": fields}, nil, 10*time.Second)
}

// reloadConfig 通过 PUT /configs?force=true 重新加载完整 YAML，用于修改
// PATCH 不支持的字段（端口、监听地址、IPv6、allow-lan 等）。
// payload 是整份配置的 base64，force=true 允许改端口（Clash 规范要求优雅关闭旧监听）。
func (c *meowClient) reloadConfig(yaml string) error {
	body := map[string]string{"payload": base64.StdEncoding.EncodeToString([]byte(yaml))}
	return c.do(http.MethodPut, "/configs?force=true", body, nil, 30*time.Second)
}

// saveConfig 把当前运行配置写回磁盘。PATCH 只改运行时状态，
// TUN 设置改完后调一次，才能让配置在内核重启后仍然保留。
func (c *meowClient) saveConfig() error {
	return c.do(http.MethodPost, "/api/config/save", nil, nil, 5*time.Second)
}

func (c *meowClient) selectProxy(group, name string) error {
	path := "/api/proxy-groups/" + escaped(group) + "/select"
	return c.do(http.MethodPut, path, map[string]string{"name": name}, nil, 5*time.Second)
}

// testProxyDelay 测单个节点的延迟，返回毫秒。
// meow 用 Clash 风格接口 GET /proxies/{name}/delay?timeout=...&url=...
func (c *meowClient) testProxyDelay(name string) (int, error) {
	path := "/proxies/" + url.PathEscape(name) + "/delay?timeout=5000&url=" + url.QueryEscape("http://www.gstatic.com/generate_204")
	var out struct {
		Delay int `json:"delay"`
	}
	err := c.do(http.MethodGet, path, nil, &out, 8*time.Second)
	return out.Delay, err
}

func (c *meowClient) addSubscription(name, subURL string, interval int) (subscription, error) {
	var out subscription
	body := map[string]any{"name": name, "url": subURL}
	if interval > 0 {
		body["interval"] = interval
	}
	err := c.do(http.MethodPost, "/api/subscriptions", body, &out, 60*time.Second)
	return out, err
}

func (c *meowClient) refreshSubscription(name string) (subscription, error) {
	var out subscription
	path := "/api/subscriptions/" + escaped(name) + "/refresh"
	err := c.do(http.MethodPost, path, nil, &out, 60*time.Second)
	return out, err
}

func (c *meowClient) deleteSubscription(name string) error {
	path := "/api/subscriptions/" + escaped(name)
	return c.do(http.MethodDelete, path, nil, nil, 10*time.Second)
}

func (c *meowClient) createGroup(g proxyGroup) error {
	return c.do(http.MethodPost, "/api/proxy-groups", g, nil, 10*time.Second)
}

func (c *meowClient) deleteGroup(name string) error {
	path := "/api/proxy-groups/" + escaped(name)
	return c.do(http.MethodDelete, path, nil, nil, 10*time.Second)
}

func (c *meowClient) appendRule(rule string) error {
	return c.do(http.MethodPost, "/rules/append", map[string]string{"rule": rule}, nil, 10*time.Second)
}

func (c *meowClient) deleteRule(index int) error {
	path := fmt.Sprintf("/rules/%d", index)
	return c.do(http.MethodDelete, path, nil, nil, 10*time.Second)
}

func (c *meowClient) reorderRule(from, to int) error {
	return c.do(http.MethodPost, "/rules/reorder", map[string]int{"from": from, "to": to}, nil, 10*time.Second)
}
