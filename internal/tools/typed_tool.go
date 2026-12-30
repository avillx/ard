package tools

import (
	"ard/internal/agent"
	"context"
	"encoding/json"
	"log/slog"
	"reflect"
	"sync"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
)

var _ agent.Tool = (*typedTool[any])(nil)

type rawTool[T any] interface {
	Name() agent.ToolName
	Description() string
	CallWith(context.Context, T) ([]agent.ContentPart, error)
}

type typedTool[T any] struct {
	rawTool[T]

	cachedSchema    *jsonschema.Schema
	cachedSchemaMap map[string]any

	logger *slog.Logger
	mu     sync.Mutex
}

func NewTypedTool[T any](t rawTool[T], logger *slog.Logger) *typedTool[T] {
	return &typedTool[T]{
		rawTool:         t,
		cachedSchemaMap: map[string]any{},
		logger:          logger,
	}
}

func (t *typedTool[T]) Schema() map[string]any {
	schema, err := t.schema()
	if err != nil {
		t.logger.Error("schema is broken", "tool", t.Name(), "error", err)
		return t.cachedSchemaMap
	}
	return schema
}

func (t *typedTool[T]) schema() (map[string]any, error) {
	typeSchemas := map[reflect.Type]*jsonschema.Schema{}

	if schemaTyper, ok := t.rawTool.(interface {
		TypesSchemas() map[reflect.Type]*jsonschema.Schema
	}); ok {
		typeSchemas = schemaTyper.TypesSchemas()
	}

	schema, err := jsonschema.For[T](&jsonschema.ForOptions{TypeSchemas: typeSchemas})
	if err != nil {
		return nil, err
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	if jsonschema.Equal(t.cachedSchema, schema) {
		return t.cachedSchemaMap, nil
	}

	marshalled, err := json.Marshal(schema)
	if err != nil {
		return nil, err
	}

	var unmarshalled map[string]any
	if err := json.Unmarshal(marshalled, &unmarshalled); err != nil {
		return nil, err
	}

	t.cachedSchema = schema
	t.cachedSchemaMap = unmarshalled

	return unmarshalled, nil
}

func (t *typedTool[T]) Call(ctx context.Context, rawArgs agent.ToolArguments) ([]agent.ContentPart, error) {
	var args T
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return nil, agent.NewAgentMistakeErrorf("invalid json arguments: %v", err)
	}

	return t.CallWith(ctx, args)
}

var _ agent.ToolWithSelfAwareTimeout = (*typedToolWithTimeout[any])(nil)

type typedToolWithTimeout[T any] struct {
	*typedTool[T]

	timeout time.Duration
}

func NewTypedToolWithTimeout[T any](t rawTool[T], timeout time.Duration, logger *slog.Logger) *typedToolWithTimeout[T] {
	return &typedToolWithTimeout[T]{
		typedTool: NewTypedTool(t, logger),
		timeout:   timeout,
	}
}

func (t *typedToolWithTimeout[T]) TimeOut() time.Duration {
	return t.timeout
}
