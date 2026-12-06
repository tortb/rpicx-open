"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { Compass, Home } from "lucide-react";
import { useI18n } from "@/lib/i18n/provider";
import { ROUTES } from "@/lib/routes";
import { ErrorScreen } from "@/components/error-screen";
import { Button } from "@/components/ui/primitives";

export default function NotFound() {
  const { t } = useI18n();
  const router = useRouter();

  return (
    <ErrorScreen
      code="404"
      glyph={<Compass size={26} strokeWidth={1.7} />}
      title={t("errors:pageNotFoundTitle")}
      description={t("errors:pageNotFoundDesc")}
      actions={
        <>
          <Button variant="secondary" onClick={() => router.back()}>
            {t("errors:goBack")}
          </Button>
          <Link href={ROUTES.home}>
            <Button icon={<Home size={16} />}>{t("errors:goHome")}</Button>
          </Link>
          <Link
            href={ROUTES.contact}
            data-testid="notfound-contact-link"
            className="self-center text-sm text-muted underline underline-offset-2 transition-colors hover:text-foreground"
          >
            {t("site:footer.contact")}
          </Link>
        </>
      }
    />
  );
}
