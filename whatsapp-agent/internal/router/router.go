package router

import (
	"context"
	"fmt"

	"github.com/ai-assistant/whatsapp-agent/internal/types"
)

type ConversationStore interface {
	GetConversation(ctx context.Context, contactID string) (*types.Conversation, error)
	CreateConversation(ctx context.Context, contactID string) (*types.Conversation, error)
	GetActiveTurn(ctx context.Context, conversationID string) (*types.Turn, error)
	CreateTurn(ctx context.Context, turn *types.Turn) error
	UpdateTurn(ctx context.Context, turn *types.Turn) error
	GetHistory(ctx context.Context, conversationID string, limit int) ([]types.Turn, error)
	GetSummary(ctx context.Context, conversationID string) (string, error)
	SaveSummary(ctx context.Context, conversationID string, summary string) error
	IsDuplicate(ctx context.Context, messageID string) (bool, error)
	MarkProcessed(ctx context.Context, messageID string) error
}

type LLMClient interface {
	Chat(ctx context.Context, req *types.LLMRequest) (*types.LLMResponse, error)
}

type ToolDispatcher interface {
	ListTools(ctx context.Context) ([]types.ToolSchema, error)
	ExecuteTool(ctx context.Context, toolCall types.ToolCall) (*types.ToolResult, error)
}

type MessageSender interface {
	SendMessage(ctx context.Context, msg types.OutgoingMessage) error
}

type AgentRouter struct {
	store       ConversationStore
	llm         LLMClient
	tools       ToolDispatcher
	sender      MessageSender
	log         types.Logger
	cfg         *types.Config
}

func NewAgentRouter(
	store ConversationStore,
	llm LLMClient,
	tools ToolDispatcher,
	sender MessageSender,
	log types.Logger,
	cfg *types.Config,
) *AgentRouter {
	return &AgentRouter{
		store:  store,
		llm:    llm,
		tools:  tools,
		sender: sender,
		log:    log,
		cfg:    cfg,
	}
}

func (r *AgentRouter) HandleMessage(ctx context.Context, msg types.IncomingMessage) error {
	dup, err := r.store.IsDuplicate(ctx, msg.ID)
	if err != nil {
		return fmt.Errorf("check duplicate: %w", err)
	}
	if dup {
		r.log.Info("duplicate message skipped", "id", msg.ID)
		return nil
	}

	conv, err := r.store.GetConversation(ctx, msg.From)
	if err != nil {
		var newConv *types.Conversation
		newConv, err = r.store.CreateConversation(ctx, msg.From)
		if err != nil {
			return fmt.Errorf("create conversation: %w", err)
		}
		conv = newConv
	}

	activeTurn, err := r.store.GetActiveTurn(ctx, conv.ID)
	if err != nil {
		return fmt.Errorf("get active turn: %w", err)
	}

	if activeTurn != nil {
		r.log.Info("recovering active turn", "turn_id", activeTurn.ID, "state", activeTurn.State)
		return r.resumeTurn(ctx, activeTurn)
	}

	turn := &types.Turn{
		ConversationID:  conv.ID,
		State:           types.TurnStateReceived,
		IncomingMessage: msg,
	}

	if err := r.store.CreateTurn(ctx, turn); err != nil {
		return fmt.Errorf("create turn: %w", err)
	}

	if err := r.store.MarkProcessed(ctx, msg.ID); err != nil {
		return fmt.Errorf("mark processed: %w", err)
	}

	return r.processTurn(ctx, turn)
}

func (r *AgentRouter) resumeTurn(ctx context.Context, turn *types.Turn) error {
	return r.processTurn(ctx, turn)
}

func (r *AgentRouter) processTurn(ctx context.Context, turn *types.Turn) error {
	history, err := r.store.GetHistory(ctx, turn.ConversationID, r.cfg.MaxTurnsRaw)
	if err != nil {
		return fmt.Errorf("get history: %w", err)
	}

	summary, err := r.store.GetSummary(ctx, turn.ConversationID)
	if err != nil {
		return fmt.Errorf("get summary: %w", err)
	}

	systemPrompt := r.buildSystemPrompt(summary)
	messages := r.buildMessages(history, turn.IncomingMessage)

	toolSchemas, err := r.tools.ListTools(ctx)
	if err != nil {
		r.log.Warn("failed to list tools, continuing without tools", "error", err)
		toolSchemas = nil
	}

	turn.State = types.TurnStateLLMCalled
	if err := r.store.UpdateTurn(ctx, turn); err != nil {
		return fmt.Errorf("update turn state: %w", err)
	}

	llmReq := &types.LLMRequest{
		SystemPrompt: systemPrompt,
		Messages:     messages,
		Tools:        toolSchemas,
	}

	llmResp, err := r.llm.Chat(ctx, llmReq)
	if err != nil {
		r.log.Error("LLM call failed", "error", err)
		fallback := r.generateFallbackResponse(err)
		turn.OutgoingMessage = &types.OutgoingMessage{
			To:   turn.IncomingMessage.From,
			Text: fallback,
		}
		return r.deliverReply(ctx, turn)
	}

	turn.LLMRequest = llmReq.SystemPrompt
	turn.LLMResponse = llmResp.Content

	turn.ToolCalls = nil
	for _, tc := range llmResp.ToolCalls {
		turn.ToolCalls = append(turn.ToolCalls, types.ToolCall{
			ID:        tc.ID,
			Name:      tc.Name,
			Arguments: tc.Arguments,
		})
	}

	if len(turn.ToolCalls) > 0 {
		turn.State = types.TurnStateToolCalled
		if err := r.store.UpdateTurn(ctx, turn); err != nil {
			return fmt.Errorf("update turn state: %w", err)
		}

		turn.ToolResults = nil
		for _, tc := range turn.ToolCalls {
			result, err := r.tools.ExecuteTool(ctx, tc)
			if err != nil {
				r.log.Error("tool execution failed", "tool", tc.Name, "error", err)
				turn.ToolResults = append(turn.ToolResults, types.ToolResult{
					ToolCallID: tc.ID,
					Content:    fmt.Sprintf("Error executing tool %s: %v", tc.Name, err),
					IsError:    true,
				})
			} else {
				turn.ToolResults = append(turn.ToolResults, *result)
			}
		}

		turn.State = types.TurnStateToolResultReceived
		if err := r.store.UpdateTurn(ctx, turn); err != nil {
			return fmt.Errorf("update turn state: %w", err)
		}

		return r.processTurn(ctx, turn)
	}

	reply := &types.OutgoingMessage{
		To:   turn.IncomingMessage.From,
		Text: llmResp.Content,
	}
	turn.OutgoingMessage = reply
	return r.deliverReply(ctx, turn)
}

func (r *AgentRouter) deliverReply(ctx context.Context, turn *types.Turn) error {
	turn.State = types.TurnStateReplyGenerated
	if err := r.store.UpdateTurn(ctx, turn); err != nil {
		return fmt.Errorf("update turn state: %w", err)
	}

	if err := r.sender.SendMessage(ctx, *turn.OutgoingMessage); err != nil {
		r.log.Error("failed to send message, will retry on reconnect", "error", err)
		return nil
	}

	turn.State = types.TurnStateDelivered
	if err := r.store.UpdateTurn(ctx, turn); err != nil {
		return fmt.Errorf("update turn state: %w", err)
	}

	return nil
}

func (r *AgentRouter) buildSystemPrompt(summary string) string {
	prompt := "You are a helpful WhatsApp AI assistant."
	if summary != "" {
		prompt += "\n\nSummary of earlier conversation:\n" + summary
	}
	return prompt
}

func (r *AgentRouter) buildMessages(history []types.Turn, incoming types.IncomingMessage) []types.LLMMessage {
	var messages []types.LLMMessage

	for _, turn := range history {
		if turn.LLMRequest != "" {
			msg := types.LLMMessage{Role: "user", Content: turn.IncomingMessage.Text}
			messages = append(messages, msg)
		}
		if turn.LLMResponse != "" {
			messages = append(messages, types.LLMMessage{Role: "assistant", Content: turn.LLMResponse})
		}
		for i, tc := range turn.ToolCalls {
			content := "Tool call: " + tc.Name
			if i < len(turn.ToolResults) {
				content += "\nResult: " + turn.ToolResults[i].Content
			}
			messages = append(messages, types.LLMMessage{Role: "tool", Content: content})
		}
	}

	userMsg := types.LLMMessage{Role: "user", Content: incoming.Text}
	if incoming.Type == types.MessageTypeImage || incoming.Type == types.MessageTypeSticker {
		userMsg.Images = append(userMsg.Images, types.ImageContent{
			Data:     incoming.ImageData,
			MIMEType: incoming.ImageMIME,
		})
	}
	messages = append(messages, userMsg)

	return messages
}

func (r *AgentRouter) generateFallbackResponse(err error) string {
	return "I'm sorry, I encountered an issue processing your request. Please try again later."
}
