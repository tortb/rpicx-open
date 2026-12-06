"use client";

import { useMemo, useState, useSyncExternalStore } from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import {
  LayoutDashboard, Users, ShieldCheck,
  Database, Key, Settings, Webhook, ScrollText,
  Shield, ChevronLeft, Mail, Fingerprint, Menu, X,
  Activity, PanelLeftClose, PanelLeftOpen,
  ShieldAlert, Ban, ChevronDown, Search, Bell, LogOut, Info,
} from "lucide-react";
import { ThemeToggle } from "@/components/theme-toggle";
import { LocaleSwitcher } from "@/components/locale-switcher";
import { ToastProvider } from "@/components/ui/toast";
import { Popover } from "@/components/ui/overlay";
import { Menu as ActionMenu } from "@/components/ui/menu";
import { EmptyState } from "@/components/ui/primitives";
import { RouteProgress } from "@/components/route-progress";
import { ROUTES } from "@/lib/routes";
import { useAuth } from "@/lib/auth-context";
import { useI18n } from "@/lib/i18n/provider";

const COLLAPSED_STORAGE_KEY = "rpicx-admin-nav-collapsed";
const SECTIONS_STORAGE_KEY = "rpicx-admin-nav-sections";
const COLLAPSED_EVENT = "rpicx-admin-nav-collapsed-change";
const SECTIONS_EVENT = "rpicx-admin-nav-sections-change";

function subscribeCollapsed(callback: () => void) {
  window.addEventListener("storage", callback);
  window.addEventListener(COLLAPSED_EVENT, callback);
  return () => {
    window.removeEventListener("storage", callback);
    window.removeEventListener(COLLAPSED_EVENT, callback);
  };
}

function getCollapsedSnapshot() {
  try {
    return window.localStorage.getItem(COLLAPSED_STORAGE_KEY) === "1";
  } catch {
    return false;
  }
}

// 分组折叠状态同样存 localStorage，用 useSyncExternalStore 读取，避免 effect 内 setState。
function subscribeSections(callback: () => void) {
  window.addEventListener("storage", callback);
  window.addEventListener(SECTIONS_EVENT, callback);
  return () => {
    window.removeEventListener("storage", callback);
    window.removeEventListener(SECTIONS_EVENT, callback);
  };
}

function getSectionsSnapshot(): string {
  try {
    return window.localStorage.getItem(SECTIONS_STORAGE_KEY) ?? "[]";
  } catch {
    return "[]";
  }
}

function writeSections(keys: string[]) {
  try {
    window.localStorage.setItem(SECTIONS_STORAGE_KEY, JSON.stringify(keys));
  } catch { /* ignore */ }
  window.dispatchEvent(new Event(SECTIONS_EVENT));
}

type NavItem = { href: string; labelKey: string; icon: typeof LayoutDashboard };
type NavSection = { key: string; labelKey: string; items: NavItem[] };

const SECTIONS: NavSection[] = [
  { key: "overview", labelKey: "overview", items: [{ href: ROUTES.admin.dashboard, labelKey: "dashboard", icon: LayoutDashboard }] },
  { key: "content", labelKey: "content", items: [
    { href: ROUTES.admin.users, labelKey: "users", icon: Users },
    { href: ROUTES.admin.moderation, labelKey: "moderation", icon: ShieldCheck },
    { href: ROUTES.admin.urlBans, labelKey: "urlBans", icon: Ban },
    { href: ROUTES.admin.auditLogs, labelKey: "auditLogs", icon: ScrollText },
  ]},
  { key: "logs", labelKey: "logs", items: [
    { href: ROUTES.admin.logs.violations, labelKey: "logViolations", icon: Shield },
    { href: ROUTES.admin.logs.userActions, labelKey: "logUserActions", icon: Users },
    { href: ROUTES.admin.logs.apiAccess, labelKey: "logApiAccess", icon: Activity },
    { href: ROUTES.admin.logs.adminAccess, labelKey: "logAdminAccess", icon: ScrollText },
    { href: ROUTES.admin.logs.retention, labelKey: "logRetention", icon: Database },
  ] },
  { key: "config", labelKey: "config", items: [
    { href: ROUTES.admin.storageConfigs, labelKey: "storageConfigs", icon: Database },
    { href: ROUTES.admin.oauthConfigs, labelKey: "oauthConfigs", icon: Key },
    { href: ROUTES.admin.systemConfigs, labelKey: "systemConfigs", icon: Settings },
    { href: ROUTES.admin.webhooks, labelKey: "webhooks", icon: Webhook },
    { href: ROUTES.admin.loginConfig, labelKey: "loginConfig", icon: Mail },
    { href: ROUTES.admin.siteInfo, labelKey: "siteInfo", icon: Info },
    { href: ROUTES.admin.moderationConfigs, labelKey: "moderationConfigs", icon: Shield },
  ]},
  { key: "waf", labelKey: "waf", items: [
    { href: ROUTES.admin.waf, labelKey: "wafRules", icon: ShieldAlert },
  ]},
  { key: "account", labelKey: "account", items: [
    { href: ROUTES.admin.mfa, labelKey: "mfa", icon: Fingerprint },
    { href: ROUTES.admin.rbac, labelKey: "rbac", icon: Key },
  ]},
];const ALL_ITEMS = SECTIONS.flatMap((sec) => sec.items.map((i) => ({ ...i, sectionKey: sec.labelKey })));

function sectionOf(pathname: string): NavSection | undefined {
  return SECTIONS.find((s) =>
    s.items.some((item) => pathname === item.href || pathname.startsWith(item.href + "/"))
  );
}

function AdminNav({
  pathname,
  onNavigate,
  collapsed = false,
}: {
  pathname: string;
  onNavigate?: () => void;
  collapsed?: boolean;
}) {
  const { t } = useI18n();
  const [query, setQuery] = useState("");
  const sectionsRaw = useSyncExternalStore(subscribeSections, getSectionsSnapshot, () => "[]");
  const collapsedSections = useMemo(() => {
    try {
      return new Set<string>(JSON.parse(sectionsRaw) as string[]);
    } catch {
      return new Set<string>();
    }
  }, [sectionsRaw]);

  // 当前页面所属分组始终展开（渲染期派生，无需 effect）
  const activeKey = sectionOf(pathname)?.key;
  const isSectionCollapsed = (key: string) => key !== activeKey && collapsedSections.has(key);
  const toggleSection = (key: string) => {
    const next = collapsedSections.has(key)
      ? [...collapsedSections].filter((k) => k !== key)
      : [...collapsedSections, key];
    writeSections(next);
  };

  const results = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return null;
    // 按当前语言的标签匹配，同时允许直接用路由片段搜（如 "orders"）
    return ALL_ITEMS.filter((i) =>
      t(`admin:nav.items.${i.labelKey}`).toLowerCase().includes(q) ||
      t(`admin:nav.sections.${i.sectionKey}`).toLowerCase().includes(q) ||
      i.href.toLowerCase().includes(q)
    );
  }, [query, t]);

  const linkCls = (active: boolean, collapsedRail: boolean) =>
    `flex min-h-9 items-center gap-2.5 rounded-lg py-1.5 text-[13px] font-medium transition-colors ${
      collapsedRail ? "justify-center px-0" : "px-3"
    } ${active ? "bg-accent-soft text-accent" : "text-foreground hover:bg-surface"}`;

  return (
    <nav className={`space-y-3 ${collapsed ? "px-2" : ""}`} aria-label={t("ui.adminTitle")}>
      <Link
        href={ROUTES.home}
        onClick={onNavigate}
        title={t("nav.backHome")}
        className={`flex items-center gap-1.5 px-3 py-1 text-[13px] text-muted transition hover:text-foreground ${collapsed ? "justify-center !px-0" : ""}`}
      >
        <ChevronLeft size={15} /> {!collapsed && t("nav.backHome")}
      </Link>

      {!collapsed && (
        <div className="px-1">
          <div className="flex items-center gap-2 rounded-xl border border-line bg-surface px-2.5">
            <Search size={14} className="shrink-0 text-muted" />
            <input
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder={t("ui.menuSearch")}
              aria-label={t("ui.menuSearch")}
              data-testid="admin-nav-search"
              className="h-9 min-w-0 flex-1 bg-transparent text-[13px] text-foreground outline-none placeholder:text-muted/70"
            />
            {query && (
              <button type="button" onClick={() => setQuery("")} aria-label={t("common.clear")} className="text-muted hover:text-foreground">
                <X size={13} />
              </button>
            )}
          </div>
        </div>
      )}

      {results ? (
        <div className="space-y-0.5 px-1" data-testid="admin-nav-results">
          {results.length === 0 && (
            <p className="px-3 py-2 text-[12px] text-muted">{t("ui.noResults")}</p>
          )}
          {results.map((item) => {
            const active = pathname === item.href || pathname.startsWith(item.href + "/");
            return (
              <Link key={item.href} href={item.href} onClick={onNavigate} className={`${linkCls(active, false)} !px-2`}>
                <item.icon size={15} strokeWidth={1.8} className="shrink-0" />
                <span className="min-w-0 flex-1 truncate">{t(`admin:nav.items.${item.labelKey}`)}</span>
                <span className="shrink-0 text-[10px] text-muted">{t(`admin:nav.sections.${item.sectionKey}`)}</span>
              </Link>
            );
          })}
        </div>
      ) : (
        SECTIONS.map((section) => {
          const isCollapsed = !collapsed && isSectionCollapsed(section.key);
          const activeInSection = activeKey === section.key;
          const sectionLabel = t(`admin:nav.sections.${section.labelKey}`);
          return (
            <div key={section.key}>
              <button
                type="button"
                onClick={() => toggleSection(section.key)}
                aria-expanded={!isCollapsed}
                title={collapsed ? sectionLabel : t("ui.toggleSection")}
                className={`flex w-full items-center gap-1 px-3 py-0.5 text-[10px] font-medium tracking-wide text-muted uppercase transition hover:text-foreground ${collapsed ? "justify-center !px-0" : ""}`}
              >
                {collapsed ? (
                  sectionLabel.slice(0, 1)
                ) : (
                  <>
                    <span className="flex-1 truncate text-left">{sectionLabel}</span>
                    <ChevronDown size={12} className={`transition-transform ${isCollapsed ? "-rotate-90" : ""}`} />
                  </>
                )}
              </button>
              {(collapsed || !isCollapsed) &&
                section.items.map((item) => {
                  const active = pathname === item.href || pathname.startsWith(item.href + "/");
                  return (
                    <Link
                      key={item.href}
                      href={item.href}
                      onClick={onNavigate}
                      title={collapsed ? t(`admin:nav.items.${item.labelKey}`) : undefined}
                      aria-current={active ? "page" : undefined}
                      className={linkCls(active, collapsed)}
                    >
                      <item.icon size={15} strokeWidth={1.8} className="shrink-0" />
                      {!collapsed && <span className="truncate">{t(`admin:nav.items.${item.labelKey}`)}</span>}
                      {!collapsed && active && activeInSection && <span className="ml-auto h-1.5 w-1.5 rounded-full bg-accent" />}
                    </Link>
                  );
                })}
            </div>
          );
        })
      )}
    </nav>
  );
}

function AdminTopbar({ pathname }: { pathname: string }) {
  const { t } = useI18n();
  const { logout, user } = useAuth();
  const router = useRouter();
  const active = sectionOf(pathname);
  const current = active?.items.find((i) => pathname === i.href || pathname.startsWith(i.href + "/"));

  return (
    <header className="sticky top-0 z-sticky hidden items-center gap-4 border-b border-line px-6 py-2.5 glass-thin lg:flex">
      <nav aria-label="breadcrumb" className="flex min-w-0 items-center gap-2 text-[13px]">
        <span className="shrink-0 text-muted">{t("ui.adminTitle")}</span>
        {active && (
          <>
            <span className="shrink-0 text-muted">/</span>
            <span className="shrink-0 text-muted">{t(`admin:nav.sections.${active.labelKey}`)}</span>
          </>
        )}
        {current && (
          <>
            <span className="shrink-0 text-muted">/</span>
            <span className="truncate font-medium text-foreground">{t(`admin:nav.items.${current.labelKey}`)}</span>
          </>
        )}
      </nav>

      <div className="ml-auto flex items-center gap-2">
        <Popover
          align="end"
          ariaLabel={t("ui.notifications")}
          trigger={
            <button
              type="button"
              aria-label={t("ui.notifications")}
              className="relative inline-flex h-10 w-10 items-center justify-center rounded-full text-muted transition hover:bg-surface-raised hover:text-foreground"
            >
              <Bell size={18} strokeWidth={1.8} />
            </button>
          }
        >
          <div className="w-64" data-testid="admin-notifications">
            <p className="px-1 pb-1 text-[13px] font-semibold text-foreground">{t("ui.notifications")}</p>
            <EmptyState title={t("ui.noNotifications")} className="!py-6" />
          </div>
        </Popover>
        <ThemeToggle />
        <LocaleSwitcher />
        <ActionMenu
          ariaLabel={t("ui.account")}
          trigger={
            <button
              type="button"
              aria-label={t("ui.account")}
              className="inline-flex h-10 items-center gap-2 rounded-full border border-line bg-surface-raised px-2.5 text-[13px] font-medium text-foreground transition hover:bg-surface"
            >
              <span className="flex h-6 w-6 items-center justify-center rounded-full bg-accent-soft text-[11px] font-semibold text-accent">
                {(user?.nickname ?? user?.email ?? "A").slice(0, 1).toUpperCase()}
              </span>
              <span className="max-w-[120px] truncate">{user?.nickname ?? user?.email ?? t("ui.account")}</span>
            </button>
          }
          items={[
            { key: "settings", label: t("nav.settings"), icon: <Settings size={15} />, onSelect: () => router.push(ROUTES.settings) },
            { key: "logout", label: t("auth:logout"), icon: <LogOut size={15} />, danger: true, separatorBefore: true, onSelect: () => void logout() },
          ]}
        />
      </div>
    </header>
  );
}

export function AdminLayout({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  const { t } = useI18n();
  const [drawerOpen, setDrawerOpen] = useState(false);
  const collapsed = useSyncExternalStore(subscribeCollapsed, getCollapsedSnapshot, () => false);

  const toggleCollapsed = () => {
    try {
      window.localStorage.setItem(COLLAPSED_STORAGE_KEY, collapsed ? "0" : "1");
    } catch { /* ignore */ }
    window.dispatchEvent(new Event(COLLAPSED_EVENT));
  };

  const closeDrawer = () => setDrawerOpen(false);

  return (
    <div className="flex min-h-screen flex-col bg-background lg:flex-row">
      <RouteProgress />

      {/* 移动端顶栏 */}
      <header className="sticky top-0 z-sticky flex items-center gap-2.5 border-b border-line bg-surface py-2.5 pl-3 pr-3 lg:hidden">
        <button
          type="button"
          aria-label={t("ui.openNav")}
          onClick={() => setDrawerOpen(true)}
          className="rounded-lg p-2 text-muted transition hover:bg-surface-raised hover:text-foreground"
        >
          <Menu size={20} />
        </button>
        <span className="text-base font-semibold tracking-tight text-foreground">{t("ui.adminTitle")}</span>
        <div className="ml-auto flex items-center gap-1">
          <ThemeToggle />
          <LocaleSwitcher />
        </div>
      </header>

      {/* 移动端抽屉 */}
      {drawerOpen && (
        <div className="fixed inset-0 z-drawer lg:hidden">
          <div className="absolute inset-0 bg-overlay" onClick={closeDrawer} aria-hidden />
          <aside
            className="absolute left-0 top-0 flex h-full w-72 flex-col bg-surface shadow-lg animate-slide-up safe-area-top"
            style={{ paddingBottom: "env(safe-area-inset-bottom, 0px)" }}
          >
            <div className="flex items-center justify-between px-5 pb-3 pt-4">
              <span className="text-lg font-semibold tracking-tight text-foreground">{t("ui.adminTitle")}</span>
              <button
                type="button"
                aria-label={t("ui.closeNav")}
                onClick={closeDrawer}
                className="rounded-lg p-2 text-muted transition hover:bg-surface-raised"
              >
                <X size={20} />
              </button>
            </div>
            <div className="flex-1 overflow-y-auto px-4 pb-4 ios-smooth-scroll">
              <AdminNav pathname={pathname} onNavigate={closeDrawer} />
            </div>
          </aside>
        </div>
      )}

      {/* 桌面端侧边栏 */}
      <aside
        className={`hidden shrink-0 border-r border-line bg-sidebar transition-[width] duration-200 lg:block ${collapsed ? "w-[68px]" : "w-[220px]"}`}
        data-testid="admin-sidebar"
        data-collapsed={collapsed ? "true" : "false"}
      >
        <div className="sticky top-0 flex h-screen flex-col">
          <div className={`flex items-center py-4 ${collapsed ? "justify-center" : "justify-end pr-2"}`}>
            <button
              onClick={toggleCollapsed}
              title={collapsed ? t("ui.expand") : t("ui.collapse")}
              aria-label={collapsed ? t("ui.expand") : t("ui.collapse")}
              data-testid="admin-sidebar-toggle"
              className="rounded-lg p-1.5 text-muted transition hover:bg-surface-raised hover:text-foreground"
            >
              {collapsed ? <PanelLeftOpen size={16} /> : <PanelLeftClose size={16} />}
            </button>
          </div>
          <div className="flex-1 overflow-y-auto pb-3 ios-smooth-scroll">
            <AdminNav pathname={pathname} collapsed={collapsed} />
          </div>
        </div>
      </aside>

      <main className="flex flex-1 flex-col overflow-x-hidden">
        <AdminTopbar pathname={pathname} />
        <ToastProvider>
          <div className="mx-auto w-full max-w-[1120px] px-4 py-6 sm:px-6 lg:px-10 lg:py-8">{children}</div>
        </ToastProvider>
      </main>
    </div>
  );
}
