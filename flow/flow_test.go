package flow

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/marcelomatz/matz-core/integrity"
)

func TestLocksSagaAndCoalescer(t *testing.T) {
	now := int64(1000)
	lm := NewLockManager(func() int64 { return now })
	lm.RegisterSession(7)

	g, err := lm.AcquireMulti([]string{"repo-b", "repo-a"}, 100, 7)
	if err != nil || !g.OK {
		t.Fatalf("AcquireMulti failed: %v", err)
	}
	g.Release()

	compensated := false
	ok, failedStep, _ := ExecuteSaga([]SagaStep[int]{
		{
			Name:       "step1",
			Action:     func(ctx int) (any, error) { return "ok1", nil },
			Compensate: func(ctx int, out any) { compensated = (out == "ok1") },
		},
		{
			Name:   "step2",
			Action: func(ctx int) (any, error) { return nil, errors.New("fail") },
		},
	}, 1)
	if ok || failedStep != "step2" || !compensated {
		t.Fatalf("saga compensation failed: ok=%v step=%s comp=%v", ok, failedStep, compensated)
	}

	flushedItems := 0
	coal := NewWriteBehindCoalescer(func(batch []CoalescedItem) {
		flushedItems = len(batch)
	})
	coal.MarkDirty("doc1", map[string]any{"v": 1})
	coal.MarkDirty("doc1", map[string]any{"v": 2})
	if coal.PendingCount() != 1 || coal.Flush() != 1 || flushedItems != 1 {
		t.Fatalf("unexpected coalescer flush")
	}
}

func TestGCRAAndTokenBucket(t *testing.T) {
	gcra := NewGCRA(100, 200)
	for i := 0; i < 3; i++ {
		if ok, _, _ := gcra.Allow("api", 1000, 1); !ok {
			t.Fatalf("expected burst allowed at %d", i)
		}
	}
	if ok, retry, viol := gcra.Allow("api", 1000, 1); ok || retry <= 0 || viol != 1 {
		t.Fatalf("expected rate limit rejection")
	}
	if gcra.Sweep(5000) != 1 {
		t.Fatalf("expected sweep removal")
	}

	tb := NewTokenBucket(5, 10) // 5 max, 10 tokens/sec (0.01/ms)
	if avail := tb.Available("user1", 1000); avail != 5 {
		t.Fatalf("expected 5 initial tokens, got %f", avail)
	}
	ok, rem, _ := tb.Allow("user1", 4, 1000)
	if !ok || rem != 1 {
		t.Fatalf("expected 1 remaining token, got %f", rem)
	}
	ok, _, waitMs := tb.Allow("user1", 3, 1000)
	if ok || waitMs != 200 {
		t.Fatalf("expected 200ms retry wait, got %d", waitMs)
	}
	// Apos 200ms recarrega +2 tokens -> total 3
	if ok, _, _ := tb.Allow("user1", 3, 1200); !ok {
		t.Fatalf("expected refill success after 200ms")
	}
	tb.Reset("user1")
	if tb.Available("user1", 1200) != 5 {
		t.Fatalf("expected full bucket after reset")
	}
}

func TestCircuitBreakerAndBackoff(t *testing.T) {
	cb := NewCircuitBreaker(CircuitBreakerConfig{
		FailureThreshold: 2,
		SuccessThreshold: 2,
		OpenCooldownMs:   500,
		HalfOpenMaxCalls: 1,
	})

	if !cb.Allow(100) {
		t.Fatalf("expected closed allow")
	}
	cb.RecordFailure(100)
	cb.RecordFailure(110)
	if cb.State(120) != CircuitOpen || cb.Allow(120) {
		t.Fatalf("expected circuit open")
	}

	// Apos cooldown (110 + 500 = 610), transita para HalfOpen permitindo 1 sonda
	if !cb.Allow(620) {
		t.Fatalf("expected half-open probe allowed")
	}
	if cb.Allow(621) {
		t.Fatalf("expected second concurrent half-open probe blocked")
	}
	cb.RecordSuccess(630)
	if !cb.Allow(640) {
		t.Fatalf("expected next half-open probe allowed")
	}
	cb.RecordSuccess(650)
	if cb.State(650) != CircuitClosed {
		t.Fatalf("expected circuit closed after 2 successes")
	}

	bo := NewExponentialBackoff(BackoffConfig{BaseDelayMs: 100, MaxDelayMs: 1000, Factor: 2})
	if d := bo.NextDelayMs(3, func() float64 { return 0.5 }); d != 400 { // 0.5 * min(1000, 800) = 400
		t.Fatalf("expected deterministic backoff 400ms, got %d", d)
	}
	if d := bo.NextDelayMs(10, func() float64 { return 1.0 }); d != 1000 {
		t.Fatalf("expected capped backoff 1000ms, got %d", d)
	}
}

func TestActorSingleWriterConcurrency(t *testing.T) {
	type counterState struct {
		total int
	}
	actor := NewActor(counterState{}, 128, func(st *counterState, delta int) {
		st.total += delta
	})

	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				_ = actor.Send(context.Background(), 1)
			}
		}()
	}
	wg.Wait()

	val, err := AskActor(context.Background(), actor, func(st *counterState) int {
		return st.total
	})
	if err != nil || val != 400 {
		t.Fatalf("expected actor total 400, got %d err=%v", val, err)
	}
	actor.Close()
	if err := actor.TrySend(1); !errors.Is(err, ErrActorClosed) {
		t.Fatalf("expected ErrActorClosed")
	}
}

func TestLocalEventBusWithForensicAndBridge(t *testing.T) {
	fc := integrity.NewForensicChain("BUS_TEST")
	var bridged atomic.Int32
	var received atomic.Int32

	bus := NewLocalEventBus[string](16, 2).
		WithForensicChain(fc, func(s string) string { return s }).
		WithBridgeEmitter(func(topic string, env EventEnvelope[string]) {
			bridged.Add(1)
		})

	bus.Subscribe("sub-doc", []string{"doc.saved"}, func(env EventEnvelope[string]) {
		if env.Payload == "hello" && env.ForensicHash != "" {
			received.Add(1)
		}
	})

	bus.Publish("doc.saved", "editor", "hello", 1000)
	bus.Publish("other.topic", "editor", "ignored", 2000)
	bus.Close()

	if received.Load() != 1 || bridged.Load() != 2 {
		t.Fatalf("unexpected bus counts: received=%d bridged=%d", received.Load(), bridged.Load())
	}
	if !fc.Verify() || fc.Sequence() != 2 {
		t.Fatalf("expected forensic chain verified with 2 events")
	}
	snap := bus.Snapshot([]string{"doc.saved"}, 5)
	if len(snap) != 1 || snap[0].Payload != "hello" {
		t.Fatalf("unexpected snapshot: %v", snap)
	}

	// Cobertura adicional de bordas (PurgeOwner, timeout lock, GCRA Reset, Circuit HalfOpen falha/Reset, Unsubscribe/Wildcard)
	clk := int64(100)
	lm2 := NewLockManager(func() int64 {
		clk += 50
		return clk
	})
	gHold, _ := lm2.Acquire("k", 200, 1)
	if _, err := lm2.Acquire("k", 60, 2); err == nil {
		t.Fatalf("expected lock timeout")
	}
	lm2.PurgeOwner(1)
	gHold.Release()

	gc := NewGCRA(50, 0)
	gc.Allow("x", 100, 0)
	gc.Reset("x")

	cb2 := NewCircuitBreaker(CircuitBreakerConfig{FailureThreshold: 1, OpenCooldownMs: 10})
	cb2.RecordFailure(10)
	cb2.Allow(30) // HalfOpen
	cb2.RecordFailure(31)
	if cb2.State(32) != CircuitOpen {
		t.Fatalf("expected reopen from half-open failure")
	}
	cb2.Reset()
	if cb2.State(33) != CircuitClosed {
		t.Fatalf("expected closed after reset")
	}

	bus2 := NewLocalEventBus[int](0, 0)
	wildCount := 0
	bus2.Subscribe("all", nil, func(env EventEnvelope[int]) { wildCount++ })
	bus2.Publish("t1", "sys", 42, 1)
	bus2.Unsubscribe("all")
	bus2.Close()
	bus2.Close()
	if wildCount != 1 || len(bus2.Snapshot(nil, 0)) != 1 {
		t.Fatalf("unexpected wildcard bus behavior")
	}
}
