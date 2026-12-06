"use client";

import { useState } from "react";
import { PageHeader } from "@/components/page-header";
import { Tabs } from "@/components/ui/primitives";
import { ChannelsTab } from "@/components/admin/site-info/channels-tab";
import { useI18n } from "@/lib/i18n/provider";

/**
 * 站点信息后台：联系渠道与备案信息。
 */
export default function AdminSiteInfoPage() {
  const { t } = useI18n();
  const [tab, setTab] = useState("channels");

  const items = [
    { value: "channels", label: t("admin:siteInfo.tabChannels") },
  ];

  return (
    <div className="space-y-5" data-testid="admin-site-info">
      <PageHeader title={t("admin:siteInfo.title")} description={t("admin:siteInfo.subtitle")} />
      <div data-testid="site-info-tabs">
        <Tabs items={items} value={tab} onChange={setTab} />
      </div>
      <div role="tabpanel">
        {tab === "channels" && <ChannelsTab />}
      </div>
    </div>
  );
}
