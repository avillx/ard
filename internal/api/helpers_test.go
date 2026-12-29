package api_test

import (
	"ard/internal/activity"
	"ard/internal/agent"
	"ard/internal/api"
	"ard/internal/chat"
	"ard/internal/mcp"
	"ard/internal/model"
	"ard/internal/profile"
	"ard/internal/session"
	"ard/internal/task"
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

type sessionsRepoFake struct {
	mu       sync.Mutex
	err      error
	sessions map[session.ID]session.Session
}

func (f *sessionsRepoFake) Session(id session.ID) (session.Session, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	sess, ok := f.sessions[id]
	if !ok {
		return nil, session.ErrSessionNotExist
	}
	return sess, nil
}

func (f *sessionsRepoFake) Save(sess session.Session) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.sessions[sess.ID()] = sess
	return nil
}

func (f *sessionsRepoFake) Delete(id session.ID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	delete(f.sessions, id)
	return nil
}

func (f *sessionsRepoFake) Headers() ([]session.Header, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	headers := make([]session.Header, 0, len(f.sessions))
	for _, sess := range f.sessions {
		headers = append(headers, sess)
	}
	return headers, nil
}

type modelRegistryFake struct {
	mu     sync.Mutex
	err    error
	models map[string]agent.Model
}

func (f *modelRegistryFake) Get(name string) (agent.Model, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	m, ok := f.models[name]
	if !ok {
		return nil, model.ErrModelNotExist
	}
	return m, nil
}

type toolRegistryFake struct{}

func (toolRegistryFake) ToolServers(...string) ([]agent.ToolServer, error) {
	return []agent.ToolServer{}, nil
}

func (toolRegistryFake) AllToolServers() map[string]agent.ToolServer {
	return map[string]agent.ToolServer{}
}
func (toolRegistryFake) Connect(string, agent.ToolServer) error { return nil }
func (toolRegistryFake) Disconnect(string)                      {}

type taskRepoFake struct {
	mu       sync.Mutex
	err      error
	panicMsg string
}

func (f *taskRepoFake) All() (map[string]task.Config, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.panicMsg != "" {
		panic(f.panicMsg)
	}
	if f.err != nil {
		return nil, f.err
	}
	return map[string]task.Config{}, nil
}

func (f *taskRepoFake) Get(id string) (task.Config, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return task.Config{}, f.err
	}
	return task.Config{}, task.ErrTaskNotExist
}

func (f *taskRepoFake) Delete(string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.err
}

func (f *taskRepoFake) Save(task.Config) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.err
}

type providerRepoFake struct {
	mu   sync.Mutex
	err  error
	prov map[model.ProviderID]model.ProviderConfig
}

func (f *providerRepoFake) All() ([]model.ProviderConfig, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	out := make([]model.ProviderConfig, 0, len(f.prov))
	for _, cfg := range f.prov {
		out = append(out, cfg)
	}
	return out, nil
}

func (f *providerRepoFake) Get(id model.ProviderID) (model.ProviderConfig, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return model.ProviderConfig{}, f.err
	}
	cfg, ok := f.prov[id]
	if !ok {
		return model.ProviderConfig{}, model.ErrProviderNotExist
	}
	return cfg, nil
}

func (f *providerRepoFake) Save(model.ProviderConfig) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.err
}

func (f *providerRepoFake) Delete(model.ProviderID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.err
}

type profilePatchRepoFake struct {
	mu      sync.Mutex
	err     error
	patches map[profile.ID]profile.Patch
}

func (f *profilePatchRepoFake) Load() (map[profile.ID]profile.Patch, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	return maps.Clone(f.patches), nil
}

func (f *profilePatchRepoFake) Save(map[profile.ID]profile.Patch) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.err
}

type mcpRepoFake struct {
	mu     sync.Mutex
	err    error
	cfgs   map[mcp.ServerID]mcp.ServerGatewayConfig
	loaded chan struct{}
	once   sync.Once
}

func (f *mcpRepoFake) Load() (map[mcp.ServerID]mcp.ServerGatewayConfig, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.once.Do(func() { close(f.loaded) })
	if f.err != nil {
		return nil, f.err
	}
	return maps.Clone(f.cfgs), nil
}

func (f *mcpRepoFake) Save(mcp.ServerID, mcp.ServerGatewayConfig) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.err
}

func (f *mcpRepoFake) Delete(mcp.ServerID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.err
}

type activityCfgRepoFake struct {
	mu  sync.Mutex
	err error
	cfg activity.Config
}

func (f *activityCfgRepoFake) Save(activity.Config) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.err
}

func (f *activityCfgRepoFake) Load() (activity.Config, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return activity.Config{}, f.err
	}
	return f.cfg, nil
}

type activityStoreFake struct {
	mu   sync.Mutex
	err  error
	logs []activity.Log
}

func (f *activityStoreFake) GetActivity(time.Time) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return "", f.err
	}
	return "", nil
}

func (f *activityStoreFake) GetRange(time.Time, time.Time) ([]activity.Log, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	return slices.Clone(f.logs), nil
}

type memoryIndexerFake struct {
	mu  sync.Mutex
	err error
}

func (f *memoryIndexerFake) MemoryIndex() (map[string]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	return map[string]string{}, nil
}

type memoryRepoFake struct {
	mu   sync.Mutex
	err  error
	data map[string]string
}

func (f *memoryRepoFake) GetMemory(name string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return "", f.err
	}
	content, ok := f.data[name]
	if !ok {
		return "", agent.ErrMemoryIsNotExist
	}
	return content, nil
}

type activityLoggerFake struct{}

func (activityLoggerFake) Commit(session.ID, []agent.Message) {}

type executorFake struct{}

func (executorFake) Execute(context.Context, task.Config) {}

type fileSinkFake struct{}

func (fileSinkFake) SaveFile(string, []byte) (string, error) { return "", nil }

type logSinkFake struct{}

func (logSinkFake) Log(activity.Record) error { return nil }

type stubCron struct{}

func (stubCron) NextTime() time.Duration { return time.Hour }
func (stubCron) Expression() string      { return "* * * * *" }

func cronFactoryStub(string) (agent.Cron, error) { return stubCron{}, nil }

type factoryStub struct{}

func (factoryStub) APIType() model.APIType { return "openai" }

func (factoryStub) CreateModel(string, string, agent.ModelSettings) (agent.Model, error) {
	return nil, errors.New("factory stub cannot create models")
}

type seqIDGen struct {
	mu sync.Mutex
	n  int
}

func (g *seqIDGen) New() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.n++
	return fmt.Sprintf("id-%d", g.n)
}

type systemMessageBuilderFake struct{}

func (systemMessageBuilderFake) BuildSystemMessage(
	context.Context,
	profile.Profile,
	[]agent.ToolServer,
	session.Session,
) (*agent.SystemMessage, error) {
	return agent.NewSystemMessage("test system"), nil
}

var errNoScriptedCompletion = errors.New("no scripted completion left")

type completionAction func(ctx context.Context) (*agent.Completion, error)

type modelCallRecord struct {
	sessionID session.ID
	tools     []agent.ToolName
	msgs      []agent.Message
}

type chatModelFake struct {
	mu             sync.Mutex
	defaultActions []completionAction
	scripts        map[session.ID][]completionAction
	calls          []modelCallRecord
	started        chan struct{}
}

func newChatModelFake() *chatModelFake {
	return &chatModelFake{
		scripts: map[session.ID][]completionAction{},
		started: make(chan struct{}, 1),
	}
}

func (m *chatModelFake) setDefault(actions ...completionAction) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.defaultActions = actions
}

func (m *chatModelFake) setScript(sid session.ID, actions ...completionAction) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.scripts[sid] = actions
}

func (m *chatModelFake) snapshotCalls() []modelCallRecord {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.calls)
}

func (m *chatModelFake) Settings() agent.ModelSettings { return nil }

func (m *chatModelFake) Complete(
	ctx context.Context,
	tools []agent.Tool,
	msgs []agent.Message,
) (*agent.Completion, error) {
	select {
	case m.started <- struct{}{}:
	default:
	}

	names := make([]agent.ToolName, 0, len(tools))
	for _, tool := range tools {
		names = append(names, tool.Name())
	}

	sid, _ := chat.SessionIDFromContext(ctx)

	m.mu.Lock()
	var action completionAction
	if queue, ok := m.scripts[sid]; ok && len(queue) > 0 {
		action = queue[0]
		m.scripts[sid] = queue[1:]
	} else if len(m.defaultActions) > 0 {
		action = m.defaultActions[0]
		m.defaultActions = m.defaultActions[1:]
	}
	m.calls = append(m.calls, modelCallRecord{sessionID: sid, tools: names, msgs: slices.Clone(msgs)})
	m.mu.Unlock()

	if action == nil {
		return nil, errNoScriptedCompletion
	}
	return action(ctx)
}

func doneAction(content string) completionAction {
	return func(context.Context) (*agent.Completion, error) {
		return &agent.Completion{Content: content, Done: true}, nil
	}
}

// bigTokensDoneAction pushes the completion over the compaction threshold
// (95_000 >= 0.9 of the default 100_000 context limit).
func bigTokensDoneAction(content string) completionAction {
	return func(context.Context) (*agent.Completion, error) {
		return &agent.Completion{Content: content, Done: true, InputTokens: 95_000}, nil
	}
}

type completionMistakeHook struct {
	mu  sync.Mutex
	msg string
}

func (h *completionMistakeHook) arm(msg string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.msg = msg
}

func (h *completionMistakeHook) Apply(_ context.Context, completion *agent.Completion) (*agent.Completion, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.msg == "" {
		return completion, nil
	}
	msg := h.msg
	h.msg = ""
	return completion, agent.NewAgentMistakeError(msg)
}

type testEnv struct {
	handler     http.Handler
	sessions    *sessionsRepoFake
	tasks       *taskRepoFake
	chatModel   *chatModelFake
	mistakeHook *completionMistakeHook
	actLog      *activityLoggerFake
	actStore    *activityStoreFake
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()

	logger := slog.New(slog.DiscardHandler)
	env := &testEnv{
		sessions:    &sessionsRepoFake{sessions: map[session.ID]session.Session{}},
		tasks:       &taskRepoFake{},
		chatModel:   newChatModelFake(),
		mistakeHook: &completionMistakeHook{},
		actLog:      &activityLoggerFake{},
	}

	idGen := &seqIDGen{}
	models := &modelRegistryFake{models: map[string]agent.Model{"": env.chatModel}}
	profiles := &profilePatchRepoFake{patches: map[profile.ID]profile.Patch{}}
	providers := &providerRepoFake{prov: map[model.ProviderID]model.ProviderConfig{}}
	mcps := &mcpRepoFake{cfgs: map[mcp.ServerID]mcp.ServerGatewayConfig{}, loaded: make(chan struct{})}
	actCfg := &activityCfgRepoFake{}
	env.actStore = &activityStoreFake{}
	memIdx := &memoryIndexerFake{}
	memRepo := &memoryRepoFake{data: map[string]string{}}

	profileSvc := profile.NewService(toolRegistryFake{}, models, profiles, logger)
	sessSvc := session.NewService(env.sessions, idGen, profileSvc, profileSvc, logger)
	mcpSvc := mcp.NewService(toolRegistryFake{}, mcps, fileSinkFake{}, logger)
	activitySvc := activity.NewService(activity.NewAggregator(logSinkFake{}, logger), models, actCfg, logger)
	chatSvc := chat.NewService(profileSvc, sessSvc, models, toolRegistryFake{},
		systemMessageBuilderFake{}, env.actLog, []any{env.mistakeHook}, logger)
	taskSvc := task.NewService(env.tasks, executorFake{}, cronFactoryStub, profileSvc, profileSvc, logger)
	providerSvc := model.NewProviderService(model.NewService(factoryStub{}), providers, logger)

	env.handler = api.NewHTTPHandler(logger, idGen, taskSvc, chat.NewDispatcher(chatSvc), sessSvc,
		mcpSvc, providerSvc, activitySvc, profileSvc, memIdx, memRepo, env.actStore)
	return env
}

func (e *testEnv) seedSession(id session.ID) {
	e.sessions.mu.Lock()
	defer e.sessions.mu.Unlock()
	e.sessions.sessions[id] = session.NewSession(id, profile.DefaultProfileID, nil)
}

type sseFrame struct {
	raw        string
	data       string
	errPayload string
	done       bool
}

func readSSEFrames(r io.Reader) <-chan sseFrame {
	out := make(chan sseFrame, 256)
	go func() {
		defer close(out)
		scanner := bufio.NewScanner(r)
		for scanner.Scan() {
			line := scanner.Text()
			switch {
			case strings.HasPrefix(line, "data: "):
				payload := strings.TrimPrefix(line, "data: ")
				if payload == "[DONE]" {
					out <- sseFrame{raw: line, done: true}
					continue
				}
				out <- sseFrame{raw: line, data: payload}
			case strings.HasPrefix(line, "error: "):
				out <- sseFrame{raw: line, errPayload: strings.TrimPrefix(line, "error: ")}
			}
		}
	}()
	return out
}

type pipeResponseWriter struct {
	mu     sync.Mutex
	header http.Header
	pw     *io.PipeWriter
	body   bytes.Buffer
	status int
}

func (w *pipeResponseWriter) Header() http.Header { return w.header }

func (w *pipeResponseWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	w.body.Write(p)
	w.mu.Unlock()
	return w.pw.Write(p)
}

func (w *pipeResponseWriter) WriteHeader(code int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.status == 0 {
		w.status = code
	}
}

func (w *pipeResponseWriter) Flush() {}

type streamSnapshot struct {
	status int
	body   string
	header http.Header
}

func (w *pipeResponseWriter) snapshot() streamSnapshot {
	w.mu.Lock()
	defer w.mu.Unlock()
	return streamSnapshot{status: w.status, body: w.body.String(), header: w.header.Clone()}
}

type streamHandle struct {
	pw      *pipeResponseWriter
	fr      <-chan sseFrame
	done    chan struct{}
	mu      sync.Mutex
	pending []sseFrame
}

func startStream(t *testing.T, h http.Handler, req *http.Request) *streamHandle {
	t.Helper()
	pr, pw := io.Pipe()
	rpw := &pipeResponseWriter{header: http.Header{}, pw: pw}
	sh := &streamHandle{pw: rpw, fr: readSSEFrames(pr), done: make(chan struct{})}
	go func() {
		h.ServeHTTP(rpw, req)
		pw.Close()
		close(sh.done)
	}()
	t.Cleanup(func() { <-sh.done })
	return sh
}

// Frames written directly to the stream can overtake queued agent events,
// so a wait keeps every non-matching frame for later waits.
func (s *streamHandle) waitForFrame(t *testing.T, pred func(sseFrame) bool) sseFrame {
	t.Helper()
	timeout := time.After(5 * time.Minute)
	for {
		s.mu.Lock()
		for i, f := range s.pending {
			if pred(f) {
				s.pending = append(s.pending[:i], s.pending[i+1:]...)
				s.mu.Unlock()
				return f
			}
		}
		s.mu.Unlock()

		select {
		case f, ok := <-s.fr:
			if !ok {
				t.Fatal("stream ended before a matching frame arrived")
			}
			s.mu.Lock()
			s.pending = append(s.pending, f)
			s.mu.Unlock()
		case <-timeout:
			t.Fatal("timed out waiting for a matching frame")
		}
	}
}

func (s *streamHandle) waitDone(t *testing.T) streamSnapshot {
	t.Helper()
	select {
	case <-s.done:
		return s.pw.snapshot()
	case <-time.After(5 * time.Minute):
		t.Fatal("handler did not finish")
		return streamSnapshot{}
	}
}

func (s *streamHandle) drainFrames(t *testing.T) []sseFrame {
	t.Helper()
	var frames []sseFrame
	for f := range s.fr {
		frames = append(frames, f)
	}
	s.mu.Lock()
	frames = append(s.pending, frames...)
	s.pending = nil
	s.mu.Unlock()
	return frames
}

func byType(typ api.EventType) func(sseFrame) bool {
	return func(f sseFrame) bool {
		if f.data == "" {
			return false
		}
		var head struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal([]byte(f.data), &head); err != nil {
			return false
		}
		return head.Type == string(typ)
	}
}

func decodeFrame(t *testing.T, f sseFrame) map[string]any {
	t.Helper()
	var decoded map[string]any
	if err := json.Unmarshal([]byte(f.data), &decoded); err != nil {
		t.Fatalf("frame is not valid json: %v (%q)", err, f.data)
	}
	return decoded
}

func basicChatRequest() api.ChatRequest {
	return api.ChatRequest{UserRequest: []agent.ContentPart{{Text: "hello"}}}
}

func mustMarshalBody(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal body: %v", err)
	}
	return string(data)
}

func newChatReq(t *testing.T, sessionID string, req api.ChatRequest) *http.Request {
	t.Helper()
	return httptest.NewRequest(http.MethodPost, "/chat/"+sessionID, strings.NewReader(mustMarshalBody(t, req)))
}

func contextContains(msgs []agent.Message, substr string) bool {
	for _, m := range msgs {
		for _, part := range m.Content() {
			if strings.Contains(part.Text, substr) {
				return true
			}
		}
	}
	return false
}

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}
