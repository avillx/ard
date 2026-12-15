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
	indexer agent.MemoryIndexer,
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
		&OnlyValidMemoryFrontmatterHook{indexer: indexer},
		&ContentSizeLimitHook{limitBytes: _24kb},
		&NeverReadSecretsHook{r},
		&NeverToolCallSecretsHook{r},
		&NeverTypeSecretsHook{r},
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
