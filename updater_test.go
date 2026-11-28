package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestParseVersion(t *testing.T) {
	cases := []struct {
		in   string
		want string // 用字符串表示期望的 []int，方便断言
	}{
		{"v0.0.5", "0.0.5"},
		{"0.0.5", "0.0.5"},
		{"v1.2.10", "1.2.10"},
		{"v0.0.5-beta.1", "0.0.5.1"},
		{"", "<nil>"},
		{"dev", "<nil>"},
	}
	for _, c := range cases {
		got := parseVersion(c.in)
		gotStr := "<nil>"
		if got != nil {
			parts := make([]string, len(got))
			for i, n := range got {
				parts[i] = strconv.Itoa(n)
			}
			gotStr = strings.Join(parts, ".")
		}
		if gotStr != c.want {
			t.Errorf("parseVersion(%q) = %s, want %s", c.in, gotStr, c.want)
		}
	}
}

func TestCompareVersion(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v0.0.5", "v0.0.4", 1},
		{"v0.0.4", "v0.0.5", -1},
		{"v0.0.5", "v0.0.5", 0},
		{"0.0.5", "v0.0.5", 0},
		{"v0.0.10", "v0.0.9", 1}, // 数字段比较，不是字符串
		{"v1.0.0", "v0.9.9", 1},
		{"v0.0.5", "dev", 1},
		{"dev", "v0.0.1", -1},
		{"dev", "dev", -1}, // dev 永远保守视为最旧
	}
	for _, c := range cases {
		if got := compareVersion(c.a, c.b); got != c.want {
			t.Errorf("compareVersion(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestChecksumFor(t *testing.T) {
	data := []byte("abc123  clash-mygo_0.0.3_windows_amd64.zip\ndef456  checksums.txt\n")
	got, err := checksumFor(data, "clash-mygo_0.0.3_windows_amd64.zip")
	if err != nil {
		t.Fatal(err)
	}
	if got != "abc123" {
		t.Fatalf("checksum = %q", got)
	}
	if _, err := checksumFor(data, "missing.zip"); err == nil {
		t.Fatal("missing file should error")
	}
}

func TestVerifySHA256(t *testing.T) {
	// "hello" 的 sha256
	const want = "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"
	if err := verifySHA256([]byte("hello"), want); err != nil {
		t.Fatal(err)
	}
	if err := verifySHA256([]byte("world"), want); err == nil {
		t.Fatal("mismatched hash should error")
	}
	if err := verifySHA256([]byte("hello"), strings.ToUpper(want)); err != nil {
		t.Fatalf("uppercase hash should be accepted: %v", err)
	}
}

func TestSafeRelPath(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{"clash-mygo.exe", true},
		{"runtime/meow/meow.exe", true},
		{"runtime\\meow\\wintun.dll", true},
		{"../evil.exe", false},
		{"runtime/../../evil.exe", false},
		{"/absolute/path", false},
		{"\\absolute", false},
		{"", false},
	}
	for _, c := range cases {
		if got := safeRelPath(c.path); got != c.want {
			t.Errorf("safeRelPath(%q) = %v, want %v", c.path, got, c.want)
		}
	}
}

func TestExtractZipSkipsUnsafePaths(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range map[string]string{
		"clash-mygo.exe":           "safe exe",
		"runtime/meow/config.yaml": "safe config",
		"../evil.exe":              "evil",
	} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(content))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	dest := t.TempDir()
	n, err := extractZip(buf.Bytes(), dest)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("extracted %d files, want 2", n)
	}
	if _, err := os.Stat(filepath.Join(dest, "clash-mygo.exe")); err != nil {
		t.Fatal("safe file missing")
	}
	if _, err := os.Stat(filepath.Join(dest, "runtime", "meow", "config.yaml")); err != nil {
		t.Fatal("nested safe file missing")
	}
	// zip slip 文件必须没有逃到 dest 外面。
	if _, err := os.Stat(filepath.Join(filepath.Dir(dest), "evil.exe")); !os.IsNotExist(err) {
		t.Fatal("unsafe path escaped extraction dir")
	}
}
