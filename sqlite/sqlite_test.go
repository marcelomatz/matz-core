package sqlite

import (
	"path/filepath"
	"testing"
)

func TestOpenWALAndBloomKeyGuard(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "vault.db")
	db, err := OpenWAL(dbPath)
	if err != nil {
		t.Fatalf("OpenWAL failed: %v", err)
	}
	defer db.Close()

	guard := NewBloomKeyGuard(500, 0.01)
	if guard.MayExist("doc:missing") {
		t.Fatalf("expected missing key false before insert")
	}
	guard.RecordKey("doc:1")
	if !guard.MayExist("doc:1") {
		t.Fatalf("expected recorded key true")
	}
	guard.Reset()
	if guard.MayExist("doc:1") {
		t.Fatalf("expected false after reset")
	}
}
