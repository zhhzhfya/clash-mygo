package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
)

// processMemoryCounters 是最基础的 PSAPI 结构，作为最后兜底（总工作集）。
type processMemoryCounters struct {
	cb                         uint32
	pageFaultCount             uint32
	peakWorkingSetSize         uintptr
	workingSetSize             uintptr
	quotaPeakPagedPoolUsage    uintptr
	quotaPagedPoolUsage        uintptr
	quotaPeakNonPagedPoolUsage uintptr
	quotaNonPagedPoolUsage     uintptr
	pagefileUsage              uintptr
	peakPagefileUsage          uintptr
}

// processMemoryCountersEx2 是 Win10 22H2 (2023-09 CU) 起支持的扩展结构。
// 其中 PrivateWorkingSetSize 就是任务管理器“内存”列显示的专用工作集。
// 字段顺序必须与 psapi.h 完全一致，cb 传 sizeof 让 GetProcessMemoryInfo 填充。
type processMemoryCountersEx2 struct {
	cb                         uint32
	pageFaultCount             uint32
	peakWorkingSetSize         uintptr
	workingSetSize             uintptr
	quotaPeakPagedPoolUsage    uintptr
	quotaPagedPoolUsage        uintptr
	quotaPeakNonPagedPoolUsage uintptr
	quotaNonPagedPoolUsage     uintptr
	pagefileUsage              uintptr
	peakPagefileUsage          uintptr
	privateUsage               uintptr
	privateWorkingSetSize      uintptr
	sharedCommitUsage          uint64
}

var (
	procGetProcessMemoryInfo = windows.NewLazySystemDLL("psapi.dll").NewProc("GetProcessMemoryInfo")

	pdhDLL                   = windows.NewLazySystemDLL("pdh.dll")
	procPdhOpenQuery         = pdhDLL.NewProc("PdhOpenQueryW")
	procPdhAddEnglishCounter = pdhDLL.NewProc("PdhAddEnglishCounterW")
	procPdhCollectQueryData  = pdhDLL.NewProc("PdhCollectQueryData")
	procPdhGetFormattedValue = pdhDLL.NewProc("PdhGetFormattedCounterValue")
	procPdhCloseQuery        = pdhDLL.NewProc("PdhCloseQuery")
)

// pdhFmtDouble 让 PdhGetFormattedCounterValue 把计数器值填成 double。
const pdhFmtDouble = 0x00000200

// pdhFmtCounterValue 对应 PDH_FMT_COUNTERVALUE 的 double 分支。
// status 后跟 4 字节对齐填充，再是 8 字节 double。
type pdhFmtCounterValue struct {
	status uint32
	_      uint32
	value  float64
}

// privateWorkingSetEx2 用 EX2 结构一次拿到专用工作集（MB）。
// 老系统上 GetProcessMemoryInfo 不认识这个 cb，会失败或把该字段留零，返回 ok=false。
func privateWorkingSetEx2() (mb float64, ok bool) {
	h, err := windows.GetCurrentProcess()
	if err != nil {
		return 0, false
	}
	var pmc processMemoryCountersEx2
	pmc.cb = uint32(unsafe.Sizeof(pmc))
	r, _, _ := procGetProcessMemoryInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&pmc)), uintptr(pmc.cb))
	if r == 0 || pmc.privateWorkingSetSize == 0 {
		return 0, false
	}
	return float64(pmc.privateWorkingSetSize) / (1024 * 1024), true
}

// privateWorkingSetPDH 回退到性能计数器 \Process(<实例>)\Working Set - Private。
// 用 PdhAddEnglishCounterW 传英文计数器名，避免中文系统上的本地化名称问题；
// 再用 \Process(<实例>)\ID Process 对比当前 PID，精确定位本进程实例。
func privateWorkingSetPDH() (mb float64, ok bool) {
	if err := procPdhOpenQuery.Find(); err != nil {
		return 0, false
	}
	var query uintptr
	r, _, _ := procPdhOpenQuery.Call(0, 0, uintptr(unsafe.Pointer(&query)))
	if r != 0 {
		return 0, false
	}
	defer procPdhCloseQuery.Call(query)

	exe, err := os.Executable()
	if err != nil {
		return 0, false
	}
	name := strings.TrimSuffix(filepath.Base(exe), filepath.Ext(exe))
	pid := float64(windows.GetCurrentProcessId())

	// 同名进程多实例时，PDH 实例名依次为 name, name#1, name#2 …
	for i := 0; i < 32; i++ {
		inst := name
		if i > 0 {
			inst = fmt.Sprintf("%s#%d", name, i)
		}
		idPath, err1 := windows.UTF16PtrFromString(`\Process(` + inst + `)\ID Process`)
		wsPath, err2 := windows.UTF16PtrFromString(`\Process(` + inst + `)\Working Set - Private`)
		if err1 != nil || err2 != nil {
			return 0, false
		}

		var hID, hWS uintptr
		r1, _, _ := procPdhAddEnglishCounter.Call(query, uintptr(unsafe.Pointer(idPath)), 0, uintptr(unsafe.Pointer(&hID)))
		r2, _, _ := procPdhAddEnglishCounter.Call(query, uintptr(unsafe.Pointer(wsPath)), 0, uintptr(unsafe.Pointer(&hWS)))
		if r1 != 0 || r2 != 0 {
			continue
		}

		// 首次采集预热，瞬时计数器短暂间隔后复采一次更稳。
		procPdhCollectQueryData.Call(query)
		time.Sleep(10 * time.Millisecond)
		procPdhCollectQueryData.Call(query)

		var cvID, cvWS pdhFmtCounterValue
		r, _, _ = procPdhGetFormattedValue.Call(hID, pdhFmtDouble, 0, uintptr(unsafe.Pointer(&cvID)))
		if r != 0 || cvID.status > 1 || cvID.value != pid {
			continue
		}
		r, _, _ = procPdhGetFormattedValue.Call(hWS, pdhFmtDouble, 0, uintptr(unsafe.Pointer(&cvWS)))
		if r == 0 && cvWS.status <= 1 && cvWS.value > 0 {
			return cvWS.value / (1024 * 1024), true
		}
		return 0, false
	}
	return 0, false
}

// workingSetMB 是最后兜底：读总工作集（含共享页），比专用工作集略大。
func workingSetMB() float64 {
	h, err := windows.GetCurrentProcess()
	if err != nil {
		return 0
	}
	var pmc processMemoryCounters
	pmc.cb = uint32(unsafe.Sizeof(pmc))
	r, _, _ := procGetProcessMemoryInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&pmc)), uintptr(pmc.cb))
	if r == 0 {
		return 0
	}
	return float64(pmc.workingSetSize) / (1024 * 1024)
}

// processMemoryMB 返回当前进程的专用工作集（MB），口径与任务管理器“内存”列一致。
// 优先 EX2 结构；老系统回退 PDH 性能计数器；都不支持才退回总工作集。
func processMemoryMB() float64 {
	if mb, ok := privateWorkingSetEx2(); ok {
		return mb
	}
	if mb, ok := privateWorkingSetPDH(); ok {
		return mb
	}
	return workingSetMB()
}

// startMemoryTicker 每 2 秒更新一次底部状态栏的内存显示。
// 只有格式化后的文本变化才请求重绘，避免规则页等大页面无谓刷新。
func (a *app) startMemoryTicker() {
	// 立即取一次初值，避免状态栏开头 2 秒空白。
	a.memText = fmt.Sprintf("%.1f MB", processMemoryMB())
	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			text := fmt.Sprintf("%.1f MB", processMemoryMB())
			mygo.RunOnMain(func() {
				if a.memText == text {
					return
				}
				a.memText = text
				for _, w := range mygo.Windows() {
					w.Invalidate()
				}
			})
		}
	}()
}
