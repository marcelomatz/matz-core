// Package graph fornece algoritmos de grafos aciclicos dirigidos (DAG) e orquestracao
// de ciclo de vida modular (TopologicalSort, CascadeRestartPlan e ModuleRegistry Microkernel).
package graph

import "sort"

// TopologicalSort executa a Ordenacao Topologica de Kahn + Ondas Paralelas (ParallelWaves) + Deteccao de Ciclos.
func TopologicalSort(nodes []string, dependencies map[string][]string) (bootOrder []string, parallelWaves [][]string, cycleNodes []string) {
	inDegree := make(map[string]int, len(nodes))
	dependents := make(map[string][]string, len(nodes))
	for _, u := range nodes {
		inDegree[u] = 0
		dependents[u] = nil
	}

	for _, u := range nodes {
		for _, dep := range dependencies[u] {
			if _, exists := inDegree[dep]; exists {
				inDegree[u]++
				dependents[dep] = append(dependents[dep], u)
			}
		}
	}

	var currentWave []string
	for _, u := range nodes {
		if inDegree[u] == 0 {
			currentWave = append(currentWave, u)
		}
	}
	sort.Strings(currentWave)

	for len(currentWave) > 0 {
		parallelWaves = append(parallelWaves, currentWave)
		var nextWave []string
		for _, u := range currentWave {
			bootOrder = append(bootOrder, u)
			for _, v := range dependents[u] {
				inDegree[v]--
				if inDegree[v] == 0 {
					nextWave = append(nextWave, v)
				}
			}
		}
		sort.Strings(nextWave)
		currentWave = nextWave
	}

	if len(bootOrder) < len(nodes) {
		for _, u := range nodes {
			if inDegree[u] > 0 {
				cycleNodes = append(cycleNodes, u)
			}
		}
		sort.Strings(cycleNodes)
		return nil, nil, cycleNodes
	}

	return bootOrder, parallelWaves, nil
}

// CascadeRestartPlan calcula a sequencia reversa de parada (stopOrder) e direta de recompilacao/reinicio (startOrder)
// quando um modulo base sofre alteracoes.
func CascadeRestartPlan(targetNode string, nodes []string, dependencies map[string][]string) (stopOrder []string, startOrder []string, cycleNodes []string) {
	bootOrder, _, cycles := TopologicalSort(nodes, dependencies)
	if cycles != nil {
		return nil, nil, cycles
	}

	dependents := make(map[string][]string, len(nodes))
	for _, u := range nodes {
		for _, dep := range dependencies[u] {
			dependents[dep] = append(dependents[dep], u)
		}
	}

	affected := map[string]bool{targetNode: true}
	queue := []string{targetNode}
	for head := 0; head < len(queue); head++ {
		curr := queue[head]
		for _, dep := range dependents[curr] {
			if !affected[dep] {
				affected[dep] = true
				queue = append(queue, dep)
			}
		}
	}

	for _, u := range bootOrder {
		if affected[u] {
			startOrder = append(startOrder, u)
		}
	}

	stopOrder = make([]string, len(startOrder))
	for i := range startOrder {
		stopOrder[i] = startOrder[len(startOrder)-1-i]
	}

	return stopOrder, startOrder, nil
}
