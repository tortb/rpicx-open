"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { ROUTES } from "@/lib/routes";
import { ArrowLeft, ArrowRight, Github, MailCheck } from "lucide-react";
import { useEffect, useRef, useState, type ReactNode } from "react";
import {
  API_BASE, getOAuthStatus, login, register, getAuthMethods,
  sendEmailCode, loginWithEmailCode, sendPhoneCode, loginWithPhoneCode, sendPhoneBindEmailCode,
  type OAuthStatus,
} from "@/lib/auth";
import { hardNavigate } from "@/lib/navigation";
import { PasswordField } from "./password-field";
import { PublicLocaleNav } from "./site/public-locale-nav";
import { Button, Checkbox, Field, SegmentedControl, TextInput } from "./ui/primitives";
import { useI18n } from "@/lib/i18n/provider";

type AuthFormProps = { mode: "login" | "register" };
type AuthTab = "password" | "email" | "phone";
/** 可校验字段：错误就近显示在该字段下，并按此顺序聚焦首个错误项。 */
type FieldName = "nickname" | "email" | "phone" | "code" | "password" | "confirmPassword";

function GoogleIcon() {
  return (
    <svg width="18" height="18" viewBox="0 0 24 24" xmlns="http://www.w3.org/2000/svg">
      <path d="M22.56 12.25c0-.78-.07-1.53-.2-2.25H12v4.26h5.92a5.06 5.06 0 0 1-2.2 3.32v2.77h3.57c2.08-1.92 3.28-4.74 3.28-8.1z" fill="#4285F4"/>
      <path d="M12 23c2.97 0 5.46-.98 7.28-2.66l-3.57-2.77c-.98.66-2.23 1.06-3.71 1.06-2.86 0-5.29-1.93-6.16-4.53H2.18v2.84C3.99 20.53 7.7 23 12 23z" fill="#34A853"/>
      <path d="M5.84 14.09c-.22-.66-.35-1.36-.35-2.09s.13-1.43.35-2.09V7.07H2.18C1.43 8.55 1 10.22 1 12s.43 3.45 1.18 4.93l2.85-2.22.81-.62z" fill="#FBBC05"/>
      <path d="M12 5.38c1.62 0 3.06.56 4.21 1.64l3.15-3.15C17.45 2.09 14.97 1 12 1 7.7 1 3.99 3.47 2.18 7.07l3.66 2.84c.87-2.6 3.3-4.53 6.16-4.53z" fill="#EA4335"/>
    </svg>
  );
}

function WeChatIcon() {
  return (
    <svg width="18" height="18" viewBox="0 0 24 24" xmlns="http://www.w3.org/2000/svg">
      <path d="M8.7 3C4.9 3 1.8 5.6 1.8 8.8c0 1.8 1 3.4 2.6 4.5l-.7 2.1 2.4-1.2c.8.2 1.7.4 2.6.4h.4a5.6 5.6 0 0 1-.2-1.4c0-3.1 2.9-5.6 6.5-5.6h.3C15.1 4.7 12.2 3 8.7 3Z" fill="#07C160"/>
      <path d="M22.2 13.2c0-2.7-2.6-4.8-5.8-4.8s-5.8 2.1-5.8 4.8 2.6 4.8 5.8 4.8c.7 0 1.4-.1 2-.3l2 1-.6-1.7c1.5-.9 2.4-2.3 2.4-3.8Z" fill="#07C160"/>
    </svg>
  );
}

function QQIcon() {
  return (
    <svg width="18" height="18" viewBox="0 0 24 24" xmlns="http://www.w3.org/2000/svg">
      <circle cx="12" cy="12" r="11" fill="#12B7F5"/>
      <ellipse cx="12" cy="13.6" rx="4.6" ry="5.6" fill="#fff"/>
      <circle cx="12" cy="8.6" r="3.2" fill="#fff"/>
      <circle cx="10.7" cy="8.6" r="0.7" fill="#12B7F5"/>
      <circle cx="13.3" cy="8.6" r="0.7" fill="#12B7F5"/>
      <ellipse cx="12" cy="15.4" rx="2.6" ry="3.4" fill="#12B7F5"/>
    </svg>
  );
}

const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

type AuthState = { isRegister: boolean; tab: AuthTab; phoneStage: "verify" | "bind" | "register" };
/** 每个可校验字段在当前分支下对应的输入框 id（用于聚焦首个错误项）。 */
const FOCUS_IDS: Record<FieldName, (s: AuthState) => string> = {
  nickname: (s) => (s.isRegister ? "auth-nickname" : "auth-phone-nickname"),
  email: (s) => (s.tab === "phone" && s.phoneStage === "bind" ? "auth-bind-email" : "auth-email"),
  phone: () => "auth-phone",
  code: (s) => (s.tab === "phone" ? "auth-phone-code" : "auth-email-code"),
  password: (s) => (s.tab === "phone" ? "auth-phone-password" : s.isRegister ? "auth-new-password" : "auth-password"),
  confirmPassword: (s) => (s.tab === "phone" ? "auth-bind-code" : "auth-confirm-password"),
};

export function AuthForm({ mode }: AuthFormProps) {
  const isRegister = mode === "register";
  const { t } = useI18n();
  const router = useRouter();
  const [tab, setTab] = useState<AuthTab>("password");
  const [email, setEmail] = useState("");
  const [phone, setPhone] = useState("");
  const [password, setPassword] = useState("");
  const [nickname, setNickname] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [code, setCode] = useState("");
  // 注册必须显式勾选同意《用户协议》与《隐私政策》：未勾选时后端拒绝注册。
  const [acceptedTerms, setAcceptedTerms] = useState(false);
  const [phoneStage, setPhoneStage] = useState<"verify" | "bind" | "register">("verify");
  const [countdown, setCountdown] = useState(0);
  const [errors, setErrors] = useState<Partial<Record<FieldName, string>>>({});
  // 后端返回的失败（凭证错误 / 限流 / 手机号状态）放在表单顶部，与字段级校验分开
  const [formError, setFormError] = useState("");
  const [info, setInfo] = useState("");
  const [loading, setLoading] = useState(false);
  const [oauth, setOAuth] = useState<OAuthStatus>({ github: false, google: false, wechat: false, qq: false });
  const [methods, setMethods] = useState<string[]>(["password"]);
  const timer = useRef<ReturnType<typeof setInterval> | undefined>(undefined);

  useEffect(() => () => { if (timer.current) clearInterval(timer.current); }, []);

  useEffect(() => {
    getAuthMethods().then(m => {
      setMethods(m.methods);
      if (isRegister ? m.methods.includes("email") : (!m.methods.includes("password") && m.methods.includes("email"))) setTab("email");
    }).catch(() => undefined);
    getOAuthStatus().then(setOAuth).catch(() => undefined);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- isRegister is a prop, stable for component lifetime
  }, []);

  const supportsPassword = methods.includes("password");
  const supportsEmail = methods.includes("email");
  const supportsPhone = methods.includes("phone");
  const hasOAuth = oauth.github || oauth.google || oauth.wechat || oauth.qq;
  const oauthProviders = [
    oauth.github && { id: "github", label: "GitHub", icon: <Github size={18} /> },
    oauth.google && { id: "google", label: "Google", icon: <GoogleIcon /> },
    // 厂商名是专有名词，按品牌原文呈现，不做翻译
    oauth.wechat && { id: "wechat", label: "WeChat", icon: <WeChatIcon /> },
    oauth.qq && { id: "qq", label: "QQ", icon: <QQIcon /> },
  ].filter(Boolean) as { id: string; label: string; icon: ReactNode }[];
  const supportsLoginPhone = !isRegister && supportsPhone;
  const showTabs = !isRegister && [supportsPassword, supportsEmail, supportsLoginPhone].filter(Boolean).length > 1;
  const showEmailField = isRegister || tab !== "phone" || phoneStage === "bind";
  const showPasswordField = isRegister ? tab === "email" : (tab === "password" || (!supportsEmail && tab !== "phone")) && supportsPassword;
  const showCodeField = isRegister || tab === "email" || (tab === "phone" && phoneStage === "verify");

  const startCountdown = () => {
    setCountdown(60);
    timer.current = setInterval(() => {
      setCountdown(c => { if (c <= 1) { clearInterval(timer.current); return 0; } return c - 1; });
    }, 1000);
  };

  /** 校验失败时就近显示并聚焦第一个出错字段（Spec 10「表单」要求）。 */
  const applyErrors = (next: Partial<Record<FieldName, string>>) => {
    setErrors(next);
    const first = (["nickname", "email", "phone", "code", "password", "confirmPassword", "terms"] as FieldName[])
      .find((name) => Boolean(next[name]));
    // 同一字段在不同 Tab / 手机号阶段下有不同的输入框，故按当前分支取 id
    if (first) document.getElementById(FOCUS_IDS[first]( { isRegister, tab, phoneStage }))?.focus();
    return Boolean(first);
  };

  const validate = (): boolean => {
    const next: Partial<Record<FieldName, string>> = {};
    const needEmail = showEmailField && (isRegister || tab !== "phone" || phoneStage === "bind");
    if (isRegister) {
      if (!nickname.trim()) next.nickname = t("auth:form.errNickname");
      if (!email.trim()) next.email = t("auth:form.errEmail");
      else if (!EMAIL_RE.test(email.trim())) next.email = t("auth:form.errEmail");
      if (!code.trim()) next.code = t("auth:form.errCode");
      if (!password) next.password = t("auth:form.errPassword");
      if (!confirmPassword) next.confirmPassword = t("auth:form.errPassword");
      else if (password !== confirmPassword) next.confirmPassword = t("auth:form.errMismatch");
    } else if (tab === "phone") {
      if (!phone.trim()) next.phone = t("auth:form.errPhone");
      if (phoneStage === "verify" && !code.trim()) next.code = t("auth:form.errCode");
      if (phoneStage === "bind") {
        if (!email.trim()) next.email = t("auth:form.errEmail");
        if (!confirmPassword.trim()) next.confirmPassword = t("auth:form.errCode");
      }
      if (phoneStage === "register") {
        if (!nickname.trim()) next.nickname = t("auth:form.errNickname");
        if (!password) next.password = t("auth:form.errPassword");
      }
    } else if (tab === "email") {
      if (!email.trim()) next.email = t("auth:form.errEmail");
      if (!code.trim()) next.code = t("auth:form.errCode");
    } else if (needEmail || tab === "password") {
      if (!email.trim()) next.email = t("auth:form.errEmail");
      if (!password) next.password = t("auth:form.errPassword");
    }
    return applyErrors(next);
  };

  const handleSendPhoneCode = async () => {
    if (!phone.trim()) { applyErrors({ phone: t("auth:form.errPhoneFirst") }); return; }
    if (countdown > 0) return;
    setErrors({}); setInfo(""); setFormError("");
    try { await sendPhoneCode(phone); setInfo(t("auth:form.codeSentSms")); startCountdown(); }
    catch (e) { setFormError((e as Error).message); }
  };

  const handleSendCode = async () => {
    if (!email.trim()) { applyErrors({ email: t("auth:form.errEmailCode") }); return; }
    if (countdown > 0) return;
    setErrors({}); setInfo(""); setFormError("");
    try {
      await sendEmailCode(email, "login");
      setInfo(t("auth:form.codeSentEmail"));
      startCountdown();
    } catch (e) { setFormError((e as Error).message); }
  };

  async function doSubmit() {
    // loading 期间直接返回：按钮同时 disabled，双重防重复提交
    if (loading || validate()) return;
    setFormError(""); setLoading(true);
    try {
      if (isRegister) {
        // 注册接口返回中性响应且不签发令牌：提示用户前往登录（不再自动跳转图库）。
        // registerWithTerms 额外携带 accept_terms: true（后端未勾选会拒绝注册）。
        const result = await register(email, password, nickname);
        setInfo(result.message || t("auth:form.goLogin"));
        window.setTimeout(() => router.replace(ROUTES.login), 1200);
        return;
      } else if (tab === "phone") {
        const result = await loginWithPhoneCode(phone, code, phoneStage === "bind" ? { email, email_code: confirmPassword } : phoneStage === "register" ? { password, nickname } : {});
        if (result.status === "mfa") { router.replace(`${ROUTES.login2fa}?challenge=${encodeURIComponent(result.challenge)}`); return; }
        if (result.status === "bind_required") { setPhoneStage("bind"); setFormError(t("auth:form.bindNotice")); return; }
        if (result.status === "registration_required") { setPhoneStage("register"); setFormError(t("auth:form.registerNotice")); return; }
      } else if (tab === "password" || !supportsEmail) {
        const result = await login(email, password);
        if (result.status === "mfa") {
          router.replace(`${ROUTES.login2fa}?challenge=${encodeURIComponent(result.challenge)}`);
          return;
        }
      } else {
        const result = await loginWithEmailCode(email, code);
        if (result.status === "mfa") {
          router.replace(`${ROUTES.login2fa}?challenge=${encodeURIComponent(result.challenge)}`);
          return;
        }
      }
      hardNavigate(ROUTES.library);
    } catch (e) { setFormError(e instanceof Error ? e.message : t("auth:form.errFallback")); }
    finally { setLoading(false); }
  }

  const codeButton = (
    <Button
      type="button"
      variant="secondary"
      disabled={countdown > 0 || loading}
      onClick={tab === "phone" ? handleSendPhoneCode : handleSendCode}
      icon={<MailCheck size={15} />}
      className="shrink-0"
    >
      {countdown > 0 ? `${countdown}s` : t("auth:form.getCode")}
    </Button>
  );

  return (
    <main className="flex min-h-dvh animate-page-enter flex-col items-center justify-center bg-background px-5 py-10 pb-safe text-foreground">
      <div className="w-full max-w-[420px]">
        {/* Spec 17-6：登录/注册是公开页，语言入口与首页共用同一个组件 */}
        <div className="mb-6 flex items-center justify-end">
          <PublicLocaleNav />
        </div>
        <div className="mb-8 text-center">
          <Link href="/" className="mb-6 inline-flex min-h-9 items-center gap-1.5 text-sm text-muted transition hover:text-foreground">
            <ArrowLeft size={15} /> {t("auth:form.backHome")}
          </Link>
          <p className="text-xs font-semibold uppercase tracking-[0.14em] text-accent">Rpicx</p>
          <h1 className="mt-2 text-2xl font-semibold tracking-[-0.025em] text-safe">
            {isRegister ? t("auth:form.titleRegister") : t("auth:form.titleLogin")}
          </h1>
          <p className="mt-2 text-[15px] leading-relaxed text-muted text-safe">
            {isRegister ? t("auth:form.subtitleRegister") : t("auth:form.subtitleLogin")}
          </p>
        </div>

        <form
          noValidate
          onSubmit={(event) => { event.preventDefault(); void doSubmit(); }}
          className="card-surface space-y-4 p-5 sm:p-7"
        >
          {isRegister && (
            <Field label={t("auth:form.nickname")} htmlFor="auth-nickname" error={errors.nickname}>
              <TextInput
                id="auth-nickname"
                value={nickname} onChange={(e) => setNickname(e.target.value)}
                autoComplete="nickname" placeholder={t("auth:form.nicknamePh")}
                invalid={Boolean(errors.nickname)}
              />
            </Field>
          )}

          {showEmailField && (
            <Field label={t("auth:form.email")} htmlFor="auth-email" error={errors.email}>
              <TextInput
                id="auth-email"
                type="email" inputMode="email" autoComplete={isRegister ? "email" : "username email"}
                value={email} onChange={(e) => setEmail(e.target.value)}
                placeholder={t("auth:form.emailPh")} invalid={Boolean(errors.email)}
              />
            </Field>
          )}

          {showTabs && (
            <SegmentedControl
              ariaLabel={t("auth:form.tabPassword")}
              value={tab}
              onChange={(next) => { setTab(next as AuthTab); setErrors({}); setFormError(""); }}
              items={[
                ...(supportsPassword ? [{ value: "password", label: t("auth:form.tabPassword") }] : []),
                ...(supportsEmail ? [{ value: "email", label: t("auth:form.tabEmail") }] : []),
                ...(supportsLoginPhone ? [{ value: "phone", label: t("auth:form.tabPhone") }] : []),
              ]}
            />
          )}

          {tab === "phone" && (
            <div className="space-y-4">
              {!isRegister && phoneStage === "verify" && (
                <Field label={t("auth:form.tabPhone")} htmlFor="auth-phone" error={errors.phone}>
                  <TextInput
                    id="auth-phone"
                    type="tel" inputMode="tel" autoComplete="tel"
                    value={phone} onChange={(e) => setPhone(e.target.value)}
                    invalid={Boolean(errors.phone)}
                  />
                </Field>
              )}
              {phoneStage === "bind" && (
                <Field label={t("auth:form.bindEmail")} htmlFor="auth-bind-email" error={errors.email}>
                  <TextInput
                    id="auth-bind-email" type="email" autoComplete="username email"
                    value={email} onChange={(e) => setEmail(e.target.value)}
                    invalid={Boolean(errors.email)}
                  />
                </Field>
              )}
              {phoneStage === "bind" && (
                <div className="flex items-end gap-2">
                  <Field className="min-w-0 flex-1" label={t("auth:mfa.label")} htmlFor="auth-bind-code" error={errors.confirmPassword}>
                    <TextInput
                      id="auth-bind-code"
                      inputMode="numeric" autoComplete="one-time-code"
                      value={confirmPassword} onChange={(e) => setConfirmPassword(e.target.value)}
                      invalid={Boolean(errors.confirmPassword)}
                    />
                  </Field>
                  <Button
                    type="button" variant="secondary"
                    onClick={async () => {
                      if (!email.trim()) { applyErrors({ email: t("auth:form.errEmailCode") }); return; }
                      setFormError("");
                      try { await sendPhoneBindEmailCode(email); setInfo(t("auth:form.codeSentEmailBind")); }
                      catch (e) { setFormError((e as Error).message); }
                    }}
                  >
                    {t("auth:form.getCode")}
                  </Button>
                </div>
              )}
              {phoneStage === "register" && (
                <>
                  <Field label={t("auth:form.nickname")} htmlFor="auth-phone-nickname" error={errors.nickname}>
                    <TextInput
                      id="auth-phone-nickname"
                      value={nickname} onChange={(e) => setNickname(e.target.value)}
                      autoComplete="nickname" invalid={Boolean(errors.nickname)}
                    />
                  </Field>
                  <Field label={t("auth:form.password")} error={errors.password} hint={t("auth:form.passwordHint")}>
                    <PasswordField
                      id="auth-phone-password"
                      value={password} onChange={setPassword}
                      autoComplete="new-password" invalid={Boolean(errors.password)}
                      placeholder={t("auth:form.passwordPh")}
                    />
                  </Field>
                </>
              )}
              {phoneStage === "verify" && (
                <Field label={t("auth:form.getCode")} htmlFor="auth-phone-code" error={errors.code}>
                  <div className="flex items-center gap-2">
                    <TextInput
                      id="auth-phone-code"
                      className="min-w-0 flex-1" inputMode="numeric" autoComplete="one-time-code"
                      value={code} onChange={(e) => setCode(e.target.value)}
                      invalid={Boolean(errors.code)}
                    />
                    {codeButton}
                  </div>
                </Field>
              )}
              <div className="flex flex-wrap gap-x-4 gap-y-1 text-sm">
                {phoneStage === "bind" && (
                  <button type="button" className="min-h-11 font-medium text-accent hover:underline" onClick={() => setPhoneStage("register")}>
                    {t("auth:form.switchToRegister")}
                  </button>
                )}
                {phoneStage === "register" && (
                  <button type="button" className="min-h-11 font-medium text-accent hover:underline" onClick={() => setPhoneStage("bind")}>
                    {t("auth:form.switchToBind")}
                  </button>
                )}
              </div>
            </div>
          )}

          {showPasswordField && !isRegister && (
            <div className="space-y-1.5">
              <Field label={t("auth:form.password")}>
                <PasswordField
                  id="auth-password"
                  value={password} onChange={setPassword}
                  autoComplete="current-password" invalid={Boolean(errors.password)}
                  placeholder={t("auth:form.passwordPh")}
                />
              </Field>
              {errors.password && <p className="text-safe text-[12px] text-error" role="alert">{errors.password}</p>}
              <div className="text-right">
                <Link href={ROUTES.forgotPassword} className="inline-flex min-h-9 items-center text-sm font-medium text-accent transition hover:underline">
                  {t("auth:form.forgotPassword")}
                </Link>
              </div>
            </div>
          )}

          {isRegister && showCodeField && tab === "email" && (
            <Field label={t("auth:form.getCode")} htmlFor="auth-email-code" error={errors.code}>
              <div className="flex items-center gap-2">
                <TextInput
                  id="auth-email-code"
                  className="min-w-0 flex-1" inputMode="numeric" autoComplete="one-time-code" maxLength={8}
                  value={code} onChange={(e) => setCode(e.target.value)}
                  placeholder={t("auth:form.codeEmailPh")} invalid={Boolean(errors.code)}
                />
                {codeButton}
              </div>
            </Field>
          )}

          {isRegister && tab === "email" && (
            <>
              <Field label={t("auth:form.password")} error={errors.password} hint={t("auth:form.passwordHint")}>
                <PasswordField
                  id="auth-new-password"
                  value={password} onChange={setPassword}
                  autoComplete="new-password" invalid={Boolean(errors.password)}
                  placeholder={t("auth:form.passwordPh")}
                />
              </Field>
              <Field label={t("auth:form.confirmPassword")} error={errors.confirmPassword}>
                <PasswordField
                  id="auth-confirm-password"
                  value={confirmPassword} onChange={setConfirmPassword}
                  autoComplete="new-password" invalid={Boolean(errors.confirmPassword)}
                  placeholder={t("auth:form.confirmPasswordPh")}
                />
              </Field>
            </>
          )}



          {formError && (
            <p role="alert" className="text-safe rounded-xl bg-error-soft px-4 py-3 text-sm text-error">{formError}</p>
          )}
          {info && <p className="text-safe text-sm text-success" role="status">{info}</p>}

          <Button type="submit" size="lg" loading={loading} disabled={loading} className="w-full rounded-full" icon={<ArrowRight size={17} />}>
            {isRegister ? t("auth:form.submitRegister") : t("auth:form.submitLogin")}
          </Button>

          {hasOAuth && (
            <>
              <div className="flex items-center gap-3 py-1">
                <div className="h-px flex-1 bg-line" />
                <span className="text-xs text-muted text-safe">{t("auth:form.oauthDivider")}</span>
                <div className="h-px flex-1 bg-line" />
              </div>
              <div className={`grid gap-3 ${oauthProviders.length > 1 ? "grid-cols-2" : "grid-cols-1"}`}>
                {oauthProviders.map(provider => (
                  <a key={provider.id} href={`${API_BASE}/auth/oauth/${provider.id}`}
                    className="inline-flex min-h-11 items-center justify-center gap-2.5 rounded-2xl border border-line bg-surface px-4 text-sm font-medium transition-standard hover:border-accent hover:bg-accent-soft">
                    {provider.icon}{provider.label}
                  </a>
                ))}
              </div>
            </>
          )}

          {!supportsPassword && !supportsEmail && !hasOAuth && (
            <p className="py-4 text-center text-sm text-muted text-safe">{t("auth:form.noMethods")}</p>
          )}
        </form>

        <p className="mt-6 text-center text-sm text-muted text-safe">
          {isRegister ? t("auth:form.haveAccount") : t("auth:form.noAccount")}{" "}
          <Link href={isRegister ? ROUTES.login : ROUTES.register} className="font-medium text-accent transition hover:underline">
            {isRegister ? t("auth:form.goLogin") : t("auth:form.goRegister")}
          </Link>
        </p>
      </div>
    </main>
  );
}
