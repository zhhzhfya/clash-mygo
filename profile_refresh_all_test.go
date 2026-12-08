package main

import (
	"errors"
	"fmt"
	"testing"
)

func TestRefreshAllProfiles(t *testing.T) {
	store := profileStore{
		Active: "sub-b",
		Profiles: []profile{
			{Name: "local", URL: "", File: "local.yaml"},                       // 本地，跳过
			{Name: "snapshot", URL: "", File: "snap.yaml"},                     // 快照，跳过
			{Name: "sub-a", URL: "http://a", Interval: 60, File: "a_old.yaml"}, // 远程，成功
			{Name: "sub-b", URL: "http://b", Interval: 60, File: "b_old.yaml"}, // 远程，成功且 active
			{Name: "sub-c", URL: "http://c", Interval: 60, File: "c_old.yaml"}, // 远程，失败
		},
	}
	called := []string{}
	deps := refreshAllDeps{
		download: func(name, subURL string, interval int) (profile, []byte, error) {
			called = append(called, name)
			if name == "sub-c" {
				return profile{}, nil, errors.New("download failed")
			}
			p := profile{Name: name, URL: subURL, Interval: interval, ProxyCount: 10, LastUpdated: 123}
			return p, []byte("yaml"), nil
		},
		saveFile: func(p profile, data []byte) error { return nil },
	}
	ok, fail, activeRefreshed := refreshAllProfiles(&store, deps)
	if ok != 2 || fail != 1 {
		t.Errorf("ok/fail = %d/%d, want 2/1", ok, fail)
	}
	if !activeRefreshed {
		t.Error("activeRefreshed = false, want true (sub-b was refreshed)")
	}
	// 顺序执行，且只碰远程档案。
	wantCalled := []string{"sub-a", "sub-b", "sub-c"}
	if fmt.Sprint(called) != fmt.Sprint(wantCalled) {
		t.Errorf("download order = %v, want %v", called, wantCalled)
	}
	// 成功档案被更新，且沿用原文件名；失败档案保持原样。
	if store.Profiles[2].ProxyCount != 10 || store.Profiles[2].File != "a_old.yaml" {
		t.Errorf("sub-a not updated correctly: %+v", store.Profiles[2])
	}
	if store.Profiles[4].ProxyCount != 0 {
		t.Errorf("failed sub-c should stay unchanged: %+v", store.Profiles[4])
	}
	// 本地/快照档案不受影响。
	if store.Profiles[0].ProxyCount != 0 || store.Profiles[1].ProxyCount != 0 {
		t.Error("local/snapshot profiles should not be touched")
	}
}

func TestRefreshAllProfilesSaveFailure(t *testing.T) {
	store := profileStore{
		Active:   "sub-a",
		Profiles: []profile{{Name: "sub-a", URL: "http://a", File: "a.yaml"}},
	}
	deps := refreshAllDeps{
		download: func(name, subURL string, interval int) (profile, []byte, error) {
			return profile{Name: name, URL: subURL}, []byte("yaml"), nil
		},
		saveFile: func(p profile, data []byte) error { return errors.New("disk full") },
	}
	ok, fail, activeRefreshed := refreshAllProfiles(&store, deps)
	if ok != 0 || fail != 1 || activeRefreshed {
		t.Errorf("got ok/fail/active = %d/%d/%v, want 0/1/false", ok, fail, activeRefreshed)
	}
}

func TestRefreshAllProfilesNoRemote(t *testing.T) {
	store := profileStore{
		Active:   "local",
		Profiles: []profile{{Name: "local", URL: "", File: "config.yaml"}},
	}
	deps := refreshAllDeps{
		download: func(name, subURL string, interval int) (profile, []byte, error) {
			t.Error("download should not be called when no remote profiles")
			return profile{}, nil, nil
		},
		saveFile: func(p profile, data []byte) error { return nil },
	}
	ok, fail, activeRefreshed := refreshAllProfiles(&store, deps)
	if ok != 0 || fail != 0 || activeRefreshed {
		t.Errorf("got ok/fail/active = %d/%d/%v, want 0/0/false", ok, fail, activeRefreshed)
	}
}
