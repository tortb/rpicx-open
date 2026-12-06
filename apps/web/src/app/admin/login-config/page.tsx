"use client";

import { useState } from "react";
import { PageHeader } from "@/components/page-header";
import { MailConfigPanel } from "@/components/admin/login/mail-panel";
import { SmsConfigPanel } from "@/components/admin/login/sms-panel";
import { ROUTES } from "@/lib/routes";
import { useI18n } from "@/lib/i18n/provider";

type Tab = "mail" | "sms";

/**
 * Spec 17-4：原 /admin/mail-config 改名为「登录配置」，页面内分「邮件配置」「短信配置」两栏。
 * 邮件部分沿用原实现（MailConfigPanel），短信部分是从合规页迁来的 SmsConfigPanel，
 * 两者的存储与后端接口都没有变化。旧路径由 next.config 的重定向兜住。
 */
export default function AdminLoginConfigPage() {
  const { t } = useI18n();
  const [tab, setTab] = useState<Tab>("mail");
  const tabs: { key: Tab; labelKey: string; testid: string }[] = [
    { key: "mail", labelKey: "admin:loginConfig.tabMail", testid: "login-config-tab-mail" },
    { key: "sms", labelKey: "admin:loginConfig.tabSms", testid: "login-config-tab-sms" },
  ];

  return (
    <div>
      <PageHeader
        title={t("admin:nav.items.loginConfig")}
        description={t("admin:loginConfig.desc")}
        breadcrumbs={[{ label: t("admin:dash.title"), href: ROUTES.admin.dashboard }, { label: t("admin:nav.items.loginConfig") }]}
      />
      <div role="tablist" aria-label={t("admin:nav.items.loginConfig")} className="mb-5 flex gap-1 border-b border-line">
        {tabs.map((item) => (
          <button
            key={item.key}
            role="tab"
            type="button"
            data-testid={item.testid}
            aria-selected={tab === item.key}
            onClick={() => setTab(item.key)}
            className={`-mb-px rounded-t-xl border-b-2 px-4 py-2.5 text-sm font-medium transition ${
              tab === item.key ? "border-accent text-foreground" : "border-transparent text-muted hover:text-foreground"
            }`}
          >
            {t(item.labelKey)}
          </button>
        ))}
      </div>
      {tab === "mail" ? <MailConfigPanel /> : <SmsConfigPanel />}
    </div>
  );
}
