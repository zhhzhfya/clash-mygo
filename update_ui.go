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
	a.updateStatus = tr("settings.update.checking")

	go func() {
		info, has, err := checkUpdate(Version)
		updateUI(func() {
			a.updateBusy = false
			if err != nil {
				a.updateStatus = trf("settings.update.failed", err.Error())
				log.Printf("check update: %v", err)
				return
			}
			if !has {
				a.updateStatus = tr("settings.update.latest")
				return
			}
			a.updateInfo = info
			a.updateStatus = trf("settings.update.found", info.Version)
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
	a.updateStatus = tr("settings.update.downloading")
	info := a.updateInfo

	go func() {
		err := applyUpdate(info)
		updateUI(func() {
			a.updateBusy = false
			if err != nil {
				a.updateStatus = trf("settings.update.failed", err.Error())
				log.Printf("apply update: %v", err)
				return
			}
			// 更新器已在等待本进程退出。退出会触发 OnWillQuit 关闭系统代理 / meow。
			mygo.App.Quit()
		})
	}()
}
