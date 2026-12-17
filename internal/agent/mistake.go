package agent

import "fmt"

// for context it must starts from agent
// e.g. MistakeError can be UserMistakeError? MistakeError is too vague
type AgentMistakeError struct {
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

func (e *AgentMistakeError) Error() string   { return "Agent make mistakes" }
func (e *AgentMistakeError) Message() string { return e.msg }
