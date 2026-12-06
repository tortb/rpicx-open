"use client";

import Link from "next/link";
import { ArrowLeft } from "lucide-react";
import { ROUTES } from "@/lib/routes";
import { PublicLocaleNav } from "@/components/site/public-locale-nav";
import { useI18n } from "@/lib/i18n/provider";

export default function AboutPage() {
  const { t } = useI18n();
  return (
    <main className="min-h-screen bg-background px-6 py-8 text-foreground sm:px-10 lg:px-16">
      <div className="flex items-center justify-between gap-3">
      <Link
        href={ROUTES.home}
        className="inline-flex items-center gap-2 text-sm text-muted transition hover:text-foreground"
      >
        <ArrowLeft size={16} />
        {t("common:about.backHome")}
      </Link>
      {/* Spec 17-6：公开页语言入口 */}
      <PublicLocaleNav />
      </div>

      <section className="mx-auto max-w-3xl pb-16 pt-10">
        <p className="text-xs font-medium uppercase tracking-[0.14em] text-muted">About</p>
        <h1 className="mt-3 text-3xl font-semibold tracking-[-0.03em]">{t("common:about.title")}</h1>
        <p className="mt-4 leading-relaxed text-muted">
          {t("common:about.lead")}
        </p>

        <div className="mt-12 grid gap-8 sm:grid-cols-2">
          <div className="rounded-2xl border border-line bg-surface-raised p-6">
            <h2 className="font-semibold">{t("common:about.f1Title")}</h2>
            <p className="mt-2 text-sm text-muted">
              {t("common:about.f1Text")}
            </p>
          </div>
          <div className="rounded-2xl border border-line bg-surface-raised p-6">
            <h2 className="font-semibold">{t("common:about.f2Title")}</h2>
            <p className="mt-2 text-sm text-muted">
              {t("common:about.f2Text")}
            </p>
          </div>
          <div className="rounded-2xl border border-line bg-surface-raised p-6">
            <h2 className="font-semibold">{t("common:about.f3Title")}</h2>
            <p className="mt-2 text-sm text-muted">
              {t("common:about.f3Text")}
            </p>
          </div>
          <div className="rounded-2xl border border-line bg-surface-raised p-6">
            <h2 className="font-semibold">{t("common:about.f4Title")}</h2>
            <p className="mt-2 text-sm text-muted">
              {t("common:about.f4Text")}
            </p>
          </div>
        </div>

        <div className="mt-12 rounded-2xl border border-line bg-surface-raised p-6">
          <h2 className="font-semibold">{t("common:about.contactTitle")}</h2>
          <p className="mt-2 text-sm text-muted">
            {t("common:about.contactText")}
          </p>
          {/* 联系方式统一由后台「站点公示」配置，页面不再写死任何邮箱/账号（Spec 13）。 */}
          <p className="mt-4">
            <Link href={ROUTES.contact} className="text-sm text-accent underline underline-offset-2" data-testid="about-contact-link">
              {t("site:footer.contact")}
            </Link>
          </p>
        </div>
      </section>
    </main>
  );
}
