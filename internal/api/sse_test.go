package api_test

import (
	"ard/internal/agent"
	"ard/internal/api"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSSEBasicFlowAndHeaders(t *testing.T) {
	env := newTestEnv(t)
	env.seedSession("s1")
	env.chatModel.setDefault(doneAction("hello world"))

	sh := startStream(t, env.handler, newChatReq(t, "s1", basicChatRequest()))
	snap := sh.waitDone(t)
	frames := sh.drainFrames(t)

	if snap.status != http.StatusOK {
		t.Fatalf("status = %d, want 200", snap.status)
	}
	if ct := snap.header.Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("Content-Type = %q, want text/event-stream", ct)
	}
	if cc := snap.header.Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("Cache-Control = %q, want no-cache", cc)
	}
	if conn := snap.header.Get("Connection"); conn != "keep-alive" {
		t.Errorf("Connection = %q, want keep-alive", conn)
	}

	var completeFound, loopExitFound, doneFound bool
	for _, f := range frames {
		if f.errPayload != "" {
			t.Errorf("unexpected error frame: %s", f.errPayload)
		}
		switch {
		case f.done:
			doneFound = true
		case f.data != "":
			m := decodeFrame(t, f)
			switch m["type"] {
			case "complete":
				completeFound = true
				if m["completion"] != "hello world" {
					t.Errorf("complete frame completion = %v, want %q", m["completion"], "hello world")
				}
			case "loop_exit":
				loopExitFound = true
			}
		}
	}
	if !completeFound || !loopExitFound || !doneFound {
		t.Errorf("missing frames: complete=%v loop_exit=%v done=%v", completeFound, loopExitFound, doneFound)
	}
}

func TestSSEStreamTerminatorIsProperlyClosed(t *testing.T) {
	env := newTestEnv(t)
	env.seedSession("s1")
	env.chatModel.setDefault(doneAction("bye"))

	sh := startStream(t, env.handler, newChatReq(t, "s1", basicChatRequest()))
	snap := sh.waitDone(t)

	if !strings.HasSuffix(snap.body, "data: [DONE]\n\n") {
		t.Errorf("stream must terminate with \"data: [DONE]\\n\\n\"; got tail %q", tail(snap.body, 40))
	}
}

func TestSSEBrokenJSONReturns400(t *testing.T) {
	env := newTestEnv(t)
	env.seedSession("s1")

	rec := httptest.NewRecorder()
	env.handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/chat/s1", strings.NewReader("{oops")))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func TestSSEEmptyUserRequestReturns400(t *testing.T) {
	env := newTestEnv(t)
	env.seedSession("s1")

	rec := httptest.NewRecorder()
	env.handler.ServeHTTP(rec, newChatReq(t, "s1", api.ChatRequest{}))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func TestChatRequestReachesAgent(t *testing.T) {
	env := newTestEnv(t)
	env.seedSession("s1")
	env.chatModel.setDefault(doneAction("ack"))

	req := api.ChatRequest{
		UserRequest: []agent.ContentPart{{Text: "hello-agent"}},
		Logging:     true,
		ProvidedToolServers: []api.ProvidedToolServerRequest{
			{ProvidedTools: []api.ProvidedToolRequest{{Name: "ext", Description: "d"}}},
		},
	}
	sh := startStream(t, env.handler, httptest.NewRequest(http.MethodPost, "/chat/s1",
		strings.NewReader(mustMarshalBody(t, req))))
	snap := sh.waitDone(t)
	frames := sh.drainFrames(t)

	if snap.status != http.StatusOK {
		t.Fatalf("status = %d, want 200", snap.status)
	}
	for _, f := range frames {
		if f.errPayload != "" {
			t.Errorf("unexpected error frame: %s", f.errPayload)
		}
	}

	calls := env.chatModel.snapshotCalls()
	if len(calls) == 0 {
		t.Fatal("model was never called")
	}
	if !contextContains(calls[0].msgs, "hello-agent") {
		t.Error("user_request did not reach the agent")
	}
	toolReached := false
	for _, name := range calls[0].tools {
		if name == "ext" {
			toolReached = true
		}
	}
	if !toolReached {
		t.Errorf("tool_servers did not reach the agent: %v", calls[0].tools)
	}
}
