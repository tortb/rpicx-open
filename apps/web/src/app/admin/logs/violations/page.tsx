"use client";

import { PageHeader } from "@/components/page-header";
import { DetailCell, LogBrowser, ShortId, TimeCell, type LogFilterField } from "@/components/admin/LogBrowser";
import type { Column } from "@/components/admin/DataTable";
import { ROUTES } from "@/lib/routes";
import type { ViolationLogItem } from "@/lib/admin-api";
import { VIOLATION_TYPE_LABELS } from "@/lib/log-labels";
import { useI18n } from "@/lib/i18n/provider";

type Translate = ReturnType<typeof useI18n>["t"];

// 违规类型是后端下发的枚举：未登记的类型原样显示枚举值，绝不把 i18n 键名丢给用户。
const violationTypeLabels = (t: Translate): Record<string, string> => ({
  audit_rejected: t("admin:logsViolations.typeAuditRejected"),
  url_banned: t("admin:logsViolations.typeUrlBanned"),
  reported: t("admin:logsViolations.typeReported"),
  takedown: t("admin:logsViolations.typeTakedown"),
});

const fields = (t: Translate): LogFilterField[] => {
  const types = violationTypeLabels(t);
  return [
    {
      kind: "select",
      key: "violation_type",
      label: t("admin:logsViolations.fieldType"),
      options: Object.keys(VIOLATION_TYPE_LABELS).map((value) => ({ value, label: types[value] ?? value })),
    },
    { kind: "text", key: "user_id", label: t("admin:logsViolations.fieldUserId"), placeholder: t("admin:logsViolations.userIdPlaceholder") },
    { kind: "text", key: "asset_id", label: t("admin:logsViolations.fieldAssetId"), placeholder: t("admin:logsViolations.assetIdPlaceholder") },
  ];
};

const columns = (t: Translate): Column<ViolationLogItem>[] => {
  const types = violationTypeLabels(t);
  return [
    { key: "created_at", header: t("admin:logsViolations.colTime"), render: (r) => <TimeCell value={r.created_at} /> },
    { key: "violation_type", header: t("admin:logsViolations.colType"), render: (r) => <span className="text-xs">{types[r.violation_type] ?? r.violation_type}</span> },
    { key: "asset", header: t("admin:logsViolations.colAsset"), render: (r) => <ShortId value={r.asset_id} /> },
    { key: "user", header: t("admin:logsViolations.colUser"), render: (r) => <ShortId value={r.user_id} /> },
    { key: "detail", header: t("admin:logsViolations.colDetail"), render: (r) => <DetailCell value={r.detail} /> },
  ];
};

export default function AdminViolationLogsPage() {
  const { t } = useI18n();
  return (
    <div>
      <PageHeader
        title={t("admin:logsViolations.title")}
        description={t("admin:logsViolations.desc")}
        breadcrumbs={[{ label: t("admin:dash.title"), href: ROUTES.admin.dashboard }, { label: t("admin:logsViolations.title") }]}
      />
      <LogBrowser<ViolationLogItem>
        endpoint="/admin/logs/violations"
        exportTable="violations"
        fields={fields(t)}
        columns={columns(t)}
        emptyTitle={t("admin:logsViolations.emptyTitle")}
        emptyDescription={t("admin:logsViolations.emptyDesc")}
      />
    </div>
  );
}
