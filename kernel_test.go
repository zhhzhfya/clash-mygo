package main

import (
	"strings"
	"testing"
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
		"7890":      "7890",
		"78a90":     "7890",
		"12-34/56":  "123456",
		"端口 8080":  "8080",
		"":          "",
		"aBc!@#":    "",
	}
	for in, want := range cases {
		if got := digitsOnly(in); got != want {
			t.Errorf("digitsOnly(%q) = %q, want %q", in, got, want)
		}
	}
}
