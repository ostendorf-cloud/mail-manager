---
title: mail-manager
description: Your mailbox as one page per day, with summaries and proposals that wait for your click.
icon: lucide:house
---

mail-manager reads your mailboxes by IMAP and shows each day sorted: what needs you, what is good to know, what is advertising and what programs sent. A model writes a short summary of each mail and may propose an action. On request it proposes a reply, which you edit and save as a draft in your mailbox. Mail changes after your click, or by a rule that you switched on.

- [Run mail-manager](/getting-started/run-mail-manager) on your machine with Compose.
- [Install it with Helm](/getting-started/install-with-helm) in a Kubernetes cluster.
- [Connect a mailbox](/guides/connect-a-mailbox) and [choose a model](/guides/choose-a-model), then [reply to a mail](/guides/reply-to-a-mail).
- [Clean up a mailbox](/guides/clean-up-a-mailbox) that is full of old mail and newsletters.
- [Sort mail with rules](/guides/sort-mail-with-rules). A rule proposes, or acts by itself after you switch it on, and mail-manager suggests rules from your decisions.
- [Get notified about a mail](/guides/get-notified-about-a-mail) by web push, when a rule chooses it.
- [How a day is made](/concepts/how-a-day-is-made) and [what is stored](/concepts/what-is-stored).
- [Settings](/reference/settings), [commands](/reference/commands) and [operations](/operations/database-roles).
- [API reference](/api).

## Limits

- It is no mail client. You cannot send, search or browse folders. The only mail you can write is a draft of a reply.
- It never sends a mail. It deletes only when you confirm a cleanup, by moving the mails to the trash of your mailbox.
- It keeps what it derived from a mail for 90 days. Older days are empty.
