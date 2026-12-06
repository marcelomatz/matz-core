package terminal

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/aymanbagabas/go-pty"
	"github.com/google/uuid"
)

const (
	MaxWriteBytes = 64 * 1024 // 64 KiB cap for PTY stdin writes
	MinCols       = 2
	MaxCols       = 1024
	MinRows       = 1
	MaxRows       = 512
)

// EventEmitter is a callback invoked whenever a terminal session emits output or exits.
type EventEmitter func(eventName string, data any)

type ptySession struct {
	id     string
	shell  string
	cwd    string
	ptm    pty.Pty
	cmd    *pty.Cmd
	pid    int
	closed atomic.Bool

	// exitCode e preenchido por watchExit quando o processo termina (-1 = desconhecido).
	exitCode atomic.Int32
}

// Manager manages concurrent PTY sessions across MyTerm, Heapi, and byCode.
type Manager struct {
	mu       sync.RWMutex
	sessions map[string]*ptySession
	emit     EventEmitter
	opts     Options
}

// Options configura comportamentos opcionais e aditivos do Manager.
// O valor zero preserva o comportamento historico (dois eventos por chunk, sem batching).
type Options struct {
	// Unified emite somente "terminal:data" e "terminal:exit" (sem os eventos
	// legados "terminal-output:<id>" e "terminal-exit:<id>").
	Unified bool
	// BatchWindow agrupa a saida de cada sessao nesta janela antes de emitir
	// (ex.: 8ms). Zero emite imediatamente a cada leitura.
	BatchWindow time.Duration
}

// NewManager creates a new cross-platform PTY session manager.
func NewManager(emitter EventEmitter) *Manager {
	return &Manager{
		sessions: make(map[string]*ptySession),
		emit:     emitter,
	}
}

// NewManagerWithOptions cria um Manager com Options explicitas.
func NewManagerWithOptions(emitter EventEmitter, opts Options) *Manager {
	m := NewManager(emitter)
	m.opts = opts
	return m
}

// SetEmitter sets or updates the event emitter callback.
func (m *Manager) SetEmitter(emitter EventEmitter) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.emit = emitter
}

func (m *Manager) emitEvent(name string, data any) {
	m.mu.RLock()
	emit := m.emit
	m.mu.RUnlock()
	if emit != nil {
		emit(name, data)
	}
}

// CreateSession starts a new PTY session with an auto-generated UUID and returns its ID.
func (m *Manager) CreateSession(shell, cwd string, cols, rows int) (string, error) {
	return m.CreateSessionWithEnv(shell, cwd, cols, rows, nil)
}

// CreateSessionWithEnv starts a new PTY session injecting ephemeral extraEnv variables into the child process.
func (m *Manager) CreateSessionWithEnv(shell, cwd string, cols, rows int, extraEnv map[string]string) (string, error) {
	id := uuid.New().String()
	if err := m.StartSessionWithEnv(id, shell, cwd, cols, rows, extraEnv); err != nil {
		return "", err
	}
	return id, nil
}

// StartSession starts a PTY session with an explicit session ID.
func (m *Manager) StartSession(sessionID, shell, cwd string, cols, rows int) error {
	return m.StartSessionWithEnv(sessionID, shell, cwd, cols, rows, nil)
}

// StartSessionWithEnv starts a PTY session with an explicit session ID and optional in-memory Vault environment variables.
func (m *Manager) StartSessionWithEnv(sessionID, shell, cwd string, cols, rows int, extraEnv map[string]string) error {
	if !IsAllowedShell(shell) {
		return fmt.Errorf("rejected unknown shell %q", shell)
	}
	if shell == "" {
		shell = BestShell()
	}

	m.mu.Lock()
	if old, exists := m.sessions[sessionID]; exists {
		old.closed.Store(true)
		_ = KillTree(old.pid)
		_ = old.ptm.Close()
		delete(m.sessions, sessionID)
	}
	m.mu.Unlock()

	ptm, err := pty.New()
	if err != nil {
		return fmt.Errorf("pty.New: %w", err)
	}

	cols = clamp(cols, MinCols, MaxCols, 100)
	rows = clamp(rows, MinRows, MaxRows, 30)
	_ = ptm.Resize(cols, rows)

	args := ShellArgs(shell)
	if absShell, err := exec.LookPath(shell); err == nil {
		shell = absShell
	}

	cmd := ptm.Command(shell, args...)
	envSlice := append(os.Environ(), "TERM=xterm-256color", "COLORTERM=truecolor")
	for k, v := range extraEnv {
		if strings.TrimSpace(k) != "" {
			envSlice = append(envSlice, k+"="+v)
		}
	}
	cmd.Env = envSlice

	resolvedCwd := resolveCwd(cwd)
	if resolvedCwd != "" {
		cmd.Dir = resolvedCwd
	}

	if err := cmd.Start(); err != nil {
		_ = ptm.Close()
		return fmt.Errorf("cmd.Start (%s): %w", shell, err)
	}

	sess := &ptySession{
		id:    sessionID,
		shell: shell,
		cwd:   resolvedCwd,
		ptm:   ptm,
		cmd:   cmd,
	}
	if cmd.Process != nil {
		sess.pid = cmd.Process.Pid
	}

	m.mu.Lock()
	m.sessions[sessionID] = sess
	m.mu.Unlock()

	sess.exitCode.Store(-1)
	go m.watchExit(sess)
	go m.pumpOutput(sess)

	return nil
}

// pumpOutput le o PTY, decodifica UTF-8 preservando fronteiras, agrupa a saida
// e emite eventos. Ao terminar, publica o evento de saida com o codigo de retorno.
func (m *Manager) pumpOutput(sess *ptySession) {
	sessionID := sess.id
	emitChunk := func(chunk string) {
		if !m.opts.Unified {
			m.emitEvent("terminal-output:"+sessionID, chunk)
		}
		m.emitEvent("terminal:data", map[string]string{
			"sessionID": sessionID,
			"data":      chunk,
		})
	}
	batch := newOutputBatcher(m.opts.BatchWindow, emitChunk)
	var dec UTF8Carry
	buf := make([]byte, 32768)
	for {
		n, readErr := sess.ptm.Read(buf)
		if n > 0 {
			batch.Add(dec.Decode(buf[:n]))
		}
		if readErr != nil {
			batch.Add(dec.Flush())
			batch.Flush()
			if !sess.closed.Load() {
				exitMsg := ""
				if readErr != io.EOF {
					exitMsg = readErr.Error()
				}
				code := int(sess.exitCode.Load())
				if !m.opts.Unified {
					m.emitEvent("terminal-exit:"+sessionID, exitMsg)
				}
				m.emitEvent("terminal:exit", map[string]string{
					"sessionID": sessionID,
					"error":     exitMsg,
					"exitCode":  strconv.Itoa(code),
				})
			}
			m.mu.Lock()
			if cur, ok := m.sessions[sessionID]; ok && cur == sess {
				delete(m.sessions, sessionID)
			}
			m.mu.Unlock()
			return
		}
	}
}

// exitDrainDelay da tempo para a saida residual do processo ser lida antes de
// fechar o pseudo-console (no ConPTY o pipe de leitura so fecha com o PTY).
const exitDrainDelay = 150 * time.Millisecond

// watchExit aguarda o fim natural do processo, registra o codigo de saida e
// fecha o PTY para destravar a leitura. Sem isso, no Windows o leitor nunca
// recebe EOF quando o shell encerra por conta propria (ex.: "exit").
func (m *Manager) watchExit(sess *ptySession) {
	if sess.cmd == nil {
		return
	}
	_ = sess.cmd.Wait()
	if sess.cmd.ProcessState != nil {
		sess.exitCode.Store(int32(sess.cmd.ProcessState.ExitCode()))
	}
	if sess.closed.Load() {
		return
	}
	time.Sleep(exitDrainDelay)
	_ = sess.ptm.Close()
}

// Write sends input keystrokes to the PTY session.
func (m *Manager) Write(sessionID, data string) error {
	if len(data) > MaxWriteBytes {
		return fmt.Errorf("payload too large (%d bytes, max %d)", len(data), MaxWriteBytes)
	}
	m.mu.RLock()
	sess, ok := m.sessions[sessionID]
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("session %s not found", sessionID)
	}
	_, err := sess.ptm.Write([]byte(data))
	return err
}

// Resize updates the dimensions of the PTY session.
func (m *Manager) Resize(sessionID string, cols, rows int) error {
	cols = clamp(cols, MinCols, MaxCols, 80)
	rows = clamp(rows, MinRows, MaxRows, 24)
	m.mu.RLock()
	sess, ok := m.sessions[sessionID]
	m.mu.RUnlock()
	if !ok {
		return nil
	}
	return sess.ptm.Resize(cols, rows)
}

// CloseSession closes a specific PTY session.
func (m *Manager) CloseSession(sessionID string) error {
	m.mu.Lock()
	sess, ok := m.sessions[sessionID]
	if ok {
		delete(m.sessions, sessionID)
	}
	m.mu.Unlock()
	if !ok {
		return nil
	}
	sess.closed.Store(true)
	_ = KillTree(sess.pid)
	err := sess.ptm.Close()
	if !m.opts.Unified {
		m.emitEvent("terminal-exit:"+sessionID, "")
	}
	return err
}

// CloseAll terminates all active PTY sessions.
func (m *Manager) CloseAll() {
	m.mu.Lock()
	all := make([]*ptySession, 0, len(m.sessions))
	for _, s := range m.sessions {
		all = append(all, s)
	}
	m.sessions = make(map[string]*ptySession)
	m.mu.Unlock()

	for _, s := range all {
		s.closed.Store(true)
		_ = KillTree(s.pid)
		_ = s.ptm.Close()
	}
}

// Count returns the number of active PTY sessions.
func (m *Manager) Count() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.sessions)
}

func clamp(val, minVal, maxVal, fallback int) int {
	if val <= 0 {
		return fallback
	}
	if val < minVal {
		return minVal
	}
	if val > maxVal {
		return maxVal
	}
	return val
}

func resolveCwd(cwd string) string {
	cwd = strings.TrimSpace(cwd)
	if strings.HasPrefix(cwd, "~") {
		if home, err := os.UserHomeDir(); err == nil {
			if cwd == "~" {
				return home
			}
			if len(cwd) > 1 && (cwd[1] == '/' || cwd[1] == '\\') {
				return filepath.Join(home, cwd[2:])
			}
		}
	}
	if cwd == "" {
		if home, err := os.UserHomeDir(); err == nil {
			return home
		}
	}
	return cwd
}

// Pid devolve o PID do processo do shell da sessao (aditivo; usado para ler o diretorio atual do processo).
func (m *Manager) Pid(sessionID string) (int, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	sess, ok := m.sessions[sessionID]
	if !ok || sess.pid == 0 {
		return 0, false
	}
	return sess.pid, true
}
