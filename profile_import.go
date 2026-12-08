package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// buildImportedProfile 把外部 Clash YAML 整理成一份可独立启动的档案。
// name 取源文件名（去扩展名），URL 留空表示本地档案。
// 抽成纯函数便于测试：只解析/整理字节，不碰磁盘和 UI。
func buildImportedProfile(name string, src []byte) (profile, []byte, error) {
	data := decodeMaybeBase64(src)
	var doc map[string]any
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return profile{}, nil, fmt.Errorf("%s: %v", tr("sub.invalid"), err)
	}
	if doc == nil {
		return profile{}, nil, fmt.Errorf("%s", tr("sub.invalid"))
	}
	// 与订阅下载同样处理：不让导入文件写回 subscriptions 去合并其它订阅，
	// 并补齐监听端口/控制器等基础字段，否则 meow 无法独立启动。
	delete(doc, "subscriptions")
	for k, v := range baseConfigValues() {
		doc[k] = v
	}
	p := profile{
		Name:        name,
		URL:         "",
		Interval:    0,
		ProxyCount:  countList(doc["proxies"]),
		GroupCount:  countList(doc["proxy-groups"]),
		RuleCount:   countList(doc["rules"]),
		LastUpdated: time.Now().Unix(),
	}
	out, err := yaml.Marshal(doc)
	return p, out, err
}

// importNameFromPath 从文件路径取档案名：文件名去掉扩展名并去空白。
func importNameFromPath(path string) string {
	base := filepath.Base(strings.TrimSpace(path))
	return strings.TrimSpace(strings.TrimSuffix(base, filepath.Ext(base)))
}

// importProfileFiles 把外部 YAML 文件导入为本地档案。
// 同名档案已存在时跳过（不覆盖用户已有配置），返回成功数与失败数。
func (a *app) importProfileFiles(paths []string) (int, int) {
	imported, failed := 0, 0
	for _, path := range paths {
		name := importNameFromPath(path)
		if name == "" || name == localProfile || name == tr("sub.local") {
			failed++
			continue
		}
		src, err := os.ReadFile(path)
		if err != nil {
			failed++
			continue
		}
		// 与订阅下载一致的上限，防止误选超大文件卡住 UI。
		if len(src) > 32<<20 {
			failed++
			continue
		}
		p, data, err := buildImportedProfile(name, src)
		if err != nil {
			failed++
			continue
		}
		store := loadProfiles()
		if _, exists := findProfile(store, name); exists {
			failed++
			continue
		}
		p.File = profileFileName(name, "")
		if err := saveProfileFile(p, data); err != nil {
			failed++
			continue
		}
		store.Profiles = append(store.Profiles, p)
		if err := saveProfiles(store); err != nil {
			deleteProfileFile(p)
			failed++
			continue
		}
		imported++
	}
	if imported > 0 || failed > 0 {
		updateUI(func() {
			a.profiles = loadProfiles()
			a.refresh()
			if imported > 0 && failed > 0 {
				a.setStatus("sub.importedSome", imported, failed)
			} else if imported > 0 {
				a.setStatus("sub.imported", imported)
			} else {
				a.setStatus("sub.importFail", failed)
			}
		})
	}
	return imported, failed
}
