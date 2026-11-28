package main

import "testing"

// 当前进程工作集内存应能正常读出，且落在合理范围（几 MB 到几 GB）。
func TestProcessMemoryMB(t *testing.T) {
	mb := processMemoryMB()
	if mb <= 0 {
		t.Fatalf("processMemoryMB() = %v, want > 0", mb)
	}
	if mb > 4096 {
		t.Errorf("processMemoryMB() = %v MB, suspiciously large", mb)
	}
}

// 主路径与回退路径各自的数值应合理：专用工作集不能大于总工作集，
// 且至少有一条路径在当前系统上可用。
func TestPrivateWorkingSetPaths(t *testing.T) {
	ex2, okEx2 := privateWorkingSetEx2()
	pdh, okPDH := privateWorkingSetPDH()
	total := workingSetMB()
	t.Logf("EX2 private WS = %.1f MB (ok=%v), PDH private WS = %.1f MB (ok=%v), total WS = %.1f MB",
		ex2, okEx2, pdh, okPDH, total)
	if !okEx2 && !okPDH {
		t.Fatal("neither EX2 nor PDH private working set is available")
	}
	for name, mb := range map[string]float64{"EX2": ex2, "PDH": pdh} {
		if mb < 0 || mb > total+1 {
			t.Errorf("%s private working set %.1f MB out of range (total %.1f MB)", name, mb, total)
		}
	}
}
