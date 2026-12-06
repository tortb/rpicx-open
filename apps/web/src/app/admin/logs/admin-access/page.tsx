"use client";

import { PageHeader } from "@/components/page-header";
import { DetailCell, LogBrowser, ShortId, TimeCell, type LogFilterField } from "@/components/admin/LogBrowser";
import type { Column } from "@/components/admin/DataTable";
import { ROUTES } from "@/lib/routes";
import type { AdminAccessLogItem } from "@/lib/admin-api";
import { ACTION_LABELS, TARGET_TYPE_LABELS } from "@/lib/log-labels";
import { useI18n } from "@/lib/i18n/provider";

type Translate = ReturnType<typeof useI18n>["t"];

// 动作码 → 文案：复用审计日志那套键（admin:audit.actions.*），本页只补那张表没有的动作码。
// 两处都查不到的动作码原样显示动作码本身，绝不把 i18n 键名或空白丢给用户。
const labelAction = (t: Translate, action: string): string => {
  const suffix = action.replace(/\./g, "_");
  for (const key of [`admin:audit.actions.${suffix}`, `admin:logsAdminAccess.actions.${suffix}`]) {
    const label = t(key, { defaultValue: "" });
    if (label) return label;
  }
  return action;
};

const targetLabels = (t: Translate): Record<string, string> => ({
  user: t("admin:logsAdminAccess.targetUser"),
  asset: t("admin:logsAdminAccess.targetAsset"),
  domain: t("admin:logsAdminAccess.targetDomain"),
  storage: t("admin:logsAdminAccess.targetStorage"),
  storage_config: t("admin:logsAdminAccess.targetStorageConfig"),
  node: t("admin:logsAdminAccess.targetNode"),
  project: t("admin:logsAdminAccess.targetProject"),
  log_retention: t("admin:logsAdminAccess.targetLogRetention"),
});

const fields = (t: Translate): LogFilterField[] => {
  const targets = targetLabels(t);
  return [
    {
      kind: "select",
      key: "action",
      label: t("admin:logsAdminAccess.fieldAction"),
      options: Object.keys(ACTION_LABELS).filter((a) => a.startsWith("admin.")).map((a) => ({ value: a, label: labelAction(t, a) })),
    },
    {
      kind: "select",
      key: "target_type",
      label: t("admin:logsAdminAccess.fieldTargetType"),
      options: Object.keys(TARGET_TYPE_LABELS).map((v) => ({ value: v, label: targets[v] ?? v })),
    },
    { kind: "text", key: "admin_id", label: t("admin:logsAdminAccess.fieldAdminId"), placeholder: t("admin:logsAdminAccess.adminIdPlaceholder") },
    { kind: "text", key: "target_id", label: t("admin:logsAdminAccess.fieldTargetId"), placeholder: t("admin:logsAdminAccess.targetIdPlaceholder") },
  ];
};

const columns = (t: Translate): Column<AdminAccessLogItem>[] => {
  const targets = targetLabels(t);
  return [
    { key: "created_at", header: t("admin:logsAdminAccess.colTime"), render: (r) => <TimeCell value={r.created_at} /> },
    { key: "admin", header: t("admin:logsAdminAccess.colAdmin"), render: (r) => <ShortId value={r.admin_id} /> },
    { key: "action", header: t("admin:logsAdminAccess.colAction"), render: (r) => <span className="text-xs">{labelAction(t, r.action)}</span> },
    { key: "target", header: t("admin:logsAdminAccess.colTarget"), render: (r) => (
      <span className="text-xs">
        {targets[r.target_type] ?? r.target_type ?? "-"}
        {r.target_id ? " · " : ""}
        <ShortId value={r.target_id} />
      </span>
    ) },
    { key: "ip", header: "IP", render: (r) => <span className="text-xs text-muted">{r.ip_address ?? "-"}</span> },
    { key: "detail", header: t("admin:logsAdminAccess.colDetail"), render: (r) => <DetailCell value={r.detail} /> },
  ];
};

export default function AdminAdminAccessLogsPage() {
  const { t } = useI18n();
  return (
    <div>
      <PageHeader
        title={t("admin:logsAdminAccess.title")}
        description={t("admin:logsAdminAccess.desc")}
        breadcrumbs={[{ label: t("admin:dash.title"), href: ROUTES.admin.dashboard }, { label: t("admin:logsAdminAccess.title") }]}
      />
      <LogBrowser<AdminAccessLogItem>
        endpoint="/admin/logs/admin-access"
        exportTable="admin-access"
        fields={fields(t)}
        columns={columns(t)}
        emptyTitle={t("admin:logsAdminAccess.emptyTitle")}
      />
    </div>
  );
}
