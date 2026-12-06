"use client";

import { useEffect, useState, useSyncExternalStore } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import {
  Album, Share2, Link2, Trash2, FolderKanban,
  Settings, Home, Menu, X, LogOut, LogIn, UserPlus,
  User, HardDrive, Folder, PanelLeftClose, PanelLeftOpen, LifeBuoy,
} from "lucide-react";
import { ROUTES } from "@/lib/routes";
import { useAuth } from "@/lib/auth-context";
import { fetchMe, type MeProfile } from "@/lib/api";
import { useI18n } from "@/lib/i18n/provider";
import { formatBytes } from "@/lib/i18n/format";
import { LocaleSwitcher } from "@/components/locale-switcher";

const NAV_COLLAPSED_KEY = "rpicx-nav-collapsed";
const NAV_COLLAPSED_EVENT = "rpicx-nav-collapsed-change";
function subscribeNavCollapsed(callback: () => void) {
  window.addEventListener("storage", callback);
  window.addEventListener(NAV_COLLAPSED_EVENT, callback);
  return () => {
    window.removeEventListener("storage", callback);
    window.removeEventListener(NAV_COLLAPSED_EVENT, callback);
  };
}
function getNavCollapsedSnapshot() {
  try { return window.localStorage.getItem(NAV_COLLAPSED_KEY) === "1"; } catch { return false; }
}
type NavItem = { href: string; labelKey: string; icon: typeof Album; exact?: boolean };

const NAV_ITEMS: NavItem[] = [
  { href: ROUTES.home, labelKey: "nav.home", icon: Home, exact: true },
  { href: ROUTES.library, labelKey: "nav.library", icon: Folder },
  { href: ROUTES.albums, labelKey: "nav.albums", icon: Album },
  { href: ROUTES.shared, labelKey: "nav.shared", icon: Share2 },
  { href: ROUTES.links, labelKey: "nav.links", icon: Link2 },
  { href: ROUTES.trash, labelKey: "nav.trash", icon: Trash2 },
  { href: ROUTES.projects.list, labelKey: "nav.projects", icon: FolderKanban },
  { href: ROUTES.settings, labelKey: "nav.settings", icon: Settings },
];

function isActive(pathname: string, item: NavItem): boolean {
  if (item.exact) return pathname === item.href;
  return pathname === item.href || pathname.startsWith(item.href + "/");
}

function NavLinks({ pathname, onNavigate, collapsed = false }: { pathname: string; onNavigate?: () => void; collapsed?: boolean }) {
  const { t } = useI18n();
  return (
    <nav className={`flex flex-col gap-1 ${collapsed ? "px-2" : "px-3"}`}>
      {NAV_ITEMS.map((item) => {
        const active = isActive(pathname, item);
        const Icon = item.icon;
        return (
          <Link
            key={item.href}
            href={item.href}
            onClick={onNavigate}
            title={collapsed ? t(item.labelKey) : undefined}
            className={`flex items-center gap-3 rounded-lg transition-colors ${
              collapsed ? "justify-center px-2 py-2.5" : "px-3 py-2.5"
            } text-sm font-medium ${
              active
                ? "bg-[var(--accent-soft)] text-[var(--accent)]"
                : "text-[var(--muted)] hover:bg-[var(--surface-raised)] hover:text-[var(--foreground)]"
            }`}
          >
            <Icon size={18} className="shrink-0" />
            {!collapsed && <span className="truncate">{t(item.labelKey)}</span>}
          </Link>
        );
      })}
    </nav>
  );
}

function LogoutButton({ onNavigate, collapsed = false }: { onNavigate?: () => void; collapsed?: boolean }) {
  const { logout } = useAuth();
  const { t } = useI18n();
  return (
    <button
      type="button"
      onClick={() => { onNavigate?.(); void logout(); }}
      title={collapsed ? t("auth:logout") : undefined}
      className={`flex w-full items-center gap-3 rounded-xl text-sm font-medium text-[var(--muted)] transition hover:bg-[var(--surface-raised)] hover:text-[var(--foreground)] ${
        collapsed ? "justify-center px-2 py-2.5" : "px-3 py-2.5"
      }`}
    >
      <LogOut size={18} className="shrink-0" />
      {!collapsed && t("auth:logout")}
    </button>
  );
}

function AuthFooter({ onNavigate, collapsed = false }: { onNavigate?: () => void; collapsed?: boolean }) {
  const { isAuthenticated, user } = useAuth();
  const { t, locale } = useI18n();
  const [me, setMe] = useState<MeProfile | null>(null);

  useEffect(() => {
    if (!isAuthenticated) return;
    fetchMe().then(setMe).catch(() => {});
  }, [isAuthenticated]);

  if (isAuthenticated) {
    const storageUsed = me?.storage_used_bytes ?? 0;
    const storageQuota = me?.storage_quota_bytes ?? 0;
    const usagePct = storageQuota > 0
      ? Math.min(100, Math.round((storageUsed / storageQuota) * 100))
      : 0;

    const fmtBytes = (b: number) => formatBytes(b, locale);

    return (
      <div className={collapsed ? "px-2" : "px-3"}>
        {collapsed ? (
          /* 折叠态：仅用户头像 + 退出 */
          <div className="mb-2 flex flex-col items-center gap-1">
            <div className="flex h-9 w-9 items-center justify-center rounded-full bg-[var(--accent-soft)] text-[var(--accent)]" title={user?.email}>
              <User size={18} />
            </div>
            <LogoutButton onNavigate={onNavigate} collapsed />
          </div>
        ) : (
          <>
            {/* 用户卡片 */}
            <div className="mb-2 rounded-xl bg-[var(--surface-raised)] p-3">
              <div className="flex items-center gap-3">
                <div className="flex h-9 w-9 items-center justify-center rounded-full bg-[var(--accent-soft)] text-[var(--accent)]">
                  <User size={18} />
                </div>
                <div className="min-w-0 flex-1">
                  <p className="truncate text-sm font-medium">{user?.nickname || user?.email || t("auth:userFallback")}</p>
                  <p className="truncate text-xs text-[var(--muted)]">{user?.email}</p>
                </div>
              </div>
              {/* 容量与存储使用情况 */}
              <div className="mt-3 space-y-2 border-t border-[var(--line)] pt-3">
                <div>
                  <div className="mb-1 flex items-center justify-between text-[10px] text-[var(--muted)]">
                    <span className="flex items-center gap-1"><HardDrive size={10} /> {t("sidebar.storage")}</span>
                    <span>{fmtBytes(storageUsed)} / {storageQuota > 0 ? fmtBytes(storageQuota) : t("sidebar.unlimited")}</span>
                  </div>
                  <div className="h-1.5 w-full overflow-hidden rounded-full bg-[var(--line)]">
                    <div
                      className={`h-full rounded-full transition-all ${usagePct > 90 ? "bg-red-500" : usagePct > 70 ? "bg-amber-500" : "bg-[var(--accent)]"}`}
                      style={{ width: `${usagePct}%` }}
                    />
                  </div>
                </div>
              </div>
            </div>
            <LogoutButton onNavigate={onNavigate} />
          </>
        )}
        <Link
          href={ROUTES.contact}
          onClick={onNavigate}
          data-testid="usermenu-contact-link"
          className={`flex w-full items-center gap-3 rounded-xl px-3 py-2.5 text-sm font-medium text-[var(--muted)] transition hover:bg-[var(--surface-raised)] hover:text-[var(--foreground)] ${collapsed ? "!justify-center !px-2" : ""}`}
        >
          <LifeBuoy size={18} />
          {t("site:footer.contact")}
        </Link>
        <LocaleSwitcher variant="row" className={collapsed ? "!justify-center !px-2" : ""} />
      </div>
    );
  }
  return (
    <div className="flex flex-col gap-1 px-3">
      <Link
        href={ROUTES.login}
        onClick={onNavigate}
        className="flex w-full items-center gap-3 rounded-xl px-3 py-2.5 text-sm font-medium text-[var(--muted)] transition hover:bg-[var(--surface-raised)] hover:text-[var(--foreground)]"
      >
        <LogIn size={18} />
        {t("auth:login")}
      </Link>
      <Link
        href={ROUTES.register}
        onClick={onNavigate}
        className="flex w-full items-center gap-3 rounded-xl px-3 py-2.5 text-sm font-medium text-[var(--muted)] transition hover:bg-[var(--surface-raised)] hover:text-[var(--foreground)]"
      >
        <UserPlus size={18} />
        {t("auth:register")}
      </Link>
      <LocaleSwitcher variant="row" />
    </div>
  );
}

export function AppNav() {
  const pathname = usePathname();
  const { t } = useI18n();
  const [open, setOpen] = useState(false);
  const collapsed = useSyncExternalStore(subscribeNavCollapsed, getNavCollapsedSnapshot, () => false);

  const toggleCollapsed = () => {
    try { window.localStorage.setItem(NAV_COLLAPSED_KEY, collapsed ? "0" : "1"); } catch { /* ignore */ }
    window.dispatchEvent(new Event(NAV_COLLAPSED_EVENT));
  };

  return (
    <>
      {/* 移动端顶栏 */}
      <header className="sticky top-0 z-30 flex items-center gap-3 border-b border-[var(--line)] bg-[var(--surface)] px-4 py-3 md:hidden">
        <button
          type="button"
          aria-label={t("ui.openNav")}
          onClick={() => setOpen(true)}
          className="rounded-lg p-2 text-[var(--muted)] transition hover:bg-[var(--surface-raised)] hover:text-[var(--foreground)]"
        >
          <Menu size={20} />
        </button>
        <span className="text-base font-semibold tracking-tight">Rpicx</span>
        <div className="ml-auto"><LocaleSwitcher /></div>
      </header>

      {/* 桌面端侧边栏（可折叠） */}
      <aside
        className={`sticky top-0 hidden h-screen shrink-0 flex-col border-r border-[var(--line)] bg-[var(--sidebar-bg)] py-6 transition-[width] duration-200 md:flex ${
          collapsed ? "w-[76px]" : "w-60"
        }`}
      >
        <div className={`flex items-center gap-1 ${collapsed ? "justify-center px-2" : "justify-between px-4"} pb-6`}>
          <Link href={ROUTES.library} className="text-lg font-semibold tracking-tight">
            {collapsed ? "R" : "Rpicx"}
          </Link>
          {!collapsed && (
            <button
              type="button"
              onClick={toggleCollapsed}
              aria-label={t("ui.collapse")}
              className="rounded-lg p-1.5 text-[var(--muted)] transition hover:bg-[var(--surface-raised)] hover:text-[var(--foreground)]"
            >
              <PanelLeftClose size={17} />
            </button>
          )}
        </div>
        {collapsed && (
          <button
            type="button"
            onClick={toggleCollapsed}
            aria-label={t("ui.expand")}
            className="mx-auto mb-2 rounded-lg p-1.5 text-[var(--muted)] transition hover:bg-[var(--surface-raised)] hover:text-[var(--foreground)]"
          >
            <PanelLeftOpen size={17} />
          </button>
        )}
        <div className="flex-1 overflow-y-auto">
          <NavLinks pathname={pathname} collapsed={collapsed} />
        </div>
        <div className="border-t border-[var(--line)] pt-3">
          <AuthFooter collapsed={collapsed} />
        </div>
      </aside>

      {/* 移动端抽屉 */}
      {open && (
        <div className="fixed inset-0 z-50 md:hidden">
          <div
            className="absolute inset-0 bg-black/40"
            onClick={() => setOpen(false)}
            aria-hidden
          />
          <aside className="absolute left-0 top-0 flex h-full w-64 flex-col bg-[var(--surface)] py-6 shadow-xl">
            <div className="flex items-center justify-between px-6 pb-6">
              <span className="text-lg font-semibold tracking-tight">Rpicx</span>
              <button
                type="button"
                aria-label={t("ui.closeNav")}
                onClick={() => setOpen(false)}
                className="rounded-lg p-2 text-[var(--muted)] transition hover:bg-[var(--surface-raised)]"
              >
                <X size={20} />
              </button>
            </div>
            <div className="flex-1 overflow-y-auto">
              <NavLinks pathname={pathname} onNavigate={() => setOpen(false)} />
            </div>
            <div className="border-t border-[var(--line)] px-3 pt-3">
              <AuthFooter onNavigate={() => setOpen(false)} />
            </div>
          </aside>
        </div>
      )}
    </>
  );
}
