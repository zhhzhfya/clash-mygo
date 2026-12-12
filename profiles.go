package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// profile 是一份独立的 meow 配置档案。
// URL 为空表示本地配置；URL 非空表示从订阅地址下载后保存成的独立 YAML。
type profile struct {
	Name        string `json:"name"`
	URL         string `json:"url"`
	File        string `json:"file"`
	Interval    int    `json:"interval"`
	ProxyCount  int    `json:"proxy_count"`
	GroupCount  int    `json:"group_count"`
	RuleCount   int    `json:"rule_count"`
	LastUpdated int64  `json:"last_updated"`
}

type profileStore struct {
	Active   string    `json:"active"`
	Profiles []profile `json:"profiles"`
}

const localProfile = "local"

func meowUserDataDir() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "MeowGo")
}

func profilesManifestPath() string {
	dir := meowUserDataDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "profiles.json")
}

// profilesDir 返回订阅档案的存放目录。放在用户目录（与 profiles.json 同级），
// 而不是程序目录里——这样程序目录可以被安装器/自更新器整体覆盖而不丢订阅。
func profilesDir() string {
	dir := meowUserDataDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "profiles")
}

// legacyProfilesDir 是旧版本把订阅档案存在程序目录里的位置，仅用于升级迁移。
func legacyProfilesDir() string {
	dir := meowRuntimeDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "profiles")
}

// migrateProfilesFrom 把旧目录里的订阅 YAML 复制到新目录。
// 只在目标不存在时复制（不覆盖用户已有的较新档案），源文件保留以便回滚。
// 返回实际迁移的文件数。
func migrateProfilesFrom(oldDir, newDir string) int {
	if oldDir == "" || newDir == "" || filepath.Clean(oldDir) == filepath.Clean(newDir) {
		return 0
	}
	entries, err := os.ReadDir(oldDir)
	if err != nil {
		return 0 // 旧目录不存在，正常情况
	}
	moved := 0
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".yaml") {
			continue
		}
		src := filepath.Join(oldDir, e.Name())
		dst := filepath.Join(newDir, e.Name())
		if _, err := os.Stat(dst); err == nil {
			continue // 目标已存在，不覆盖
		}
		b, err := os.ReadFile(src)
		if err != nil {
			log.Printf("profiles: migrate read %s: %v", src, err)
			continue
		}
		if err := os.MkdirAll(newDir, 0o755); err != nil {
			log.Printf("profiles: migrate mkdir: %v", err)
			return moved
		}
		if err := os.WriteFile(dst, b, 0o600); err != nil {
			log.Printf("profiles: migrate write %s: %v", dst, err)
			continue
		}
		moved++
	}
	return moved
}

// migrateProfiles 在启动时把旧程序目录里的订阅档案搬到用户目录。
// 失败只记日志，不阻断启动。
func migrateProfiles() {
	n := migrateProfilesFrom(legacyProfilesDir(), profilesDir())
	if n > 0 {
		log.Printf("profiles: migrated %d subscription file(s) to user dir", n)
	}
}

func loadProfiles() profileStore {
	s := profileStore{Active: localProfile}
	path := profilesManifestPath()
	if path == "" {
		return s
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return s
	}
	if err := json.Unmarshal(b, &s); err != nil {
		log.Printf("profiles: decode: %v", err)
		return profileStore{Active: localProfile}
	}
	if s.Active == "" {
		s.Active = localProfile
	}
	return s
}

func saveProfiles(s profileStore) error {
	path := profilesManifestPath()
	if path == "" {
		return fmt.Errorf("cannot resolve user config dir")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

func findProfile(s profileStore, name string) (profile, bool) {
	for _, p := range s.Profiles {
		if p.Name == name {
			return p, true
		}
	}
	return profile{}, false
}

func profileDisplayName(name string) string {
	if name == localProfile {
		return tr("sub.local")
	}
	return name
}

// configPathFor 返回某份档案对应的绝对 YAML 路径，供 meow -f 使用。
func configPathFor(s profileStore, name string) (string, error) {
	dir := meowRuntimeDir()
	if dir == "" {
		return "", fmt.Errorf("%s", tr("status.noexe"))
	}
	if name == localProfile {
		return filepath.Join(dir, "config.yaml"), nil
	}
	for _, p := range s.Profiles {
		if p.Name == name {
			if p.File == "" {
				return "", fmt.Errorf("profile %q has no file", name)
			}
			// 订阅档案已搬到用户目录；不能再用 meowRuntimeDir()/profiles，
			// 否则启动 meow 时读的是迁移前的旧副本。
			profiles := profilesDir()
			if profiles == "" {
				return "", fmt.Errorf("cannot resolve user config dir")
			}
			return filepath.Join(profiles, p.File), nil
		}
	}
	return "", fmt.Errorf("profile %q not found", name)
}

// defaultBaseConfigValues 是新建档案时的端口/控制器默认值（纯字面量，不读磁盘）。
// 全局端口层的首次播种也用它，保证"默认端口"只有一处定义。
func defaultBaseConfigValues() map[string]any {
	return map[string]any{
		"port":                7892,
		"socks-port":          7891,
		"mixed-port":          7890,
		"allow-lan":           true,
		"mode":                "Rule",
		"log-level":           "info",
		"external-controller": "127.0.0.1:9090",
		"secret":              nil,
		"ipv6":                nil,
		"dns":                 nil,
	}
}

// baseConfigValues 从当前本地配置中提取监听端口/控制器等基础字段。
// 订阅内容只提供 proxies / proxy-groups / rules，必须补上这些字段才能独立启动。
func baseConfigValues() map[string]any {
	defaults := defaultBaseConfigValues()
	dir := meowRuntimeDir()
	if dir == "" {
		return defaults
	}
	b, err := os.ReadFile(filepath.Join(dir, "config.yaml"))
	if err != nil {
		return defaults
	}
	var cur map[string]any
	if err := yaml.Unmarshal(b, &cur); err != nil {
		return defaults
	}
	for k := range defaults {
		if v, ok := cur[k]; ok {
			defaults[k] = v
		}
	}
	return defaults
}

var invalidFileChars = regexp.MustCompile(`[\\/:*?"<>|]+`)

func profileFileName(name, subURL string) string {
	sum := sha256.Sum256([]byte(name + "\x00" + subURL))
	clean := invalidFileChars.ReplaceAllString(strings.TrimSpace(name), "_")
	if clean == "" {
		clean = "profile"
	}
	if len(clean) > 40 {
		clean = clean[:40]
	}
	return hex.EncodeToString(sum[:4]) + "_" + clean + ".yaml"
}

// decodeMaybeBase64 兼容少数返回 base64 文本而不是明文 YAML 的订阅服务。
func decodeMaybeBase64(data []byte) []byte {
	s := strings.TrimSpace(string(data))
	if s == "" {
		return data
	}
	// 明文 YAML 一般含冒号或短横线开头的键；直接尝试按 YAML 解析。
	var probe map[string]any
	if err := yaml.Unmarshal([]byte(s), &probe); err == nil && len(probe) > 0 {
		return data
	}
	if b, err := base64.StdEncoding.DecodeString(s); err == nil {
		return b
	}
	if b, err := base64.RawStdEncoding.DecodeString(s); err == nil {
		return b
	}
	return data
}

func countList(v any) int {
	switch x := v.(type) {
	case []any:
		return len(x)
	case []map[string]any:
		return len(x)
	default:
		return 0
	}
}

// downloadProfile 下载订阅内容并拼成一份可独立启动的 meow YAML。
// 返回的 data 不写盘，调用方决定何时覆盖本地档案文件。
func downloadProfile(name, subURL string, interval int) (profile, []byte, error) {
	p := profile{Name: name, URL: subURL, Interval: interval, LastUpdated: time.Now().Unix()}
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Get(subURL)
	if err != nil {
		return p, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return p, nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return p, nil, err
	}
	data := decodeMaybeBase64(raw)
	var doc map[string]any
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return p, nil, fmt.Errorf("%s: %v", tr("sub.invalid"), err)
	}
	if doc == nil {
		doc = map[string]any{}
	}
	// 关键：不让订阅源再写回一个 subscriptions 列表去合并其它订阅。
	delete(doc, "subscriptions")
	for k, v := range baseConfigValues() {
		doc[k] = v
	}
	p.ProxyCount = countList(doc["proxies"])
	p.GroupCount = countList(doc["proxy-groups"])
	p.RuleCount = countList(doc["rules"])
	out, err := yaml.Marshal(doc)
	return p, out, err
}

func saveProfileFile(p profile, data []byte) error {
	dir := profilesDir()
	if dir == "" {
		return fmt.Errorf("%s", tr("status.noexe"))
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, p.File), data, 0o600)
}

func deleteProfileFile(p profile) {
	if p.File == "" {
		return
	}
	dir := profilesDir()
	if dir == "" {
		return
	}
	_ = os.Remove(filepath.Join(dir, p.File))
}
