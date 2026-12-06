"use client";

import Link from "next/link";
import Image from "next/image";
import { ArrowUpRight, Images, Link2, ShieldCheck } from "lucide-react";
import { ThemeToggle } from "@/components/theme-toggle";
import { ROUTES } from "@/lib/routes";
import { AuthHeader } from "@/components/auth-header";
import { HomeFooter } from "@/components/home-footer";
import { PublicLocaleNav } from "@/components/site/public-locale-nav";
import { useI18n } from "@/lib/i18n/provider";

/**
 * 首页：文案全部走 i18n（简中/繁中/英/法），样式统一取自 design tokens（Spec 10）。
 * 保持"克制、留白、清晰层级"：一个高饱和强调色（CTA），其余靠层级与留白建立秩序。
 */
export default function Home() {
  const { t } = useI18n();

  const features = [
    { icon: Images, title: t("home.f1Title"), detail: t("home.f1Detail") },
    { icon: Link2, title: t("home.f2Title"), detail: t("home.f2Detail") },
    { icon: ShieldCheck, title: t("home.f3Title"), detail: t("home.f3Detail") },
  ];

  return (
    <main className="min-h-[100dvh] overflow-x-hidden bg-background text-foreground" data-testid="home-page">
      <div className="mx-auto flex min-h-[100dvh] w-full max-w-[1440px] flex-col px-5 pb-[calc(env(safe-area-inset-bottom,0px)+2.5rem)] pt-5 sm:px-8 lg:px-14">
        <header className="flex items-center justify-between">
          <Link href={ROUTES.home} className="flex items-center gap-3" aria-label={t("ui.homeAria")}>
            <Image src="/logo.png" alt="Rpicx" width={36} height={36} className="h-9 w-9 rounded-xl" priority />
            <span className="text-[15px] font-semibold tracking-tight">rpicx</span>
          </Link>
          <div className="flex items-center gap-2.5">
            {/* Spec 17-6：公开页语言入口（单个线性图标，点击后选单） */}
            <PublicLocaleNav />
            <AuthHeader />
            <ThemeToggle />
          </div>
        </header>

        <section className="relative flex flex-1 flex-col justify-center py-20 lg:py-24">
          {/* 极简装饰：一块柔和光斑，不做渐变背景（Spec 10：避免过度装饰） */}
          <div
            aria-hidden
            className="pointer-events-none absolute -right-24 top-16 h-72 w-72 rounded-full bg-accent-soft blur-3xl"
          />
          <div className="relative max-w-4xl">
            <p className="text-safe mb-6 text-[11px] font-medium tracking-[0.14em] text-muted uppercase">
              {t("home.eyebrow")}
            </p>
            <h1 className="text-safe text-[34px] font-semibold leading-[1.06] tracking-tight text-foreground-strong sm:text-[56px] lg:text-[68px]">
              {t("home.heroA")}
              <br />
              <span className="text-muted">{t("home.heroB")}</span>
            </h1>
            <p className="text-safe mt-7 max-w-xl text-[17px] leading-relaxed text-muted sm:text-[19px]">
              {t("home.desc")}
            </p>
            <div className="mt-10 flex flex-wrap items-center gap-3">
              <Link
                href={ROUTES.register}
                className="group inline-flex h-12 items-center gap-2 rounded-pill bg-accent px-6 text-sm font-semibold text-accent-foreground shadow-sm transition hover:brightness-110 focus-visible:ring-2 focus-visible:ring-accent/40"
              >
                {t("home.cta")}
                <ArrowUpRight
                  size={17}
                  className="transition-transform group-hover:-translate-y-0.5 group-hover:translate-x-0.5"
                />
              </Link>
            </div>
          </div>
        </section>

        <section className="grid gap-3 border-t border-line pt-8 sm:grid-cols-3">
          {features.map(({ icon: Icon, title, detail }) => (
            <div
              key={title}
              className="card-surface p-5 transition-shadow duration-200 hover:shadow-sm motion-reduce:transition-none"
            >
              <span className="mb-6 inline-flex h-10 w-10 items-center justify-center rounded-xl bg-accent-soft text-accent">
                <Icon size={19} strokeWidth={1.7} />
              </span>
              <h2 className="text-safe text-[15px] font-semibold tracking-tight text-foreground-strong">{title}</h2>
              <p className="text-safe mt-2 text-[13px] leading-relaxed text-muted">{detail}</p>
            </div>
          ))}
        </section>

      </div>

      <HomeFooter />
    </main>
  );
}
