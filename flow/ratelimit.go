package flow

import (
	"math"
	"sync"
)

// GCRALimiter implementa limitacao de taxa exata em memoria O(1) via Generic Cell Rate Algorithm (GCRA).
type GCRALimiter struct {
	mu         sync.Mutex
	T          int64
	Tau        int64
	tats       map[string]int64
	violations map[string]int
}

// NewGCRA cria um novo limitador GCRA O(1).
func NewGCRA(emissionIntervalMs int64, burstToleranceMs int64) *GCRALimiter {
	if emissionIntervalMs <= 0 {
		panic("flow.NewGCRA: intervalo de emissao T deve ser > 0")
	}
	if burstToleranceMs < 0 {
		burstToleranceMs = 0
	}
	return &GCRALimiter{
		T:          emissionIntervalMs,
		Tau:        burstToleranceMs,
		tats:       make(map[string]int64),
		violations: make(map[string]int),
	}
}

func (l *GCRALimiter) Allow(key string, nowMs int64, cost int64) (allowed bool, retryAfterMs int64, violationCount int) {
	if cost <= 0 {
		cost = 1
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	increment := l.T * cost
	tat, exists := l.tats[key]
	if !exists {
		tat = nowMs
	}
	baseTime := tat
	if nowMs > baseTime {
		baseTime = nowMs
	}
	diff := baseTime - nowMs

	if diff <= l.Tau {
		l.tats[key] = baseTime + increment
		delete(l.violations, key)
		return true, 0, 0
	}

	retryAfterMs = diff - l.Tau
	vCount := l.violations[key] + 1
	l.violations[key] = vCount
	return false, retryAfterMs, vCount
}

func (l *GCRALimiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.tats, key)
	delete(l.violations, key)
}

func (l *GCRALimiter) Sweep(nowMs int64) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	removed := 0
	cutoff := nowMs - l.Tau
	for k, tat := range l.tats {
		if tat <= cutoff {
			delete(l.tats, k)
			delete(l.violations, k)
			removed++
		}
	}
	return removed
}

type bucketState struct {
	tokens     float64
	lastRefill int64
}

// TokenBucket implementa o concorrente direto do GCRA para cenarios onde creditos/rajadas
// explicitas precisam ser expostos ao usuario final em O(1) sem goroutines de recarga.
type TokenBucket struct {
	mu           sync.Mutex
	capacity     float64
	refillPerMs  float64
	buckets      map[string]bucketState
}

// NewTokenBucket cria um limitador TokenBucket com capacidade maxima e taxa de recarga por segundo.
func NewTokenBucket(capacity float64, refillPerSec float64) *TokenBucket {
	if capacity <= 0 {
		panic("flow.NewTokenBucket: capacidade deve ser > 0")
	}
	if refillPerSec <= 0 {
		panic("flow.NewTokenBucket: refillPerSec deve ser > 0")
	}
	return &TokenBucket{
		capacity:    capacity,
		refillPerMs: refillPerSec / 1000.0,
		buckets:     make(map[string]bucketState),
	}
}

func (tb *TokenBucket) refillLocked(key string, nowMs int64) bucketState {
	st, ok := tb.buckets[key]
	if !ok {
		return bucketState{tokens: tb.capacity, lastRefill: nowMs}
	}
	if nowMs > st.lastRefill {
		elapsed := float64(nowMs - st.lastRefill)
		st.tokens = math.Min(tb.capacity, st.tokens+(elapsed*tb.refillPerMs))
		st.lastRefill = nowMs
	}
	return st
}

// Allow consome `cost` creditos caso disponiveis, retornando saldo restante e tempo estimado de espera.
func (tb *TokenBucket) Allow(key string, cost float64, nowMs int64) (allowed bool, remaining float64, retryAfterMs int64) {
	if cost <= 0 {
		cost = 1.0
	}
	tb.mu.Lock()
	defer tb.mu.Unlock()

	st := tb.refillLocked(key, nowMs)
	if st.tokens >= cost {
		st.tokens -= cost
		tb.buckets[key] = st
		return true, st.tokens, 0
	}
	tb.buckets[key] = st
	deficit := cost - st.tokens
	waitMs := int64(math.Ceil(deficit / tb.refillPerMs))
	return false, st.tokens, waitMs
}

// Available consulta os creditos atualmente disponiveis para `key` sem consumi-los.
func (tb *TokenBucket) Available(key string, nowMs int64) float64 {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	st := tb.refillLocked(key, nowMs)
	tb.buckets[key] = st
	return st.tokens
}

// Reset restaura o balde de uma chave para sua capacidade total.
func (tb *TokenBucket) Reset(key string) {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	delete(tb.buckets, key)
}
