---
title: Inbox Agent
description: Your mailbox as one page per day, with summaries and proposals that wait for your click.
icon: lucide:house
---

Inbox Agent reads your mailboxes by IMAP and shows each day sorted: what needs you, what is good to know, what is advertising and what programs sent. After you enable processing, a model summarizes individual messages outside mailing lists and may propose an action. On request it proposes a reply, which you edit and save as a draft in your mailbox. Mail changes after your click, or by a rule that you switched on.

- [Run Inbox Agent](/getting-started/run-inbox-agent) on your machine with Compose.
- [Install it with Helm](/getting-started/install-with-helm) in a Kubernetes cluster.
- [Connect a mailbox](/guides/connect-a-mailbox) and [choose a model](/guides/choose-a-model), then [reply to a mail](/guides/reply-to-a-mail).
- [Clean up a mailbox](/guides/clean-up-a-mailbox) that is full of old mail and newsletters.
- [Sort mail with rules](/guides/sort-mail-with-rules). A rule proposes, or acts by itself after you switch it on, and Inbox Agent suggests rules from your decisions.
- [Sort the archive by service](/guides/sort-the-archive-by-service), so that mail of GitHub goes to a folder of its own.
- [Get notified about a mail](/guides/get-notified-about-a-mail) by web push, when a rule chooses it.
- [Manage your account](/guides/manage-your-account): name, picture, password, passkeys, API keys, download and deletion.
- [How a day is made](/concepts/how-a-day-is-made) and [what is stored](/concepts/what-is-stored).
- [Settings](/reference/settings), [commands](/reference/commands) and [operations](/operations/database-roles).
- [API reference](/api).

## Limits

- It is no mail client. You cannot send, search or browse folders. The only mail you can write is a draft of a reply.
- It never sends from your mailbox. The operator can enable email for account deletion. It deletes only when you confirm a cleanup, by moving the mails to the trash of your mailbox.
- It keeps what it derived from a mail for 90 days. Older days are empty.
