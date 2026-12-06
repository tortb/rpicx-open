"use client";

import { useEffect, useState } from "react";
import { fieldInputCls as inputCls } from "@/components/ui/field";
import { Select } from "@/components/ui/select";
import { Copy, Key, LoaderCircle, Plus, Trash2 } from "lucide-react";
import { ErrorBar } from "@/components/admin/ErrorBar";
import { Skeleton } from "@/components/admin/Skeleton";
import { EmptyState } from "@/components/admin/EmptyState";
import { ConfirmDialog } from "@/components/admin/ConfirmDialog";
import { useToast } from "@/components/admin/Toast";
import {
  fetchAPIKeys, createAPIKey, revokeAPIKey, type ProjectAPIKey,
} from "@/lib/console-api";
import { useI18n } from "@/lib/i18n/provider";


export default function ProjectAPIKeysPage({ params }: { params: Promise<{ id: string }> }) {
  const { success, error: toastError } = useToast();
  const { t } = useI18n();
  const [id, setId] = useState<string | null>(null);
  const [keys, setKeys] = useState<ProjectAPIKey[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [name, setName] = useState("");
  const [scope, setScope] = useState("upload");
  const [creating, setCreating] = useState(false);
  const [createdPlain, setCreatedPlain] = useState<string | null>(null);
  const [pendingRevoke, setPendingRevoke] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => { params.then((p) => setId(p.id)); }, [params]);
  useEffect(() => {
    if (!id) return;
    (async () => {
      setLoading(true);
      setError(null);
      try {
        setKeys((await fetchAPIKeys(id)).items);
      } catch (e) {
        setError((e as Error).message);
      } finally {
        setLoading(false);
      }
    })();
  }, [id]);

  async function load() {
    if (!id) return;
    setLoading(true);
    setError(null);
    try {
      setKeys((await fetchAPIKeys(id)).items);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setLoading(false);
    }
  }

  const create = async () => {
    if (!id) return;
    if (!name.trim()) { toastError(t("projects:apiKeys.errNameRequired")); return; }
    setCreating(true);
    try {
      const result = await createAPIKey(id, { name: name.trim(), scopes: scope.split(/\s+/) });
      setCreatedPlain(result.api_key);
      success(t("projects:apiKeys.created"));
      setName("");
      await load();
    } catch (e) {
      toastError((e as Error).message);
    } finally {
      setCreating(false);
    }
  };

  const confirmRevoke = async () => {
    if (!id || !pendingRevoke) return;
    setBusy(true);
    try {
      await revokeAPIKey(id, pendingRevoke);
      success(t("projects:apiKeys.revoked"));
      setPendingRevoke(null);
      await load();
    } catch (e) {
      toastError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div>
      {error && <div className="mb-4"><ErrorBar message={error} onRetry={() => void load()} /></div>}

      <div className="rounded-2xl border border-line bg-surface-raised p-5">
        <h2 className="mb-3 text-sm font-semibold">{t("projects:apiKeys.createTitle")}</h2>
        <div className="flex flex-wrap gap-3">
          <input value={name} onChange={(e) => setName(e.target.value)} placeholder={t("projects:apiKeys.namePlaceholder")} className={`${inputCls} flex-1`} />
          <Select
            value={scope}
            onChange={setScope}
            aria-label={t("projects:apiKeys.scopeAria")}
            options={[
              { value: "upload", label: "upload" },
              { value: "read", label: "read" },
              { value: "delete", label: "delete" },
              { value: "upload read", label: "upload + read" },
              { value: "upload read delete", label: "upload + read + delete" },
            ]}
            className="w-56"
          />
          <button onClick={create} disabled={creating}
            className="inline-flex items-center gap-2 rounded-full bg-accent px-5 py-2.5 text-sm font-semibold text-white transition hover:brightness-105 disabled:opacity-50">
            {creating ? <LoaderCircle size={16} className="animate-spin" /> : <Plus size={16} />}
            {t("projects:apiKeys.createBtn")}
          </button>
        </div>
        <p className="mt-2 text-[11px] text-muted">{t("projects:apiKeys.plainHint")}</p>
      </div>

      {createdPlain && (
        <div className="mt-4 rounded-2xl border border-green-500/30 bg-green-500/5 p-4">
          <p className="mb-2 text-sm font-medium text-green-600">{t("projects:apiKeys.createdHint")}</p>
          <div className="flex items-center gap-3 rounded-xl bg-surface p-3">
            <code className="flex-1 text-[12px] break-all select-all">{createdPlain}</code>
            <button onClick={() => void navigator.clipboard.writeText(createdPlain)}
              className="rounded-lg bg-accent px-3 py-1.5 text-xs font-medium text-white">
              <Copy size={13} />
            </button>
          </div>
        </div>
      )}

      <div className="mt-6 space-y-3">
        {loading ? (
          Array.from({ length: 2 }).map((_, i) => <Skeleton key={i} className="h-16 w-full rounded-2xl" />)
        ) : keys.length === 0 ? (
          <EmptyState title={t("projects:apiKeys.emptyTitle")} description={t("projects:apiKeys.emptyDesc")} />
        ) : (
          keys.map((k) => (
            <div key={k.id} className="flex items-center justify-between rounded-2xl border border-line bg-surface-raised p-4">
              <div className="min-w-0">
                <div className="flex items-center gap-2">
                  <Key size={15} className="text-accent" />
                  <span className="font-semibold text-sm">{k.name}</span>
                  {k.revoked_at && <span className="rounded-full bg-red-500/10 px-2 py-0.5 text-[11px] text-red-600">{t("projects:apiKeys.revoked")}</span>}
                </div>
                <p className="mt-0.5 text-xs text-muted">
                  {k.key_prefix}••••••{Array.isArray(k.scopes) ? ` · ${k.scopes.join(" ")}` : ""} · {t("projects:apiKeys.createdAt", { date: new Date(k.created_at).toLocaleDateString() })}
                  {k.last_used_at ? ` · ${t("projects:apiKeys.lastUsedAt", { date: new Date(k.last_used_at).toLocaleString() })}` : ""}
                </p>
              </div>
              {!k.revoked_at && (
                <button onClick={() => setPendingRevoke(k.id)} title={t("projects:apiKeys.revoke")}
                  className="rounded-lg p-1.5 text-muted transition hover:bg-error/10 hover:text-error">
                  <Trash2 size={15} />
                </button>
              )}
            </div>
          ))
        )}
      </div>

      <ConfirmDialog open={pendingRevoke !== null} title={t("projects:apiKeys.revokeDialogTitle")} danger busy={busy}
        description={pendingRevoke ? t("projects:apiKeys.revokeDialogDesc") : null}
        onConfirm={confirmRevoke} onCancel={() => setPendingRevoke(null)} />
    </div>
  );
}
