package tools_test

import (
	"ard/internal/agent"
	"ard/internal/tools"
	"bytes"
	"context"
	"log/slog"
	"reflect"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
)

type echoArgs struct {
	Message string `json:"message"`
	Count   int    `json:"count"`
}

type echoRawTool struct {
	got      echoArgs
	called   bool
	response []agent.ContentPart
}

func (e *echoRawTool) Name() agent.ToolName { return "echo" }
func (e *echoRawTool) Description() string  { return "echoes the message back" }
func (e *echoRawTool) CallWith(_ context.Context, args echoArgs) ([]agent.ContentPart, error) {
	e.got = args
	e.called = true
	return e.response, nil
}

type brokenArgs struct {
	Stream chan int `json:"stream"`
}

type brokenRawTool struct{}

func (b *brokenRawTool) Name() agent.ToolName { return "broken" }
func (b *brokenRawTool) Description() string  { return "has an unsupported field type" }

func (b *brokenRawTool) CallWith(_ context.Context, _ brokenArgs) ([]agent.ContentPart, error) {
	return nil, nil
}

type dynamicArgs struct {
	Value taggedValue `json:"value"`
}

type taggedValue string

type dynamicRawTool struct {
	typeSchemas map[reflect.Type]*jsonschema.Schema
}

func (d *dynamicRawTool) Name() agent.ToolName { return "dynamic" }
func (d *dynamicRawTool) Description() string  { return "schema depends on TypesSchemas" }
func (d *dynamicRawTool) TypesSchemas() map[reflect.Type]*jsonschema.Schema {
	return d.typeSchemas
}

func (d *dynamicRawTool) CallWith(_ context.Context, _ dynamicArgs) ([]agent.ContentPart, error) {
	return nil, nil
}

func newTestLogger(buf *bytes.Buffer) *slog.Logger {
	return slog.New(slog.NewTextHandler(buf, nil))
}

func TestTypedTool_Call_InvalidJSON(t *testing.T) {
	raw := &echoRawTool{}
	var tool agent.Tool = tools.NewTypedTool(raw, newTestLogger(&bytes.Buffer{}))

	_, err := tool.Call(context.Background(), agent.ToolArguments(`{"message":`))
	if err == nil {
		t.Fatal("expected an error for invalid json, got nil")
	}

	if _, ok := err.(*agent.AgentMistakeError); !ok {
		t.Fatalf("expected *agent.AgentMistakeError, got %T: %v", err, err)
	}
	if raw.called {
		t.Fatal("CallWith must not be invoked when json is invalid")
	}
}

func TestTypedTool_Call_ValidJSON(t *testing.T) {
	raw := &echoRawTool{response: []agent.ContentPart{{Text: "hello:3"}}}
	var tool agent.Tool = tools.NewTypedTool(raw, newTestLogger(&bytes.Buffer{}))

	parts, err := tool.Call(context.Background(), agent.ToolArguments(`{"message":"hello","count":3}`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !raw.called {
		t.Fatal("CallWith was not invoked")
	}
	if raw.got != (echoArgs{Message: "hello", Count: 3}) {
		t.Fatalf("CallWith received wrong args: %#v", raw.got)
	}
	if len(parts) != 1 || parts[0].Text != "hello:3" {
		t.Fatalf("unexpected content parts: %#v", parts)
	}
}

func TestTypedTool_Schema_CachedSameInstance(t *testing.T) {
	var tool agent.Tool = tools.NewTypedTool(&echoRawTool{}, newTestLogger(&bytes.Buffer{}))

	first := tool.Schema()
	second := tool.Schema()

	if !reflect.DeepEqual(first, second) {
		t.Fatalf("repeated Schema() calls differ:\n first:  %#v\n second: %#v", first, second)
	}
	if reflect.ValueOf(first).Pointer() != reflect.ValueOf(second).Pointer() {
		t.Fatal("expected Schema() to return the same cached map instance on repeated calls")
	}
}

func TestTypedTool_Schema_Idempotent(t *testing.T) {
	t.Run("no change expected: repeated calls are cached", func(t *testing.T) {
		var tool agent.Tool = tools.NewTypedTool(&echoRawTool{}, newTestLogger(&bytes.Buffer{}))

		first := tool.Schema()
		for i := range 3 {
			next := tool.Schema()
			if !reflect.DeepEqual(first, next) {
				t.Fatalf("call %d differs from first:\n first: %#v\n next:  %#v", i+2, first, next)
			}
			if reflect.ValueOf(first).Pointer() != reflect.ValueOf(next).Pointer() {
				t.Fatalf("call %d returned a different map instance than the cached one", i+2)
			}
		}
	})

	t.Run("change expected: TypesSchemas change rebuilds the cache", func(t *testing.T) {
		raw := &dynamicRawTool{
			typeSchemas: map[reflect.Type]*jsonschema.Schema{
				reflect.TypeFor[taggedValue](): {Type: "string"},
			},
		}
		var tool agent.Tool = tools.NewTypedTool(raw, newTestLogger(&bytes.Buffer{}))

		first := tool.Schema()

		raw.typeSchemas = map[reflect.Type]*jsonschema.Schema{
			reflect.TypeFor[taggedValue](): {Type: "integer"},
		}
		second := tool.Schema()

		if reflect.DeepEqual(first, second) {
			t.Fatal("expected schema to update after TypesSchemas changed, but it stayed cached")
		}
		valueProp := first["properties"].(map[string]any)["value"].(map[string]any)
		if valueProp["type"] != "string" {
			t.Fatalf("expected initial value type %q, got %v", "string", valueProp["type"])
		}
		valueProp = second["properties"].(map[string]any)["value"].(map[string]any)
		if valueProp["type"] != "integer" {
			t.Fatalf("expected updated value type %q, got %v", "integer", valueProp["type"])
		}

		third := tool.Schema()
		if !reflect.DeepEqual(second, third) {
			t.Fatalf(
				"after rebuild, repeated Schema() calls must be stable:\n second: %#v\n third:  %#v",
				second,
				third,
			)
		}
	})
}

func TestTypedTool_Schema_BrokenLogsAndReturnsEmpty(t *testing.T) {
	buf := &bytes.Buffer{}
	var tool agent.Tool = tools.NewTypedTool(&brokenRawTool{}, newTestLogger(buf))

	schema := tool.Schema()

	if len(schema) != 0 {
		t.Fatalf("expected empty schema map for broken tool, got %#v", schema)
	}
	logs := buf.String()
	if !strings.Contains(logs, "schema is broken") {
		t.Fatalf("expected %q to be logged, got: %s", "schema is broken", logs)
	}
	if !strings.Contains(logs, "unsupported") {
		t.Fatalf("expected the underlying jsonschema error to be logged, got: %s", logs)
	}
}
