"use client";

/**
 * Spec 13 联系我们（公开页，无需登录）。
 * 邮箱防爬：本页为客户端取数，邮箱只在 JS 执行后由客户端拼装进 mailto 链接，
 * 静态 HTML 不包含完整邮箱明文；无 JS 时展示 <noscript> 降级提示。
 */
import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { ArrowLeft } from "lucide-react";
import { useI18n } from "@/lib/i18n/provider";
import { PublicLocaleNav } from "@/components/site/public-locale-nav";
import { ROUTES } from "@/lib/routes";
import {
  channelShownOn,
  channelVisibleForLocale,
  fetchSiteInfo,
  type ContactChannel,
} from "@/lib/site-info";
import { ContactCard } from "@/components/site/contact-card";
import { EmptyState, ErrorState, Skeleton } from "@/components/ui/primitives";

export default function ContactPage() {
  const { t, locale } = useI18n();
  const [channels, setChannels] = useState<ContactChannel[] | null>(null);
  const [failed, setFailed] = useState(false);

  const load = useCallback(() => {
    setFailed(false);
    setChannels(null);
    fetchSiteInfo()
      .then((data) => setChannels(data.channels ?? []))
      .catch(() => setFailed(true));
  }, []);

  useEffect(() => {
    queueMicrotask(load);
  }, [load]);

  const visible = (channels ?? []).filter(
    (ch) => channelShownOn(ch, "contact_page") && channelVisibleForLocale(ch, locale)
  );

  return (
    <main data-testid="contact-page" className="mx-auto w-full max-w-5xl px-6 py-12 sm:px-10">
      {/* Spec 17-6：公开页顶栏（返回 + 语言入口，桌面横排 / 移动端展开区） */}
      <div className="mb-8 flex items-center justify-between gap-3">
        <Link
          href={ROUTES.home}
          className="inline-flex min-h-11 items-center gap-2 text-sm text-muted transition hover:text-foreground"
        >
          <ArrowLeft size={16} />
          {t("doc.backHome")}
        </Link>
        <PublicLocaleNav />
      </div>

      <header className="max-w-2xl">
        <h1 className="text-3xl font-semibold tracking-[-0.02em] text-foreground">{t("site:contact.title")}</h1>
        <p className="mt-3 text-sm leading-relaxed text-muted">{t("site:contact.subtitle")}</p>
      </header>

      <noscript data-testid="contact-noscript">
        <p className="mt-6 rounded-2xl border border-line bg-surface-raised p-4 text-sm text-muted">
          {t("site:contact.noscript")}
        </p>
      </noscript>

      {failed ? (
        <div className="mt-10">
          <ErrorState
            title={t("site:contact.loadFailed")}
            onRetry={load}
            retryLabel={t("site:contact.retry")}
          />
        </div>
      ) : null}

      {!failed && channels === null ? (
        <div className="mt-10 grid gap-4 sm:grid-cols-2 lg:grid-cols-3" aria-busy>
          {[0, 1, 2].map((i) => (
            <Skeleton key={i} className="h-44 w-full" />
          ))}
        </div>
      ) : null}

      {!failed && channels !== null && visible.length === 0 ? (
        <div className="mt-10" data-testid="contact-empty">
          <EmptyState title={t("site:contact.empty")} />
        </div>
      ) : null}

      {!failed && visible.length > 0 ? (
        <div className="mt-10 grid gap-4 sm:grid-cols-2 lg:grid-cols-3" data-testid="contact-grid">
          {visible.map((channel) => (
            <ContactCard key={channel.id} channel={channel} locale={locale} />
          ))}
        </div>
      ) : null}

      <section className="mt-12 rounded-2xl border border-line bg-surface-raised p-6" data-testid="contact-prepare">
        <h2 className="text-sm font-semibold text-foreground">{t("site:contact.prepareTitle")}</h2>
        <ul className="mt-3 list-disc space-y-1.5 pl-5 text-sm text-muted">
          <li>{t("site:contact.prepareUser")}</li>
          <li>{t("site:contact.prepareIssue")}</li>
          <li>{t("site:contact.prepareProof")}</li>
        </ul>
        <p className="mt-4 rounded-xl border border-warning/40 bg-warning-soft px-4 py-3 text-sm text-warning" role="note">
          {t("site:contact.warning")}
        </p>
      </section>
    </main>
  );
}
