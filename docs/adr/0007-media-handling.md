# ADR-0007: Media Handling — Download & Inline Base64

**Status:** Accepted  
**Date:** 2026-07-15  

## Context

The agent receives images, documents, and stickers via WhatsApp. These must be processed before the LLM can use them. whatsmeow delivers encrypted blobs via protobuf messages.

## Decision

### Image/Sticker pipeline
1. Call `whatsmeow.Client.DownloadAny(msg)` — returns decrypted `[]byte` in memory.
2. Base64-encode the bytes into a data URL: `data:image/webp;base64,...`
3. Pass inline to OpenRouter as an `image_url` block in the Chat Completions request.

### Document pipeline
1. Same download step.
2. Extract text using **pdfcpu** library (Apache-2.0, pure Go, no CGo).
3. Inject extracted text as `user` context into the LLM call.

## Consequences

- No temp files, no file server, no cloud bucket needed.
- Media pipeline is pure in-memory — fast and simple for v1.
- Base64 overhead (~33%) is acceptable for typical WhatsApp media sizes (100–500 KB).
- PDF extraction via pdfcpu is raw (non-positioned), but sufficient for LLM consumption.
