package hooks

import (
	"ard/internal/agent"
	"ard/internal/files"
	"ard/internal/logging"
	"path/filepath"
)

const _24kb = 24 * 1024

func NewAgentHooks(
	todoStorage todoStorage,
	r Replcaer,
) ([]any, error) {

	agentFileAccessHook, err := newAgentFileAccessHook()
	if err != nil {
		return nil, err
	}

	shellHook, err := NewShellHook()
	if err != nil {
		return nil, err
	}

	return []any{
		agentFileAccessHook,
		shellHook,
		NewUndoneTodoHook(todoStorage),
		&ContentSizeLimitHook{limitBytes: _24kb},
		&NeverReadSecretsHook{r},
		&NeverToolCallSecretsHook{r},
		&NeverTypeSecretsHook{r},
	}, nil
}

func NewMemoryHooksResolver(
	indexer agent.MemoryIndexer,
) (func() []any, error) {
	// for validation path patterns
	_, err := newMemoryHooks(indexer)
	if err != nil {
		return nil, err
	}

	// produce factory
	return func() []any {
		hooks, _ := newMemoryHooks(indexer)
		return hooks
	}, nil
}

func newMemoryHooks(
	indexer agent.MemoryIndexer,
) ([]any, error) {
	accessRules := []Rule{
		{Pattern: filepath.Join(files.ActivityFolder, "**"), Access: Read},
		{Pattern: filepath.Join(files.MemoryFolder, "**"), Access: Write},
	}

	accessHook, err := NewFileAccessHook(accessRules...)
	if err != nil {
		return nil, err
	}

	return []any{
		accessHook,
		&OnlyValidMemoryFrontmatterHook{indexer: indexer},
		&EmptyAnswerHook{},
	}, nil
}

func newAgentFileAccessHook() (*FileAccessHook, error) {
	return NewFileAccessHook([]Rule{
		{Pattern: logging.AgentLogFile, Access: Read},
		{Pattern: files.SecretsConfigFile, Access: Read},
		{Pattern: files.ProfileFilePath, Access: No},
		{Pattern: filepath.Join(files.SessionsFolder, "**"), Access: No},
		{Pattern: filepath.Join(files.ActivityFolder, "**"), Access: Read},
		{Pattern: "**", Access: Write},
	}...)
}
