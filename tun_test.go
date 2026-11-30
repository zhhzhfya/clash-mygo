package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestTunAutoRouteMode(t *testing.T) {
	cases := []struct {
		in   any
		want string
	}{
		{true, "global"},
		{false, "off"},
		{"global", "global"},
		{"fake-ip", "fake-ip"},
		{"false", "off"},
		{nil, "off"},
	}
	for _, tc := range cases {
		if got := tunAutoRouteMode(tc.in); got != tc.want {
			t.Errorf("tunAutoRouteMode(%v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestParseDNSHijack(t *testing.T) {
	got := parseDNSHijack("any:53, 1.1.1.1:53;8.8.8.8:53")
	want := []string{"any:53", "1.1.1.1:53", "8.8.8.8:53"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseDNSHijack = %q, want %q", got, want)
	}
	if got := parseDNSHijack("  "); len(got) != 0 {
		t.Fatalf("empty input should disable hijack, got %q", got)
	}
}

func TestApplyTUNPatchLocal(t *testing.T) {
	cfg := meowConfig{}
	applyTUNPatchLocal(&cfg, map[string]any{
		"enable":             true,
		"device":             "Mihomo",
		"mtu":                1400,
		"auto-route":         true,
		"outbound-interface": "Wi-Fi",
		"dns-hijack":         []string{"any:53"},
	})
	if !cfg.TUNEnable || !cfg.TUN.Enable {
		t.Fatal("enable not applied")
	}
	if cfg.TUN.Device != "Mihomo" || cfg.TUN.MTU != 1400 {
		t.Errorf("device/mtu = %q/%d", cfg.TUN.Device, cfg.TUN.MTU)
	}
	if cfg.TUN.OutboundInterface != "Wi-Fi" {
		t.Errorf("outbound-interface = %q", cfg.TUN.OutboundInterface)
	}
	if len(cfg.TUN.DNSHijack) != 1 || cfg.TUN.DNSHijack[0] != "any:53" {
		t.Errorf("dns-hijack = %q", cfg.TUN.DNSHijack)
	}
}

// PATCH /configs 必须把字段包在 tun 对象里；直接传 tun-enable 不生效。
func TestUpdateTUNRequestShape(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/configs" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	c := newMeowClient(srv.URL, "")
	if err := c.updateTUN(map[string]any{"enable": true, "mtu": 1500}); err != nil {
		t.Fatal(err)
	}
	tun, ok := body["tun"].(map[string]any)
	if !ok {
		t.Fatalf("body = %v, want a tun object", body)
	}
	if tun["enable"] != true || tun["mtu"] != float64(1500) {
		t.Fatalf("tun = %v", tun)
	}
	if _, ok := body["tun-enable"]; ok {
		t.Error("tun-enable must not be sent as a writable field")
	}
}

// 无管理员权限时 meow-rs 会返回 ERROR_ACCESS_DENIED，界面应给出可操作的提示。
func TestTunNeedsAdmin(t *testing.T) {
	cases := []struct {
		err  error
		want bool
	}{
		{nil, false},
		{errors.New("PATCH /configs: {\"message\":\"TUN failed to start: failed to set up TUN device after 5 attempts: 拒绝访问。 (os error 5)\"}"), true},
		{errors.New("patch configs: access denied"), true},
		{errors.New("PATCH /configs: {\"message\":\"address conflict\"}"), false},
	}
	for _, tc := range cases {
		if got := tunNeedsAdmin(tc.err); got != tc.want {
			t.Errorf("tunNeedsAdmin(%v) = %v, want %v", tc.err, got, tc.want)
		}
	}
}
