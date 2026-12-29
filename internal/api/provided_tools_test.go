package api_test

import (
	"ard/internal/agent"
	"ard/internal/api"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func firstResultText(t *testing.T, frame map[string]any) string {
	t.Helper()
	parts, ok := frame["result"].([]any)
	if !ok || len(parts) == 0 {
		t.Fatalf("frame has no result parts: %v", frame)
	}
	part, ok := parts[0].(map[string]any)
	if !ok {
		t.Fatalf("result part is not an object: %v", parts[0])
	}
	text, _ := part["text"].(string)
	return text
}

func frameString(t *testing.T, frame map[string]any, key string) string {
	t.Helper()
	value, ok := frame[key].(string)
	if !ok || value == "" {
		t.Fatalf("frame field %q missing or empty: %v", key, frame)
	}
	return value
}

func toolCallAction(name, argsJSON string) completionAction {
	return func(context.Context) (*agent.Completion, error) {
		call := &agent.ToolCall{
			ID:        "call-1",
			ToolName:  agent.ToolName(name),
			Arguments: agent.ToolArguments(argsJSON),
		}
		return &agent.Completion{ToolCalls: []*agent.ToolCall{call}}, nil
	}
}

func blockAction() completionAction {
	return func(ctx context.Context) (*agent.Completion, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
}

func providedToolChatRequest(instruction string, toolNames ...string) api.ChatRequest {
	tools := make([]api.ProvidedToolRequest, 0, len(toolNames))
	for _, name := range toolNames {
		tools = append(tools, api.ProvidedToolRequest{Name: name, Description: "external tool"})
	}
	return api.ChatRequest{
		UserRequest:         []agent.ContentPart{{Text: "go"}},
		ProvidedToolServers: []api.ProvidedToolServerRequest{{ProvidedTools: tools, Instruction: instruction}},
	}
}

func okResult(text string) api.ProvidedToolResultRequest {
	return api.ProvidedToolResultRequest{Result: []agent.ContentPart{{Text: text}}}
}

func postToolResult(
	t *testing.T,
	env *testEnv,
	id string,
	res api.ProvidedToolResultRequest,
) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/toolresult/"+id, strings.NewReader(mustMarshalBody(t, res)))
	rec := httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	return rec
}

func TestProvidedToolSuccessFlow(t *testing.T) {
	env := newTestEnv(t)
	env.seedSession("s1")
	env.chatModel.setDefault(toolCallAction("ext", `{"q":"x"}`), doneAction("final answer"))

	sh := startStream(t, env.handler, newChatReq(t, "s1", providedToolChatRequest("", "ext")))

	prov := decodeFrame(t, sh.waitForFrame(t, byType(api.ProvidedCall)))
	if prov["tool"] != "ext" {
		t.Errorf("provided_toolcall tool = %v, want ext", prov["tool"])
	}

	rec := postToolResult(t, env, frameString(t, prov, "result_id"), okResult("ok"))
	if rec.Code != http.StatusOK {
		t.Fatalf("resolve status = %d, want 200", rec.Code)
	}

	res := decodeFrame(t, sh.waitForFrame(t, byType(api.ToolResult)))
	if text := firstResultText(t, res); text != "ok" {
		t.Errorf("tool_result text = %q, want ok", text)
	}

	snap := sh.waitDone(t)
	if snap.status != http.StatusOK {
		t.Errorf("status = %d, want 200", snap.status)
	}
}

func TestProvidedToolErrorMessageBecomesAgentMistake(t *testing.T) {
	env := newTestEnv(t)
	env.seedSession("s1")
	env.chatModel.setDefault(toolCallAction("ext", `{}`), doneAction("recovered"))

	sh := startStream(t, env.handler, newChatReq(t, "s1", providedToolChatRequest("", "ext")))
	resultID := frameString(t, decodeFrame(t, sh.waitForFrame(t, byType(api.ProvidedCall))), "result_id")

	errRes := api.ProvidedToolResultRequest{
		Result:     []agent.ContentPart{{Text: "ignored"}},
		ErrMessage: "boom",
	}
	rec := postToolResult(t, env, resultID, errRes)
	if rec.Code != http.StatusOK {
		t.Fatalf("resolve status = %d, want 200", rec.Code)
	}

	sh.waitForFrame(t, byType(api.ToolError))

	snap := sh.waitDone(t)
	if snap.status != http.StatusOK {
		t.Errorf("status = %d, want 200", snap.status)
	}

	calls := env.chatModel.snapshotCalls()
	last := calls[len(calls)-1]
	if !contextContains(last.msgs, "boom") {
		t.Errorf("model context lacks the mistake explanation: %v", last.msgs)
	}
}

func TestProvidedToolTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		env := newTestEnv(t)
		env.seedSession("s1")
		env.chatModel.setDefault(toolCallAction("slow", `{}`), doneAction("after timeout"))

		sh := startStream(t, env.handler, newChatReq(t, "s1", providedToolChatRequest("", "slow")))
		sh.waitForFrame(t, byType(api.ProvidedCall))
		sh.waitForFrame(t, byType(api.ToolError))
		sh.waitDone(t)

		if elapsed := time.Since(start); elapsed < 30*time.Second {
			t.Errorf("tool call finished after %v; expected the 30s response timeout to fire", elapsed)
		}

		calls := env.chatModel.snapshotCalls()
		last := calls[len(calls)-1]
		if !contextContains(last.msgs, "timeout exceed") {
			t.Error("model context lacks the timeout explanation")
		}
	})
}

func TestProvidedToolCancelDuringCall(t *testing.T) {
	env := newTestEnv(t)
	env.seedSession("s1")
	env.chatModel.setDefault(toolCallAction("ext", `{}`), blockAction())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sh := startStream(t, env.handler, newChatReq(t, "s1", providedToolChatRequest("", "ext")).WithContext(ctx))

	sh.waitForFrame(t, byType(api.ProvidedCall))
	cancel()

	sh.waitForFrame(t, byType(api.ToolError))

	exitFrame := decodeFrame(t, sh.waitForFrame(t, byType(api.LoopExit)))
	if cause, ok := exitFrame["cause"]; ok && cause != "" {
		t.Errorf("cancellation must produce an empty cause, got %v", cause)
	}

	snap := sh.waitDone(t)
	if snap.status != http.StatusOK {
		t.Errorf("status = %d, want 200", snap.status)
	}
}

// The client answers the first call only after its 30s window expired. The
// second call of the same tool must time out on its own and never consume
// the stale response.
func TestProvidedToolLateResponseDoesNotLeakIntoNextCall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		env := newTestEnv(t)
		env.seedSession("s1")
		env.chatModel.setDefault(
			toolCallAction("t1", `{}`),
			toolCallAction("t1", `{}`),
			doneAction("end"),
		)

		sh := startStream(t, env.handler, newChatReq(t, "s1", providedToolChatRequest("", "t1")))
		resultID := frameString(t, decodeFrame(t, sh.waitForFrame(t, byType(api.ProvidedCall))), "result_id")
		staleBody := mustMarshalBody(t, okResult("stale"))

		go func() {
			time.Sleep(31 * time.Second)
			req := httptest.NewRequest(http.MethodPost, "/toolresult/"+resultID, strings.NewReader(staleBody))
			env.handler.ServeHTTP(httptest.NewRecorder(), req)
		}()

		sh.waitForFrame(t, byType(api.ProvidedCall))
		sh.waitForFrame(t, byType(api.LoopExit))
		sh.waitDone(t)

		frames := sh.drainFrames(t)
		toolErrs := 0
		staleConsumed := false
		for _, f := range frames {
			if f.data == "" {
				continue
			}
			if byType(api.ToolError)(f) {
				toolErrs++
			}
			if strings.Contains(f.data, "stale") {
				staleConsumed = true
			}
		}

		if elapsed := time.Since(start); elapsed < 60*time.Second {
			t.Errorf(
				"chat finished after %v; the late response leaked into the second call, which must time out on its own",
				elapsed,
			)
		}
		if toolErrs != 2 {
			t.Errorf("expected two tool timeouts, got %d", toolErrs)
		}
		if staleConsumed {
			t.Error("the stale response from the first call satisfied the second call")
		}
	})
}

// Resolving a tool call releases its result id. A repeated POST for the
// same id must be rejected immediately and must not hang the endpoint.
func TestProvidedToolRepeatedPostDoesNotBlock(t *testing.T) {
	env := newTestEnv(t)
	env.seedSession("s1")

	secondStarted := make(chan struct{})
	env.chatModel.setDefault(
		toolCallAction("ext", `{}`),
		func(ctx context.Context) (*agent.Completion, error) {
			close(secondStarted)
			<-ctx.Done()
			return nil, ctx.Err()
		},
	)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sh := startStream(t, env.handler, newChatReq(t, "s1", providedToolChatRequest("", "ext")).WithContext(ctx))

	resultID := frameString(t, decodeFrame(t, sh.waitForFrame(t, byType(api.ProvidedCall))), "result_id")

	rec := postToolResult(t, env, resultID, okResult("x"))
	if rec.Code != http.StatusOK {
		t.Fatalf("first resolve status = %d, want 200", rec.Code)
	}

	// The second model call starts only after the tool call returned,
	// so its waiter is already released.
	<-secondStarted

	secondBody := mustMarshalBody(t, okResult("y"))
	rec2 := httptest.NewRecorder()
	resolved := make(chan struct{})
	go func() {
		req := httptest.NewRequest(http.MethodPost, "/toolresult/"+resultID, strings.NewReader(secondBody))
		env.handler.ServeHTTP(rec2, req)
		close(resolved)
	}()
	select {
	case <-resolved:
	case <-time.After(2 * time.Second):
		t.Fatal("second POST /toolresult blocked forever; a repeated answer must not hang the endpoint")
	}
	if rec2.Code != http.StatusNotFound {
		t.Errorf("second resolve status = %d, want 404", rec2.Code)
	}

	cancel()
	snap := sh.waitDone(t)
	if snap.status != http.StatusOK {
		t.Errorf("status = %d, want 200", snap.status)
	}
}

func TestProvidedToolCrossSessionIsolation(t *testing.T) {
	env := newTestEnv(t)
	env.seedSession("s1")
	env.seedSession("s2")
	env.chatModel.setScript("s1", toolCallAction("ext", `{}`), doneAction("one"))
	env.chatModel.setScript("s2", toolCallAction("ext", `{}`), doneAction("two"))

	body := providedToolChatRequest("", "ext")
	sh1 := startStream(t, env.handler, newChatReq(t, "s1", body))
	sh2 := startStream(t, env.handler, newChatReq(t, "s2", body))

	id1 := frameString(t, decodeFrame(t, sh1.waitForFrame(t, byType(api.ProvidedCall))), "result_id")
	id2 := frameString(t, decodeFrame(t, sh2.waitForFrame(t, byType(api.ProvidedCall))), "result_id")
	if id1 == id2 {
		t.Fatalf("parallel chats received the same result id: %q", id1)
	}

	postToolResult(t, env, id1, okResult("alpha"))
	postToolResult(t, env, id2, okResult("beta"))

	r1 := decodeFrame(t, sh1.waitForFrame(t, byType(api.ToolResult)))
	if text := firstResultText(t, r1); text != "alpha" {
		t.Errorf("session s1 got result %q, want alpha", text)
	}
	r2 := decodeFrame(t, sh2.waitForFrame(t, byType(api.ToolResult)))
	if text := firstResultText(t, r2); text != "beta" {
		t.Errorf("session s2 got result %q, want beta", text)
	}

	snap1 := sh1.waitDone(t)
	snap2 := sh2.waitDone(t)
	if snap1.status != http.StatusOK || snap2.status != http.StatusOK {
		t.Errorf("statuses = %d/%d, want 200/200", snap1.status, snap2.status)
	}
}

// A completed tool call releases its result id; every released id must
// be rejected afterwards. An empty tool_servers list is covered by the
// basic chat flow tests.
func TestReleaseRemovesAllWaiters(t *testing.T) {
	env := newTestEnv(t)
	env.seedSession("s1")
	env.chatModel.setDefault(
		toolCallAction("alpha", `{}`),
		toolCallAction("beta", `{}`),
		doneAction("idle"),
	)

	sh := startStream(t, env.handler, newChatReq(t, "s1", providedToolChatRequest("", "alpha", "beta")))

	released := make([]string, 0, 2)
	for _, name := range []string{"alpha", "beta"} {
		prov := decodeFrame(t, sh.waitForFrame(t, byType(api.ProvidedCall)))
		if prov["tool"] != name {
			t.Fatalf("provided_toolcall tool = %v, want %s", prov["tool"], name)
		}
		id := frameString(t, prov, "result_id")
		rec := postToolResult(t, env, id, okResult("ok"))
		if rec.Code != http.StatusOK {
			t.Fatalf("resolve %s status = %d, want 200", name, rec.Code)
		}
		released = append(released, id)
	}

	snap := sh.waitDone(t)
	if snap.status != http.StatusOK {
		t.Fatalf("status = %d, want 200", snap.status)
	}

	for _, id := range released {
		rec := postToolResult(t, env, id, okResult("late"))
		if rec.Code != http.StatusNotFound {
			t.Errorf("POST /toolresult/%s after release = %d, want 404", id, rec.Code)
		}
	}
}

func TestToolResultEndpointValidation(t *testing.T) {
	env := newTestEnv(t)

	cases := []struct {
		name       string
		id         string
		body       string
		wantStatus int
		wantMsg    string
	}{
		{
			"unknown id",
			"nope",
			mustMarshalBody(t, okResult("x")),
			http.StatusNotFound,
			"resultID does not exist",
		},
		{
			"broken json",
			"id-1",
			"{oops",
			http.StatusBadRequest,
			"broken json",
		},
		{
			"missing result",
			"id-1",
			mustMarshalBody(t, api.ProvidedToolResultRequest{ErrMessage: "x"}),
			http.StatusBadRequest,
			"result content parts required",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/toolresult/"+tc.id, strings.NewReader(tc.body))
			rec := httptest.NewRecorder()
			env.handler.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			if !strings.Contains(rec.Body.String(), tc.wantMsg) {
				t.Errorf("body = %q, want it to contain %q", rec.Body.String(), tc.wantMsg)
			}
		})
	}
}
