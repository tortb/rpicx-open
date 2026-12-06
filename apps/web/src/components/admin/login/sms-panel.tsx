"use client";

import { useEffect, useState } from "react";
import { ErrorBar } from "@/components/admin/ErrorBar";
import { Skeleton } from "@/components/admin/Skeleton";
import { useToast } from "@/components/admin/Toast";
import { fetchFeatureConfigs, saveFeatureConfig, type FeatureConfigItem } from "@/lib/admin-api";
import { useI18n } from "@/lib/i18n/provider";

const inputCls = "rounded-xl border border-line bg-surface px-4 py-2.5 text-sm outline-none focus:border-accent";

/**
 * Spec 17-4：短信服务 / 手机号登录配置从 /admin/compliance 迁到「登录配置」。
 * 存储位置与后端逻辑不变（仍是 feature_configs 的 auth.sms 键，凭证走信封加密）：
 * auth.sms 启用即代表开放手机号登录，因此这一张卡片同时覆盖"短信服务"和"手机号登录"两件事。
 */
export function SmsConfigPanel() {
  const { t } = useI18n();
  const { success, error: toastError } = useToast();
  const [items, setItems] = useState<FeatureConfigItem[]>([]);
  const [provider, setProvider] = useState("aliyun");
  const [accessKey, setAccessKey] = useState("");
  const [secretKey, setSecretKey] = useState("");
  const [region, setRegion] = useState("");
  const [signName, setSignName] = useState("");
  const [templateId, setTemplateId] = useState("");
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const load = async () => {
    setLoading(true);
    setError(null);
    try {
      setItems((await fetchFeatureConfigs()).items ?? []);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setLoading(false);
    }
  };
  useEffect(() => {
    let active = true;
    fetchFeatureConfigs()
      .then((result) => { if (active) setItems(result.items ?? []); })
      .catch((e) => { if (active) setError((e as Error).message); })
      .finally(() => { if (active) setLoading(false); });
    return () => { active = false; };
  }, []);

  const current = items.find((item) => item.feature_key === "auth.sms");

  const save = async (enabled: boolean) => {
    setBusy(true);
    try {
      const raw = (document.getElementById("sms-template-params") as HTMLInputElement)?.value ?? '{"code":"{{code}}"}';
      let params: Record<string, string>;
      try {
        params = JSON.parse(raw);
      } catch {
        toastError(t("admin:sms.errTemplateJson"));
        return;
      }
      const config: Record<string, unknown> = { provider, region, sign_name: signName, template_id: templateId, template_params: params };
      const secrets: Record<string, string> = provider === "aliyun"
        ? { access_key_id: accessKey.trim(), access_key_secret: secretKey.trim() }
        : { secret_id: accessKey.trim(), secret_key: secretKey.trim(), app_id: (document.getElementById("sms-app-id") as HTMLInputElement)?.value ?? "" };
      await saveFeatureConfig({ feature_key: "auth.sms", enabled, config, secrets });
      success(t("admin:sms.savedToast"));
      setAccessKey("");
      setSecretKey("");
      await load();
    } catch (e) {
      toastError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  if (loading) return <Skeleton className="h-64 w-full rounded-2xl" />;

  return (
    <section className="rounded-2xl border border-line bg-surface-raised p-5" data-testid="sms-config-panel">
      {error && <div className="mb-4"><ErrorBar message={error} onRetry={load} /></div>}
      <div className="mb-4 flex items-start justify-between gap-3">
        <div>
          <h2 className="font-semibold">{t("admin:sms.smsTitle")}</h2>
          <p className="mt-1 text-sm text-muted">{t("admin:sms.smsHint")}</p>
        </div>
        <span className={`shrink-0 rounded-full px-2.5 py-1 text-xs ${current?.enabled ? "bg-success/10 text-success" : "bg-surface text-muted"}`}>
          {current?.enabled ? t("admin:sms.statusEnabled") : t("admin:sms.statusDisabled")}
        </span>
      </div>
      <div className="grid gap-3 sm:grid-cols-2">
        <label className={`${inputCls} flex cursor-pointer items-center gap-2`}>
          <input type="radio" name="sms-provider" checked={provider === "aliyun"} onChange={() => setProvider("aliyun")} />
          {t("admin:sms.smsProviderAliyun")}
        </label>
        <label className={`${inputCls} flex cursor-pointer items-center gap-2`}>
          <input type="radio" name="sms-provider" checked={provider === "tencent"} onChange={() => setProvider("tencent")} />
          {t("admin:sms.smsProviderTencent")}
        </label>
        <input className={`${inputCls} w-full`} value={accessKey} onChange={(e) => setAccessKey(e.target.value)} placeholder={provider === "aliyun" ? "AccessKey ID" : "SecretId"} autoComplete="off" />
        <input className={`${inputCls} w-full`} value={secretKey} onChange={(e) => setSecretKey(e.target.value)} placeholder={provider === "aliyun" ? "AccessKey Secret" : "SecretKey"} type="password" autoComplete="new-password" />
        {provider === "tencent" && <input className={`${inputCls} w-full`} id="sms-app-id" placeholder={t("admin:sms.smsAppIdPlaceholder")} />}
        <input className={`${inputCls} w-full`} value={region} onChange={(e) => setRegion(e.target.value)} placeholder={t("admin:sms.smsRegionPlaceholder")} />
        <input className={`${inputCls} w-full`} value={signName} onChange={(e) => setSignName(e.target.value)} placeholder={t("admin:sms.smsSignNamePlaceholder")} />
        <input className={`${inputCls} w-full`} value={templateId} onChange={(e) => setTemplateId(e.target.value)} placeholder={t("admin:sms.smsTemplateIdPlaceholder")} />
      </div>
      <label className="mt-3 block text-sm text-muted">
        {t("admin:sms.smsTemplateParamsLabel")}
        <input className={`${inputCls} mt-1 w-full`} defaultValue='{"code":"{{code}}"}' id="sms-template-params" />
      </label>
      <p className="mt-2 text-xs text-muted">{t("admin:sms.smsSecretHint")}</p>
      <div className="mt-4 flex flex-wrap gap-2">
        <button disabled={busy || !signName.trim() || !templateId.trim()} onClick={() => void save(true)} className="rounded-full bg-accent px-5 py-2.5 text-sm font-semibold text-white disabled:opacity-50">
          {t("admin:sms.btnSaveEnable")}
        </button>
        {current?.enabled && (
          <button disabled={busy} onClick={() => void save(false)} className="rounded-full border border-line px-5 py-2.5 text-sm disabled:opacity-50">
            {t("admin:sms.btnDisable")}
          </button>
        )}
      </div>
    </section>
  );
}
