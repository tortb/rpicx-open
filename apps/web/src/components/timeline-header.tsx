"use client";

import { LayoutGrid, Calendar, Clock, List } from "lucide-react";
import { useI18n } from "@/lib/i18n/provider";

export type ZoomLevel = "years" | "months" | "days" | "all";

const LEVELS: { key: ZoomLevel; labelKey: string; icon: typeof Calendar }[] = [
  { key: "years", labelKey: "common:library.zoomYear", icon: Calendar },
  { key: "months", labelKey: "common:library.zoomMonth", icon: Clock },
  { key: "days", labelKey: "common:library.zoomDay", icon: LayoutGrid },
  { key: "all", labelKey: "common:common.all", icon: List },
];

export function TimelineHeader({ zoom, onZoomChange, totalCount }: { zoom: ZoomLevel; onZoomChange: (z: ZoomLevel) => void; totalCount?: number }) {
  const { t } = useI18n();
  return (
    <header className="sticky top-0 z-20 flex items-center justify-between border-b border-line/80 bg-background/80 px-5 py-3 backdrop-blur-2xl">
      <div className="flex items-baseline gap-2">
        <h1 className="text-[22px] font-bold tracking-[-0.02em] text-foreground">{t("common:library.tabFiles")}</h1>
        {totalCount !== undefined && totalCount > 0 && (
          <span className="text-[14px] font-normal text-muted">{totalCount.toLocaleString()}</span>
        )}
      </div>
      <div className="flex rounded-xl bg-surface p-0.5 shadow-sm">
        {LEVELS.map((lvl) => (
          <button
            key={lvl.key}
            onClick={() => onZoomChange(lvl.key)}
            className={`flex items-center gap-1 rounded-[10px] px-3.5 py-1.5 text-[12px] font-medium transition-all duration-200 ${
              zoom === lvl.key
                ? "bg-background text-foreground shadow-sm"
                : "text-muted hover:text-foreground"
            }`}
            aria-pressed={zoom === lvl.key}
          >
            <lvl.icon size={13} strokeWidth={1.8} />
            {t(lvl.labelKey)}
          </button>
        ))}
      </div>
    </header>
  );
}
