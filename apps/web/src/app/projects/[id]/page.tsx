"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { Key, ScrollText } from "lucide-react";
import { ErrorBar } from "@/components/admin/ErrorBar";
import { Skeleton } from "@/components/admin/Skeleton";
import { fetchProject, type ProjectDetail } from "@/lib/console-api";
import { ROUTES } from "@/lib/routes";
import { useI18n } from "@/lib/i18n/provider";

export default function ProjectOverviewPage({ params }: { params: Promise<{ id: string }> }) {
  const { t } = useI18n();
  const [id, setId] = useState<string | null>(null);
  const [project, setProject] = useState<ProjectDetail | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => { params.then((p) => setId(p.id)); }, [params]);

  useEffect(() => {
    if (!id) return;
    fetchProject(id).then(setProject).catch((e) => setError((e as Error).message));
  }, [id]);

  if (!id) return <Skeleton className="h-40 w-full rounded-2xl" />;

  return (
    <div className="space-y-8">
      {error && <ErrorBar message={error} onRetry={() => window.location.reload()} />}

      {project && (
        <section className="rounded-2xl border border-line bg-surface-raised p-5">
          <h2 className="text-lg font-semibold">{project.project.name}</h2>
          <p className="mt-1 text-sm text-muted">{project.project.description || "—"}</p>
          <p className="mt-2 text-xs text-muted">slug: {project.project.slug}</p>
        </section>
      )}

      <section className="grid gap-3 sm:grid-cols-2">
        <Link href={ROUTES.projects.apiKeys(id)}
          className="flex items-center gap-3 rounded-2xl border border-line bg-surface-raised p-4 transition hover:border-accent">
          <Key size={18} className="text-accent" />
          <div><p className="text-sm font-semibold">API Keys</p><p className="text-xs text-muted">{t("projects:projectDetail.apiKeysDesc")}</p></div>
        </Link>
        <Link href={ROUTES.projects.logs(id)}
          className="flex items-center gap-3 rounded-2xl border border-line bg-surface-raised p-4 transition hover:border-accent">
          <ScrollText size={18} className="text-accent" />
          <div><p className="text-sm font-semibold">{t("projects:projectDetail.logsTitle")}</p><p className="text-xs text-muted">{t("projects:projectDetail.logsDesc")}</p></div>
        </Link>
      </section>
    </div>
  );
}
