package algorithms

import "github.com/marcelomatz/matz-core/spatial"

type SpatialEntity[T any] = spatial.SpatialEntity[T]
type SpatialGrid[T any] = spatial.SpatialGrid[T]
type PolygonZone = spatial.PolygonZone

func PackCellKey(cx, cy, cz int, bucket uint16) uint64 {
	return spatial.PackCellKey(cx, cy, cz, bucket)
}

func NewSpatialGrid[T any](cellSize float64) *SpatialGrid[T] {
	return spatial.NewSpatialGrid[T](cellSize)
}

func NewPolygon(minZ, maxZ float64, points []float64) *PolygonZone {
	return spatial.NewPolygon(minZ, maxZ, points)
}
