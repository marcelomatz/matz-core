package algorithms

import "github.com/marcelomatz/matz-core/flow"

type GCRALimiter = flow.GCRALimiter
type TokenBucket = flow.TokenBucket
type CircuitState = flow.CircuitState
type CircuitBreakerConfig = flow.CircuitBreakerConfig
type CircuitBreaker = flow.CircuitBreaker
type BackoffConfig = flow.BackoffConfig
type ExponentialBackoff = flow.ExponentialBackoff

const (
	CircuitClosed   = flow.CircuitClosed
	CircuitOpen     = flow.CircuitOpen
	CircuitHalfOpen = flow.CircuitHalfOpen
)

func NewGCRA(emissionIntervalMs int64, burstToleranceMs int64) *GCRALimiter {
	return flow.NewGCRA(emissionIntervalMs, burstToleranceMs)
}

func NewTokenBucket(capacity float64, refillPerSec float64) *TokenBucket {
	return flow.NewTokenBucket(capacity, refillPerSec)
}

func NewCircuitBreaker(cfg CircuitBreakerConfig) *CircuitBreaker {
	return flow.NewCircuitBreaker(cfg)
}

func NewExponentialBackoff(cfg BackoffConfig) *ExponentialBackoff {
	return flow.NewExponentialBackoff(cfg)
}
