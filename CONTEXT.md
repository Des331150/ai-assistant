# Context — WhatsApp AI Assistant

## Domain glossary

| Term | Definition |
|---|---|
| **Agent Loop** | The main orchestration loop: receive message → load history → call LLM → execute tools if needed → send reply. Runs per-message, synchronous. |
| **Turn State Machine** | Lifecycle of one incoming message: `RECEIVED → LLM_CALLED → TOOL_CALLED → TOOL_RESULT_RECEIVED → REPLY_GENERATED → DELIVERED`. Persisted to Postgres for crash recovery. |
| **Rolling Summarization** | Truncation strategy: compress conversation turns older than the last 10 into a running summary prepended to the context. Triggered at 75% of the effective context window. |
| **Idempotency Key** | The WhatsApp message `key.id`. Used to detect duplicate deliveries on restart and determine the correct recovery state. |
| **Composio** | External service providing tool implementations and OAuth for third-party apps (Gmail, Notion, etc.). Accessed via REST API; the Go process acts as an MCP-style client. |
| **whatsmeow** | Pure Go library implementing WhatsApp's Web Multi-Device protocol. Provides persistent WebSocket connection, message events, media download, and session management. |
| **OpenRouter** | LLM API aggregator providing OpenAI-compatible endpoints for multiple models. Used to access Gemma 4 with function-calling support. |
| **Tool Schema** | A JSON object `{name, description, parameters}` describing a tool's interface. Composio provides these; the Go process wraps them into OpenAI-style envelopes for Gemma. |

## Key infrastructure

- **Go** — single binary, same artifact runs on laptop or VPS.
- **Postgres** — stores conversation state, turn state machine, whatsmeow session data, message log.
- **OpenRouter** — LLM inference (Gemma 4, free tier, 200 req/day).
- **Composio** — Tool execution and auth management.

## Architecture boundary

```
[WhatsApp] ← WebSocket → [Go Process] ← HTTP → [OpenRouter (Gemma 4)]
                              ↓
                         [Postgres]
                              ↓
                          ← HTTP → [Composio (Tools)]
```

The Go process owns the agent loop, conversation state, media processing, and WhatsApp transport. Composio owns tool implementation and third-party auth.
