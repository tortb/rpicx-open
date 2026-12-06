"use client";

import { QRCodeSVG } from "qrcode.react";
import { AlertTriangle, Check, Copy, RefreshCw, ShieldCheck, ShieldOff } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { ConfirmDialog } from "@/components/admin/ConfirmDialog";
import { ErrorBar } from "@/components/admin/ErrorBar";
import { PageHeader } from "@/components/page-header";
import { SecretField } from "@/components/admin/SecretField";
import { Skeleton } from "@/components/admin/Skeleton";
import { useToast } from "@/components/admin/Toast";
import {
  disableMFA,
  enableMFA,
  fetchMFAStatus,
  regenerateRecoveryCodes,
  setupMFA,
  type MFASetup,
} from "@/lib/admin-api";
import { ROUTES } from "@/lib/routes";
import { useI18n } from "@/lib/i18n/provider";

function RecoveryCodesPanel({ codes, onClose }: { codes: string[]; onClose: () => void }) {
  const { t } = useI18n();
  const [copied, setCopied] = useState(false);
  const copyAll = async () => {
    try {
      await navigator.clipboard.writeText(codes.join("\n"));
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    } catch {
      /* ignore */
    }
  };
  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center p-4">
      <div className="absolute inset-0 bg-black/30" onClick={onClose} />
      <div className="relative w-full max-w-md rounded-xl border border-line bg-surface-raised p-5 shadow-[var(--shadow)]">
        <h3 className="text-[16px] font-semibold text-foreground">{t("admin:mfa.recoveryTitle")}</h3>
        <p className="mt-2 text-[13px] text-muted">{t("admin:mfa.recoveryDesc")}</p>
        <div className="mt-3 grid grid-cols-2 gap-2 rounded-lg border border-line bg-surface p-3">
          {codes.map((c) => (
            <code key={c} className="select-all text-center font-mono text-[13px] text-foreground">
              {c}
            </code>
          ))}
        </div>
        <div className="mt-4 flex justify-end gap-2">
          <button
            type="button"
            onClick={copyAll}
            className="flex items-center gap-1 rounded-lg border border-line px-3 py-2 text-[13px] font-medium text-foreground transition-colors hover:bg-surface"
          >
            {copied ? <Check className="h-3.5 w-3.5 text-success" /> : <Copy className="h-3.5 w-3.5" />}
            {copied ? t("common.copied") : t("admin:mfa.copyAll")}
          </button>
          <button
            type="button"
            onClick={onClose}
            className="rounded-lg bg-accent px-3 py-2 text-[13px] font-medium text-white transition-colors hover:bg-accent/90"
          >
            {t("admin:mfa.done")}
          </button>
        </div>
      </div>
    </div>
  );
}

export default function MFASettingsPage() {
  const router = useRouter();
  const toast = useToast();
  const { t } = useI18n();
  const steps = [t("admin:mfa.stepSetup"), t("admin:mfa.stepVerify"), t("admin:mfa.stepCodes")];

  const [statusLoading, setStatusLoading] = useState(true);
  const [statusError, setStatusError] = useState<string | null>(null);
  const [enabled, setEnabled] = useState<boolean | null>(null);

  // 向导状态
  const [step, setStep] = useState<1 | 2 | 3>(1);
  const [setup, setSetup] = useState<MFASetup | null>(null);
  const [setupLoading, setSetupLoading] = useState(false);
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [setupError, setSetupError] = useState<string | null>(null);
  const [savedConfirmed, setSavedConfirmed] = useState(false);

  // 已启用态的管理操作
  const [regeneratedCodes, setRegeneratedCodes] = useState<string[] | null>(null);
  const [regenOpen, setRegenOpen] = useState(false);
  const [regenCode, setRegenCode] = useState("");
  const [disableOpen, setDisableOpen] = useState(false);
  const [disableCode, setDisableCode] = useState("");

  const loadStatus = () => {
    setStatusLoading(true);
    setStatusError(null);
    fetchMFAStatus()
      .then((s) => setEnabled(s.enabled))
      .catch((e: Error) => setStatusError(e.message))
      .finally(() => setStatusLoading(false));
  };

  useEffect(() => {
    (async () => {
      setStatusLoading(true);
      setStatusError(null);
      try {
        const s = await fetchMFAStatus();
        setEnabled(s.enabled);
      } catch (e) {
        setStatusError((e as Error).message);
      } finally {
        setStatusLoading(false);
      }
    })();
  }, []);

  const beginSetup = () => {
    setSetupLoading(true);
    setSetupError(null);
    setupMFA()
      .then((s) => {
        setSetup(s);
        setStep(1);
      })
      .catch((e: Error) => setSetupError(e.message))
      .finally(() => setSetupLoading(false));
  };

  const verifyAndEnable = () => {
    setBusy(true);
    setSetupError(null);
    enableMFA(code)
      .then(() => {
        setStep(3);
        toast.success(t("admin:mfa.toastEnabled"));
      })
      .catch((e: Error) => setSetupError(e.message))
      .finally(() => setBusy(false));
  };

  const finish = () => {
    setEnabled(true);
    setSetup(null);
    setCode("");
    router.push(ROUTES.admin.dashboard);
  };

  const doRegenerate = () => {
    setBusy(true);
    regenerateRecoveryCodes(regenCode)
      .then((r) => {
        setRegeneratedCodes(r.recovery_codes);
        setRegenOpen(false);
        setRegenCode("");
        toast.success(t("admin:mfa.toastRegenerated"));
      })
      .catch((e: Error) => toast.error(e.message))
      .finally(() => setBusy(false));
  };

  const doDisable = () => {
    setBusy(true);
    disableMFA(disableCode)
      .then(() => {
        setEnabled(false);
        setDisableOpen(false);
        setDisableCode("");
        toast.success(t("admin:mfa.toastDisabled"));
      })
      .catch((e: Error) => toast.error(e.message))
      .finally(() => setBusy(false));
  };

  const cancel = () => router.push(ROUTES.admin.dashboard);

  return (
    <div>
      <PageHeader
        breadcrumbs={[{ label: t("admin:dash.title"), href: ROUTES.admin.dashboard }, { label: t("admin:nav.items.mfa") }]}
        title={t("admin:nav.items.mfa")}
        description={t("admin:mfa.desc")}
        actions={
          <Link
            href={ROUTES.admin.dashboard}
            className="rounded-lg border border-line px-3 py-2 text-[13px] font-medium text-foreground transition-colors hover:bg-surface"
          >
            {t("admin:mfa.backToConsole")}
          </Link>
        }
      />

      {statusError && (
        <div className="mb-6">
          <ErrorBar message={statusError} onRetry={loadStatus} />
        </div>
      )}

      {statusLoading && (
        <div className="space-y-3">
          <Skeleton className="h-4 w-40" />
          <Skeleton className="h-32 w-full rounded-xl" />
          <Skeleton className="h-32 w-full rounded-xl" />
        </div>
      )}

      {/* 已启用：管理态 */}
      {!statusLoading && enabled === true && (
        <div className="space-y-4">
          <div className="flex items-center gap-3 rounded-xl border border-success/30 bg-success/10 p-5">
            <ShieldCheck className="h-6 w-6 text-success" />
            <div>
              <p className="text-[15px] font-medium text-foreground">{t("admin:mfa.enabledTitle")}</p>
              <p className="text-[13px] text-muted">{t("admin:mfa.enabledDesc")}</p>
            </div>
          </div>

          <div className="rounded-xl border border-line bg-surface-raised p-5">
            <div className="flex items-center justify-between">
              <h3 className="text-[15px] font-semibold text-foreground">{t("admin:mfa.recoveryTitle")}</h3>
              <button
                type="button"
                onClick={() => setRegenOpen(true)}
                className="flex items-center gap-1 rounded-lg border border-line px-3 py-2 text-[13px] font-medium text-foreground transition-colors hover:bg-surface"
              >
                <RefreshCw className="h-3.5 w-3.5" /> {t("admin:mfa.regen")}
              </button>
            </div>
            <p className="mt-2 text-[13px] text-muted">
              {t("admin:mfa.regenWarning")}
            </p>
          </div>

          <div className="rounded-xl border border-line bg-surface-raised p-5">
            <div className="flex items-center justify-between">
              <h3 className="text-[15px] font-semibold text-foreground">{t("admin:mfa.disableTitle")}</h3>
              <button
                type="button"
                onClick={() => setDisableOpen(true)}
                className="flex items-center gap-1 rounded-lg border border-error/40 px-3 py-2 text-[13px] font-medium text-error transition-colors hover:bg-error/10"
              >
                <ShieldOff className="h-3.5 w-3.5" /> {t("admin:mfa.disableAction")}
              </button>
            </div>
            <p className="mt-2 text-[13px] text-muted">{t("admin:mfa.disableDesc")}</p>
          </div>
        </div>
      )}

      {/* 未启用：三步向导 */}
      {!statusLoading && enabled === false && (
        <div className="rounded-xl border border-line bg-surface-raised p-6">
          {/* 步骤指示 */}
          <ol className="mb-6 flex items-center gap-2">
            {steps.map((label, i) => {
              const n = (i + 1) as 1 | 2 | 3;
              const active = n === step;
              const done = n < step;
              return (
                <li key={label} className="flex flex-1 items-center gap-2">
                  <span
                    className={`flex h-7 w-7 shrink-0 items-center justify-center rounded-full text-[13px] font-medium ${
                      done
                        ? "bg-success text-white"
                        : active
                          ? "bg-accent text-white"
                          : "bg-surface text-muted"
                    }`}
                  >
                    {done ? <Check className="h-4 w-4" /> : n}
                  </span>
                  <span className={`text-[13px] ${active ? "font-medium text-foreground" : "text-muted"}`}>{label}</span>
                  {i < steps.length - 1 && <span className="ml-1 h-px flex-1 bg-line" />}
                </li>
              );
            })}
          </ol>

          {setupError && <div className="mb-4"><ErrorBar message={setupError} /></div>}

          {/* Step 1 */}
          {step === 1 && (
            <div>
              {setupLoading && <Skeleton className="h-48 w-full rounded-lg" />}
              {setup && (
                <div className="flex flex-col gap-5 sm:flex-row">
                  <div className="flex flex-col items-center gap-2">
                    <div className="rounded-xl border border-line bg-white p-3">
                      <QRCodeSVG value={setup.otpauth_uri} size={168} />
                    </div>
                    <p className="text-[12px] text-muted">{t("admin:mfa.scanHint")}</p>
                  </div>
                  <div className="flex-1">
                    <p className="text-[14px] text-foreground">{t("admin:mfa.manualKey")}</p>
                    <div className="mt-2">
                      <SecretField value={setup.secret} />
                    </div>
                    <p className="mt-3 text-[13px] text-muted">
                      {t("admin:mfa.manualKeyHint")}
                    </p>
                    <div className="mt-5 flex gap-2">
                      <button
                        type="button"
                        onClick={cancel}
                        className="rounded-lg border border-line px-4 py-2 text-[13px] font-medium text-foreground transition-colors hover:bg-surface"
                      >
                        {t("common.cancel")}
                      </button>
                      <button
                        type="button"
                        onClick={() => setStep(2)}
                        className="rounded-lg bg-accent px-4 py-2 text-[13px] font-medium text-white transition-colors hover:bg-accent/90"
                      >
                        {t("admin:mfa.next")}
                      </button>
                    </div>
                  </div>
                </div>
              )}
              {!setup && !setupLoading && (
                <div className="flex flex-col items-center gap-3 py-6">
                  <ShieldCheck className="h-10 w-10 text-accent" />
                  <p className="text-[14px] text-foreground">{t("admin:mfa.enableTitle")}</p>
                  <button
                    type="button"
                    onClick={beginSetup}
                    className="rounded-lg bg-accent px-4 py-2 text-[13px] font-medium text-white transition-colors hover:bg-accent/90"
                  >
                    {t("admin:mfa.startSetup")}
                  </button>
                  <button type="button" onClick={cancel} className="text-[13px] text-muted hover:underline">
                    {t("admin:mfa.notNow")}
                  </button>
                </div>
              )}
            </div>
          )}

          {/* Step 2 */}
          {step === 2 && (
            <div className="max-w-sm">
              <label className="text-[14px] text-foreground">{t("admin:mfa.codeLabel")}</label>
              <input
                value={code}
                onChange={(e) => setCode(e.target.value.replace(/\D/g, "").slice(0, 6))}
                inputMode="numeric"
                placeholder="000000"
                className="mt-2 w-full rounded-lg border border-line bg-surface px-3 py-2.5 text-center font-mono text-[20px] tracking-[0.4em] text-foreground outline-none focus:border-accent"
              />
              <div className="mt-5 flex gap-2">
                <button
                  type="button"
                  onClick={() => setStep(1)}
                  disabled={busy}
                  className="rounded-lg border border-line px-4 py-2 text-[13px] font-medium text-foreground transition-colors hover:bg-surface disabled:opacity-50"
                >
                  {t("admin:mfa.prev")}
                </button>
                <button
                  type="button"
                  onClick={verifyAndEnable}
                  disabled={busy || code.length !== 6}
                  className="flex-1 rounded-lg bg-accent px-4 py-2 text-[13px] font-medium text-white transition-colors hover:bg-accent/90 disabled:opacity-50"
                >
                  {busy ? t("admin:mfa.verifying") : t("admin:mfa.verifyEnable")}
                </button>
              </div>
            </div>
          )}

          {/* Step 3 */}
          {step === 3 && setup && (
            <div>
              <div className="flex items-center gap-2 text-[14px] font-medium text-success">
                <Check className="h-4 w-4" /> {t("admin:mfa.enabledTitle")}
              </div>
              <p className="mt-2 text-[13px] text-muted">{t("admin:mfa.recoveryDesc")}</p>
              <div className="mt-3 grid grid-cols-2 gap-2 rounded-lg border border-line bg-surface p-3">
                {setup.recovery_codes.map((c) => (
                  <code key={c} className="select-all text-center font-mono text-[13px] text-foreground">
                    {c}
                  </code>
                ))}
              </div>
              <label className="mt-4 flex items-start gap-2 text-[13px] text-muted">
                <input
                  type="checkbox"
                  checked={savedConfirmed}
                  onChange={(e) => setSavedConfirmed(e.target.checked)}
                  className="mt-0.5 accent-[var(--accent)]"
                />
                {t("admin:mfa.savedConfirm")}
              </label>
              <div className="mt-5 flex gap-2">
                <button
                  type="button"
                  onClick={cancel}
                  disabled={!savedConfirmed}
                  className="rounded-lg border border-line px-4 py-2 text-[13px] font-medium text-foreground transition-colors hover:bg-surface disabled:opacity-50"
                >
                  {t("common.cancel")}
                </button>
                <button
                  type="button"
                  onClick={finish}
                  disabled={!savedConfirmed}
                  className="rounded-lg bg-accent px-4 py-2 text-[13px] font-medium text-white transition-colors hover:bg-accent/90 disabled:opacity-50"
                >
                  {t("admin:mfa.done")}
                </button>
              </div>
            </div>
          )}
        </div>
      )}

      {/* 重新生成恢复码：输入动态码确认 */}
      <ConfirmDialog
        open={regenOpen}
        title={t("admin:mfa.regenDialogTitle")}
        description={
          <div className="space-y-2">
            <p className="flex items-center gap-1 text-warning">
              <AlertTriangle className="h-4 w-4" /> {t("admin:mfa.regenDialogWarning")}
            </p>
            <label className="block text-foreground">{t("admin:mfa.codeConfirmLabel")}</label>
            <input
              value={regenCode}
              onChange={(e) => setRegenCode(e.target.value.replace(/\D/g, "").slice(0, 6))}
              inputMode="numeric"
              placeholder="000000"
              className="w-full rounded-lg border border-line bg-surface px-3 py-2 text-center font-mono text-[18px] tracking-[0.4em] text-foreground outline-none focus:border-accent"
            />
          </div>
        }
        confirmText={t("admin:mfa.regen")}
        danger
        busy={busy}
        onConfirm={doRegenerate}
        onCancel={() => !busy && setRegenOpen(false)}
      />

      {/* 关闭两步验证：输入动态码确认 */}
      <ConfirmDialog
        open={disableOpen}
        title={t("admin:mfa.disableTitle")}
        description={
          <div className="space-y-2">
            <p className="flex items-center gap-1 text-error">
              <AlertTriangle className="h-4 w-4" /> {t("admin:mfa.disableDialogWarning")}
            </p>
            <label className="block text-foreground">{t("admin:mfa.codeConfirmLabel")}</label>
            <input
              value={disableCode}
              onChange={(e) => setDisableCode(e.target.value.replace(/\D/g, "").slice(0, 6))}
              inputMode="numeric"
              placeholder="000000"
              className="w-full rounded-lg border border-line bg-surface px-3 py-2 text-center font-mono text-[18px] tracking-[0.4em] text-foreground outline-none focus:border-accent"
            />
          </div>
        }
        confirmText={t("admin:mfa.disableAction")}
        danger
        busy={busy}
        onConfirm={doDisable}
        onCancel={() => !busy && setDisableOpen(false)}
      />

      {regeneratedCodes && <RecoveryCodesPanel codes={regeneratedCodes} onClose={() => setRegeneratedCodes(null)} />}
    </div>
  );
}
