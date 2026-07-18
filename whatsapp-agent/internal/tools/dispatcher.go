package tools

import (
	"context"

	"github.com/ai-assistant/whatsapp-agent/internal/types"
)

type StubDispatcher struct {
	log types.Logger
}

func NewStubDispatcher(log types.Logger) *StubDispatcher {
	return &StubDispatcher{log: log}
}

func (d *StubDispatcher) ListTools(ctx context.Context) ([]types.ToolSchema, error) {
	d.log.Info("listing tools (stub: none available)")
	return nil, nil
}

func (d *StubDispatcher) ExecuteTool(ctx context.Context, tc types.ToolCall) (*types.ToolResult, error) {
	d.log.Warn("tool execution not available", "tool", tc.Name)
	return &types.ToolResult{
		ToolCallID: tc.ID,
		Content:    "Tool execution not yet implemented",
		IsError:    true,
	}, nil
}
