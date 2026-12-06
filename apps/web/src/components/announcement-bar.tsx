"use client";

import { useEffect, useState } from "react";
import { X } from "lucide-react";
import { useI18n } from "@/lib/i18n/provider";

const API_BASE = process.env.NEXT_PUBLIC_API_BASE_URL ?? "http://localhost:8080/api/v1";

const STORAGE_KEY = "rpicx-announcement-dismissed";

const typeStyles: Record<string, { bg: string; text: string }> = {
  info: { bg: "var(--info)", text: "#fff" },
  warning: { bg: "var(--warning)", text: "#fff" },
  error: { bg: "var(--error)", text: "#fff" },
};

export function AnnouncementBar() {
  const { t } = useI18n();
  const [visible, setVisible] = useState(false);
  const [text, setText] = useState("");
  const [type, setType] = useState("info");

  useEffect(() => {
    fetch(`${API_BASE}/system-configs`, { cache: "no-store" })
      .then((r) => (r.ok ? r.json() : null))
      .then((data: { items?: { key: string; value: string }[] } | null) => {
        if (!data?.items) return;
        const enabled = data.items.find((i) => i.key === "site.announcement_enabled")?.value;
        const announcementText = data.items.find((i) => i.key === "site.announcement_text")?.value;
        const announcementType = data.items.find((i) => i.key === "site.announcement_type")?.value;

        if (enabled !== "true" || !announcementText) return;

        const dismissed = sessionStorage.getItem(STORAGE_KEY);
        if (dismissed === announcementText) return;

        setText(announcementText);
        setType(announcementType && typeStyles[announcementType] ? announcementType : "info");
        setVisible(true);
      })
      .catch(() => {});
  }, []);

  if (!visible) return null;

  const style = typeStyles[type] ?? typeStyles.info;

  return (
    <div
      className="flex items-center justify-between px-4 py-2.5 text-sm font-medium"
      style={{ background: style.bg, color: style.text }}
    >
      <span className="flex-1 text-center">{text}</span>
      <button
        onClick={() => {
          sessionStorage.setItem(STORAGE_KEY, text);
          setVisible(false);
        }}
        className="ml-3 shrink-0 rounded p-0.5 opacity-80 transition-opacity hover:opacity-100"
        aria-label={t("common:ui.announcementCloseAria")}
      >
        <X size={16} />
      </button>
    </div>
  );
}
