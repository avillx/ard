package todo

import (
	"ard/internal/session"
	"errors"
	"fmt"
	"strconv"
	"strings"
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

func (s *Service) UnresolvedTODOsList(sessID session.ID) ([]Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	todos, err := s.repo.Get(sessID)
	if err != nil {
		return nil, err
	}

	unresolvedTodos := []Item{}
	for _, item := range todos {
		if item.Status != Done && item.Status != Declined {
			unresolvedTodos = append(unresolvedTodos, item)
		}
	}

	return unresolvedTodos, nil
}

func isValidStatus(s Status) bool {
	return s == Pending || s == Declined || s == Done || s == InProgress
}

func RepresentItemsList(items []Item) string {
	if len(items) == 0 {
		return "No todos yet"
	}

	remainingTodos := []string{}
	var sb strings.Builder
	for _, item := range items {
		if item.Status == InProgress || item.Status == Pending {
			remainingTodos = append(remainingTodos, strconv.Itoa(item.ID))
		}
		fmt.Fprintf(&sb, "%s\n", representItem(item))
	}

	if len(remainingTodos) == 0 {
		fmt.Fprintf(&sb, "All todos closed!")
	} else {
		fmt.Fprintf(&sb, "Todos remaining: %s", strings.Join(remainingTodos, ", "))
	}

	return sb.String()
}

var statusBadge = map[Status]string{ //nolint: gochecknoglobals // no need to create map via factory so it var
	Pending:    "[ ]",
	InProgress: "[>]",
	Done:       "[x]",
	Declined:   "[-]",
}

func representItem(i Item) string {
	return fmt.Sprintf("%d. %s %s", i.ID, statusBadge[i.Status], i.Title)
}
