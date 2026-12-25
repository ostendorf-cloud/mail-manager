# SPDX-License-Identifier: Elastic-2.0
"""Tests of the release steps, with every command replaced."""

import contextlib
import io
import json
import os
import re
import subprocess
import sys
import tempfile
import unittest
from collections.abc import Mapping, Sequence
from datetime import UTC, datetime
from pathlib import Path
from unittest import mock

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "scripts"))

import release  # noqa: E402

DIGEST = "sha256:" + "a" * 64
DIGEST2 = "sha256:" + "c" * 64
DIGEST3 = "sha256:" + "d" * 64
REVISION = "b" * 40
NOW = datetime(2026, 12, 18, 12, 0, 0, tzinfo=UTC)
REPO = "Owner/mail-manager"


class Recorder:
    """Records commands. A command that starts like a key of `fail` fails with its output.
    A command that starts like a key of `answers` returns that text."""

    def __init__(
        self, answers: dict[str, str] | None = None, fail: dict[str, str] | None = None
    ) -> None:
        self.commands: list[list[str]] = []
        self.answers = answers or {}
        self.fail = fail or {}

    def __call__(
        self, command: Sequence[str], env: Mapping[str, str] | None, stdin: str | None
    ) -> str:
        self.commands.append(list(command))
        text = " ".join(command)
        for prefix, output in self.fail.items():
            if text.startswith(prefix):
                raise subprocess.CalledProcessError(1, list(command), output=output)
        for prefix, output in self.answers.items():
            if text.startswith(prefix):
                return output
        return ""

    def started(self, prefix: str) -> list[list[str]]:
        return [c for c in self.commands if " ".join(c).startswith(prefix)]


class FailingPushes(Recorder):
    """A registry that refuses the first `count` pushes of a chart, as ghcr does for the first
    push of a new package. After a refused push the chart is still not there."""

    def __init__(self, count: int, answers: dict[str, str], fail: dict[str, str]) -> None:
        super().__init__(answers, fail)
        self.refusals = count

    def __call__(
        self, command: Sequence[str], env: Mapping[str, str] | None, stdin: str | None
    ) -> str:
        if list(command)[:2] == ["helm", "push"] and self.refusals > 0:
            self.refusals -= 1
            self.commands.append(list(command))
            raise subprocess.CalledProcessError(1, list(command), output="Error: not found")
        return super().__call__(command, env, stdin)


class Registry(Recorder):
    """A fake registry. A tag exists when it is in `tags` or after `imagetools create`. A build
    answers with a digest of its platform, a signature exists after `cosign sign`."""

    def __init__(self, tags: set[str] | None = None, signed: bool = False) -> None:
        super().__init__()
        self.tags = tags or set()
        self.signed = signed
        self.index = DIGEST3

    def __call__(
        self, command: Sequence[str], env: Mapping[str, str] | None, stdin: str | None
    ) -> str:
        self.commands.append(list(command))
        text = " ".join(command)
        if text.startswith("docker buildx imagetools inspect"):
            if command[4].split("@")[0] in self.tags:
                return self.index
            raise subprocess.CalledProcessError(1, list(command), output="ERROR: not found")
        if text.startswith("docker buildx imagetools create"):
            self.tags.add(command[5])
        if text.startswith("cosign verify") and not self.signed:
            raise subprocess.CalledProcessError(1, list(command), output="no signatures found")
        if text.startswith("cosign sign"):
            self.signed = True
        if text.startswith("docker buildx build"):
            digest = DIGEST if "linux/amd64" in command else DIGEST2
            metadata = json.dumps({"containerimage.digest": digest})
            Path(command[command.index("--metadata-file") + 1]).write_text(metadata)
        return ""


MATRIX_AXIS = re.compile(r"^\s+(\w+):\s*\[(.*)\]\s*$")
MATRIX_INCLUDE = re.compile(r"^\s+- \{(.*)\}\s*$")


def expand_matrix(text: str, job: str) -> list[dict[str, str]]:
    """The combinations of the flow style `matrix:` block of a job, by the GitHub rules."""
    block = re.search(rf"^  {job}:\n(.*?)(?=^  \S|\Z)", text, re.M | re.S)
    assert block, job
    matrix = re.search(r"^ +matrix:\n((?:^ {8,}.*\n?)+)", block.group(1), re.M)
    assert matrix, job
    axes: dict[str, list[str]] = {}
    includes: list[dict[str, str]] = []
    for line in matrix.group(1).splitlines():
        if found := MATRIX_INCLUDE.match(line):
            pairs = (item.split(":", 1) for item in found.group(1).split(","))
            includes.append({k.strip(): v.strip() for k, v in pairs})
        elif found := MATRIX_AXIS.match(line):
            axes[found.group(1)] = [v.strip() for v in found.group(2).split(",")]
    combinations: list[dict[str, str]] = [{}]
    for key, values in axes.items():
        combinations = [{**c, key: v} for c in combinations for v in values]
    for entry in includes:
        # Only the original axes are compared. An entry may overwrite keys added by an earlier
        # entry, which is how the second platform replaces the first one.
        shared = {k: v for k, v in entry.items() if k in axes}
        matching = [c for c in combinations if all(c[k] == v for k, v in shared.items())]
        if matching:
            for combination in matching:
                combination.update({k: v for k, v in entry.items() if k not in axes})
        else:
            combinations.append(dict(entry))
    return combinations


class Tags(unittest.TestCase):
    def test_a_release_tag_gives_its_version(self) -> None:
        self.assertEqual(release.version_from_tag("v1.2.3"), "1.2.3")
        self.assertEqual(release.version_from_tag("v1.2.3-rc.1"), "1.2.3-rc.1")

    def test_anything_else_is_refused(self) -> None:
        for tag in ("1.2.3", "v1.2", "latest", "v1.2.3; rm", ""):
            with self.subTest(tag=tag), self.assertRaises(ValueError):
                release.version_from_tag(tag)

    def test_publishing_needs_the_release_workflow(self) -> None:
        with self.assertRaises(ValueError):
            release.require_workflow({})
        with self.assertRaises(ValueError):
            release.require_workflow({"GITHUB_ACTIONS": "true", "GITHUB_WORKFLOW": "check"})
        release.require_workflow({"GITHUB_ACTIONS": "true", "GITHUB_WORKFLOW": "release"})

    def test_the_signer_identity_names_the_workflow_on_main(self) -> None:
        self.assertEqual(
            release.signer_identity(REPO),
            "https://github.com/Owner/mail-manager/.github/workflows/release.yaml@refs/heads/main",
        )
        with self.assertRaises(ValueError):
            release.signer_identity("not a repository")


def metadata_writer(recorder: Recorder, unsigned: bool = False):
    """A runner that has no published version, writes the metadata of a build and, when
    `unsigned`, finds no signature."""

    def run(command: Sequence[str], env: Mapping[str, str] | None, stdin: str | None) -> str:
        recorder.commands.append(list(command))
        text = " ".join(command)
        if text.startswith("docker buildx imagetools inspect"):
            raise subprocess.CalledProcessError(1, list(command), output="manifest unknown")
        if text.startswith("cosign verify") and unsigned:
            raise subprocess.CalledProcessError(1, list(command), output="no signatures found")
        if text.startswith("docker buildx build"):
            metadata = json.dumps({"containerimage.digest": DIGEST})
            Path(command[command.index("--metadata-file") + 1]).write_text(metadata)
        return ""

    return run


class Build(unittest.TestCase):
    def test_each_image_has_its_name_its_containerfile_and_one_tag(self) -> None:
        for name, folder in (
            ("api", "api"),
            ("web", "app"),
            ("docs", "docs"),
            ("landing", "landing"),
        ):
            with self.subTest(name):
                command = release.build_command(name, "1.2.3", REVISION, "Owner", "now")
                tags = [command[i + 1] for i, part in enumerate(command) if part == "--tag"]
                self.assertEqual(tags, [f"ghcr.io/owner/mail-manager-{name}:1.2.3"])
                containerfile = command[command.index("--file") + 1]
                self.assertEqual(containerfile, f"build/{folder}/Containerfile")
                self.assertTrue((ROOT / containerfile).is_file())
                platform = release.platform_command(
                    name, "linux/arm64", "1.2.3", REVISION, "Owner", "now", "m.json"
                )
                self.assertEqual(platform[platform.index("--file") + 1], containerfile)
                output = platform[platform.index("--output") + 1]
                self.assertIn(f"name=ghcr.io/owner/mail-manager-{name},", output)

    def test_the_stubs_are_never_published(self) -> None:
        self.assertEqual(sorted(release.IMAGES), ["api", "docs", "landing", "web"])
        parts = [part for image in release.IMAGES.values() for part in image]
        self.assertFalse(any("stub" in part for part in parts))

    def test_every_image_has_a_platform_job_in_the_workflow(self) -> None:
        names = {job["name"] for job in expand_matrix(WORKFLOW, "image-platform")}
        self.assertEqual(names, set(release.IMAGES))

    def test_the_base_of_the_containerfile_is_not_overridden(self) -> None:
        command = release.build_command("api", "1.2.3", REVISION, "Owner", "now")
        self.assertFalse(any(part.startswith("BASE=") for part in command))

    def test_the_local_build_has_both_platforms_and_pushes_nothing(self) -> None:
        command = release.build_command("web", "1.2.3", REVISION, "Owner", "now")
        self.assertIn("linux/amd64,linux/arm64", command)
        for part in ("--push", "--sbom", "--provenance", "--output"):
            self.assertNotIn(part, command)

    def test_the_platform_build_pushes_by_digest_with_sbom_and_provenance(self) -> None:
        command = release.platform_command(
            "web", "linux/arm64", "1.2.3", REVISION, "Owner", "now", "m.json"
        )
        self.assertEqual(command[command.index("--platform") + 1], "linux/arm64")
        output = command[command.index("--output") + 1]
        self.assertEqual(
            output,
            "type=image,name=ghcr.io/owner/mail-manager-web,"
            "push-by-digest=true,name-canonical=true,push=true",
        )
        self.assertNotIn("--tag", command)
        self.assertNotIn("--push", command)
        self.assertIn("mode=max", command)
        self.assertTrue(
            any(part.startswith("generator=docker/buildkit-syft-scanner") for part in command)
        )

    def test_the_digest_file_names_the_image_and_the_architecture(self) -> None:
        directory = Path("d")
        self.assertEqual(
            release.digest_file("web", "linux/arm64", directory), directory / "web-arm64"
        )
        with self.assertRaises(ValueError):
            release.digest_file("web", "linux/riscv64", directory)


class Publish(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.dir = Path(self.tmp.name) / "digests"

    def platform(
        self, run: release.Runner, name: str = "web", platform: str = "linux/arm64"
    ) -> None:
        release.release_image_platform(
            run, name, platform, "v1.2.3", "Owner", REVISION, NOW, self.dir
        )

    def write_digests(self, name: str = "web") -> None:
        self.dir.mkdir(parents=True, exist_ok=True)
        (self.dir / f"{name}-amd64").write_text(DIGEST)
        (self.dir / f"{name}-arm64").write_text(DIGEST2)

    def manifest(self, run: release.Runner, name: str = "web") -> None:
        release.release_image_manifest(run, name, "v1.2.3", "Owner", REPO, self.dir)

    def test_the_local_image_step_builds_both_platforms_and_nothing_else(self) -> None:
        run = Recorder()
        release.release_image(run, "web", "v1.2.3", "Owner", REVISION, NOW)
        self.assertEqual(len(run.commands), 1)
        self.assertEqual(run.commands[0][:3], ["docker", "buildx", "build"])
        self.assertIn("linux/amd64,linux/arm64", run.commands[0])

    def test_a_new_version_writes_the_digest_of_the_platform(self) -> None:
        recorder = Recorder()
        self.platform(metadata_writer(recorder))
        self.assertEqual(len(recorder.started("docker buildx build")), 1)
        self.assertEqual((self.dir / "web-arm64").read_text(), DIGEST)
        self.assertEqual(recorder.started("cosign"), [])

    def test_a_published_version_is_not_built_again_and_its_digest_file_is_empty(self) -> None:
        run = Recorder(answers={"docker buildx imagetools inspect": DIGEST})
        self.platform(run, "api", "linux/amd64")
        self.assertEqual(run.started("docker buildx build"), [])
        self.assertEqual((self.dir / "api-amd64").read_text(), "")

    def test_the_manifest_has_both_digests_and_one_tag_and_is_signed(self) -> None:
        self.write_digests()
        registry = Registry()
        self.manifest(registry)
        image = "ghcr.io/owner/mail-manager-web"
        expected = ["docker", "buildx", "imagetools", "create", "--tag", f"{image}:1.2.3"]
        expected += [f"{image}@{DIGEST}", f"{image}@{DIGEST2}"]
        self.assertEqual(registry.started("docker buildx imagetools create"), [expected])
        self.assertEqual(
            registry.started("cosign sign")[0],
            ["cosign", "sign", "--yes", f"ghcr.io/owner/mail-manager-web@{DIGEST3}"],
        )

    def test_a_published_version_is_only_signed_when_it_is_unsigned(self) -> None:
        run = Recorder(answers={"docker buildx imagetools inspect": DIGEST})
        self.manifest(run)
        self.assertEqual(run.started("docker buildx imagetools create"), [])
        self.assertEqual(run.started("cosign sign"), [])
        unsigned = Recorder(
            answers={"docker buildx imagetools inspect": DIGEST},
            fail={"cosign verify": "no signatures found"},
        )
        self.manifest(unsigned, "api")
        self.assertEqual(unsigned.started("docker buildx imagetools create"), [])
        self.assertEqual(len(unsigned.started("cosign sign")), 1)

    def test_a_missing_empty_or_malformed_digest_stops_before_anything_is_created(self) -> None:
        cases = {
            "missing": None,
            "empty": "",
            "malformed": "sha256:abc",
        }
        for label, content in cases.items():
            with self.subTest(label), tempfile.TemporaryDirectory() as tmp:
                self.dir = Path(tmp)
                (self.dir / "web-amd64").write_text(DIGEST)
                if content is not None:
                    (self.dir / "web-arm64").write_text(content)
                run = Recorder(fail={"docker buildx imagetools inspect": "manifest unknown"})
                with self.assertRaises(ValueError):
                    self.manifest(run)
                self.assertEqual(run.started("docker buildx imagetools create"), [])
                self.assertEqual(run.started("cosign sign"), [])

    def test_a_denied_answer_for_an_existing_package_is_an_error(self) -> None:
        run = Recorder(fail={"docker buildx imagetools inspect": "denied"})
        with self.assertRaises(subprocess.CalledProcessError):
            release.published_digest(run, "Owner", "mail-manager-api", "1.2.3")

    def test_a_denied_answer_for_a_package_that_does_not_exist_is_absent(self) -> None:
        run = Recorder(
            fail={"docker buildx imagetools inspect": "denied", "gh api": "HTTP 404: Not Found"}
        )
        self.assertIsNone(release.published_digest(run, "Owner", "mail-manager-api", "1.2.3"))

    def test_another_signature_error_stops_the_run(self) -> None:
        run = Recorder(fail={"cosign verify": "the transparency log is down"})
        with self.assertRaises(subprocess.CalledProcessError):
            release.sign_if_missing(run, "ghcr.io/owner/mail-manager-api", DIGEST, REPO)

    def test_the_metadata_needs_a_digest(self) -> None:
        self.assertEqual(
            release.digest_from_metadata(json.dumps({"containerimage.digest": DIGEST})), DIGEST
        )
        with self.assertRaises(ValueError):
            release.digest_from_metadata("{}")

    def release_both(self, run: release.Runner, name: str = "web") -> None:
        for platform in release.IMAGE_PLATFORMS:
            self.platform(run, name, platform)
        self.manifest(run, name)

    def test_the_first_release_builds_both_platforms_and_signs_one_index(self) -> None:
        registry = Registry()
        self.release_both(registry)
        self.assertEqual(len(registry.started("docker buildx build")), 2)
        self.assertEqual((self.dir / "web-amd64").read_text(), DIGEST)
        self.assertEqual((self.dir / "web-arm64").read_text(), DIGEST2)
        image = "ghcr.io/owner/mail-manager-web"
        expected = ["docker", "buildx", "imagetools", "create", "--tag", f"{image}:1.2.3"]
        expected += [f"{image}@{DIGEST}", f"{image}@{DIGEST2}"]
        self.assertEqual(registry.started("docker buildx imagetools create"), [expected])
        signs = registry.started("cosign sign")
        self.assertEqual(signs, [["cosign", "sign", "--yes", f"{image}@{DIGEST3}"]])

    def test_a_release_with_pushed_platforms_but_no_index_is_completed(self) -> None:
        # The platforms pushed by digest in an earlier run, the index was never created.
        first = Registry()
        for platform in release.IMAGE_PLATFORMS:
            self.platform(first, "api", platform)
        self.assertEqual(first.tags, set())
        resumed = Registry()
        self.release_both(resumed, "api")
        self.assertEqual(len(resumed.started("docker buildx build")), 2)
        creates = resumed.started("docker buildx imagetools create")
        self.assertEqual(len(creates), 1)
        image = "ghcr.io/owner/mail-manager-api"
        self.assertEqual(creates[0][6:], [f"{image}@{DIGEST}", f"{image}@{DIGEST2}"])
        self.assertEqual(len(resumed.started("cosign sign")), 1)

    def test_a_second_resume_with_the_tag_builds_nothing_and_signs_only_when_unsigned(self) -> None:
        tags = {"ghcr.io/owner/mail-manager-api:1.2.3"}
        for signed in (False, True):
            with self.subTest(signed=signed):
                registry = Registry(tags, signed)
                self.release_both(registry, "api")
                self.assertEqual(registry.started("docker buildx build"), [])
                self.assertEqual((self.dir / "api-amd64").read_text(), "")
                self.assertEqual((self.dir / "api-arm64").read_text(), "")
                self.assertEqual(registry.started("docker buildx imagetools create"), [])
                self.assertEqual(len(registry.started("cosign sign")), 0 if signed else 1)

    def test_a_missing_tag_is_reported_as_handled(self) -> None:
        stderr = io.StringIO()
        with contextlib.redirect_stderr(stderr):
            self.assertIsNone(
                release.published_digest(Registry(), "Owner", "mail-manager-api", "1.2.3")
            )
        self.assertIn("mail-manager-api:1.2.3 is not in the registry yet", stderr.getvalue())


WORKFLOW = (ROOT / ".github" / "workflows" / "release.yaml").read_text()
OLD_MATRIX = """\
  image-platform:
    strategy:
      matrix:
        name: [api, app]
        include:
          - { platform: linux/amd64, arch: amd64, runner: ubuntu-latest }
          - { platform: linux/arm64, arch: arm64, runner: ubuntu-24.04-arm }
    steps: []
"""


class Workflow(unittest.TestCase):
    def test_the_platform_jobs_are_every_image_on_every_platform(self) -> None:
        jobs = expand_matrix(WORKFLOW, "image-platform")
        pairs = sorted((job["name"], job["platform"]) for job in jobs)
        expected = sorted((name, p) for name in release.IMAGES for p in release.IMAGE_PLATFORMS)
        self.assertEqual(pairs, expected)
        for job in jobs:
            self.assertEqual(job["platform"], f"linux/{job['arch']}")
            runner = "ubuntu-latest" if job["arch"] == "amd64" else "ubuntu-24.04-arm"
            self.assertEqual(job["runner"], runner)

    def test_every_image_has_an_index_job(self) -> None:
        jobs = expand_matrix(WORKFLOW, "image-manifest")
        self.assertEqual(sorted(job["name"] for job in jobs), sorted(release.IMAGES))

    def test_the_recipe_step_names_the_build_directory_of_every_image(self) -> None:
        found = re.search(r'git checkout "\$GITHUB_SHA" -- (.+)', WORKFLOW)
        assert found
        directories = {str(Path(file).parent) for file, _ in release.IMAGES.values()}
        self.assertEqual(set(found.group(1).split()), directories)

    def test_the_old_matrix_gives_arm64_only(self) -> None:
        jobs = expand_matrix(OLD_MATRIX, "image-platform")
        self.assertEqual({job["arch"] for job in jobs}, {"arm64"})
        self.assertEqual(len(jobs), 2)


class Main(unittest.TestCase):
    def run_main(self, *args: str, env: dict[str, str] | None = None, output: str = "") -> int:
        with (
            mock.patch.dict(os.environ, env or {}, clear=True),
            mock.patch.object(release, "subprocess_runner") as runner,
            contextlib.redirect_stderr(io.StringIO()),
        ):
            runner.return_value = output
            result = release.main(["release.py", *args])
            self.runner = runner
        return result

    def test_the_platform_step_outside_the_workflow_is_refused(self) -> None:
        env = {"RELEASE_TAG": "v1.2.3", "REPO_OWNER": "Owner"}
        self.assertEqual(self.run_main("image-platform", "web", "linux/arm64", env=env), 1)
        self.runner.assert_not_called()

    def test_the_manifest_step_outside_the_workflow_is_refused(self) -> None:
        env = {"RELEASE_TAG": "v1.2.3", "REPO_OWNER": "Owner"}
        self.assertEqual(self.run_main("image-manifest", "web", env=env), 1)
        self.runner.assert_not_called()

    def test_publishing_the_local_image_step_is_refused(self) -> None:
        env = {"GITHUB_ACTIONS": "true", "GITHUB_WORKFLOW": "release", "RELEASE_TAG": "v1.2.3"}
        self.assertEqual(self.run_main("--publish", "image", "web", env=env), 1)
        self.runner.assert_not_called()

    def test_the_chart_step_packages_the_chart(self) -> None:
        env = {"RELEASE_TAG": "v1.2.3", "REPO_OWNER": "Owner"}
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        path = Path(tmp.name) / "charts" / "mail-manager" / "Chart.yaml"
        path.parent.mkdir(parents=True)
        path.write_text(CHART)
        with mock.patch.object(release, "chart_file", lambda: path):
            self.assertEqual(self.run_main("chart", env=env), 0)
        calls = [call.args[0] for call in self.runner.call_args_list]
        self.assertEqual([c[:3] for c in calls], [["helm", "package", str(path.parent)]])

    def test_publishing_the_chart_outside_the_workflow_is_refused(self) -> None:
        env = {"RELEASE_TAG": "v1.2.3", "REPO_OWNER": "Owner"}
        self.assertEqual(self.run_main("--publish", "chart", env=env), 1)
        self.runner.assert_not_called()

    def test_verify_and_publish_outside_the_workflow_are_refused(self) -> None:
        for step in ("verify", "verify-release", "publish"):
            with self.subTest(step):
                self.assertEqual(self.run_main(step, env={"RELEASE_TAG": "v1.2.3"}), 1)
                self.runner.assert_not_called()

    def test_a_platform_that_is_not_built_is_refused(self) -> None:
        with self.assertRaises(SystemExit), contextlib.redirect_stderr(io.StringIO()):
            release.main(["release.py", "image-platform", "web", "linux/riscv64"])


CHART = 'version: 1.2.3\nappVersion: "1.2.3"\n'


class Verify(unittest.TestCase):
    def test_a_tag_on_main_with_a_matching_chart_passes(self) -> None:
        release.verify_tag(Recorder(answers={"git show": CHART}), "v1.2.3")

    def test_a_chart_of_another_version_fails(self) -> None:
        run = Recorder(answers={"git show": 'version: 1.2.2\nappVersion: "1.2.3"\n'})
        with self.assertRaises(ValueError):
            release.verify_tag(run, "v1.2.3")

    def test_a_tag_off_main_fails(self) -> None:
        run = Recorder(fail={"git merge-base": ""}, answers={"git show": CHART})
        with self.assertRaises(ValueError):
            release.verify_tag(run, "v1.2.3")

    def test_the_chart_is_read_from_the_tag(self) -> None:
        run = Recorder(answers={"git show": CHART})
        release.verify_tag(run, "v1.2.3")
        self.assertEqual(
            run.started("git show"),
            [["git", "show", "refs/tags/v1.2.3:charts/mail-manager/Chart.yaml"]],
        )


class Chart(unittest.TestCase):
    def chart_file(self, text: str) -> Path:
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        path = Path(tmp.name) / "charts" / "mail-manager" / "Chart.yaml"
        path.parent.mkdir(parents=True)
        path.write_text(text)
        return path

    def test_the_versions_of_the_chart_must_match_the_tag(self) -> None:
        release.check_chart_versions(CHART, "1.2.3")
        with self.assertRaises(ValueError):
            release.check_chart_versions(CHART, "1.2.4")

    def test_without_publish_the_chart_is_only_packaged(self) -> None:
        run = Recorder()
        release.release_chart(
            run, "v1.2.3", "Owner", REPO, False, chart_path=self.chart_file(CHART)
        )
        self.assertEqual(len(run.commands), 1)
        self.assertEqual(run.commands[0][:2], ["helm", "package"])

    def test_a_new_chart_is_pushed_and_signed(self) -> None:
        run = Recorder(
            fail={"helm pull": "not found", "cosign verify": "no signatures found"},
            answers={"helm push": f"Digest: {DIGEST}"},
        )
        release.release_chart(run, "v1.2.3", "Owner", REPO, True, chart_path=self.chart_file(CHART))
        self.assertEqual(len(run.started("helm push")), 1)
        self.assertEqual(Path(run.started("helm push")[0][2]).name, "mail-manager-1.2.3.tgz")
        self.assertEqual(run.started("helm push")[0][3], "oci://ghcr.io/owner/charts")
        self.assertEqual(
            run.started("cosign sign")[0],
            ["cosign", "sign", "--yes", f"ghcr.io/owner/charts/mail-manager@{DIGEST}"],
        )

    def test_a_refused_first_push_is_tried_again_after_a_wait(self) -> None:
        run = FailingPushes(
            1,
            {"helm push": f"Digest: {DIGEST}"},
            {"helm pull": "not found", "cosign verify": "no signatures found"},
        )
        sleeps: list[float] = []
        release.release_chart(
            run,
            "v1.2.3",
            "Owner",
            REPO,
            True,
            chart_path=self.chart_file(CHART),
            sleep=sleeps.append,
        )
        self.assertEqual(len(run.started("helm push")), 2)
        self.assertEqual(sleeps, [release.CHART_PUSH_WAIT_SECONDS])
        self.assertEqual(len(run.started("cosign sign")), 1)

    def test_a_push_that_is_refused_every_time_fails_the_run(self) -> None:
        run = FailingPushes(99, {}, {"helm pull": "not found"})
        with self.assertRaises(subprocess.CalledProcessError):
            release.release_chart(
                run,
                "v1.2.3",
                "Owner",
                REPO,
                True,
                chart_path=self.chart_file(CHART),
                sleep=lambda _seconds: None,
            )
        self.assertEqual(len(run.started("helm push")), release.CHART_PUSH_ATTEMPTS)
        self.assertEqual(run.started("cosign sign"), [])

    def test_a_published_chart_is_never_pushed_again(self) -> None:
        run = Recorder(answers={"helm pull": f"Digest: {DIGEST}"})
        release.release_chart(run, "v1.2.3", "Owner", REPO, True, chart_path=self.chart_file(CHART))
        self.assertEqual(run.started("helm push"), [])

    def test_a_chart_that_does_not_match_the_tag_is_refused(self) -> None:
        with self.assertRaises(ValueError):
            release.release_chart(
                Recorder(),
                "v1.2.3",
                "Owner",
                REPO,
                False,
                chart_path=self.chart_file('version: 0.0.0\nappVersion: "0.0.0"\n'),
            )


class VerifyRelease(unittest.TestCase):
    def test_a_tag_with_a_release_passes(self) -> None:
        run = Recorder(answers={"git show": CHART, "gh release list": "v1.2.2\nv1.2.3\n"})
        release.verify_tag(run, "v1.2.3", check_release=True)

    def test_a_tag_without_a_release_fails(self) -> None:
        run = Recorder(answers={"git show": CHART, "gh release list": "v1.2.2\n"})
        with self.assertRaises(ValueError):
            release.verify_tag(run, "v1.2.3", check_release=True)

    def test_verify_does_not_look_for_the_release(self) -> None:
        run = Recorder(answers={"git show": CHART})
        release.verify_tag(run, "v1.2.3")
        self.assertEqual(run.started("gh release list"), [])


class PublishRelease(unittest.TestCase):
    def test_the_draft_becomes_public(self) -> None:
        run = Recorder()
        release.publish_release(run, "v1.2.3")
        self.assertEqual(run.commands, [["gh", "release", "edit", "v1.2.3", "--draft=false"]])

    def test_a_bad_tag_is_refused(self) -> None:
        with self.assertRaises(ValueError):
            release.publish_release(Recorder(), "latest")


if __name__ == "__main__":
    unittest.main()
