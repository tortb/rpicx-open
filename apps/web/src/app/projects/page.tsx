"use client";

import { useEffect, useState } from "react";
import { fieldInputCls as inputCls } from "@/components/ui/field";
import Link from "next/link";
import { ArrowRight, Plus } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { ErrorBar } from "@/components/admin/ErrorBar";
import { Skeleton } from "@/components/admin/Skeleton";
import { EmptyState } from "@/components/admin/EmptyState";
import { useToast } from "@/components/admin/Toast";
import { fetchProjects, createProject, type Project } from "@/lib/console-api";
import { useI18n } from "@/lib/i18n/provider";
import { ROUTES } from "@/lib/routes";


export default function ConsoleProjectsPage() {
  const { t } = useI18n();
  const { success, error: toastError } = useToast();
  const [projects, setProjects] = useState<Project[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [name, setName] = useState("");
  const [slug, setSlug] = useState("");
  const [creating, setCreating] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);

  async function load() {
    setLoading(true);
    setError(null);
    try {
      setProjects((await fetchProjects()).items);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setLoading(false);
    }
  }
  useEffect(() => {
    (async () => {
      setLoading(true);
      setError(null);
      try {
        setProjects((await fetchProjects()).items);
      } catch (e) {
        setError((e as Error).message);
      } finally {
        setLoading(false);
      }
    })();
  }, []);

  const create = async () => {
    setFormError(null);
    if (!name.trim()) { setFormError(t("projects:projects.errNameRequired")); return; }
    if (slug.trim() && !/^[a-z0-9][a-z0-9-]{0,62}$/.test(slug.trim())) {
      setFormError(t("projects:projects.errSlugInvalid"));
      return;
    }
    setCreating(true);
    try {
      const project = await createProject({ name: name.trim(), slug: slug.trim() || undefined });
      success(t("projects:projects.created"));
      setName(""); setSlug("");
      await load();
      window.location.assign(ROUTES.projects.detail(project.id));
    } catch (e) {
      toastError((e as Error).message);
    } finally {
      setCreating(false);
    }
  };

  return (
    <div>
      <PageHeader title={t("projects:nav.projects")} description={t("projects:projects.desc")} />

      <div className="rounded-2xl border border-line bg-surface-raised p-5">
        <h2 className="mb-3 text-sm font-semibold">{t("projects:shared.newProject")}</h2>
        <div className="grid gap-3 sm:grid-cols-2">
          <input value={name} onChange={(e) => setName(e.target.value)} placeholder={t("projects:projects.namePlaceholder")} className={inputCls} />
          <input value={slug} onChange={(e) => setSlug(e.target.value.toLowerCase())}
            placeholder={t("projects:projects.slugPlaceholder")} className={inputCls} />
        </div>
        {formError && <p className="mt-2 text-xs text-red-500">{formError}</p>}
        <button onClick={create} disabled={creating}
          className="mt-4 inline-flex items-center gap-2 rounded-full bg-accent px-5 py-2.5 text-sm font-semibold text-white transition hover:brightness-105 disabled:opacity-50">
          <Plus size={16} /> {creating ? t("projects:shared.creating") : t("projects:shared.createProject")}
        </button>
      </div>

      <div className="mt-6">
        {error && <div className="mb-4"><ErrorBar message={error} onRetry={() => void load()} /></div>}
        {loading ? (
          <div className="space-y-3">
            {Array.from({ length: 3 }).map((_, i) => <Skeleton key={i} className="h-20 w-full rounded-2xl" />)}
          </div>
        ) : projects.length === 0 ? (
          <EmptyState title={t("projects:projects.emptyTitle")} description={t("projects:projects.emptyDesc")} />
        ) : (
          <div className="space-y-3">
            {projects.map((p) => (
              <Link key={p.id} href={ROUTES.projects.detail(p.id)}
                className="group flex items-center justify-between rounded-2xl border border-line bg-surface-raised p-4 transition hover:border-accent">
                <div className="min-w-0">
                  <div className="flex items-center gap-2">
                    <span className="font-semibold text-sm">{p.name}</span>
                    <span className="rounded-full bg-line px-2 py-0.5 text-[11px] text-muted">{p.slug}</span>
                  </div>
                  <p className="mt-0.5 truncate text-xs text-muted">{p.description || t("projects:shared.createdAt", { date: new Date(p.created_at).toLocaleDateString() })}</p>
                </div>
                <ArrowRight size={16} className="shrink-0 text-muted transition group-hover:translate-x-0.5 group-hover:text-accent" />
              </Link>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}
