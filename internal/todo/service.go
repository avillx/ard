package todo

import (
	"ard/internal/session"
	"errors"
	"fmt"
	"sync"
)

type Status string

const (
	Pending    Status = "pending"
	InProgress Status = "in_progress"
	Done       Status = "done"
	Declined   Status = "declined"
)

var (
	ErrTodoItemNotExist = errors.New("todo item is not exist")
	ErrUnknownStatus    = errors.New("status is unknown")
)

type Item struct {
	ID     int
	Title  string
	Status Status
}

type Repo interface {
	Get(session.ID) ([]Item, error)
	Save(session.ID, []Item) error
}

type Service struct {
	repo Repo

	mu sync.Mutex
}

func NewService(repo Repo) *Service {
	return &Service{repo: repo}
}

func (s *Service) Add(sessID session.ID, titles ...string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	items, err := s.repo.Get(sessID)
	if err != nil {
		return err
	}

	for _, t := range titles {
		items = append(items, Item{
			ID:     len(items),
			Status: Pending,
			Title:  t,
		})
	}

	return s.repo.Save(sessID, items)
}

func (s *Service) Update(sessID session.ID, todoID int, status Status) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !isValidStatus(status) {
		return ErrUnknownStatus
	}

	items, err := s.repo.Get(sessID)
	if err != nil {
		return err
	}

	if len(items) <= todoID || todoID < 0 {
		return fmt.Errorf("ID %d: %w", todoID, ErrTodoItemNotExist)
	}

	items[todoID].Status = status

	return s.repo.Save(sessID, items)
}

func (s *Service) List(sessID session.ID) ([]Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.repo.Get(sessID)
}

func (s *Service) UnsolovedTODOsList(sessID session.ID) ([]Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	todos, err := s.repo.Get(sessID)
	if err != nil {
		return nil, err
	}

	unsolovedTodos := []Item{}
	for _, item := range todos {
		if item.Status != Done && item.Status != Declined {
			unsolovedTodos = append(unsolovedTodos, item)
		}
	}

	return unsolovedTodos, nil
}

func isValidStatus(s Status) bool {
	return s == Pending || s == Declined || s == Done || s == InProgress
}
