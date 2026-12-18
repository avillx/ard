package todo

import (
	"ard/internal/session"
	"sync"
	"time"
)

const todoTTL = 1 * time.Hour

var _ Repo = (*InMemoryStore)(nil)

// InMemoryStore is a simple thread-safe in-memory Store.
type InMemoryStore struct {
	todos       map[session.ID][]Item
	cleanTimers map[session.ID]*time.Timer

	mu sync.Mutex
}

func NewInMemoryStore() *InMemoryStore {
	return &InMemoryStore{
		todos:       map[session.ID][]Item{},
		cleanTimers: map[session.ID]*time.Timer{},
	}
}

func (s *InMemoryStore) Get(sessID session.ID) ([]Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.touchTimer(sessID)

	items, found := s.todos[sessID]
	if !found {
		items = []Item{}
	}

	return items, nil
}

func (s *InMemoryStore) Save(sessID session.ID, items []Item) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.touchTimer(sessID)

	s.todos[sessID] = items
	return nil
}

func (s *InMemoryStore) touchTimer(sessID session.ID) {
	timer, ok := s.cleanTimers[sessID]
	if ok {
		timer.Reset(todoTTL)
		return
	}

	s.cleanTimers[sessID] = time.AfterFunc(todoTTL, func() {
		s.mu.Lock()
		defer s.mu.Unlock()

		delete(s.todos, sessID)

		if t, ok := s.cleanTimers[sessID]; ok {
			t.Stop()
			delete(s.cleanTimers, sessID)
		}
	})
}
