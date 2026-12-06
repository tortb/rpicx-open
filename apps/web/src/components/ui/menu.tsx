"use client";

import * as DropdownMenu from "@radix-ui/react-dropdown-menu";
import { type ReactNode, useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { Check } from "lucide-react";
import { useI18n } from "@/lib/i18n/provider";
import { useIsMobile } from "./use-media";
import { BottomSheet } from "./overlay";

export type MenuItem = {
  key: string;
  label: string;
  icon?: ReactNode;
  onSelect?: () => void;
  danger?: boolean;
  disabled?: boolean;
  shortcut?: string;
  /** 已选项（用于语言/主题等单选菜单显示打勾） */
  checked?: boolean;
  /** 在该项之前插入分隔线 */
  separatorBefore?: boolean;
};

function ItemBody({ item }: { item: MenuItem }) {
  return (
    <>
      {item.icon && (
        <span className="flex h-4 w-4 shrink-0 items-center justify-center">{item.icon}</span>
      )}
      <span className="min-w-0 flex-1 truncate text-left">{item.label}</span>
      {item.shortcut && <span className="shrink-0 text-[11px] text-muted">{item.shortcut}</span>}
      {item.checked && <Check size={15} className="shrink-0 text-accent" />}
    </>
  );
}

/**
 * 操作菜单：桌面端为自动避让视口边缘的下拉浮层（Radix 碰撞检测 + collisionPadding），
 * 移动端自动降级为底部操作面板，避免被浏览器工具栏或视口底部遮挡。
 */
export function Menu({
  trigger,
  items,
  align = "end",
  ariaLabel,
  children,
}: {
  trigger: ReactNode;
  items: MenuItem[];
  align?: "start" | "center" | "end";
  ariaLabel?: string;
  children?: ReactNode;
}) {
  const { t } = useI18n();
  const isMobile = useIsMobile();
  const [sheetOpen, setSheetOpen] = useState(false);

  if (isMobile) {
    return (
      <>
        <span onClick={() => setSheetOpen(true)} className="contents">
          {trigger}
        </span>
        {children}
        <BottomSheet
          open={sheetOpen}
          onClose={() => setSheetOpen(false)}
          title={ariaLabel ?? t("common.moreActions")}
        >
          <div className="px-2 pb-2">
            {items.map((item, i) => (
              <button
                key={item.key}
                type="button"
                disabled={item.disabled}
                onClick={() => {
                  setSheetOpen(false);
                  item.onSelect?.();
                }}
                className={`flex w-full touch-target items-center gap-3 rounded-2xl px-4 py-3 text-left text-[15px] font-medium transition active:bg-accent-soft disabled:opacity-45 ${
                  item.danger ? "text-error" : "text-foreground"
                } ${item.separatorBefore && i > 0 ? "border-t border-line" : ""}`}
              >
                {item.icon && (
                  <span className="flex h-5 w-5 items-center justify-center">{item.icon}</span>
                )}
                <span className="min-w-0 flex-1 truncate text-left">{item.label}</span>
                {item.checked && <Check size={17} className="shrink-0 text-accent" />}
              </button>
            ))}
            <button
              type="button"
              onClick={() => setSheetOpen(false)}
              className="mt-2 w-full touch-target rounded-2xl bg-surface px-4 py-3.5 text-[15px] font-semibold text-accent transition active:brightness-95"
            >
              {t("common.cancel")}
            </button>
          </div>
        </BottomSheet>
      </>
    );
  }

  return (
    <DropdownMenu.Root>
      <DropdownMenu.Trigger asChild>{trigger}</DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <DropdownMenu.Content
          data-menu-content=""
          sideOffset={6}
          align={align}
          avoidCollisions
          collisionPadding={12}
          sticky="always"
          className="z-dropdown max-h-[min(420px,var(--radix-dropdown-menu-content-available-height))] min-w-[180px] max-w-[min(320px,calc(100vw-24px))] overflow-y-auto rounded-2xl border border-line bg-surface-raised p-1.5 shadow-lg glass-thin data-[state=open]:animate-scale-in"
        >
          {items.map((item) => (
            <div key={item.key}>
              {item.separatorBefore && <DropdownMenu.Separator className="my-1 h-px bg-line" />}
              <DropdownMenu.Item
                disabled={item.disabled}
                onSelect={() => item.onSelect?.()}
                className={`flex min-h-9 cursor-pointer items-center gap-2.5 rounded-xl px-2.5 py-2 text-sm outline-none transition-colors data-[highlighted]:bg-accent-soft data-[disabled]:cursor-not-allowed data-[disabled]:opacity-45 ${
                  item.danger ? "text-error data-[highlighted]:bg-error-soft" : "text-foreground"
                }`}
              >
                <ItemBody item={item} />
              </DropdownMenu.Item>
            </div>
          ))}
          {children}
        </DropdownMenu.Content>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
  );
}

/**
 * 右键 / 长按上下文菜单：桌面端在指针位置弹出并自动避让边缘，移动端降级为底部面板。
 */
export function ContextMenu({
  items,
  children,
  ariaLabel,
  className = "",
}: {
  items: MenuItem[];
  children: ReactNode;
  ariaLabel?: string;
  className?: string;
}) {
  const { t } = useI18n();
  const isMobile = useIsMobile();
  const [open, setOpen] = useState(false);
  const [pos, setPos] = useState<{ x: number; y: number }>({ x: 0, y: 0 });
  const pressTimer = useRef<ReturnType<typeof setTimeout> | null>(null);

  const clearPress = () => {
    if (pressTimer.current) clearTimeout(pressTimer.current);
    pressTimer.current = null;
  };

  return (
    <>
      <div
        className={className}
        onContextMenu={(e) => {
          if (isMobile) return;
          e.preventDefault();
          setPos({ x: e.clientX, y: e.clientY });
          setOpen(true);
        }}
        onTouchStart={() => {
          if (!isMobile) return;
          pressTimer.current = setTimeout(() => {
            setPos({ x: 0, y: 0 });
            setOpen(true);
          }, 450);
        }}
        onTouchEnd={clearPress}
        onTouchMove={clearPress}
      >
        {children}
      </div>
      {open && !isMobile && (
        <DesktopContextLayer x={pos.x} y={pos.y} items={items} onClose={() => setOpen(false)} />
      )}
      {isMobile && (
        <BottomSheet
          open={open}
          onClose={() => setOpen(false)}
          title={ariaLabel ?? t("common.moreActions")}
        >
          <div className="px-2 pb-2">
            {items.map((item) => (
              <button
                key={item.key}
                type="button"
                disabled={item.disabled}
                onClick={() => {
                  setOpen(false);
                  item.onSelect?.();
                }}
                className={`flex w-full touch-target items-center gap-3 rounded-2xl px-4 py-3 text-left text-[15px] font-medium transition active:bg-accent-soft ${
                  item.danger ? "text-error" : "text-foreground"
                }`}
              >
                {item.icon}
                <span className="min-w-0 flex-1 truncate">{item.label}</span>
              </button>
            ))}
          </div>
        </BottomSheet>
      )}
    </>
  );
}

/** 指针位置的浮层菜单，自动避让视口四边（含底部）。 */
function DesktopContextLayer({
  x,
  y,
  items,
  onClose,
}: {
  x: number;
  y: number;
  items: MenuItem[];
  onClose: () => void;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const [pos, setPos] = useState({ left: x, top: y });

  useEffect(() => {
    const rect = ref.current?.getBoundingClientRect();
    if (!rect) return;
    const margin = 8;
    let left = x;
    let top = y;
    if (left + rect.width + margin > window.innerWidth) left = window.innerWidth - rect.width - margin;
    if (top + rect.height + margin > window.innerHeight) top = window.innerHeight - rect.height - margin;
    setPos({ left: Math.max(margin, left), top: Math.max(margin, top) });
  }, [x, y]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("click", onClose);
    window.addEventListener("keydown", onKey);
    return () => {
      window.removeEventListener("click", onClose);
      window.removeEventListener("keydown", onKey);
    };
  }, [onClose]);

  return createPortal(
    <div
      ref={ref}
      data-menu-content=""
      role="menu"
      style={{ position: "fixed", left: pos.left, top: pos.top }}
      className="z-dropdown min-w-[180px] max-w-[min(320px,calc(100vw-24px))] overflow-hidden rounded-2xl border border-line bg-surface-raised p-1.5 shadow-lg glass-thin animate-scale-in"
    >
      {items.map((item, i) => (
        <div key={item.key}>
          {item.separatorBefore && i > 0 && <div className="my-1 h-px bg-line" />}
          <button
            type="button"
            role="menuitem"
            disabled={item.disabled}
            onClick={() => {
              onClose();
              item.onSelect?.();
            }}
            className={`flex w-full touch-target items-center gap-2.5 rounded-xl px-2.5 py-2 text-sm transition-colors hover:bg-accent-soft disabled:cursor-not-allowed disabled:opacity-45 ${
              item.danger ? "text-error hover:bg-error-soft" : "text-foreground"
            }`}
          >
            <ItemBody item={item} />
          </button>
        </div>
      ))}
    </div>,
    document.body
  );
}
