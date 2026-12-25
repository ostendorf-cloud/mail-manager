# SPDX-License-Identifier: Elastic-2.0
"""Tests of scripts/affected_checks.py."""

import contextlib
import io
import json
import os
import re
import subprocess
import sys
import tempfile
import unittest
import unittest.mock
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "scripts"))

import affected_checks  # noqa: E402

CHECKS = {
    "always": ["Taskfile.yaml"],
    "lint": ["**/*.py"],
    "docs": ["docs/**"],
    "site": ["**", "!docs/**", "!*.md"],
}


class Glob(unittest.TestCase):
    def test_a_double_star_crosses_directories(self):
        self.assertTrue(affected_checks.matches("a/b/c.py", ["**/*.py"]))
        self.assertTrue(affected_checks.matches("c.py", ["**/*.py"]))

    def test_a_single_star_stays_in_one_directory(self):
        self.assertTrue(affected_checks.matches("docs/a.md", ["docs/*.md"]))
        self.assertFalse(affected_checks.matches("docs/x/a.md", ["docs/*.md"]))

    def test_a_negative_glob_takes_a_file_out(self):
        self.assertFalse(affected_checks.matches("docs/a.md", ["**", "!docs/**"]))
        self.assertTrue(affected_checks.matches("src/a.go", ["**", "!docs/**"]))

    def test_a_dot_is_not_a_wildcard(self):
        self.assertFalse(affected_checks.matches("aXpy", ["a.py"]))


class Affected(unittest.TestCase):
    def test_no_changed_list_means_every_check(self):
        self.assertEqual(affected_checks.affected(CHECKS, None), ["docs", "lint", "site"])

    def test_only_the_matching_checks(self):
        self.assertEqual(affected_checks.affected(CHECKS, ["scripts/a.py"]), ["lint", "site"])
        self.assertEqual(affected_checks.affected(CHECKS, ["docs/a.md"]), ["docs"])

    def test_an_always_path_means_every_check(self):
        self.assertEqual(
            affected_checks.affected(CHECKS, ["Taskfile.yaml"]), ["docs", "lint", "site"]
        )

    def test_no_changed_file_means_no_check(self):
        self.assertEqual(affected_checks.affected(CHECKS, []), [])


class CheckJobs(unittest.TestCase):
    def test_every_job_has_a_key_in_the_map(self):
        workflow = ROOT / ".github" / "workflows" / "check.yaml"
        jobs = workflow.read_text(encoding="utf-8").partition("\njobs:\n")[2]
        ids = set(re.findall(r"^  ([A-Za-z0-9_-]+):[ \t]*$", jobs, re.MULTILINE))
        self.assertIn("affected", ids)
        # dependency-review has no task and runs on every pull request, so it has no key.
        without_key = {"affected", "dependency-review"}
        self.assertEqual(ids - without_key - set(affected_checks.load_map(ROOT)), set())

    def test_a_pull_request_has_its_dependencies_reviewed(self):
        workflow = (ROOT / ".github" / "workflows" / "check.yaml").read_text(encoding="utf-8")
        job = re.search(r"^  dependency-review:\n((?:    .*\n|\n)+)", workflow, re.MULTILINE)
        assert job is not None
        self.assertIn("if: github.event_name == 'pull_request'", job[1])
        self.assertRegex(job[1], r"actions/dependency-review-action@[0-9a-f]{40} ")
        self.assertIn("fail-on-severity: moderate", job[1])


class Main(unittest.TestCase):
    def write_map(self, root: Path, name: str, data: object) -> None:
        directory = root / ".github"
        directory.mkdir(exist_ok=True)
        (directory / name).write_text(json.dumps(data), encoding="utf-8")

    def test_map_files_are_merged(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            self.write_map(root, "affected-checks.json", {"a": ["x"]})
            self.write_map(root, "affected-checks.extra.json", {"a": ["y"], "b": ["z"]})
            merged = affected_checks.load_map(root)
            self.assertEqual(sorted(merged["a"]), ["x", "y"])
            self.assertEqual(merged["b"], ["z"])

    def test_a_broken_map_is_an_error(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            self.write_map(root, "affected-checks.json", ["x"])
            with self.assertRaises(affected_checks.MapError):
                affected_checks.load_map(root)

    def test_a_push_runs_every_check_and_writes_the_output(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            self.write_map(root, "affected-checks.json", {"b": ["x"], "a": ["y"]})
            output = root / "output"
            out = io.StringIO()
            with (
                contextlib.redirect_stdout(out),
                unittest.mock.patch.dict(os.environ, {"GITHUB_OUTPUT": str(output)}),
            ):
                code = affected_checks.main(["--event", "push"], root)
            self.assertEqual(code, 0)
            self.assertEqual(json.loads(out.getvalue()), ["a", "b"])
            self.assertEqual(output.read_text(encoding="utf-8"), 'checks=["a", "b"]\n')

    def test_a_pull_request_reads_the_changed_files_from_git(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            self.write_map(root, "affected-checks.json", {"py": ["**/*.py"], "md": ["**/*.md"]})
            git = ["git", "-c", "user.name=a", "-c", "user.email=a@example.com"]
            for command in (
                ["init", "-b", "main"],
                ["add", "-A"],
                ["-c", "commit.gpgsign=false", "commit", "-m", "base"],
            ):
                subprocess.run([*git, *command], cwd=root, check=True, capture_output=True)
            (root / "a.py").write_text("x = 1\n", encoding="utf-8")
            for command in (
                ["add", "-A"],
                ["-c", "commit.gpgsign=false", "commit", "-m", "change"],
            ):
                subprocess.run([*git, *command], cwd=root, check=True, capture_output=True)
            out = io.StringIO()
            with contextlib.redirect_stdout(out):
                code = affected_checks.main(["--base", "HEAD~1", "--head", "HEAD"], root)
            self.assertEqual(code, 0)
            self.assertEqual(json.loads(out.getvalue()), ["py"])

    def test_a_moved_file_counts_with_its_old_path(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "old").mkdir()
            (root / "new").mkdir()
            (root / "old" / "a.py").write_text("x = 1\n", encoding="utf-8")
            git = ["git", "-c", "user.name=a", "-c", "user.email=a@example.com"]
            git += ["-c", "commit.gpgsign=false"]
            for command in (
                ["init", "-b", "main"],
                ["add", "-A"],
                ["commit", "-m", "base"],
                ["mv", "old/a.py", "new/a.py"],
                ["commit", "-m", "move"],
            ):
                subprocess.run([*git, *command], cwd=root, check=True, capture_output=True)
            changed = affected_checks.changed_files(root, "HEAD~1", "HEAD")
            self.assertEqual(sorted(changed or []), ["new/a.py", "old/a.py"])

    def test_only_the_release_pull_request_of_this_repository_runs_every_check(self):
        cases = (
            # head branch, head repository, repository, every check
            ("release-me/main", "o/r", "o/r", True),
            ("release-me/main", "fork/r", "o/r", False),
            ("release-me/main", "", "o/r", False),
            ("release-me/main", "", "", False),
            ("release-me/other", "o/r", "o/r", False),
            ("feat/x", "o/r", "o/r", False),
        )
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            self.write_map(root, "affected-checks.json", {"a": ["a"], "b": ["b"]})
            for head_ref, head_repository, repository, every in cases:
                with (
                    self.subTest(ref=head_ref, head=head_repository, repository=repository),
                    # git cannot say here, so the changed files come from a fake.
                    unittest.mock.patch.object(
                        affected_checks, "changed_files", return_value=["a"]
                    ),
                    contextlib.redirect_stdout(io.StringIO()) as out,
                    contextlib.redirect_stderr(io.StringIO()),
                ):
                    code = affected_checks.main(
                        [
                            "--base",
                            "abc",
                            "--repository",
                            repository,
                            f"--head-ref={head_ref}",
                            f"--head-repository={head_repository}",
                        ],
                        root,
                    )
                    self.assertEqual(code, 0)
                    self.assertEqual(json.loads(out.getvalue()), ["a", "b"] if every else ["a"])

    def test_wrong_usage_is_two(self):
        with contextlib.redirect_stderr(io.StringIO()):
            self.assertEqual(affected_checks.main(["--nope"]), 2)


class AffectedJob(unittest.TestCase):
    def test_it_passes_the_branch_of_the_pull_request(self):
        # Without it the release pull request would skip checks again, seen only at a release.
        workflow = ROOT / ".github" / "workflows" / "check.yaml"
        job = workflow.read_text(encoding="utf-8").partition("\n  affected:\n")[2]
        lines = [line.strip() for line in job.partition("\n\n")[0].splitlines()]
        for argument, variable, value in (
            ("--repository ", "REPOSITORY", "github.repository"),
            ("--head-ref=", "HEAD_REF", "github.event.pull_request.head.ref"),
            (
                "--head-repository=",
                "HEAD_REPOSITORY",
                "github.event.pull_request.head.repo.full_name",
            ),
        ):
            with self.subTest(variable=variable):
                self.assertIn(f'{argument}"${variable}"', " ".join(lines))
                self.assertIn(f"{variable}: ${{{{ {value} }}}}", lines)


if __name__ == "__main__":
    unittest.main()
