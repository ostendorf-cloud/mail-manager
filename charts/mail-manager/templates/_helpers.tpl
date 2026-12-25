{{/* SPDX-License-Identifier: Elastic-2.0 */}}

{{- define "mail-manager.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "mail-manager.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default .Chart.Name .Values.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{- define "mail-manager.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/* The name of the resources of a component, at most 63 characters. Argument: dict "root" . "component" "api" */}}
{{- define "mail-manager.componentName" -}}
{{- printf "%s-%s" (include "mail-manager.fullname" .root | trunc (sub 62 (len .component) | int) | trimSuffix "-") .component }}
{{- end }}

{{/* Selector labels. Argument: dict "root" . "component" "api" */}}
{{- define "mail-manager.selectorLabels" -}}
app.kubernetes.io/name: {{ include "mail-manager.name" .root }}
app.kubernetes.io/instance: {{ .root.Release.Name | quote }}
app.kubernetes.io/component: {{ .component }}
{{- end }}

{{/* The labels the chart sets itself. Argument: dict "root" . "component" "api" */}}
{{- define "mail-manager.chartLabels" -}}
helm.sh/chart: {{ include "mail-manager.chart" .root }}
{{ include "mail-manager.selectorLabels" . }}
app.kubernetes.io/version: {{ .root.Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .root.Release.Service }}
{{- end }}

{{/* Merges maps, a later one wins. Argument: a list of maps. Sprig's `merge` would replace an empty value. */}}
{{- define "mail-manager.mergeMaps" -}}
{{- $merged := dict }}
{{- range . }}{{ range $key, $value := . }}{{ $_ := set $merged $key $value }}{{ end }}{{ end }}
{{- with $merged }}{{ toYaml . }}{{ end }}
{{- end }}

{{/*
All labels: `additionalLabels`, then the ones of the pod, then the ones of the chart, which win.
Argument: dict "root" . "component" "api", for a pod also "extra" with the pod labels.
*/}}
{{- define "mail-manager.labels" -}}
{{- include "mail-manager.mergeMaps" (list .root.Values.additionalLabels .extra (include "mail-manager.chartLabels" . | fromYaml)) }}
{{- end }}

{{/*
All annotations: `additionalAnnotations`, then the ones of the pod or resource, which win. Empty without any.
Argument: dict "root" ., with "extra" for the annotations of the pod or resource.
*/}}
{{- define "mail-manager.annotations" -}}
{{- include "mail-manager.mergeMaps" (list .root.Values.additionalAnnotations .extra) }}
{{- end }}

{{/* The image reference. Argument: dict "root" . "values" the values of the component */}}
{{- define "mail-manager.image" -}}
{{- if .values.imageDigest -}}
{{ .values.imageRepository }}@{{ .values.imageDigest }}
{{- else -}}
{{ .values.imageRepository }}:{{ default .root.Chart.AppVersion .values.imageTag }}
{{- end -}}
{{- end }}

{{/* The name of the ServiceAccount. Argument: dict "root" . "component" "api" "values" .Values.api */}}
{{- define "mail-manager.serviceAccountName" -}}
{{- if .values.serviceAccountCreate -}}
{{- default (include "mail-manager.componentName" .) .values.serviceAccountName }}
{{- else -}}
{{- default "default" .values.serviceAccountName }}
{{- end -}}
{{- end }}

{{/*
The security context of a pod. With `hardeningEnabled` the fixed hardened context, else the value `podSecurityContext`.
The result is empty when that value is empty. Argument: the values of the component.
*/}}
{{- define "mail-manager.podSecurityContext" -}}
{{- if .hardeningEnabled -}}
fsGroup: 65532
runAsGroup: 65532
runAsNonRoot: true
runAsUser: 65532
seccompProfile:
  type: RuntimeDefault
{{- else if .podSecurityContext -}}
{{ toYaml .podSecurityContext }}
{{- end -}}
{{- end }}

{{/* The same for a container, from the value `securityContext`. */}}
{{- define "mail-manager.securityContext" -}}
{{- if .hardeningEnabled -}}
allowPrivilegeEscalation: false
capabilities:
  drop:
  - ALL
readOnlyRootFilesystem: true
{{- else if .securityContext -}}
{{ toYaml .securityContext }}
{{- end -}}
{{- end }}

{{/* Where a pod runs. Argument: the values of the component. */}}
{{- define "mail-manager.scheduling" -}}
{{- with .nodeSelector }}
nodeSelector:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- with .affinity }}
affinity:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- with .tolerations }}
tolerations:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- with .topologySpreadConstraints }}
topologySpreadConstraints:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- with .priorityClassName }}
priorityClassName: {{ . | quote }}
{{- end }}
{{- end }}

{{- define "mail-manager.publicUrl" -}}
{{- if .Values.publicUrl -}}
{{- .Values.publicUrl -}}
{{- else -}}
https://{{ required "set publicUrl or api.ingressHost" .Values.api.ingressHost }}
{{- end -}}
{{- end }}

{{- define "mail-manager.appUrl" -}}
{{- if .Values.appUrl -}}
{{- .Values.appUrl -}}
{{- else -}}
https://{{ required "set appUrl or app.ingressHost" .Values.app.ingressHost }}
{{- end -}}
{{- end }}

{{/* The port of an address: the explicit one, else 443 for https and 80 for http. Argument: the address. */}}
{{- define "mail-manager.urlPort" -}}
{{- $url := urlParse . -}}
{{- $port := regexFind ":[0-9]+$" $url.host | trimPrefix ":" -}}
{{- if $port }}{{ $port }}{{ else if eq $url.scheme "https" }}443{{ else }}80{{ end }}
{{- end }}

{{/* Name resolution, the first egress rule of the API and the migration. */}}
{{- define "mail-manager.egressDns" -}}
- ports:
    - port: 53
      protocol: UDP
    - port: 53
      protocol: TCP
{{- end }}

{{/* PostgreSQL, for the API and the migration. */}}
{{- define "mail-manager.egressDatabase" -}}
- ports:
    - port: {{ .Values.networkPolicyDatabasePort }}
      protocol: TCP
  {{- with .Values.networkPolicyDatabaseTo }}
  to:
    {{- toYaml . | nindent 4 }}
  {{- end }}
{{- end }}
