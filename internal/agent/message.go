package agent

import (
	"encoding/base64"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

type Role string

const (
	UserMessageRole   Role = "user"
	AgentMessageRole  Role = "agent"
	ToolMessageRole   Role = "tool"
	SystemMessageRole Role = "system"
)

type Message interface {
	Role() Role
	Content() []ContentPart
	SetContent([]ContentPart)
	String() string
}

type ContentPart struct {
	Text     string `json:"text"`
	ImageURL string `json:"image_url"`
	// InputAudio
	// File
}

type AllowedMIME string

const (
	Png  AllowedMIME = "image/png"
	Jpeg AllowedMIME = "image/jpeg"
	Webp AllowedMIME = "image/webp"
	Bmp  AllowedMIME = "image/bmp"
)

func NewImageContent(mimeType AllowedMIME, data []byte) (ContentPart, error) {
	encoded := base64.StdEncoding.EncodeToString(data)

	// validate mime type
	if !slices.Contains([]AllowedMIME{Png, Jpeg, Webp, Bmp}, mimeType) {
		return ContentPart{}, fmt.Errorf("type %s is not allowed", mimeType)
	}

	return ContentPart{
		ImageURL: fmt.Sprintf("data:%s;base64,%s", mimeType, encoded),
	}, nil
}

func NewContent[T string | []ContentPart](content T) []ContentPart {
	var contentParts []ContentPart
	switch v := any(content).(type) {
	case string:
		contentParts = []ContentPart{{Text: v}}
	case []ContentPart:
		contentParts = v
	}
	return contentParts
}

type messageBase struct {
	role    Role
	content []ContentPart
}

func newMessageBase[T string | []ContentPart](role Role, content T) messageBase {
	return messageBase{
		role:    role,
		content: NewContent(content),
	}
}

func (b *messageBase) String() string {
	var textParts strings.Builder
	for _, c := range b.content {
		textParts.WriteString(c.Text)
	}

	return fmt.Sprintf("%s:\n%s\n\n", b.role, textParts.String())
}

func (b *messageBase) Role() Role {
	return b.role
}

func (b *messageBase) Content() []ContentPart {
	return b.content
}

func (b *messageBase) SetContent(cp []ContentPart) {
	b.content = cp
}

type UserMessage struct {
	messageBase
}

func NewUserMessage[T string | []ContentPart](content T) *UserMessage {
	return &UserMessage{
		messageBase: newMessageBase(UserMessageRole, content),
	}
}

type AgentMessage struct { //nolint: revive // Message is a already interface this is a roled message
	messageBase

	toolCalls []*ToolCall
}

func NewAgentMessage[T string | []ContentPart](content T, tc []*ToolCall) *AgentMessage {
	return &AgentMessage{
		messageBase: newMessageBase(AgentMessageRole, content),
		toolCalls:   tc,
	}
}

func (b *AgentMessage) ToolCalls() []*ToolCall {
	return b.toolCalls
}

func (b *AgentMessage) String() string {
	toolCalls := ""
	if len(b.toolCalls) > 0 {
		toolCalls = toolCallsString(b.toolCalls)
	}
	return fmt.Sprintf("%s%s\n\n", b.messageBase.String(), toolCalls)
}

type ToolResultMessage struct {
	messageBase

	toolCallID string
}

func NewToolResultMessage(res *ToolResult) *ToolResultMessage {
	return &ToolResultMessage{
		toolCallID:  res.ID,
		messageBase: newMessageBase(ToolMessageRole, res.Result),
	}
}

func (m *ToolResultMessage) ToolCallID() string {
	return m.toolCallID
}

type SystemMessage struct {
	messageBase
}

func NewSystemMessage[T string | []ContentPart](content T) *SystemMessage {
	return &SystemMessage{
		messageBase: newMessageBase(SystemMessageRole, content),
	}
}

func toolCallsString(calls []*ToolCall) string {
	var sb strings.Builder
	sb.WriteString("<tool-calls>")
	for _, call := range calls {
		sb.WriteString(call.String())
	}
	sb.WriteString("</tool-calls>")
	return sb.String()
}

func StringifyConversation(messages []Message) string {
	var sb strings.Builder
	for _, msg := range messages {
		sb.WriteString(msg.String())
	}
	return sb.String()
}

func ExcludeToolCallsData(msgs []Message, toolNames []ToolName) []Message {
	eliminationCallsID := map[string]struct{}{}
	toolNameSet := map[ToolName]struct{}{}

	for _, name := range toolNames {
		toolNameSet[name] = struct{}{}
	}

	for _, m := range msgs {
		agentMessage, ok := m.(*AgentMessage)
		if !ok {
			continue
		}
		for _, tc := range agentMessage.ToolCalls() {
			if _, found := toolNameSet[tc.ToolName]; found {
				eliminationCallsID[tc.ID] = struct{}{}
			}
		}
	}

	return slices.DeleteFunc(msgs, func(msg Message) bool {
		if toolMessage, ok := msg.(*ToolResultMessage); ok {
			_, found := eliminationCallsID[toolMessage.ToolCallID()]
			return found
		}
		return false
	})
}

var (
	ErrDiffirentTypes      = errors.New("messages types is diffirent")
	ErrCantMergeToolResult = errors.New("tool result messages cant be merged")
)

func MergeMatchedPair(a, b Message) (Message, error) {
	if reflect.TypeOf(a) != reflect.TypeOf(b) {
		return nil, ErrDiffirentTypes
	}

	content := slices.Concat(a.Content(), b.Content())

	switch typedA := a.(type) {
	case *UserMessage:
		return NewUserMessage(content), nil

	case *AgentMessage:
		callsA := typedA.ToolCalls()
		callsB := b.(*AgentMessage).ToolCalls() //nolint:errcheck // this way is guaranteed safe cast
		toolCalls := slices.Concat(callsA, callsB)

		return NewAgentMessage(content, toolCalls), nil
	case *SystemMessage:
		return NewSystemMessage(content), nil
	case *ToolResultMessage:
		return nil, ErrCantMergeToolResult
	}

	return nil, fmt.Errorf("merge messages: unknown type of message %T", a)
}

func CollapseMatched(messages []Message) []Message {
	if len(messages) == 0 {
		return messages
	}

	mergedMessages := []Message{messages[0]}

	for _, next := range messages[1:] {
		last := mergedMessages[len(mergedMessages)-1]

		mergedPair, err := MergeMatchedPair(last, next)
		if err != nil {
			// expected message is buisness logic execptions when messages cant
			// be merged so we just go ahead without any merge
			mergedMessages = append(mergedMessages, next)
			continue
		}

		mergedMessages[len(mergedMessages)-1] = mergedPair
	}

	return mergedMessages
}

func roleSafePushback(
	messages []Message,
	newFirstMessage Message,
) []Message {
	firstMessage := messages[0]

	if firstMessage.Role() == newFirstMessage.Role() {
		prevFirstContent := firstMessage.Content()
		newFirstContent := newFirstMessage.Content()

		contentUnion := slices.Concat(prevFirstContent, newFirstContent)
		firstMessage.SetContent(contentUnion)

		return messages
	}

	newStack := []Message{}
	newStack = append(newStack, newFirstMessage)
	newStack = append(newStack, messages...)
	return newStack
}
