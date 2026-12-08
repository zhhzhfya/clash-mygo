package main

import (
	"net/http"
	"net/url"
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

const (
	// SHChangeNotify 事件与标志，见 shell32 文档。
	shcneAssocChanged = 0x08000000
	shcneUpdateItem   = 0x00000002
	shcnfIDList       = 0x00000000
	shcnfPathW        = 0x00000005
)

var (
	shell32DLL         = syscall.NewLazyDLL("shell32.dll")
	procSHChangeNotify = shell32DLL.NewProc("SHChangeNotify")
)

// notifyShellIconRefresh 通知 Explorer exe 已更新，强制刷新图标缓存。
// 只替换磁盘上的 exe 不够：桌面快捷方式按路径缓存图标，
// 不广播变更的话会一直显示旧版本图标，直到用户手动重启 Explorer。
func notifyShellIconRefresh(exe string) {
	if p, err := syscall.UTF16PtrFromString(exe); err == nil {
		// 精确更新 exe 这一项。
		procSHChangeNotify.Call(shcneUpdateItem, shcnfPathW, uintptr(unsafe.Pointer(p)), 0)
	}
	// 广播关联变更，顺带清掉桌面/开始菜单快捷方式的图标缓存。
	procSHChangeNotify.Call(shcneAssocChanged, shcnfIDList, 0, 0)
}

// 更新器进程隐藏窗口，和 meow 内核启动方式一致。
var syscallSysProcAttr = syscall.SysProcAttr{HideWindow: true}

// hideConsoleWindow 隐藏子进程控制台窗口（Windows 专用）。
func hideConsoleWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}

// systemProxyURL 读取 Windows 系统代理（Clash 等客户端设置的 "系统代理" 开关）。
// Go 的 http.ProxyFromEnvironment 只读 HTTPS_PROXY 环境变量，不读注册表，
// 所以桌面 GUI 程序（从开始菜单启动、没有那个环境变量）会直连 github 而超时。
// 这里显式读出来作为兜底，让自更新能走用户已经开好的系统代理。
func systemProxyURL() *url.URL {
	k, err := registry.OpenKey(registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Internet Settings`, registry.QUERY_VALUE)
	if err != nil {
		return nil
	}
	defer k.Close()

	enabled, _, err := k.GetIntegerValue("ProxyEnable")
	if err != nil || enabled == 0 {
		return nil
	}
	server, _, err := k.GetStringValue("ProxyServer")
	if err != nil || server == "" {
		return nil
	}
	// ProxyServer 可能是 "127.0.0.1:7890"，补上 http scheme 供 url.Parse 使用。
	if !stringsContainsScheme(server) {
		server = "http://" + server
	}
	u, err := url.Parse(server)
	if err != nil {
		return nil
	}
	return u
}

// stringsContainsScheme 判断代理地址是否已带 scheme。
func stringsContainsScheme(s string) bool {
	return len(s) >= 7 && (s[:7] == "http://" || (len(s) >= 8 && s[:8] == "https://"))
}

// updateProxyFunc 返回更新器用的代理选择函数：环境变量优先，其次系统代理，最后直连。
func updateProxyFunc(req *http.Request) (*url.URL, error) {
	if u, err := http.ProxyFromEnvironment(req); err != nil || u != nil {
		return u, err
	}
	return systemProxyURL(), nil
}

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
