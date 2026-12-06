"use client";

import { useEffect, useMemo, useState } from "react";
import { PageHeader } from "@/components/page-header";
import { DataTable, type Column } from "@/components/admin/DataTable";
import { ErrorBar } from "@/components/admin/ErrorBar";
import { LogExportButtons } from "@/components/admin/LogBrowser";
import { fetchAuditLogs, type AuditLogItem } from "@/lib/admin-api";
import { ROUTES } from "@/lib/routes";
import { useI18n } from "@/lib/i18n/provider";


export default function AdminAuditLogsPage() {
  const { t } = useI18n();
  // 动作码 → 文案键：auth.password.change → audit.actions.auth_password_change。
  // 未登记的动作码原样显示动作码本身，绝不把 i18n key 或空白丢给用户。
  const actionLabel = (action: string) =>
    t(`admin:audit.actions.${action.replace(/\./g, "_")}`, { defaultValue: action });
  const [items, setItems] = useState<AuditLogItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [query, setQuery] = useState("");

  const load = async () => {
    setLoading(true);
    setError(null);
    try {
      const r = await fetchAuditLogs({ limit: 200 });
      setItems(r.items);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setLoading(false);
    }
  };
  useEffect(() => {
    (async () => {
      setLoading(true);
      setError(null);
      try {
        const r = await fetchAuditLogs({ limit: 200 });
        setItems(r.items);
      } catch (e) {
        setError((e as Error).message);
      } finally {
        setLoading(false);
      }
    })();
  }, []);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return items;
    return items.filter(
      (i) =>
        i.action.toLowerCase().includes(q) ||
        i.resource.toLowerCase().includes(q) ||
        i.ip_address.toLowerCase().includes(q) ||
        (i.actor_email ?? "").toLowerCase().includes(q),
    );
  }, [items, query]);

  const columns: Column<AuditLogItem>[] = [
    {
      key: "action",
      header: t("admin:audit.colAction"),
      render: (r) => (
        <span className="text-xs">
          {actionLabel(r.action)}
        </span>
      ),
    },
    {
      key: "actor",
      header: t("admin:audit.colActor"),
      render: (r) =>
        r.actor_email ??
        (r.actor_id ? (
          <span className="font-mono text-xs text-muted">{r.actor_id.slice(0, 8)}</span>
        ) : (
          <span className="text-muted">{t("admin:audit.system")}</span>
        )),
    },
    {
      key: "resource",
      header: t("admin:audit.colResource"),
      render: (r) => (
        <span className="text-xs">
          {r.resource === "user" ? t("admin:audit.resUser") : r.resource === "asset" ? t("admin:audit.resAsset") : r.resource}
          {r.resource_id ? ` #${r.resource_id.slice(0, 8)}` : ""}
        </span>
      ),
    },
    {
      key: "ip",
      header: "IP",
      render: (r) => <span className="text-xs text-muted">{r.ip_address}</span>,
    },
    {
      key: "created_at",
      header: t("admin:audit.colTime"),
      render: (r) => (
        <span className="whitespace-nowrap text-xs text-muted">
          {new Date(r.created_at).toLocaleString()}
        </span>
      ),
    },
  ];

  return (
    <div>
      <PageHeader
        title={t("admin:audit.title")}
        description={t("admin:audit.desc")}
        breadcrumbs={[{ label: t("admin:dash.title"), href: ROUTES.admin.dashboard }, { label: t("admin:audit.title") }]}
      />
      {error && (
        <div className="mb-4">
          <ErrorBar message={error} onRetry={load} />
        </div>
      )}
      {/* Spec 17-2：审计总账也可导出（TXT/Excel），沿用后端默认时间范围（最近 30 天） */}
      <div className="mb-4 flex justify-end">
        <LogExportButtons table="audit-logs" />
      </div>
      <DataTable
        columns={columns}
        rows={filtered}
        rowKey={(r) => r.id}
        loading={loading}
        searchable
        searchPlaceholder={t("admin:audit.search")}
        onSearch={setQuery}
        empty={{ title: t("admin:audit.emptyTitle"), description: t("admin:audit.emptyDesc") }}
      />
    </div>
  );
}
