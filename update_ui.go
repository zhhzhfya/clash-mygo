package main

import (
	"log"

	"github.com/egoist/mygo"
)

// checkUpdateFn 是实际的网络检查入口，抽成变量便于测试替换。
var checkUpdateFn = checkUpdate

// beginCheckUpdate 手动检查（点版本号或设置页按钮）：会更新状态文案并重建设置页。
func (a *app) beginCheckUpdate() {
	if a.updateBusy {
		return
	}
	a.updateBusy = true
	a.updateInfo = updateInfo{}
	// 清掉上次下载残留的进度，否则进度条会挡住「正在检查」/错误文案。
	a.updateProgress = 0
	a.updateSpeed = ""
	a.setUpdateStatus("settings.update.checking")
	a.checkUpdateAsync(false)
}

// autoCheckUpdate 启动后的静默检查：只更新 updateInfo 和版本红点，
// 不写状态栏文案、不 bumpUI，避免打断用户当前操作。
// dev 版本永远视为最旧，本地构建跳过，免得红点一直亮。
func (a *app) autoCheckUpdate() {
	if Version == "dev" || a.updateBusy {
		return
	}
	a.updateBusy = true
	a.checkUpdateAsync(true)
}

// checkUpdateAsync 执行网络检查。silent 为 true 时只更新数据与红点，
// 不触碰由 bumpUI 驱动的文案/进度视图。
func (a *app) checkUpdateAsync(silent bool) {
	go func() {
		info, has, err := checkUpdateFn(Version)
		updateUI(func() { a.applyCheckResult(info, has, err, silent) })
	}()
}

// applyCheckResult 在主线程应用检查结果。抽成同步函数，便于在无窗口的测试里
// 直接验证「静默检查只点红点、不 bumpUI」这条契约。
func (a *app) applyCheckResult(info updateInfo, has bool, err error, silent bool) {
	a.updateBusy = false
	if err != nil {
		if !silent {
			a.setUpdateStatus("settings.update.failed", err.Error())
		}
		log.Printf("check update: %v", err)
		return
	}
	if !has {
		if !silent {
			a.setUpdateStatus("settings.update.latest")
		}
		a.setUpdateDot(false)
		return
	}
	a.updateInfo = info
	a.setUpdateDot(true)
	if silent {
		// 静默结果也准备好文案字段：用户进设置页就能看到「发现新版本」，
		// 但这里不 bump——红点会自己唤醒，文案等下次重建时自然带上。
		a.updateStatusKey = "settings.update.found"
		a.updateStatusArgs = []any{info.Version}
		a.updateStatus = trf("settings.update.found", info.Version)
	} else {
		a.setUpdateStatus("settings.update.found", info.Version)
	}
}

// beginUpdate 异步下载、校验、解压并启动更新器，成功后退出主程序。
// 退出必须在 updateUI 回调里做，确保 UI 状态已同步。
func (a *app) beginUpdate() {
	if a.updateBusy || a.updateInfo.Version == "" {
		return
	}
	a.updateBusy = true
	a.updateProgress = 0
	a.updateSpeed = formatBytes(0) + "/s"
	a.setUpdateStatus("settings.update.downloading")
	info := a.updateInfo

	go func() {
		err := applyUpdate(info, func(done, total int64, speed float64) {
			progress := 0.0
			if total > 0 {
				progress = float64(done) / float64(total)
				if progress > 1 {
					progress = 1
				}
			}
			text := formatBytes(int64(speed)) + "/s"
			updateUI(func() {
				a.updateProgress = progress
				a.updateSpeed = text
				// v1 保留式视图：进度数值变了必须 bump，进度条/百分比/速度才会重绘。
				a.bumpUI()
			})
		})
		updateUI(func() {
			a.updateBusy = false
			if err != nil {
				// 失败后把进度条清掉，让错误文案能显示出来。
				a.updateProgress = 0
				a.updateSpeed = ""
				a.setUpdateStatus("settings.update.failed", err.Error())
				log.Printf("apply update: %v", err)
				return
			}
			// 更新器已在等待本进程退出。退出会触发 OnWillQuit 关闭系统代理 / meow。
			mygo.App.Quit()
		})
	}()
}
