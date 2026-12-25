---
status: accepted
date: 2026-12-25
---

# Let a rule act after a switch

## Context

A click per proposal does not sort several hundred mails from programs a day. A rule has fixed conditions, but they read headers that the sender of a mail writes.

## Options

- Always a click: nothing moves by mistake, and the inbox stays full until someone clicks.
- Let the category decide: a model picks the category, so text of a stranger could move mail.
- A switch per rule with fixed conditions: the person chooses which rule acts alone.

## Decision

A rule acts without a click only after its owner switched it on. A model never switches a rule on and its answer is no condition.

## Consequences

- A rule acts only in ways that can be undone: archive, move and mark as read. It never deletes and never moves into the trash or junk folder.
- A forged sender can match a switched-on rule. The undo puts the mail back.
- A rule that matches more than 1000 mails at once waits for its owner.
- To undo, the server keeps hashes of moved mails for up to 90 days.
