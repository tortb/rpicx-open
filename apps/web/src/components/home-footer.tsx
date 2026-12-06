import Link from "next/link";
import type { TFunction } from "i18next";
import { ROUTES } from "@/lib/routes";
import { useI18n } from "@/lib/i18n/provider";
import { SiteFooter } from "@/components/site/site-footer";

const ABOUT_PATH = "/about";

const columns = (t: TFunction) => [
  {
    title: t("common:home.footer.colProduct"),
    links: [
      { label: t("common:about.title"), href: ABOUT_PATH },
      { label: t("site:footer.contact"), href: ROUTES.contact },
    ],
  },
];

export function HomeFooter() {
  const { t } = useI18n();

  return (
    <footer className="mt-24 border-t border-line bg-surface">
      <div className="mx-auto flex w-full max-w-[1440px] flex-col gap-10 px-6 py-12 sm:px-10 lg:flex-row lg:justify-between lg:px-16">
        <div className="max-w-sm">
          <p className="text-[15px] font-semibold tracking-[-0.02em]">rpicx-open</p>
          <p className="mt-3 text-sm leading-6 text-muted">{t("common:home.footer.tagline")}</p>
        </div>
        <nav aria-label={t("common:home.footer.navAria")} className="grid gap-8 sm:grid-cols-3">
          {columns(t).map(({ title, links }) => (
            <div key={title}>
              <p className="text-xs font-medium uppercase tracking-[0.14em] text-muted">{title}</p>
              <ul className="mt-4 space-y-2.5">
                {links.map(({ label, href }) => (
                  <li key={label}>
                    <Link href={href} className="text-sm text-muted transition-colors hover:text-foreground">{label}</Link>
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </nav>
      </div>
      <div className="border-t border-line">
        <div className="mx-auto w-full max-w-[1440px] px-6 py-6 sm:px-10 lg:px-16">
          <SiteFooter />
        </div>
      </div>
    </footer>
  );
}
