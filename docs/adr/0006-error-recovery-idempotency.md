# ADR-0006: Error Recovery & Idempotency

**Status:** Accepted  
**Date:** 2026-07-15  

## Context

Three failure modes can occur mid-turn: Composio timeout/5xx, Gemma API timeout/5xx, or Baileys WebSocket disconnect. Each requires different recovery logic to avoid double-firing side effects or dropping replies.

## Decision

### Composio failures (TOOL_CALLED → ?)
Three-tier defense, applied in priority order:
1. **Idempotency key** — Reuse `key.id` as idempotency key in the Composio request, so the provider dedupes server-side.
2. **Check-before-act** — For actions with queryable state (e.g., "was email sent?"), check before retrying.
3. **Safety classification** — Tag each action as `SAFE_TO_RETRY` (read-only) or `UNSAFE_TO_BLIND_RETRY` (side effects). For unsafe actions with no idempotency/check support, return `AMBIGUOUS_RESULT` to the model.

### Gemma API failures (LLM_CALLED → ?)
- Retry (idempotent — no side effects yet).
- On exhaustion, send a plain fallback error message directly (no model available to phrase it).
- If failure occurs on the post-tool-call LLM turn, retry only that call — don't replay the entire turn.

### Baileys disconnect (REPLY_GENERATED → DELIVERED)
- Reply already generated — persist durably, deliver on auto-reconnect.
- No error message needed (user is unreachable anyway).
- "Generated" and "delivered" are separate states so reconnection re-triggers delivery, not generation.

## Consequences

- Every failure resolves to one of: retry-and-succeed, graceful error, or queue-and-deliver-later.
- No failure crashes the process.
- Side-effect double-fire is bounded by the three-tier classification.
