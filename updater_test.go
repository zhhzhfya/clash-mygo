package main

import (
	"archive/zip"
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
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

func TestInfoFromAtom(t *testing.T) {
	// 真实 releases.atom 的精简结构：只保留 entry/title，其余字段不影响解析。
	const atomXML = `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <title>Release notes from clash-mygo</title>
  <entry>
    <id>tag:github.com,2008:Repository/1/v0.0.32</id>
    <title>v0.0.32</title>
    <link rel="alternate" type="text/html" href="https://github.com/zhhzhfya/clash-mygo/releases/tag/v0.0.32"/>
    <updated>2026-12-13T06:41:53Z</updated>
  </entry>
  <entry><title>v0.0.31</title></entry>
</feed>`

	info, has, err := infoFromAtom([]byte(atomXML), "v0.0.31")
	if err != nil {
		t.Fatal(err)
	}
	if !has {
		t.Fatal("expected newer release from atom feed")
	}
	if info.Version != "v0.0.32" {
		t.Errorf("version = %q, want v0.0.32", info.Version)
	}
	wantZip := "clash-mygo_0.0.32_" + runtime.GOOS + "_" + runtime.GOARCH + ".zip"
	if info.ZipName != wantZip {
		t.Errorf("zip name = %q, want %q", info.ZipName, wantZip)
	}
	wantBase := "https://github.com/zhhzhfya/clash-mygo/releases/download/v0.0.32/"
	if info.ZipURL != wantBase+wantZip {
		t.Errorf("zip url = %q, want %q", info.ZipURL, wantBase+wantZip)
	}
	if info.SumURL != wantBase+"checksums.txt" {
		t.Errorf("sum url = %q, want %q", info.SumURL, wantBase+"checksums.txt")
	}

	// 当前版本已是最新：不应报更新。
	if _, has, err := infoFromAtom([]byte(atomXML), "v0.0.32"); err != nil || has {
		t.Errorf("same version: has=%v err=%v, want false/nil", has, err)
	}
	// feed 里没有 release entry：应报错而不是返回空链接。
	if _, _, err := infoFromAtom([]byte(`<feed xmlns="http://www.w3.org/2005/Atom"></feed>`), "v0.0.1"); err == nil {
		t.Error("empty atom feed should error")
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

func TestDownloadAssetProgress(t *testing.T) {
	payload := bytes.Repeat([]byte("a"), 300<<10) // 300KB，确保触发至少一次 100ms 节流
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	var lastDone, lastTotal int64
	var lastSpeed float64
	calls := 0
	data, err := downloadAsset(srv.Client(), srv.URL, func(done, total int64, speed float64) {
		calls++
		lastDone, lastTotal, lastSpeed = done, total, speed
	})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, payload) {
		t.Errorf("下载内容不一致: 得到 %d 字节，期望 %d", len(data), len(payload))
	}
	if calls == 0 {
		t.Fatal("下载没有触发进度回调")
	}
	if lastDone != int64(len(payload)) || lastTotal != int64(len(payload)) {
		t.Errorf("最后一次进度 done=%d total=%d, want %d/%d", lastDone, lastTotal, len(payload), len(payload))
	}
	if lastSpeed <= 0 {
		t.Errorf("速度应大于 0，得到 %g", lastSpeed)
	}
}

func TestSpeedOf(t *testing.T) {
	if got := speedOf(1024, 0); got != 0 {
		t.Errorf("零耗时速度 = %g, want 0", got)
	}
	if got := speedOf(2048, 2*time.Second); got != 1024 {
		t.Errorf("速度 = %g, want 1024", got)
	}
}

// 回归：MyGo v1 保留式视图下，更新状态文案与下载进度必须 bump 才能重绘。
// 旧实现只改字段，界面上看不到“正在检查/发现新版本”，进度条也不动，
// 但后台 applyUpdate 照常执行，于是出现“没提示没进度，却升级成功了”。
func TestUpdateStateAndProgressRefresh(t *testing.T) {
	old := currentLang
	currentLang = langSimplified
	defer func() { currentLang = old }()

	a := &app{
		router:       ui.NewRouter("/settings"),
		sidebarWidth: 250,
		language:     languageOptions[0],
	}
	tt := ui.NewTester(a.view, 1100, 760)

	// 状态文案：setUpdateStatus 内部触发 bumpUI。
	a.setUpdateStatus("settings.update.checking")
	tt.Frame()
	if !tt.HasText("正在检查更新...") {
		t.Fatalf("checking status not shown, texts %q", tt.Texts())
	}

	// 下载进度：进度回调写入后 bumpUI，百分比与速度应出现。
	a.updateProgress = 0.42
	a.updateSpeed = "1.2 MB/s"
	a.bumpUI()
	tt.Frame()
	if !tt.HasText("42%") {
		t.Errorf("progress percent not shown, texts %q", tt.Texts())
	}
	if !tt.HasText("1.2 MB/s") {
		t.Errorf("speed not shown, texts %q", tt.Texts())
	}
}
