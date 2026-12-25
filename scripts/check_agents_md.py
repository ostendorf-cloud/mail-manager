# SPDX-License-Identifier: Elastic-2.0
"""Checks that a repository has an AGENTS.md and a CLAUDE.md that only points to it.

Reads the files that git lists, tracked and new ones that are not ignored. Fails when:
- there is no `AGENTS.md` at the root;
- there is no `CLAUDE.md` at the root;
- a `CLAUDE.md` is anything else than `@AGENTS.md` and one final newline;
- a `CLAUDE.md` has no `AGENTS.md` in the same directory;
- an `AGENTS.md` has more than 400 words, split at whitespace.

Nested files are checked like the ones at the root, so nesting does not get around the
limit.

Output: one line per problem with the path. Exit 0 when nothing is found, 1 on a problem,
2 on a usage error. There is no fix mode: a person or an agent decides what to cut or to
move into a nested file or a skill.

The file is the same in every repository of the owner.
"""

from __future__ import annotations

import subprocess
import sys
from collections.abc import Sequence
from pathlib import Path, PurePosixPath

WORD_LIMIT = 400
CLAUDE_CONTENT = "@AGENTS.md\n"


def listed_files(root: Path) -> list[str]:
    """Tracked files and new files that are not ignored, as git lists them."""
    result = subprocess.run(
        ["git", "ls-files", "-z", "--cached", "--others", "--exclude-standard"],
        cwd=root,
        check=True,
        capture_output=True,
    )
    names = result.stdout.decode("utf-8").split("\0")
    return sorted({name for name in names if name and (root / name).is_file()})


def scan(root: Path, files: Sequence[str]) -> list[str]:
    """One line per problem."""
    present = set(files)
    problems = []
    if "AGENTS.md" not in present:
        problems.append("AGENTS.md: missing at the root")
    if "CLAUDE.md" not in present:
        problems.append("CLAUDE.md: missing at the root")
    for name in sorted(present):
        path = PurePosixPath(name)
        if path.name == "CLAUDE.md":
            if (root / name).read_bytes().decode("utf-8", errors="replace") != CLAUDE_CONTENT:
                problems.append(f"{name}: must be the single line @AGENTS.md")
            if path.with_name("AGENTS.md").as_posix() not in present:
                problems.append(f"{name}: no AGENTS.md in the same directory")
        elif path.name == "AGENTS.md":
            words = len((root / name).read_text(encoding="utf-8", errors="replace").split())
            if words > WORD_LIMIT:
                problems.append(f"{name}: {words} words, max {WORD_LIMIT}")
    return problems


def main(argv: Sequence[str], root: Path | None = None) -> int:
    if argv:
        print("usage: check_agents_md.py", file=sys.stderr)
        return 2
    base = Path(__file__).resolve().parent.parent if root is None else root
    problems = scan(base, listed_files(base))
    if problems:
        for problem in problems:
            print(problem, file=sys.stderr)
        print(
            f"{len(problems)} problem(s). CLAUDE.md is only `@AGENTS.md`. Move detail out of"
            " an AGENTS.md into a nested one or a skill.",
            file=sys.stderr,
        )
        return 1
    print("AGENTS.md and CLAUDE.md are in order")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
