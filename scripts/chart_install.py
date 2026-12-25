# SPDX-License-Identifier: Elastic-2.0
"""Installs the chart into a throwaway k3s cluster with the images built from the branch.

The cluster is k3s in one container. It is k3s and not kind on purpose: k3s enforces NetworkPolicy
with kube-router, the controller of production, and a new pod waits about two seconds before
kube-router lets it through a policy. The default network of kind (kindnet) enforces no policy at
all, so a start-up that fails in that gap passes on kind and fails in production.

The check loads the images that the task built and starts PostgreSQL, the sign-in stub and the mail
server and model stub from `ci/backing-fixture.yaml` in a namespace of their own. It creates the
Secrets and the ConfigMap with the certificate of the mail stub, and installs the chart with the
NetworkPolicies and the Ingresses on. The install runs with `--wait`, `--wait-for-jobs` and
`--rollback-on-failure` (the new name of `--atomic` in Helm 4).

The check then proves:

- Ingress: a pod of the own namespace reaches the API and a pod of another namespace does not.
- Egress: a pod with the labels of the API cannot reach the web app, a pod without them can.
- The policy of the database: it admits the own namespace only.
- Real use: it signs in, connects the mailbox of the stub and waits for a summary of the model.

It runs `helm test`, loads the probes of the API and the settings of the web app through the
Services, and upgrades twice, with a changed log level and with the container hardening switched
off. `helm test` runs after each upgrade. A test that did not run, or did not pass, fails the
check. The cluster is deleted at the end, also after a failure. A failure prints the pods, the
events and the logs of the API, of the migration and of the backing services.

Usage:
    python scripts/chart_install.py "<compose command>"

The container engine is the first word of the Compose command.
"""

from __future__ import annotations

import base64
import os
import platform
import secrets
import shlex
import socket
import subprocess
import sys
import tempfile
import time
from collections.abc import Callable, Sequence
from dataclasses import dataclass
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
CHART = ROOT / "charts" / "mail-manager"
POSTGRES_INIT = ROOT / "build" / "postgres"
NAMESPACE = "mail-manager"
BACKING = "mail-manager-backing"
RELEASE = "mail-manager"
API = f"{RELEASE}-api"
WEB = f"{RELEASE}-app"
# The cluster image, by tag and digest. The tag is the Kubernetes version of `kubectl` in mise.toml.
K3S_IMAGE = (
    "rancher/k3s:v1.37.4-k3s1@sha256:"
    "df13d70f3ae9f8b4fc60516ef6c78d6f7da7367e41016611ed9a7f2e9b804f9a"
)
# Compose builds these images. The engines name them differently (Podman adds localhost/), so the
# check tags each as localhost/<name>:local and loads that name into the cluster.
BUILT_IMAGES = (
    "mail-manager-api:local",
    "mail-manager-web:local",
    "mail-manager-oidc-stub:local",
    "mail-manager-mail-stub:local",
)
IMAGE, WEB_IMAGE, STUB_IMAGE, MAIL_IMAGE = (f"localhost/{built}" for built in BUILT_IMAGES)
# The other images of the cluster, pinned: the database of compose.yaml and a client with curl.
POSTGRES_SOURCE = (
    "docker.io/library/postgres:18.7-alpine3.25@sha256:"
    "5a7b763f3942d5a6fb42d1d966db8b86de69dfb6ebe7a95670231bc110622a9d"
)
POSTGRES_IMAGE = "localhost/mail-manager-ci-postgres:local"
CURL_SOURCE = (
    "docker.io/curlimages/curl:8.24.0@sha256:"
    "7e4453d5b75226300a567e6b7b865d8c0da503d1550bbf5cd57849d69c8d9d4c"
)
CURL_IMAGE = "localhost/mail-manager-ci-curl:local"
# The public address of the API in this installation. The server answers requests for its host only.
PUBLIC_HOST = "localhost:8080"
APP_URL = "http://localhost:3000"
# The addresses of the stubs as pods of the own namespace reach them.
ISSUER = f"http://oidc-stub.{BACKING}:8090"
MAIL_HOST = f"mail-stub.{BACKING}"
MODEL_URL = f"http://{MAIL_HOST}:8091/v1"
# A sentence of the model stub. It appears only when a summary went all the way.
SUMMARY = "An invoice of 42.00 EUR"
# The labels that the policy of the API selects.
API_LABELS = (
    f"app.kubernetes.io/name={RELEASE},app.kubernetes.io/instance={RELEASE},"
    "app.kubernetes.io/component=api"
)

# Signs in through the stub, connects the mailbox of the mail stub and waits for a summary. The
# server reads the days in the time zone of the person, so the days around now are read.
REAL_USE = f"""
set -eu
api=http://{PUBLIC_HOST}
req() {{
  curl --silent --show-error --connect-timeout 5 --max-time 30 \
    --connect-to {PUBLIC_HOST}:{API}:8080 --cookie /tmp/jar --cookie-jar /tmp/jar "$@"
}}
# A new pod and a new Service need a moment, so both calls try again after a fixed pause.
redirect() {{
  req --retry 15 --retry-delay 2 --retry-all-errors \
    --output /dev/null --write-out '%{{redirect_url}}' "$1"
}}
login=$(redirect "$api/v1/auth/login")
callback=$(redirect "$login")
req --output /dev/null "$callback"
req --fail --output /dev/null "$api/v1/me"
echo "signed in"
status=$(req --output /tmp/mailbox --write-out '%{{http_code}}' \
  --header 'Origin: {APP_URL}' --header 'Content-Type: application/json' \
  --data '{{"name":"Stub","host":"{MAIL_HOST}","port":993,"security":"tls",\
"username":"user@example.com","password":"mail-stub-password"}}' \
  "$api/v1/mailboxes")
echo "connect the mailbox: $status"
cat /tmp/mailbox
echo
[ "$status" = 201 ]
tries=0
while [ "$tries" -lt 60 ]; do
  now=$(date +%s)
  for at in $((now + 7200)) "$now" $((now - 86400)); do
    req --fail --output /tmp/messages "$api/v1/messages?date=$(date -u -d "@$at" +%F)"
    if grep -q '{SUMMARY}' /tmp/messages; then
      echo "a summary of the model:"
      cat /tmp/messages
      echo
      exit 0
    fi
  done
  tries=$((tries + 1))
  sleep 3
done
cat /tmp/messages
echo
echo "no summary of the model appeared"
exit 1
"""

# Both pods of an egress or database proof wait first, because kube-router needs a moment before a
# new pod is bound by its policy, and then try for the same bounded time.
REACH_WEB = f"""
sleep 5
exec curl --silent --show-error --fail --output /dev/null --connect-timeout 2 --max-time 5 \
  --retry 5 --retry-delay 2 --retry-all-errors --retry-max-time 30 http://{WEB}:8080/healthz
"""
REACH_DATABASE = f"""
sleep 5
for try in 1 2 3 4 5; do
  pg_isready -h postgres.{BACKING} -t 3 && exit 0
  sleep 2
done
exit 1
"""


def database_url(role: str) -> str:
    """The roles and passwords of build/postgres/roles.sql, which every checkout knows."""
    return f"postgres://{role}:{role}@postgres.{BACKING}:5432/mail_manager?sslmode=disable"


def new_secrets() -> dict[str, str]:
    """The Secrets of the throwaway installation. The encryption key is new in every run."""
    key = base64.b64encode(secrets.token_bytes(32)).decode("ascii")
    return {
        "mail-manager-database": f"url={database_url('mail_manager_app')}",
        "mail-manager-database-owner": f"url={database_url('mail_manager_owner')}",
        "mail-manager-oidc": "clientSecret=mail-manager-local-secret",
        "mail-manager-key": f"key={key}",
    }


Runner = Callable[[Sequence[str]], int]
Capture = Callable[[Sequence[str]], tuple[int, str]]
Writer = Callable[[str, str], None]


@dataclass(frozen=True)
class Step:
    """One command. With expect the output of the command must equal it, with contains it must
    hold it. With blocked the command must fail. With retries a failing command runs again after
    a pause. With write_to the output goes to that file, after the text of replace (old, new) is
    swapped."""

    label: str
    command: list[str]
    expect: str | None = None
    contains: str | None = None
    blocked: bool = False
    retries: int = 0
    write_to: str | None = None
    replace: tuple[str, str] | None = None


# The Service, the path below it and the text the answer must hold.
ADDRESSES = (
    (API, "/healthz", "ok"),
    (API, "/readyz", "ready"),
    (WEB, "/config.json", f"http://{PUBLIC_HOST}"),
)


def engine_of(compose: str) -> str:
    """Returns the container engine, the first word of the Compose command."""
    return shlex.split(compose)[0]


def save_command(engine: str, image: str, archive: str, machine: str) -> list[str]:
    """Saves one image to an archive. Docker saves only the platform of the cluster: an image
    pulled by digest has no content for the other platforms, and the import would fail."""
    command = [engine, "save", "--output", archive]
    if engine == "docker":
        arch = {"x86_64": "amd64", "amd64": "amd64", "arm64": "arm64", "aarch64": "arm64"}.get(
            machine.lower(), machine
        )
        command += ["--platform", f"linux/{arch}"]
    return [*command, image]


def cluster_name(pid: int) -> str:
    return f"{RELEASE}-chart-{pid}"


def free_port() -> int:
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        return int(sock.getsockname()[1])


def install_arguments() -> list[str]:
    """The values that point the chart at the local images and the stubs, and switch on what
    production has: the NetworkPolicies and the Ingresses. The policy admits the pods of the own
    namespace, and every destination outside DNS is the backing namespace."""
    values = {
        "api.imageRepository": IMAGE.rsplit(":", 1)[0],
        "api.imageTag": "local",
        "api.imagePullPolicy": "Never",
        "app.imageRepository": WEB_IMAGE.rsplit(":", 1)[0],
        "app.imageTag": "local",
        "app.imagePullPolicy": "Never",
        "networkPolicyEnabled": "true",
        "api.ingressEnabled": "true",
        "api.ingressHost": "example.test",
        "app.ingressEnabled": "true",
        "app.ingressHost": "app.example.test",
        # The stubs have no TLS, which the server accepts with a public address on loopback only.
        "publicUrl": f"http://{PUBLIC_HOST}",
        "appUrl": APP_URL,
        "api.oidcIssuer": ISSUER,
        "api.oidcClientId": "mail-manager-local",
        "api.allowedEmails[0]": "user@example.com",
        "api.databaseUrlSecretName": "mail-manager-database",
        "api.oidcClientSecretName": "mail-manager-oidc",
        "api.encryptionKeySecretName": "mail-manager-key",
        "migrate.databaseUrlSecretName": "mail-manager-database-owner",
        "api.privateMailHosts[0]": MAIL_HOST,
        "api.mailCaConfigMapName": "mail-ca",
        "api.aiBaseUrl": MODEL_URL,
        "api.aiModel": "mail-stub",
    }
    arguments: list[str] = []
    for key, value in values.items():
        arguments += ["--set", f"{key}={value}"]
    backing = (
        '[{"namespaceSelector":{"matchLabels":{"kubernetes.io/metadata.name":"' + BACKING + '"}}}]'
    )
    # A pod selector without a namespace selector means the namespace of the policy.
    arguments += ["--set-json", 'networkPolicyIngressFrom=[{"podSelector":{}}]']
    for peers in ("Database", "Mail", "Oidc", "Ai"):
        arguments += ["--set-json", f"networkPolicy{peers}To={backing}"]
    return arguments


def cluster_command(engine: str, name: str, port: int) -> list[str]:
    """Starts k3s. Traefik, the load balancer and the metrics server are off: the check needs none
    of them. The network policy controller, the storage class and the DNS stay on."""
    return [
        engine, "run", "--detach", "--name", name, "--privileged",
        "--tmpfs", "/run", "--tmpfs", "/var/run",
        "--publish", f"127.0.0.1:{port}:6443",
        K3S_IMAGE, "server",
        "--disable=traefik", "--disable=servicelb", "--disable=metrics-server",
        "--tls-san=127.0.0.1", "--write-kubeconfig-mode=644",
    ]  # fmt: skip


def probe_command(kubeconfig: str, name: str, namespace: str) -> list[str]:
    """A pod that runs the health check of the image against the Service and ends with its exit
    code. It runs in `namespace`, so the policy sees the namespace it comes from."""
    return [
        "kubectl", "--kubeconfig", kubeconfig, "run", name, "--namespace", namespace,
        "--rm", "--stdin", "--restart=Never", "--image", IMAGE, "--image-pull-policy=Never",
        "--env", f"MAIL_MANAGER_LISTEN_ADDR={API}.{NAMESPACE}:8080",
        # A new pod waits a moment before the policy lets it through, so the check tries again.
        "--env", "MAIL_MANAGER_HEALTHCHECK_WAIT=20s", "--", "healthcheck",
    ]  # fmt: skip


def shell_command(
    kubeconfig: str,
    name: str,
    namespace: str,
    image: str,
    script: str,
    labels: str | None = None,
) -> list[str]:
    """A pod that runs a shell script, prints what it says and ends with its exit code."""
    label = ["--labels", labels] if labels else []
    return [
        "kubectl", "--kubeconfig", kubeconfig, "run", name, "--namespace", namespace, *label,
        "--rm", "--stdin", "--restart=Never", "--image", image, "--image-pull-policy=Never",
        "--command", "--", "sh", "-c", script,
    ]  # fmt: skip


def image_steps(engine: str, name: str, archive_dir: str, image: str) -> list[Step]:
    """Loads one image of the host into the cluster."""
    file = image.split("/")[-1].split(":")[0] + ".tar"
    archive = str(Path(archive_dir) / file)
    return [
        Step(f"save {image}", save_command(engine, image, archive, platform.machine())),
        Step(f"copy {image}", [engine, "cp", archive, f"{name}:/tmp/{file}"]),
        Step(
            f"import {image}",
            [engine, "exec", name, "ctr", "--namespace", "k8s.io", "images", "import",
             f"/tmp/{file}"],
        ),
    ]  # fmt: skip


def setup_steps(engine: str, name: str, archive_dir: str, port: int) -> list[Step]:
    """The cluster, the images, the namespaces, the Secrets and the backing services."""
    kubeconfig = str(Path(archive_dir) / "kubeconfig")
    certificate = str(Path(archive_dir) / "ca.crt")
    kubectl = ["kubectl", "--kubeconfig", kubeconfig]
    namespaced = [*kubectl, "--namespace", NAMESPACE]
    backing = [*kubectl, "--namespace", BACKING]
    images: list[Step] = [
        *(
            Step(f"tag localhost/{built}", [engine, "tag", built, f"localhost/{built}"])
            for built in BUILT_IMAGES
        ),
        Step("pull the database", [engine, "pull", POSTGRES_SOURCE]),
        Step("tag the database", [engine, "tag", POSTGRES_SOURCE, POSTGRES_IMAGE]),
        Step("pull curl", [engine, "pull", CURL_SOURCE]),
        Step("tag curl", [engine, "tag", CURL_SOURCE, CURL_IMAGE]),
    ]
    for image in (IMAGE, WEB_IMAGE, STUB_IMAGE, MAIL_IMAGE, POSTGRES_IMAGE, CURL_IMAGE):
        images += image_steps(engine, name, archive_dir, image)
    secret_steps = [
        Step(
            f"create the Secret {secret}",
            [*namespaced, "create", "secret", "generic", secret, f"--from-literal={literal}"],
        )
        for secret, literal in new_secrets().items()
    ]
    return [
        Step("start the cluster", cluster_command(engine, name, port)),
        Step(
            "read the kubeconfig",
            [engine, "exec", name, "cat", "/etc/rancher/k3s/k3s.yaml"],
            retries=60,
            write_to=kubeconfig,
            replace=("https://127.0.0.1:6443", f"https://127.0.0.1:{port}"),
        ),
        Step(
            "wait for the node",
            [*kubectl, "wait", "--for=condition=Ready", "node", "--all", "--timeout=10s"],
            retries=30,
        ),
        *images,
        Step("create the namespace", [*kubectl, "create", "namespace", NAMESPACE]),
        Step("create the backing namespace", [*kubectl, "create", "namespace", BACKING]),
        *secret_steps,
        Step(
            "create the files of the database",
            [*backing, "create", "configmap", "postgres-init",
             f"--from-file=10-roles.sql={POSTGRES_INIT / 'roles.sql'}",
             f"--from-file=20-owner.sql={POSTGRES_INIT / 'owner.sql'}"],
        ),
        Step(
            "start the backing services",
            [*backing, "apply", "--filename", str(CHART / "ci" / "backing-fixture.yaml")],
        ),
        Step(
            "wait for the backing services",
            [*backing, "wait", "--for=condition=Ready", "pod/postgres", "pod/oidc-stub",
             "pod/mail-stub", "--timeout=180s"],
        ),
        Step(
            "read the certificate of the mail stub",
            [*backing, "exec", "mail-stub", "--", "/mail-stub", "ca"],
            retries=5,
            write_to=certificate,
        ),
        Step(
            "create the ConfigMap of the certificate",
            [*namespaced, "create", "configmap", "mail-ca", f"--from-file=ca.crt={certificate}"],
        ),
    ]  # fmt: skip


def real_use_step(kubeconfig: str) -> Step:
    """Uses the installation as a person does, through the policy of the API: the database with
    the role of the server, the sign-in, the certificate, the mail server and the model."""
    return Step(
        "sign in, connect a mailbox and get a summary",
        shell_command(kubeconfig, "real-use", NAMESPACE, CURL_IMAGE, REAL_USE),
    )


def address_steps(kubeconfig: str) -> list[Step]:
    """Loads the probes and the settings of the web app through the Services."""
    steps_: list[Step] = []
    for service, path, text in ADDRESSES:
        raw = f"/api/v1/namespaces/{NAMESPACE}/services/{service}:http/proxy{path}"
        steps_.append(
            Step(
                f"load {path}",
                ["kubectl", "--kubeconfig", kubeconfig, "get", "--raw", raw],
                contains=text,
                retries=15,
            )
        )
    return steps_


def policy_steps(kubeconfig: str) -> list[Step]:
    """Proves both directions of the policy of the chart, and the one of the database. Each
    blocked pod has a control first, else a broken image would pass as blocked."""
    web = (kubeconfig, NAMESPACE, CURL_IMAGE, REACH_WEB)
    return [
        Step(
            "reach the API from a pod of its namespace",
            probe_command(kubeconfig, "policy-allowed", NAMESPACE),
            retries=10,
        ),
        Step(
            "see the policy block a pod of another namespace",
            probe_command(kubeconfig, "policy-blocked", "default"),
            blocked=True,
        ),
        Step(
            "reach the web app from a pod without the labels of the API",
            shell_command(web[0], "egress-allowed", *web[1:]),
        ),
        Step(
            "see the policy keep a pod with the labels of the API from the web app",
            shell_command(web[0], "egress-blocked", *web[1:], labels=API_LABELS),
            blocked=True,
        ),
        Step(
            "reach the database from the namespace of the chart",
            shell_command(
                kubeconfig, "database-allowed", NAMESPACE, POSTGRES_IMAGE, REACH_DATABASE
            ),
        ),
        Step(
            "see the database refuse a pod of another namespace",
            shell_command(
                kubeconfig, "database-blocked", "default", POSTGRES_IMAGE, REACH_DATABASE
            ),
            blocked=True,
        ),
    ]


def hardening_off_arguments() -> list[str]:
    """Switches the hardening of every pod off, with contexts of the operator."""
    pod = '{"runAsNonRoot":true,"runAsUser":65532,"fsGroup":65532}'
    container = '{"readOnlyRootFilesystem":true}'
    arguments: list[str] = []
    for component in ("api", "app"):
        arguments += ["--set", f"{component}.hardeningEnabled=false"]
        arguments += ["--set-json", f"{component}.podSecurityContext={pod}"]
        arguments += ["--set-json", f"{component}.securityContext={container}"]
    return arguments


def helm_steps(kubeconfig: str) -> list[Step]:
    """Install, the policy proof, then two upgrades, each followed by the chart tests and a look
    at their pod."""
    kubectl = ["kubectl", "--kubeconfig", kubeconfig, "--namespace", NAMESPACE]
    base = ["--kubeconfig", kubeconfig, "--namespace", NAMESPACE]
    wait = ["--wait", "--wait-for-jobs", "--rollback-on-failure", "--timeout", "5m"]
    chart_test = ["helm", "test", RELEASE, *base, "--timeout", "3m", "--logs"]
    # The pod of the test hook stays after a pass, so a test that never ran is noticed.
    test_pod = [
        *kubectl,
        "get",
        "pods",
        "--selector",
        "app.kubernetes.io/component=test",
        "--output",
        "jsonpath={.items[*].status.phase}",
    ]
    upgrade = ["helm", "upgrade", RELEASE, str(CHART), *base, *wait, "--reuse-values"]
    return [
        Step(
            "install the chart",
            ["helm", "install", RELEASE, str(CHART), *base, *wait] + install_arguments(),
        ),
        *policy_steps(kubeconfig),
        Step("run the chart tests", chart_test),
        Step("see the chart test pod pass", test_pod, "Succeeded"),
        *address_steps(kubeconfig),
        real_use_step(kubeconfig),
        Step("upgrade with a changed log level", [*upgrade, "--set", "api.logLevel=debug"]),
        Step("run the chart tests after the upgrade", chart_test),
        Step("see the chart test pod pass after the upgrade", test_pod, "Succeeded"),
        Step(
            "upgrade with the hardening switched off",
            # Not ci/hardening-off-values.yaml: it renders on its own, so its addresses would
            # replace the ones of the test.
            [*upgrade, *hardening_off_arguments()],
        ),
        Step("run the chart tests with the hardening off", chart_test),
        Step("see the chart test pod pass with the hardening off", test_pod, "Succeeded"),
    ]


def steps(engine: str, name: str, archive_dir: str, port: int) -> list[Step]:
    kubeconfig = str(Path(archive_dir) / "kubeconfig")
    return [*setup_steps(engine, name, archive_dir, port), *helm_steps(kubeconfig)]


def diagnose_commands(engine: str, name: str, archive_dir: str) -> list[list[str]]:
    """What a person needs after a failure: the pods, the events, the description of the pods and
    the logs of the API, of the migration and of the backing services."""
    kubeconfig = str(Path(archive_dir) / "kubeconfig")
    kubectl = ["kubectl", "--kubeconfig", kubeconfig]
    mine = [*kubectl, "--namespace", NAMESPACE]
    backing = [*kubectl, "--namespace", BACKING]
    logs = ["--prefix", "--all-containers", "--ignore-errors", "--tail=50"]
    return [
        [*kubectl, "get", "pods,networkpolicies", "--all-namespaces", "--output", "wide"],
        [*mine, "get", "events", "--sort-by", ".lastTimestamp"],
        [*mine, "logs", "--selector", "app.kubernetes.io/component=api", *logs],
        [*mine, "logs", "--selector", "app.kubernetes.io/component=migrate", *logs],
        *(
            [*backing, "logs", "--selector", f"app={app}", *logs]
            for app in ("postgres", "oidc-stub", "mail-stub")
        ),
        [*backing, "get", "events", "--sort-by", ".lastTimestamp"],
        [*mine, "describe", "pods"],
        ["helm", "history", RELEASE, "--kubeconfig", kubeconfig, "--namespace", NAMESPACE],
        [engine, "logs", "--tail", "40", name],
    ]  # fmt: skip


def run_step(
    step: Step,
    run: Runner,
    capture: Capture,
    write: Writer,
    pause: Callable[[float], None],
) -> bool:
    """Runs one step, again after a pause when it has retries. Returns whether it passed."""
    attempts = step.retries + 1
    ok = False
    for attempt in range(attempts):
        if attempt:
            pause(2)
        last = attempt == attempts - 1
        if step.write_to is not None:
            code, output = capture(step.command)
            ok = code == 0 and output != ""
            if ok:
                text = output
                if step.replace is not None:
                    text = text.replace(*step.replace)
                write(step.write_to, text)
        elif step.blocked:
            ok = run(step.command) != 0
            if ok is False and last:
                print(
                    "chart_install: the command succeeded, it should have failed", file=sys.stderr
                )
        elif step.contains is not None:
            code, output = capture(step.command)
            ok = code == 0 and step.contains in output
            if not ok and last:
                print(f"chart_install: {step.contains!r} is not in the answer", file=sys.stderr)
        elif step.expect is None:
            ok = run(step.command) == 0
        else:
            code, output = capture(step.command)
            ok = code == 0 and output.strip() == step.expect
            if not ok and last:
                print(
                    f"chart_install: expected {step.expect!r}, got {output.strip()!r}",
                    file=sys.stderr,
                )
        if ok:
            break
    return ok


def run_install(
    engine: str,
    name: str,
    archive_dir: str,
    port: int,
    run: Runner,
    capture: Capture,
    write: Writer,
    pause: Callable[[float], None] = time.sleep,
) -> int:
    """Runs the plan and always deletes the cluster. Returns the exit code."""
    try:
        for step in steps(engine, name, archive_dir, port):
            if not run_step(step, run, capture, write, pause):
                print(f"chart_install: failed to {step.label}", file=sys.stderr)
                for diagnose in diagnose_commands(engine, name, archive_dir):
                    print("== diagnosis:", " ".join(diagnose), flush=True)
                    run(diagnose)
                return 1
        print("chart_install: the chart installed, upgraded twice and its tests passed")
        return 0
    finally:
        run([engine, "rm", "--force", "--volumes", name])


def main(argv: list[str]) -> int:
    if len(argv) != 2:
        print("usage: chart_install.py <compose command>", file=sys.stderr)
        return 2
    engine = engine_of(argv[1])

    def run(command: Sequence[str]) -> int:
        print("+", " ".join(command), flush=True)
        return subprocess.run(list(command), check=False).returncode  # noqa: S603

    def capture(command: Sequence[str]) -> tuple[int, str]:
        result = subprocess.run(  # noqa: S603
            list(command), check=False, capture_output=True, text=True
        )
        return result.returncode, result.stdout

    def write(path: str, text: str) -> None:
        Path(path).write_text(text, encoding="utf-8")

    with tempfile.TemporaryDirectory() as archive_dir:
        return run_install(
            engine, cluster_name(os.getpid()), archive_dir, free_port(), run, capture, write
        )


if __name__ == "__main__":
    sys.exit(main(sys.argv))
