package repository

import (
	"sync"

	"gorm.io/gorm"
)

type DatabaseGate struct {
	mu        sync.RWMutex
	restoreMu sync.Mutex
}

func (g *DatabaseGate) TryAcquire() bool {
	return g.mu.TryRLock()
}

func (g *DatabaseGate) Release() {
	g.mu.RUnlock()
}

func (g *DatabaseGate) AcquireRestore() func() {
	g.restoreMu.Lock()
	g.mu.Lock()
	return func() {
		g.mu.Unlock()
		g.restoreMu.Unlock()
	}
}

type Repository struct {
	DB   *gorm.DB
	Gate *DatabaseGate
}

func New(db *gorm.DB) *Repository {
	return &Repository{DB: db, Gate: &DatabaseGate{}}
}
