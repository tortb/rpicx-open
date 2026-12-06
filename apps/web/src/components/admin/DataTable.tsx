"use client";

import { Inbox, Search, ChevronUp, ChevronDown, MoreHorizontal } from "lucide-react";
import { ReactNode, useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Skeleton } from "./Skeleton";
import { EmptyState } from "./EmptyState";
import { Select } from "@/components/ui/select";
import { Menu, type MenuItem } from "@/components/ui/menu";
import { Checkbox, ErrorState } from "@/components/ui/primitives";
import { useI18n } from "@/lib/i18n/provider";

export interface Column<T> {
  key: string;
  header: string;
  /** 表头提示（悬停/聚焦可见），用于说明该列口径，例如历史数据的可信度 */
  headerHint?: string;
  render?: (row: T) => ReactNode;
  className?: string;
  width?: string;
  sortable?: boolean;
  /** 窄屏（<640px）隐藏该列，缓解横向挤压（Spec 10 响应式） */
  hideOnMobile?: boolean;
}

type SortDir = "asc" | "desc";

interface DataTableProps<T> {
  columns: Column<T>[];
  rows: T[];
  rowKey: (row: T) => string;
  loading?: boolean;
  /** 错误态：给出说明与「重试」，而不是空白或原始错误码 */
  error?: string | null;
  onRetry?: () => void;
  empty?: { title: string; description?: string; action?: ReactNode };
  skeletonRows?: number;
  searchable?: boolean;
  searchPlaceholder?: string;
  onSearch?: (q: string) => void;
  toolbar?: ReactNode;
  pagination?: boolean;
  pageSize?: number;
  pageSizeOptions?: number[];
  /** 行选择 + 批量操作栏 */
  selectable?: boolean;
  batchActions?: (keys: string[]) => ReactNode;
  /** 行内操作菜单（自动避让视口边缘，移动端为底部面板） */
  rowActions?: (row: T) => MenuItem[];
  onRowClick?: (row: T) => void;
  /** 固定表头（默认开启，表格内容超高时表头吸顶） */
  stickyHeader?: boolean;
  /** 表格最小宽度，窄屏下横向滚动而不是压扁列 */
  minWidth?: string;
}

const DEBOUNCE_MS = 300;
const DEFAULT_PAGE_SIZES = [10, 15, 25, 50];

export function DataTable<T>({
  columns,
  rows,
  rowKey,
  loading,
  error,
  onRetry,
  empty,
  skeletonRows = 5,
  searchable,
  searchPlaceholder,
  onSearch,
  toolbar,
  pagination,
  pageSize: initialPageSize,
  pageSizeOptions = DEFAULT_PAGE_SIZES,
  selectable = false,
  batchActions,
  rowActions,
  onRowClick,
  stickyHeader = true,
  minWidth = "720px",
}: DataTableProps<T>) {
  const { t } = useI18n();
  const [q, setQ] = useState("");
  const debounceRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  const [sortKey, setSortKey] = useState<string | null>(null);
  const [sortDir, setSortDir] = useState<SortDir>("asc");

  const [page, setPage] = useState(0);
  const [size, setSize] = useState(initialPageSize ?? sizeFromRows(rows.length));

  // 行选择（内部状态；行集合变化时把已不存在的 key 剪掉，避免“幽灵已选”）
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const existingKeys = useMemo(() => new Set(rows.map((r) => rowKey(r))), [rows, rowKey]);
  const selectedKeys = useMemo(
    () => new Set([...selected].filter((k) => existingKeys.has(k))),
    [selected, existingKeys]
  );

  const toggleSort = useCallback(
    (key: string) => {
      if (sortKey !== key) {
        setSortKey(key);
        setSortDir("asc");
      } else {
        setSortDir((prev) => (prev === "asc" ? "desc" : "asc"));
      }
      setPage(0);
    },
    [sortKey]
  );

  useEffect(() => {
    if (!searchable || !onSearch) return;
    if (debounceRef.current) clearTimeout(debounceRef.current);
    debounceRef.current = setTimeout(() => {
      onSearch(q);
      setPage(0);
    }, DEBOUNCE_MS);
    return () => {
      if (debounceRef.current) clearTimeout(debounceRef.current);
    };
  }, [q, searchable, onSearch]);

  const sorted = useMemo(() => {
    if (!pagination || !sortKey) return rows;
    return [...rows].sort((a, b) => {
      const av = (a as Record<string, unknown>)[sortKey];
      const bv = (b as Record<string, unknown>)[sortKey];
      const aStr = av != null ? String(av) : "";
      const bStr = bv != null ? String(bv) : "";
      const cmp = aStr.localeCompare(bStr, undefined, { numeric: true });
      return sortDir === "asc" ? cmp : -cmp;
    });
  }, [rows, sortKey, sortDir, pagination]);

  const displayed = pagination ? sorted : rows;

  const paginated = useMemo(() => {
    if (!pagination) return displayed;
    const start = page * size;
    return displayed.slice(start, start + size);
  }, [displayed, page, size, pagination]);

  const totalPages = pagination ? Math.max(1, Math.ceil(displayed.length / size)) : 1;

  const handlePageSize = (newSize: number) => {
    const firstIdx = page * size;
    setSize(newSize);
    setPage(Math.floor(firstIdx / newSize));
  };

  const pageKeys = paginated.map((r) => rowKey(r));
  const allPageSelected = selectable && pageKeys.length > 0 && pageKeys.every((k) => selectedKeys.has(k));
  const somePageSelected = selectable && pageKeys.some((k) => selectedKeys.has(k)) && !allPageSelected;

  const toggleRow = (key: string, checked: boolean) => {
    setSelected((prev) => {
      const next = new Set(prev);
      if (checked) next.add(key);
      else next.delete(key);
      return next;
    });
  };

  const togglePage = (checked: boolean) => {
    setSelected((prev) => {
      const next = new Set(prev);
      for (const k of pageKeys) {
        if (checked) next.add(k);
        else next.delete(k);
      }
      return next;
    });
  };

  const headerCls = "px-4 py-3 text-left text-[12px] font-medium text-muted";
  const stickyCls = stickyHeader ? "sticky top-0 z-10 bg-surface" : "bg-surface";

  const colSpan = columns.length + (selectable ? 1 : 0) + (rowActions ? 1 : 0);

  return (
    <div>
      {(searchable || toolbar || pagination) && (
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            {searchable && (
              <div className="flex min-w-[200px] items-center gap-2 rounded-lg border border-line bg-surface px-3 py-2">
                <Search className="h-4 w-4 text-muted" />
                <input
                  value={q}
                  onChange={(e) => setQ(e.target.value)}
                  placeholder={searchPlaceholder ?? t("common.search")}
                  className="w-full bg-transparent text-[13px] text-foreground outline-none placeholder:text-muted"
                />
              </div>
            )}
            {toolbar}
          </div>

          {pagination && (
            <div className="flex items-center gap-3 text-[13px] text-muted">
              <label className="flex items-center gap-1.5">
                {t("admin:shared.perPage")}
                <span className="inline-block w-[68px]">
                  <Select
                    value={String(size)}
                    onChange={(v) => handlePageSize(Number(v))}
                    options={pageSizeOptions.map((n) => ({ value: String(n), label: String(n) }))}
                    size="sm"
                  />
                </span>
              </label>
              <span>
                {displayed.length > 0 ? page * size + 1 : 0}–{Math.min((page + 1) * size, displayed.length)} / {displayed.length}
              </span>
              <div className="flex items-center gap-0.5">
                <button
                  disabled={page === 0}
                  onClick={() => setPage((p) => Math.max(0, p - 1))}
                  className="rounded-md p-1.5 transition hover:bg-surface disabled:opacity-30"
                  aria-label={t("admin:shared.prevPage")}
                >
                  <ChevronUp size={15} className="-rotate-90" />
                </button>
                <span className="min-w-[32px] text-center tabular-nums text-foreground">
                  {page + 1}
                </span>
                <button
                  disabled={page >= totalPages - 1}
                  onClick={() => setPage((p) => Math.min(totalPages - 1, p + 1))}
                  className="rounded-md p-1.5 transition hover:bg-surface disabled:opacity-30"
                  aria-label={t("admin:shared.nextPage")}
                >
                  <ChevronUp size={15} className="rotate-90" />
                </button>
              </div>
            </div>
          )}
        </div>
      )}

      {/* 批量操作栏：有选中项时出现，显示数量 + 清除 + 各页面自定义动作 */}
      {selectable && selectedKeys.size > 0 && (
        <div className="mb-3 flex flex-wrap items-center gap-3 rounded-xl border border-line bg-accent-soft px-3 py-2" data-testid="batch-bar">
          <Checkbox
            checked
            onChange={() => setSelected(new Set())}
            label={<span className="text-[13px] font-medium text-foreground">{t("common.selectedCount", { count: selectedKeys.size })}</span>}
          />
          <button
            type="button"
            onClick={() => setSelected(new Set())}
            className="text-[13px] font-medium text-accent hover:underline"
          >
            {t("common.clear")}
          </button>
          {batchActions && <div className="ml-auto flex flex-wrap items-center gap-2">{batchActions([...selectedKeys])}</div>}
        </div>
      )}

      {error && !loading ? (
        <div className="rounded-xl border border-line">
          <ErrorState description={error} onRetry={onRetry} />
        </div>
      ) : loading ? (
        <div className="overflow-hidden rounded-xl border border-line">
          <div className="overflow-x-auto">
            <table className="w-full" style={{ minWidth }}>
              <thead>
                <tr className="border-b border-line bg-surface">
                  {selectable && <th className={headerCls} style={{ width: 44 }} aria-hidden />}
                  {columns.map((c) => (
                    <th key={c.key} className={`${headerCls} ${c.hideOnMobile ? "hidden sm:table-cell" : ""}`}>
                      {c.header}
                    </th>
                  ))}
                  {rowActions && <th className={headerCls} style={{ width: 44 }} aria-hidden />}
                </tr>
              </thead>
              <tbody>
                {Array.from({ length: skeletonRows }).map((_, r) => (
                  <tr key={r} className="border-b border-line last:border-0">
                    {selectable && <td className="px-4 py-3"><Skeleton className="h-4 w-4" /></td>}
                    {columns.map((c) => (
                      <td key={c.key} className={`px-4 py-3 ${c.hideOnMobile ? "hidden sm:table-cell" : ""}`}>
                        <Skeleton className="h-4 w-full" />
                      </td>
                    ))}
                    {rowActions && <td className="px-4 py-3" />}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      ) : !displayed.length && empty ? (
        <EmptyState icon={<Inbox className="h-6 w-6" />} title={empty.title} description={empty.description} action={empty.action} />
      ) : (
        <div className={`overflow-auto rounded-xl border border-line ${stickyHeader ? "max-h-[72vh]" : ""}`}>
          <table className="w-full" style={{ minWidth }}>
            <thead>
              <tr className="border-b border-line">
                {selectable && (
                  <th className={`${headerCls} ${stickyCls}`} style={{ width: 44 }}>
                    <Checkbox
                      checked={allPageSelected}
                      indeterminate={somePageSelected}
                      onChange={togglePage}
                      label={<span className="sr-only">{t("common.selectAll")}</span>}
                    />
                  </th>
                )}
                {columns.map((c) => (
                  <th
                    key={c.key}
                    style={c.width ? { width: c.width } : undefined}
                    className={`${headerCls} ${stickyCls} whitespace-nowrap ${c.hideOnMobile ? "hidden sm:table-cell" : ""} ${
                      c.sortable && pagination ? "cursor-pointer select-none hover:text-foreground" : ""
                    }`}
                    onClick={() => {
                      if (c.sortable && pagination) toggleSort(c.key);
                    }}
                  >
                    <span className="inline-flex items-center gap-1" title={c.headerHint}>
                      {c.header}
                      {c.headerHint && (
                        <span aria-hidden className="cursor-help text-muted/70">ⓘ</span>
                      )}
                      {c.sortable && pagination && sortKey === c.key && (
                        sortDir === "asc" ? <ChevronUp size={13} /> : <ChevronDown size={13} />
                      )}
                    </span>
                  </th>
                ))}
                {rowActions && <th className={`${headerCls} ${stickyCls}`} style={{ width: 44 }} aria-hidden />}
              </tr>
            </thead>
            <tbody>
              {paginated.map((row) => {
                const key = rowKey(row);
                return (
                  <tr
                    key={key}
                    onClick={onRowClick ? () => onRowClick(row) : undefined}
                    className={`border-b border-line last:border-0 transition-colors hover:bg-surface ${onRowClick ? "cursor-pointer" : ""}`}
                  >
                    {selectable && (
                      <td className="px-4 py-3" onClick={(e) => e.stopPropagation()}>
                        <Checkbox
                          checked={selectedKeys.has(key)}
                          onChange={(checked) => toggleRow(key, checked)}
                          label={<span className="sr-only">{key}</span>}
                        />
                      </td>
                    )}
                    {columns.map((c) => (
                      <td
                        key={c.key}
                        className={`px-4 py-3 text-[13px] text-foreground ${c.className ?? ""} ${c.hideOnMobile ? "hidden sm:table-cell" : ""}`}
                      >
                        {c.render ? c.render(row) : String((row as Record<string, unknown>)[c.key] ?? "")}
                      </td>
                    ))}
                    {rowActions && (
                      <td className="px-2 py-3 text-right" onClick={(e) => e.stopPropagation()}>
                        <Menu
                          align="end"
                          ariaLabel={t("common.moreActions")}
                          trigger={
                            <button
                              type="button"
                              aria-label={t("common.moreActions")}
                              className="inline-flex h-9 w-9 items-center justify-center rounded-full text-muted transition hover:bg-surface-sunken hover:text-foreground"
                            >
                              <MoreHorizontal size={16} />
                            </button>
                          }
                          items={rowActions(row)}
                        />
                      </td>
                    )}
                  </tr>
                );
              })}
              {!displayed.length && (
                <tr>
                  <td colSpan={colSpan} className="px-4 py-10 text-center text-[13px] text-muted">
                    {t("common.empty")}
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}

function sizeFromRows(total: number): number {
  if (total <= 10) return 10;
  if (total <= 25) return 15;
  return 25;
}
