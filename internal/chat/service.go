package chat

import (
	"ard/internal/agent"
	"ard/internal/profile"
	"ard/internal/session"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
)

type ActivityLogger interface {
	Commit(session.ID, []agent.Message)
}

type Request struct {
	SessionID             session.ID
	UserMessage           *agent.UserMessage
	AdditionalToolServers []agent.ToolServer
	ExcludedToolServers   []string
	Logging               bool
	Handler               EventHandler
}

func (r Request) validate() error {
	if r.SessionID == "" {
		return fmt.Errorf("completion request must include sessionID")
	}

	if r.UserMessage == nil {
		return fmt.Errorf("completion request must include user message")
	}

	if len(r.UserMessage.Content()) == 0 {
		return fmt.Errorf("user message must has content")
	}

	if r.Handler == nil {
		return fmt.Errorf("handler is required")
	}

	for _, c := range r.UserMessage.Content() {
		if c.ImageURL == "" && c.Text == "" {
			return fmt.Errorf("user message must has no empty content parts")
		}
	}

	return nil
}

var _ Executor = (*Service)(nil)

// buffer of events emitted by a running agent loop.
const runtimeEventBuffer = 16

type Executor interface {
	Chat(ctx context.Context, r Request) error
}

type SystemMessageBuilder interface {
	BuildSystemMessage(
		ctx context.Context,
		p profile.Profile,
		toolServers []agent.ToolServer,
		sess session.Session,
	) (*agent.SystemMessage, error)
}

type Service struct {
	profileSvc           *profile.Service
	sessionRepo          session.SessionsRepo
	modelRepo            agent.ModelRegistry
	toolRegistry         agent.ToolRegistry
	systemMessageBuilder SystemMessageBuilder
	activityLogger       ActivityLogger
	cache                *Cache
	hooks                []any
	logger               *slog.Logger
}

func NewService(
	profileSvc *profile.Service,
	sessionRepo session.SessionsRepo,
	modelRepo agent.ModelRegistry,
	toolRegistry agent.ToolRegistry,
	systemMessageBuilder SystemMessageBuilder,
	activityLogger ActivityLogger,
	hooks []any,
	logger *slog.Logger,
) *Service {
	return &Service{
		profileSvc:           profileSvc,
		sessionRepo:          sessionRepo,
		modelRepo:            modelRepo,
		toolRegistry:         toolRegistry,
		activityLogger:       activityLogger,
		systemMessageBuilder: systemMessageBuilder,
		hooks:                hooks,
		cache:                NewCache(DefaultCacheLifeTime),
		logger:               logger.WithGroup("chat"),
	}
}

func (s *Service) buildChat(
	ctx context.Context,
	r Request,
) (*Chat, error) {
	if c, ok := s.cache.Get(r.SessionID); ok {
		return c, nil
	}

	if err := r.validate(); err != nil {
		return nil, err
	}

	sess, err := s.sessionRepo.Session(r.SessionID)
	if err != nil {
		return nil, err
	}

	p, err := s.profileSvc.Get(sess.ProfileID())
	if err != nil {
		return nil, err
	}

	model, err := s.modelRepo.Get(p.Model())
	if err != nil {
		return nil, err
	}

	toolServers, err := resolveToolServers(s.toolRegistry, r.ExcludedToolServers, p, s.logger)
	if err != nil {
		return nil, err
	}

	systemMessage, err := s.systemMessageBuilder.BuildSystemMessage(
		ctx,
		p,
		toolServers,
		sess,
	)
	if err != nil {
		return nil, err
	}

	c, err := NewChat(systemMessage, sess, p, extractTools(toolServers), model)
	if err != nil {
		return nil, err
	}

	// put cache
	s.cache.Put(r.SessionID, c)

	return c, nil
}

func (s *Service) Chat(
	ctx context.Context,
	r Request,
) error {
	c, err := s.buildChat(ctx, r)
	if err != nil {
		return err
	}

	// rotate provided tools

	if r.Logging {
		s.activityLogger.Commit(c.Session().ID(), []agent.Message{r.UserMessage})
	}

	h := NewChatEventHandler(c.Profile().ID(), c.Session(), s.sessionRepo, s.activityLogger, r.Logging, s.logger)

	c.Run(
		ctx,
		r.UserMessage,
		[]EventHandler{r.Handler, h},
		s.hooks,
		extractTools(r.AdditionalToolServers),
		s.logger,
	)

	return nil
}

func resolveToolServers(
	reg agent.ToolRegistry,
	excludedToolSerevers []string,
	p profile.Profile,
	logger *slog.Logger,
) ([]agent.ToolServer, error) {
	// profile tool servers
	toolServerNames := p.ToolServers()

	// elimintae excluded tool servers
	if excludedToolSerevers != nil {
		toolServerNames = slices.DeleteFunc(toolServerNames, func(ts string) bool {
			return slices.Contains(excludedToolSerevers, ts)
		})
	}

	// recieve tool servers by names
	toolServers, err := reg.ToolServers(toolServerNames...)
	if err != nil {
		loggerWithProfile := logger.With("profile", p.ID())
		if err := distillErrToolNotExist(err, loggerWithProfile); err != nil {
			return nil, err
		}
	}

	return toolServers, nil
}

func extractTools(toolServers []agent.ToolServer) []agent.Tool {
	toolKit := []agent.Tool{}
	for _, ts := range toolServers {
		toolKit = append(toolKit, ts.Tools()...)
	}
	return toolKit
}

func distillErrToolNotExist(err error, logger *slog.Logger) error {
	errWrapper, ok := err.(interface{ Unwrap() []error })
	if !ok {
		if errors.Is(err, agent.ErrToolServerIsNotExist) {
			logger.Warn("profile contain unexisted tools", "error", err)
			return nil
		}
		return err
	}

	var unExpectedErrs []error
	for _, werr := range errWrapper.Unwrap() {
		if errors.Is(werr, agent.ErrToolServerIsNotExist) {
			logger.Warn("profile contain unexisted tools", "error", werr)
			continue
		}

		unExpectedErrs = append(unExpectedErrs, werr)
	}
	return errors.Join(unExpectedErrs...)
}
