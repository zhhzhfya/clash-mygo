package main

import (
	"testing"
	"time"
)

func TestFreshnessStale(t *testing.T) {
	now := time.Now().Unix()
	cases := []struct {
		name string
		sec  int64
		want float32
	}{
		{"invalid", 0, -1},
		{"just now", now, 0},
		{"6 hours = half to yellow", now - int64((6 * time.Hour).Seconds()), 0.25},
		{"12 hours = yellow", now - int64((12 * time.Hour).Seconds()), 0.5},
		{"2 days", now - int64((48 * time.Hour).Seconds()), 0.8},
		{"3 days = red", now - int64((72 * time.Hour).Seconds()), 1},
		{"very old clamped", now - int64((200 * time.Hour).Seconds()), 1},
	}
	for _, tc := range cases {
		got := freshnessStale(tc.sec)
		if got < tc.want-0.01 || got > tc.want+0.01 {
			t.Errorf("%s: freshnessStale = %v, want ~%v", tc.name, got, tc.want)
		}
	}
}

func TestFreshnessStaleMonotonic(t *testing.T) {
	now := time.Now().Unix()
	ages := []time.Duration{0, time.Hour, 6 * time.Hour, 12 * time.Hour, 24 * time.Hour, 48 * time.Hour, 72 * time.Hour, 168 * time.Hour}
	prev := float32(-1)
	for _, age := range ages {
		got := freshnessStale(now - int64(age.Seconds()))
		if got < prev {
			t.Errorf("stale not monotonic at age %v: %v < %v", age, got, prev)
		}
		prev = got
	}
}
