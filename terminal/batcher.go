package terminal

import (
	"strings"
	"sync"
	"time"
)

const defaultBatchMaxBytes = 64 * 1024

// outputBatcher agrupa saida de PTY em janelas curtas para reduzir chamadas IPC.
// Com window <= 0 cada Add e emitido imediatamente (comportamento legado).
// A ordem de emissao e preservada porque Flush e Add emitem sob o mesmo lock.
type outputBatcher struct {
	mu       sync.Mutex
	window   time.Duration
	maxBytes int
	buf      strings.Builder
	timer    *time.Timer
	emit     func(string)
}

func newOutputBatcher(window time.Duration, emit func(string)) *outputBatcher {
	return &outputBatcher{window: window, maxBytes: defaultBatchMaxBytes, emit: emit}
}

// Add enfileira um trecho de saida.
func (b *outputBatcher) Add(s string) {
	if s == "" {
		return
	}
	if b.window <= 0 {
		b.emit(s)
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf.WriteString(s)
	if b.buf.Len() >= b.maxBytes {
		b.flushLocked()
		return
	}
	if b.timer == nil {
		b.timer = time.AfterFunc(b.window, b.Flush)
	}
}

// Flush emite imediatamente tudo o que estiver pendente.
func (b *outputBatcher) Flush() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.flushLocked()
}

func (b *outputBatcher) flushLocked() {
	if b.timer != nil {
		b.timer.Stop()
		b.timer = nil
	}
	if b.buf.Len() == 0 {
		return
	}
	out := b.buf.String()
	b.buf.Reset()
	b.emit(out)
}
