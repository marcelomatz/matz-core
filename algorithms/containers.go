// Package algorithms atua como fachada 100% retrocompativel (Regra 6 — Zero Breaking Changes)
// delegando via generic type aliases do Go 1.27 para os subpacotes coesos por dominio:
// ds, flow, graph, integrity, text, telemetry e spatial.
package algorithms

import "github.com/marcelomatz/matz-core/ds"

type RingBuffer[T any] = ds.RingBuffer[T]
type LRUCache[K comparable, V any] = ds.LRUCache[K, V]
type S3FIFO[K comparable, V any] = ds.S3FIFO[K, V]
type MinHeap[K comparable, V any] = ds.MinHeap[K, V]
type TimingWheelEntry[T any] = ds.TimingWheelEntry[T]
type TimingWheel[T any] = ds.TimingWheel[T]
type BloomFilter = ds.BloomFilter

func NewRingBuffer[T any](capacity int) *RingBuffer[T] {
	return ds.NewRingBuffer[T](capacity)
}

func NewLRUCache[K comparable, V any](capacity int) *LRUCache[K, V] {
	return ds.NewLRUCache[K, V](capacity)
}

func NewS3FIFO[K comparable, V any](capacity int) *S3FIFO[K, V] {
	return ds.NewS3FIFO[K, V](capacity)
}

func NewMinHeap[K comparable, V any]() *MinHeap[K, V] {
	return ds.NewMinHeap[K, V]()
}

func NewTimingWheel[T any](tickIntervalMs int64, defaultCallback func(id string, payload T)) *TimingWheel[T] {
	return ds.NewTimingWheel[T](tickIntervalMs, defaultCallback)
}

func NewBloomFilter(expectedItems int, falsePositiveRate float64) *BloomFilter {
	return ds.NewBloomFilter(expectedItems, falsePositiveRate)
}

func NewBloomFilterBits(numBits uint64, numHashes uint32) *BloomFilter {
	return ds.NewBloomFilterBits(numBits, numHashes)
}
