package main

import (
	"fmt"
	"time"

	"gopkg.in/yaml.v3"
)

// snapshotName 生成快照档案名：当前档案名 + 年月日时分秒。
// 未命名档案按本地配置处理。
func snapshotName(active string, now time.Time) string {
	return profileDisplayName(active) + "_" + now.Format("20060102150405")
}

// buildSnapshotYAML 从完整配置 YAML 中剔除超时（延迟测速失败）节点。
// 剔除两处：顶层 proxies 列表，以及每个 proxy-group 的 proxies 成员，
// 保证快照里不会出现指向已删节点的悬空引用。返回新 YAML 及节点/组/规则数。
func buildSnapshotYAML(src []byte, failed map[string]bool) ([]byte, int, int, int, error) {
	var doc map[string]any
	if err := yaml.Unmarshal(src, &doc); err != nil {
		return nil, 0, 0, 0, fmt.Errorf("%s: %w", tr("sub.invalid"), err)
	}
	if doc == nil {
		doc = map[string]any{}
	}

	// 顶层 proxies：按 name 过滤。
	if list, ok := doc["proxies"].([]any); ok {
		kept := make([]any, 0, len(list))
		for _, item := range list {
			m, ok := item.(map[string]any)
			if ok {
				if name, _ := m["name"].(string); failed[name] {
					continue
				}
			}
			kept = append(kept, item)
		}
		doc["proxies"] = kept
	}

	// 每个 proxy-group 的 proxies 成员：按名字过滤，避免悬空引用。
	if groups, ok := doc["proxy-groups"].([]any); ok {
		for _, g := range groups {
			gm, ok := g.(map[string]any)
			if !ok {
				continue
			}
			if members, ok := gm["proxies"].([]any); ok {
				kept := make([]any, 0, len(members))
				for _, mem := range members {
					if name, ok := mem.(string); ok && failed[name] {
						continue
					}
					kept = append(kept, mem)
				}
				gm["proxies"] = kept
			}
		}
	}

	// 不让快照再携带订阅列表，避免导入后合并其它订阅。
	delete(doc, "subscriptions")

	out, err := yaml.Marshal(doc)
	if err != nil {
		return nil, 0, 0, 0, err
	}
	return out, countList(doc["proxies"]), countList(doc["proxy-groups"]), countList(doc["rules"]), nil
}

// snapshotToastID 固定气泡 ID：同 ID 的后续提示替换前一条（"正在另存…" → 结果）。
const snapshotToastID = "snapshot-save"

// saveSnapshot 把当前生效配置另存为本地档案快照：剔除超时节点，
// 以「当前档案名_时间戳」命名，注册进订阅列表但不切换过去。
// 过程用气泡反馈：点击即显示"正在另存…"，结束（成功/失败）用同 ID 替换。
func (a *app) saveSnapshot() {
	a.toast(snapshotToastID, "snapshot.toast.start")
	yamlStr, err := a.kernelCurrentYAML()
	if err != nil {
		a.setStatus("snapshot.noConfig")
		a.toast(snapshotToastID, "snapshot.noConfig")
		return
	}
	now := time.Now()
	base := snapshotName(a.profiles.Active, now)

	// 在 UI 线程拷出失败集合，后台 goroutine 不再读 UI 字段。
	failed := make(map[string]bool, len(a.failedProxies))
	for name, bad := range a.failedProxies {
		if bad {
			failed[name] = true
		}
	}

	go func() {
		data, pc, gc, rc, err := buildSnapshotYAML([]byte(yamlStr), failed)
		if err != nil {
			updateUI(func() {
				a.setStatus("snapshot.fail", err.Error())
				a.toast(snapshotToastID, "snapshot.fail", err.Error())
			})
			return
		}

		store := loadProfiles()
		// 同一秒内连点两次时追加序号，避免覆盖同名快照。
		name := base
		for i := 2; ; i++ {
			if _, exists := findProfile(store, name); !exists {
				break
			}
			name = fmt.Sprintf("%s_%d", base, i)
		}

		p := profile{
			Name:        name,
			File:        profileFileName(name, ""),
			Interval:    0,
			ProxyCount:  pc,
			GroupCount:  gc,
			RuleCount:   rc,
			LastUpdated: now.Unix(),
		}
		if err := saveProfileFile(p, data); err != nil {
			updateUI(func() {
				a.setStatus("snapshot.fail", err.Error())
				a.toast(snapshotToastID, "snapshot.fail", err.Error())
			})
			return
		}
		store.Profiles = append(store.Profiles, p)
		if err := saveProfiles(store); err != nil {
			deleteProfileFile(p)
			updateUI(func() {
				a.setStatus("snapshot.fail", err.Error())
				a.toast(snapshotToastID, "snapshot.fail", err.Error())
			})
			return
		}
		updateUI(func() {
			a.profiles = loadProfiles()
			a.setStatus("snapshot.saved", name)
			a.toast(snapshotToastID, "snapshot.saved", name)
			a.refresh()
		})
	}()
}
