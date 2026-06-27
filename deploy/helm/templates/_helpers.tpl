{{/*
Expand the chart name.
*/}}
{{- define "ackordion-wiki.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Create a fully qualified app name.
*/}}
{{- define "ackordion-wiki.fullname" -}}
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

{{/*
Image tag. Empty values default to the chart appVersion instead of a floating tag.
*/}}
{{- define "ackordion-wiki.imageTag" -}}
{{- required "Chart.appVersion is required when image.tag is empty" (default .Chart.AppVersion .Values.image.tag) }}
{{- end }}

{{/*
Required public application host.
*/}}
{{- define "ackordion-wiki.appHost" -}}
{{- required "app.host is required; set it to the real public host" .Values.app.host }}
{{- end }}

{{/*
Ingress host. Empty ingress.host derives from app.host.
*/}}
{{- define "ackordion-wiki.ingressHost" -}}
{{- default (include "ackordion-wiki.appHost" .) .Values.ingress.host }}
{{- end }}

{{/*
Public media base URL. Empty minio.publicBaseURL derives from app.scheme and app.host.
*/}}
{{- define "ackordion-wiki.minioPublicBaseURL" -}}
{{- default (printf "%s://%s/wiki-media" .Values.app.scheme (include "ackordion-wiki.appHost" .)) .Values.minio.publicBaseURL }}
{{- end }}

{{/*
Create chart label value.
*/}}
{{- define "ackordion-wiki.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Common labels.
*/}}
{{- define "ackordion-wiki.labels" -}}
helm.sh/chart: {{ include "ackordion-wiki.chart" . }}
{{ include "ackordion-wiki.selectorLabels" . }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- if .Chart.AppVersion }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
{{- end }}
{{- range $key, $value := .Values.labels }}
{{ $key }}: {{ $value | quote }}
{{- end }}
{{- end }}

{{/*
Immutable selector labels.
*/}}
{{- define "ackordion-wiki.selectorLabels" -}}
app.kubernetes.io/name: {{ include "ackordion-wiki.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{/*
ConfigMap name.
*/}}
{{- define "ackordion-wiki.configName" -}}
{{- printf "%s-config" (include "ackordion-wiki.fullname" .) }}
{{- end }}

{{/*
Secret name.
*/}}
{{- define "ackordion-wiki.secretName" -}}
{{- required "secret.name is required; create an external/sealed Secret and set secret.name" .Values.secret.name }}
{{- end }}

{{/*
Required runtime Secret key name. Values map env var names to Secret keys.
*/}}
{{- define "ackordion-wiki.secretKey" -}}
{{- $root := index . 0 -}}
{{- $envName := index . 1 -}}
{{- required (printf "secret.keys.%s is required" $envName) (index $root.Values.secret.keys $envName) }}
{{- end }}

{{/*
Required runtime Secret env vars.
*/}}
{{- define "ackordion-wiki.secretEnv" -}}
{{- $secretName := include "ackordion-wiki.secretName" . -}}
{{- range $envName := list "WIKI_JWT_SECRET" "MONGO_USER" "MONGO_PASS" "S3_ACCESS_KEY" "S3_SECRET_KEY" }}
- name: {{ $envName }}
  valueFrom:
    secretKeyRef:
      name: {{ $secretName | quote }}
      key: {{ include "ackordion-wiki.secretKey" (list $ $envName) | quote }}
      optional: false
{{- end }}
{{- end }}

{{/*
Backup service account name.
*/}}
{{- define "ackordion-wiki.backupServiceAccountName" -}}
{{- if .Values.backup.serviceAccount.name }}
{{- .Values.backup.serviceAccount.name }}
{{- else }}
{{- printf "%s-backup" (include "ackordion-wiki.fullname" .) }}
{{- end }}
{{- end }}

{{/*
MongoDB host list. external mode uses mongodb.hosts; subchart mode derives a service name.
*/}}
{{- define "ackordion-wiki.mongodbHosts" -}}
{{- if or .Values.mongodb.enabled (eq .Values.mongodb.mode "subchart") }}
{{- $serviceName := default (printf "%s-mongodb" (include "ackordion-wiki.fullname" .)) .Values.mongodb.subchart.serviceName }}
{{- printf "%s:%v" $serviceName .Values.mongodb.subchart.port }}
{{- else }}
{{- join "," .Values.mongodb.hosts }}
{{- end }}
{{- end }}

{{/*
MinIO/S3 endpoint. external mode uses minio.endpoint; subchart mode derives a service name.
*/}}
{{- define "ackordion-wiki.minioEndpoint" -}}
{{- if or .Values.minio.enabled (eq .Values.minio.mode "subchart") }}
{{- $serviceName := default (printf "%s-minio" (include "ackordion-wiki.fullname" .)) .Values.minio.subchart.serviceName }}
{{- printf "%s:%v" $serviceName .Values.minio.subchart.port }}
{{- else }}
{{- .Values.minio.endpoint }}
{{- end }}
{{- end }}

{{/*
Environment values shared by the wiki process and migration hook.
*/}}
{{- define "ackordion-wiki.configEnv" -}}
- name: APP_ADDR
  value: {{ printf ":%v" .Values.ports.http | quote }}
- name: APP_HOST
  value: {{ include "ackordion-wiki.appHost" . | quote }}
- name: APP_SCHEME
  value: {{ .Values.app.scheme | quote }}
- name: APP_MONITOR_ADDR
  value: {{ printf ":%v" .Values.ports.monitor | quote }}
- name: APP_SHUTDOWN_TIMEOUT
  value: {{ .Values.app.shutdownTimeout | quote }}
- name: WIKI_SITE_TITLE
  value: {{ .Values.app.siteTitle | quote }}
- name: MONGO_HOSTS
  value: {{ include "ackordion-wiki.mongodbHosts" . | quote }}
- name: MONGO_SCHEME
  value: {{ .Values.mongodb.scheme | quote }}
- name: MONGO_DATABASE
  value: {{ .Values.mongodb.database | quote }}
- name: MONGO_ARGS
  value: {{ .Values.mongodb.args | quote }}
- name: MONGO_MODE
  value: {{ .Values.mongodb.modePreference | quote }}
- name: MONGO_RETRYWRITES
  value: {{ .Values.mongodb.retryWrites | quote }}
- name: MONGO_AUTH_SOURCE
  value: {{ .Values.mongodb.authSource | quote }}
- name: MONGO_AUTH_MECHANISM
  value: {{ .Values.mongodb.authMechanism | quote }}
- name: S3_ENDPOINT
  value: {{ include "ackordion-wiki.minioEndpoint" . | quote }}
- name: S3_REGION
  value: {{ .Values.minio.region | quote }}
- name: S3_BUCKET
  value: {{ .Values.minio.bucket | quote }}
- name: S3_USE_SSL
  value: {{ .Values.minio.useSSL | quote }}
- name: S3_PUBLIC_BASE_URL
  value: {{ include "ackordion-wiki.minioPublicBaseURL" . | quote }}
{{- range $key, $value := .Values.app.extraEnv }}
- name: {{ $key }}
  value: {{ $value | quote }}
{{- end }}
{{- end }}
