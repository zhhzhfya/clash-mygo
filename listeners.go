package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strconv"

	"gopkg.in/yaml.v3"
)

// listenerConfig 是全局监听设置覆盖层。端口/监听地址属于应用级设置，
// 但每份订阅档案的 YAML 都自带这些字段，切档案时会被档案里的值覆盖，
// 出现「切到另一个订阅，混合端口变 0」的现象。
//
// 这里保存一份全局值：启动或切换档案前把端口字段覆盖写进目标 YAML，
// 保证 reload 与 restart 两条路径读到的都是同一组端口。
// 内核页改端口时同步更新本配置，使设置在订阅切换后依然保持。
type listenerConfig struct {
	MixedPort   int    `json:"mixedPort"`
	SocksPort   int    `json:"socksPort"`
	HTTPPort    int    `json:"httpPort"`
	BindAddress string `json:"bindAddress"`
}

func listenersPath() string {
	dir := meowUserDataDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "listeners.json")
}

// loadListeners 读取全局监听设置。第二个返回值表示文件是否存在，
// 首次启动时用它决定是否从当前档案播种，避免老用户端口被重置。
func loadListeners() (listenerConfig, bool) {
	path := listenersPath()
	if path == "" {
		return listenerConfig{}, false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return listenerConfig{}, false
	}
	var c listenerConfig
	if err := json.Unmarshal(b, &c); err != nil {
		log.Printf("listeners: decode: %v", err)
		return listenerConfig{}, false
	}
	if c.BindAddress == "" {
		c.BindAddress = "0.0.0.0"
	}
	return c, true
}

// loadOrSeedListeners 启动时加载全局端口；首次运行（无 listeners.json）播种一份。
// 播种优先用当前活动档案的端口（老用户升级后不突变）；但混合端口为 0 表示
// 档案没启用混合入口（如默认订阅里的 mixed-port: null），此时改用默认端口，
// 否则会把"混合端口 0"固化成全局值，用户切订阅后依然没有混合入口。
func loadOrSeedListeners(configPath string) listenerConfig {
	if c, ok := loadListeners(); ok {
		return c
	}
	defaults := defaultBaseConfigValues()
	c := listenerConfig{
		MixedPort:   yamlIntValue(defaults["mixed-port"]),
		SocksPort:   yamlIntValue(defaults["socks-port"]),
		HTTPPort:    yamlIntValue(defaults["port"]),
		BindAddress: "0.0.0.0",
	}
	if b, err := os.ReadFile(configPath); err == nil {
		fromFile := listenerConfigFromYAML(b)
		if fromFile.MixedPort > 0 {
			c = fromFile // 档案已有有效混合端口，尊重原值
		}
	}
	if err := saveListeners(c); err != nil {
		log.Printf("listeners: seed save: %v", err)
	}
	return c
}

// listenerPatchKeys 是内核页里属于全局覆盖层的字段。改这些字段时要同步回 listeners.json。
var listenerPatchKeys = map[string]bool{
	"mixed-port":   true,
	"socks-port":   true,
	"port":         true,
	"bind-address": true,
}

func hasListenerPatch(patch map[string]any) bool {
	for k := range patch {
		if listenerPatchKeys[k] {
			return true
		}
	}
	return false
}

func saveListeners(c listenerConfig) error {
	path := listenersPath()
	if path == "" {
		return os.ErrInvalid
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// listenerConfigFromYAML 从一份档案 YAML 中解析出当前端口，用于首次启动播种。
// 缺字段或值为 null 时按 0 处理（与 meow 的语义一致：0 表示不监听）。
func listenerConfigFromYAML(data []byte) listenerConfig {
	c := listenerConfig{BindAddress: "0.0.0.0"}
	var doc map[string]any
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return c
	}
	c.MixedPort = yamlIntValue(doc["mixed-port"])
	c.SocksPort = yamlIntValue(doc["socks-port"])
	c.HTTPPort = yamlIntValue(doc["port"])
	if s, ok := doc["bind-address"].(string); ok && s != "" {
		c.BindAddress = s
	}
	return c
}

func yamlIntValue(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case uint64:
		return int(n)
	case float64:
		return int(n)
	}
	return 0
}

// applyListenerOverrides 把全局端口覆盖写进档案 YAML。
// 用 patchYAMLTopLevel 只替换顶层字段，档案里的嵌套 port（如 DNS 监听）不受影响。
func applyListenerOverrides(yaml string, c listenerConfig) string {
	bind := c.BindAddress
	if bind == "" {
		bind = "0.0.0.0"
	}
	yaml = patchYAMLTopLevel(yaml, "mixed-port", strconv.Itoa(c.MixedPort))
	yaml = patchYAMLTopLevel(yaml, "socks-port", strconv.Itoa(c.SocksPort))
	yaml = patchYAMLTopLevel(yaml, "port", strconv.Itoa(c.HTTPPort))
	yaml = patchYAMLTopLevel(yaml, "bind-address", bind)
	return yaml
}

// writeListenerOverrides 把全局端口写进档案文件（原地覆盖）。
// 写回文件而不是只改 reload 的内容，是为了让 restart 回退路径（meow 从磁盘读文件）
// 也拿到同样的端口。刷新订阅重新下载档案后，下次应用时会被再次覆盖。
func writeListenerOverrides(path string, c listenerConfig) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	out := applyListenerOverrides(string(b), c)
	return os.WriteFile(path, []byte(out), 0o600)
}
