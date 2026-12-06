"use client";

import { PageHeader } from "@/components/page-header";
import { LogBrowser, ShortId, TimeCell, type LogFilterField } from "@/components/admin/LogBrowser";
import type { Column } from "@/components/admin/DataTable";
import { ROUTES } from "@/lib/routes";
import { type ApiAccessLogItem } from "@/lib/admin-api";
import { useI18n } from "@/lib/i18n/provider";

type Translate = ReturnType<typeof useI18n>["t"];

const fields = (t: Translate): LogFilterField[] => [
  { kind: "select", key: "method", label: t("admin:logsApiAccess.fieldMethod"), options: ["GET", "POST", "PUT", "PATCH", "DELETE"].map((m) => ({ value: m, label: m })) },
  { kind: "select", key: "status", label: t("admin:logsApiAccess.fieldStatus"), options: [
    { value: "2xx", label: t("admin:logsApiAccess.status2xx") },
    { value: "3xx", label: t("admin:logsApiAccess.status3xx") },
    { value: "4xx", label: t("admin:logsApiAccess.status4xx") },
    { value: "5xx", label: t("admin:logsApiAccess.status5xx") },
  ] },
  { kind: "text", key: "user_id", label: t("admin:logsApiAccess.fieldUserId"), placeholder: t("admin:logsApiAccess.userIdPlaceholder") },
  { kind: "text", key: "api_key_id", label: t("admin:logsApiAccess.fieldApiKeyId"), placeholder: t("admin:logsApiAccess.apiKeyIdPlaceholder") },
  { kind: "text", key: "endpoint", label: t("admin:logsApiAccess.fieldEndpoint"), placeholder: t("admin:logsApiAccess.endpointPlaceholder") },
  { kind: "text", key: "min_latency_ms", label: t("admin:logsApiAccess.fieldMinLatency"), placeholder: t("admin:logsApiAccess.minLatencyPlaceholder") },
];

const columns = (t: Translate): Column<ApiAccessLogItem>[] => [
  { key: "created_at", header: t("admin:logsApiAccess.colTime"), render: (r) => <TimeCell value={r.created_at} /> },
  { key: "method", header: t("admin:logsApiAccess.colMethod"), render: (r) => <span className="font-mono text-xs">{r.method}</span> },
  { key: "endpoint", header: t("admin:logsApiAccess.colEndpoint"), render: (r) => <span className="block max-w-[22rem] truncate font-mono text-xs" title={r.endpoint}>{r.endpoint}</span> },
  { key: "status", header: t("admin:logsApiAccess.colStatus"), render: (r) => (
    <span className={`text-xs ${r.status_code >= 500 ? "text-danger" : r.status_code >= 400 ? "text-warning" : ""}`}>{r.status_code}</span>
  ) },
  { key: "latency", header: t("admin:logsApiAccess.colLatency"), render: (r) => <span className="text-xs text-muted">{r.latency_ms} ms</span> },
  { key: "key", header: "API Key", render: (r) => <ShortId value={r.api_key_id} /> },
  { key: "project", header: t("admin:logsApiAccess.colProject"), render: (r) => <ShortId value={r.project_id} /> },
  { key: "ip", header: "IP", render: (r) => <span className="text-xs text-muted">{r.ip_address ?? "-"}</span> },
  // 出口 IP 相同不代表客户端相同：定位恶意调用与盗链要靠这三列（对应后端 0067 迁移新增的字段）。
  { key: "user_agent", header: "User-Agent", render: (r) => <span className="block max-w-[16rem] truncate font-mono text-xs text-muted" title={r.user_agent ?? ""}>{r.user_agent || "-"}</span> },
  { key: "referer", header: "Referer", render: (r) => <span className="block max-w-[14rem] truncate font-mono text-xs text-muted" title={r.referer ?? ""}>{r.referer || "-"}</span> },
  { key: "query_string", header: t("admin:logsApiAccess.colQuery"), render: (r) => <span className="block max-w-[14rem] truncate font-mono text-xs text-muted" title={r.query_string ?? ""}>{r.query_string || "-"}</span> },
];

export default function AdminApiAccessLogsPage() {
  const { t } = useI18n();
  return (
    <div>
      <PageHeader
        title={t("admin:logsApiAccess.title")}
        description={t("admin:logsApiAccess.desc")}
        breadcrumbs={[{ label: t("admin:dash.title"), href: ROUTES.admin.dashboard }, { label: t("admin:logsApiAccess.title") }]}
      />
      <LogBrowser<ApiAccessLogItem>
        endpoint="/admin/logs/api-access"
        exportTable="api-access"
        fields={fields(t)}
        columns={columns(t)}
        defaultDays={3}
        emptyTitle={t("admin:logsApiAccess.emptyTitle")}
      />
    </div>
  );
}
