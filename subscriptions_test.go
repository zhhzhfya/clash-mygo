package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// 控制器在线且重载成功：必须走热重载，不重启进程。
func TestApplyProfileWithReloadSuccess(t *testing.T) {
	var reloaded, restarted string
	err := applyProfileWith("profile.yaml", profileApplyDeps{
		readFile:         func(string) ([]byte, error) { return []byte("port: 7890\n"), nil },
		controllerOnline: func() bool { return true },
		reload: func(yaml string) error {
			reloaded = yaml
			return nil
		},
		restart: func(path string) error {
			restarted = path
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if reloaded != "port: 7890\n" {
		t.Errorf("reload got %q", reloaded)
	}
	if restarted != "" {
		t.Errorf("should not restart, got %q", restarted)
	}
}

// 重载失败（例如改了 secret 需要重启）：回退到进程重启。
func TestApplyProfileWithReloadFailFallback(t *testing.T) {
	var restarted string
	err := applyProfileWith("profile.yaml", profileApplyDeps{
		readFile:         func(string) ([]byte, error) { return []byte("secret: abc\n"), nil },
		controllerOnline: func() bool { return true },
		reload:           func(string) error { return errors.New("secret requires restart") },
		restart: func(path string) error {
			restarted = path
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if restarted != "profile.yaml" {
		t.Errorf("expected fallback restart, got %q", restarted)
	}
}

// 控制器离线：不尝试重载，直接回退到进程重启。
func TestApplyProfileWithControllerOffline(t *testing.T) {
	var reloadCalled bool
	var restarted string
	err := applyProfileWith("profile.yaml", profileApplyDeps{
		readFile:         func(string) ([]byte, error) { return []byte("port: 7890\n"), nil },
		controllerOnline: func() bool { return false },
		reload: func(string) error {
			reloadCalled = true
			return nil
		},
		restart: func(path string) error {
			restarted = path
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if reloadCalled {
		t.Error("should not reload when controller offline")
	}
	if restarted != "profile.yaml" {
		t.Errorf("expected restart, got %q", restarted)
	}
}

// 读档案失败：直接返回错误，不重载也不重启。
func TestApplyProfileWithReadFail(t *testing.T) {
	var called bool
	err := applyProfileWith("missing.yaml", profileApplyDeps{
		readFile:         func(string) ([]byte, error) { return nil, errors.New("not found") },
		controllerOnline: func() bool { return true },
		reload:           func(string) error { called = true; return nil },
		restart:          func(string) error { called = true; return nil },
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if called {
		t.Error("should not reload/restart on read failure")
	}
}

// 集成：applyProfile 用真实 client 把档案内容 PUT 到控制器的 /configs?force=true。
func TestApplyProfileSendsReloadRequest(t *testing.T) {
	const yaml = "port: 7890\nmode: Rule\n"
	var gotPath, gotPayload string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/configs" {
			// controllerOnline 探测：返回一份最小配置。
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{}`)
			return
		}
		gotPath = r.URL.RequestURI()
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Payload string `json:"payload"`
		}
		_ = json.Unmarshal(body, &req)
		decoded, _ := base64.StdEncoding.DecodeString(req.Payload)
		gotPayload = string(decoded)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	path := filepath.Join(t.TempDir(), "profile.yaml")
	if err := os.WriteFile(path, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}

	a := &app{
		client: newMeowClient(srv.URL, ""),
		proc:   &meowProcess{},
	}
	// 控制器在线（httptest 服务器可达），重载应成功，不会走到 restart。
	if err := a.applyProfile(path); err != nil {
		t.Fatal(err)
	}
	if gotPath != "/configs?force=true" {
		t.Errorf("request uri = %q", gotPath)
	}
	if gotPayload != yaml {
		t.Errorf("payload = %q, want %q", gotPayload, yaml)
	}
}
