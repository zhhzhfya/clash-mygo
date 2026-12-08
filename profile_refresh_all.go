package main

import "strings"

// refreshAllDeps 是 refreshAllProfiles 的外部依赖，测试时替换成桩。
type refreshAllDeps struct {
	download func(name, subURL string, interval int) (profile, []byte, error)
	saveFile func(p profile, data []byte) error
}

// refreshAllProfiles 顺序刷新所有远程档案（URL 非空），把结果写回 store。
// 串行是关键：每个档案下载后立刻落盘并更新 store，避免像单个刷新那样
// 每个都开 goroutine 同时读写 profiles.json 造成覆盖/竞态。
// 返回 (成功数, 失败数, 当前使用的档案是否被刷新)。
func refreshAllProfiles(store *profileStore, deps refreshAllDeps) (int, int, bool) {
	succeeded, failed := 0, 0
	activeRefreshed := false
	for i := range store.Profiles {
		p := store.Profiles[i]
		if strings.TrimSpace(p.URL) == "" {
			continue // 本地配置/导入/快照档案没有订阅地址，跳过
		}
		updated, data, err := deps.download(p.Name, p.URL, p.Interval)
		if err != nil {
			failed++
			continue
		}
		updated.File = p.File // 沿用原档案文件名，避免旧文件残留
		if err := deps.saveFile(updated, data); err != nil {
			failed++
			continue
		}
		store.Profiles[i] = updated
		succeeded++
		if store.Active == p.Name {
			activeRefreshed = true
		}
	}
	return succeeded, failed, activeRefreshed
}

// refreshAllSubscriptions 遍历并刷新所有远程订阅。
func (a *app) refreshAllSubscriptions() {
	store := loadProfiles()
	hasRemote := false
	for _, p := range store.Profiles {
		if strings.TrimSpace(p.URL) != "" {
			hasRemote = true
			break
		}
	}
	if !hasRemote {
		a.setStatus("sub.noRemote")
		return
	}
	a.setStatus("sub.refreshingAll")
	go func() {
		succeeded, failed, activeRefreshed := refreshAllProfiles(&store, refreshAllDeps{
			download: downloadProfile,
			saveFile: saveProfileFile,
		})
		if err := saveProfiles(store); err != nil {
			updateUI(func() { a.setStatus("sub.saveFail") })
			return
		}
		updateUI(func() {
			a.profiles = loadProfiles()
			a.setStatus("sub.refreshedAll", succeeded, failed)
			if activeRefreshed {
				// 当前使用的档案内容更新了，热重载让新配置生效。
				// 放 goroutine 里避免 applyProfile 的 HTTP 请求卡住 UI 线程。
				configPath, err := configPathFor(a.profiles, store.Active)
				if err == nil {
					go func() {
						if rerr := a.applyProfile(configPath); rerr != nil {
							updateUI(func() { a.setStatus("sub.switchFail", rerr.Error()) })
						}
					}()
				}
			} else {
				a.refresh()
			}
		})
	}()
}
