# ADR-0003: Tool Integration — Composio via Plain HTTP

**Status:** Accepted  
**Date:** 2026-07-15  

## Context

The agent needs tools (Gmail, Notion, etc.) without implementing each OAuth flow and API client from scratch. Composio provides a managed tool runtime with built-in auth, discovery, and execution.

## Decision

Integrate **Composio** via its raw REST API (not the Python/TS SDK). The Go process acts as an MCP-style client:

- **Discovery** — Fetch tool schemas (name, description, JSON Schema parameters) at startup, cache and refresh on timer + reconnect.
- **Auth** — Composio handles OAuth; missing connections return an auth URL.
- **Execution** — The agent loop forwards tool calls to Composio's REST endpoint, receives results, and feeds them back to the LLM.

## Consequences

- Go process owns the agent loop and conversation state; Composio owns tool implementation and auth.
- No MCP client library needed in Go — plain HTTP with field mapping into OpenAI-style tool envelopes.
- 10–30 tools in context (not 500+), so no filtering needed.
- Tool-call idempotency delegated to Composio where supported; SAFE_TO_RETRY / UNSAFE_TO_BLIND_RETRY classification as fallback.
