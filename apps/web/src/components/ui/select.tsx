"use client";

import { useCallback, useEffect, useId, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { Check, ChevronDown, Search, X } from "lucide-react";
import { useI18n } from "@/lib/i18n/provider";
import { useIsMobile, useMounted } from "./use-media";

export type SelectOption = {
  value: string;
  label: string;
  /** 可选：分组标题（同组选项在面板中聚合显示） */
  group?: string;
  disabled?: boolean;
  /** 可选：选项下方的一行说明 */
  description?: string;
};

type Size = "sm" | "md";

type CommonProps = {
  options: SelectOption[];
  placeholder?: string;
  disabled?: boolean;
  size?: Size;
  className?: string;
  id?: string;
  "aria-label"?: string;
  "data-testid"?: string;
  /** 面板内搜索（桌面端为下拉内搜索框，移动端为底部面板内搜索框） */
  searchable?: boolean;
  searchPlaceholder?: string;
  /** 允许清除当前选择（显示清除按钮） */
  clearable?: boolean;
};

const panelCls =
  "flex flex-col overflow-hidden rounded-2xl border border-line bg-surface-raised shadow-lg ease-emphasized";

/** 把扁平选项按 group 折叠为 [{group, items}]，未分组的归入 null 组。 */
function groupOptions(options: SelectOption[]) {
  const ordered: { group: string | null; items: SelectOption[] }[] = [];
  const index = new Map<string | null, number>();
  for (const opt of options) {
    const key = opt.group ?? null;
    let at = index.get(key);
    if (at === undefined) {
      at = ordered.length;
      index.set(key, at);
      ordered.push({ group: key, items: [] });
    }
    ordered[at].items.push(opt);
  }
  return ordered;
}

/** 桌面端锚定定位：优先向下展开，空间不足时向上翻转，限制高度避免被视口底部裁切。 */
function useAnchoredPlacement(open: boolean, anchor: React.RefObject<HTMLElement | null>) {
  const [style, setStyle] = useState<React.CSSProperties>({});
  useEffect(() => {
    if (!open || !anchor.current) return;
    const compute = () => {
      const el = anchor.current;
      if (!el) return;
      const rect = el.getBoundingClientRect();
      const gap = 6;
      const spaceBelow = window.innerHeight - rect.bottom - gap;
      const spaceAbove = rect.top - gap;
      const preferBelow = spaceBelow >= spaceAbove;
      const maxHeight = Math.max(160, Math.min(320, preferBelow ? spaceBelow : spaceAbove) - 8);
      const base: React.CSSProperties = {
        position: "fixed",
        left: Math.max(8, Math.min(rect.left, window.innerWidth - rect.width - 8)),
        width: rect.width,
        maxHeight,
      };
      // 位置未变时复用同一个 style 对象：scroll 捕获监听会频繁触发 compute，
      // 每次都 setState 会让面板持续重渲染（实测会让浮层一直处于「不稳定」状态、无法点击）
      const next = preferBelow
        ? { ...base, top: rect.bottom + gap }
        : { ...base, bottom: window.innerHeight - rect.top + gap };
      setStyle((prev) =>
        prev.top === next.top &&
        prev.bottom === next.bottom &&
        prev.left === next.left &&
        prev.width === next.width &&
        prev.maxHeight === next.maxHeight
          ? prev
          : next
      );
    };
    compute();
    window.addEventListener("resize", compute);
    window.addEventListener("scroll", compute, true);
    return () => {
      window.removeEventListener("resize", compute);
      window.removeEventListener("scroll", compute, true);
    };
  }, [open, anchor]);
  return style;
}

/** 选项列表（纯展示；高亮与键盘由父级驱动）。 */
function SelectList({
  items,
  highlighted,
  isSelected,
  onHover,
  onPick,
}: {
  items: SelectOption[];
  highlighted: string | null;
  isSelected: (v: string) => boolean;
  onHover: (v: string) => void;
  onPick: (opt: SelectOption) => void;
}) {
  const listRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!highlighted) return;
    const list = listRef.current;
    const option = list?.querySelector<HTMLElement>(`[data-value="${CSS.escape(highlighted)}"]`);
    if (!list || !option) return;
    // 只滚动面板自身：scrollIntoView 会连带滚动页面/外层容器，而外层滚动又会触发布局重算
    const listRect = list.getBoundingClientRect();
    const optRect = option.getBoundingClientRect();
    if (optRect.top < listRect.top) list.scrollTop -= listRect.top - optRect.top;
    else if (optRect.bottom > listRect.bottom) list.scrollTop += optRect.bottom - listRect.bottom;
  }, [highlighted]);

  return (
    <div ref={listRef} className="min-h-0 flex-1 overflow-y-auto p-1.5">
      {groupOptions(items).map(({ group, items: groupItems }) => (
        <div key={group ?? "__ungrouped"} role="group" aria-label={group ?? undefined}>
          {group && (
            <p className="px-2.5 pt-2 pb-1 text-[11px] font-semibold tracking-wide text-muted uppercase">
              {group}
            </p>
          )}
          {groupItems.map((opt) => {
            const selected = isSelected(opt.value);
            return (
              <button
                key={opt.value}
                type="button"
                role="option"
                aria-selected={selected}
                aria-disabled={opt.disabled || undefined}
                disabled={opt.disabled}
                data-value={opt.value}
                onMouseEnter={() => !opt.disabled && onHover(opt.value)}
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => onPick(opt)}
                className={`flex w-full touch-target items-center gap-2.5 rounded-xl px-2.5 py-2 text-left text-sm outline-none transition-colors ${
                  highlighted === opt.value ? "bg-accent-soft" : ""
                } ${opt.disabled ? "cursor-not-allowed opacity-45" : "cursor-pointer"}`}
              >
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-foreground">{opt.label}</span>
                  {opt.description && (
                    <span className="block truncate text-[11px] text-muted">{opt.description}</span>
                  )}
                </span>
                {selected && <Check size={15} className="shrink-0 text-accent" />}
              </button>
            );
          })}
        </div>
      ))}
    </div>
  );
}

/** 触发按钮外观（单/多选共用）。 */
function Trigger({
  label,
  placeholder,
  disabled,
  size,
  className,
  open,
  clearable,
  hasValue,
  onClear,
  triggerRef,
  ariaLabel,
  testId,
  onClick,
  onKeyDown,
  children,
}: {
  label: string | null;
  placeholder: string;
  disabled?: boolean;
  size: Size;
  className?: string;
  open: boolean;
  clearable?: boolean;
  hasValue: boolean;
  onClear: () => void;
  triggerRef: React.RefObject<HTMLButtonElement | null>;
  ariaLabel?: string;
  testId?: string;
  onClick: () => void;
  onKeyDown: (e: React.KeyboardEvent) => void;
  children?: React.ReactNode;
}) {
  const sizeCls = size === "sm" ? "h-9 px-3 text-[13px] rounded-xl" : "h-11 px-3.5 text-sm rounded-2xl";
  return (
    <button
      ref={triggerRef}
      type="button"
      disabled={disabled}
      data-testid={testId}
      aria-label={ariaLabel ?? placeholder}
      aria-haspopup="listbox"
      aria-expanded={open}
      onClick={onClick}
      onKeyDown={onKeyDown}
      className={`group inline-flex w-full min-w-0 items-center gap-2 border bg-surface-raised text-foreground outline-none transition ${sizeCls} ${
        open ? "border-accent ring-4 ring-accent/15" : "border-line hover:border-accent/40"
      } disabled:cursor-not-allowed disabled:opacity-50 ${className ?? ""}`}
    >
      <span className="flex min-w-0 flex-1 items-center gap-1.5 overflow-hidden">
        {children}
        <span className={`min-w-0 flex-1 truncate text-left ${label ? "text-foreground" : "text-muted/70"}`}>
          {label ?? placeholder}
        </span>
      </span>
      {clearable && hasValue && !disabled && (
        <span
          role="button"
          tabIndex={-1}
          aria-label="clear"
          onMouseDown={(e) => {
            e.preventDefault();
            e.stopPropagation();
          }}
          onClick={(e) => {
            e.stopPropagation();
            onClear();
          }}
          className="flex h-5 w-5 shrink-0 items-center justify-center rounded-full text-muted transition hover:bg-surface hover:text-foreground"
        >
          <X size={13} />
        </span>
      )}
      <ChevronDown
        size={15}
        className={`shrink-0 text-muted transition-transform duration-200 ${open ? "rotate-180" : ""}`}
      />
    </button>
  );
}

/** 键盘导航：在可选项之间移动高亮；返回选中项。 */
function useListKeyboard(
  items: SelectOption[],
  highlighted: string | null,
  setHighlighted: (v: string | null) => void
) {
  const selectable = useMemo(() => items.filter((o) => !o.disabled), [items]);
  const move = useCallback(
    (dir: 1 | -1) => {
      if (selectable.length === 0) return null;
      const idx = selectable.findIndex((o) => o.value === highlighted);
      const nextIdx = idx === -1 ? (dir === 1 ? 0 : selectable.length - 1) : (idx + dir + selectable.length) % selectable.length;
      const next = selectable[nextIdx];
      setHighlighted(next.value);
      return next;
    },
    [selectable, highlighted, setHighlighted]
  );
  const first = selectable[0]?.value ?? null;
  const last = selectable[selectable.length - 1]?.value ?? null;
  return { move, first, last, selectable };
}

function useOutsideClose(active: boolean, ref: React.RefObject<HTMLElement | null>, onClose: () => void) {
  useEffect(() => {
    if (!active) return;
    const onDown = (e: MouseEvent) => {
      const target = e.target as Node;
      const inPanel = target instanceof Element && target.closest?.("[data-select-panel]");
      if (ref.current && !ref.current.contains(target) && !inPanel) onClose();
    };
    document.addEventListener("mousedown", onDown);
    return () => document.removeEventListener("mousedown", onDown);
  }, [active, ref, onClose]);
}

function Panel({
  isMobile,
  panelStyle,
  onClose,
  query,
  onQueryChange,
  canSearch,
  searchPlaceholder,
  title,
  empty,
  emptyText,
  footer,
  onKeyDown,
  children,
}: {
  isMobile: boolean;
  panelStyle: React.CSSProperties;
  onClose: () => void;
  query: string;
  onQueryChange: (v: string) => void;
  canSearch: boolean;
  searchPlaceholder: string;
  title: string;
  empty: boolean;
  emptyText: string;
  footer?: React.ReactNode;
  onKeyDown: (e: React.KeyboardEvent) => void;
  children: React.ReactNode;
}) {
  const { t } = useI18n();
  const searchRef = useRef<HTMLInputElement>(null);
  useEffect(() => {
    if (canSearch) searchRef.current?.focus();
  }, [canSearch]);

  const searchBox = canSearch && (
    <div className="flex items-center gap-2 border-b border-line px-3 py-2">
      <Search size={15} className="shrink-0 text-muted" />
      <input
        ref={searchRef}
        value={query}
        onChange={(e) => onQueryChange(e.target.value)}
        onKeyDown={onKeyDown}
        placeholder={searchPlaceholder}
        className="min-w-0 flex-1 bg-transparent text-sm text-foreground outline-none placeholder:text-muted/60"
      />
      {query && (
        <button type="button" onClick={() => onQueryChange("")} aria-label={t("common.clear")}>
          <X size={14} className="text-muted hover:text-foreground" />
        </button>
      )}
    </div>
  );

  const body = empty ? (
    <p className="px-3 py-6 text-center text-[13px] text-muted">{emptyText}</p>
  ) : (
    children
  );

  if (isMobile) {
    return (
      <div className="sheet-panel z-sheet" role="dialog" aria-modal="true" aria-label={title} data-select-panel="">
        <div className="sheet-grabber" />
        <div className="flex items-center justify-between px-4 pb-1">
          <span className="truncate text-[15px] font-semibold text-foreground">{title}</span>
          <button
            type="button"
            onClick={onClose}
            aria-label={t("common.close")}
            className="flex h-9 w-9 items-center justify-center rounded-full text-muted transition hover:bg-surface"
          >
            <X size={18} />
          </button>
        </div>
        {searchBox}
        <div className="min-h-0 flex-1 overflow-y-auto">{body}</div>
        {footer}
      </div>
    );
  }

  return (
    <div
      className={`${panelCls} z-dropdown animate-scale-in`}
      style={panelStyle}
      role="listbox"
      aria-label={title}
      data-select-panel=""
      onKeyDown={onKeyDown}
    >
      {searchBox}
      {body}
      {footer}
    </div>
  );
}

/**
 * 面板挂载点。原生 <dialog> 经 showModal() 进入 top layer，body 里的 Portal 面板
 * 无论 z-index 多高都会被它盖住（Spec 17 第 16(a) 项「下拉被弹层遮挡」的真因）。
 * 面板本身是 fixed 定位，因此挂进所属 dialog 内部即可：仍在 top layer 里，又浮在触发器旁。
 */
function panelHost(trigger: HTMLElement | null): HTMLElement {
  return (trigger?.closest("dialog") ?? document.body) as HTMLElement;
}

/** 单选下拉（自绘：搜索 / 分组 / 禁用 / 完整键盘 / 移动端底部面板）。 */
export function Select({
  value,
  onChange,
  options,
  placeholder,
  disabled = false,
  size = "md",
  className = "",
  clearable = false,
  searchable,
  searchPlaceholder,
  ...rest
}: CommonProps & { value: string; onChange: (value: string) => void }) {
  const { t } = useI18n();
  const mounted = useMounted();
  const isMobile = useIsMobile();
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [highlighted, setHighlighted] = useState<string | null>(null);
  const [host, setHost] = useState<HTMLElement | null>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const listboxId = useId();
  const panelStyle = useAnchoredPlacement(open && !isMobile, triggerRef);

  const placeholderText = placeholder ?? t("common.selectPlaceholder");
  const filtered = useMemo(() => {
    if (!query) return options;
    const q = query.toLowerCase();
    return options.filter(
      (o) => o.label.toLowerCase().includes(q) || o.value.toLowerCase().includes(q)
    );
  }, [options, query]);
  const canSearch = searchable ?? options.length > 8;
  const selected = options.find((o) => o.value === value) ?? null;
  const kb = useListKeyboard(filtered, highlighted, setHighlighted);

  const openPanel = useCallback(() => {
    setHost(panelHost(triggerRef.current));
    setOpen(true);
    setHighlighted(value || (filtered.find((o) => !o.disabled)?.value ?? null));
  }, [value, filtered]);

  const close = useCallback(() => {
    setOpen(false);
    setQuery("");
    triggerRef.current?.focus();
  }, []);

  const pick = useCallback(
    (opt: SelectOption) => {
      if (opt.disabled) return;
      onChange(opt.value);
      close();
    },
    [onChange, close]
  );

  const onNavKey = (e: React.KeyboardEvent) => {
    if (e.key === "ArrowDown") {
      e.preventDefault();
      if (!open) openPanel();
      else kb.move(1);
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      if (open) kb.move(-1);
    } else if (e.key === "Enter" || e.key === " ") {
      e.preventDefault();
      if (!open) {
        openPanel();
      } else {
        const target = filtered.find((o) => o.value === highlighted) ?? filtered.find((o) => !o.disabled);
        if (target) pick(target);
      }
    } else if (e.key === "Home" && open) {
      e.preventDefault();
      setHighlighted(kb.first);
    } else if (e.key === "End" && open) {
      e.preventDefault();
      setHighlighted(kb.last);
    } else if (e.key === "Escape" && open) {
      e.preventDefault();
      close();
    }
  };

  useOutsideClose(open && !isMobile, triggerRef, close);

  const panel = (
    <Panel
      isMobile={isMobile}
      panelStyle={panelStyle}
      onClose={close}
      query={query}
      onQueryChange={setQuery}
      canSearch={canSearch}
      searchPlaceholder={searchPlaceholder ?? t("common.search")}
      title={placeholderText}
      empty={filtered.length === 0}
      emptyText={t("common.empty")}
      onKeyDown={onNavKey}
    >
      <SelectList
        items={filtered}
        highlighted={highlighted}
        isSelected={(v) => v === value}
        onHover={setHighlighted}
        onPick={pick}
      />
    </Panel>
  );

  return (
    <div className="relative w-full">
      <Trigger
        label={selected?.label ?? null}
        placeholder={placeholderText}
        disabled={disabled}
        size={size}
        className={className}
        open={open}
        clearable={clearable}
        hasValue={!!selected}
        onClear={() => onChange("")}
        triggerRef={triggerRef}
        ariaLabel={rest["aria-label"]}
        testId={rest["data-testid"]}
        onClick={() => (open ? close() : openPanel())}
        onKeyDown={onNavKey}
      />
      {open && mounted && createPortal(
        isMobile ? (
          <>
            <div className="fixed inset-0 z-overlay bg-overlay" onClick={close} aria-hidden />
            {panel}
          </>
        ) : (
          panel
        ),
        host ?? document.body
      )}
      <span id={`${listboxId}-hidden`} className="sr-only" aria-live="polite">
        {selected?.label ?? ""}
      </span>
    </div>
  );
}

/** 多选下拉：值为 string[]，Enter 切换高亮项，面板保持打开。 */
export function MultiSelect({
  value,
  onChange,
  options,
  placeholder,
  disabled = false,
  size = "md",
  className = "",
  clearable = true,
  searchable,
  searchPlaceholder,
  ...rest
}: CommonProps & { value: string[]; onChange: (value: string[]) => void }) {
  const { t } = useI18n();
  const mounted = useMounted();
  const isMobile = useIsMobile();
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [highlighted, setHighlighted] = useState<string | null>(null);
  const [host, setHost] = useState<HTMLElement | null>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const panelStyle = useAnchoredPlacement(open && !isMobile, triggerRef);
  const placeholderText = placeholder ?? t("common.selectPlaceholder");

  const filtered = useMemo(() => {
    if (!query) return options;
    const q = query.toLowerCase();
    return options.filter((o) => o.label.toLowerCase().includes(q));
  }, [options, query]);
  const canSearch = searchable ?? options.length > 8;
  const selectedList = options.filter((o) => value.includes(o.value));
  const label =
    selectedList.length === 0
      ? null
      : selectedList.length <= 2
        ? selectedList.map((o) => o.label).join(", ")
        : t("common.selectedCount", { count: selectedList.length });
  const kb = useListKeyboard(filtered, highlighted, setHighlighted);

  const toggle = useCallback(
    (opt: SelectOption) => {
      if (opt.disabled) return;
      onChange(
        value.includes(opt.value) ? value.filter((v) => v !== opt.value) : [...value, opt.value]
      );
    },
    [value, onChange]
  );

  const close = useCallback(() => {
    setOpen(false);
    setQuery("");
    triggerRef.current?.focus();
  }, []);

  const openPanel = useCallback(() => {
    setHost(panelHost(triggerRef.current));
    setOpen(true);
    setHighlighted(filtered.find((o) => !o.disabled)?.value ?? null);
  }, [filtered]);

  const onNavKey = (e: React.KeyboardEvent) => {
    if (e.key === "ArrowDown") {
      e.preventDefault();
      if (!open) openPanel();
      else kb.move(1);
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      if (open) kb.move(-1);
    } else if (e.key === "Enter" || e.key === " ") {
      e.preventDefault();
      if (!open) openPanel();
      else {
        const target = filtered.find((o) => o.value === highlighted);
        if (target) toggle(target);
      }
    } else if (e.key === "Escape" && open) {
      e.preventDefault();
      close();
    }
  };

  useOutsideClose(open && !isMobile, triggerRef, close);

  const panel = (
    <Panel
      isMobile={isMobile}
      panelStyle={panelStyle}
      onClose={close}
      query={query}
      onQueryChange={setQuery}
      canSearch={canSearch}
      searchPlaceholder={searchPlaceholder ?? t("common.search")}
      title={placeholderText}
      empty={filtered.length === 0}
      emptyText={t("common.empty")}
      onKeyDown={onNavKey}
      footer={
        <div className="flex items-center justify-between border-t border-line px-3 py-2">
          <span className="text-[12px] text-muted">
            {t("common.selectedCount", { count: value.length })}
          </span>
          <button
            type="button"
            onClick={() => onChange([])}
            className="text-[13px] font-medium text-accent hover:underline"
          >
            {t("common.clear")}
          </button>
        </div>
      }
    >
      <SelectList
        items={filtered}
        highlighted={highlighted}
        isSelected={(v) => value.includes(v)}
        onHover={setHighlighted}
        onPick={toggle}
      />
    </Panel>
  );

  return (
    <div className="relative w-full">
      <Trigger
        label={label}
        placeholder={placeholderText}
        disabled={disabled}
        size={size}
        className={className}
        open={open}
        clearable={clearable}
        hasValue={selectedList.length > 0}
        onClear={() => onChange([])}
        triggerRef={triggerRef}
        ariaLabel={rest["aria-label"]}
        testId={rest["data-testid"]}
        onClick={() => (open ? close() : openPanel())}
        onKeyDown={onNavKey}
      />
      {open && mounted && createPortal(
        isMobile ? (
          <>
            <div className="fixed inset-0 z-overlay bg-overlay" onClick={close} aria-hidden />
            {panel}
          </>
        ) : (
          panel
        ),
        host ?? document.body
      )}
    </div>
  );
}
