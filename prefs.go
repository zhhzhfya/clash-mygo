package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
)

// prefs 是需要跨启动保存的用户偏好。
type prefs struct {
	Language  string `json:"language"`
	AutoStart bool   `json:"autoStart"`
	Theme     string `json:"theme"` // light / dark / system
}

func prefsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "MeowGo", "prefs.json")
}

// loadPrefs 读取偏好；文件不存在或损坏时返回零值。
func loadPrefs() prefs {
	path := prefsPath()
	if path == "" {
		return prefs{}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return prefs{}
	}
	var p prefs
	if err := json.Unmarshal(b, &p); err != nil {
		log.Printf("prefs: decode: %v", err)
		return prefs{}
	}
	return p
}

// savePrefs 把语言、开机自启与主题偏好写入本地配置。
func savePrefs(language string, autoStart bool, theme string) {
	path := prefsPath()
	if path == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		log.Printf("prefs: mkdir: %v", err)
		return
	}
	b, err := json.Marshal(prefs{Language: language, AutoStart: autoStart, Theme: theme})
	if err != nil {
		log.Printf("prefs: encode: %v", err)
		return
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		log.Printf("prefs: write: %v", err)
	}
}
