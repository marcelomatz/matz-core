package flow

import (
	"context"
	"errors"
	"sync"
)

var (
	ErrActorClosed      = errors.New("actor_closed")
	ErrActorMailboxFull = errors.New("actor_mailbox_full")
)

type actorEnvelope[S any, M any] struct {
	isQuery bool
	msg     M
	queryFn func(state *S)
}

// Actor implementa o modelo de atores CSP idiomatico em Go: uma unica goroutine e dona exclusiva
// do estado `S`, eliminando `sync.Mutex` compartilhado, deadlocks e timeouts em subsistemas isolados.
type Actor[S any, M any] struct {
	mailbox chan actorEnvelope[S, M]
	stopCh  chan struct{}
	doneCh  chan struct{}
	closeMu sync.RWMutex
	closed  bool
}

// NewActor inicia uma goroutine single-writer com mailbox limitada.
func NewActor[S any, M any](initialState S, mailboxSize int, reducer func(state *S, msg M)) *Actor[S, M] {
	if mailboxSize <= 0 {
		mailboxSize = 64
	}
	a := &Actor[S, M]{
		mailbox: make(chan actorEnvelope[S, M], mailboxSize),
		stopCh:  make(chan struct{}),
		doneCh:  make(chan struct{}),
	}
	go func() {
		defer close(a.doneCh)
		state := initialState
		for {
			select {
			case env, ok := <-a.mailbox:
				if !ok {
					return
				}
				if env.isQuery {
					if env.queryFn != nil {
						env.queryFn(&state)
					}
				} else if reducer != nil {
					reducer(&state, env.msg)
				}
			case <-a.stopCh:
				// Drena mensagens ja aceitas na fila antes de encerrar
				for {
					select {
					case env := <-a.mailbox:
						if env.isQuery {
							if env.queryFn != nil {
								env.queryFn(&state)
							}
						} else if reducer != nil {
							reducer(&state, env.msg)
						}
					default:
						return
					}
				}
			}
		}
	}()
	return a
}

// Pending retorna o numero atual de mensagens aguardando processamento na mailbox.
func (a *Actor[S, M]) Pending() int {
	return len(a.mailbox)
}

// TrySend envia uma mensagem sem bloquear; retorna ErrActorMailboxFull se a fila estiver cheia.
func (a *Actor[S, M]) TrySend(msg M) error {
	a.closeMu.RLock()
	defer a.closeMu.RUnlock()
	if a.closed {
		return ErrActorClosed
	}
	select {
	case a.mailbox <- actorEnvelope[S, M]{msg: msg}:
		return nil
	default:
		return ErrActorMailboxFull
	}
}

// Send envia uma mensagem respeitando o cancelamento do contexto.
func (a *Actor[S, M]) Send(ctx context.Context, msg M) error {
	a.closeMu.RLock()
	defer a.closeMu.RUnlock()
	if a.closed {
		return ErrActorClosed
	}
	select {
	case a.mailbox <- actorEnvelope[S, M]{msg: msg}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Close encerra o ator de forma deterministica aguardando o escoamento das mensagens pendentes.
func (a *Actor[S, M]) Close() {
	a.closeMu.Lock()
	if a.closed {
		a.closeMu.Unlock()
		<-a.doneCh
		return
	}
	a.closed = true
	close(a.stopCh)
	a.closeMu.Unlock()
	<-a.doneCh
}

// AskActor executa uma funcao sincrona dentro da goroutine dona do estado `S` e devolve o resultado tipado `R`.
func AskActor[S any, M any, R any](ctx context.Context, a *Actor[S, M], fn func(state *S) R) (R, error) {
	var zero R
	a.closeMu.RLock()
	if a.closed {
		a.closeMu.RUnlock()
		return zero, ErrActorClosed
	}
	replyCh := make(chan R, 1)
	env := actorEnvelope[S, M]{
		isQuery: true,
		queryFn: func(s *S) {
			replyCh <- fn(s)
		},
	}
	select {
	case a.mailbox <- env:
		a.closeMu.RUnlock()
	case <-ctx.Done():
		a.closeMu.RUnlock()
		return zero, ctx.Err()
	}

	select {
	case res := <-replyCh:
		return res, nil
	case <-a.doneCh:
		select {
		case res := <-replyCh:
			return res, nil
		default:
			return zero, ErrActorClosed
		}
	case <-ctx.Done():
		return zero, ctx.Err()
	}
}
