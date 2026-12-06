# 8. Scrub captured pages before they leave WebKit

Date: 2026-12-05

## Status

Accepted

## Context

A guide author captures pages from a signed-in browser session. The rendered page can hold credentials and personal values from the provider or the author. The capture is useful as an authoring record only if those values are replaced without exposing the raw page to the studio process or writing them to disk.

## Decision

Serialize and scrub the page in the guide's isolated WebKit content world. Return only scrubbed HTML and metadata as the capture. The page and Go use the same credential-key vocabulary, but Go checks the capture and its flow entry independently before writing either. Go also checks new drafts against the session's personal values. If a check finds a value, refuse the whole write and report its kind and location without the value.

## Alternatives considered

- **Scrub in Go.** The raw rendered page would leave WebKit before any sensitive value was removed.
- **Write the raw page and scrub it afterward.** A crash between those operations would leave an unscrubbed file on disk.
- **Trust the page's scrub alone.** A value missed by the page script could reach disk. The independent write check can catch it.

## Consequences

New capture and fixture tools must preserve the scrub before data leaves WebKit and the independent check before a write. New credential keys belong in the shared vocabulary. An unknown value with neither a recognizable form nor a sensitive context still needs a site rule or a mark from the author.
