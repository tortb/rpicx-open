import { InputHTMLAttributes, ReactNode } from "react";

/** 全局统一表单项基础样式（收敛各页面重复定义的 inputCls）。 */
export const fieldInputCls =
  "w-full rounded-xl border border-line bg-surface px-4 py-2.5 text-sm text-foreground outline-none transition placeholder:text-muted/60 focus:border-accent focus:ring-2 focus:ring-accent/30";

/** 表单分组：label + 内容 + 提示文案。 */
export function Field({
  label,
  hint,
  children,
  className = "",
}: {
  label?: string;
  hint?: string;
  children: ReactNode;
  className?: string;
}) {
  return (
    <div className={className}>
      {label && (
        <label className="mb-1.5 block text-[12px] font-medium text-muted">{label}</label>
      )}
      {children}
      {hint && <p className="mt-1.5 text-[11px] leading-relaxed text-muted">{hint}</p>}
    </div>
  );
}

/** 文本输入（统一外观）。 */
export function TextInput(props: InputHTMLAttributes<HTMLInputElement>) {
  const { className = "", ...rest } = props;
  return <input {...rest} className={`${fieldInputCls} ${className}`} />;
}
