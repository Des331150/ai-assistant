# ADR-0005: Context Truncation — Rolling Summarization

**Status:** Accepted  
**Date:** 2026-07-15  

## Context

Long-running conversations will exceed Gemma 4's context window (262K tokens). The system needs to truncate without losing important context (names, decisions, tasks, preferences).

## Decision

Use **rolling summarization**: keep the most recent N turns raw, collapse everything older into a running summary prepended to the context.

Constants:
- `MAX_CONTEXT_TOKENS` = 262K (minus 33K output budget ≈ 229K effective)
- `TRIGGER_THRESHOLD` = 75% of effective window (~172K tokens)
- `KEEP_RECENT_TURNS` = 10
- Token counting approximated via `len(text)/3.5` (conservative overestimate)

Algorithm:
1. On each new message, append to `active_context`.
2. If estimated token count exceeds threshold, call `compact()`:
   - Split: summarize `active_context[:-10]`, keep `active_context[-10:]` raw.
   - Call Gemma with a summary prompt to merge old + new into a new `running_summary`.
   - Replace `active_context` with the 10 raw turns.
3. Prepend `running_summary` (if non-empty) as a system message before every LLM call.

## Consequences

- Context never overflows — compaction triggers before hitting the limit.
- Recent verbatim turns preserved for coherent multi-turn interactions.
- Summary is lossy but preserves structured information (names, decisions, tasks).
- Summary prompt call costs tokens but avoids dropping history entirely.
