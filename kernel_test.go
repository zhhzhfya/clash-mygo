package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestApplyKernelPatchLocal(t *testing.T) {
	cfg := meowConfig{MixedPort: 1, SocksPort: 2, Port: 3, AllowLAN: false, LogLevel: "info"}
	applyKernelPatchLocal(&cfg, map[string]any{
		"mixed-port": 7890, "port": 7892, "allow-lan": true,
		"log-level": "debug", "skip-auth-prefixes": []string{"10.0.0.0/8"},
	})
	if cfg.MixedPort != 7890 || cfg.Port != 7892 || !cfg.AllowLAN || cfg.LogLevel != "debug" {
		t.Errorf("patch not applied: %+v", cfg)
	}
	if len(cfg.SkipAuthPrefixes) != 1 || cfg.SkipAuthPrefixes[0] != "10.0.0.0/8" {
		t.Errorf("skip-auth not applied: %+v", cfg.SkipAuthPrefixes)
	}
	if cfg.SocksPort != 2 {
		t.Errorf("unpatched field changed: %d", cfg.SocksPort)
	}
}

func TestRandomSecret(t *testing.T) {
	s := randomSecret()
	if len(s) != 16 {
		t.Fatalf("secret length = %d, want 16", len(s))
	}
	for _, r := range s {
		if !strings.ContainsRune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789", r) {
			t.Errorf("secret contains invalid char %q", r)
		}
	}
	if randomSecret() == s {
		t.Error("two generated secrets are equal")
	}
}

func TestApplyKernelPatchSecret(t *testing.T) {
	cfg := meowConfig{Secret: "old"}
	applyKernelPatchLocal(&cfg, map[string]any{"secret": "new-token"})
	if cfg.Secret != "new-token" {
		t.Errorf("secret not applied: %q", cfg.Secret)
	}
}

func TestDigitsOnly(t *testing.T) {
	cases := map[string]string{
		"7890":     "7890",
		"78a90":    "7890",
		"12-34/56": "123456",
		"端口 8080":  "8080",
		"":         "",
		"aBc!@#":   "",
	}
	for in, want := range cases {
		if got := digitsOnly(in); got != want {
			t.Errorf("digitsOnly(%q) = %q, want %q", in, got, want)
		}
	}
}

// 端口输入框按 ↑/↓ 增减，并钳制在 0-65535。
func TestStepPortText(t *testing.T) {
	cases := []struct {
		in    string
		delta int
		want  string
	}{
		{"7890", 1, "7891"},
		{"7890", -1, "7889"},
		{"0", -1, "0"}, // 下界钳制
		{"1", -1, "0"},
		{"65535", 1, "65535"}, // 上界钳制
		{"65534", 1, "65535"},
		{"", 1, "1"},     // 空串从 0 起算
		{"12a", -1, "0"}, // 非法内容按 0 起算
	}
	for _, tc := range cases {
		if got := stepPortText(tc.in, tc.delta); got != tc.want {
			t.Errorf("stepPortText(%q, %d) = %q, want %q", tc.in, tc.delta, got, tc.want)
		}
	}
}

// 内核页端口输入框聚焦后按 ↑/↓ 应增减数字（三个框共用同一函数，测一个即可）。
func TestKernelPortArrowKeys(t *testing.T) {
	old := currentLang
	currentLang = langSimplified
	defer func() { currentLang = old }()

	a := &app{
		router:       ui.NewRouter("/kernel"),
		sidebarWidth: 250,
		language:     languageOptions[0],
		cfg:          meowConfig{MixedPort: 7890, SocksPort: 7891, Port: 7892},
	}
	tt := ui.NewTester(a.view, 1100, 760)
	if a.kernelMixedPort != "7890" {
		t.Fatalf("mixed port draft = %q, want 7890", a.kernelMixedPort)
	}
	// 内核页第一个文本输入框就是混合端口；用无障碍树取坐标并点击聚焦。
	info, ok := tt.AccessByRole(ui.RoleTextField, "")
	if !ok {
		t.Fatalf("mixed port input not found, texts %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2})
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	if a.kernelMixedPort != "7891" {
		t.Errorf("after Up: mixed port = %q, want 7891", a.kernelMixedPort)
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if a.kernelMixedPort != "7890" {
		t.Errorf("after Down: mixed port = %q, want 7890", a.kernelMixedPort)
	}
	if !a.kernelDirty {
		t.Error("arrow keys should mark kernel draft dirty")
	}
}
