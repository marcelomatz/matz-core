package graph

import (
	"context"
	"fmt"
	"sort"
	"sync"
)

// ModuleState descreve o estado operacional de um modulo registrado no Microkernel.
type ModuleState string

const (
	ModuleStopped ModuleState = "stopped"
	ModuleRunning ModuleState = "running"
	ModuleFailed  ModuleState = "failed"
)

// ModuleSpec declara um modulo isolado e suas dependencias no Microkernel / Modular Monolith.
type ModuleSpec struct {
	ID           string
	Dependencies []string
	OnStart      func(ctx context.Context) error
	OnStop       func(ctx context.Context) error
}

// ModuleRegistry coordena o ciclo de vida deterministico de modulos usando TopologicalSort e CascadeRestartPlan.
type ModuleRegistry struct {
	mu      sync.Mutex
	specs   map[string]ModuleSpec
	states  map[string]ModuleState
	started []string
}

func NewModuleRegistry() *ModuleRegistry {
	return &ModuleRegistry{
		specs:  make(map[string]ModuleSpec),
		states: make(map[string]ModuleState),
	}
}

// Register registra ou substitui um modulo antes do boot.
func (r *ModuleRegistry) Register(spec ModuleSpec) error {
	if spec.ID == "" {
		return fmt.Errorf("module_empty_id")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.specs[spec.ID] = spec
	if _, ok := r.states[spec.ID]; !ok {
		r.states[spec.ID] = ModuleStopped
	}
	return nil
}

func (r *ModuleRegistry) snapshotGraphLocked() ([]string, map[string][]string) {
	nodes := make([]string, 0, len(r.specs))
	deps := make(map[string][]string, len(r.specs))
	for id, sp := range r.specs {
		nodes = append(nodes, id)
		deps[id] = append([]string(nil), sp.Dependencies...)
	}
	sort.Strings(nodes)
	return nodes, deps
}

// BootPlan retorna a ordem linear, as ondas paralelas e eventuais nos em ciclo.
func (r *ModuleRegistry) BootPlan() (bootOrder []string, waves [][]string, cycles []string) {
	r.mu.Lock()
	nodes, deps := r.snapshotGraphLocked()
	r.mu.Unlock()
	return TopologicalSort(nodes, deps)
}

// States retorna um snapshot do estado de cada modulo registrado.
func (r *ModuleRegistry) States() map[string]ModuleState {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make(map[string]ModuleState, len(r.states))
	for k, v := range r.states {
		out[k] = v
	}
	return out
}

// StartAll inicializa todos os modulos em ondas paralelas respeitando o DAG; em caso de falha, faz rollback reverso.
func (r *ModuleRegistry) StartAll(ctx context.Context) ([][]string, error) {
	r.mu.Lock()
	nodes, deps := r.snapshotGraphLocked()
	specsCopy := make(map[string]ModuleSpec, len(r.specs))
	for k, v := range r.specs {
		specsCopy[k] = v
	}
	r.mu.Unlock()

	_, waves, cycles := TopologicalSort(nodes, deps)
	if len(cycles) > 0 {
		return nil, fmt.Errorf("module_cycle_detected: %v", cycles)
	}

	var newlyStarted []string
	for _, wave := range waves {
		type waveResult struct {
			id  string
			err error
		}
		resCh := make(chan waveResult, len(wave))
		var wg sync.WaitGroup
		for _, id := range wave {
			sp := specsCopy[id]
			wg.Add(1)
			go func(mod ModuleSpec) {
				defer wg.Done()
				if mod.OnStart != nil {
					if err := mod.OnStart(ctx); err != nil {
						resCh <- waveResult{id: mod.ID, err: err}
						return
					}
				}
				resCh <- waveResult{id: mod.ID}
			}(sp)
		}
		wg.Wait()
		close(resCh)

		var waveFailure error
		var failedID string
		var waveSucceeded []string
		for res := range resCh {
			if res.err != nil && waveFailure == nil {
				waveFailure = res.err
				failedID = res.id
			} else if res.err == nil {
				waveSucceeded = append(waveSucceeded, res.id)
			}
		}
		sort.Strings(waveSucceeded)
		newlyStarted = append(newlyStarted, waveSucceeded...)

		if waveFailure != nil {
			r.mu.Lock()
			r.states[failedID] = ModuleFailed
			r.mu.Unlock()
			// Rollback deterministico em ordem reversa
			for i := len(newlyStarted) - 1; i >= 0; i-- {
				sid := newlyStarted[i]
				if sp := specsCopy[sid]; sp.OnStop != nil {
					_ = sp.OnStop(ctx)
				}
				r.mu.Lock()
				r.states[sid] = ModuleStopped
				r.mu.Unlock()
			}
			return nil, fmt.Errorf("module_start_failed (%s): %w", failedID, waveFailure)
		}

		r.mu.Lock()
		for _, sid := range waveSucceeded {
			r.states[sid] = ModuleRunning
		}
		r.mu.Unlock()
	}

	r.mu.Lock()
	r.started = newlyStarted
	r.mu.Unlock()
	return waves, nil
}

// StopAll encerra os modulos na ordem topologica reversa.
func (r *ModuleRegistry) StopAll(ctx context.Context) error {
	r.mu.Lock()
	nodes, deps := r.snapshotGraphLocked()
	specsCopy := make(map[string]ModuleSpec, len(r.specs))
	for k, v := range r.specs {
		specsCopy[k] = v
	}
	r.mu.Unlock()

	bootOrder, _, cycles := TopologicalSort(nodes, deps)
	if len(cycles) > 0 {
		return fmt.Errorf("module_cycle_detected: %v", cycles)
	}

	var firstErr error
	for i := len(bootOrder) - 1; i >= 0; i-- {
		id := bootOrder[i]
		r.mu.Lock()
		running := r.states[id] == ModuleRunning
		r.mu.Unlock()
		if !running {
			continue
		}
		if sp := specsCopy[id]; sp.OnStop != nil {
			if err := sp.OnStop(ctx); err != nil && firstErr == nil {
				firstErr = err
			}
		}
		r.mu.Lock()
		r.states[id] = ModuleStopped
		r.mu.Unlock()
	}
	return firstErr
}

// RestartImpact calcula e executa a parada reversa e o reinicio direto apenas da subarvore impactada por `targetID`.
func (r *ModuleRegistry) RestartImpact(ctx context.Context, targetID string) (stopped []string, started []string, err error) {
	r.mu.Lock()
	if _, exists := r.specs[targetID]; !exists {
		r.mu.Unlock()
		return nil, nil, fmt.Errorf("module_not_found: %s", targetID)
	}
	nodes, deps := r.snapshotGraphLocked()
	specsCopy := make(map[string]ModuleSpec, len(r.specs))
	for k, v := range r.specs {
		specsCopy[k] = v
	}
	r.mu.Unlock()

	stopOrder, startOrder, cycles := CascadeRestartPlan(targetID, nodes, deps)
	if len(cycles) > 0 {
		return nil, nil, fmt.Errorf("module_cycle_detected: %v", cycles)
	}

	for _, id := range stopOrder {
		if sp := specsCopy[id]; sp.OnStop != nil {
			if stopErr := sp.OnStop(ctx); stopErr != nil {
				return stopped, nil, fmt.Errorf("module_stop_failed (%s): %w", id, stopErr)
			}
		}
		r.mu.Lock()
		r.states[id] = ModuleStopped
		r.mu.Unlock()
		stopped = append(stopped, id)
	}

	for _, id := range startOrder {
		if sp := specsCopy[id]; sp.OnStart != nil {
			if startErr := sp.OnStart(ctx); startErr != nil {
				r.mu.Lock()
				r.states[id] = ModuleFailed
				r.mu.Unlock()
				return stopped, started, fmt.Errorf("module_restart_failed (%s): %w", id, startErr)
			}
		}
		r.mu.Lock()
		r.states[id] = ModuleRunning
		r.mu.Unlock()
		started = append(started, id)
	}

	return stopped, started, nil
}
