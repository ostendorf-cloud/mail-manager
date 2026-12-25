# Concept of mail-manager

## Purpose

A full inbox hides the few mails that need an answer among many that do not. mail-manager shows each day of a mailbox as one page: what needs the reader, what is good to know, and what can go away.

## Users

People who get many mails, much of it from programs, and who run the service themselves or have someone run it for them.

## What it does

- Signs a person in through an OpenID Connect provider. Only listed addresses get in.
- Connects up to five mailboxes by IMAP.
- Shows one page per day with a short summary of each mail, sorted into "Needs you", "Good to know", "Newsletters and advertising" and "Automatic messages".
- Shows the mail of one mailing list as one group with its number.
- Proposes to archive a mail, to move it into a folder the person chose, or to mark it as read. The action runs after a click, or by a rule the person switched on.
- Archives or marks a whole group at once.
- Shows the text of a mail, read from the mail server at that moment.
- Reads the whole inbox after a click and shows which senders fill it, with the address to unsubscribe where a mail names one.
- Archives, moves, marks as read or deletes all mail of a sender, or all mail older than a date. It first shows the number and a sample, and runs after a click.
- Proposes a reply to a mail on request. The person edits it, and after a click it is saved as a draft in the mailbox.
- Sorts mail by rules of fixed conditions that the person writes. A rule gives the category and proposes an action.
- Lets a rule that the person switches on archive, move or mark new mail as read without a click, and lists what it did by day, to undo.
- Applies a rule once to the whole inbox. It first shows the number, runs after a click and can be undone.
- Suggests a rule when the person decided five times the same about similar mail.
- Creates a folder on the mail server after a click.
- Notifies by web push about a new mail that a rule of the person chooses and leaves in the inbox.

## What it does not do

- It is no mail client: no sending, no search, no folder view. A mail client does that well. The only writing is a draft that answers a mail.
- It does not administer domains or mailboxes. That belongs to the mail provider.
- It keeps no copy of the mail. A second place with every mail would be a second thing to protect.
- It sends no mail. A mail in your name is sent from a mail client, also a saved draft.
- It never expunges. It deletes only by moving mail to the trash of the mailbox, after a click on a shown number, so that no proposal of a model and no rule can lose a mail.
- It sends no request to unsubscribe itself. The request would show the sender the address of the server and confirm the recipient, so it only shows the link.
- It has no open registration. Whoever runs it decides who uses it.

## Basics

- The mail server stays the only home of the mail. What is stored is derived data, for 90 days. [Why](decisions/0001-keep-derived-data-only.md).
- Rules stay until they are deleted, because the person wrote them.
- Suggestions are counted by code, not by the model, and apply only after a click.
- A model reads mail written by strangers. Its answer is checked and only ever becomes a proposal.
- Nothing in a mailbox changes without a click of its owner, except by a rule that its owner switched on. Deleting always needs a click. [Why](decisions/0002-let-a-rule-act-after-a-switch.md).
- Mail of people goes before mail of programs.
- Every row belongs to one person, and the database itself keeps people apart.
