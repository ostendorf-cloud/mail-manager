# SPDX-License-Identifier: Elastic-2.0
"""Prints a warning when git does not sign commits.

Usage:
    python scripts/setup_warn.py

`task setup` calls it after it has set the hook path. The check commit-signatures needs signed
commits, so a person finds out here and not in the first pull request. The exit code is always 0:
a warning does not fail the setup.
"""

from __future__ import annotations

import subprocess
import sys
from collections.abc import Sequence

WARNING = (
    "warning: commit.gpgsign is not true, so commits are not signed and check:commit-signatures "
    "fails in a pull request. Set it with: git config commit.gpgsign true"
)


def signing_value(root: str | None = None) -> str:
    """Returns the value of commit.gpgsign, or an empty string when it is not set."""
    result = subprocess.run(
        ["git", "config", "--get", "commit.gpgsign"],
        cwd=root,
        capture_output=True,
        text=True,
    )
    return result.stdout.strip()


def warning_for(value: str) -> str | None:
    """Returns the warning text when the value does not turn signing on, else None."""
    return None if value.lower() == "true" else WARNING


def main(argv: Sequence[str]) -> int:
    if argv:
        print("usage: setup_warn.py", file=sys.stderr)
        return 2
    message = warning_for(signing_value())
    if message:
        print(message, file=sys.stderr)
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
