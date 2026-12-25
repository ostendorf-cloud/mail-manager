# mail-manager

An inbox with AI that shows a mailbox day by day, with its API server and web app.

**Homepage:** <https://github.com/ostendorf-cloud/mail-manager>

The chart installs the API server and the web app, each as a Deployment with a Service, and runs the database migration as a Job before an install and before an upgrade. Both probes are on, the containers are hardened by default, and the chart can create Ingresses or Gateway API HTTPRoutes, ServiceAccounts and NetworkPolicies. It installs no database, no sign-in provider and no model: you need a PostgreSQL 18 database with its [two roles](https://docs.mail-manager.dev/operations/database-roles) and an OpenID Connect client. The documentation site has an image of its own and is not part of the chart.

Create the four Secrets first. The values name them, and the chart never holds their content:

```sh
kubectl --namespace my-namespace create secret generic mail-manager-database \
  --from-literal=url='postgres://mail_manager_app:PASSWORD@db.example.com:5432/mail_manager?sslmode=verify-full'
kubectl --namespace my-namespace create secret generic mail-manager-database-owner \
  --from-literal=url='postgres://mail_manager_owner:PASSWORD@db.example.com:5432/mail_manager?sslmode=verify-full'
kubectl --namespace my-namespace create secret generic mail-manager-oidc --from-literal=clientSecret=CLIENT_SECRET
kubectl --namespace my-namespace create secret generic mail-manager-key --from-literal=key="$(openssl rand -base64 32)"
```

Install it from the OCI registry. `<version>` is the number of a [release](https://github.com/ostendorf-cloud/mail-manager/releases) without the `v`:

```sh
helm install mail-manager oci://ghcr.io/ostendorf-cloud/charts/mail-manager --version <version> \
  --namespace my-namespace --values my-values.yaml
helm test mail-manager --namespace my-namespace
```

Notifications by web push are off until a Secret holds a VAPID key. Create it, then set `api.vapidPrivateKeySecretName` and `api.vapidSubject`:

```sh
kubectl --namespace my-namespace create secret generic mail-manager-vapid --from-literal=privateKey="$(openssl rand -base64 32)"
```

The file `ci/minimal-values.yaml` in the source of the chart shows the values an install needs. The API answers on port 8080 and serves its metrics on port 9090, which the Service does not expose. Set `networkPolicyMetricsFrom` to let a scraper reach them through the NetworkPolicy.

The value `api.extraEnv` takes the `OTEL_*` variables of OpenTelemetry, for example `OTEL_EXPORTER_OTLP_ENDPOINT` to send the metrics over OTLP. With the NetworkPolicy on, the collector also needs a rule in `networkPolicyExtraEgress`.

## Source Code

* <https://github.com/ostendorf-cloud/mail-manager>

## Requirements

Kubernetes: `>=1.30.0-0`

## Values

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| additionalAnnotations | object | `{}` | Annotations added to the metadata of every resource and of the pods. An annotation of the pod or resource wins on the same key. |
| additionalLabels | object | `{}` | Labels added to the metadata of every resource and of the pods. A label of the pod or of the chart wins on the same key. |
| api.affinity | object | `{}` | Affinity of the pod. |
| api.aiApiKeySecretKey | string | `"apiKey"` | Key in that Secret. |
| api.aiApiKeySecretName | string | `""` | Name of the existing Secret with the key of the model API (`MAIL_MANAGER_AI_API_KEY`). Empty sends no key. |
| api.aiBaseUrl | string | `""` | Address of an OpenAI compatible API (`MAIL_MANAGER_AI_BASE_URL`), for example `https://llm.example.com/v1`. Empty means that no mail goes to a model. |
| api.aiDailyMessages | int | `300` | Most mails of one person and day that the model summarizes (`MAIL_MANAGER_AI_DAILY_MESSAGES`), 0 to 100000. Replies a person asks for do not count. Used with `api.aiBaseUrl`. |
| api.aiModel | string | `""` | Name of the model (`MAIL_MANAGER_AI_MODEL`). Required with `api.aiBaseUrl`. |
| api.allowedEmails | list | `[]` | E-mail addresses that may sign in (`MAIL_MANAGER_ALLOWED_EMAILS`). Required. |
| api.allowedHosts | list | `[]` | Host names the API answers to besides the one of `publicUrl` (`MAIL_MANAGER_ALLOWED_HOSTS`). |
| api.databaseUrlSecretKey | string | `"url"` | Key in that Secret. |
| api.databaseUrlSecretName | string | `""` | Name of the existing Secret with the PostgreSQL connection string of the role `mail_manager_app` (`MAIL_MANAGER_DATABASE_URL`). Required. |
| api.databaseWait | string | `""` | How long the start waits for the database (`MAIL_MANAGER_DB_WAIT`), for example `30s`. Empty uses the default of the server. |
| api.encryptionKeySecretKey | string | `"key"` | Key in that Secret. |
| api.encryptionKeySecretName | string | `""` | Name of the existing Secret with the key that encrypts the mailbox passwords (`MAIL_MANAGER_SECRETS_ENCRYPTION_KEY`), 32 random bytes in base64. Required. Keep the key: a restore needs it. |
| api.extraEnv | list | `[]` | More environment variables of the container, in the form of a container `env` list. An entry may use `valueFrom`. |
| api.extraVolumeMounts | list | `[]` | More volume mounts of the container, in the form of a container `volumeMounts` list. |
| api.extraVolumes | list | `[]` | More volumes of the pod, in the form of a pod `volumes` list. |
| api.hardeningEnabled | bool | `true` | Hardening of the pod and the container: non-root user 65532, read-only root file system, no capabilities, no privilege escalation and the seccomp profile `RuntimeDefault`. With `false` the chart uses `podSecurityContext` and `securityContext` as they are. |
| api.httpRouteAnnotations | object | `{}` | Annotations of the HTTPRoute. |
| api.httpRouteEnabled | bool | `false` | Create a Gateway API HTTPRoute. The chart does not create the Gateway. It needs `api.ingressHost`. |
| api.httpRouteParentRefs | list | `[]` | Parent references of the HTTPRoute, for example `[{name: gateway, namespace: infra}]`. |
| api.imageDigest | string | `""` | Digest of the API image, for example `sha256:...`. It replaces the tag. |
| api.imagePullPolicy | string | `"IfNotPresent"` | Pull policy of the API image. |
| api.imageRepository | string | `"ghcr.io/ostendorf-cloud/mail-manager-api"` | Repository of the API image. |
| api.imageTag | string | `""` | Tag of the API image. Empty means the `appVersion` of the chart. |
| api.ingressAnnotations | object | `{}` | Annotations of the Ingress, for example the ones of the certificate issuer. |
| api.ingressClassName | string | `""` | Class of the Ingress. Empty uses the default class of the cluster. |
| api.ingressEnabled | bool | `false` | Create an Ingress. It needs `api.ingressHost`. |
| api.ingressHost | string | `""` | Host name of the Ingress and the HTTPRoute. |
| api.ingressPath | string | `"/"` | Path of the Ingress and the HTTPRoute. |
| api.ingressTlsSecret | string | `""` | Name of the Secret with the TLS certificate. Empty creates no TLS section. |
| api.logLevel | string | `"info"` | Log level of the server and the migration: `debug`, `info`, `warn` or `error` (`MAIL_MANAGER_LOG_LEVEL`). |
| api.mailCaConfigMapKey | string | `"ca.crt"` | Key in that ConfigMap. |
| api.mailCaConfigMapName | string | `""` | Name of an existing ConfigMap with one more certificate authority for mail servers, in PEM form (`MAIL_MANAGER_MAIL_CA_FILE`). Empty uses the system ones only. |
| api.nodeSelector | object | `{}` | Node selector of the pod. |
| api.oidcClientId | string | `""` | Client ID at the provider (`MAIL_MANAGER_OIDC_CLIENT_ID`). Required. Its redirect URI is `publicUrl` plus `/v1/auth/callback`. |
| api.oidcClientSecretKey | string | `"clientSecret"` | Key in that Secret. |
| api.oidcClientSecretName | string | `""` | Name of the existing Secret with the client secret of the provider (`MAIL_MANAGER_OIDC_CLIENT_SECRET`). Required. |
| api.oidcIssuer | string | `""` | Issuer of the OpenID Connect provider, with `https` (`MAIL_MANAGER_OIDC_ISSUER`). Required. |
| api.podAnnotations | object | `{}` | Annotations of the pod. |
| api.podLabels | object | `{}` | Labels of the pod, added to the labels of the chart. |
| api.podSecurityContext | object | `{}` | Pod security context. Used only with `hardeningEnabled: false`. |
| api.priorityClassName | string | `""` | Name of the PriorityClass of the pod. Empty sets none. |
| api.privateMailHosts | list | `[]` | Mail servers that may have an internal address (`MAIL_MANAGER_PRIVATE_MAIL_HOSTS`). With the NetworkPolicy on, each also needs an entry in `networkPolicyMailTo`. |
| api.replicaCount | int | `1` | Number of API pods. Each pod asks the model on its own and counts the sign-in limits on its own. |
| api.resources | object | `{}` | Resource requests and limits of the container. Empty by default, for example `{requests: {cpu: 50m, memory: 32Mi}, limits: {memory: 128Mi}}`. |
| api.securityContext | object | `{}` | Container security context. Used only with `hardeningEnabled: false`. |
| api.serviceAccountAnnotations | object | `{}` | Annotations of the ServiceAccount. |
| api.serviceAccountCreate | bool | `true` | Create a ServiceAccount. The pod mounts no token. |
| api.serviceAccountName | string | `""` | Name of the ServiceAccount. Empty means the name of the component. |
| api.serviceAnnotations | object | `{}` | Annotations of the Service. |
| api.servicePort | int | `8080` | Port of the Service. |
| api.serviceType | string | `"ClusterIP"` | Type of the Service. |
| api.sessionTtl | string | `""` | Lifetime of a session, for example `24h` (`MAIL_MANAGER_SESSION_TTL`). Empty uses the default of the server, 7 days. |
| api.shutdownDrainSeconds | int | `5` | Seconds the server waits between failing `/readyz` and closing the listener (`MAIL_MANAGER_SHUTDOWN_DRAIN_DELAY`), 0 to 60. The pod gets this plus 30 seconds to stop. |
| api.syncInterval | string | `""` | Time between two looks for new mail, for example `30m` (`MAIL_MANAGER_SYNC_INTERVAL`). Empty uses the default of the server. |
| api.tolerations | list | `[]` | Tolerations of the pod. |
| api.topologySpreadConstraints | list | `[]` | Topology spread constraints of the pod. |
| api.trustedProxyHeader | string | `""` | Header a trusted proxy sets to the client address, for example `CF-Connecting-IP` (`MAIL_MANAGER_TRUSTED_PROXY_HEADER`). Empty uses the address of the connection. |
| api.vapidPrivateKeySecretKey | string | `"privateKey"` | Key in that Secret. |
| api.vapidPrivateKeySecretName | string | `""` | Name of the existing Secret with the VAPID private key (`MAIL_MANAGER_VAPID_PRIVATE_KEY`), 32 random bytes in base64. It switches on notifications by web push. Empty leaves them off. |
| api.vapidSubject | string | `""` | Contact for the push services, a `mailto:` or `https://` address (`MAIL_MANAGER_VAPID_SUBJECT`). Required with `api.vapidPrivateKeySecretName`. |
| app.affinity | object | `{}` | Affinity of the pod. |
| app.behindTlsProxy | bool | `true` | A proxy in front of the web app ends TLS (`STATIC_SERVER_BEHIND_TLS_PROXY`). |
| app.enabled | bool | `true` | Install the web app. |
| app.extraEnv | list | `[]` | More environment variables of the container, in the form of a container `env` list. An entry may use `valueFrom`. |
| app.extraVolumeMounts | list | `[]` | More volume mounts of the container, in the form of a container `volumeMounts` list. |
| app.extraVolumes | list | `[]` | More volumes of the pod, in the form of a pod `volumes` list. |
| app.hardeningEnabled | bool | `true` | Hardening of the pod and the container: non-root user 65532, read-only root file system, no capabilities, no privilege escalation and the seccomp profile `RuntimeDefault`. With `false` the chart uses `podSecurityContext` and `securityContext` as they are. |
| app.httpRouteAnnotations | object | `{}` | Annotations of the HTTPRoute. |
| app.httpRouteEnabled | bool | `false` | Create a Gateway API HTTPRoute. The chart does not create the Gateway. It needs `app.ingressHost`. |
| app.httpRouteParentRefs | list | `[]` | Parent references of the HTTPRoute, for example `[{name: gateway, namespace: infra}]`. |
| app.imageDigest | string | `""` | Digest of the web app image, for example `sha256:...`. It replaces the tag. |
| app.imagePullPolicy | string | `"IfNotPresent"` | Pull policy of the web app image. |
| app.imageRepository | string | `"ghcr.io/ostendorf-cloud/mail-manager-web"` | Repository of the web app image. |
| app.imageTag | string | `""` | Tag of the web app image. Empty means the `appVersion` of the chart. |
| app.imprintUrl | string | `""` | Address of the imprint, which the web app links. Empty means no link. |
| app.ingressAnnotations | object | `{}` | Annotations of the Ingress, for example the ones of the certificate issuer. |
| app.ingressClassName | string | `""` | Class of the Ingress. Empty uses the default class of the cluster. |
| app.ingressEnabled | bool | `false` | Create an Ingress. It needs `app.ingressHost`. |
| app.ingressHost | string | `""` | Host name of the Ingress and the HTTPRoute. |
| app.ingressPath | string | `"/"` | Path of the Ingress and the HTTPRoute. |
| app.ingressTlsSecret | string | `""` | Name of the Secret with the TLS certificate. Empty creates no TLS section. |
| app.nodeSelector | object | `{}` | Node selector of the pod. |
| app.podAnnotations | object | `{}` | Annotations of the pod. |
| app.podLabels | object | `{}` | Labels of the pod, added to the labels of the chart. |
| app.podSecurityContext | object | `{}` | Pod security context. Used only with `hardeningEnabled: false`. |
| app.priorityClassName | string | `""` | Name of the PriorityClass of the pod. Empty sets none. |
| app.privacyUrl | string | `""` | Address of the privacy policy, which the web app links. Empty means no link. |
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
| appUrl | string | `""` | Address of the web app (`MAIL_MANAGER_APP_URL`), with `https`. Empty means `https://` plus `app.ingressHost`. |
| fullnameOverride | string | `""` | Replaces the whole resource name prefix. |
| imagePullSecrets | list | `[]` | Names of existing image pull Secrets, for example `[{name: registry-pull}]`. |
| migrate.databaseUrlSecretKey | string | `"url"` | Key in that Secret. |
| migrate.databaseUrlSecretName | string | `""` | Name of the existing Secret with the PostgreSQL connection string of the role `mail_manager_owner` (`MAIL_MANAGER_MIGRATE_DATABASE_URL`). Required. |
| migrate.databaseWait | string | `""` | How long the migration waits for the database (`MAIL_MANAGER_DB_WAIT`). Empty uses the default of the server. |
| migrate.deadlineSeconds | int | `240` |  |
| migrate.extraEnv | list | `[]` | More environment variables of the migration container, in the form of a container `env` list. |
| migrate.resources | object | `{}` | Resources of the migration container. |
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
| networkPolicyPushTo | list | `[{"ipBlock":{"cidr":"0.0.0.0/0","except":["10.0.0.0/8","172.16.0.0/12","192.168.0.0/16","100.64.0.0/10","127.0.0.0/8","169.254.0.0/16","224.0.0.0/4"]}},{"ipBlock":{"cidr":"2000::/3"}}]` | Peers of the egress rule to the push services of the browser vendors, port 443. The rule exists only with `api.vapidPrivateKeySecretName`. The default is every public address. |
| publicUrl | string | `""` | Address of the API as browsers reach it (`MAIL_MANAGER_PUBLIC_URL`), with `https`. Empty means `https://` plus `api.ingressHost`. |
