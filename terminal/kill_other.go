//go:build !windows

package terminal

import (
	"os"
	"syscall"
)

// KillTree encerra o grupo de processos da sessao (o PTY cria uma nova sessao,
// entao o PID do shell e tambem o PGID) e cai para Kill direto se necessario.
func KillTree(pid int) error {
	if pid <= 0 {
		return nil
	}
	if err := syscall.Kill(-pid, syscall.SIGKILL); err == nil {
		return nil
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return p.Kill()
}
