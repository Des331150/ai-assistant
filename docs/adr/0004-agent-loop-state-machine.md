# ADR-0004: Agent Loop & Turn State Machine

**Status:** Accepted  
**Date:** 2026-07-15  

## Context

The agent processes each incoming message through a loop: load history → call LLM → execute tools → call LLM again → send reply. The process may crash mid-turn; the system must recover without double-firing side effects or dropping messages.

## Decision

Model each incoming message as a **state machine** persisted to Postgres:

```
RECEIVED → LLM_CALLED → TOOL_CALLED → TOOL_RESULT_RECEIVED → REPLY_GENERATED → DELIVERED
```

Key behaviors:

- The agent loop runs synchronously per message: call LLM, if tool call → execute via Composio → append result → loop until text-only reply.
- Each state transition is written to Postgres before the next action.
- On restart, the idempotency key (`key.id`) determines the recovery point:
  - `DELIVERED` → skip entirely
  - `RECEIVED`/`LLM_CALLED` → retry from start (safe, no tool fired)
  - `TOOL_CALLED` → classified retry (idempotent key, status check, or AMBIGUOUS_RESULT)
  - `TOOL_RESULT_RECEIVED`/`REPLY_GENERATED` → retry LLM call only

## Consequences

- Crash recovery is precise rather than "reprocess everything" or "skip everything."
- One row per incoming message in Postgres — acceptable for personal usage volume.
- Tool double-fire risk is bounded by the three-tier classification system.
