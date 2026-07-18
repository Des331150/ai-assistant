package types

import "time"

type MessageType string

const (
	MessageTypeText      MessageType = "text"
	MessageTypeImage     MessageType = "image"
	MessageTypeSticker   MessageType = "sticker"
	MessageTypeDocument  MessageType = "document"
	MessageTypeVoiceNote MessageType = "voice_note"
)

type TurnState string

const (
	TurnStateReceived           TurnState = "RECEIVED"
	TurnStateLLMCalled          TurnState = "LLM_CALLED"
	TurnStateToolCalled         TurnState = "TOOL_CALLED"
	TurnStateToolResultReceived TurnState = "TOOL_RESULT_RECEIVED"
	TurnStateReplyGenerated     TurnState = "REPLY_GENERATED"
	TurnStateDelivered          TurnState = "DELIVERED"
)

var ValidTransitions = map[TurnState][]TurnState{
	TurnStateReceived:           {TurnStateLLMCalled},
	TurnStateLLMCalled:          {TurnStateToolCalled, TurnStateReplyGenerated},
	TurnStateToolCalled:         {TurnStateToolResultReceived},
	TurnStateToolResultReceived: {TurnStateLLMCalled},
	TurnStateReplyGenerated:     {TurnStateDelivered},
	TurnStateDelivered:          {},
}

type IncomingMessage struct {
	ID          string
	From        string
	Type        MessageType
	Text        string
	ImageData   []byte
	ImageMIME   string
	DocumentData []byte
	DocumentMIME string
	DocumentName string
	Timestamp   time.Time
}

type OutgoingMessage struct {
	To   string
	Text string
}

type Conversation struct {
	ID        string
	ContactID string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type Turn struct {
	ID               string
	ConversationID   string
	State            TurnState
	IncomingMessage  IncomingMessage
	LLMRequest      string
	LLMResponse     string
	ToolCalls       []ToolCall
	ToolResults     []ToolResult
	OutgoingMessage *OutgoingMessage
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type ToolCall struct {
	ID        string
	Name      string
	Arguments map[string]any
}

type ToolResult struct {
	ToolCallID string
	Content    string
	IsError    bool
}

type SafetyLabel string

const (
	SafetySafeToRetry    SafetyLabel = "SAFE_TO_RETRY"
	SafetyUnsafeToRetry  SafetyLabel = "UNSAFE_TO_BLIND_RETRY"
)

type ToolSchema struct {
	Name        string
	Description string
	Parameters  map[string]any
	Safety      SafetyLabel
}

type LLMRequest struct {
	SystemPrompt string
	Messages     []LLMMessage
	Tools        []ToolSchema
}

type LLMMessage struct {
	Role    string
	Content string
	Images  []ImageContent
}

type ImageContent struct {
	Data     []byte
	MIMEType string
}

type LLMToolCall struct {
	ID        string
	Name      string
	Arguments map[string]any
}

type LLMResponse struct {
	Content   string
	ToolCalls []LLMToolCall
	Usage     *LLMUsage
}

type LLMUsage struct {
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
}

type Config struct {
	OpenRouterAPIKey     string
	OpenRouterModel      string
	ComposioAPIKey       string
	ComposioBaseURL      string
	DatabaseURL          string
	WhatsAppPhoneNumber  string
	MaxTurnsRaw          int
	ContextWindow        int
}

type Logger interface {
	Info(msg string, args ...any)
	Error(msg string, args ...any)
	Warn(msg string, args ...any)
}
