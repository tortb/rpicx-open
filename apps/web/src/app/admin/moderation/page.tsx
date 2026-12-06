"use client";

import { Check, Image as ImageIcon, ShieldAlert, ShieldCheck, X } from "lucide-react";
import Image from "next/image";
import { useEffect, useState } from "react";
import { PageHeader } from "@/components/page-header";
import { ErrorBar } from "@/components/admin/ErrorBar";
import { useToast } from "@/components/admin/Toast";
import { Skeleton } from "@/components/admin/Skeleton";
import { apiFetch } from "@/lib/auth";
import { ROUTES } from "@/lib/routes";
import { useI18n } from "@/lib/i18n/provider";

type ModerationStatus = "pending-review" | "approved" | "blocked";

type AuditItem = {
  from_status: ModerationStatus;
  to_status: ModerationStatus;
  provider: string;
  reason: string;
  created_at: string;
};

type ReviewItem = {
  id: string;
  original_name: string;
  media_type: "image" | "video" | "live_photo";
  moderation_status: ModerationStatus;
  mime_type: string;
  created_at: string;
  size_bytes: number;
  user?: { id: string; email: string; nickname: string };
  moderation_audits?: AuditItem[];
};
type QueueResponse = { items: ReviewItem[] };
type PreviewResponse = {
  asset: ReviewItem;
  metadata: { width?: number; height?: number; camera_make?: string; camera_model?: string; blurhash?: string } | null;
  preview_url: string;
  moderation_audits?: AuditItem[];
};
type StatsResponse = {
  total: number;
  pending_review: number;
  approved: number;
  blocked: number;
  latest_aliyun_audit_at: string;
};

// 审核提供方展示名
function providerLabels(t: ReturnType<typeof useI18n>["t"]): Record<string, string> {
  return {
    aliyun: t("admin:moderation.providerAliyun"),
    "aliyun-callback": t("admin:moderation.providerAliyunCallback"),
    admin: t("admin:moderation.providerAdmin"),
    "local-onnx": t("admin:moderation.providerLocalOnnx"),
  };
}

function providerLabel(t: ReturnType<typeof useI18n>["t"], provider: string): string {
  if (!provider) return t("admin:moderation.providerSystem");
  return providerLabels(t)[provider] ?? provider;
}

function isAliyunProvider(provider: string): boolean {
  return provider === "aliyun" || provider === "aliyun-callback";
}

// 解析审核理由：`labels=porn,terror confidence=0.9543` → { labels, confidence }
function parseReason(reason: string): { labels: string[]; confidence?: string; extra?: string } {
  if (!reason) return { labels: [] };
  const labelsMatch = reason.match(/labels=([^\s]+)/);
  const confidenceMatch = reason.match(/confidence=([^\s]+)/);
  const labels = labelsMatch ? labelsMatch[1].split(",").filter(Boolean) : [];
  const extra = labelsMatch || confidenceMatch ? reason.replace(/labels=[^\s]+\s?/, "").replace(/confidence=[^\s]+\s?/, "").trim() : reason;
  return { labels, confidence: confidenceMatch?.[1], extra };
}

function StatusBadge({ status }: { status: ModerationStatus }) {
  const { t } = useI18n();
  if (status === "approved") {
    return (
      <span className="inline-flex items-center gap-1 rounded-full bg-success/10 px-2 py-0.5 text-[11px] font-medium text-success">
        <ShieldCheck size={11} /> {t("admin:moderation.statusApproved")}
      </span>
    );
  }
  if (status === "blocked") {
    return (
      <span className="inline-flex items-center gap-1 rounded-full bg-error/10 px-2 py-0.5 text-[11px] font-medium text-error">
        <ShieldAlert size={11} /> {t("admin:moderation.statusBlocked")}
      </span>
    );
  }
  return (
    <span className="inline-flex items-center gap-1 rounded-full bg-warning/10 px-2 py-0.5 text-[11px] font-medium text-warning">
      <ShieldAlert size={11} /> {t("admin:moderation.statusPending")}
    </span>
  );
}

// 审核记录条目（含阿里云内容安全结果）
function AuditRow({ audit }: { audit: AuditItem }) {
  const { t } = useI18n();
  const { labels, confidence, extra } = parseReason(audit.reason);
  const aliyun = isAliyunProvider(audit.provider);
  return (
    <li className="relative rounded-xl border border-line bg-surface px-4 py-3">
      <div className="flex flex-wrap items-center gap-2">
        <span className={`inline-flex items-center gap-1.5 text-xs font-semibold ${aliyun ? "text-accent" : "text-foreground"}`}>
          <ShieldCheck size={13} />
          {providerLabel(t, audit.provider)}
        </span>
        <span className="text-[11px] text-muted">{new Date(audit.created_at).toLocaleString("zh-CN")}</span>
        <div className="ml-auto">
          <StatusBadge status={audit.to_status} />
        </div>
      </div>
      {aliyun && (
        <div className="mt-2 flex flex-wrap items-center gap-2">
          {labels.length > 0 && (
            <span className="text-xs text-muted">{t("admin:moderation.riskLabels")}</span>
          )}
          {labels.map((label) => (
            <span key={label} className="rounded-full bg-accent/10 px-2 py-0.5 text-[11px] font-medium text-accent">
              {label}
            </span>
          ))}
          {confidence && <span className="text-[11px] text-muted">{t("admin:moderation.confidence", { n: confidence })}</span>}
        </div>
      )}
      {extra && !labels.length && <p className="mt-1.5 break-all text-xs text-muted">{audit.reason}</p>}
    </li>
  );
}

function AuditTrail({ audits }: { audits?: AuditItem[] }) {
  const { t } = useI18n();
  if (!audits || audits.length === 0) {
    return (
      <p className="rounded-xl border border-dashed border-line px-4 py-3 text-sm text-muted">
        {t("admin:moderation.emptyAudits")}
      </p>
    );
  }
  return (
    <ul className="space-y-2">
      {audits.map((audit, i) => (
        <AuditRow key={`${audit.created_at}-${i}`} audit={audit} />
      ))}
    </ul>
  );
}

export default function ModerationPage() {
  const { t } = useI18n();
  const { success, error: toastError } = useToast();
  const [items, setItems] = useState<ReviewItem[]>([]);
  const [selected, setSelected] = useState<ReviewItem | null>(null);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [preview, setPreview] = useState<PreviewResponse | null>(null);
  const [filter, setFilter] = useState<"" | ModerationStatus>("pending-review");
  const [stats, setStats] = useState<StatsResponse | null>(null);

  // 加载审核状态概览（与阿里云机器审核结果同步）
  useEffect(() => {
    (async () => {
      try {
        const data = await apiFetch<StatsResponse>("/admin/moderation/stats", { cache: "no-store" });
        setStats(data);
      } catch {
        // 统计接口不可用时静默忽略，不影响主列表
      }
    })();
  }, []);

  const load = async (status: "" | ModerationStatus = filter) => {
    setLoading(true);
    setError("");
    try {
      const qs = status ? `?limit=100&status=${encodeURIComponent(status)}` : "?limit=100";
      const data = await apiFetch<QueueResponse>(`/admin/moderation${qs}`, { cache: "no-store" });
      setItems(data.items);
      setSelected((current) => data.items.find((item) => item.id === current?.id) ?? data.items[0] ?? null);
    } catch (err) {
      setError(err instanceof Error ? err.message : t("admin:moderation.errQueue"));
    } finally {
      setLoading(false);
    }
  };
  useEffect(() => {
    (async () => {
      setLoading(true);
      setError("");
      try {
        const data = await apiFetch<QueueResponse>("/admin/moderation?limit=100&status=pending-review", { cache: "no-store" });
        setItems(data.items);
        setSelected((current) => data.items.find((item) => item.id === current?.id) ?? data.items[0] ?? null);
      } catch (err) {
        setError(err instanceof Error ? err.message : t("admin:moderation.errQueue"));
      } finally {
        setLoading(false);
      }
    })();
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    (async () => {
      if (!selected) {
        setPreview(null);
        return;
      }
      try {
        const data = await apiFetch<PreviewResponse>(`/admin/moderation/${selected.id}`, { cache: "no-store" });
        setPreview(data);
      } catch {
        setPreview(null);
      }
    })();
  }, [selected]);

  async function update(status: "approved" | "blocked") {
    if (!selected) return;
    setBusy(true);
    setError("");
    try {
      await apiFetch(`/admin/moderation/${selected.id}`, {
        method: "POST",
        body: JSON.stringify({
          status,
          reason: status === "approved" ? "管理员审核通过" : "管理员拒绝并封禁",
        }),
      });
      success(status === "approved" ? t("admin:moderation.doneApproved") : t("admin:moderation.doneRejected"));
      await load();
    } catch (err) {
      toastError(err instanceof Error ? err.message : t("admin:moderation.errOp"));
    } finally {
      setBusy(false);
    }
  }

  const visible = items;
  const audits = preview?.moderation_audits ?? selected?.moderation_audits;
  // 最近的阿里云机器审核结论（用于列表项展示）
  const lastAliyunDecision = (item: ReviewItem) => {
    const aliyunAudits = (item.moderation_audits ?? []).filter((a) => isAliyunProvider(a.provider));
    return aliyunAudits[aliyunAudits.length - 1];
  };

  const tabs: { key: "" | ModerationStatus; label: string }[] = [
    { key: "pending-review", label: t("admin:moderation.tabPending") },
    { key: "approved", label: t("admin:moderation.tabApproved") },
    { key: "blocked", label: t("admin:moderation.tabBlocked") },
    { key: "", label: t("admin:moderation.tabAll") },
  ];

  return (
    <div>
      <PageHeader
        title={t("admin:moderation.title")}
        description={t("admin:moderation.desc")}
        breadcrumbs={[{ label: t("admin:dash.title"), href: ROUTES.admin.dashboard }, { label: t("admin:moderation.title") }]}
      />
      {error && (
        <div className="mb-4">
          <ErrorBar message={error} onRetry={() => void load()} />
        </div>
      )}

      {/* 审核概览：与阿里云机器审核结果同步 */}
      {stats && (
        <div className="mb-4 grid grid-cols-2 gap-3 sm:grid-cols-4">
          {[
            { label: t("admin:moderation.tabPending"), value: stats.pending_review, cls: "text-warning", icon: <ShieldAlert size={15} /> },
            { label: t("admin:moderation.tabApproved"), value: stats.approved, cls: "text-success", icon: <ShieldCheck size={15} /> },
            { label: t("admin:moderation.tabBlocked"), value: stats.blocked, cls: "text-error", icon: <X size={15} /> },
            {
              label: t("admin:moderation.statLatestAliyun"),
              value: stats.latest_aliyun_audit_at
                ? new Date(stats.latest_aliyun_audit_at).toLocaleString("zh-CN")
                : t("admin:moderation.statNoRecords"),
              cls: "text-muted",
              icon: <ShieldCheck size={15} className="text-accent" />,
              small: true,
            },
          ].map((card) => (
            <div key={card.label} className="rounded-2xl border border-line bg-surface-raised p-4">
              <div className="flex items-center gap-1.5 text-xs text-muted">
                {card.icon}
                <span>{card.label}</span>
              </div>
              <p className={`mt-1.5 text-lg font-semibold ${card.small ? "text-[13px] font-medium leading-6" : ""} ${card.cls}`}>
                {card.value}
              </p>
            </div>
          ))}
        </div>
      )}
      <div className="grid min-h-[560px] overflow-hidden rounded-2xl border border-line bg-surface-raised lg:grid-cols-[360px_1fr]">
        {/* min-w-0 是这两列的关键：网格轨道默认 min-width:auto，一个不带空格的长文件名
            就会把右列撑到比视口还宽，而外层 overflow-hidden 会把右对齐的「审核通过 /
            拒绝封禁」直接裁掉，管理员反而点不到自己最需要的按钮（Spec 17 实测）。 */}
        <aside className="min-w-0 border-b border-line p-3 lg:border-b-0 lg:border-r">
          <div className="flex flex-wrap items-center gap-1 px-1 py-2">
            {tabs.map((tab) => (
              <button
                key={tab.key || "all"}
                onClick={() => { setFilter(tab.key); void load(tab.key); }}
                className={`rounded-full px-3 py-1 text-xs font-medium transition ${
                  filter === tab.key ? "bg-accent text-white" : "bg-surface text-muted hover:text-foreground"
                }`}
              >
                {tab.label}
              </button>
            ))}
            <span className="ml-auto rounded-full bg-warning/10 px-2 py-0.5 text-xs text-warning">
              {t("admin:moderation.nItems", { n: visible.length })}
            </span>
          </div>
          {loading ? (
            <div className="space-y-2 px-1 py-1">
              {Array.from({ length: 5 }).map((_, i) => (
                <Skeleton key={i} className="h-14 w-full rounded-2xl" />
              ))}
            </div>
          ) : (
            visible.map((item) => {
              const aliyun = lastAliyunDecision(item);
              return (
                <button
                  key={item.id}
                  onClick={() => setSelected(item)}
                  className={`mb-1 w-full rounded-2xl p-3 text-left transition ${
                    item.id === selected?.id ? "bg-accent-soft" : "hover:bg-surface"
                  }`}
                >
                  <div className="flex items-center gap-3">
                    <div className="flex h-11 w-11 items-center justify-center rounded-xl bg-surface text-muted">
                      <ImageIcon size={19} />
                    </div>
                    <div className="min-w-0 flex-1">
                      <p className="truncate text-sm font-medium">{item.original_name}</p>
                      <p className="mt-1 text-xs text-muted">{new Date(item.created_at).toLocaleString()}</p>
                      {item.user && <p className="mt-0.5 truncate text-xs text-muted">{item.user.email}</p>}
                      {aliyun && (
                        <p className="mt-0.5 flex items-center gap-1 text-[11px] text-accent">
                          <ShieldCheck size={11} />
                          {t("admin:moderation.aliyunPrefix")}{aliyun.to_status === "approved" ? t("admin:moderation.statusApproved") : aliyun.to_status === "blocked" ? t("admin:moderation.statusBlocked") : t("admin:moderation.statusPending")}
                        </p>
                      )}
                    </div>
                    {aliyun?.to_status === "blocked" ? (
                      <span className="h-2 w-2 rounded-full bg-error" />
                    ) : (
                      <span className="h-2 w-2 rounded-full bg-warning" />
                    )}
                  </div>
                </button>
              );
            })
          )}
          {!loading && visible.length === 0 && (
            <p className="px-3 py-4 text-sm text-muted">{t("admin:moderation.emptyQueue")}</p>
          )}
        </aside>
        <section className="flex min-w-0 flex-col p-6 sm:p-10">
          {selected ? (
            <>
              <div className="flex items-start justify-between gap-3">
                <div className="min-w-0">
                  <span className="inline-flex items-center gap-2 text-sm text-warning">
                    <ShieldAlert size={16} /> {t("admin:moderation.needReview")}
                  </span>
                  <h2 className="mt-4 break-words text-2xl font-semibold tracking-[-0.03em]">{selected.original_name}</h2>
                  <p className="mt-2 break-words text-sm text-muted">
                    {selected.mime_type} · {(selected.size_bytes / 1024).toFixed(1)} KB
                  </p>
                  {selected.user && (
                    <p className="mt-2 break-words text-sm text-muted">
                      {t("admin:moderation.uploader", { email: selected.user.email, nickname: selected.user.nickname || t("admin:moderation.nicknameEmpty") })}
                    </p>
                  )}
                </div>
                <div className="flex shrink-0 flex-col items-end gap-2">
                  <span className="rounded-full border border-line px-3 py-1.5 text-xs text-muted">
                    {selected.media_type.toUpperCase()}
                  </span>
                  <StatusBadge status={selected.moderation_status} />
                </div>
              </div>
              <div className="my-10 flex min-h-0 flex-1 items-center justify-center overflow-hidden rounded-2xl bg-surface">
                {preview?.preview_url ? (
                  selected.media_type === "video" ? (
                    <video controls preload="metadata" className="max-h-[360px] max-w-full" src={preview.preview_url} />
                  ) : (
                    <a href={preview.preview_url} target="_blank" rel="noreferrer">
                      <Image
                        src={preview.preview_url}
                        alt={selected.original_name}
                        width={960}
                        height={640}
                        unoptimized
                        className="max-h-[360px] max-w-full object-contain"
                      />
                    </a>
                  )
                ) : (
                  <div className="text-center text-muted">
                    <ImageIcon size={42} strokeWidth={1.3} className="mx-auto mb-4" />
                    <p className="text-sm">{t("admin:moderation.previewLoading")}</p>
                  </div>
                )}
              </div>

              <div className="rounded-2xl border border-line bg-surface p-4">
                <h3 className="mb-3 flex items-center gap-2 text-sm font-semibold">
                  <ShieldCheck size={15} className="text-accent" />
                  {t("admin:moderation.auditsTitle")}
                </h3>
                <AuditTrail audits={audits} />
              </div>

              <div className="mt-6 flex flex-wrap items-center justify-between gap-3 border-t border-line pt-6">
                <p className="min-w-0 flex-1 break-words text-xs text-muted">{t("admin:moderation.actionHint")}</p>
                {/* 两个处置按钮必须在任何宽度下都点得到：允许换行但绝不收缩，
                    否则长文件名/窄视口会把「审核通过」挤出可视区。 */}
                <div className="flex shrink-0 flex-wrap justify-end gap-2">
                  <button
                    data-testid="moderation-reject"
                    disabled={busy}
                    onClick={() => void update("blocked")}
                    className="inline-flex h-11 shrink-0 items-center gap-2 whitespace-nowrap rounded-full border border-error/30 px-4 text-sm text-error transition hover:bg-error/10 disabled:opacity-50"
                  >
                    <X size={16} /> {t("admin:moderation.btnReject")}
                  </button>
                  <button
                    data-testid="moderation-approve"
                    disabled={busy}
                    onClick={() => void update("approved")}
                    className="inline-flex h-11 shrink-0 items-center gap-2 whitespace-nowrap rounded-full bg-accent px-5 text-sm font-semibold text-white transition hover:brightness-105 disabled:opacity-50"
                  >
                    <Check size={16} /> {t("admin:moderation.btnApprove")}
                  </button>
                </div>
              </div>
            </>
          ) : (
            <div className="flex flex-1 items-center justify-center text-sm text-muted">{t("admin:moderation.selectItem")}</div>
          )}
        </section>
      </div>
    </div>
  );
}
