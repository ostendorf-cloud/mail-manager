# SPDX-License-Identifier: Elastic-2.0
"""Tests of the chart install check, with every command replaced."""

import base64
import json
import sys
import unittest
from collections.abc import Sequence
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "scripts"))

import chart_install  # noqa: E402


class Recorder:
    """Records commands. A capture answers with what the step looks for."""

    def __init__(
        self, failing: str | None = None, phase: str = "Succeeded", blocked: bool = True
    ) -> None:
        self.commands: list[list[str]] = []
        self.written: dict[str, str] = {}
        self.pauses: list[float] = []
        self.failing = failing
        self.phase = phase
        self.blocked = blocked

    def __call__(self, command: Sequence[str]) -> int:
        self.commands.append(list(command))
        if self.failing and self.failing in command:
            return 1
        if any(word.endswith("-blocked") for word in command):
            return 1 if self.blocked else 0
        return 0

    def capture(self, command: Sequence[str]) -> tuple[int, str]:
        self.commands.append(list(command))
        if "--raw" in command:
            # An answer that holds the text every address is checked for.
            return 0, " ".join(text for _, _, text in chart_install.ADDRESSES)
        if "/mail-stub" in command:
            return 0, "-----BEGIN CERTIFICATE-----"
        if "cat" in command:
            return 0, "server: https://127.0.0.1:6443"
        return 0, self.phase

    def write(self, path: str, text: str) -> None:
        self.written[path] = text

    def go(self, engine: str = "docker") -> int:
        return chart_install.run_install(
            engine, "c1", "/tmp/x", 40000, self, self.capture, self.write, self.pauses.append
        )

    def flat(self) -> list[str]:
        return [" ".join(c) for c in self.commands]


class EngineTest(unittest.TestCase):
    def test_the_engine_is_the_first_word(self) -> None:
        self.assertEqual(chart_install.engine_of("podman compose"), "podman")
        self.assertEqual(chart_install.engine_of("docker compose"), "docker")


class SaveCommandTest(unittest.TestCase):
    def test_docker_saves_one_platform(self) -> None:
        self.assertEqual(
            chart_install.save_command("docker", "img", "a.tar", "x86_64"),
            ["docker", "save", "--output", "a.tar", "--platform", "linux/amd64", "img"],
        )
        self.assertIn("linux/arm64", chart_install.save_command("docker", "i", "a", "aarch64"))

    def test_podman_has_no_platform_flag(self) -> None:
        self.assertEqual(
            chart_install.save_command("podman", "img", "a.tar", "arm64"),
            ["podman", "save", "--output", "a.tar", "img"],
        )


class ClusterTest(unittest.TestCase):
    def test_k3s_is_pinned_by_tag_and_digest(self) -> None:
        self.assertRegex(
            chart_install.K3S_IMAGE, r"^rancher/k3s:v[\d.]+-k3s\d@sha256:[0-9a-f]{64}$"
        )

    def test_the_cluster_keeps_the_network_policy_controller(self) -> None:
        command = " ".join(chart_install.cluster_command("docker", "c1", 40000))
        self.assertIn("--privileged", command)
        self.assertIn("127.0.0.1:40000:6443", command)
        self.assertNotIn("disable-network-policy", command)
        self.assertNotIn("flannel-backend=none", command)

    def test_the_chart_is_in_the_repository(self) -> None:
        self.assertTrue((chart_install.CHART / "Chart.yaml").is_file())
        self.assertTrue((chart_install.CHART / "ci" / "backing-fixture.yaml").is_file())
        for name in ("roles.sql", "owner.sql"):
            self.assertTrue((chart_install.POSTGRES_INIT / name).is_file())


def set_values(arguments: list[str]) -> dict[str, str]:
    pairs = zip(arguments, arguments[1:], strict=False)
    return dict(v.split("=", 1) for flag, v in pairs if flag in ("--set", "--set-json"))


class InstallArgumentsTest(unittest.TestCase):
    def test_points_the_chart_at_the_local_images_and_never_pulls(self) -> None:
        values = set_values(chart_install.install_arguments())
        for component in ("api", "app"):
            self.assertTrue(values[f"{component}.imageRepository"].startswith("localhost/"))
            self.assertEqual(values[f"{component}.imageTag"], "local")
            self.assertEqual(values[f"{component}.imagePullPolicy"], "Never")

    def test_switches_on_what_production_has(self) -> None:
        values = set_values(chart_install.install_arguments())
        self.assertEqual(values["networkPolicyEnabled"], "true")
        self.assertEqual(values["api.ingressEnabled"], "true")
        self.assertEqual(values["app.ingressEnabled"], "true")

    def test_the_policy_admits_the_own_namespace_only(self) -> None:
        values = set_values(chart_install.install_arguments())
        self.assertEqual(json.loads(values["networkPolicyIngressFrom"]), [{"podSelector": {}}])

    def test_every_destination_is_the_backing_namespace(self) -> None:
        values = set_values(chart_install.install_arguments())
        for peers in ("Database", "Mail", "Oidc", "Ai"):
            selector = json.loads(values[f"networkPolicy{peers}To"])[0]["namespaceSelector"]
            self.assertEqual(
                selector["matchLabels"]["kubernetes.io/metadata.name"], chart_install.BACKING
            )

    def test_the_mail_stub_is_a_private_mail_server_with_its_certificate(self) -> None:
        values = set_values(chart_install.install_arguments())
        self.assertEqual(values["api.privateMailHosts[0]"], chart_install.MAIL_HOST)
        self.assertEqual(values["api.mailCaConfigMapName"], "mail-ca")
        fixture = (chart_install.CHART / "ci" / "backing-fixture.yaml").read_text(encoding="utf-8")
        self.assertIn(f"value: {chart_install.MAIL_HOST}\n", fixture)
        self.assertIn(f"value: {chart_install.ISSUER}\n", fixture)


class SecretsTest(unittest.TestCase):
    def test_the_encryption_key_is_new_in_every_run(self) -> None:
        first = chart_install.new_secrets()["mail-manager-key"].removeprefix("key=")
        second = chart_install.new_secrets()["mail-manager-key"].removeprefix("key=")
        self.assertNotEqual(first, second)
        self.assertEqual(len(base64.b64decode(first)), 32)

    def test_each_database_url_has_its_own_role(self) -> None:
        secrets = chart_install.new_secrets()
        self.assertIn("//mail_manager_app:", secrets["mail-manager-database"])
        self.assertIn("//mail_manager_owner:", secrets["mail-manager-database-owner"])


class RunInstallTest(unittest.TestCase):
    def test_runs_every_step_and_removes_the_cluster(self) -> None:
        run = Recorder()
        self.assertEqual(run.go(), 0)
        self.assertEqual(sum(c.startswith("helm test") for c in run.flat()), 3)
        self.assertEqual(run.commands[-1], ["docker", "rm", "--force", "--volumes", "c1"])

    def test_the_kubeconfig_points_at_the_published_port(self) -> None:
        run = Recorder()
        run.go()
        self.assertEqual(run.written["/tmp/x/kubeconfig"], "server: https://127.0.0.1:40000")

    def test_imports_the_image_before_the_install(self) -> None:
        run = Recorder()
        run.go()
        flat = run.flat()
        imports = [i for i, c in enumerate(flat) if " images import " in c]
        install = next(i for i, c in enumerate(flat) if c.startswith("helm install"))
        self.assertEqual(len(imports), 6)
        self.assertLess(max(imports), install)

    def test_saves_only_names_that_a_step_before_has_tagged(self) -> None:
        # Compose names what it builds without a registry. Docker does not add localhost/ to
        # such a name, so an image that no step tagged does not exist under that name.
        compose = (ROOT / "compose.yaml").read_text(encoding="utf-8")
        run = Recorder()
        run.go()
        tagged: set[str] = set()
        for command in run.commands:
            if command[1] == "tag":
                source, target = command[2], command[3]
                if "@sha256:" not in source:
                    self.assertIn(f"image: {source}\n", compose)
                tagged.add(target)
            elif command[1] == "save":
                self.assertIn(command[-1], tagged)

    def test_installs_with_the_flags_that_roll_back_a_failure(self) -> None:
        run = Recorder()
        run.go()
        install = next(c for c in run.flat() if c.startswith("helm install"))
        for flag in ("--wait", "--wait-for-jobs", "--rollback-on-failure"):
            self.assertIn(flag, install)

    def test_waits_for_the_cluster_with_pauses(self) -> None:
        class Late(Recorder):
            def capture(self, command: Sequence[str]) -> tuple[int, str]:
                if "cat" in command and not self.pauses:
                    self.commands.append(list(command))
                    return 1, ""
                return super().capture(command)

        run = Late()
        self.assertEqual(run.go(), 0)
        self.assertEqual(run.pauses[:1], [2])

    def test_a_failed_install_prints_the_diagnosis_and_removes_the_cluster(self) -> None:
        run = Recorder(failing="install")
        self.assertEqual(run.go(), 1)
        flat = run.flat()
        self.assertFalse(any(c.startswith("helm test") for c in flat))
        for needle in (
            "describe pods",
            "get events",
            "component=api",
            "component=migrate",
            "--namespace mail-manager-backing logs",
            "get pods,networkpolicies --all-namespaces",
        ):
            self.assertTrue(any(needle in c for c in flat), needle)
        self.assertEqual(run.commands[-1], ["docker", "rm", "--force", "--volumes", "c1"])


class PolicyTest(unittest.TestCase):
    def test_a_pod_of_the_own_namespace_is_admitted_and_another_is_blocked(self) -> None:
        run = Recorder()
        run.go()
        flat = run.flat()
        allowed = next(c for c in flat if "policy-allowed" in c)
        blocked = next(c for c in flat if "policy-blocked" in c)
        self.assertIn("--namespace mail-manager ", allowed)
        self.assertIn("--namespace default", blocked)
        self.assertIn("healthcheck", blocked)

    def test_the_policy_is_proven_after_the_install_and_before_the_tests(self) -> None:
        run = Recorder()
        run.go()
        flat = run.flat()
        install = next(i for i, c in enumerate(flat) if c.startswith("helm install"))
        probe = next(i for i, c in enumerate(flat) if "policy-blocked" in c)
        first_test = next(i for i, c in enumerate(flat) if c.startswith("helm test"))
        self.assertLess(install, probe)
        self.assertLess(probe, first_test)

    def test_a_policy_that_blocks_nothing_fails_the_check(self) -> None:
        run = Recorder(blocked=False)
        self.assertEqual(run.go(), 1)
        self.assertFalse(any(c.startswith("helm test") for c in run.flat()))
        self.assertEqual(run.commands[-1], ["docker", "rm", "--force", "--volumes", "c1"])

    def test_the_egress_pods_differ_in_the_labels_of_the_api_only(self) -> None:
        run = Recorder()
        run.go()
        allowed = next(c for c in run.commands if "egress-allowed" in c)
        blocked = next(c for c in run.commands if "egress-blocked" in c)
        self.assertNotIn("--labels", allowed)
        index = blocked.index("--labels")
        self.assertEqual(blocked[index + 1], chart_install.API_LABELS)
        rest = blocked[:index] + blocked[index + 2 :]
        self.assertEqual([w.replace("-blocked", "-allowed") for w in rest], allowed)

    def test_the_database_admits_the_namespace_of_the_chart_only(self) -> None:
        run = Recorder()
        run.go()
        flat = run.flat()
        self.assertIn("--namespace mail-manager ", next(c for c in flat if "database-allowed" in c))
        self.assertIn("--namespace default", next(c for c in flat if "database-blocked" in c))


class RealUseTest(unittest.TestCase):
    def test_runs_after_the_install_and_before_the_upgrades(self) -> None:
        run = Recorder()
        run.go()
        flat = run.flat()
        use = next(i for i, c in enumerate(flat) if " run real-use " in c)
        install = next(i for i, c in enumerate(flat) if c.startswith("helm install"))
        upgrade = next(i for i, c in enumerate(flat) if c.startswith("helm upgrade"))
        self.assertLess(install, use)
        self.assertLess(use, upgrade)

    def test_sends_the_host_and_origin_that_the_server_answers_to(self) -> None:
        values = set_values(chart_install.install_arguments())
        self.assertIn(f"api={values['publicUrl']}\n", chart_install.REAL_USE)
        self.assertIn(f"Origin: {values['appUrl']}", chart_install.REAL_USE)

    def test_waits_for_a_sentence_that_the_model_stub_says(self) -> None:
        stub = (ROOT / "cmd" / "mail-stub" / "main.go").read_text(encoding="utf-8")
        self.assertIn(chart_install.SUMMARY, stub)

    def test_a_failed_use_fails_the_check(self) -> None:
        run = Recorder(failing="real-use")
        self.assertEqual(run.go(), 1)
        self.assertFalse(any(c.startswith("helm upgrade") for c in run.flat()))


class AddressesTest(unittest.TestCase):
    def test_loads_every_address_through_the_service(self) -> None:
        run = Recorder()
        run.go()
        loads = [c for c in run.flat() if "get --raw" in c]
        self.assertEqual(len(loads), len(chart_install.ADDRESSES))
        for service, path, _ in chart_install.ADDRESSES:
            self.assertTrue(any(f"services/{service}:http/proxy{path}" in c for c in loads), path)

    def test_a_page_without_the_text_fails_the_check(self) -> None:
        class Silent(Recorder):
            def capture(self, command: Sequence[str]) -> tuple[int, str]:
                if "--raw" in command:
                    self.commands.append(list(command))
                    return 0, ""
                return super().capture(command)

        run = Silent()
        self.assertEqual(run.go(), 1)
        self.assertEqual(run.commands[-1], ["docker", "rm", "--force", "--volumes", "c1"])


class UpgradeAndTestPodTest(unittest.TestCase):
    def test_upgrades_twice_and_tests_after_each(self) -> None:
        run = Recorder()
        run.go()
        upgrades = [c for c in run.flat() if c.startswith("helm upgrade")]
        self.assertEqual(len(upgrades), 2)
        self.assertIn("api.logLevel=debug", upgrades[0])
        for component in ("api", "app"):
            self.assertIn(f"{component}.hardeningEnabled=false", upgrades[1])
        for upgrade in upgrades:
            self.assertIn("--wait", upgrade)

    def test_a_test_that_never_ran_fails_the_check(self) -> None:
        run = Recorder(phase="")
        self.assertEqual(run.go(), 1)
        self.assertEqual(run.commands[-1], ["docker", "rm", "--force", "--volumes", "c1"])
        self.assertFalse(any(c.startswith("helm upgrade") for c in run.flat()))

    def test_a_test_pod_that_failed_fails_the_check(self) -> None:
        self.assertEqual(Recorder(phase="Failed").go(), 1)


class MainTest(unittest.TestCase):
    def test_wrong_usage_returns_two(self) -> None:
        self.assertEqual(chart_install.main(["chart_install.py"]), 2)


if __name__ == "__main__":
    unittest.main()
