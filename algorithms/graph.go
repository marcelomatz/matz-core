package algorithms

import (
	"github.com/marcelomatz/matz-core/graph"
	"github.com/marcelomatz/matz-core/spatial"
)

type AStarEdge = spatial.AStarEdge
type AStarNode = spatial.AStarNode
type ModuleState = graph.ModuleState
type ModuleSpec = graph.ModuleSpec
type ModuleRegistry = graph.ModuleRegistry

const (
	ModuleStopped = graph.ModuleStopped
	ModuleRunning = graph.ModuleRunning
	ModuleFailed  = graph.ModuleFailed
)

func TopologicalSort(nodes []string, dependencies map[string][]string) (bootOrder []string, parallelWaves [][]string, cycleNodes []string) {
	return graph.TopologicalSort(nodes, dependencies)
}

func CascadeRestartPlan(targetNode string, nodes []string, dependencies map[string][]string) (stopOrder []string, startOrder []string, cycleNodes []string) {
	return graph.CascadeRestartPlan(targetNode, nodes, dependencies)
}

func AStar(graphNodes map[string]AStarNode, startID, goalID string) (path []string, totalCost float64) {
	return spatial.AStar(graphNodes, startID, goalID)
}

func NewModuleRegistry() *ModuleRegistry {
	return graph.NewModuleRegistry()
}
