{{- define "virtlens.labels" -}}
app.kubernetes.io/name: virtlens
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version }}
{{- end -}}

{{- define "virtlens.selector" -}}
app.kubernetes.io/name: virtlens
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}

{{- define "virtlens.image" -}}
{{ .Values.image.repository }}:{{ .Values.image.tag | default .Chart.AppVersion }}
{{- end -}}

{{/* The route's host: the value, else the cluster's apps domain, else empty. */}}
{{- define "virtlens.routeHost" -}}
{{- if .Values.route.host -}}
{{ .Values.route.host }}
{{- else -}}
{{- $ing := lookup "config.openshift.io/v1" "Ingress" "" "cluster" -}}
{{- if and $ing $ing.spec $ing.spec.domain -}}
virtlens-{{ .Release.Namespace }}.{{ $ing.spec.domain }}
{{- end -}}
{{- end -}}
{{- end -}}

{{/* A generated secret value: kept across upgrades, new at first install.
     Call with (dict "ctx" . "secret" <name> "key" <key>). */}}
{{- define "virtlens.generated" -}}
{{- $existing := lookup "v1" "Secret" .ctx.Release.Namespace .secret -}}
{{- if and $existing $existing.data (index $existing.data .key) -}}
{{ index $existing.data .key | b64dec }}
{{- else -}}
{{ randAlphaNum 32 }}
{{- end -}}
{{- end -}}

{{- define "virtlens.oauthClientName" -}}
{{ .Release.Name }}-{{ .Release.Namespace }}
{{- end -}}

{{- define "virtlens.proxyImage" -}}
{{ .Values.proxy.image.repository }}:{{ .Values.proxy.image.tag }}{{ if .Values.proxy.image.digest }}@{{ .Values.proxy.image.digest }}{{ end }}
{{- end -}}

{{/* The scheduled export's own names. The release name keeps two releases apart. */}}
{{- define "virtlens.exportName" -}}
{{ printf "%s-export" .Release.Name | trunc 52 | trimSuffix "-" }}
{{- end -}}

{{- define "virtlens.reportRoleName" -}}
{{ printf "%s-%s-report" .Release.Name .Release.Namespace | trunc 63 | trimSuffix "-" }}
{{- end -}}

{{/* The console plugin's pods carry their own name label, so the back end's selector (name and instance) never matches them. */}}
{{- define "virtlens.pluginSelector" -}}
app.kubernetes.io/name: virtlens-console-plugin
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}

{{- define "virtlens.pluginLabels" -}}
{{ include "virtlens.pluginSelector" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
app.kubernetes.io/part-of: virtlens
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version }}
{{- end -}}

{{- define "virtlens.pluginImage" -}}
{{ .Values.consolePlugin.image.repository }}:{{ .Values.consolePlugin.image.tag | default .Chart.AppVersion }}
{{- end -}}

{{- define "virtlens.pluginRegisterImage" -}}
{{ .Values.consolePlugin.registerJob.image.repository }}:{{ .Values.consolePlugin.registerJob.image.tag }}{{ if .Values.consolePlugin.registerJob.image.digest }}@{{ .Values.consolePlugin.registerJob.image.digest }}{{ end }}
{{- end -}}

{{- define "virtlens.pluginRegisterName" -}}
{{ printf "%s-%s-console-plugin-register" .Release.Name .Release.Namespace | trunc 63 | trimSuffix "-" }}
{{- end -}}

{{/* The only routes of the API the plugin pod's nginx forwards, as the alternatives of one regular
     expression after /api/v1/. A route the plugin does not need yet (topology, the uploads) is not
     here; a ticket that needs one adds it here and in the ledger. T44 added the list of reports, a table as CSV and the workbook;
     #228 added the report export (HTML, JSON, Ansible, PDF), the diagnostics bundles, search and the check of a saved view; #123 added the help map
     (the manual's own folder, /docs/, has its own location in the plugin's nginx.conf). */}}
{{- define "virtlens.pluginRoutes" -}}
tables|status|health|help|dashboard|reports|export\.xlsx|export|search|views/check|tables/[A-Za-z0-9_-]+(?:\.csv)?|reports/[A-Za-z0-9_-]+|vms/[a-z0-9.-]+/[a-z0-9.-]+(?:/(?:findings|activity|guest|metrics|diagnostics))?|nodes/[a-z0-9.-]+/(?:findings|diagnostics)
{{- end -}}
