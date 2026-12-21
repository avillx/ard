package activity_test

import (
	"ard/internal/activity"
	"ard/internal/agent"
	"ard/internal/model"
	"ard/internal/session"
	"context"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	testSummary            = "activity summary"
	testReplacementSummary = "replacement activity summary"
	testModelName          = "activity-model"
	otherModelName         = "another-activity-model"
	testInterval           = time.Second
	testRetryDelay         = time.Second
	defaultIntervalSeconds = 120
)

var testSessionID session.ID = "session-1"

func testLogger() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

type stubModel struct {
	content  string
	failures []error

	mu       sync.Mutex
	requests [][]agent.Message
}

func (m *stubModel) Settings() agent.ModelSettings {
	return agent.ModelSettings{}
}

func (m *stubModel) Complete(_ context.Context, _ []agent.Tool, msgs []agent.Message) (*agent.Completion, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.requests = append(m.requests, msgs)

	if len(m.failures) > 0 {
		err := m.failures[0]
		m.failures = m.failures[1:]

		return nil, err
	}

	return &agent.Completion{
		Content: m.content,
		Done:    true,
	}, nil
}

func (m *stubModel) ContextLimit() int64 {
	return 0
}

func (m *stubModel) SupportedModalities() []agent.Modality {
	return nil
}

func (m *stubModel) Requests() [][]agent.Message {
	m.mu.Lock()
	defer m.mu.Unlock()

	return append([][]agent.Message{}, m.requests...)
}

func (m *stubModel) failWith(errs ...error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.failures = append(m.failures, errs...)
}

// blockingModel holds every completion until release is closed.
type blockingModel struct {
	stubModel

	started chan struct{}
	release chan struct{}
}

func newBlockingModel(content string) *blockingModel {
	return &blockingModel{
		stubModel: stubModel{content: content},
		started:   make(chan struct{}, 1),
		release:   make(chan struct{}),
	}
}

func (m *blockingModel) Complete(
	ctx context.Context,
	tools []agent.Tool,
	msgs []agent.Message,
) (*agent.Completion, error) {
	select {
	case m.started <- struct{}{}:
	default:
	}
	<-m.release

	return m.stubModel.Complete(ctx, tools, msgs)
}

type retryableModelError struct {
	message   string
	retention time.Duration
}

func (e retryableModelError) Error() string { return e.message }

func (e retryableModelError) Message() string { return e.message }

func (e retryableModelError) Retention() time.Duration { return e.retention }

type stubModelRegistry struct {
	mu     sync.Mutex
	models map[string]agent.Model
	err    error
}

func (r *stubModelRegistry) Get(name string) (agent.Model, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.err != nil {
		return nil, r.err
	}

	m, ok := r.models[name]
	if !ok {
		return nil, model.ErrModelNotExist
	}

	return m, nil
}

func (r *stubModelRegistry) fail(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.err = err
}

type stubLogSink struct {
	mu      sync.Mutex
	records []activity.Record
	failErr error
}

func (s *stubLogSink) Log(record activity.Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.failErr != nil {
		return s.failErr
	}

	s.records = append(s.records, record)

	return nil
}

func (s *stubLogSink) Records() []activity.Record {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]activity.Record{}, s.records...)
}

// fail makes every next Log call return err, nil restores logging.
func (s *stubLogSink) fail(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.failErr = err
}

type stubConfigRepo struct {
	mu      sync.Mutex
	cfg     activity.Config
	loadErr error
	saveErr error
}

func (r *stubConfigRepo) Load() (activity.Config, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.cfg, r.loadErr
}

func (r *stubConfigRepo) Save(cfg activity.Config) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.saveErr != nil {
		return r.saveErr
	}

	r.cfg = cfg

	return nil
}

func (r *stubConfigRepo) set(cfg activity.Config) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.cfg = cfg
}

func (r *stubConfigRepo) config() activity.Config {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.cfg
}

func (r *stubConfigRepo) failLoad(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.loadErr = err
}

func (r *stubConfigRepo) failSave(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.saveErr = err
}

type serviceEnv struct {
	svc      *activity.Service
	model    *stubModel
	sink     *stubLogSink
	cfgRepo  *stubConfigRepo
	registry *stubModelRegistry
}

func newServiceEnv(t *testing.T, cfg activity.Config) *serviceEnv {
	t.Helper()

	modelStub := &stubModel{content: testSummary}

	env := &serviceEnv{
		model:   modelStub,
		sink:    &stubLogSink{},
		cfgRepo: &stubConfigRepo{cfg: cfg},
		registry: &stubModelRegistry{models: map[string]agent.Model{
			testModelName:  modelStub,
			otherModelName: modelStub,
		}},
	}

	aggregator := activity.NewAggregator(env.sink, testLogger())
	env.svc = activity.NewService(aggregator, env.registry, env.cfgRepo, testLogger())
	runStartup(t, env.svc)

	return env
}

// runStartup performs the initial load and stops right after, since Run blocks until the context is done.
func runStartup(t *testing.T, svc *activity.Service) {
	t.Helper()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := svc.Run(ctx); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
}

func newAggregatorEnv(t *testing.T) (*activity.Aggregator, *stubModel, *stubLogSink) {
	t.Helper()

	modelStub := &stubModel{content: testSummary}
	sink := &stubLogSink{}

	aggregator := activity.NewAggregator(sink, testLogger())
	aggregator.SetModel(modelStub)
	aggregator.SetInterval(testInterval)

	return aggregator, modelStub, sink
}

func userMessages(texts ...string) []agent.Message {
	msgs := make([]agent.Message, 0, len(texts))
	for _, text := range texts {
		msgs = append(msgs, agent.NewUserMessage(text))
	}

	return msgs
}

func messageText(msg agent.Message) string {
	var text strings.Builder
	for _, part := range msg.Content() {
		text.WriteString(part.Text)
	}

	return text.String()
}
