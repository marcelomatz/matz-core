package algorithms

import (
	"context"

	"github.com/marcelomatz/matz-core/flow"
)

type LockGuard = flow.LockGuard
type StripedLockManager = flow.StripedLockManager
type SagaStep[C any] = flow.SagaStep[C]
type CoalescedItem = flow.CoalescedItem
type WriteBehindCoalescer = flow.WriteBehindCoalescer
type Actor[S any, M any] = flow.Actor[S, M]
type EventEnvelope[P any] = flow.EventEnvelope[P]
type LocalEventBus[P any] = flow.LocalEventBus[P]

func NewLockManager(clockFn func() int64) *StripedLockManager {
	return flow.NewLockManager(clockFn)
}

func ExecuteSaga[C any](steps []SagaStep[C], ctx C) (ok bool, failedStep string, errReason string) {
	return flow.ExecuteSaga(steps, ctx)
}

func NewWriteBehindCoalescer(flushCallback func(batch []CoalescedItem)) *WriteBehindCoalescer {
	return flow.NewWriteBehindCoalescer(flushCallback)
}

func NewActor[S any, M any](initialState S, mailboxSize int, reducer func(state *S, msg M)) *Actor[S, M] {
	return flow.NewActor(initialState, mailboxSize, reducer)
}

func AskActor[S any, M any, R any](ctx context.Context, a *Actor[S, M], fn func(state *S) R) (R, error) {
	return flow.AskActor(ctx, a, fn)
}

func NewLocalEventBus[P any](historyCap int, workerCount int) *LocalEventBus[P] {
	return flow.NewLocalEventBus[P](historyCap, workerCount)
}
