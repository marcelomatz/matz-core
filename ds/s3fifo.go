package ds

// s3Node armazena um item nas filas Small ou Main do S3-FIFO.
type s3Node[K comparable, V any] struct {
	key    K
	val    V
	exp    int64
	freq   uint8 // saturado em [0..3]
	inMain bool
	alive  bool
}

// S3FIFO implementa o algoritmo de cache S3-FIFO (Yang et al., SOSP 2023) em O(1) amortizado.
// Diferente do LRUCache tradicional, S3-FIFO utiliza tres filas FIFO (Small ~10%, Main ~90% e Ghost)
// para impedir scan pollution durante varreduras sequenciais de pastas, vaults ou logs.
type S3FIFO[K comparable, V any] struct {
	capacity  int
	smallCap  int
	mainCap   int
	ghostCap  int
	small     []*s3Node[K, V]
	smallHead int
	main      []*s3Node[K, V]
	mainHead  int
	smallLive int
	mainLive  int
	entries   map[K]*s3Node[K, V]
	ghostRing []K
	ghostSet  map[K]struct{}
	ghostHead int
	ghostSize int
}

// NewS3FIFO cria uma instancia S3-FIFO com capacidade total >= 2.
func NewS3FIFO[K comparable, V any](capacity int) *S3FIFO[K, V] {
	if capacity < 2 {
		panic("ds.NewS3FIFO: capacidade deve ser >= 2")
	}
	smallCap := capacity / 10
	if smallCap < 1 {
		smallCap = 1
	}
	mainCap := capacity - smallCap
	if mainCap < 1 {
		mainCap = 1
	}
	ghostCap := mainCap
	return &S3FIFO[K, V]{
		capacity:  capacity,
		smallCap:  smallCap,
		mainCap:   mainCap,
		ghostCap:  ghostCap,
		entries:   make(map[K]*s3Node[K, V], capacity),
		ghostRing: make([]K, ghostCap),
		ghostSet:  make(map[K]struct{}, ghostCap),
	}
}

func (c *S3FIFO[K, V]) Size() int     { return len(c.entries) }
func (c *S3FIFO[K, V]) Capacity() int { return c.capacity }

func (c *S3FIFO[K, V]) pushGhost(key K) {
	if _, exists := c.ghostSet[key]; exists {
		return
	}
	if c.ghostSize == c.ghostCap {
		oldest := c.ghostRing[c.ghostHead]
		delete(c.ghostSet, oldest)
		c.ghostRing[c.ghostHead] = key
		c.ghostHead = (c.ghostHead + 1) % c.ghostCap
	} else {
		idx := (c.ghostHead + c.ghostSize) % c.ghostCap
		c.ghostRing[idx] = key
		c.ghostSize++
	}
	c.ghostSet[key] = struct{}{}
}

func (c *S3FIFO[K, V]) popSmall() *s3Node[K, V] {
	for c.smallHead < len(c.small) {
		n := c.small[c.smallHead]
		c.small[c.smallHead] = nil
		c.smallHead++
		if c.smallHead > 64 && c.smallHead*2 >= len(c.small) {
			c.small = append([]*s3Node[K, V](nil), c.small[c.smallHead:]...)
			c.smallHead = 0
		}
		if n != nil && n.alive && !n.inMain {
			c.smallLive--
			return n
		}
	}
	c.small = c.small[:0]
	c.smallHead = 0
	return nil
}

func (c *S3FIFO[K, V]) popMain() *s3Node[K, V] {
	for c.mainHead < len(c.main) {
		n := c.main[c.mainHead]
		c.main[c.mainHead] = nil
		c.mainHead++
		if c.mainHead > 64 && c.mainHead*2 >= len(c.main) {
			c.main = append([]*s3Node[K, V](nil), c.main[c.mainHead:]...)
			c.mainHead = 0
		}
		if n != nil && n.alive && n.inMain {
			c.mainLive--
			return n
		}
	}
	c.main = c.main[:0]
	c.mainHead = 0
	return nil
}

func (c *S3FIFO[K, V]) evictMain() (K, V, bool) {
	for {
		cand := c.popMain()
		if cand == nil {
			var zk K
			var zv V
			return zk, zv, false
		}
		if cand.freq > 0 {
			cand.freq--
			c.main = append(c.main, cand)
			c.mainLive++
		} else {
			cand.alive = false
			delete(c.entries, cand.key)
			return cand.key, cand.val, true
		}
	}
}

func (c *S3FIFO[K, V]) evictOne() (K, V, bool) {
	for c.smallLive > c.smallCap || (c.smallLive > 0 && c.mainLive == 0 && len(c.entries) >= c.capacity) {
		cand := c.popSmall()
		if cand == nil {
			break
		}
		if cand.freq > 0 {
			cand.inMain = true
			cand.freq = 0
			c.main = append(c.main, cand)
			c.mainLive++
			if c.mainLive > c.mainCap {
				return c.evictMain()
			}
		} else {
			cand.alive = false
			delete(c.entries, cand.key)
			c.pushGhost(cand.key)
			return cand.key, cand.val, true
		}
	}
	if c.mainLive > 0 {
		return c.evictMain()
	}
	if cand := c.popSmall(); cand != nil {
		cand.alive = false
		delete(c.entries, cand.key)
		c.pushGhost(cand.key)
		return cand.key, cand.val, true
	}
	var zk K
	var zv V
	return zk, zv, false
}

// Invalidate remove explicitamente uma chave do cache S3-FIFO em O(1).
func (c *S3FIFO[K, V]) Invalidate(key K) bool {
	n, ok := c.entries[key]
	if !ok {
		return false
	}
	n.alive = false
	if n.inMain {
		c.mainLive--
	} else {
		c.smallLive--
	}
	delete(c.entries, key)
	return true
}

// Get consulta uma chave incrementando o contador de frequencia saturado sem mover ponteiros de lista.
func (c *S3FIFO[K, V]) Get(key K, nowMs int64) (val V, ok bool) {
	n, exists := c.entries[key]
	if !exists || !n.alive {
		var zero V
		return zero, false
	}
	if n.exp > 0 && nowMs > 0 && nowMs >= n.exp {
		c.Invalidate(key)
		var zero V
		return zero, false
	}
	if n.freq < 3 {
		n.freq++
	}
	return n.val, true
}

// Put insere ou atualiza um item no S3-FIFO. Se a chave estiver na fila Ghost, promove direto para Main.
func (c *S3FIFO[K, V]) Put(key K, value V, ttlMs int64, nowMs int64) (evictedKey K, evictedVal V, hadEviction bool) {
	var expiry int64
	if ttlMs > 0 && nowMs > 0 {
		expiry = nowMs + ttlMs
	}
	if existing, ok := c.entries[key]; ok && existing.alive {
		existing.val = value
		existing.exp = expiry
		if existing.freq < 3 {
			existing.freq++
		}
		return evictedKey, evictedVal, false
	}

	if len(c.entries) >= c.capacity {
		evictedKey, evictedVal, hadEviction = c.evictOne()
	}

	_, inGhost := c.ghostSet[key]
	if inGhost {
		delete(c.ghostSet, key)
	}

	node := &s3Node[K, V]{
		key:    key,
		val:    value,
		exp:    expiry,
		freq:   0,
		inMain: inGhost,
		alive:  true,
	}
	c.entries[key] = node
	if inGhost {
		c.main = append(c.main, node)
		c.mainLive++
		if c.mainLive > c.mainCap && len(c.entries) > c.capacity {
			evictedKey, evictedVal, hadEviction = c.evictMain()
		}
	} else {
		c.small = append(c.small, node)
		c.smallLive++
	}
	return evictedKey, evictedVal, hadEviction
}
