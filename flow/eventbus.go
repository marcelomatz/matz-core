package flow

import (
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/marcelomatz/matz-core/ds"
	"github.com/marcelomatz/matz-core/integrity"
)

// EventEnvelope representa um evento imutavel publicado no barramento local CQRS.
type EventEnvelope[P any] struct {
	Sequence     uint64 `json:"sequence"`
	Topic        string `json:"topic"`
	ActorID      string `json:"actorId"`
	TimestampUs  int64  `json:"timestampUs"`
	ForensicHash string `json:"forensicHash,omitempty"`
	Payload      P      `json:"payload"`
}

type eventSubscriber[P any] struct {
	id      string
	topics  map[string]struct{} // vazio = recebe todos os topicos
	handler func(EventEnvelope[P])
}

type dispatchTask[P any] struct {
	handler func(EventEnvelope[P])
	env     EventEnvelope[P]
}

// LocalEventBus implementa o barramento CQRS + Event-Driven Local em memoria com:
// - Historico circular O(1) via ds.RingBuffer
// - Pool fixo de workers (eliminando goroutine leaks a cada Publish)
// - Integracao opcional com integrity.ForensicChain e ponte de eventos Wails v3
type LocalEventBus[P any] struct {
	mu           sync.RWMutex
	seq          atomic.Uint64
	subscribers  map[string]*eventSubscriber[P]
	history      *ds.RingBuffer[EventEnvelope[P]]
	forensic     *integrity.ForensicChain
	serializeFn  func(P) string
	bridgeEmitFn func(topic string, env EventEnvelope[P])
	taskQueue    chan dispatchTask[P]
	workerWG     sync.WaitGroup
	closed       bool
}

// NewLocalEventBus cria um barramento local com capacidade de historico `historyCap` e `workerCount` despachantes.
func NewLocalEventBus[P any](historyCap int, workerCount int) *LocalEventBus[P] {
	if historyCap <= 0 {
		historyCap = 128
	}
	if workerCount <= 0 {
		workerCount = 2
	}
	bus := &LocalEventBus[P]{
		subscribers: make(map[string]*eventSubscriber[P]),
		history:     ds.NewRingBuffer[EventEnvelope[P]](historyCap),
		taskQueue:   make(chan dispatchTask[P], historyCap*4),
	}
	for i := 0; i < workerCount; i++ {
		bus.workerWG.Add(1)
		go func() {
			defer bus.workerWG.Done()
			for task := range bus.taskQueue {
				if task.handler != nil {
					task.handler(task.env)
				}
			}
		}()
	}
	return bus
}

// WithForensicChain acopla auditoria SHA-256 automatica para cada evento publicado.
func (b *LocalEventBus[P]) WithForensicChain(fc *integrity.ForensicChain, serializeFn func(P) string) *LocalEventBus[P] {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.forensic = fc
	b.serializeFn = serializeFn
	return b
}

// WithBridgeEmitter acopla uma ponte de projecao reativa (ex.: Wails EventsEmit) disparada a cada evento.
func (b *LocalEventBus[P]) WithBridgeEmitter(emitFn func(topic string, env EventEnvelope[P])) *LocalEventBus[P] {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.bridgeEmitFn = emitFn
	return b
}

// Subscribe registra um assinante para uma lista de topicos (ou todos os topicos se `topics` for vazio).
func (b *LocalEventBus[P]) Subscribe(id string, topics []string, handler func(EventEnvelope[P])) {
	b.mu.Lock()
	defer b.mu.Unlock()
	sub := &eventSubscriber[P]{
		id:      id,
		handler: handler,
	}
	if len(topics) > 0 {
		sub.topics = make(map[string]struct{}, len(topics))
		for _, t := range topics {
			sub.topics[t] = struct{}{}
		}
	}
	b.subscribers[id] = sub
}

// Unsubscribe remove um assinante pelo ID.
func (b *LocalEventBus[P]) Unsubscribe(id string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.subscribers, id)
}

// Publish grava o evento no RingBuffer, encadeia opcionalmente na ForensicChain e despacha aos assinantes.
func (b *LocalEventBus[P]) Publish(topic, actorID string, payload P, timestampUs int64) EventEnvelope[P] {
	seq := b.seq.Add(1)
	env := EventEnvelope[P]{
		Sequence:    seq,
		Topic:       topic,
		ActorID:     actorID,
		TimestampUs: timestampUs,
		Payload:     payload,
	}

	b.mu.Lock()
	if b.forensic != nil {
		canonical := fmt.Sprintf("%v", payload)
		if b.serializeFn != nil {
			canonical = b.serializeFn(payload)
		}
		hash, _, _ := b.forensic.Append(timestampUs, "eventbus", actorID, topic, canonical)
		env.ForensicHash = hash
	}
	b.history.Push(env)

	var targets []func(EventEnvelope[P])
	for _, sub := range b.subscribers {
		if len(sub.topics) == 0 {
			targets = append(targets, sub.handler)
		} else if _, ok := sub.topics[topic]; ok {
			targets = append(targets, sub.handler)
		}
	}
	bridge := b.bridgeEmitFn
	closed := b.closed
	b.mu.Unlock()

	if bridge != nil {
		bridge(topic, env)
	}

	if !closed {
		for _, h := range targets {
			select {
			case b.taskQueue <- dispatchTask[P]{handler: h, env: env}:
			default:
				// Se o pool estiver saturado, executa inline preservando entrega sem vazar goroutines
				h(env)
			}
		}
	}
	return env
}

// Snapshot retorna ate `limit` eventos recentes filtrados por `topics` (em ordem do mais recente ao mais antigo).
func (b *LocalEventBus[P]) Snapshot(topics []string, limit int) []EventEnvelope[P] {
	b.mu.RLock()
	all := b.history.ToSlice()
	b.mu.RUnlock()

	if limit <= 0 || limit > len(all) {
		limit = len(all)
	}
	var topicFilter map[string]struct{}
	if len(topics) > 0 {
		topicFilter = make(map[string]struct{}, len(topics))
		for _, t := range topics {
			topicFilter[t] = struct{}{}
		}
	}

	out := make([]EventEnvelope[P], 0, limit)
	for i := len(all) - 1; i >= 0 && len(out) < limit; i-- {
		ev := all[i]
		if topicFilter != nil {
			if _, ok := topicFilter[ev.Topic]; !ok {
				continue
			}
		}
		out = append(out, ev)
	}
	return out
}

// Close encerra o pool de workers aguardando a conclusao das entregas em curso.
func (b *LocalEventBus[P]) Close() {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		b.workerWG.Wait()
		return
	}
	b.closed = true
	close(b.taskQueue)
	b.mu.Unlock()
	b.workerWG.Wait()
}
