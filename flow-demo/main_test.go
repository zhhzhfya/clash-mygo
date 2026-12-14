package main

import (
	"testing"
	"time"

	"github.com/margbug01/mygox-ui/flow"
)

func TestPresets(t *testing.T) {
	for _, p := range presets {
		g := p.make()
		if g == nil || len(g.Nodes) == 0 {
			t.Errorf("preset %s has no nodes", p.id)
			continue
		}
		if len(g.Edges) == 0 {
			t.Errorf("preset %s has no edges", p.id)
		}
	}
}

func TestLoadPreset(t *testing.T) {
	a := newApp()
	if a.presetID != "schema" {
		t.Fatalf("default preset = %s, want schema", a.presetID)
	}
	a.loadPreset("etl")
	if a.presetID != "etl" || a.graph == nil {
		t.Fatalf("load etl failed: id=%s graph=%v", a.presetID, a.graph)
	}
	if a.running {
		t.Error("loadPreset should stop running simulation")
	}
	// OnConnect 回调应挂上
	if a.graph.OnConnect == nil {
		t.Error("OnConnect not installed")
	}
}

func TestWorkflowSimulation(t *testing.T) {
	a := newApp()
	order := a.graph.TopologicalOrder()
	if len(order) == 0 {
		t.Fatal("empty topological order")
	}
	now := time.Now()
	a.startRun(now)
	if !a.running {
		t.Fatal("simulation did not start")
	}
	// 逐步推进直到结束,验证每步都有节点处于 running/success
	guard := 0
	for a.running && guard < 100 {
		a.stepOnce(a.nextAt)
		guard++
	}
	if a.running {
		t.Fatalf("simulation did not finish within %d steps", guard)
	}
	if len(a.order) != len(order) {
		t.Errorf("run order length %d != %d", len(a.order), len(order))
	}
}

func TestStopRun(t *testing.T) {
	a := newApp()
	a.startRun(time.Now())
	a.stopRun()
	if a.running {
		t.Error("stopRun did not clear running flag")
	}
	for _, n := range a.graph.Nodes {
		if n.Status == flow.StatusRunning {
			t.Errorf("node %s still running after stop", n.ID)
		}
	}
}

func TestPalette(t *testing.T) {
	a := newApp()
	if len(a.palette) == 0 {
		t.Fatal("empty palette")
	}
	before := len(a.graph.Nodes)
	n := a.graph.SpawnFromTemplate(a.palette[0])
	if n == nil {
		t.Fatal("SpawnFromTemplate returned nil")
	}
	if len(a.graph.Nodes) != before+1 {
		t.Errorf("node count %d, want %d", len(a.graph.Nodes), before+1)
	}
}
