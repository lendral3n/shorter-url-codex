package store

import (
	"errors"
	"sync"
	"time"
)

// ErrCodeExists is returned when attempting to create a record with a duplicate code.
var ErrCodeExists = errors.New("code already exists")

// Link represents a shortened URL entry.
type Link struct {
	Code         string
	Target       string
	CreatedAt    time.Time
	ExpireAt     *time.Time
	HitsTotal    int64
	LastAccessAt *time.Time
	HitsPerDay   map[string]int64
}

// MemoryStore represents the in-memory persistence layer.
type MemoryStore struct {
	mu   sync.RWMutex
	data map[string]Link
}

// NewMemoryStore constructs a memory-backed store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		data: make(map[string]Link),
	}
}

// Create inserts a new link if the code is unique.
func (s *MemoryStore) Create(link Link) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.data[link.Code]; exists {
		return ErrCodeExists
	}

	if link.HitsPerDay == nil {
		link.HitsPerDay = make(map[string]int64)
	}

	s.data[link.Code] = link
	return nil
}

// Get returns a link by code without modifying hit counters.
func (s *MemoryStore) Get(code string) (Link, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	link, ok := s.data[code]
	return link, ok
}

// Hit increments the hit counters for a link and returns the updated value.
func (s *MemoryStore) Hit(code string, at time.Time) (Link, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	link, ok := s.data[code]
	if !ok {
		return Link{}, false
	}

	if link.HitsPerDay == nil {
		link.HitsPerDay = make(map[string]int64)
	}

	ts := at.UTC()
	day := ts.Format("2006-01-02")

	link.HitsTotal++
	link.HitsPerDay[day]++
	link.LastAccessAt = &ts

	s.data[code] = link
	return link, true
}

// Delete removes a link by code.
func (s *MemoryStore) Delete(code string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.data[code]; !ok {
		return false
	}

	delete(s.data, code)
	return true
}

// List returns a snapshot of all stored links.
func (s *MemoryStore) List() []Link {
	s.mu.RLock()
	defer s.mu.RUnlock()

	links := make([]Link, 0, len(s.data))
	for _, link := range s.data {
		links = append(links, link)
	}
	return links
}
