//go:build windows

package terminal

import (
	"context"
	"os/exec"
	"strconv"
	"syscall"
	"time"
)

// KillTree encerra o processo e toda a sua arvore de descendentes (taskkill /F /T).
func KillTree(pid int) error {
	if pid <= 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "taskkill", "/F", "/T", "/PID", strconv.Itoa(pid))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return cmd.Run()
}
