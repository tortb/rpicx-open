"use client";

import { useCallback, useEffect, useState } from "react";
import { Activity, FileWarning, MousePointerClick } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { ROUTES } from "@/lib/routes";
import { useI18n } from "@/lib/i18n/provider";
import { useFormatter } from "@/lib/i18n/format";
import {
  fetchMyApiUsage,
  fetchMySecurityLogs,
  fetchMyViolations,
  type MyActionLog,
  type MyApiCallLog,
  type MyViolationLog,
} from "@/lib/api";

type Tab = "actions" | "violations" | "api";
type Translate = ReturnType<typeof useI18n>["t"];

const PAGE = 50;

// 动作码是后端下发的枚举：复用统一日志三张动作表（审计 / 管理员 / 用户操作）的既有键；
// 三张表都查不到的动作码原样显示，绝不把 i18n 键名丢给用户。
const labelAction = (t: Translate, action: string): string => {
  const suffix = action.replace(/\./g, "_");
  for (const key of [
    `admin:audit.actions.${suffix}`,
    `admin:logsAdminAccess.actions.${suffix}`,
    `admin:logsUserActions.actions.${suffix}`,
  ]) {
    const label = t(key, { defaultValue: "" });
    if (label) return label;
  }
  return action;
};

// 违规类型同样是后端下发的枚举：复用管理端违规日志的类型键，未登记的类型原样显示。
const VIOLATION_TYPE_KEY_SUFFIX: Record<string, string> = {
  audit_rejected: "AuditRejected",
  url_banned: "UrlBanned",
  reported: "Reported",
  takedown: "Takedown",
};

const labelViolationType = (t: Translate, violationType: string): string => {
  const suffix = VIOLATION_TYPE_KEY_SUFFIX[violationType];
  return suffix ? t(`admin:logsViolations.type${suffix}`, { defaultValue: violationType }) : violationType;
};

function Card({ title, icon, children }: { title: string; icon: React.ReactNode; children: React.ReactNode }) {
  return (
    <section className="rounded-2xl border border-[var(--line)] bg-[var(--surface)] p-6">
      <h2 className="mb-4 flex items-center gap-2 text-base font-semibold tracking-tight">
        <span className="text-[var(--accent)]">{icon}</span>
        {title}
      </h2>
      {children}
    </section>
  );
}

// detail 由后端统一脱敏后才返回，这里只做展示
function DetailText({ value }: { value: unknown }) {
  const text = typeof value === "string" ? value : JSON.stringify(value ?? {});
  if (!text || text === "{}") return <span className="text-[var(--muted)]">-</span>;
  return (
    <details className="max-w-[22rem]">
      <summary className="cursor-pointer truncate font-mono text-xs">{text.slice(0, 48)}</summary>
      <pre className="mt-2 max-h-56 overflow-auto whitespace-pre-wrap break-all rounded bg-[var(--surface-raised)] p-2 font-mono text-[11px]">
        {text}
      </pre>
    </details>
  );
}

export default function MySecurityLogsPage() {
  const { t } = useI18n();
  const fmt = useFormatter();
  const [tab, setTab] = useState<Tab>("actions");
  const [offset, setOffset] = useState(0);
  const [actionFilter, setActionFilter] = useState("");
  const [actions, setActions] = useState<MyActionLog[]>([]);
  const [violations, setViolations] = useState<MyViolationLog[]>([]);
  const [calls, setCalls] = useState<MyApiCallLog[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const start = new Date(Date.now() - 90 * 86400000).toISOString();
      if (tab === "actions") {
        const res = await fetchMySecurityLogs({ start, action: actionFilter || undefined, limit: PAGE, offset });
        setActions(res.items ?? []);
        setTotal(res.total ?? 0);
      } else if (tab === "violations") {
        const res = await fetchMyViolations(PAGE, offset);
        setViolations(res.items ?? []);
        setTotal(res.total ?? 0);
      } else {
        const res = await fetchMyApiUsage(PAGE, offset);
        setCalls(res.items ?? []);
        setTotal(res.total ?? 0);
      }
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setLoading(false);
    }
  }, [tab, offset, actionFilter]);

  useEffect(() => {
    // 首帧取数放到微任务里，避免在 effect 同步 setState 触发级联渲染（与本仓其它页面一致）
    queueMicrotask(() => void load());
  }, [load]);

  const switchTab = (next: Tab) => {
    setTab(next);
    setOffset(0);
  };

  return (
    <main className="px-6 py-6 sm:px-10 lg:px-16">
      <div className="mx-auto flex max-w-[900px] flex-col gap-5">
        <PageHeader
          title={t("settings:navSecurityLogs")}
          description={t("settings:securityLogs.description")}
          breadcrumbs={[
            { label: t("settings:title"), href: ROUTES.settings },
            { label: t("settings:navSecurityLogs") },
          ]}
        />

        <div className="flex flex-wrap gap-2">
          {([
            ["actions", t("settings:securityLogs.tabActions")],
            ["violations", t("settings:securityLogs.tabViolations")],
            ["api", t("settings:securityLogs.tabApi")],
          ] as [Tab, string][]).map(([key, label]) => (
            <button
              key={key}
              type="button"
              onClick={() => switchTab(key)}
              className={`rounded-full border px-3 py-1 text-xs transition ${
                tab === key
                  ? "border-[var(--accent)] text-[var(--accent)]"
                  : "border-[var(--line)] text-[var(--muted)] hover:text-[var(--foreground)]"
              }`}
            >
              {label}
            </button>
          ))}
          {tab === "actions" && (
            <input
              className="ml-auto w-40 rounded-lg border border-[var(--line)] bg-transparent px-2 py-1 text-xs"
              placeholder={t("settings:securityLogs.filterPlaceholder")}
              value={actionFilter}
              onChange={(e) => {
                setActionFilter(e.target.value);
                setOffset(0);
              }}
            />
          )}
        </div>

        {error && <p className="text-xs text-[var(--danger)]">{error}</p>}

        {tab === "actions" && (
          <Card title={t("settings:securityLogs.actionsCardTitle")} icon={<MousePointerClick size={16} />}>
            {loading ? (
              <p className="text-xs text-[var(--muted)]">{t("settings:securityLogs.loading")}</p>
            ) : actions.length === 0 ? (
              <p className="text-xs text-[var(--muted)]">{t("settings:securityLogs.actionsEmpty")}</p>
            ) : (
              <ul className="flex flex-col divide-y divide-[var(--line)] text-sm">
                {actions.map((item) => (
                  <li key={item.id} className="flex flex-wrap items-center gap-3 py-2">
                    <span className="min-w-[8rem]">{labelAction(t, item.action)}</span>
                    <span className="text-xs text-[var(--muted)]">{fmt.dateTime(item.created_at)}</span>
                    <span className="text-xs text-[var(--muted)]">{item.ip_address ?? "-"}</span>
                    <span className="truncate text-xs text-[var(--muted)]">{item.user_agent || "-"}</span>
                    <span className="ml-auto">
                      <DetailText value={item.detail} />
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </Card>
        )}

        {tab === "violations" && (
          <Card title={t("settings:securityLogs.violationsCardTitle")} icon={<FileWarning size={16} />}>
            {loading ? (
              <p className="text-xs text-[var(--muted)]">{t("settings:securityLogs.loading")}</p>
            ) : violations.length === 0 ? (
              <p className="text-xs text-[var(--muted)]">{t("settings:securityLogs.violationsEmpty")}</p>
            ) : (
              <ul className="flex flex-col divide-y divide-[var(--line)] text-sm">
                {violations.map((item) => (
                  <li key={item.id} className="flex flex-wrap items-center gap-3 py-2">
                    <span className="min-w-[8rem]">{labelViolationType(t, item.violation_type)}</span>
                    <span className="text-xs text-[var(--muted)]">{fmt.dateTime(item.created_at)}</span>
                    <span className="font-mono text-xs text-[var(--muted)]" title={item.asset_id ?? ""}>
                      {item.asset_id ? item.asset_id.slice(0, 8) : "-"}
                    </span>
                    <span className="ml-auto">
                      <DetailText value={item.detail} />
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </Card>
        )}

        {tab === "api" && (
          <Card title={t("settings:securityLogs.apiCardTitle")} icon={<Activity size={16} />}>
            {loading ? (
              <p className="text-xs text-[var(--muted)]">{t("settings:securityLogs.loading")}</p>
            ) : calls.length === 0 ? (
              <p className="text-xs text-[var(--muted)]">{t("settings:securityLogs.apiEmpty")}</p>
            ) : (
              <ul className="flex flex-col divide-y divide-[var(--line)] text-sm">
                {calls.map((item) => (
                  <li key={item.id} className="flex flex-wrap items-center gap-3 py-2">
                    <span className="font-mono text-xs">{item.method}</span>
                    <span className="max-w-[22rem] truncate font-mono text-xs" title={item.endpoint}>
                      {item.endpoint}
                    </span>
                    <span className={`text-xs ${item.status_code >= 400 ? "text-[var(--danger)]" : "text-[var(--muted)]"}`}>
                      {item.status_code}
                    </span>
                    <span className="text-xs text-[var(--muted)]">{item.latency_ms} ms</span>
                    <span className="ml-auto text-xs text-[var(--muted)]">{fmt.dateTime(item.created_at)}</span>
                  </li>
                ))}
              </ul>
            )}
          </Card>
        )}

        <div className="flex items-center gap-3 text-xs text-[var(--muted)]">
          <button
            type="button"
            className="rounded-lg border border-[var(--line)] px-3 py-1 disabled:opacity-40"
            disabled={offset === 0 || loading}
            onClick={() => setOffset(Math.max(0, offset - PAGE))}
          >
            {t("settings:securityLogs.prevPage")}
          </button>
          <span>
            {t("settings:securityLogs.pageInfo", {
              page: Math.floor(offset / PAGE) + 1,
              pages: Math.max(1, Math.ceil(total / PAGE)),
              total,
            })}
          </span>
          <button
            type="button"
            className="rounded-lg border border-[var(--line)] px-3 py-1 disabled:opacity-40"
            disabled={offset + PAGE >= total || loading}
            onClick={() => setOffset(offset + PAGE)}
          >
            {t("settings:securityLogs.nextPage")}
          </button>
        </div>
      </div>
    </main>
  );
}
