package main

import (
	"reflect"
	"testing"

	"github.com/egoist/mygo"
)

// 托盘菜单结构：设置下面、两个开关下面、订阅配置下面各有一条分隔线；
// 订阅子菜单列出本地配置与全部订阅，并勾选当前档案。
func TestBuildTrayMenu(t *testing.T) {
	old := currentLang
	currentLang = langSimplified
	defer func() { currentLang = old }()

	a := &app{
		systemProxy: true,
		tunEnabled:  false,
		profiles: profileStore{
			Active:   "sub-A",
			Profiles: []profile{{Name: "sub-A"}, {Name: "sub-B"}},
		},
	}
	m := a.buildTrayMenu()
	items := m.Items()
	if len(items) != 9 {
		t.Fatalf("menu items = %d, want 9: %+v", len(items), items)
	}

	var separators []int
	for i, it := range items {
		if it.Type == mygo.MenuItemSeparator {
			separators = append(separators, i)
		}
	}
	if want := []int{2, 5, 7}; !reflect.DeepEqual(separators, want) {
		t.Errorf("separator positions = %v, want %v", separators, want)
	}

	sp := m.ItemByID("tray.systemProxy")
	if sp == nil || sp.Type != mygo.MenuItemCheckbox || !sp.Checked {
		t.Errorf("system proxy item = %+v, want checked checkbox", sp)
	}
	tun := m.ItemByID("tray.tun")
	if tun == nil || tun.Type != mygo.MenuItemCheckbox || tun.Checked {
		t.Errorf("TUN item = %+v, want unchecked checkbox", tun)
	}

	subs := m.ItemByID("tray.subscriptions")
	if subs == nil || subs.Type != mygo.MenuItemSubmenu {
		t.Fatalf("subscriptions item = %+v, want submenu", subs)
	}
	if len(subs.Submenu) != 3 {
		t.Fatalf("submenu items = %d, want 3", len(subs.Submenu))
	}
	if got := subs.Submenu[0]; got.ID != "tray.profile."+localProfile || got.Label != "本地配置" || got.Checked {
		t.Errorf("local profile = %+v, want unchecked", got)
	}
	if got := subs.Submenu[1]; got.ID != "tray.profile.sub-A" || got.Label != "sub-A" || !got.Checked {
		t.Errorf("sub-A = %+v, want checked", got)
	}
	if got := subs.Submenu[2]; got.ID != "tray.profile.sub-B" || got.Checked {
		t.Errorf("sub-B = %+v, want unchecked", got)
	}
	for _, it := range subs.Submenu {
		if it.Type != mygo.MenuItemRadio {
			t.Errorf("profile %q type = %v, want radio", it.Label, it.Type)
		}
	}
}
