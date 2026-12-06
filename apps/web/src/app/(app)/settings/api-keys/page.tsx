"use client";

import { useEffect, useState } from "react";
import { KeyRound, Plus, Trash2 } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { apiFetch } from "@/lib/auth";
import { useI18n } from "@/lib/i18n/provider";

type APIToken = {
  id: string;
  name: string;
  scopes: string[];
  expires_at: string | null;
  last_used_at: string | null;
  created_at: string;
};

export default function APIKeysPage() {
  const { t } = useI18n();
  const [items, setItems] = useState<APIToken[]>([]);
  const [name, setName] = useState("");
  const [issued, setIssued] = useState<string | null>(null);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);

  const reload = () => {
    apiFetch<APIToken[]>("/tokens")
      .then((rows) => setItems(Array.isArray(rows) ? rows : []))
      .catch((e) => setError((e as Error).message))
      .finally(() => setLoading(false));
  };

  useEffect(() => {
    reload();
  }, []);

  const create = async () => {
    setError("");
    setIssued(null);
    try {
      const row = await apiFetch<{ id: string; token: string }>("/tokens", {
        method: "POST",
        body: JSON.stringify({ name: name.trim() || "api-key", scopes: ["read", "upload", "delete"] }),
      });
      setIssued(row.token);
      setName("");
      reload();
    } catch (e) {
      setError((e as Error).message);
    }
  };

  const revoke = async (id: string) => {
    try {
      await apiFetch<void>(`/tokens/${id}`, { method: "DELETE" });
      reload();
    } catch (e) {
      setError((e as Error).message);
    }
  };

  return (
    <div className="space-y-6">
      <PageHeader title={t("settings:apiKeysTitle")} description={t("settings:apiKeysDesc")} />

      <section className="rounded-2xl border border-line bg-surface-raised p-5">
        <div className="flex flex-wrap items-end gap-3">
          <label className="min-w-[220px] flex-1">
            <span className="mb-1 block text-xs text-muted">{t("settings:apiKeyName")}</span>
            <input
              value={name}
              onChange={(e) => setName(e.target.value)}
              className="h-10 w-full rounded-xl border border-line bg-surface px-3 text-sm outline-none focus:border-accent"
              placeholder="imgh"
            />
          </label>
          <button onClick={create} className="inline-flex h-10 items-center gap-1.5 rounded-full bg-accent px-4 text-sm font-semibold text-white">
            <Plus size={15} /> {t("settings:apiKeyCreate")}
          </button>
        </div>
        {issued && (
          <div className="mt-4 rounded-xl border border-accent/40 bg-accent-soft p-4">
            <p className="text-xs text-muted">{t("settings:apiKeyOnce")}</p>
            <code className="mt-2 block break-all rounded-lg bg-surface px-3 py-2 text-xs">{issued}</code>
          </div>
        )}
        {error && <p className="mt-3 text-sm text-error">{error}</p>}
      </section>

      <section className="rounded-2xl border border-line bg-surface-raised">
        {loading ? (
          <p className="p-5 text-sm text-muted">{t("common:loading")}</p>
        ) : items.length === 0 ? (
          <p className="p-5 text-sm text-muted">{t("settings:apiKeysEmpty")}</p>
        ) : (
          <ul className="divide-y divide-line">
            {items.map((item) => (
              <li key={item.id} className="flex items-center justify-between gap-3 px-5 py-4">
                <div className="flex min-w-0 items-center gap-3">
                  <KeyRound size={16} className="text-accent" />
                  <div className="min-w-0">
                    <p className="truncate text-sm font-medium">{item.name}</p>
                    <p className="text-[11px] text-muted">
                      {item.scopes?.join(", ")}{item.expires_at ? ` · ${new Date(item.expires_at).toLocaleDateString()}` : ""}
                    </p>
                  </div>
                </div>
                <button onClick={() => revoke(item.id)} className="inline-flex h-8 items-center gap-1 rounded-full border border-line px-3 text-xs text-error">
                  <Trash2 size={13} /> {t("settings:apiKeyRevoke")}
                </button>
              </li>
            ))}
          </ul>
        )}
      </section>
    </div>
  );
}
