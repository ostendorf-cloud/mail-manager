# mail-manager

The skills apply and are not repeated here.

Ask the user by the skill `ask-user`: through the question tool, not as text at the end of a message. A run without a person returns the question and does not guess.

Fill in one sentence about the repository. `CONCEPT.md` says what it does and what it leaves out.

## Commands

- `task setup`: install the pinned tools and switch on the git hooks.
- `task check`: every check, in parallel. `task --list` names them, one `check:<name>` each.
- `task fmt`: format the Python code.
- `task gitignore:sync`: render the managed region of the `.gitignore` again.

## Rules

- `.claude/settings.json` enables two plugins: `ostendorf-cloud-skills` holds the general rules, `skills-ostendorf-cloud` the rules that need the owner's own tools and files.
- The repository was made from the template `scaffold`.
- Every script is Python, standard library only, with a test in `tests/`.
- CI runs one job per check on `ubuntu-latest`. A new check is a task, a job and an entry in `.github/affected-checks.json`.
- No `CHANGELOG.md`: release-me writes it.
