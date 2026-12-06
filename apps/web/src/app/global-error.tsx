"use client";

import { getActiveI18n } from "@/lib/i18n/config";

/**
 * 全局错误边界：会替换 root layout，因此此处不依赖 Provider / Tailwind，
 * 全部使用内联样式与系统字体，保证极端情况下也有可读、可操作的页面（不白屏）。
 * 文案仍走 i18n，但取 getActiveI18n() 的独立实例（Provider 随 root layout 一起被换掉时，
 * 它会惰性自建实例并按 cookie / navigator 判语言），服务端拿不到则回落 zh-CN。
 */
export default function GlobalError({ reset }: { error: Error & { digest?: string }; reset: () => void }) {
  const i18n = getActiveI18n();
  const page = {
    minHeight: "100dvh",
    margin: 0,
    display: "flex",
    alignItems: "center",
    justifyContent: "center",
    padding: "24px",
    fontFamily:
      '-apple-system, BlinkMacSystemFont, "SF Pro Text", "PingFang SC", "Source Han Sans SC", system-ui, sans-serif',
  } as const;

  return (
    <html lang={i18n.language || "zh-CN"}>
      <body style={{ margin: 0, background: "#fbfbfd", color: "#1d1d1f" }}>
        <style>{`
          @media (prefers-color-scheme: dark) {
            body { background: #15171a !important; color: #f5f5f7 !important; }
            .ge-card { background: #26292e !important; border-color: rgba(235,235,245,0.14) !important; }
            .ge-muted { color: #a1a1a8 !important; }
          }
        `}</style>
        <main style={page}>
          <div
            className="ge-card"
            style={{
              maxWidth: 420,
              width: "100%",
              textAlign: "center",
              background: "#ffffff",
              border: "1px solid rgba(60,60,67,0.16)",
              borderRadius: 20,
              padding: "40px 32px",
              boxShadow: "0 20px 48px rgba(20,28,38,0.16)",
            }}
          >
            <div
              style={{
                width: 56,
                height: 56,
                margin: "0 auto 16px",
                borderRadius: 999,
                display: "flex",
                alignItems: "center",
                justifyContent: "center",
                background: "rgba(215,0,21,0.10)",
              }}
            >
              <svg width="26" height="26" viewBox="0 0 24 24" fill="none" aria-hidden="true">
                <path
                  d="M12 3.2 22 20H2L12 3.2Z"
                  stroke="#d70015"
                  strokeWidth="1.7"
                  strokeLinejoin="round"
                />
                <path d="M12 9.5v4.2" stroke="#d70015" strokeWidth="1.7" strokeLinecap="round" />
                <circle cx="12" cy="16.6" r="1" fill="#d70015" />
              </svg>
            </div>
            <h1 style={{ fontSize: 19, fontWeight: 600, margin: "0 0 6px", letterSpacing: "-0.01em" }}>
              {i18n.t("errors:errorTitle")}
            </h1>
            <p className="ge-muted" style={{ fontSize: 13, lineHeight: 1.6, color: "#6e6e73", margin: "0 0 20px" }}>
              {i18n.t("errors:globalErrorDesc")}
            </p>
            <button
              type="button"
              onClick={() => reset()}
              style={{
                height: 44,
                padding: "0 20px",
                borderRadius: 999,
                border: "none",
                background: "#0a6ed1",
                color: "#ffffff",
                fontSize: 14,
                fontWeight: 600,
                cursor: "pointer",
              }}
            >
              {i18n.t("errors:reload")}
            </button>
          </div>
        </main>
      </body>
    </html>
  );
}
