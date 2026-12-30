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

const ExtrasParentSessionIDKey = "parent_session"

var (
	// ErrProfileSpecified is returned when sub agent called with specified session ID and profile ID.
	ErrProfileSpecified = errors.New("session ID already present, no need to specify profile ID")

	// ErrProfileOrSessIDRequired is returned when sub agent called without specified session ID or profile ID.
	ErrProfileOrSessIDRequired = errors.New("profile ID or session ID required for sub agent")

	// ErrSelfSessionAsSubAgent is returned when agent call sub agent with specified current session where running now.
	ErrSelfSessionAsSubAgent = errors.New("agent call current self running session as sub agent session")

	// ErrNotASubAgentSession is returned when agent call sub agent with session created out of sub agent service.
	ErrNotASubAgentSession = errors.New("specified session is not a sub agent session")

	// ErrNotAllowedSession is returned when agent call sub agent created not in this session.
	ErrNotAllowedSession = errors.New("sub agent with this session is not allowed")

	// ErrNoParentSession is returned when in context kv storage caller agent session ID is not found.
	ErrNoParentSession = errors.New("no session ID found in context. May be sub agent called not by agent")
)

type todoService interface {
	Add(session.ID, ...string) error
	UnresolvedTODOsList(session.ID) ([]todo.Item, error)
	List(sessID session.ID) ([]todo.Item, error)
}

type profileStorage interface {
	Get(profile.ID) (profile.Profile, error)
}

type sessService interface {
	Header(session.ID) (session.Header, error)
	Create(profile.ID, map[string]any) (session.ID, error)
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

func (s *Service) createSession(parentSessID session.ID, profileID profile.ID) (session.ID, error) {
	extras := map[string]any{
		chat.ExtrasExcludedToolsKey: s.subAgentBannedToolServers,
		chat.ExtrasInstructionKey:   prompt.SubAgentGuidance(),
		ExtrasParentSessionIDKey:    parentSessID,
	}

	return s.sessService.Create(profileID, extras)
}

func (s *Service) restoreSession(parentSessID, sessID session.ID) (session.Header, error) {
	h, err := s.sessService.Header(sessID)
	if err != nil {
		return nil, err
	}
	parentSessIDStoredRaw, ok := h.Extras()[ExtrasParentSessionIDKey]
	if !ok {
		return nil, ErrNotASubAgentSession
	}

	parentSessIDStored, ok := parentSessIDStoredRaw.(string)
	if !ok {
		return nil, ErrNotAllowedSession
	}

	if parentSessID != session.ID(parentSessIDStored) {
		return nil, ErrNotAllowedSession
	}

	return h, nil
}

func (s *Service) Call(
	ctx context.Context,
	sessID session.ID,
	profileID profile.ID,
	request string,
	todos []string,
) (string, error) {
	parentSessID, ok := chat.SessionIDFromContext(ctx)
	if !ok {
		return "", ErrNoParentSession
	}

	if err := validateSessAndProfileIDs(parentSessID, sessID, profileID); err != nil {
		return "", err
	}

	var err error

	// complete session or profile
	if sessID == "" {
		sessID, err = s.createSession(parentSessID, profileID)
		if err != nil {
			return "", err
		}
	} else {
		restored, err := s.restoreSession(parentSessID, sessID)
		if err != nil {
			return "", err
		}
		profileID = restored.ProfileID()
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
	// Additional tools in chat never cached. so if first sub agent call has no todos
	// and then sub agent second call receive todos. It breaks provider cache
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
	currentSessID session.ID,
	sessID session.ID,
	profileID profile.ID,
) error {
	if sessID != "" && profileID != "" {
		return ErrProfileSpecified
	}

	if sessID == "" && profileID == "" {
		return ErrProfileOrSessIDRequired
	}

	if sessID == currentSessID {
		return ErrSelfSessionAsSubAgent
	}

	return nil
}
