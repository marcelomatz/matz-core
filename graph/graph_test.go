package graph

import (
	"context"
	"errors"
	"sync"
	"testing"
)

func TestTopologicalSortAndCascade(t *testing.T) {
	nodes := []string{"core", "ui", "hub", "writtt", "bycode"}
	deps := map[string][]string{
		"hub":    {"core", "ui"},
		"writtt": {"core", "ui"},
		"bycode": {"core", "ui", "writtt"},
	}
	order, waves, cycles := TopologicalSort(nodes, deps)
	if len(cycles) != 0 || len(order) != 5 || len(waves) != 3 {
		t.Fatalf("unexpected topo sort: order=%v waves=%v cycles=%v", order, waves, cycles)
	}

	stopOrd, startOrd, cycles := CascadeRestartPlan("writtt", nodes, deps)
	if len(cycles) != 0 || len(startOrd) != 2 || startOrd[0] != "writtt" || startOrd[1] != "bycode" {
		t.Fatalf("unexpected cascade start: %v", startOrd)
	}
	if stopOrd[0] != "bycode" || stopOrd[1] != "writtt" {
		t.Fatalf("unexpected cascade stop: %v", stopOrd)
	}

	// Ciclo detectado
	_, _, cyc := TopologicalSort([]string{"a", "b"}, map[string][]string{"a": {"b"}, "b": {"a"}})
	if len(cyc) != 2 {
		t.Fatalf("expected cycle detection")
	}
}

func TestModuleRegistryLifecycleAndRollback(t *testing.T) {
	reg := NewModuleRegistry()
	var mu sync.Mutex
	var events []string
	rec := func(ev string) {
		mu.Lock()
		events = append(events, ev)
		mu.Unlock()
	}

	_ = reg.Register(ModuleSpec{
		ID:      "db",
		OnStart: func(ctx context.Context) error { rec("start:db"); return nil },
		OnStop:  func(ctx context.Context) error { rec("stop:db"); return nil },
	})
	_ = reg.Register(ModuleSpec{
		ID:           "cache",
		Dependencies: []string{"db"},
		OnStart:      func(ctx context.Context) error { rec("start:cache"); return nil },
		OnStop:       func(ctx context.Context) error { rec("stop:cache"); return nil },
	})
	_ = reg.Register(ModuleSpec{
		ID:           "api",
		Dependencies: []string{"cache"},
		OnStart:      func(ctx context.Context) error { rec("start:api"); return nil },
		OnStop:       func(ctx context.Context) error { rec("stop:api"); return nil },
	})

	waves, err := reg.StartAll(context.Background())
	if err != nil || len(waves) != 3 {
		t.Fatalf("StartAll failed: %v", err)
	}
	states := reg.States()
	if states["api"] != ModuleRunning {
		t.Fatalf("expected api running")
	}

	stopped, started, err := reg.RestartImpact(context.Background(), "cache")
	if err != nil || len(stopped) != 2 || stopped[0] != "api" || started[0] != "cache" {
		t.Fatalf("unexpected RestartImpact: stopped=%v started=%v err=%v", stopped, started, err)
	}

	if err := reg.StopAll(context.Background()); err != nil {
		t.Fatalf("StopAll failed: %v", err)
	}
	if reg.States()["db"] != ModuleStopped {
		t.Fatalf("expected db stopped")
	}

	// Testa rollback reverso quando um modulo falha no boot
	regFail := NewModuleRegistry()
	rolledBack := false
	_ = regFail.Register(ModuleSpec{
		ID:      "base",
		OnStart: func(ctx context.Context) error { return nil },
		OnStop:  func(ctx context.Context) error { rolledBack = true; return nil },
	})
	_ = regFail.Register(ModuleSpec{
		ID:           "broken",
		Dependencies: []string{"base"},
		OnStart:      func(ctx context.Context) error { return errors.New("boom") },
	})
	if _, err := regFail.StartAll(context.Background()); err == nil || !rolledBack {
		t.Fatalf("expected rollback on module failure, err=%v rolledBack=%v", err, rolledBack)
	}
}
