# mail-manager

The skills apply and are not repeated here.

Ask the user by the skill `ask-user`: through the question tool, not as text at the end of a message. A run without a person returns the question and does not guess.

A self-hosted service that shows a mailbox day by day, with summaries and proposals from a model. `CONCEPT.md` says what it does and what it leaves out.

## Commands

- `task setup`: install the pinned tools and switch on the git hooks.
- `task check`: every check, in parallel. `task --list` names them, one `check:<name>` each.
- `task dev`, `task up`: run it locally, see `docs/01.getting-started`.
- `task generate`: the Go server code, the queries and the TypeScript client.
- `task model-check`: ask a configured model about invented mails. Not part of `check`.

## Components

A change to a feature touches each that applies: `api/openapi.yaml`, `internal/`, `apps/app` in `en-US` and `de-DE`, `compose.yaml`, the stubs in `cmd/`, `charts/mail-manager`, `apps/docs`, `apps/landing`, `docs/` and `docs/de/`.

## Constraints

- No body of a mail is stored or logged. No log, metric or error holds an address, subject, summary, folder name, push subscription address or secret.
- The output of the model is only ever a proposal.
- A rule acts alone only once switched on, never by category, never into `\Trash` or `\Junk`. A suggestion becomes a rule only after a click.
- Every table with `user_id` needs a row-level security policy. Only `web_sessions` is global: sign-in reads it before the person is known.
- Call MOVE only when the server has the capability. Without it the library copies and expunges, which can remove other mail.
- No code path expunges or sends a mail. A delete is a `MOVE` to the folder marked `\Trash`, exists only in `cleanups` and never comes from a model or a rule.
- `APPEND` only writes a draft after a click. Its recipient and headers come from the server, never from the model.

## Rules

- `.claude/settings.json` enables two plugins: `ostendorf-cloud-skills` holds the general rules, `skills-ostendorf-cloud` the rules that need the owner's own tools and files.
- The repository was made from the template `scaffold`.
- Every script is Python, standard library only, with a test in `tests/`.
- CI runs one job per check on `ubuntu-latest`. A new check is a task, a job and an entry in `.github/affected-checks.json`.
- No `CHANGELOG.md`: release-me writes it.
