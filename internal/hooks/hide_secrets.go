package hooks

import (
	"ard/internal/agent"
	"context"
)

type Replacer interface {
	Replace(text string) string
}

var _ agent.CompletionHook = (*NeverTypeSecretsHook)(nil)

type NeverTypeSecretsHook struct {
	r Replacer
}

func NewNeverTypeSecretsHook(r Replacer) *NeverTypeSecretsHook {
	return &NeverTypeSecretsHook{r: r}
}

func (h *NeverTypeSecretsHook) Apply(
	_ context.Context,
	c *agent.Completion,
) (*agent.Completion, error) {
	c.Content = h.r.Replace(c.Content)
	return c, nil
}

var _ agent.ToolCallHook = (*NeverToolCallSecretsHook)(nil)

type NeverToolCallSecretsHook struct {
	r Replacer
}

func NewNeverToolCallSecretsHook(r Replacer) *NeverToolCallSecretsHook {
	return &NeverToolCallSecretsHook{r: r}
}

func (h *NeverToolCallSecretsHook) Apply(
	_ context.Context,
	c *agent.PreToolCall,
) (*agent.PreToolCall, error) {
	stringArgs := string(c.Arguments)
	safeString := h.r.Replace(stringArgs)
	c.Arguments = []byte(safeString)

	return c, nil
}

var _ agent.ToolResultHook = (*NeverReadSecretsHook)(nil)

type NeverReadSecretsHook struct {
	r Replacer
}

func NewNeverReadSecretsHook(r Replacer) *NeverReadSecretsHook {
	return &NeverReadSecretsHook{r: r}
}

func (h *NeverReadSecretsHook) Apply(
	_ context.Context,
	c *agent.PostToolCall,
) (*agent.PostToolCall, error) {
	safeCps := []agent.ContentPart{}
	for _, cp := range c.Result {
		safe := h.r.Replace(cp.Text)
		safeCps = append(safeCps, agent.ContentPart{Text: safe, ImageURL: cp.ImageURL})
	}

	c.Result = safeCps

	return c, nil
}
