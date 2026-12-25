# SPDX-License-Identifier: Elastic-2.0
"""Tests of the AGENTS.md check: both files, CLAUDE.md, nesting, the limit and the exit codes."""

import contextlib
import io
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "scripts"))

import check_agents_md  # noqa: E402

GOOD = {"AGENTS.md": "# x\n\nThe skills apply.\n", "CLAUDE.md": "@AGENTS.md\n"}


def words(count: int) -> str:
    return "word " * (count - 1) + "word\n"


def run_main(files: dict[str, str], argv: list[str] | None = None) -> tuple[int, str, str]:
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        subprocess.run(["git", "init", "--quiet"], cwd=root, check=True)
        for name, content in files.items():
            path = root / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(content, encoding="utf-8", newline="")
        out, err = io.StringIO(), io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            code = check_agents_md.main(argv or [], root=root)
    return code, out.getvalue(), err.getvalue()


class Run(unittest.TestCase):
    def test_both_files_correct_pass(self):
        code, out, _ = run_main(GOOD)
        self.assertEqual(code, 0)
        self.assertIn("in order", out)

    def test_missing_agents_md(self):
        code, _, err = run_main({"CLAUDE.md": "@AGENTS.md\n"})
        self.assertEqual(code, 1)
        self.assertIn("AGENTS.md: missing at the root", err)

    def test_missing_claude_md(self):
        code, _, err = run_main({"AGENTS.md": "# x\n"})
        self.assertEqual(code, 1)
        self.assertIn("CLAUDE.md: missing at the root", err)

    def test_claude_md_with_a_second_line(self):
        code, _, err = run_main({**GOOD, "CLAUDE.md": "@AGENTS.md\nmore\n"})
        self.assertEqual(code, 1)
        self.assertIn("CLAUDE.md: must be the single line @AGENTS.md", err)

    def test_claude_md_without_final_newline(self):
        code, _, _ = run_main({**GOOD, "CLAUDE.md": "@AGENTS.md"})
        self.assertEqual(code, 1)

    def test_nested_claude_md_without_agents_md(self):
        code, _, err = run_main({**GOOD, "apps/web/CLAUDE.md": "@AGENTS.md\n"})
        self.assertEqual(code, 1)
        self.assertIn("apps/web/CLAUDE.md: no AGENTS.md in the same directory", err)

    def test_nested_pair_passes(self):
        files = {**GOOD, "apps/web/CLAUDE.md": "@AGENTS.md\n", "apps/web/AGENTS.md": "# web\n"}
        self.assertEqual(run_main(files)[0], 0)

    def test_limit_is_400_words(self):
        self.assertEqual(run_main({**GOOD, "AGENTS.md": words(400)})[0], 0)
        code, _, err = run_main({**GOOD, "AGENTS.md": words(401)})
        self.assertEqual(code, 1)
        self.assertIn("AGENTS.md: 401 words, max 400", err)

    def test_nested_agents_md_is_checked_too(self):
        files = {**GOOD, "apps/web/CLAUDE.md": "@AGENTS.md\n", "apps/web/AGENTS.md": words(401)}
        code, _, err = run_main(files)
        self.assertEqual(code, 1)
        self.assertIn("apps/web/AGENTS.md: 401 words", err)

    def test_usage_error(self):
        code, _, err = run_main(GOOD, argv=["--fix"])
        self.assertEqual(code, 2)
        self.assertIn("usage", err)


if __name__ == "__main__":
    unittest.main()
