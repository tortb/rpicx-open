"use client";

import { PageHeader } from "@/components/page-header";
import { DetailCell, LogBrowser, ShortId, TimeCell, type LogFilterField } from "@/components/admin/LogBrowser";
import type { Column } from "@/components/admin/DataTable";
import { ROUTES } from "@/lib/routes";
import type { UserActionLogItem } from "@/lib/admin-api";
import { ACTION_LABELS } from "@/lib/log-labels";
import { useI18n } from "@/lib/i18n/provider";

type Translate = ReturnType<typeof useI18n>["t"];

// 动作码 → 文案：复用审计日志那套键（admin:audit.actions.*），本页只补那张表没有的动作码。
// 两处都查不到的动作码原样显示动作码本身，绝不把 i18n 键名或空白丢给用户。
const labelAction = (t: Translate, action: string): string => {
  const suffix = action.replace(/\./g, "_");
  for (const key of [`admin:audit.actions.${suffix}`, `admin:logsUserActions.actions.${suffix}`]) {
    const label = t(key, { defaultValue: "" });
    if (label) return label;
  }
  return action;
};

const fields = (t: Translate): LogFilterField[] => [
  {
    kind: "select",
    key: "action",
    label: t("admin:logsUserActions.fieldAction"),
    options: Object.keys(ACTION_LABELS)
      .filter((action) => !action.startsWith("admin."))
      .map((action) => ({ value: action, label: labelAction(t, action) })),
  },
  { kind: "text", key: "user_id", label: t("admin:logsUserActions.fieldUserId"), placeholder: t("admin:logsUserActions.userIdPlaceholder") },
];

const columns = (t: Translate): Column<UserActionLogItem>[] => [
  { key: "created_at", header: t("admin:logsUserActions.colTime"), render: (r) => <TimeCell value={r.created_at} /> },
  { key: "user", header: t("admin:logsUserActions.colUser"), render: (r) => <ShortId value={r.user_id} /> },
  { key: "action", header: t("admin:logsUserActions.colAction"), render: (r) => <span className="text-xs">{labelAction(t, r.action)}</span> },
  { key: "ip", header: "IP", render: (r) => <span className="text-xs text-muted">{r.ip_address ?? "-"}</span> },
  { key: "ua", header: t("admin:logsUserActions.colUa"), render: (r) => <span className="max-w-[16rem] truncate text-xs text-muted" title={r.user_agent}>{r.user_agent || "-"}</span> },
  { key: "detail", header: t("admin:logsUserActions.colDetail"), render: (r) => <DetailCell value={r.detail} /> },
];

export default function AdminUserActionLogsPage() {
  const { t } = useI18n();
  return (
    <div>
      <PageHeader
        title={t("admin:logsUserActions.title")}
        description={t("admin:logsUserActions.desc")}
        breadcrumbs={[{ label: t("admin:dash.title"), href: ROUTES.admin.dashboard }, { label: t("admin:logsUserActions.title") }]}
      />
      <LogBrowser<UserActionLogItem>
        endpoint="/admin/logs/user-actions"
        exportTable="user-actions"
        fields={fields(t)}
        columns={columns(t)}
        emptyTitle={t("admin:logsUserActions.emptyTitle")}
      />
    </div>
  );
}
