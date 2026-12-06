"use client";

import { useEffect, useMemo, useState } from "react";
import { Ban, Check, HardDrive, KeyRound, LogOut, Mail, Shield, X } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { DataTable, type Column } from "@/components/admin/DataTable";
import { ErrorBar } from "@/components/admin/ErrorBar";
import { ConfirmDialog } from "@/components/admin/ConfirmDialog";
import Dialog from "@/components/dialog";
import { Tooltip } from "@/components/admin/Tooltip";
import { useToast } from "@/components/admin/Toast";
import { fetchUsers, adminUserAction, type AdminUser } from "@/lib/admin-api";
import { ROUTES } from "@/lib/routes";
import { useI18n } from "@/lib/i18n/provider";

type Pending = { user: AdminUser; act: "ban" | "unban" | "logout" | "force-password-reset"; reason?: string } | null;

export default function AdminUsersPage() {
  const { t } = useI18n();
  const { success, error: toastError } = useToast();
  const [users, setUsers] = useState<AdminUser[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [query, setQuery] = useState("");
  const [pending, setPending] = useState<Pending>(null);
  const [banTarget, setBanTarget] = useState<Pending>(null);
  const [banReason, setBanReason] = useState("");
  const [busy, setBusy] = useState(false);

  // Email dialog
  const [emailTarget, setEmailTarget] = useState<AdminUser | null>(null);
  const [emailInput, setEmailInput] = useState("");

  // Quota dialog
  const [quotaTarget, setQuotaTarget] = useState<AdminUser | null>(null);
  const [quotaInput, setQuotaInput] = useState("");

  useEffect(() => {
    (async () => {
      setLoading(true);
      setError(null);
      try {
        const r = await fetchUsers(undefined);
        setUsers(r.items);
      } catch (e) {
        setError((e as Error).message);
      } finally {
        setLoading(false);
      }
    })();
  }, []);

  async function reload() {
    setLoading(true);
    setError(null);
    try {
      const r = await fetchUsers(undefined);
      setUsers(r.items);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setLoading(false);
    }
  }

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return users;
    return users.filter(
      (u) => u.email.toLowerCase().includes(q) || (u.nickname ?? "").toLowerCase().includes(q),
    );
  }, [users, query]);

  const confirm = async () => {
    if (!pending) return;
    setBusy(true);
    try {
      const body = pending.act === "ban" ? { reason: pending.reason } : undefined;
      await adminUserAction(pending.user.id, pending.act, body);
      success(pending.act === "ban" ? t("admin:users.doneBan") : pending.act === "unban" ? t("admin:users.doneUnban") : pending.act === "logout" ? t("admin:users.doneLogout") : t("admin:users.doneReset"));
      setPending(null);
      await reload();
    } catch (e) {
      toastError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  async function submitEmail() {
    if (!emailTarget || !emailInput.trim()) return;
    setBusy(true);
    try {
      await adminUserAction(emailTarget.id, "email", { email: emailInput.trim() });
      success(t("admin:users.doneEmail"));
      setEmailTarget(null);
      setEmailInput("");
      await reload();
    } catch (e) {
      toastError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  async function submitQuota() {
    if (!quotaTarget || !quotaInput.trim()) return;
    const bytes = parseInt(quotaInput, 10);
    if (isNaN(bytes) || bytes < 0) {
      toastError(t("admin:users.errBytes"));
      return;
    }
    setBusy(true);
    try {
      await adminUserAction(quotaTarget.id, "storage-quota", { quota_bytes: bytes });
      success(t("admin:users.doneQuota"));
      setQuotaTarget(null);
      setQuotaInput("");
      await reload();
    } catch (e) {
      toastError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  function fmtDate(s: string) {
    if (!s) return "—";
    const d = new Date(s);
    return d.toLocaleDateString("zh-CN", { year: "numeric", month: "2-digit", day: "2-digit" });
  }

  const columns: Column<AdminUser>[] = [
    { key: "email", header: t("admin:users.colEmail"), render: (u) => <span className="font-medium">{u.email}</span> },
    { key: "nickname", header: t("admin:users.colNickname"), render: (u) => <span className="text-muted">{u.nickname || "—"}</span> },
    { key: "role", header: t("admin:users.colRole"), render: (u) => <span className="text-xs text-muted">{u.role}</span> },
    { key: "created_at", header: t("admin:users.colRegistered"), render: (u) => <span className="text-xs text-muted">{fmtDate(u.created_at)}</span> },
    { key: "register_ip", header: t("admin:users.colRegisterIp"), headerHint: t("admin:users.registerIpHint"), render: (u) => <span className="text-xs text-muted">{u.register_ip || "—"}</span> },
    {
      key: "storage",
      header: t("admin:users.colUsage"),
      render: (u) => (
        <span className="text-xs text-muted">{(u.storage_used_bytes / 1024 / 1024).toFixed(1)} MB</span>
      ),
    },
    {
      key: "status",
      header: t("admin:users.colStatus"),
      render: (u) =>
        u.banned_at ? (
          <span className="text-xs text-error">{t("admin:users.banned")}</span>
        ) : (
          <span className="text-xs text-success">{t("admin:users.active")}</span>
        ),
    },
    {
      key: "actions",
      header: t("admin:users.colActions"),
      render: (u) => (
        <div className="flex flex-wrap gap-1">
          <Tooltip label={t("admin:users.actEmail")}>
            <button
              onClick={() => { setEmailTarget(u); setEmailInput(""); }}
              className="rounded-lg p-1.5 text-muted transition-colors hover:bg-accent/10 hover:text-accent"
            >
              <Mail size={15} />
            </button>
          </Tooltip>
          <Tooltip label={t("admin:users.actReset")}>
            <button
              onClick={() => setPending({ user: u, act: "force-password-reset" })}
              className="rounded-lg p-1.5 text-muted transition-colors hover:bg-accent/10 hover:text-accent"
            >
              <KeyRound size={15} />
            </button>
          </Tooltip>
          <Tooltip label={t("admin:users.actQuota")}>
            <button
              onClick={() => { setQuotaTarget(u); setQuotaInput(""); }}
              className="rounded-lg p-1.5 text-muted transition-colors hover:bg-accent/10 hover:text-accent"
            >
              <HardDrive size={15} />
            </button>
          </Tooltip>
          {u.banned_at ? (
            <Tooltip label={t("admin:users.actUnban")}>
              <button
                onClick={() => setPending({ user: u, act: "unban" })}
                className="rounded-lg p-1.5 text-muted transition-colors hover:bg-success/10 hover:text-success"
              >
                <Shield size={15} />
              </button>
            </Tooltip>
          ) : (
            <Tooltip label={t("admin:users.actBan")}>
              <button
                onClick={() => { setBanTarget({ user: u, act: "ban" }); setBanReason(""); }}
                className="rounded-lg p-1.5 text-muted transition-colors hover:bg-error/10 hover:text-error"
              >
                <Ban size={15} />
              </button>
            </Tooltip>
          )}
          <Tooltip label={t("admin:users.actLogout")}>
            <button
              onClick={() => setPending({ user: u, act: "logout" })}
              className="rounded-lg p-1.5 text-muted transition-colors hover:bg-error/10 hover:text-error"
            >
              <LogOut size={15} />
            </button>
          </Tooltip>
          {u.deactivate_status === "pending_review" && (
            <>
              <Tooltip label={t("admin:users.actApproveDel")}>
                <button
                  onClick={async () => {
                    try { await adminUserAction(u.id, "deactivate/approve"); success(t("admin:users.doneApprove")); await reload(); }
                    catch (e) { toastError((e as Error).message); }
                  }}
                  className="rounded-lg p-1.5 text-muted transition-colors hover:bg-success/10 hover:text-success"
                >
                  <Check size={15} />
                </button>
              </Tooltip>
              <Tooltip label={t("admin:users.actRejectDel")}>
                <button
                  onClick={async () => {
                    try { await adminUserAction(u.id, "deactivate/reject"); success(t("admin:users.doneReject")); await reload(); }
                    catch (e) { toastError((e as Error).message); }
                  }}
                  className="rounded-lg p-1.5 text-muted transition-colors hover:bg-error/10 hover:text-error"
                >
                  <X size={15} />
                </button>
              </Tooltip>
            </>
          )}
        </div>
      ),
    },
  ];

  return (
    <div>
      <PageHeader
        title={t("admin:users.title")}
        description={t("admin:users.desc")}
        breadcrumbs={[{ label: t("admin:dash.title"), href: ROUTES.admin.dashboard }, { label: t("admin:users.title") }]}
      />
      {error && (
        <div className="mb-4">
          <ErrorBar message={error} onRetry={reload} />
        </div>
      )}
      <DataTable
        columns={columns}
        rows={filtered}
        rowKey={(u) => u.id}
        loading={loading}
        searchable
        searchPlaceholder={t("admin:users.search")}
        onSearch={setQuery}
        pagination
        empty={{ title: t("admin:users.emptyTitle"), description: t("admin:users.emptyDesc") }}
      />
      <ConfirmDialog
        open={pending !== null}
        title={
          pending?.act === "ban" ? t("admin:users.banTitle")
          : pending?.act === "unban" ? t("admin:users.unbanTitle")
          : pending?.act === "force-password-reset" ? t("admin:users.actReset")
          : t("admin:users.actLogout")
        }
        description={
          pending
            ? pending.act === "force-password-reset"
              ? t("admin:users.resetMsg", { email: pending.user.email })
              : t("admin:users.confirmActMsg", { email: pending.user.email, act: pending.act === "ban" ? t("admin:users.actBan") : pending.act === "unban" ? t("admin:users.actUnban") : t("admin:users.actLogout") })
            : null
        }
        danger={pending?.act !== "unban"}
        busy={busy}
        confirmText={t("common.confirm")}
        onConfirm={confirm}
        onCancel={() => setPending(null)}
      />

      <Dialog
        open={banTarget !== null}
        title={t("admin:users.banTitle")}
        message={t("admin:users.banMsg", { email: banTarget?.user.email ?? "" })}
        confirmLabel={t("admin:users.actBan")}
        onConfirm={() => { if (banTarget) setPending({ ...banTarget, reason: banReason }); setBanTarget(null); }}
        onCancel={() => setBanTarget(null)}
      >
        <input
          type="text"
          value={banReason}
          onChange={(e) => setBanReason(e.target.value)}
          onKeyDown={(e) => { if (e.key === "Enter" && banTarget) { setPending({ ...banTarget, reason: banReason }); setBanTarget(null); } }}
          placeholder={t("admin:users.banPlaceholder")}
          autoFocus
          className="w-full rounded-xl border border-line bg-surface px-4 py-2.5 text-sm outline-none focus:border-accent"
        />
      </Dialog>

      {/* Email dialog */}
      <Dialog
        open={emailTarget !== null}
        title={t("admin:users.emailTitle")}
        message={t("admin:users.emailMsg", { email: emailTarget?.email ?? "" })}
        confirmLabel={t("common.confirm")}
        onConfirm={submitEmail}
        onCancel={() => { setEmailTarget(null); setEmailInput(""); }}
      >
        <input
          type="email"
          value={emailInput}
          onChange={(e) => setEmailInput(e.target.value)}
          onKeyDown={(e) => { if (e.key === "Enter") submitEmail(); }}
          placeholder={t("admin:users.emailPlaceholder")}
          autoFocus
          className="w-full rounded-xl border border-line bg-surface px-4 py-2.5 text-sm outline-none focus:border-accent"
        />
      </Dialog>

      {/* Quota dialog */}
      <Dialog
        open={quotaTarget !== null}
        title={t("admin:users.quotaTitle")}
        message={t("admin:users.quotaMsg", { email: quotaTarget?.email ?? "" })}
        confirmLabel={t("common.confirm")}
        onConfirm={submitQuota}
        onCancel={() => { setQuotaTarget(null); setQuotaInput(""); }}
      >
        <input
          type="number"
          value={quotaInput}
          onChange={(e) => setQuotaInput(e.target.value)}
          onKeyDown={(e) => { if (e.key === "Enter") submitQuota(); }}
          placeholder={t("admin:users.quotaPlaceholder")}
          autoFocus
          className="w-full rounded-xl border border-line bg-surface px-4 py-2.5 text-sm outline-none focus:border-accent"
        />
      </Dialog>
    </div>
  );
}
