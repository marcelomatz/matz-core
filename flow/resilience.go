package flow

import (
	"math"
	"math/rand"
	"sync"
)

// CircuitState identifica o estado da maquina de resiliencia CircuitBreaker.
type CircuitState string

const (
	CircuitClosed   CircuitState = "closed"
	CircuitOpen     CircuitState = "open"
	CircuitHalfOpen CircuitState = "half_open"
)

// CircuitBreakerConfig configura limiares de abertura, cooldown e sondagem de recuperacao.
type CircuitBreakerConfig struct {
	FailureThreshold int   // falhas consecutivas para abrir (default 5)
	SuccessThreshold int   // sucessos em HalfOpen para fechar (default 2)
	OpenCooldownMs   int64 // duracao em Open antes de transitar para HalfOpen (default 10000ms)
	HalfOpenMaxCalls int   // sondas concorrentes permitidas em HalfOpen (default 1)
}

// CircuitBreaker protege chamadas de saida (HTTP, Git, LLMs, webhooks) contra falhas em cascata.
// Segue o padrao FCIS recebendo `nowMs` explicitamente.
type CircuitBreaker struct {
	mu                  sync.Mutex
	cfg                 CircuitBreakerConfig
	state               CircuitState
	consecutiveFailures int
	halfOpenSuccesses   int
	halfOpenInFlight    int
	openedAtMs          int64
}

func NewCircuitBreaker(cfg CircuitBreakerConfig) *CircuitBreaker {
	if cfg.FailureThreshold <= 0 {
		cfg.FailureThreshold = 5
	}
	if cfg.SuccessThreshold <= 0 {
		cfg.SuccessThreshold = 2
	}
	if cfg.OpenCooldownMs <= 0 {
		cfg.OpenCooldownMs = 10_000
	}
	if cfg.HalfOpenMaxCalls <= 0 {
		cfg.HalfOpenMaxCalls = 1
	}
	return &CircuitBreaker{
		cfg:   cfg,
		state: CircuitClosed,
	}
}

func (cb *CircuitBreaker) advanceStateLocked(nowMs int64) {
	if cb.state == CircuitOpen && (nowMs-cb.openedAtMs) >= cb.cfg.OpenCooldownMs {
		cb.state = CircuitHalfOpen
		cb.halfOpenSuccesses = 0
		cb.halfOpenInFlight = 0
	}
}

// State retorna o estado atual considerando eventual expiracao do cooldown em `nowMs`.
func (cb *CircuitBreaker) State(nowMs int64) CircuitState {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.advanceStateLocked(nowMs)
	return cb.state
}

// Allow avalia se uma chamada de saida pode prosseguir no instante `nowMs`.
func (cb *CircuitBreaker) Allow(nowMs int64) bool {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.advanceStateLocked(nowMs)

	switch cb.state {
	case CircuitClosed:
		return true
	case CircuitHalfOpen:
		if cb.halfOpenInFlight < cb.cfg.HalfOpenMaxCalls {
			cb.halfOpenInFlight++
			return true
		}
		return false
	default:
		return false
	}
}

// RecordSuccess notifica sucesso de uma chamada permitida.
func (cb *CircuitBreaker) RecordSuccess(nowMs int64) {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.advanceStateLocked(nowMs)

	if cb.state == CircuitHalfOpen {
		if cb.halfOpenInFlight > 0 {
			cb.halfOpenInFlight--
		}
		cb.halfOpenSuccesses++
		if cb.halfOpenSuccesses >= cb.cfg.SuccessThreshold {
			cb.state = CircuitClosed
			cb.consecutiveFailures = 0
			cb.halfOpenSuccesses = 0
			cb.halfOpenInFlight = 0
		}
		return
	}
	cb.consecutiveFailures = 0
}

// RecordFailure notifica falha de uma chamada permitida, podendo abrir ou reabrir o circuito.
func (cb *CircuitBreaker) RecordFailure(nowMs int64) {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.advanceStateLocked(nowMs)

	if cb.state == CircuitHalfOpen {
		cb.state = CircuitOpen
		cb.openedAtMs = nowMs
		cb.halfOpenSuccesses = 0
		cb.halfOpenInFlight = 0
		return
	}

	cb.consecutiveFailures++
	if cb.consecutiveFailures >= cb.cfg.FailureThreshold {
		cb.state = CircuitOpen
		cb.openedAtMs = nowMs
	}
}

// Reset forca o retorno imediato ao estado fechado.
func (cb *CircuitBreaker) Reset() {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.state = CircuitClosed
	cb.consecutiveFailures = 0
	cb.halfOpenSuccesses = 0
	cb.halfOpenInFlight = 0
	cb.openedAtMs = 0
}

// BackoffConfig define os limites de atraso exponencial com Full Jitter (AWS Architecture Pattern).
type BackoffConfig struct {
	BaseDelayMs int64   // atraso inicial (default 100ms)
	MaxDelayMs  int64   // teto maximo (default 10000ms)
	Factor      float64 // multiplicador exponencial (default 2.0)
}

// ExponentialBackoff calcula atrasos de retry descorrelacionados evitando thundering herd.
type ExponentialBackoff struct {
	cfg BackoffConfig
}

func NewExponentialBackoff(cfg BackoffConfig) *ExponentialBackoff {
	if cfg.BaseDelayMs <= 0 {
		cfg.BaseDelayMs = 100
	}
	if cfg.MaxDelayMs < cfg.BaseDelayMs {
		cfg.MaxDelayMs = 10_000
	}
	if cfg.Factor <= 1.0 {
		cfg.Factor = 2.0
	}
	return &ExponentialBackoff{cfg: cfg}
}

// NextDelayMs retorna Full Jitter `rand * min(MaxDelayMs, BaseDelayMs * Factor^attempt)`.
// Aceita `rngFloat` opcional [0.0..1.0) para testes 100% deterministicos (FCIS).
func (b *ExponentialBackoff) NextDelayMs(attempt int, rngFloat func() float64) int64 {
	if attempt < 0 {
		attempt = 0
	}
	if attempt > 30 {
		attempt = 30
	}
	rawCap := float64(b.cfg.BaseDelayMs) * math.Pow(b.cfg.Factor, float64(attempt))
	capped := math.Min(float64(b.cfg.MaxDelayMs), rawCap)

	r := 0.5
	if rngFloat != nil {
		r = rngFloat()
		if r < 0 {
			r = 0
		} else if r > 1 {
			r = 1
		}
	} else {
		r = rand.Float64()
	}
	return int64(math.Round(r * capped))
}
