package main

import "syscall"

// 更新器进程隐藏窗口，和 meow 内核启动方式一致。
var syscallSysProcAttr = syscall.SysProcAttr{HideWindow: true}

// processAlive 判断 PID 对应进程是否仍在运行。
// Windows 上打开进程失败通常意味着已退出。
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, err := syscall.OpenProcess(syscall.PROCESS_QUERY_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(h)
	// 用 ExitCode 判断：STILL_ACTIVE (259) 表示还在运行。
	var code uint32
	if err := syscall.GetExitCodeProcess(h, &code); err != nil {
		return true // 打开成功但查不到退出码，保守认为还在跑
	}
	return code == 259 // STILL_ACTIVE
}
