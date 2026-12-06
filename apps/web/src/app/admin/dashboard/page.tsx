"use client";

import { ArrowRight, Database, HardDrive, Key, Mail, Server, Settings, ShieldAlert, Users } from "lucide-react";
import Link from "next/link";
import { ReactNode, useEffect, useState } from "react";
import { ErrorBar } from "@/components/admin/ErrorBar";
import { PageHeader } from "@/components/page-header";
import { SkeletonCard } from "@/components/admin/Skeleton";
import { fetchAdminStats, type AdminStats } from "@/lib/admin-api";
import { ROUTES } from "@/lib/routes";
import { useI18n } from "@/lib/i18n/provider";

type T = (key: string, opts?: Record<string, unknown>) => string;

function formatGB(bytes: number): string {
  return (bytes / 1024 / 1024 / 1024).toFixed(2);
}
function timeAgo(iso: string, t: T): string {
  const diff = Date.now() - new Date(iso).getTime();
  const m = Math.floor(diff / 60000);
  if (m < 1) return t("admin:dash.justNow");
  if (m < 60) return t("admin:dash.minutesAgo", { n: m });
  const h = Math.floor(m / 60);
  if (h < 24) return t("admin:dash.hoursAgo", { n: h });
  return t("admin:dash.daysAgo", { n: Math.floor(h / 24) });
}

function KpiCard({
  label,
  value,
  hint,
  href,
}: {
  label: string;
  value: ReactNode;
  hint?: string;
  href?: string;
}) {
  const body = (
    <div className="h-full rounded-xl border border-line bg-surface-raised p-5 transition-colors">
      <p className="text-[13px] text-muted">{label}</p>
      <p className="mt-2 text-[26px] font-semibold tracking-[-0.02em] text-foreground">{value}</p>
      {hint && <p className="mt-1 text-[12px] text-muted">{hint}</p>}
    </div>
  );
  return href ? (
    <Link href={href} className="block rounded-xl outline-none focus-visible:ring-2 focus-visible:ring-accent">
      {body}
    </Link>
  ) : (
    body
  );
}

function StatusDot({ ok }: { ok: boolean }) {
  const { t } = useI18n();
  return (
    <span
      className={`inline-block h-2.5 w-2.5 rounded-full ${ok ? "bg-success" : "bg-error"}`}
      aria-label={ok ? t("admin:dash.ok") : t("admin:dash.bad")}
    />
  );
}

export default function DashboardPage() {
  const { t, locale } = useI18n();
  const [stats, setStats] = useState<AdminStats | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const load = () => {
    setLoading(true);
    setError(null);
    fetchAdminStats()
      .then(setStats)
      .catch((e: Error) => setError(e.message))
      .finally(() => setLoading(false));
  };

  useEffect(() => {
    (async () => {
      setLoading(true);
      setError(null);
      try {
        const stats = await fetchAdminStats();
        setStats(stats);
      } catch (e) {
        setError((e as Error).message);
      } finally {
        setLoading(false);
      }
    })();
  }, []);

  const needsMfa = !!error && error.includes("MFA enrollment is required");

  return (
    <div>
      <PageHeader
        breadcrumbs={[{ label: t("admin:dash.title") }]}
        title={t("admin:dash.title")}
        description={t("admin:dash.desc")}
        actions={
          <button
            type="button"
            onClick={load}
            className="rounded-lg border border-line px-3 py-2 text-[13px] font-medium text-foreground transition-colors hover:bg-surface"
          >
            {t("admin:dash.refresh")}
          </button>
        }
      />

      {error && (
        <div className="mb-6">
          <ErrorBar
            message={error}
            onRetry={load}
            action={
              needsMfa ? (
                <Link href={ROUTES.admin.mfa} className="rounded-md bg-accent px-2 py-1 font-medium text-white hover:bg-accent/90">
                  {t("admin:dash.mfaPrompt")}
                </Link>
              ) : undefined
            }
          />
        </div>
      )}

      {loading && (
        <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
          {Array.from({ length: 8 }).map((_, i) => (
            <SkeletonCard key={i} />
          ))}
        </div>
      )}

      {!loading && stats && (
        <>
          {/* KPI */}
          <section className="grid grid-cols-2 gap-4 lg:grid-cols-4">
            <KpiCard label={t("admin:dash.totalUsers")} value={stats.users.total.toLocaleString(locale)} />
            <KpiCard label={t("admin:dash.newToday")} value={stats.users.new_today.toLocaleString(locale)} />
            <KpiCard
              label={t("admin:dash.pendingModeration")}
              value={stats.moderation.pending.toLocaleString(locale)}
              href={ROUTES.admin.moderation}
            />
            <KpiCard
              label={t("admin:dash.storageUsed")}
              value={`${formatGB(stats.storage.used_bytes)} GB`}
              hint={t("admin:dash.quotaHint", { value: formatGB(stats.storage.quota_bytes) })}
            />
                        <KpiCard
              label={t("admin:dash.mfaRate")}
              value={
                stats.security.admin_total > 0
                  ? `${Math.round((stats.security.mfa_enabled_admins / stats.security.admin_total) * 100)}%`
                  : "—"
              }
              hint={t("admin:dash.adminMfaHint", { enabled: stats.security.mfa_enabled_admins, total: stats.security.admin_total })}
            />
          </section>

          {/* 快捷入口卡片 */}
          <section className="mt-8">
            <h2 className="mb-3 text-[15px] font-semibold text-foreground">{t("admin:dash.quickLinks")}</h2>
            <div className="grid grid-cols-2 gap-4">
              {[
                { href: ROUTES.admin.users, label: t("admin:users.title"), icon: Users, desc: t("admin:dash.qUsersDesc") },
                { href: ROUTES.admin.systemConfigs, label: t("admin:dash.qSystem"), icon: Settings, desc: t("admin:dash.qSystemDesc") },
                { href: ROUTES.admin.storageConfigs, label: t("admin:dash.qStorage"), icon: HardDrive, desc: t("admin:dash.qStorageDesc") },
                { href: ROUTES.admin.oauthConfigs, label: t("admin:dash.qOauth"), icon: Key, desc: t("admin:dash.qOauthDesc") },
                { href: ROUTES.admin.loginConfig, label: t("admin:dash.qMail"), icon: Mail, desc: t("admin:dash.qMailDesc") },
                { href: ROUTES.admin.auditLogs, label: t("admin:dash.qAudit"), icon: ShieldAlert, desc: t("admin:dash.qAuditDesc") },
              ].map((q) => (
                <Link
                  key={q.href}
                  href={q.href}
                  className="group flex items-center justify-between rounded-xl border border-line bg-surface-raised p-4 transition-colors hover:border-accent/40"
                >
                  <div className="min-w-0">
                    <p className="flex items-center gap-2 text-[14px] font-medium text-foreground">
                      <q.icon className="h-4 w-4 text-accent" />
                      {q.label}
                    </p>
                    <p className="mt-1 truncate text-[12px] text-muted">{q.desc}</p>
                  </div>
                  <ArrowRight className="h-4 w-4 shrink-0 text-muted transition-transform group-hover:translate-x-0.5" />
                </Link>
              ))}
            </div>
          </section>

          {/* 最近注册 + 安全/系统 */}
          <section className="mt-8 grid grid-cols-1 gap-4 lg:grid-cols-3">
            {stats.recent_users && stats.recent_users.length > 0 && (
              <div className="rounded-xl border border-line bg-surface-raised p-5 lg:col-span-2">
                <div className="flex items-center justify-between">
                  <h3 className="text-[15px] font-semibold text-foreground">{t("admin:dash.recentSignups")}</h3>
                  <Link href={ROUTES.admin.users} className="text-[12px] text-accent hover:underline">
                    {t("admin:dash.viewAll")}
                  </Link>
                </div>
                <ul className="mt-3 divide-y divide-line">
                  {stats.recent_users.slice(0, 5).map((u) => (
                    <li key={u.id} className="flex items-center justify-between py-2.5">
                      <div className="min-w-0">
                        <p className="truncate text-[13px] text-foreground">{u.nickname || u.email}</p>
                        <p className="truncate text-[12px] text-muted">{u.email}</p>
                      </div>
                      <span className="ml-3 shrink-0 text-[12px] text-muted">{timeAgo(u.created_at, t)}</span>
                    </li>
                  ))}
                </ul>
              </div>
            )}

            <div className={`space-y-4${(!stats.recent_users || stats.recent_users.length === 0) ? " lg:col-span-3 lg:mx-auto lg:max-w-sm" : ""}`}>
              <div className="rounded-xl border border-line bg-surface-raised p-5">
                <h3 className="text-[15px] font-semibold text-foreground">{t("admin:dash.securityOverview")}</h3>
                <div className="mt-3 space-y-3 text-[13px]">
                  <div className="flex items-center justify-between">
                    <span className="text-muted">{t("admin:dash.adminMfaEnabled")}</span>
                    <span className="text-foreground">
                      {stats.security.mfa_enabled_admins}/{stats.security.admin_total}
                    </span>
                  </div>
                  <div className="flex items-center justify-between">
                    <span className="text-muted">{t("admin:dash.adminWithoutMfa")}</span>
                    <span className={stats.security.mfa_enrollment_required > 0 ? "font-medium text-warning" : "text-foreground"}>
                      {stats.security.mfa_enrollment_required}
                    </span>
                  </div>
                  <div className="flex items-center justify-between">
                    <span className="text-muted">{t("admin:dash.loginSignals")}</span>
                    <span className={stats.security.anomalies_24h > 0 ? "font-medium text-error" : "text-foreground"}>
                      {stats.security.anomalies_24h}
                    </span>
                  </div>
                  {stats.security.mfa_enrollment_required > 0 && (
                    <Link
                      href={ROUTES.admin.mfa}
                      className="block rounded-lg bg-accent-soft px-3 py-2 text-center text-[13px] font-medium text-accent hover:bg-accent/15"
                    >
                      {t("admin:dash.bindMfaNow")}
                    </Link>
                  )}
                </div>
              </div>

              <div className="rounded-xl border border-line bg-surface-raised p-5">
                <h3 className="text-[15px] font-semibold text-foreground">{t("admin:dash.systemStatus")}</h3>
                <div className="mt-3 space-y-2.5 text-[13px]">
                  <div className="flex items-center justify-between">
                    <span className="flex items-center gap-2 text-muted">
                      <Server className="h-4 w-4" /> {t("admin:dash.apiService")}
                    </span>
                    <span className="flex items-center gap-2 text-foreground">
                      <StatusDot ok={stats.system.api === "up"} /> {stats.system.api === "up" ? t("admin:dash.ok") : t("admin:dash.bad")}
                    </span>
                  </div>
                  <div className="flex items-center justify-between">
                    <span className="flex items-center gap-2 text-muted">
                      <Database className="h-4 w-4" /> {t("admin:dash.database")}
                    </span>
                    <span className="flex items-center gap-2 text-foreground">
                      <StatusDot ok={stats.system.database === "up"} /> {stats.system.database === "up" ? t("admin:dash.ok") : t("admin:dash.bad")}
                    </span>
                  </div>
                  <div className="flex items-center justify-between">
                    <span className="flex items-center gap-2 text-muted">
                      <Database className="h-4 w-4" /> Redis
                    </span>
                    <span className="flex items-center gap-2 text-foreground">
                      <StatusDot ok={stats.system.redis === "up"} /> {stats.system.redis === "up" ? t("admin:dash.ok") : t("admin:dash.bad")}
                    </span>
                  </div>
                  <p className="pt-1 text-[12px] text-muted">{t("admin:dash.version", { value: stats.system.version })}</p>
                </div>
              </div>
            </div>
          </section>
        </>
      )}

      {!loading && !stats && !error && (
        <div className="rounded-xl border border-line bg-surface-raised p-8 text-center">
          <p className="text-[14px] text-muted">{t("admin:dash.noData")}</p>
        </div>
      )}
    </div>
  );
}
