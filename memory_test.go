package main

import "testing"

// 当前进程内存应能正常读出，且落在合理范围（几 MB 到几 GB）。
func TestProcessMemoryMB(t *testing.T) {
	mb := processMemoryMB()
	if mb <= 0 {
		t.Fatalf("processMemoryMB() = %v, want > 0", mb)
	}
	if mb > 4096 {
		t.Errorf("processMemoryMB() = %v MB, suspiciously large", mb)
	}
}
