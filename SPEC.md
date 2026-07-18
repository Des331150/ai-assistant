# WhatsApp AI Agent

## Problem Statement

I want a personal AI assistant that lives on WhatsApp as a dedicated contact. I can text it from my phone like any other contact, and it responds intelligently — answering questions, executing actions (checking email, managing tasks, searching the web), and maintaining conversation context over time. Current WhatsApp AI bots either require business accounts, are locked into rigid flows, or don't support tool use. I want an open, extensible agent that I control end-to-end.

## Solution

A Go binary that connects to WhatsApp via the Multi-Device WebSocket protocol (whatsmeow), routes messages through an LLM-powered agent loop (Gemma 4 via OpenRouter), and can execute tools via Composio. The agent has its own phone number (secondary SIM), lives in a dedicated chat space in WhatsApp, and persists conversation state in Postgres. It handles text, images, stickers, and documents. Conversation truncation uses rolling summarization to stay within context limits.

## User Stories

1. As a user, I want to send a text message to the agent's WhatsApp number, so that the agent receives and processes my request.
2. As a user, I want the agent to respond in the same WhatsApp chat, so that the conversation feels natural and continuous.
3. As a user, I want the agent to remember context from earlier in the conversation, so that I don't have to repeat myself.
4. As a user, I want to send an image to the agent, so that it can describe, analyze, or answer questions about what's in the image.
5. As a user, I want to send a document (PDF) to the agent, so that it can read and summarize the contents.
6. As a user, I want to send a sticker to the agent, so that it can interpret and respond to it like a small image.
7. As a user, I want the agent to check my email (via Composio/Gmail), so that I can ask "what's in my inbox?" without opening my mail app.
8. As a user, I want the agent to send email on my behalf, so that I can dictate replies via WhatsApp.
9. As a user, I want the agent to search the web, so that I can ask factual questions without switching apps.
10. As a user, I want the agent to manage tasks or notes, so that I can say "remind me to buy milk" and have it tracked.
11. As a user, I want the agent to fall back gracefully when a tool fails, so that I get an honest "I tried but couldn't do that" rather than a crash or silence.
12. As a user, I want the agent to keep recent conversation turns verbatim while compressing older context, so that long conversations don't lose coherence.
13. As a user, I want to send a voice note and have it silently acknowledged even if not processed, so that I know it was received.
14. As an admin, I want the agent to start up and connect automatically, so that I don't need to re-pair after a restart.
15. As an admin, I want to pair a new phone number via QR code (laptop) or phone-number code (headless VPS), so that setup works in any environment.
16. As an admin, I want session state persisted in Postgres, so that restarting the process doesn't lose the connection or require re-pairing.
17. As an admin, I want the agent to recover from crashes mid-turn without double-firing side effects, so that I can deploy without fear.
18. As an admin, I want credentials (OpenRouter key, Composio key) stored securely, so that a compromised shell doesn't expose them.
19. As an admin, I want tool schemas cached at startup and refreshed periodically, so that the agent always has up-to-date capabilities.
20. As an admin, I want the ability to add new tools by configuring a Composio integration, so that I can extend the agent's capabilities without code changes.
21. As an admin, I want the agent to log errors and state transitions, so that I can diagnose issues when something goes wrong.
22. As the agent, I want to detect when a received message is a duplicate (crash replay), so that I don't process the same request twice.
23. As the agent, I want to classify tools by safety (read-only vs. side-effecting), so that I can handle ambiguous outcomes without corrupting state.
24. As the agent, I want to retry failed LLM calls (which are idempotent), so that transient API errors don't break the conversation.
25. As the agent, I want to queue outgoing replies when the WhatsApp connection drops and deliver them on reconnect, so that no response is lost.
26. As the agent, I want to use the same binary on a laptop (for development) and a VPS (for production), so that deployment is simple.

## Implementation Decisions

### WhatsApp Connectivity (ADR-0001)
- Library: **whatsmeow** (tulir) — pure Go, Multi-Device WebSocket protocol.
- Session store: whatsmeow's built-in Postgres store (`pgstore`).
- Pairing: QR code on laptop, phone-number pairing on headless VPS.
- The Go process owns the WebSocket connection directly (no sidecar).

### LLM Provider (ADR-0002)
- Model: **Gemma 4** (`google/gemma-4-26b-a4b-it:free`) via **OpenRouter**.
- API format: OpenAI-compatible Chat Completions.
- Image input: base64 data URLs inline (Gemma 4 supports vision natively).
- Native function/tool-calling support.

### Tool Integration (ADR-0003)
- Tool runtime: **Composio** via raw REST API (no SDK).
- The Go process acts as an MCP-style client: fetches schemas, forwards calls, returns results.
- Auth: Composio handles OAuth; returns auth URLs for missing connections.
- Schemas cached at startup, refreshed on timer + reconnect.
- Tool count: 10–30 tools (no filtering needed).

### Agent Loop & State Machine (ADR-0004)
The agent loop processes each message synchronously:

```
RECEIVED → LLM_CALLED → TOOL_CALLED → TOOL_RESULT_RECEIVED → REPLY_GENERATED → DELIVERED
```

Each state is persisted to Postgres before the next action. On restart, the idempotency key (`key.id`) determines recovery point.

### Context Truncation (ADR-0005)
- Strategy: **Rolling summarization**.
- Keep last 10 turns raw; collapse older context into a running summary.
- Trigger at 75% of effective context window (~172K tokens).
- Token counting: approximate via `len(text)/3.5`.

### Error Recovery (ADR-0006)
Three-tier defense for tool failures:
1. Idempotency key passed to Composio.
2. Check-before-act for queryable state.
3. Safety classification: `SAFE_TO_RETRY` vs. `UNSAFE_TO_BLIND_RETRY`.

LLM failures: retry-safe (idempotent). Delivery failures: queue and deliver on reconnect.

### Media Handling (ADR-0007)
- Download via `whatsmeow.Client.DownloadAny()` → decrypted bytes.
- Images/stickers: base64-encode to data URL, pass inline to OpenRouter.
- Documents (PDF): extract text via **pdfcpu**, inject as text context.
- Voice notes: acknowledged but not processed (v1 scope).

### Architecture Boundary
```
[WhatsApp] ← WebSocket → [Go Process] ← HTTP → [OpenRouter (Gemma 4)]
                              ↓
                         [Postgres]
                              ↓
                          ← HTTP → [Composio (Tools)]
```

### Project Structure
```
whatsapp-agent/
├── cmd/
│   └── agent/
│       └── main.go
├── internal/
│   ├── whatsapp/        (connection, message handling via whatsmeow)
│   ├── llm/             (OpenRouter/Gemma 4 client)
│   ├── tools/           (tool registry + Composio dispatcher)
│   ├── store/           (Postgres conversation + turn state)
│   └── router/          (agent loop orchestration)
├── .env                 (credentials, encrypted with age)
├── go.mod
└── go.sum
```

## Testing Decisions

- **Seam:** The Agent Loop — a single integration seam with mock implementations for: LLM client, Composio client, conversation store (Postgres mock), and WhatsApp sender (capture device).
- **What makes a good test:** Test external behavior (given a message, what reply/side effects are produced), not internal implementation details of the loop.
- **Scenarios to cover:**
  - Text message → direct LLM reply (no tool call)
  - Text message → tool call → tool result → final reply
  - Image message → base64 encoded → LLM vision reply
  - LLM API timeout → retry → fallback message
  - Composio timeout → retry → ambiguous result → model handles it
  - Crash recovery: half-processed turn → restart → correct recovery
  - Conversation overflow → summarization triggered → context fits
- **Prior art:** No existing tests in the repo — these will be the first.

## Out of Scope

- Group chat support
- Multiple simultaneous conversations (v1 assumes one user)
- Voice note transcription
- WhatsApp video processing
- End-to-end test with a real WhatsApp account (integration tested with mocks only)
- Web UI dashboard
- Plugin system beyond Composio's catalog

## Further Notes

- All credentials stored in `.env` encrypted with `age` at rest on disk; decrypted only at process start.
- The same binary runs identically on laptop (dev) and VPS (prod) — no build variants.
- Gemma 4 free tier is capped at 200 requests/day; upgrade to paid tier if needed for heavier usage.
