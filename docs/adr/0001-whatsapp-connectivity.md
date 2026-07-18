# ADR-0001: WhatsApp Connectivity via whatsmeow (Go)

**Status:** Accepted  
**Date:** 2026-07-15  

## Context

The agent needs to send and receive WhatsApp messages programmatically. The two main Go options are `whatsmeow` (tulir) and `go-whatsapp`. WhatsApp's official Business API requires Meta business verification; an unofficial library is preferred for this personal project.

## Decision

Use **whatsmeow** (tulir) — a pure Go library implementing WhatsApp's Web Multi-Device protocol over a persistent WebSocket.

- Session state persisted via whatsmeow's built-in Postgres store (`pgstore`).
- Reconnection handled by the library; no long-polling or webhook server.
- Phone-number pairing for headless (VPS) setup.

## Consequences

- The Go process owns the WebSocket connection directly (no sidecar).
- Phone can be offline; multi-device protocol supports independent operation.
- Risk of WhatsApp banning the linked device for using an unofficial client (accepted).
- Postgres houses both conversation data and whatsmeow's crypto/session data.
