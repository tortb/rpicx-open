"use client";

import { AlertTriangle, Check, LoaderCircle } from "lucide-react";

export type WizardStepState = "todo" | "active" | "busy" | "done" | "error";

export type WizardStep = { label: string; state: WizardStepState; hint?: string };

/**
 * 分步向导的步骤条：填写 → 校验 → 完成，每步都有可辨状态。
 * 移动端允许换行，但保持从左到右的阅读顺序，不用横向滚动。
 */
export function WizardSteps({ steps, ariaLabel }: { steps: WizardStep[]; ariaLabel: string }) {
  return (
    <ol aria-label={ariaLabel} className="flex flex-wrap items-center gap-x-2 gap-y-1.5 text-[11px]">
      {steps.map((step, i) => (
        <li key={step.label} className="flex items-center gap-2">
          <span
            aria-current={step.state === "error" || step.state === "active" || step.state === "busy" ? "step" : undefined}
            className={`inline-flex min-h-6 items-center gap-1.5 rounded-full px-2.5 font-medium ${
              step.state === "done" ? "bg-success/10 text-success"
                : step.state === "error" ? "bg-error-soft text-error"
                  : step.state === "active" || step.state === "busy" ? "bg-accent-soft text-accent"
                    : "text-muted"
            }`}
          >
            {step.state === "done" ? <Check size={11} aria-hidden />
              : step.state === "error" ? <AlertTriangle size={11} aria-hidden />
                : step.state === "busy" ? <LoaderCircle size={11} className="animate-spin" aria-hidden />
                  : <span className="tabular-nums">{i + 1}</span>}
            {step.label}
          </span>
          {i < steps.length - 1 && <span aria-hidden="true" className="h-px w-3 bg-line" />}
        </li>
      ))}
    </ol>
  );
}
