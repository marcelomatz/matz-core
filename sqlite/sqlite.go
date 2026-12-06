package sqlite

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/marcelomatz/matz-core/ds"
	_ "modernc.org/sqlite"
)

// OpenWAL opens a pure-Go SQLite database at dbPath and configures it with
// WAL mode, NORMAL synchronous mode, a 5000ms busy timeout, and foreign keys enabled.
func OpenWAL(dbPath string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		return nil, fmt.Errorf("create db directory: %w", err)
	}

	dsn := fmt.Sprintf(
		"file:%s?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(ON)",
		filepath.ToSlash(dbPath),
	)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %s: %w", dbPath, err)
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping sqlite %s: %w", dbPath, err)
	}
	return db, nil
}

// BloomKeyGuard atua como pre-filtro probabilistico O(1) em memoria na frente de tabelas SQLite,
// descartando imediatamente leituras de chaves que definitivamente nao existem no banco.
type BloomKeyGuard struct {
	mu     sync.RWMutex
	filter *ds.BloomFilter
}

// NewBloomKeyGuard cria um guardiao de chaves baseado em ds.BloomFilter.
func NewBloomKeyGuard(expectedItems int, falsePositiveRate float64) *BloomKeyGuard {
	return &BloomKeyGuard{
		filter: ds.NewBloomFilter(expectedItems, falsePositiveRate),
	}
}

// RecordKey registra uma chave persistida no filtro Bloom.
func (g *BloomKeyGuard) RecordKey(key string) {
	g.mu.Lock()
	g.filter.Add(key)
	g.mu.Unlock()
}

// MayExist retorna false com certeza absoluta quando a chave nao foi registrada (evitando SELECT em disco).
func (g *BloomKeyGuard) MayExist(key string) bool {
	g.mu.RLock()
	ok := g.filter.MayContain(key)
	g.mu.RUnlock()
	return ok
}

// Reset limpa o filtro (por exemplo antes de reconstruir a partir de um scan inicial de chaves).
func (g *BloomKeyGuard) Reset() {
	g.mu.Lock()
	g.filter.Clear()
	g.mu.Unlock()
}
