package terminal

import (
	"os"
	"strings"
	"testing"
)

func TestClampBounds(t *testing.T) {
	cases := []struct{ in, min, max, fb, want int }{
		{0, 2, 10, 5, 5}, {-3, 2, 10, 5, 5}, {1, 2, 10, 5, 2}, {50, 2, 10, 5, 10}, {7, 2, 10, 5, 7},
	}
	for _, c := range cases {
		if got := clamp(c.in, c.min, c.max, c.fb); got != c.want {
			t.Fatalf("clamp(%d)=%d want %d", c.in, got, c.want)
		}
	}
}

func TestResolveCwd(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		t.Skip("no home dir")
	}
	if resolveCwd("") != home || resolveCwd("~") != home {
		t.Fatal("empty and ~ must resolve to home")
	}
	if got := resolveCwd("~/x"); !strings.HasPrefix(got, home) {
		t.Fatalf("~/x must live under home, got %q", got)
	}
	if resolveCwd("  C:\tmp ") != "C:\tmp" {
		t.Fatal("explicit cwd must be trimmed and kept")
	}
}

func TestManagerRejectsInvalidInput(t *testing.T) {
	m := NewManager(nil)
	defer m.CloseAll()
	if _, err := m.CreateSession("definitely-not-a-shell-xyz", "", 80, 24); err == nil {
		t.Fatal("unknown shell must be rejected")
	}
	if err := m.Write("missing", strings.Repeat("x", MaxWriteBytes+1)); err == nil {
		t.Fatal("oversized write must fail")
	}
	if err := m.Write("missing", "x"); err == nil {
		t.Fatal("write to unknown session must fail")
	}
	if err := m.Resize("missing", 80, 24); err != nil {
		t.Fatalf("resize of unknown session is a no-op, got %v", err)
	}
	if err := m.CloseSession("missing"); err != nil {
		t.Fatalf("closing unknown session is a no-op, got %v", err)
	}
	if m.Count() != 0 {
		t.Fatal("no sessions expected")
	}
	m.SetEmitter(func(string, any) {})
}
