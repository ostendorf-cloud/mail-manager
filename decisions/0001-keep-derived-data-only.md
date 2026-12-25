---
status: accepted
date: 2026-12-25
---

# Keep derived data only

## Context

A day page needs sender, subject, time and a summary of each mail. The mail server already holds the mail.

## Options

- Store derived data as long as the mail exists: the history stays complete, and the store grows with no end.
- Store a full copy of the mail: allows search, and makes the database a second mail store that needs the same protection.
- Store derived data for a fixed time: less to protect, and older days are empty.

## Decision

Store derived data for 90 days. Never store a body.

## Consequences

- No full-text search.
- The mail server must answer to show the text of a mail.
- A backup of the database holds senders, subjects and summaries, but no mail.
