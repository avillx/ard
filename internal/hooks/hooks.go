package hooks

import (
	"ard/internal/files"
	"path/filepath"
)

const _24kb = 24 * 1024

func NewAgentHooks(
	todoChecker todoSoloveChecker,
	r Replcaer,
) []any {
	agentFileAccessHook, err := newAgentFileAccessHook()
	if err != nil {
		panic(err)
	}
	shellHook, err := NewShellHook()
	if err != nil {
		panic(err)
	}
	return []any{
		agentFileAccessHook,
		shellHook,
		NewUndoneTodoHook(todoChecker),
		&ContentSizeLimitHook{limitBytes: _24kb},
		&NeverReadSecretsHook{r},
		&NeverToolCallSecretsHook{r},
		&NeverTypeSecretsHook{r},
	}
}

func newAgentFileAccessHook() (*FileAccessHook, error) {
	return NewFileAccessHook([]Rule{
		{Pattern: files.AgentLogFile, Access: Read},
		{Pattern: files.SecretsConfigFileName, Access: Read},
		{Pattern: files.ProfileConfigFilePath, Access: No},
		{Pattern: filepath.Join(files.SessionsDir, "**"), Access: No},
		{Pattern: filepath.Join(files.ActivityDir, "**"), Access: Read},
		{Pattern: "**", Access: Write},
	}...)
}
