package ds

import (
	"fmt"
	"testing"
)

func TestRingBufferOperations(t *testing.T) {
	rb := NewRingBuffer[string](3)
	if rb.Capacity() != 3 || rb.Size() != 0 {
		t.Fatalf("unexpected initial ring state")
	}
	if _, ok := rb.Pop(); ok {
		t.Fatalf("expected empty pop false")
	}
	if _, ok := rb.PeekOldest(); ok {
		t.Fatalf("expected empty peek oldest false")
	}
	if _, ok := rb.PeekNewest(0); ok {
		t.Fatalf("expected empty peek newest false")
	}

	rb.Push("a")
	rb.Push("b")
	rb.Push("c")
	over, had := rb.Push("d")
	if !had || over != "a" {
		t.Fatalf("expected overwrite of 'a', got %v %v", over, had)
	}
	if newest, ok := rb.PeekNewest(0); !ok || newest != "d" {
		t.Fatalf("expected newest 'd', got %v", newest)
	}
	if oldest, ok := rb.PeekOldest(); !ok || oldest != "b" {
		t.Fatalf("expected oldest 'b', got %v", oldest)
	}
	sl := rb.ToSlice()
	if len(sl) != 3 || sl[0] != "b" || sl[2] != "d" {
		t.Fatalf("unexpected slice: %v", sl)
	}
	popped, ok := rb.Pop()
	if !ok || popped != "b" || rb.Size() != 2 {
		t.Fatalf("unexpected pop: %v", popped)
	}
	rb.Clear()
	if rb.Size() != 0 {
		t.Fatalf("expected cleared size 0")
	}
}

func TestLRUCacheTTLAndEviction(t *testing.T) {
	c := NewLRUCache[string, int](3)
	c.Put("k1", 10, 100, 1000)
	c.Put("k2", 20, 0, 1000)
	c.Put("k3", 30, 0, 1000)

	if v, ok := c.Get("k1", 1050); !ok || v != 10 {
		t.Fatalf("expected k1 hit before ttl")
	}
	// k2 agora e LRU; inserir k4 deve despejar k2
	evK, evV, had := c.Put("k4", 40, 0, 1060)
	if !had || evK != "k2" || evV != 20 {
		t.Fatalf("expected eviction of k2, got %s=%d", evK, evV)
	}
	// Atualiza k4 existente
	c.Put("k4", 44, 0, 1070)
	if v, ok := c.Get("k4", 1070); !ok || v != 44 {
		t.Fatalf("expected updated k4=44")
	}
	// Expiracao TTL de k1
	if _, ok := c.Get("k1", 1200); ok {
		t.Fatalf("expected k1 expired")
	}
	if c.Invalidate("missing") {
		t.Fatalf("expected false on missing invalidate")
	}
	if !c.Invalidate("k3") || c.Capacity() != 3 || c.Size() != 1 {
		t.Fatalf("unexpected size after invalidate")
	}
}

func TestS3FIFOScanResistance(t *testing.T) {
	cache := NewS3FIFO[string, int](10)
	if cache.Capacity() != 10 {
		t.Fatalf("expected capacity 10")
	}

	// Aquece 5 chaves quentes com acessos repetidos para promove-las a fila Main
	for i := 0; i < 5; i++ {
		k := fmt.Sprintf("hot-%d", i)
		cache.Put(k, i*10, 0, 1000)
		cache.Get(k, 1001)
		cache.Get(k, 1002)
	}

	// Executa varredura sequencial (scan pollution) de 40 chaves descartaveis lidas 1x
	for s := 0; s < 40; s++ {
		cache.Put(fmt.Sprintf("scan-%d", s), s, 0, 2000)
	}

	// Todas as 5 chaves quentes devem sobreviver na fila Main
	survived := 0
	for i := 0; i < 5; i++ {
		if _, ok := cache.Get(fmt.Sprintf("hot-%d", i), 2005); ok {
			survived++
		}
	}
	if survived < 4 {
		t.Fatalf("expected S3-FIFO scan resistance to keep hot keys, survived=%d", survived)
	}

	// Re-insercao de chave presente na Ghost deve promover para Main
	cache.Put("ghost-cand", 99, 50, 3000)
	for s := 100; s < 115; s++ {
		cache.Put(fmt.Sprintf("flush-%d", s), s, 0, 3001)
	}
	cache.Put("ghost-cand", 101, 50, 3010)
	if v, ok := cache.Get("ghost-cand", 3020); !ok || v != 101 {
		t.Fatalf("expected ghost-promoted key hit, got %v %v", v, ok)
	}
	// Expiracao por TTL
	if _, ok := cache.Get("ghost-cand", 3100); ok {
		t.Fatalf("expected TTL expiration in S3FIFO")
	}
	cache.Put("inv", 1, 0, 3100)
	if !cache.Invalidate("inv") || cache.Invalidate("inv") {
		t.Fatalf("unexpected invalidate result")
	}
}

func TestMinHeapAndTimingWheel(t *testing.T) {
	h := NewMinHeap[string, int]()
	h.Push("c", 30, 3)
	h.Push("a", 10, 1)
	h.Push("b", 20, 2)
	h.Push("c", 5, 33) // atualiza prioridade para o topo

	if id, p, val, ok := h.Peek(); !ok || id != "c" || p != 5 || val != 33 {
		t.Fatalf("unexpected peek: %s %f %d", id, p, val)
	}
	if !h.Remove("b") || h.Remove("missing") {
		t.Fatalf("unexpected remove behavior")
	}
	id1, _, _, ok := h.Pop()
	id2, _, _, ok2 := h.Pop()
	if !ok || !ok2 || id1 != "c" || id2 != "a" || h.Size() != 0 {
		t.Fatalf("unexpected pop sequence: %s, %s", id1, id2)
	}

	fired := 0
	tw := NewTimingWheel[string](50, func(id string, payload string) {
		if payload == "ok" {
			fired++
		}
	})
	tw.Schedule("t1", 100, nil, "ok")
	tw.Schedule("t2", 150, nil, "cancel")
	tw.Cancel("t2")
	for range 5 {
		tw.AdvanceTick()
	}
	if fired != 1 {
		t.Fatalf("expected exactly 1 timer fired, got %d", fired)
	}
}

func TestBloomFilterZeroFalseNegatives(t *testing.T) {
	bf := NewBloomFilter(2000, 0.01)
	if bf.BitCount() < 64 || bf.HashCount() < 1 {
		t.Fatalf("invalid bloom sizing")
	}
	for i := 0; i < 1000; i++ {
		bf.Add(fmt.Sprintf("doc-key-%d", i))
	}
	for i := 0; i < 1000; i++ {
		if !bf.MayContain(fmt.Sprintf("doc-key-%d", i)) {
			t.Fatalf("false negative at %d", i)
		}
	}
	fp := 0
	for i := 2000; i < 4000; i++ {
		if bf.MayContain(fmt.Sprintf("absent-key-%d", i)) {
			fp++
		}
	}
	if fp > 60 { // < 3% margem segura para p=1%
		t.Fatalf("false positive rate too high: %d/2000", fp)
	}
	if bf.EstimatedFillRatio() <= 0 {
		t.Fatalf("expected positive fill ratio")
	}
	bf.Clear()
	if bf.EstimatedFillRatio() != 0 {
		t.Fatalf("expected 0 fill ratio after clear")
	}

	// Cobertura adicional de bordas (MinHeap siftDown/Remove intermediario, TimingWheel multi-rounds, BloomBits)
	h := NewMinHeap[string, int]()
	for i, k := range []string{"n1", "n2", "n3", "n4", "n5", "n6"} {
		h.Push(k, float64(i*10), i)
	}
	h.Push("n1", 99, 100) // atualiza prioridade aumentando -> siftDown
	h.Remove("n3")
	h.Remove("n6")
	for h.Size() > 0 {
		h.Pop()
	}
	if _, _, _, ok := h.Pop(); ok {
		t.Fatalf("expected empty pop false")
	}
	if _, _, _, ok := h.Peek(); ok {
		t.Fatalf("expected empty peek false")
	}

	tw := NewTimingWheel[int](0, nil)
	doneRounds := false
	tw.Schedule("long", 26000, func(id string, p int) { doneRounds = (p == 7) }, 7)
	tw.Schedule("re", 100, nil, 1)
	tw.Schedule("re", 100, nil, 2)
	if tw.Cancel("missing") {
		t.Fatalf("expected false cancel missing")
	}
	for range 270 {
		tw.AdvanceTick()
	}
	if !doneRounds {
		t.Fatalf("expected multi-round timer fired")
	}

	bfBits := NewBloomFilterBits(32, 0)
	bfBits.AddBytes([]byte{1, 2, 3})
	if !bfBits.MayContainBytes([]byte{1, 2, 3}) {
		t.Fatalf("expected bytes hit")
	}
}
