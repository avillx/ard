package agent

import (
	"encoding/base64"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

var (
	// ErrDifferentTypes is returned when message merge fails because of different types.
	ErrDifferentTypes = errors.New("message types are different")

	// ErrCannotMergeToolResult is returned when trying to merge tool result message.
	ErrCannotMergeToolResult = errors.New("tool result messages can't be merged")

	// ErrBadMIMEType is returned when trying to create new message with unsupported mime.
	ErrBadMIMEType = errors.New("is not allowed mime type")

	// ErrUnknownMessageRole is returned when MergeMatchedPair receives unknown message type.
	ErrUnknownMessageRole = errors.New("unknown type of message")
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
		return ContentPart{}, fmt.Errorf("%s: %w", mimeType, ErrBadMIMEType)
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
	var sb strings.Builder
	for _, c := range b.content {
		fmt.Fprintf(&sb, "%s\n\n", c.Text)
	}

	return fmt.Sprintf("%s:\n%s\n\n", b.role, sb.String())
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

type AgentMessage struct { //nolint: revive // Message is already an interface this is a roled message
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
	var sb strings.Builder
	fmt.Fprintf(&sb, "%s\n", b.messageBase.String())
	if len(b.toolCalls) > 0 {
		fmt.Fprintf(&sb, "%s\n", toolCallsString(b.toolCalls))
	}
	return sb.String()
}

func toolCallsString(calls []*ToolCall) string {
	var sb strings.Builder
	for _, call := range calls {
		fmt.Fprintf(&sb, "%s\n", call.String())
	}
	return fmt.Sprintf("<tool-calls>%s</tool-calls>", sb.String())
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

func StringifyConversation(messages []Message) string {
	var sb strings.Builder
	for _, msg := range messages {
		sb.WriteString(msg.String())
	}
	return sb.String()
}

func MergeMatchedPair(a, b Message) (Message, error) {
	if reflect.TypeOf(a) != reflect.TypeOf(b) {
		return nil, ErrDifferentTypes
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
		return nil, ErrCannotMergeToolResult
	}

	return nil, fmt.Errorf("merge message type %T: %w", a, ErrUnknownMessageRole)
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
			// expected message is business logic exceptions when messages can't
			// be merged so we just go ahead without any merge
			mergedMessages = append(mergedMessages, next)
			continue
		}

		mergedMessages[len(mergedMessages)-1] = mergedPair
	}

	return mergedMessages
}

func RoleSafePushback(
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
