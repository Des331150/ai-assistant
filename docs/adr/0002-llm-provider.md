# ADR-0002: LLM Provider — Gemma 4 via OpenRouter

**Status:** Accepted  
**Date:** 2026-07-15  

## Context

The agent needs an LLM with native function/tool-calling support, multimodal vision (images, stickers, documents), and a reasonable context window. Options include OpenAI, Anthropic, Google AI, and OpenRouter (aggregator).

## Decision

Use **Gemma 4** (free tier) via **OpenRouter**, accessed through OpenAI-compatible Chat Completions API.

- Gemma 4 supports native function calling (special-token format).
- 262K context window (128K effective after output budget).
- Accepts images as base64 data URLs inline.
- Model ID: `google/gemma-4-26b-a4b-it:free` (free tier, 200 req/day).

## Consequences

- Tool-call schemas must be wrapped into OpenAI format for Gemma 4 (`type: function` envelope).
- Vision and function calling work out of the box.
- Free tier rate limits may require a paid tier for heavy use.
- No vendor lock-in — OpenRouter makes swapping models a config change.
