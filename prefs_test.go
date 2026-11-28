package main

import "testing"

func TestPrefsThemeRoundTrip(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	savePrefs("简体中文", true, "dark")
	p := loadPrefs()
	if p.Language != "简体中文" || !p.AutoStart || p.Theme != "dark" {
		t.Fatalf("prefs round trip = %+v", p)
	}
}
