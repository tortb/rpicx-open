"use client";

import { ShieldCheck } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { EmptyState } from "@/components/admin/EmptyState";
import { useI18n } from "@/lib/i18n/provider";

/**
 * 角色与权限：后端尚未提供 RBAC 管理接口。
 * 按 Spec 要求，未接入真实数据的功能不得用假数据冒充，这里明确标注「即将推出」。
 */
export default function AdminRbacPage() {
  const { t } = useI18n();
  return (
    <div className="space-y-6">
      <PageHeader title={t("admin:rbac.title")} description={t("admin:rbac.desc")} />
      <EmptyState
        icon={<ShieldCheck className="h-6 w-6" />}
        title={t("admin:rbac.soonTitle")}
        description={t("admin:rbac.soonDesc")}
      />
    </div>
  );
}
