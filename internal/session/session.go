package session

import (
	"ard/internal/agent"
	"ard/internal/profile"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"
)

const TokenLimit = 20000

var ErrSessionNotExist = errors.New("session does not exist")

var _ error = (*BrokenHeadersError)(nil)

type BrokenHeadersError struct {
	Errors []*BrokenHeaderError
}

func NewBrokenHeadersError(errs ...*BrokenHeaderError) *BrokenHeadersError {
	return &BrokenHeadersError{
		Errors: errs,
	}
}

func (e *BrokenHeadersError) Error() string {
	return fmt.Sprintf("occurred %d broken session headers", len(e.Errors))
}

var _ error = (*BrokenHeaderError)(nil)

type BrokenHeaderError struct {
	SessID ID
	cause  error
}

func NewBrokenHeaderError(
	sessID ID,
	cause error,
) *BrokenHeaderError {
	return &BrokenHeaderError{
		SessID: sessID,
		cause:  cause,
	}
}

func (e *BrokenHeaderError) Unwrap() error {
	return e.cause
}

func (e *BrokenHeaderError) Error() string {
	return fmt.Sprintf("session header is broken. session: %s", e.SessID)
}

type ID string

var _ Header = (*sessionHeader)(nil)

type Header interface {
	ID() ID

	InputTokens() int64
	OutputTokens() int64

	CreatedAt() time.Time
	UpdatedAt() time.Time

	ProfileID() profile.ID

	Extras() map[string]any
}

type Session interface {
	Header

	Messages() []agent.Message
	GetLastAgentMessage() *agent.AgentMessage
	GetLastUserMessage() *agent.UserMessage

	ApplyCompletion(*agent.Completion)
	AddMessages(...agent.Message)

	OverwriteMessages(int64, []agent.Message)

	SetExtras(map[string]any)
}

type sessionHeader struct {
	id           ID
	inputTokens  int64
	outputTokens int64
	createdAt    time.Time
	updatedAt    time.Time
	profileID    profile.ID

	mu sync.RWMutex

	extras map[string]any
}

func NewHeader(
	id ID,
	inputTokens int64,
	outputTokens int64,
	createdAt time.Time,
	updatedAt time.Time,
	profileID profile.ID,
	extras map[string]any,
) *sessionHeader {
	if extras == nil {
		extras = map[string]any{}
	}
	return &sessionHeader{
		id:           id,
		inputTokens:  inputTokens,
		outputTokens: outputTokens,
		createdAt:    createdAt,
		updatedAt:    updatedAt,
		profileID:    profileID,
		extras:       extras,
	}
}

func (s *sessionHeader) ID() ID {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.id
}

func (s *sessionHeader) InputTokens() int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.inputTokens
}

func (s *sessionHeader) OutputTokens() int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.outputTokens
}

func (s *sessionHeader) CreatedAt() time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.createdAt
}

func (s *sessionHeader) UpdatedAt() time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.updatedAt
}

func (s *sessionHeader) ProfileID() profile.ID {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.profileID
}

func (s *sessionHeader) Extras() map[string]any {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.extras
}

var _ Session = (*session)(nil)

type session struct {
	*sessionHeader

	messages []agent.Message
}

func NewSession(id ID, profileID profile.ID, extras map[string]any) *session {
	return &session{
		sessionHeader: NewHeader(id, 0, 0, time.Now(), time.Now(), profileID, extras),
		messages:      []agent.Message{},
	}
}

func NewRestoredSession(
	h *sessionHeader,
	messages []agent.Message,
) *session {
	return &session{
		sessionHeader: h,
		messages:      messages,
	}
}

func (s *session) GetLastAgentMessage() *agent.AgentMessage {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, message := range slices.Backward(s.messages) {
		if typedMessage, ok := message.(*agent.AgentMessage); ok {
			return typedMessage
		}
	}
	return nil
}

func (s *session) GetLastUserMessage() *agent.UserMessage {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, message := range slices.Backward(s.messages) {
		if typedMessage, ok := message.(*agent.UserMessage); ok {
			return typedMessage
		}
	}
	return nil
}

func (s *session) Messages() []agent.Message {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.messages
}

func (s *session) AddMessages(newMessages ...agent.Message) {
	if len(newMessages) == 0 {
		return
	}

	collapsed := agent.CollapseMatched(newMessages)

	s.mu.Lock()
	defer s.mu.Unlock()

	if len(s.messages) > 0 {
		if merged, err := agent.MergeMatchedPair(s.messages[len(s.messages)-1], collapsed[0]); err == nil {
			s.messages[len(s.messages)-1] = merged
			collapsed = collapsed[1:]
		}
	}

	s.messages = append(s.messages, collapsed...)
}

func (s *session) ApplyCompletion(completion *agent.Completion) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.inputTokens = completion.InputTokens
	s.outputTokens = completion.CompletionTokens
	s.messages = append(s.messages, agent.NewAgentMessage(completion.Content, completion.ToolCalls))
}

func (s *session) OverwriteMessages(inputTokens int64, newMessages []agent.Message) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.inputTokens = inputTokens
	s.outputTokens = 0
	s.messages = newMessages
}

func (s *session) SetExtras(e map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.extras = e
}
