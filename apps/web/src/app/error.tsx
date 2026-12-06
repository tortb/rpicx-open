"use client";

import { AlertTriangle, Home, RotateCcw } from "lucide-react";
import { useI18n } from "@/lib/i18n/provider";
import { ROUTES } from "@/lib/routes";
import { ErrorScreen } from "@/components/error-screen";
import { Button } from "@/components/ui/primitives";

/** 路由级错误边界：捕获渲染/数据错误，绝不暴露原始堆栈或错误码。 */
export default function RouteError({ reset }: { error: Error & { digest?: string }; reset: () => void }) {
  const { t } = useI18n();

  return (
    <ErrorScreen
      code="500"
      glyph={<AlertTriangle size={26} strokeWidth={1.7} />}
      title={t("errors:errorTitle")}
      description={t("errors:errorDesc")}
      actions={
        <>
          <Button variant="secondary" icon={<Home size={16} />} onClick={() => { window.location.assign(ROUTES.home); }}>
            {t("errors:goHome")}
          </Button>
          <Button icon={<RotateCcw size={16} />} onClick={() => reset()}>
            {t("common.retry")}
          </Button>
          <a
            href={ROUTES.contact}
            data-testid="error-contact-link"
            className="self-center text-sm text-muted underline underline-offset-2 transition-colors hover:text-foreground"
          >
            {t("site:footer.contact")}
          </a>
        </>
      }
    />
  );
}
