# inbox-agent

Inbox Agent shows a mailbox day by day with AI summaries. This chart installs its API server, web app, landing page and documentation site.

**Homepage:** <https://github.com/ostendorf-cloud/inbox-agent>

The chart installs the API server and the web app, on request also the landing page and the documentation site, each as a Deployment with a Service, and runs the database migration as a Job before an install and before an upgrade. Both probes are on, the containers are hardened by default, and the chart can create Ingresses or Gateway API HTTPRoutes, ServiceAccounts and NetworkPolicies. It installs no database, no sign-in provider and no model: you need a PostgreSQL 18 database with its [two roles](https://docs.inbox-agent.de/operations/database-roles) and an OpenID Connect client.

Create the four Secrets first. The values name them, and the chart never holds their content:

```sh
kubectl --namespace my-namespace create secret generic inbox-agent-database \
  --from-literal=url='postgres://inbox_agent_app:PASSWORD@db.example.com:5432/inbox_agent?sslmode=verify-full'
kubectl --namespace my-namespace create secret generic inbox-agent-database-owner \
  --from-literal=url='postgres://inbox_agent_owner:PASSWORD@db.example.com:5432/inbox_agent?sslmode=verify-full'
kubectl --namespace my-namespace create secret generic inbox-agent-oidc --from-literal=clientSecret=CLIENT_SECRET
kubectl --namespace my-namespace create secret generic inbox-agent-key --from-literal=key="$(openssl rand -base64 32)"
```

Install it from the OCI registry. `<version>` is the number of a [release](https://github.com/ostendorf-cloud/inbox-agent/releases) without the `v`:

```sh
helm install inbox-agent oci://ghcr.io/ostendorf-cloud/charts/inbox-agent --version <version> \
  --namespace my-namespace --values my-values.yaml
helm test inbox-agent --namespace my-namespace
```

Notifications by web push are off until a Secret holds a VAPID key. Create it, then set `api.vapidPrivateKeySecretName` and `api.vapidSubject`:

```sh
kubectl --namespace my-namespace create secret generic inbox-agent-vapid --from-literal=privateKey="$(openssl rand -base64 32)"
```

Set `landing.enabled` and `docs.enabled` to install the landing page and the documentation site. Each needs `publicUrl` or `ingressHost`. The landing page has an imprint and a privacy page, filled by `operator`, the `privacy…` values and `modelProvider`. Their legal text describes the installation of the project. Whoever runs their own sets `imprintUrl` and `privacyUrl` to their own pages and leaves `operator` empty.

With `modelProvider.name` set, `modelProvider.country: ["DE", "FI"]` shows “Deutschland oder Finnland” in German and “Germany or Finland” in English. The chart translates assigned ISO 3166-1 alpha-2 codes in the order you give them. Use a nonempty list of uppercase codes. The names use ASCII spelling, so `AT` gives “Oesterreich” in German. The chart passes the English phrase to `INBOX_AGENT_AI_COUNTRY` for Settings.

The default `modelProvider.country: ""` hides the country. A string such as `modelProvider.country: "Germany or Finland"` or even `modelProvider.country: "DE"` appears unchanged in both languages. Each phrase can have up to 200 ASCII characters, including spaces and punctuation. The allowed characters are letters, digits, spaces and `-_.,:@/+()!?#~*`.

An HTTPRoute needs `httpRouteParentRefs` of its component.

The file `ci/minimal-values.yaml` in the source of the chart shows the values an install needs. The API answers on port 8080 and serves its metrics on port 9090, which the Service does not expose. Set `networkPolicyMetricsFrom` to let a scraper reach them through the NetworkPolicy.

The value `api.extraEnv` takes the `OTEL_*` variables of OpenTelemetry, for example `OTEL_EXPORTER_OTLP_ENDPOINT` to send the metrics over OTLP. With the NetworkPolicy on, the collector also needs a rule in `networkPolicyExtraEgress`.

## Source Code

* <https://github.com/ostendorf-cloud/inbox-agent>

## Requirements

Kubernetes: `>=1.30.0-0`

## Values

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| additionalAnnotations | object | `{}` | Annotations added to the metadata of every resource and of the pods. An annotation of the pod or resource wins on the same key. |
| additionalLabels | object | `{}` | Labels added to the metadata of every resource and of the pods. A label of the pod or of the chart wins on the same key. |
| api.affinity | object | `{}` | Affinity of the pod. |
| api.aiAllowOwn | bool | `true` | Allow people to connect their own public HTTPS provider. Processing starts off. |
| api.aiAllowedEmails | list | `[]` | Accounts allowed to use the shared model. Empty allows every signed-in person. |
| api.aiApiKeySecretKey | string | `"apiKey"` | Key in that Secret. |
| api.aiApiKeySecretName | string | `""` | Name of the existing Secret with the key of the model API (`INBOX_AGENT_AI_API_KEY`). Empty sends no key. |
| api.aiBaseUrl | string | `""` | Address of an OpenAI compatible API (`INBOX_AGENT_AI_BASE_URL`), for example `https://llm.example.com/v1`. Empty disables the shared model. |
| api.aiDailyMessages | int | `300` | Most mails of one person and day that the model summarizes (`INBOX_AGENT_AI_DAILY_MESSAGES`), 0 to 100000. Replies a person asks for do not count. |
| api.aiDailyTokens | string | `""` | Shared tokens per person and UTC day. Empty means unlimited, "0" prevents spending. |
| api.aiModel | string | `""` | Name of the model (`INBOX_AGENT_AI_MODEL`). Required with `api.aiBaseUrl`. |
| api.aiReasoningEffort | string | `""` | Reasoning effort for summaries (INBOX_AGENT_AI_REASONING_EFFORT). Empty omits the field. Set low or none only on supported models. |
| api.aiReplyTimeout | string | `""` | How long a proposed reply waits for the model (`INBOX_AGENT_AI_REPLY_TIMEOUT`), `1s` to `90s`. Summaries are not affected. Empty uses the default of the server. |
| api.allowedEmails | list | `[]` | E-mail addresses that may sign in (`INBOX_AGENT_ALLOWED_EMAILS`). Required. |
| api.allowedHosts | list | `[]` | Host names the API answers to besides the one of `appUrl` (`INBOX_AGENT_ALLOWED_HOSTS`). |
| api.databaseUrlSecretKey | string | `"url"` | Key in that Secret. |
| api.databaseUrlSecretName | string | `""` | Name of the existing Secret with the PostgreSQL connection string of the role `inbox_agent_app` (`INBOX_AGENT_DATABASE_URL`). Required. |
| api.databaseWait | string | `""` | How long the start waits for the database (`INBOX_AGENT_DB_WAIT`), for example `30s`. Empty uses the default of the server. |
| api.encryptionKeySecretKey | string | `"key"` | Key in that Secret. |
| api.encryptionKeySecretName | string | `""` | Name of the existing Secret with the key that encrypts the mailbox passwords, the keys of personal models and the secrets of authenticator apps (`INBOX_AGENT_SECRETS_ENCRYPTION_KEY`), 32 random bytes in base64. Required. Keep the key: a restore needs it. |
| api.extraEnv | list | `[]` | More environment variables of the container, in the form of a container `env` list. An entry may use `valueFrom`. |
| api.extraVolumeMounts | list | `[]` | More volume mounts of the container, in the form of a container `volumeMounts` list. |
| api.extraVolumes | list | `[]` | More volumes of the pod, in the form of a pod `volumes` list. |
| api.hardeningEnabled | bool | `true` | Hardening of the pod and the container: non-root user 65532, read-only root file system, no capabilities, no privilege escalation and the seccomp profile `RuntimeDefault`. With `false` the chart uses `podSecurityContext` and `securityContext` as they are. |
| api.imageDigest | string | `""` | Digest of the API image, for example `sha256:...`. It replaces the tag. |
| api.imagePullPolicy | string | `"IfNotPresent"` | Pull policy of the API image. |
| api.imageRepository | string | `"ghcr.io/ostendorf-cloud/inbox-agent-api"` | Repository of the API image. |
| api.imageTag | string | `""` | Tag of the API image. Empty means the `appVersion` of the chart. |
| api.logLevel | string | `"info"` | Log level of the server and the migration: `debug`, `info`, `warn` or `error` (`INBOX_AGENT_LOG_LEVEL`). |
| api.mailCaConfigMapKey | string | `"ca.crt"` | Key in that ConfigMap. |
| api.mailCaConfigMapName | string | `""` | Name of an existing ConfigMap with one more certificate authority for mail servers, in PEM form (`INBOX_AGENT_MAIL_CA_FILE`). Empty uses the system ones only. |
| api.nodeSelector | object | `{}` | Node selector of the pod. |
| api.oidcClientId | string | `""` | Client ID at the provider (`INBOX_AGENT_OIDC_CLIENT_ID`). Required. Its redirect URI is `appUrl` plus `/auth/v1/oidc/openid/callback`. |
| api.oidcClientSecretKey | string | `"clientSecret"` | Key in that Secret. |
| api.oidcClientSecretName | string | `""` | Name of the existing Secret with the client secret of the provider (`INBOX_AGENT_OIDC_CLIENT_SECRET`). Required. |
| api.oidcIcon | string | `""` | Set `keycloak` to show its logo (`INBOX_AGENT_OIDC_ICON`). Google and Microsoft are recognized by issuer. |
| api.oidcIssuer | string | `""` | Issuer of the OpenID Connect provider, with `https` (`INBOX_AGENT_OIDC_ISSUER`). Required. |
| api.oidcName | string | `""` | Name of the provider on the sign-in page, for example `Example ID` (`INBOX_AGENT_OIDC_NAME`). Empty shows the issuer host. |
| api.podAnnotations | object | `{}` | Annotations of the pod. |
| api.podLabels | object | `{}` | Labels of the pod, added to the labels of the chart. |
| api.podSecurityContext | object | `{}` | Pod security context. Used only with `hardeningEnabled: false`. |
| api.priorityClassName | string | `""` | Name of the PriorityClass of the pod. Empty sets none. |
| api.privateMailHosts | list | `[]` | Mail servers that may have an internal address (`INBOX_AGENT_PRIVATE_MAIL_HOSTS`). With the NetworkPolicy on, each also needs an entry in `networkPolicyMailTo`. |
| api.replicaCount | int | `1` | Number of API pods. Each pod asks the model on its own and counts the sign-in limits on its own. |
| api.resources | object | `{}` | Resource requests and limits of the container. Empty by default, for example `{requests: {cpu: 50m, memory: 32Mi}, limits: {memory: 128Mi}}`. |
| api.securityContext | object | `{}` | Container security context. Used only with `hardeningEnabled: false`. |
| api.serviceAccountAnnotations | object | `{}` | Annotations of the ServiceAccount. |
| api.serviceAccountCreate | bool | `true` | Create a ServiceAccount. The pod mounts no token. |
| api.serviceAccountName | string | `""` | Name of the ServiceAccount. Empty means the name of the component. |
| api.serviceAnnotations | object | `{}` | Annotations of the Service. |
| api.servicePort | int | `8080` | Port of the Service. |
| api.serviceType | string | `"ClusterIP"` | Type of the Service. |
| api.sessionTtl | string | `""` | Lifetime of a session, for example `24h` (`INBOX_AGENT_SESSION_TTL`). Empty uses the default of the server, 7 days. |
| api.shutdownDrainSeconds | int | `5` | Seconds the server waits between failing `/readyz` and closing the listener (`INBOX_AGENT_SHUTDOWN_DRAIN_DELAY`), 0 to 60. The pod gets this plus 30 seconds to stop. |
| api.smtpFrom | string | `""` | Sender, for example Inbox Agent <accounts@example.org>. Required with smtpHost. |
| api.smtpHost | string | `""` | SMTP host for account deletion only. Empty turns off mail. |
| api.smtpPasswordSecretKey | string | `"password"` | Key in the password Secret. |
| api.smtpPasswordSecretName | string | `""` | Name of the existing Secret with the SMTP password. |
| api.smtpPort | int | `587` | Port of the SMTP server. |
| api.smtpTls | string | `"starttls"` | Require STARTTLS (starttls) or use TLS from the start (implicit). |
| api.smtpUser | string | `""` | Optional SMTP user. Set smtpPasswordSecretName with it. |
| api.syncInterval | string | `""` | Time between two looks for new mail, for example `30m` (`INBOX_AGENT_SYNC_INTERVAL`). Empty uses the default of the server. |
| api.tolerations | list | `[]` | Tolerations of the pod. |
| api.topologySpreadConstraints | list | `[]` | Topology spread constraints of the pod. |
| api.trustedProxyHeader | string | `""` | Header a trusted proxy sets to the client address, for example `CF-Connecting-IP` (`INBOX_AGENT_TRUSTED_PROXY_HEADER`). Empty uses the address of the connection. |
| api.vapidPrivateKeySecretKey | string | `"privateKey"` | Key in that Secret. |
| api.vapidPrivateKeySecretName | string | `""` | Name of the existing Secret with the VAPID private key (`INBOX_AGENT_VAPID_PRIVATE_KEY`), 32 random bytes in base64. It switches on notifications by web push. Empty leaves them off. |
| api.vapidSubject | string | `""` | Contact for the push services, a `mailto:` or `https://` address (`INBOX_AGENT_VAPID_SUBJECT`). Required with `api.vapidPrivateKeySecretName`. |
| app.affinity | object | `{}` | Affinity of the pod. |
| app.behindTlsProxy | bool | `true` | A proxy in front of the web app ends TLS (`STATIC_SERVER_BEHIND_TLS_PROXY`). |
| app.enabled | bool | `true` | Install the web app. |
| app.extraEnv | list | `[]` | More environment variables of the container, in the form of a container `env` list. An entry may use `valueFrom`. |
| app.extraVolumeMounts | list | `[]` | More volume mounts of the container, in the form of a container `volumeMounts` list. |
| app.extraVolumes | list | `[]` | More volumes of the pod, in the form of a pod `volumes` list. |
| app.hardeningEnabled | bool | `true` | Hardening of the pod and the container: non-root user 65532, read-only root file system, no capabilities, no privilege escalation and the seccomp profile `RuntimeDefault`. With `false` the chart uses `podSecurityContext` and `securityContext` as they are. |
| app.httpRouteAnnotations | object | `{}` | Annotations of the HTTPRoute. |
| app.httpRouteEnabled | bool | `false` | Create a Gateway API HTTPRoute. The chart does not create the Gateway. It sends `/v1` and `/auth` to the API and needs `app.ingressHost`. |
| app.httpRouteParentRefs | list | `[]` | Parent references of the HTTPRoute, for example `[{name: gateway, namespace: infra}]`. |
| app.imageDigest | string | `""` | Digest of the web app image, for example `sha256:...`. It replaces the tag. |
| app.imagePullPolicy | string | `"IfNotPresent"` | Pull policy of the web app image. |
| app.imageRepository | string | `"ghcr.io/ostendorf-cloud/inbox-agent-web"` | Repository of the web app image. |
| app.imageTag | string | `""` | Tag of the web app image. Empty means the `appVersion` of the chart. |
| app.ingressAnnotations | object | `{}` | Annotations of the Ingress, for example the ones of the certificate issuer. A profile picture has up to 5 MiB: ingress-nginx needs `nginx.ingress.kubernetes.io/proxy-body-size: 6m`. |
| app.ingressClassName | string | `""` | Class of the Ingress. Empty uses the default class of the cluster. |
| app.ingressEnabled | bool | `false` | Create an Ingress. It sends `/v1` and `/auth` to the API and needs `app.ingressHost`. |
| app.ingressHost | string | `""` | Host name of the Ingress and the HTTPRoute. |
| app.ingressPath | string | `"/"` | Path of the Ingress and the HTTPRoute. |
| app.ingressTlsSecret | string | `""` | Name of the Secret with the TLS certificate. Empty creates no TLS section. |
| app.nodeSelector | object | `{}` | Node selector of the pod. |
| app.podAnnotations | object | `{}` | Annotations of the pod. |
| app.podLabels | object | `{}` | Labels of the pod, added to the labels of the chart. |
| app.podSecurityContext | object | `{}` | Pod security context. Used only with `hardeningEnabled: false`. |
| app.priorityClassName | string | `""` | Name of the PriorityClass of the pod. Empty sets none. |
| app.replicaCount | int | `1` | Number of web app pods. |
| app.resources | object | `{}` | Resource requests and limits of the container. Empty by default, for example `{requests: {cpu: 50m, memory: 32Mi}, limits: {memory: 128Mi}}`. |
| app.securityContext | object | `{}` | Container security context. Used only with `hardeningEnabled: false`. |
| app.serviceAccountAnnotations | object | `{}` | Annotations of the ServiceAccount. |
| app.serviceAccountCreate | bool | `true` | Create a ServiceAccount. The pod mounts no token. |
| app.serviceAccountName | string | `""` | Name of the ServiceAccount. Empty means the name of the component. |
| app.serviceAnnotations | object | `{}` | Annotations of the Service. |
| app.servicePort | int | `8080` | Port of the Service. |
| app.serviceType | string | `"ClusterIP"` | Type of the Service. |
| app.tolerations | list | `[]` | Tolerations of the pod. |
| app.topologySpreadConstraints | list | `[]` | Topology spread constraints of the pod. |
| appUrl | string | `""` | Address of the web app (`INBOX_AGENT_APP_URL`), with `https`. Empty means `https://` plus `app.ingressHost`. The API answers below `/v1` and `/auth` of the same address. |
| docs.affinity | object | `{}` | Affinity of the pod. |
| docs.behindTlsProxy | bool | `true` | A proxy in front of the documentation site ends TLS (`STATIC_SERVER_BEHIND_TLS_PROXY`). |
| docs.enabled | bool | `false` | Install the documentation site. |
| docs.extraEnv | list | `[]` | More environment variables of the container, in the form of a container `env` list. An entry may use `valueFrom`. |
| docs.extraVolumeMounts | list | `[]` | More volume mounts of the container, in the form of a container `volumeMounts` list. |
| docs.extraVolumes | list | `[]` | More volumes of the pod, in the form of a pod `volumes` list. |
| docs.hardeningEnabled | bool | `true` | Hardening of the pod and the container: non-root user 65532, read-only root file system, no capabilities, no privilege escalation and the seccomp profile `RuntimeDefault`. With `false` the chart uses `podSecurityContext` and `securityContext` as they are. |
| docs.httpRouteAnnotations | object | `{}` | Annotations of the HTTPRoute. |
| docs.httpRouteEnabled | bool | `false` | Create a Gateway API HTTPRoute. The chart does not create the Gateway. It needs `docs.ingressHost`. |
| docs.httpRouteParentRefs | list | `[]` | Parent references of the HTTPRoute, for example `[{name: gateway, namespace: infra}]`. |
| docs.imageDigest | string | `""` | Digest of the documentation site image, for example `sha256:...`. It replaces the tag. |
| docs.imagePullPolicy | string | `"IfNotPresent"` | Pull policy of the documentation site image. |
| docs.imageRepository | string | `"ghcr.io/ostendorf-cloud/inbox-agent-docs"` | Repository of the documentation site image. |
| docs.imageTag | string | `""` | Tag of the documentation site image. Empty means the `appVersion` of the chart. |
| docs.ingressAnnotations | object | `{}` | Annotations of the Ingress, for example the ones of the certificate issuer. |
| docs.ingressClassName | string | `""` | Class of the Ingress. Empty uses the default class of the cluster. |
| docs.ingressEnabled | bool | `false` | Create an Ingress. It needs `docs.ingressHost`. |
| docs.ingressHost | string | `""` | Host name of the Ingress and the HTTPRoute. |
| docs.ingressPath | string | `"/"` | Path of the Ingress and the HTTPRoute. |
| docs.ingressTlsSecret | string | `""` | Name of the Secret with the TLS certificate. Empty creates no TLS section. |
| docs.nodeSelector | object | `{}` | Node selector of the pod. |
| docs.podAnnotations | object | `{}` | Annotations of the pod. |
| docs.podLabels | object | `{}` | Labels of the pod, added to the labels of the chart. |
| docs.podSecurityContext | object | `{}` | Pod security context. Used only with `hardeningEnabled: false`. |
| docs.priorityClassName | string | `""` | Name of the PriorityClass of the pod. Empty sets none. |
| docs.publicUrl | string | `""` | Address of the documentation site as browsers reach it (`STATIC_SERVER_PUBLIC_URL`). Empty means `https://` plus `docs.ingressHost`. One of both is required with `docs.enabled`. |
| docs.replicaCount | int | `1` | Number of documentation site pods. |
| docs.resources | object | `{}` | Resource requests and limits of the container. Empty by default, for example `{requests: {cpu: 50m, memory: 32Mi}, limits: {memory: 128Mi}}`. |
| docs.securityContext | object | `{}` | Container security context. Used only with `hardeningEnabled: false`. |
| docs.serviceAccountAnnotations | object | `{}` | Annotations of the ServiceAccount. |
| docs.serviceAccountCreate | bool | `true` | Create a ServiceAccount. The pod mounts no token. |
| docs.serviceAccountName | string | `""` | Name of the ServiceAccount. Empty means the name of the component. |
| docs.serviceAnnotations | object | `{}` | Annotations of the Service. |
| docs.servicePort | int | `8080` | Port of the Service. |
| docs.serviceType | string | `"ClusterIP"` | Type of the Service. |
| docs.tolerations | list | `[]` | Tolerations of the pod. |
| docs.topologySpreadConstraints | list | `[]` | Topology spread constraints of the pod. |
| fullnameOverride | string | `""` | Replaces the whole resource name prefix. |
| imagePullSecrets | list | `[]` | Names of existing image pull Secrets, for example `[{name: registry-pull}]`. |
| imprintUrl | string | `""` | Address of the imprint. Empty means the page of the landing page, when `landing.enabled` and the five required `operator` values are set, else no link. |
| landing.affinity | object | `{}` | Affinity of the pod. |
| landing.behindTlsProxy | bool | `true` | A proxy in front of the landing page ends TLS (`STATIC_SERVER_BEHIND_TLS_PROXY`). |
| landing.docsUrl | string | `""` | Address of the documentation that the landing page links. Empty means the one of `docs`, when `docs.enabled`, else the default of the image. |
| landing.enabled | bool | `false` | Install the landing page. |
| landing.extraEnv | list | `[]` | More environment variables of the container, in the form of a container `env` list. An entry may use `valueFrom`. |
| landing.extraVolumeMounts | list | `[]` | More volume mounts of the container, in the form of a container `volumeMounts` list. |
| landing.extraVolumes | list | `[]` | More volumes of the pod, in the form of a pod `volumes` list. |
| landing.hardeningEnabled | bool | `true` | Hardening of the pod and the container: non-root user 65532, read-only root file system, no capabilities, no privilege escalation and the seccomp profile `RuntimeDefault`. With `false` the chart uses `podSecurityContext` and `securityContext` as they are. |
| landing.httpRouteAnnotations | object | `{}` | Annotations of the HTTPRoute. |
| landing.httpRouteEnabled | bool | `false` | Create a Gateway API HTTPRoute. The chart does not create the Gateway. It needs `landing.ingressHost`. |
| landing.httpRouteParentRefs | list | `[]` | Parent references of the HTTPRoute, for example `[{name: gateway, namespace: infra}]`. |
| landing.imageDigest | string | `""` | Digest of the landing page image, for example `sha256:...`. It replaces the tag. |
| landing.imagePullPolicy | string | `"IfNotPresent"` | Pull policy of the landing page image. |
| landing.imageRepository | string | `"ghcr.io/ostendorf-cloud/inbox-agent-landing"` | Repository of the landing page image. |
| landing.imageTag | string | `""` | Tag of the landing page image. Empty means the `appVersion` of the chart. |
| landing.ingressAnnotations | object | `{}` | Annotations of the Ingress, for example the ones of the certificate issuer. |
| landing.ingressClassName | string | `""` | Class of the Ingress. Empty uses the default class of the cluster. |
| landing.ingressEnabled | bool | `false` | Create an Ingress. It needs `landing.ingressHost`. |
| landing.ingressHost | string | `""` | Host name of the Ingress and the HTTPRoute. |
| landing.ingressPath | string | `"/"` | Path of the Ingress and the HTTPRoute. |
| landing.ingressTlsSecret | string | `""` | Name of the Secret with the TLS certificate. Empty creates no TLS section. |
| landing.nodeSelector | object | `{}` | Node selector of the pod. |
| landing.podAnnotations | object | `{}` | Annotations of the pod. |
| landing.podLabels | object | `{}` | Labels of the pod, added to the labels of the chart. |
| landing.podSecurityContext | object | `{}` | Pod security context. Used only with `hardeningEnabled: false`. |
| landing.priorityClassName | string | `""` | Name of the PriorityClass of the pod. Empty sets none. |
| landing.publicUrl | string | `""` | Address of the landing page as browsers reach it (`STATIC_SERVER_PUBLIC_URL`). Empty means `https://` plus `landing.ingressHost`. One of both is required with `landing.enabled`. |
| landing.replicaCount | int | `1` | Number of landing page pods. |
| landing.repositoryUrl | string | `""` | Address of the source repository that the landing page links. Empty means the default of the image. |
| landing.resources | object | `{}` | Resource requests and limits of the container. Empty by default, for example `{requests: {cpu: 50m, memory: 32Mi}, limits: {memory: 128Mi}}`. |
| landing.securityContext | object | `{}` | Container security context. Used only with `hardeningEnabled: false`. |
| landing.serviceAccountAnnotations | object | `{}` | Annotations of the ServiceAccount. |
| landing.serviceAccountCreate | bool | `true` | Create a ServiceAccount. The pod mounts no token. |
| landing.serviceAccountName | string | `""` | Name of the ServiceAccount. Empty means the name of the component. |
| landing.serviceAnnotations | object | `{}` | Annotations of the Service. |
| landing.servicePort | int | `8080` | Port of the Service. |
| landing.serviceType | string | `"ClusterIP"` | Type of the Service. |
| landing.tolerations | list | `[]` | Tolerations of the pod. |
| landing.topologySpreadConstraints | list | `[]` | Topology spread constraints of the pod. |
| migrate.databaseUrlSecretKey | string | `"url"` | Key in that Secret. |
| migrate.databaseUrlSecretName | string | `""` | Name of the existing Secret with the PostgreSQL connection string of the role `inbox_agent_owner` (`INBOX_AGENT_MIGRATE_DATABASE_URL`). Required. |
| migrate.databaseWait | string | `""` | How long the migration waits for the database (`INBOX_AGENT_DB_WAIT`). Empty uses the default of the server. |
| migrate.deadlineSeconds | int | `240` | Seconds the Job may run. Keep it below the time that `helm install` and `helm upgrade` wait for the Job, 5 minutes by default. |
| migrate.extraEnv | list | `[]` | More environment variables of the migration container, in the form of a container `env` list. |
| migrate.resources | object | `{}` | Resources of the migration container. |
| modelProvider.country | string | `""` | With a provider name, show literal text in both languages or translate an ordered list of ISO 3166-1 alpha-2 codes such as `["DE", "FI"]`. Each phrase can have up to 200 ASCII characters. Empty hides the country. |
| modelProvider.name | string | `""` | Name of the provider, for example the company that runs the model of `api.aiBaseUrl`. Empty means that the privacy page names none. ASCII only, as in `operator`. |
| nameOverride | string | `""` | Replaces the chart name in resource names. |
| networkPolicyAiTo | list | `[]` | Peers of the model on the port of `api.aiBaseUrl`. Used only with that address. Empty allows every destination. |
| networkPolicyDatabasePort | int | `5432` | Port of the PostgreSQL pods. |
| networkPolicyDatabaseTo | list | `[{"namespaceSelector":{}}]` | Peers of PostgreSQL for the API and the migration, in the form of `NetworkPolicy` `to` entries. The default is every pod of the cluster. A database outside the cluster needs an `ipBlock`. Empty allows every destination. |
| networkPolicyEnabled | bool | `false` | Create the NetworkPolicies. They limit what reaches the pods and what the pods reach. A NetworkPolicy knows addresses, not host names, and it sees the port of the pod: a Service whose port differs from its pod port needs `networkPolicyExtraEgress`. |
| networkPolicyExtraEgress | list | `[]` | More egress rules of the API, as complete `NetworkPolicy` `egress` entries, for example for an OTLP collector. |
| networkPolicyIngressFrom | list | `[]` | Peers that may reach the HTTP ports, in the form of `NetworkPolicy` `from` entries. Empty allows every source. |
| networkPolicyMailTo | list | `[{"ipBlock":{"cidr":"0.0.0.0/0","except":["10.0.0.0/8","172.16.0.0/12","192.168.0.0/16","100.64.0.0/10","127.0.0.0/8","169.254.0.0/16","224.0.0.0/4"]}},{"ipBlock":{"cidr":"2000::/3"}}]` | Peers of the mail servers on the ports 993 and 143. The default is every public address. A mail server in `api.privateMailHosts` also needs an entry here. Empty allows every destination. |
| networkPolicyMetricsFrom | list | `[]` | Peers that may reach the metrics port of the API, in the form of `NetworkPolicy` `from` entries. Empty creates no rule for the port, so no source may reach it. |
| networkPolicyOidcTo | list | `[]` | Peers of the sign-in provider on the port of `api.oidcIssuer`. Empty allows every destination. |
| networkPolicyOwnAiPort | int | `443` | TCP port for those peers. |
| networkPolicyOwnAiTo | list | `[]` | Additional peers for personal HTTPS providers when `api.aiAllowOwn` is true. Empty adds no egress rule. |
| networkPolicyPushTo | list | `[{"ipBlock":{"cidr":"0.0.0.0/0","except":["10.0.0.0/8","172.16.0.0/12","192.168.0.0/16","100.64.0.0/10","127.0.0.0/8","169.254.0.0/16","224.0.0.0/4"]}},{"ipBlock":{"cidr":"2000::/3"}}]` | Peers of the egress rule to the push services of the browser vendors, port 443. The rule exists only with `api.vapidPrivateKeySecretName`. The default is every public address. |
| networkPolicySmtpTo | list | `[]` | Peers of the SMTP server. The rule exists only with api.smtpHost. Empty allows every destination on api.smtpPort. |
| operator.city | string | `""` | City. At most 200 characters of ASCII: write `ae`, `oe`, `ue` and `ss`. The legal text describes the installation of the project. Whoever runs their own sets `imprintUrl` and `privacyUrl` to their own pages and leaves `operator` empty. |
| operator.contentResponsible | string | `""` | Who is responsible for the content. At most 200 characters of ASCII: write `ae`, `oe`, `ue` and `ss`. The legal text describes the installation of the project. Whoever runs their own sets `imprintUrl` and `privacyUrl` to their own pages and leaves `operator` empty. |
| operator.country | string | `""` | Country, shown in the English text only. At most 200 characters of ASCII: write `ae`, `oe`, `ue` and `ss`. The legal text describes the installation of the project. Whoever runs their own sets `imprintUrl` and `privacyUrl` to their own pages and leaves `operator` empty. |
| operator.dataProtection | string | `""` | Contact for data protection. At most 200 characters of ASCII: write `ae`, `oe`, `ue` and `ss`. The legal text describes the installation of the project. Whoever runs their own sets `imprintUrl` and `privacyUrl` to their own pages and leaves `operator` empty. |
| operator.email | string | `""` | Email address. At most 200 characters of ASCII: write `ae`, `oe`, `ue` and `ss`. The legal text describes the installation of the project. Whoever runs their own sets `imprintUrl` and `privacyUrl` to their own pages and leaves `operator` empty. |
| operator.name | string | `""` | Name of the operator. At most 200 characters of ASCII: write `ae`, `oe`, `ue` and `ss`. The legal text describes the installation of the project. Whoever runs their own sets `imprintUrl` and `privacyUrl` to their own pages and leaves `operator` empty. |
| operator.phone | string | `""` | Phone number. At most 200 characters of ASCII: write `ae`, `oe`, `ue` and `ss`. The legal text describes the installation of the project. Whoever runs their own sets `imprintUrl` and `privacyUrl` to their own pages and leaves `operator` empty. |
| operator.postalCode | string | `""` | Postal code. At most 200 characters of ASCII: write `ae`, `oe`, `ue` and `ss`. The legal text describes the installation of the project. Whoever runs their own sets `imprintUrl` and `privacyUrl` to their own pages and leaves `operator` empty. |
| operator.register | string | `""` | Register entry. At most 200 characters of ASCII: write `ae`, `oe`, `ue` and `ss`. The legal text describes the installation of the project. Whoever runs their own sets `imprintUrl` and `privacyUrl` to their own pages and leaves `operator` empty. |
| operator.representative | string | `""` | Who represents the operator. At most 200 characters of ASCII: write `ae`, `oe`, `ue` and `ss`. The legal text describes the installation of the project. Whoever runs their own sets `imprintUrl` and `privacyUrl` to their own pages and leaves `operator` empty. |
| operator.street | string | `""` | Street and house number. At most 200 characters of ASCII: write `ae`, `oe`, `ue` and `ss`. The legal text describes the installation of the project. Whoever runs their own sets `imprintUrl` and `privacyUrl` to their own pages and leaves `operator` empty. |
| operator.vatId | string | `""` | VAT ID. At most 200 characters of ASCII: write `ae`, `oe`, `ue` and `ss`. The legal text describes the installation of the project. Whoever runs their own sets `imprintUrl` and `privacyUrl` to their own pages and leaves `operator` empty. |
| privacyCloudflare | bool | `false` | The privacy page describes that requests pass through the proxy of Cloudflare. The legal text describes the installation of the project. Whoever runs their own sets `imprintUrl` and `privacyUrl` to their own pages and leaves `operator` empty. |
| privacyHetznerDatabaseBackupDays | int | `0` | Longest time in days that a deleted record stays in the database backups at Hetzner Online GmbH in Germany, that is the retention plus the time between two backups. The privacy page then names these copies. `0` shows no such text. The legal text describes the installation of the project. Whoever runs their own sets `imprintUrl` and `privacyUrl` to their own pages and leaves `operator` empty. |
| privacyHetznerHosting | bool | `false` | The privacy page says that you host on a rented server in the European Union. It wins over `privacySelfHosting`. The legal text describes the installation of the project. Whoever runs their own sets `imprintUrl` and `privacyUrl` to their own pages and leaves `operator` empty. |
| privacyHetznerMail | bool | `false` | The privacy page says that your mail server runs on a server rented from Hetzner Online GmbH. The legal text describes the installation of the project. Whoever runs their own sets `imprintUrl` and `privacyUrl` to their own pages and leaves `operator` empty. |
| privacySelfHosting | bool | `false` | The privacy page of the landing page says that you host on own hardware in Germany. The legal text describes the installation of the project. Whoever runs their own sets `imprintUrl` and `privacyUrl` to their own pages and leaves `operator` empty. |
| privacyUrl | string | `""` | Address of the privacy policy. Empty means the page of the landing page, under the same condition as `imprintUrl`. |
