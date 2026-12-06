package main

import (
	"image/png"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestPreviewSubActiveTag(t *testing.T) {
	old := currentLang
	currentLang = langSimplified
	defer func() { currentLang = old }()

	a := &app{
		router:       ui.NewRouter("/subscription"),
		sidebarWidth: 250,
		language:     languageOptions[0],
		profiles: profileStore{
			Active: "snakem982",
			Profiles: []profile{
				{Name: localProfile, LastUpdated: time.Now().Add(-3 * time.Hour).Unix()},
				{Name: "snakem982", URL: "https://example.com/sub", ProxyCount: 63, GroupCount: 22, RuleCount: 10124, LastUpdated: time.Now().Add(-3 * time.Hour).Unix()},
				{Name: "Ruk1ng001", URL: "https://example.com/sub2", ProxyCount: 43, GroupCount: 23, RuleCount: 72, LastUpdated: time.Now().Add(-3 * time.Hour).Unix()},
			},
		},
	}
	tt := ui.NewTester(a.view, 1100, 760)
	f, err := os.Create("dist/sub-active-tag-preview.png")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}
