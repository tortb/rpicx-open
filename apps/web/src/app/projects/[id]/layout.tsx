"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { LayoutDashboard, FolderOpen, Key, ScrollText, Settings, ChevronLeft } from "lucide-react";
import { fetchProject, type ProjectDetail } from "@/lib/console-api";
import { useI18n } from "@/lib/i18n/provider";
import { ROUTES } from "@/lib/routes";

const TABS = (t: (key: string) => string, id: string) => [
  { href: ROUTES.projects.detail(id), label: t("projects:projectTabs.overview"), icon: LayoutDashboard, exact: true },
  { href: ROUTES.projects.files(id), label: t("projects:projectTabs.files"), icon: FolderOpen },
  { href: ROUTES.projects.apiKeys(id), label: t("projects:projectTabs.apiKeys"), icon: Key },
  { href: ROUTES.projects.logs(id), label: t("projects:projectTabs.logs"), icon: ScrollText },
  { href: ROUTES.projects.settings(id), label: t("projects:projectTabs.settings"), icon: Settings },
];

export default function ProjectLayout({ children, params }: { children: React.ReactNode; params: Promise<{ id: string }> }) {
  const { t } = useI18n();
  const [project, setProject] = useState<ProjectDetail | null>(null);
  const pathname = usePathname();
  const [id, setId] = useState<string | null>(null);

  useEffect(() => {
    params.then((p) => setId(p.id));
  }, [params]);

  useEffect(() => {
    if (!id) return;
    fetchProject(id).then(setProject).catch(() => setProject(null));
  }, [id]);

  if (!id) return <div className="py-10 text-sm text-muted">{t("projects:shared.loading")}</div>;

  return (
    <div>
      <Link href={ROUTES.projects.list} className="mb-3 inline-flex items-center gap-1.5 text-[13px] text-muted transition hover:text-foreground">
        <ChevronLeft size={15} /> {t("projects:projectTabs.backToList")}
      </Link>
      <div className="mb-4 flex items-center gap-3">
        <h1 className="text-2xl font-semibold tracking-[-0.025em]">{project?.project.name ?? "..."}</h1>
        <span className="rounded-full bg-line px-2 py-0.5 text-[11px] text-muted">{project?.project.slug}</span>
        {project && (
          <span className="rounded-full bg-accent/10 px-2 py-0.5 text-[11px] font-medium text-accent">
            {project.role}
          </span>
        )}
      </div>
      <nav className="mb-6 flex flex-wrap gap-1 border-b border-line pb-0">
        {TABS(t, id).map((tab) => {
          const active = tab.exact ? pathname === tab.href : pathname.startsWith(tab.href + "/") || pathname === tab.href;
          return (
            <Link key={tab.href} href={tab.href}
              className={`-mb-px flex items-center gap-1.5 border-b-2 px-3 py-2 text-[13px] font-medium transition ${
                active ? "border-accent text-accent" : "border-transparent text-muted hover:text-foreground"
              }`}>
              <tab.icon size={14} strokeWidth={1.8} />
              {tab.label}
            </Link>
          );
        })}
      </nav>
      {children}
    </div>
  );
}
