<div align="center">

<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/wordmark-dark.svg">
    <img src=".github/assets/wordmark.svg" alt="Inbox Agent" height="48">
  </picture>
</h1>

**Your mailbox as one page per day, with summaries, proposals and rules you switch on**

[![License](https://img.shields.io/badge/license-Elastic--2.0-00656e?style=flat-square&labelColor=24292f)](LICENSE)
[![CI](https://img.shields.io/github/actions/workflow/status/ostendorf-cloud/inbox-agent/check.yaml?label=CI&style=flat-square&labelColor=24292f)](https://github.com/ostendorf-cloud/inbox-agent/actions/workflows/check.yaml)
[![Scorecard](https://img.shields.io/ossf-scorecard/github.com/ostendorf-cloud/inbox-agent?label=scorecard&style=flat-square&labelColor=24292f&color=00656e)](https://scorecard.dev/viewer/?uri=github.com/ostendorf-cloud/inbox-agent)

**[📚 Documentation](docs/index.md)** · **[🤝 Contributing](CONTRIBUTING.md)** · **[🔒 Security](SECURITY.md)**

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="apps/landing/public/day-en-US-dark.png">
  <img src="apps/landing/public/day-en-US-light.png" alt="Inbox Agent day view with unread mail, summaries and proposed actions grouped by priority">
</picture>

</div>

---

## ✨ What it is

Inbox Agent is a self-hosted service for people with a full inbox. It reads your mailboxes by IMAP and shows each day sorted: what needs you, what is good to know, what is advertising and what programs sent. Once you enable processing, your model summarizes individual messages outside mailing lists and may propose to archive them, move them or mark them as read. Rules you write do the same by fixed conditions, without asking the model. A rule can also notify you by web push when a mail arrives. A rule you switch on can archive, move or mark new mail as read automatically. You can undo these actions. On request the model proposes a reply. You edit it and choose whether to save it as a draft. Everything else happens after your click. For a full inbox it lists who fills it, and archives, moves or deletes all mail of a sender after you have seen the number.

It is not a mail client, and a mail client is the better tool to read, search and send. The only mail Inbox Agent writes is the draft of a reply. It keeps no copy of your mail and never sends from your mailbox. The operator can enable account deletion messages through a separate SMTP server. It deletes only when you confirm a cleanup, by moving the mails to your trash.

The source is available under the Elastic License 2.0.

## 🚀 Quick start

You need Git and either Docker with Compose or Podman with a Compose provider. Try Inbox Agent with invented mail and no outside account.

```sh
git clone https://github.com/ostendorf-cloud/inbox-agent.git
cd inbox-agent
```

Choose one command to start Inbox Agent.

Docker Compose

```sh
docker compose --profile app up --build --detach
```

Podman Compose

```sh
podman compose --profile app up --build --detach
```

Open http://localhost:3000 and follow [Run Inbox Agent](docs/01.getting-started/1.run-inbox-agent.md).

For Kubernetes, follow [Install Inbox Agent with Helm](docs/01.getting-started/2.install-with-helm.md).

## 📚 Documentation

The [documentation](docs/index.md) covers the first run, mailboxes, models, settings and operation, in [German](docs/de/index.md) too.

## 🛠️ Development

See [Contributing](CONTRIBUTING.md) for setup, development and checks.

## 📄 License

[Elastic License 2.0](LICENSE). The legal texts of the landing page are not part of it: [NOTICE](NOTICE).
