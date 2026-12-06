import { AlertCircle } from "lucide-react";
import { ReactNode } from "react";
import { useI18n } from "@/lib/i18n/provider";

interface ErrorBarProps {
  message: string;
  onRetry?: () => void;
  action?: ReactNode;
}

export function ErrorBar({ message, onRetry, action }: ErrorBarProps) {
  const { t } = useI18n();
  return (
    <div className="flex items-center justify-between gap-3 rounded-lg border border-error/30 bg-error/10 px-4 py-3 text-[13px] text-error">
      <span className="flex min-w-0 items-center gap-2">
        <AlertCircle className="h-4 w-4 shrink-0" />
        <span className="min-w-0 break-words">{message}</span>
      </span>
      <div className="flex shrink-0 items-center gap-2">
        {action}
        {onRetry && (
          <button
            type="button"
            onClick={onRetry}
            className="rounded-md px-2 py-1 font-medium transition-colors hover:bg-error/15"
          >
            {t("admin:shared.retry")}
          </button>
        )}
      </div>
    </div>
  );
}
