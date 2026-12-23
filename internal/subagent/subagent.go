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
	// ErrProfileSpecified is returned when sub agent called with specefied session ID and profile ID.
	ErrProfileSpecified = errors.New("session ID aleady present, no need to specify profile ID")

	// ErrProfileOrSessIDRequired is returned when sub agent callwed without specified session ID or profile ID.
	ErrProfileOrSessIDRequired = errors.New("profile ID or session ID required for sub agent")

	// ErrSelfSessionAsSubAgent is returned when agent call sub agent with specfied current session where running now.
	ErrSelfSessionAsSubAgent = errors.New("agent call self running session as sub agent session")

	// ErrNoProfile is returned when in context kv stoage caller agent profile ID is not found.
	ErrNoProfile = errors.New("no profile found in context. May be sub agent tool called not by agent")
)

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
	if err := validateSessAndProfileIDs(ctx, sessID, profileID); err != nil {
		return "", err
	}

	var err error

	// complete session or profile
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

	// add new todos if it has
	if len(todos) > 0 {
		if err := s.todoSvc.Add(sessID, todos...); err != nil {
			return "", err
		}
	}

	todoItems, err := s.todoSvc.List(sessID)
	if err != nil {
		return "", err
	}

	if len(todoItems) > 0 {
		msg := prompt.UndoneTodosCaution(todo.RepresentItemsList(todoItems))
		request = fmt.Sprintf("%s\n\n%s", request, msg)
	}

	p, err := s.profileStorage.Get(profileID)
	if err != nil {
		return "", err
	}

	additionalToolServers := []agent.ToolServer{}
	// Additional tools in chat never cached. so if first subh agent call has no todos
	// and then sub agent second call recieve todos. It breaks provider cache
	// this is the reason to take all sub agents todo tools as persistent tools.
	// even if sub agent has no todos
	if !slices.Contains(p.ToolServers(), s.todoToolServerName) {
		additionalToolServers = append(additionalToolServers, s.todoToolServer)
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

func validateSessAndProfileIDs(
	ctx context.Context,
	sessID session.ID,
	profileID profile.ID,
) error {
	if sessID != "" && profileID != "" {
		return ErrProfileSpecified
	}

	if sessID == "" && profileID == "" {
		return ErrProfileOrSessIDRequired
	}

	currentSessID, ok := chat.SessionIDFromContext(ctx)
	if !ok {
		return ErrNoProfile
	}

	if sessID == currentSessID {
		return ErrSelfSessionAsSubAgent
	}

	return nil
}
