"use client";

import { forwardRef, useState } from "react";
import { Eye, EyeOff } from "lucide-react";
import { useI18n } from "@/lib/i18n/provider";
import { TextInput } from "./ui/primitives";

/**
 * 密码输入框：带显示/隐藏切换。密码规则与后端 security.ValidatePassword 一致
 * （至少 10 位，包含大小写字母、数字与符号）。
 */
export const PasswordField = forwardRef<HTMLInputElement, {
  value: string;
  onChange: (v: string) => void;
  placeholder?: string;
  autoFocus?: boolean;
  id?: string;
  name?: string;
  invalid?: boolean;
  autoComplete?: string;
}>(function PasswordField({ value, onChange, placeholder, autoFocus, id, name, invalid, autoComplete }, ref) {
  const [show, setShow] = useState(false);
  const { t } = useI18n();
  return (
    <div className="relative">
      <TextInput
        ref={ref}
        id={id}
        name={name}
        required
        minLength={10}
        autoFocus={autoFocus}
        type={show ? "text" : "password"}
        value={value}
        autoComplete={autoComplete}
        onChange={(e) => onChange(e.target.value)}
        placeholder={placeholder}
        invalid={invalid}
        className="pr-11"
      />
      <button
        type="button"
        onClick={() => setShow(s => !s)}
        aria-label={show ? t("ui.hidePassword") : t("ui.showPassword")}
        aria-pressed={show}
        className="absolute right-2 top-1/2 flex h-9 w-9 -translate-y-1/2 items-center justify-center rounded-lg text-muted transition hover:text-foreground"
      >
        {show ? <EyeOff size={17} /> : <Eye size={17} />}
      </button>
    </div>
  );
});
