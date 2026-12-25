# Contributing

## Set up

```sh
task setup
```

`task setup` installs the tools that `mise.toml` pins and sets `core.hooksPath` to `hooks/git`. The commit hook needs `python3` on the path. Turn on commit signing with `git config commit.gpgsign true`: the check `commit-signatures` fails for a commit that GitHub does not report as verified.

## Run it

`task up` builds the images and runs everything through Compose, `task dev` runs the API with reload. [Run mail-manager](docs/01.getting-started/1.run-mail-manager.md) has the steps. `task dev:docs` shows the documentation site on http://127.0.0.1:3100, and `task dev:landing` the landing page on http://127.0.0.1:3200.

## Checks

```sh
task check
```

`task --list` names every check. The Go tests start a PostgreSQL of their own from `mise.toml`. `image-build`, `image-run` and `chart-install` need a container engine (`chart-install` also the right to run a privileged one), Podman by default: set `COMPOSE="docker compose"` for Docker. CI runs one job per check, named like the check, and each job runs the task of that name. A job is skipped when no changed file can affect it: the map is in `.github/affected-checks.json`. The release pull request, from the branch `release-me/main` of this repository, runs every check, and so does every run in which the job `affected` fails.

## Commits and pull requests

The rules are the skills `commit` and `pull-request`: Conventional Commit, signed, signed off, squash merge. The checks `commit-subjects`, `commit-signoff` and `commit-signatures` enforce the first three.
