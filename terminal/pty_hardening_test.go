package terminal

import (
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestUTF8CarryJoinsSplitRunes(t *testing.T) {
	var d UTF8Carry
	euro := []byte("a€b") // 'a' + 3 bytes + 'b'
	// Corta no meio do caractere de 3 bytes.
	first := d.Decode(euro[:2])
	second := d.Decode(euro[2:])
	if first != "a" {
		t.Fatalf("first chunk should hold only complete runes, got %q", first)
	}
	if second != "€b" {
		t.Fatalf("second chunk should complete the rune, got %q", second)
	}
	if d.Flush() != "" {
		t.Fatal("nothing should remain pending")
	}
}

func TestUTF8CarryEveryCutPosition(t *testing.T) {
	src := "ola ção 世界 \U0001f600 fim"
	raw := []byte(src)
	for cut := 0; cut <= len(raw); cut++ {
		var d UTF8Carry
		got := d.Decode(raw[:cut]) + d.Decode(raw[cut:]) + d.Flush()
		if got != src {
			t.Fatalf("cut=%d: got %q want %q", cut, got, src)
		}
	}
}

func TestUTF8CarryInvalidBytesDoNotStick(t *testing.T) {
	var d UTF8Carry
	out := d.Decode([]byte{'x', 0xff, 'y'})
	if !strings.HasPrefix(out, "x") || !strings.HasSuffix(out, "y") {
		t.Fatalf("invalid byte must pass through, got %q", out)
	}
	if d.Flush() != "" {
		t.Fatal("invalid byte must not be retained")
	}
	if d.Decode(nil) != "" {
		t.Fatal("empty decode must be empty")
	}
	// Terminador incompleto e liberado por Flush.
	d.Decode([]byte{0xe2, 0x82})
	if d.Flush() == "" {
		t.Fatal("Flush must release an incomplete tail")
	}
}

func TestOutputBatcherImmediateWhenNoWindow(t *testing.T) {
	var got []string
	b := newOutputBatcher(0, func(s string) { got = append(got, s) })
	b.Add("a")
	b.Add("")
	b.Add("b")
	if len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("unexpected immediate emits: %v", got)
	}
}

func TestOutputBatcherCoalescesWithinWindow(t *testing.T) {
	var mu sync.Mutex
	var got []string
	b := newOutputBatcher(20*time.Millisecond, func(s string) {
		mu.Lock()
		got = append(got, s)
		mu.Unlock()
	})
	b.Add("he")
	b.Add("llo")
	time.Sleep(80 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 1 || got[0] != "hello" {
		t.Fatalf("expected a single coalesced emit, got %v", got)
	}
}

func TestOutputBatcherFlushAndMaxBytes(t *testing.T) {
	var got []string
	b := newOutputBatcher(time.Hour, func(s string) { got = append(got, s) })
	b.maxBytes = 4
	b.Add("ab")
	if len(got) != 0 {
		t.Fatal("must not emit before window or size limit")
	}
	b.Add("cdef") // ultrapassa maxBytes
	if len(got) != 1 || got[0] != "abcdef" {
		t.Fatalf("size limit must flush, got %v", got)
	}
	b.Add("z")
	b.Flush()
	b.Flush() // idempotente
	if len(got) != 2 || got[1] != "z" {
		t.Fatalf("explicit flush failed, got %v", got)
	}
}

func TestKillTreeNoopForInvalidPID(t *testing.T) {
	if err := KillTree(0); err != nil {
		t.Fatalf("pid 0 must be a no-op, got %v", err)
	}
}

func TestKillTreeTerminatesChildTree(t *testing.T) {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		// cmd cria um filho (ping) que sobreviveria a um Kill simples do pai.
		cmd = exec.Command("cmd", "/c", "ping -n 60 127.0.0.1 >nul")
	} else {
		cmd = exec.Command("sh", "-c", "sleep 60 & wait")
	}
	if err := cmd.Start(); err != nil {
		t.Skipf("cannot start helper process: %v", err)
	}
	waitErr := make(chan error, 1)
	go func() { waitErr <- cmd.Wait() }()

	time.Sleep(300 * time.Millisecond)
	if err := KillTree(cmd.Process.Pid); err != nil {
		t.Logf("KillTree returned %v", err)
	}
	select {
	case <-waitErr:
	case <-time.After(5 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("process tree was not terminated in time")
	}
}

type recorder struct {
	mu     sync.Mutex
	events []recEvent
}

type recEvent struct {
	name string
	data any
}

func (r *recorder) emit(name string, data any) {
	r.mu.Lock()
	r.events = append(r.events, recEvent{name, data})
	r.mu.Unlock()
}

func (r *recorder) snapshot() []recEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]recEvent(nil), r.events...)
}

func (r *recorder) waitFor(t *testing.T, d time.Duration, pred func([]recEvent) bool) []recEvent {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if ev := r.snapshot(); pred(ev) {
			return ev
		}
		time.Sleep(25 * time.Millisecond)
	}
	return r.snapshot()
}

func collectData(events []recEvent) (text string, names map[string]int) {
	names = map[string]int{}
	var sb strings.Builder
	for _, e := range events {
		names[strings.SplitN(e.name, ":", 2)[0]]++
		if e.name == "terminal:data" {
			if m, ok := e.data.(map[string]string); ok {
				sb.WriteString(m["data"])
			}
		}
	}
	return sb.String(), names
}

func windowsOnly(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "windows" {
		t.Skip("integration test uses cmd.exe")
	}
}

func TestManagerUnifiedEventsAndExitCode(t *testing.T) {
	windowsOnly(t)
	rec := &recorder{}
	m := NewManagerWithOptions(rec.emit, Options{Unified: true, BatchWindow: 8 * time.Millisecond})
	defer m.CloseAll()

	id, err := m.CreateSession("cmd.exe", "", 100, 30)
	if err != nil {
		t.Skipf("cannot create ConPTY session: %v", err)
	}
	if err := m.Write(id, "echo localterm_ok\r\nexit 7\r\n"); err != nil {
		t.Fatalf("write: %v", err)
	}
	events := rec.waitFor(t, 10*time.Second, func(ev []recEvent) bool {
		for _, e := range ev {
			if e.name == "terminal:exit" {
				return true
			}
		}
		return false
	})

	text, names := collectData(events)
	if !strings.Contains(text, "localterm_ok") {
		t.Fatalf("expected shell output in terminal:data, got %q", text)
	}
	if names["terminal-output"] != 0 || names["terminal-exit"] != 0 {
		t.Fatalf("unified mode must not emit legacy events: %v", names)
	}
	var exit map[string]string
	for _, e := range events {
		if e.name == "terminal:exit" {
			exit, _ = e.data.(map[string]string)
		}
	}
	if exit == nil {
		t.Fatal("terminal:exit was not emitted")
	}
	if exit["exitCode"] != "7" {
		t.Fatalf("expected exitCode 7, got %q (payload %v)", exit["exitCode"], exit)
	}
}

func TestManagerLegacyModeEmitsBothEvents(t *testing.T) {
	windowsOnly(t)
	rec := &recorder{}
	m := NewManager(rec.emit)
	defer m.CloseAll()

	id, err := m.CreateSession("cmd.exe", "", 100, 30)
	if err != nil {
		t.Skipf("cannot create ConPTY session: %v", err)
	}
	_ = m.Write(id, "echo legacy_ok\r\n")
	events := rec.waitFor(t, 10*time.Second, func(ev []recEvent) bool {
		txt, _ := collectData(ev)
		return strings.Contains(txt, "legacy_ok")
	})
	_, names := collectData(events)
	if names["terminal-output"] == 0 || names["terminal"] == 0 {
		t.Fatalf("legacy mode must keep both event families: %v", names)
	}
	if err := m.CloseSession(id); err != nil {
		t.Logf("close: %v", err)
	}
	if m.Count() != 0 {
		t.Fatalf("session must be removed after close, count=%d", m.Count())
	}
}
