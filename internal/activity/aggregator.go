package activity

import (
	"ard/internal/agent"
	"ard/internal/prompt"
	"ard/internal/runtime"
	"ard/internal/session"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
)

const defaultFlushInterval = 120 * time.Second // multiplies on seconds

var ErrMessageBufferNotExist = errors.New("message buffer is not exist")

// concurent safe messages buffer.
type messageBuffer struct {
	msgs []agent.Message
	mu   sync.Mutex
}

func newMessageBuffer() *messageBuffer {
	return &messageBuffer{
		msgs: []agent.Message{},
	}
}

func (b *messageBuffer) append(msgs []agent.Message) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.msgs = append(b.msgs, msgs...)
}

func (b *messageBuffer) transcript() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	var gatheredMsgs strings.Builder
	for _, m := range b.msgs {
		gatheredMsgs.WriteString(m.String())
	}

	return fmt.Sprintf(
		"%s\n\n<transcript>%s</transcript>",
		prompt.ActivityLoggerRequestMessage(),
		gatheredMsgs.String(),
	)
}

type Aggregator struct {
	interval time.Duration
	model    agent.Model
	logSink  LogSink

	messageBuffers map[session.ID]*messageBuffer
	flushTimer     map[session.ID]*time.Timer

	logger *slog.Logger
	mu     sync.Mutex
}

func NewAggregator(logSink LogSink, logger *slog.Logger) *Aggregator {
	return &Aggregator{
		messageBuffers: map[session.ID]*messageBuffer{},
		flushTimer:     map[session.ID]*time.Timer{},
		logger:         logger.WithGroup("activity_aggregator"),
		logSink:        logSink,
		interval:       defaultFlushInterval,
	}
}

func (s *Aggregator) SetInterval(i time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.interval = i
}

func (s *Aggregator) GetInterval() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.interval
}

func (s *Aggregator) SetModel(m agent.Model) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.model = m
}

func (s *Aggregator) Aggregate(sessID session.ID, msgs []agent.Message) {
	buf := s.getBuffer(sessID)
	buf.append(msgs)
}

func (s *Aggregator) releaseBuffer(sessID session.ID) (*messageBuffer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	buf, ok := s.messageBuffers[sessID]
	if !ok {
		return nil, ErrMessageBufferNotExist
	}

	delete(s.flushTimer, sessID)
	delete(s.messageBuffers, sessID)

	return buf, nil
}

func (s *Aggregator) getBuffer(sessID session.ID) *messageBuffer {
	s.mu.Lock()
	defer s.mu.Unlock()

	buf, ok := s.messageBuffers[sessID]
	if ok {
		return buf
	}

	buf = newMessageBuffer()
	timer := time.AfterFunc(s.interval, func() {
		logger := s.logger.With("session", sessID)

		if err := s.flush(context.Background(), sessID); err != nil {
			logger.Error("not logged", "error", err)
			return
		}

		logger.Info("logged")
	})
	s.flushTimer[sessID] = timer
	s.messageBuffers[sessID] = buf

	return buf
}

func (s *Aggregator) flush(ctx context.Context, sessID session.ID) error {
	buf, err := s.releaseBuffer(sessID)
	if err != nil {
		return err
	}

	extract, err := s.extractActivity(ctx, buf)
	if err != nil {
		return err
	}

	return s.logSink.Log(
		Record{
			Content: extract,
			Stamp:   time.Now(),
		},
	)
}

func (s *Aggregator) extractActivity(ctx context.Context, buf *messageBuffer) (string, error) {
	s.mu.Lock()
	model := s.model
	s.mu.Unlock()
	if model == nil {
		return "", fmt.Errorf("model is not set")
	}

	activityMessages := []agent.Message{
		agent.NewSystemMessage(prompt.ActivityLoggerSystemMessage()),
		agent.NewUserMessage(buf.transcript()),
	}

	// TODO: replace model.Complete on a RunAgenLoop to eliminate buffer overflow case
	// No is only model error retrys
	completion, err := runtime.CompletionWithModelErrHandling(ctx, model, activityMessages)
	if err != nil {
		return "", err
	}

	return completion.Content, nil
}
