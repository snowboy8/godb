package storage

import (
	"errors"
	"sync"
)

var errClosed = errors.New("storage closed")

type MemoryStorage struct {
	mu       sync.RWMutex
	snapshot *Snapshot
	closed   bool
}

func NewMemoryStorage() *MemoryStorage {
	return &MemoryStorage{}
}

func (s *MemoryStorage) Load() (*Snapshot, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.closed {
		return nil, errClosed
	}
	return cloneSnapshot(s.snapshot), nil
}

func (s *MemoryStorage) Save(snapshot *Snapshot) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return errClosed
	}
	s.snapshot = cloneSnapshot(snapshot)
	return nil
}

func (s *MemoryStorage) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.closed = true
	return nil
}
