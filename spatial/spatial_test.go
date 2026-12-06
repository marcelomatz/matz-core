package spatial

import "testing"

func TestSpatialGridPolygonAndAStar(t *testing.T) {
	sg := NewSpatialGrid[string](10.0)
	sg.Insert("n1", 5, 5, 0, 1, "hub")
	sg.Insert("n2", 8, 8, 0, 1, "writtt")
	sg.Update("n2", 50, 50, 0, 1)

	near := sg.QueryRadius(5, 5, 0, 6, 1)
	if len(near) != 1 || near[0].ID != "n1" {
		t.Fatalf("unexpected spatial radius query: %v", near)
	}
	if !sg.Remove("n1") || sg.Remove("n1") {
		t.Fatalf("unexpected remove result")
	}

	poly := NewPolygon(0, 10, []float64{0, 0, 10, 0, 10, 10, 0, 10})
	if !poly.Contains(5, 5, 5) || poly.Contains(15, 5, 5) {
		t.Fatalf("unexpected polygon contains")
	}

	nodes := map[string]AStarNode{
		"A": {ID: "A", X: 0, Y: 0, Z: 0, Edges: []AStarEdge{{To: "B", Cost: 1}, {To: "C", Cost: 5}}},
		"B": {ID: "B", X: 1, Y: 0, Z: 0, Edges: []AStarEdge{{To: "C", Cost: 1}}},
		"C": {ID: "C", X: 2, Y: 0, Z: 0},
	}
	path, cost := AStar(nodes, "A", "C")
	if len(path) != 3 || path[1] != "B" || cost != 2 {
		t.Fatalf("unexpected AStar path=%v cost=%f", path, cost)
	}
}
