<div align="center">

<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/wordmark-dark.svg">
    <img src=".github/assets/wordmark.svg" alt="mail-manager" height="48">
  </picture>
</h1>

**Your mailbox as one page per day, with summaries, proposals and rules you switch on**

[![License](https://img.shields.io/badge/license-Elastic--2.0-00656e?style=flat-square&labelColor=24292f)](LICENSE)
[![CI](https://img.shields.io/github/actions/workflow/status/ostendorf-cloud/mail-manager/check.yaml?label=CI&style=flat-square&labelColor=24292f)](https://github.com/ostendorf-cloud/mail-manager/actions/workflows/check.yaml)
[![Scorecard](https://img.shields.io/ossf-scorecard/github.com/ostendorf-cloud/mail-manager?label=scorecard&style=flat-square&labelColor=24292f&color=00656e)](https://scorecard.dev/viewer/?uri=github.com/ostendorf-cloud/mail-manager)

**[📚 Documentation](docs/index.md)** · **[🤝 Contributing](CONTRIBUTING.md)** · **[🔒 Security](SECURITY.md)**

</div>

---

## ✨ What it is

mail-manager is a self-hosted service for people with a full inbox. It reads your mailboxes by IMAP and shows each day sorted: what needs you, what is good to know, what is advertising and what programs sent. A model of your choice writes a short summary of each mail and may propose to archive it, move it or mark it as read. Rules you write do the same by fixed conditions, without asking the model. A rule can also notify you by web push when a mail arrives. On request it proposes a reply, which you edit and save as a draft in your mailbox. A rule that you switch on does this for new mail without a click, and you can undo it. Everything else happens after your click. For a full inbox it lists who fills it, and archives, moves or deletes all mail of a sender after you have seen the number.

It is not a mail client, and a mail client is the better tool to read, search and send. The only thing mail-manager writes is a draft of a reply. It keeps no copy of your mail and never sends one. It deletes only when you confirm a cleanup, by moving the mails to your trash.

The source is available under the Elastic License 2.0.

## 🚀 Quick start

To run it in a Kubernetes cluster, follow [Install mail-manager with Helm](docs/01.getting-started/2.install-with-helm.md). To try it from the source, with invented mail and no outside account, you need [mise](https://mise.jdx.dev) and Podman.

```sh
git clone https://github.com/ostendorf-cloud/mail-manager.git
cd mail-manager
mise install
task up
```

Open http://localhost:3000 and follow [Run mail-manager](docs/01.getting-started/1.run-mail-manager.md).

## 📚 Documentation

The [documentation](docs/index.md) covers the first run, mailboxes, models, settings and operation, in [German](docs/de/index.md) too.

## 🛠️ Development

Run `task setup` once, then `task check` before every push. CONTRIBUTING.md has the rest.

## 📄 License

[Elastic License 2.0](LICENSE).
