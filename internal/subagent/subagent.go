package subagent

import (
	"ard/internal/agent"
	"ard/internal/chat"
	"ard/internal/profile"
	"ard/internal/prompt"
	"ard/internal/session"
	"ard/internal/todo"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
)

var (
	ErrProfileSpecified        = errors.New("session ID aleady present, no need to specify profile ID")
	ErrProfileOrSessIDRequired = errors.New("profile ID or session ID required for sub agent")
)

const maxSubAgentDepth = 3

type todoService interface {
	Add(session.ID, ...string) error
	UnsolovedTODOsList(session.ID) ([]todo.Item, error)
	List(sessID session.ID) ([]todo.Item, error)
}

type profileStorage interface {
	Get(profile.ID) (profile.Profile, error)
}

type sessService interface {
	Header(session.ID) (session.Header, error)
	Create(profile.ID, string) (session.ID, error)
}

type Service struct {
	chatExecutor   chat.Executor
	sessService    sessService
	profileStorage profileStorage

	todoToolServerName string
	todoToolServer     agent.ToolServer
	todoSvc            todoService

	subAgentBannedToolServers []string

	logger *slog.Logger
}

func NewService(
	chatExecutor chat.Executor,
	sessService sessService,
	todoToolServer agent.ToolServer,
	todoSvc todoService,
	profileStorage profileStorage,
	subAgentBannedToolServers []string,
	todoToolServerName string,
	logger *slog.Logger,
) *Service {
	return &Service{
		chatExecutor:              chatExecutor,
		sessService:               sessService,
		todoToolServer:            todoToolServer,
		todoSvc:                   todoSvc,
		subAgentBannedToolServers: subAgentBannedToolServers,
		profileStorage:            profileStorage,
		todoToolServerName:        todoToolServerName,
		logger:                    logger.WithGroup("sub_agent"),
	}
}

func (s *Service) Call(
	ctx context.Context,
	sessID session.ID,
	profileID profile.ID,
	request string,
	todos []string,
) (string, error) {
	var err error

	if sessID != "" && profileID != "" {
		return "", ErrProfileSpecified
	}

	if sessID == "" && profileID == "" {
		return "", ErrProfileOrSessIDRequired
	}

	// solove session
	if sessID == "" {
		sessID, err = s.sessService.Create(profileID, prompt.SubAgentGuidance())
		if err != nil {
			return "", err
		}
	} else {
		h, err := s.sessService.Header(sessID)
		if err != nil {
			return "", err
		}
		profileID = h.ProfileID()
	}

	additionalToolServers := []agent.ToolServer{}
	if len(todos) > 0 {
		additionalToolServers, err = s.getTODOToolsIfNeeded(profileID)
		if err != nil {
			return "", err
		}
		request, err = s.setTodos(sessID, request, todos)
		if err != nil {
			return "", err
		}
	}

	logger := s.logger.With("profile", profileID, "session", sessID)
	logger.InfoContext(ctx, "running")

	evHandler := NewEventHandler(sessID, profileID, s.todoSvc, logger)
	err = s.chatExecutor.Chat(
		ctx,
		chat.Request{
			SessionID:             sessID,
			UserMessage:           agent.NewUserMessage(request),
			Logging:               false,
			ExcludedToolServers:   s.subAgentBannedToolServers,
			AdditionalToolServers: additionalToolServers,
			Handler:               evHandler,
		},
	)
	if err != nil {
		logger.ErrorContext(ctx, "agent has problems with sub agent", "error", err)
		return "", err
	}

	return evHandler.representResponse(), nil
}

func (s *Service) setTodos(sessID session.ID, request string, todos []string) (string, error) {
	if err := s.todoSvc.Add(sessID, todos...); err != nil {
		return "", err
	}
	todoItems, err := s.todoSvc.UnsolovedTODOsList(sessID)
	if err != nil {
		return "", err
	}
	msg := prompt.UndoneTodosCaution(todo.RepresentItemsList(todoItems))
	return fmt.Sprintf("%s\n\n%s", request, msg), nil
}

func (s *Service) getTODOToolsIfNeeded(profileID profile.ID) ([]agent.ToolServer, error) {
	additionalToolServers := []agent.ToolServer{}
	profile, err := s.profileStorage.Get(profileID)
	if err != nil {
		return nil, err
	}

	if !slices.Contains(profile.ToolServers(), s.todoToolServerName) {
		additionalToolServers = append(additionalToolServers, s.todoToolServer)
	}
	return additionalToolServers, nil
}
