{{- define "calendar.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "calendar.fullname" -}}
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

{{- define "calendar.apiName" -}}{{ printf "%s-api" (include "calendar.fullname" .) | trunc 63 | trimSuffix "-" }}{{- end }}
{{- define "calendar.webName" -}}{{ printf "%s-web" (include "calendar.fullname" .) | trunc 63 | trimSuffix "-" }}{{- end }}

{{- define "calendar.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
app.kubernetes.io/name: {{ include "calendar.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "calendar.apiSelector" -}}
app.kubernetes.io/name: {{ include "calendar.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/component: api
{{- end }}

{{- define "calendar.webSelector" -}}
app.kubernetes.io/name: {{ include "calendar.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/component: web
{{- end }}

{{- define "calendar.serviceAccountName" -}}
{{- if .Values.serviceAccount.create }}
{{- default (include "calendar.fullname" .) .Values.serviceAccount.name }}
{{- else }}
{{- default "default" .Values.serviceAccount.name }}
{{- end }}
{{- end }}

{{- define "calendar.image" -}}
{{- printf "%s:%s" .image.repository (default .root.Chart.AppVersion .image.tag) }}
{{- end }}

{{/* Secret holding the database connection string, and the key inside it */}}
{{- define "calendar.dbSecretName" -}}
{{- default (include "calendar.fullname" .) .Values.database.existingSecret }}
{{- end }}

{{/* Fail early, with a clear message, when the chart is not configured */}}
{{- define "calendar.validate" -}}
{{- if and (not .Values.database.url) (not .Values.database.existingSecret) -}}
{{- fail "database: set database.url or database.existingSecret (this chart does not install PostgreSQL)" -}}
{{- end -}}
{{- if .Values.auth.oidc.issuer -}}
{{- if or (not .Values.auth.oidc.audience) (not .Values.auth.oidc.clientId) -}}
{{- fail "auth.oidc: audience and clientId are required together with issuer" -}}
{{- end -}}
{{- else if .Values.auth.auth0.domain -}}
{{- if or (not .Values.auth.auth0.audience) (not .Values.auth.auth0.clientId) -}}
{{- fail "auth.auth0: audience and clientId are required together with domain" -}}
{{- end -}}
{{- else -}}
{{- fail "auth: configure an identity provider: auth.auth0.* (domain, audience, clientId) or auth.oidc.* (issuer, audience, clientId)" -}}
{{- end -}}
{{- if and .Values.ingress.enabled .Values.ingress.tls.enabled (not .Values.ingress.tls.secretName) -}}
{{- fail "ingress.tls.secretName is required when ingress.tls.enabled is true" -}}
{{- end -}}
{{- end }}
