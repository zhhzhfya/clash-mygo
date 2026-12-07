package main

import (
	"log"

	"github.com/egoist/mygo"
)

// beginCheckUpdate 异步检查新版本，避免网络请求卡住 UI 线程。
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

	go func() {
		info, has, err := checkUpdate(Version)
		updateUI(func() {
			a.updateBusy = false
			if err != nil {
				a.setUpdateStatus("settings.update.failed", err.Error())
				log.Printf("check update: %v", err)
				return
			}
			if !has {
				a.setUpdateStatus("settings.update.latest")
				return
			}
			a.updateInfo = info
			a.setUpdateStatus("settings.update.found", info.Version)
		})
	}()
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
