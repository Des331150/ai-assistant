package llm

import (
	"context"
	"fmt"

	"github.com/ai-assistant/whatsapp-agent/internal/types"
)

type EchoClient struct {
	log types.Logger
}

func NewEchoClient(log types.Logger) *EchoClient {
	return &EchoClient{log: log}
}

func (c *EchoClient) Chat(ctx context.Context, req *types.LLMRequest) (*types.LLMResponse, error) {
	if len(req.Messages) == 0 {
		return &types.LLMResponse{Content: "Hello! How can I help you?"}, nil
	}

	lastMsg := req.Messages[len(req.Messages)-1]
	reply := fmt.Sprintf("Echo: %s", lastMsg.Content)

	c.log.Info("echo reply", "reply", reply)

	return &types.LLMResponse{
		Content: reply,
		Usage: &types.LLMUsage{
			PromptTokens:     0,
			CompletionTokens: 0,
			TotalTokens:      0,
		},
	}, nil
}
