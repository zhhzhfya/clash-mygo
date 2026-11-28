package main

import (
	"bytes"
	"context"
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

type meowConfig struct {
	Mode               string `json:"mode"`
	MixedPort          int    `json:"mixed-port"`
	SocksPort          int    `json:"socks-port"`
	Port               int    `json:"port"`
	ExternalController string `json:"external-controller"`
}

type connectionsData struct {
	Connections []any `json:"connections"`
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
