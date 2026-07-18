package router_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/ai-assistant/whatsapp-agent/internal/router"
	"github.com/ai-assistant/whatsapp-agent/internal/types"
)

type mockStore struct {
	mu             sync.Mutex
	conversations  map[string]*types.Conversation
	turns          map[string]*types.Turn
	history        map[string][]types.Turn
	summaries      map[string]string
	processed      map[string]bool
	nextTurnID     int
	errOnGetConv   error
	errOnCreateTurn error
	errOnUpdateTurn error
}

func newMockStore() *mockStore {
	return &mockStore{
		conversations: make(map[string]*types.Conversation),
		turns:         make(map[string]*types.Turn),
		history:       make(map[string][]types.Turn),
		summaries:     make(map[string]string),
		processed:     make(map[string]bool),
		nextTurnID:    1,
	}
}

func (m *mockStore) GetConversation(_ context.Context, contactID string) (*types.Conversation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.errOnGetConv != nil {
		return nil, m.errOnGetConv
	}
	for _, c := range m.conversations {
		if c.ContactID == contactID {
			return c, nil
		}
	}
	return nil, errors.New("not found")
}

func (m *mockStore) CreateConversation(_ context.Context, contactID string) (*types.Conversation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c := &types.Conversation{
		ID:        "conv_" + contactID,
		ContactID: contactID,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	m.conversations[c.ID] = c
	return c, nil
}

func (m *mockStore) GetActiveTurn(_ context.Context, conversationID string) (*types.Turn, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, t := range m.turns {
		if t.ConversationID == conversationID && t.State != types.TurnStateDelivered {
			return t, nil
		}
	}
	return nil, nil
}

func (m *mockStore) CreateTurn(_ context.Context, turn *types.Turn) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.errOnCreateTurn != nil {
		return m.errOnCreateTurn
	}
	turn.ID = "turn_" + turn.ConversationID + "_" + turn.IncomingMessage.ID
	turn.CreatedAt = time.Now()
	turn.UpdatedAt = time.Now()
	m.turns[turn.ID] = turn
	return nil
}

func (m *mockStore) UpdateTurn(_ context.Context, turn *types.Turn) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.errOnUpdateTurn != nil {
		return m.errOnUpdateTurn
	}
	turn.UpdatedAt = time.Now()
	m.turns[turn.ID] = turn
	return nil
}

func (m *mockStore) GetHistory(_ context.Context, conversationID string, limit int) ([]types.Turn, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	h := m.history[conversationID]
	if len(h) > limit {
		h = h[len(h)-limit:]
	}
	return h, nil
}

func (m *mockStore) GetSummary(_ context.Context, conversationID string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.summaries[conversationID], nil
}

func (m *mockStore) SaveSummary(_ context.Context, conversationID string, summary string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.summaries[conversationID] = summary
	return nil
}

func (m *mockStore) IsDuplicate(_ context.Context, messageID string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.processed[messageID], nil
}

func (m *mockStore) MarkProcessed(_ context.Context, messageID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.processed[messageID] = true
	return nil
}

type mockLLM struct {
	mu          sync.Mutex
	responses   []*types.LLMResponse
	err         error
	callCount   int
}

func newMockLLM(response string) *mockLLM {
	return &mockLLM{
		responses: []*types.LLMResponse{{Content: response}},
	}
}

func (m *mockLLM) addToolResponse(response string, toolCalls ...types.LLMToolCall) *mockLLM {
	m.mu.Lock()
	defer m.mu.Unlock()
	resp := &types.LLMResponse{Content: response}
	if len(toolCalls) > 0 {
		resp.ToolCalls = toolCalls
	}
	m.responses = append(m.responses, resp)
	return m
}

func (m *mockLLM) Chat(_ context.Context, req *types.LLMRequest) (*types.LLMResponse, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.callCount++
	if m.err != nil {
		return nil, m.err
	}
	if m.callCount <= len(m.responses) {
		return m.responses[m.callCount-1], nil
	}
	return m.responses[len(m.responses)-1], nil
}

type mockTools struct {
	mu      sync.Mutex
	schemas []types.ToolSchema
	results map[string]*types.ToolResult
	err     error
}

func newMockTools() *mockTools {
	return &mockTools{
		results: make(map[string]*types.ToolResult),
	}
}

func (m *mockTools) ListTools(_ context.Context) ([]types.ToolSchema, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.schemas, nil
}

func (m *mockTools) ExecuteTool(_ context.Context, tc types.ToolCall) (*types.ToolResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return nil, m.err
	}
	if r, ok := m.results[tc.Name]; ok {
		return r, nil
	}
	return &types.ToolResult{ToolCallID: tc.ID, Content: "Tool executed successfully"}, nil
}

type mockSender struct {
	mu        sync.Mutex
	messages  []types.OutgoingMessage
	blockSend bool
}

func newMockSender() *mockSender {
	return &mockSender{}
}

func (m *mockSender) SendMessage(_ context.Context, msg types.OutgoingMessage) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.blockSend {
		return errors.New("send blocked")
	}
	m.messages = append(m.messages, msg)
	return nil
}

type mockLogger struct{}

func (m *mockLogger) Info(msg string, args ...any) {}
func (m *mockLogger) Error(msg string, args ...any) {}
func (m *mockLogger) Warn(msg string, args ...any) {}

func TestTextMessageDirectReply(t *testing.T) {
	store := newMockStore()
	llm := newMockLLM("Hello! How can I help you today?")
	tools := newMockTools()
	sender := newMockSender()
	log := &mockLogger{}
	cfg := &types.Config{MaxTurnsRaw: 10, ContextWindow: 172000}

	r := router.NewAgentRouter(store, llm, tools, sender, log, cfg)

	msg := types.IncomingMessage{
		ID:        "msg1",
		From:      "user123",
		Type:      types.MessageTypeText,
		Text:      "Hi there!",
		Timestamp: time.Now(),
	}

	err := r.HandleMessage(context.Background(), msg)
	if err != nil {
		t.Fatalf("HandleMessage failed: %v", err)
	}

	if len(sender.messages) != 1 {
		t.Fatalf("expected 1 outgoing message, got %d", len(sender.messages))
	}
	if sender.messages[0].Text != "Hello! How can I help you today?" {
		t.Errorf("unexpected reply: %q", sender.messages[0].Text)
	}
	if sender.messages[0].To != "user123" {
		t.Errorf("unexpected recipient: %q", sender.messages[0].To)
	}
}

func TestToolCallFlow(t *testing.T) {
	store := newMockStore()
	tools := newMockTools()
	tools.schemas = []types.ToolSchema{
		{
			Name:        "get_weather",
			Description: "Get weather for a location",
			Parameters:  map[string]any{"location": "string"},
			Safety:      types.SafetySafeToRetry,
		},
	}

	llm := newMockLLM("")
	llm.responses[0].ToolCalls = []types.LLMToolCall{
		{ID: "call1", Name: "get_weather", Arguments: map[string]any{"location": "London"}},
	}
	llm.addToolResponse("The weather in London is 15°C and cloudy.")

	tools.results["get_weather"] = &types.ToolResult{
		ToolCallID: "call1",
		Content:    `{"temperature": 15, "condition": "cloudy"}`,
	}

	sender := newMockSender()
	log := &mockLogger{}
	cfg := &types.Config{MaxTurnsRaw: 10, ContextWindow: 172000}

	r := router.NewAgentRouter(store, llm, tools, sender, log, cfg)

	msg := types.IncomingMessage{
		ID:        "msg2",
		From:      "user123",
		Type:      types.MessageTypeText,
		Text:      "What's the weather in London?",
		Timestamp: time.Now(),
	}

	err := r.HandleMessage(context.Background(), msg)
	if err != nil {
		t.Fatalf("HandleMessage failed: %v", err)
	}

	if len(sender.messages) != 1 {
		t.Fatalf("expected 1 outgoing message, got %d", len(sender.messages))
	}
	if sender.messages[0].Text != "The weather in London is 15°C and cloudy." {
		t.Errorf("unexpected reply: %q", sender.messages[0].Text)
	}
}

func TestDuplicateMessageSkipped(t *testing.T) {
	store := newMockStore()
	store.processed["msg_dup"] = true
	llm := newMockLLM("should not be called")
	tools := newMockTools()
	sender := newMockSender()
	log := &mockLogger{}
	cfg := &types.Config{MaxTurnsRaw: 10, ContextWindow: 172000}

	r := router.NewAgentRouter(store, llm, tools, sender, log, cfg)

	msg := types.IncomingMessage{
		ID:        "msg_dup",
		From:      "user123",
		Type:      types.MessageTypeText,
		Text:      "Hello again",
		Timestamp: time.Now(),
	}

	err := r.HandleMessage(context.Background(), msg)
	if err != nil {
		t.Fatalf("HandleMessage failed: %v", err)
	}

	if len(sender.messages) != 0 {
		t.Errorf("expected no outgoing message for duplicate, got %d", len(sender.messages))
	}
}

func TestLLMFailureFallback(t *testing.T) {
	store := newMockStore()
	llm := newMockLLM("")
	llm.err = errors.New("LLM API timeout")
	tools := newMockTools()
	sender := newMockSender()
	log := &mockLogger{}
	cfg := &types.Config{MaxTurnsRaw: 10, ContextWindow: 172000}

	r := router.NewAgentRouter(store, llm, tools, sender, log, cfg)

	msg := types.IncomingMessage{
		ID:        "msg_fail",
		From:      "user123",
		Type:      types.MessageTypeText,
		Text:      "Do something hard",
		Timestamp: time.Now(),
	}

	err := r.HandleMessage(context.Background(), msg)
	if err != nil {
		t.Fatalf("HandleMessage should not return error on LLM failure: %v", err)
	}

	if len(sender.messages) != 1 {
		t.Fatalf("expected 1 fallback message, got %d", len(sender.messages))
	}
	if sender.messages[0].Text == "" {
		t.Error("fallback message should not be empty")
	}
}

func TestToolExecutionFailure(t *testing.T) {
	store := newMockStore()
	tools := newMockTools()
	tools.schemas = []types.ToolSchema{
		{
			Name:        "send_email",
			Description: "Send an email",
			Parameters:  map[string]any{},
			Safety:      types.SafetyUnsafeToRetry,
		},
	}

	llm := newMockLLM("")
	llm.responses[0].ToolCalls = []types.LLMToolCall{
		{ID: "call2", Name: "send_email", Arguments: map[string]any{}},
	}
	llm.addToolResponse("I tried to send the email but it failed.")
	tools.err = errors.New("Composio API unavailable")

	sender := newMockSender()
	log := &mockLogger{}
	cfg := &types.Config{MaxTurnsRaw: 10, ContextWindow: 172000}

	r := router.NewAgentRouter(store, llm, tools, sender, log, cfg)

	msg := types.IncomingMessage{
		ID:        "msg_toolfail",
		From:      "user123",
		Type:      types.MessageTypeText,
		Text:      "Send an email",
		Timestamp: time.Now(),
	}

	err := r.HandleMessage(context.Background(), msg)
	if err != nil {
		t.Fatalf("HandleMessage should not fail on tool error: %v", err)
	}

	if len(sender.messages) != 1 {
		t.Fatalf("expected 1 message, got %d", len(sender.messages))
	}
}

func TestCrashRecoveryResumesActiveTurn(t *testing.T) {
	store := newMockStore()
	conv, _ := store.CreateConversation(context.Background(), "user123")

	sender := newMockSender()
	cfg := &types.Config{MaxTurnsRaw: 10, ContextWindow: 172000}

	halfBakedTurn := &types.Turn{
		ConversationID: conv.ID,
		State:          types.TurnStateToolCalled,
		IncomingMessage: types.IncomingMessage{
			ID:   "msg_crash",
			From: "user123",
			Type: types.MessageTypeText,
			Text: "Do a thing",
		},
		ToolCalls: []types.ToolCall{
			{ID: "call3", Name: "get_weather", Arguments: map[string]any{}},
		},
	}
	store.turns["turn_crash"] = halfBakedTurn

	llm := newMockLLM("Recovered reply")
	tools := newMockTools()
	log := &mockLogger{}
	r := router.NewAgentRouter(store, llm, tools, sender, log, cfg)

	msg := types.IncomingMessage{
		ID:        "msg_crash",
		From:      "user123",
		Type:      types.MessageTypeText,
		Text:      "Do a thing",
		Timestamp: time.Now(),
	}

	err := r.HandleMessage(context.Background(), msg)
	if err != nil {
		t.Fatalf("HandleMessage failed during recovery: %v", err)
	}

	if len(sender.messages) == 0 {
		t.Error("expected a reply after recovery")
	}
}
