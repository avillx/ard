package hooks

import (
	"ard/internal/agent"
	"context"
)

var _ agent.ToolResultHook = (*ContentSizeLimitHook)(nil)

const (
	percentScale     = 100
	bytesPerKilobyte = 1024
)

type ContentSizeLimitHook struct {
	limitBytes int
}

func NewContentSizeLimitHook(limit int) *ContentSizeLimitHook {
	return &ContentSizeLimitHook{limitBytes: limit}
}

func (h *ContentSizeLimitHook) Apply(
	_ context.Context,
	tc *agent.PostToolCall,
) (*agent.PostToolCall, error) {
	// validation
	var buf []byte
	for _, p := range tc.Result {
		buf = append(buf, []byte(p.Text)...)
	}

	if len(buf) <= h.limitBytes {
		return tc, nil
	}

	// truncation
	truncatedContent := agent.NewContent(string(buf[:h.limitBytes]))

	var imagesContent []agent.ContentPart
	for _, p := range tc.Result {
		if p.ImageURL != "" {
			imagesContent = append(imagesContent, agent.ContentPart{ImageURL: p.ImageURL})
		}
	}
	truncatedContent = append(truncatedContent, imagesContent...)
	tc.Result = truncatedContent

	// representation
	keptPercent := h.limitBytes * percentScale / len(buf)
	err := agent.NewAgentMistakeErrorf(
		"result is over %d kb, and was truncated to %d%%",
		h.limitBytes/bytesPerKilobyte, // repr in kilobites
		keptPercent,
	)

	return tc, err
}
