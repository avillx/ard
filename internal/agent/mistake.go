package agent

import "fmt"

var _ error = (*AgentMistakeError)(nil)

type AgentMistakeError struct { //nolint: revive // agent.MistakeError is too vague.
	msg string
}

func NewAgentMistakeError(msg string) error {
	return &AgentMistakeError{
		msg: msg,
	}
}

func NewAgentMistakeErrorf(format string, arg ...any) error {
	return &AgentMistakeError{
		msg: fmt.Sprintf(format, arg...),
	}
}

func (e *AgentMistakeError) Error() string   { return "Agent makes mistakes" }
func (e *AgentMistakeError) Message() string { return e.msg }
