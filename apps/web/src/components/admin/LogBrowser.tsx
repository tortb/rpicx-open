"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { useI18n } from "@/lib/i18n/provider";
import { DataTable, type Column } from "@/components/admin/DataTable";
import { Select } from "@/components/ui/select";
import { ErrorBar } from "@/components/admin/ErrorBar";
import { useToast } from "@/components/admin/Toast";
import { apiFetch } from "@/lib/auth";
import {
  createLogExportTask,
  downloadLogExportTask,
  exportLogs,
  fetchLogExportTasks,
  type LogExportFormat,
  type LogExportTable,
  type LogExportTask,
  type LogExportTaskStatus,
} from "@/lib/admin-api";

/**
 * 统一日志（Spec 07）四类日志页共用的查询骨架：时间范围 + 类型/用户等筛选 + 分页。
 * 每张表的查询模式与列不同，所以页面各自独立，这里只收敛交互外壳。
 */
export type LogFilterField =
  | { kind: "text"; key: string; label: string; placeholder?: string }
  | { kind: "select"; key: string; label: string; options: { value: string; label: string }[] };

const PAGE_SIZE = 20;

const inputClass = "rounded border border-line bg-transparent px-2 py-1 text-xs";

function localISO(date: Date): string {
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

export function LogBrowser<T>({
  endpoint,
  fields,
  columns,
  emptyTitle,
  emptyDescription,
  defaultDays = 7,
  exportTable,
}: {
  endpoint: string;
  fields: LogFilterField[];
  columns: Column<T>[];
  emptyTitle: string;
  emptyDescription?: string;
  defaultDays?: number;
  /** Spec 17-2：传入后端日志表名后显示导出入口（TXT/Excel），导出沿用当前筛选条件 */
  exportTable?: LogExportTable;
}) {
  const { t } = useI18n();
  const [range, setRange] = useState(() => ({
    start: localISO(new Date(Date.now() - defaultDays * 86400000)),
    end: localISO(new Date()),
  }));
  const [filters, setFilters] = useState<Record<string, string>>({});
  const [offset, setOffset] = useState(0);
  const [rows, setRows] = useState<T[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const query = useMemo(() => {
    const sp = new URLSearchParams({ limit: String(PAGE_SIZE), offset: String(offset) });
    // datetime-local 不带时区，交给 Date 补齐时区后再输出 RFC3339，否则后端解析失败
    const start = new Date(range.start);
    const end = new Date(range.end);
    if (!Number.isNaN(start.getTime())) sp.set("start", start.toISOString());
    if (!Number.isNaN(end.getTime())) sp.set("end", end.toISOString());
    for (const [key, value] of Object.entries(filters)) {
      if (value.trim()) sp.set(key, value.trim());
    }
    return sp.toString();
  }, [range, filters, offset]);

  // Spec 17-2：导出与列表共用同一份筛选口径，只去掉分页参数。
  // 用户刚排完任务要立刻在台账里看到，所以把它作为刷新信号传给面板
  const [taskRefresh, setTaskRefresh] = useState(0);
  const exportParams = useMemo(() => {
    const params: Record<string, string> = {};
    for (const [key, value] of new URLSearchParams(query)) {
      if (key !== "limit" && key !== "offset") params[key] = value;
    }
    return params;
  }, [query]);

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await apiFetch<{ items: T[] | null; total: number }>(`${endpoint}?${query}`);
      setRows(res.items ?? []);
      setTotal(res.total ?? 0);
    } catch (e) {
      setError((e as Error).message);
      setRows([]);
    } finally {
      setLoading(false);
    }
  }, [endpoint, query]);

  useEffect(() => {
    // 首帧取数放到微任务里，避免在 effect 同步 setState 触发级联渲染（与本仓其它页面一致）
    queueMicrotask(() => void load());
  }, [load]);

  const resetPage = (fn: () => void) => {
    setOffset(0);
    fn();
  };

  return (
    <div className="flex flex-col gap-3">
      {error && <ErrorBar message={error} onRetry={load} />}
      <div className="flex flex-wrap items-end gap-3">
        <label className="flex flex-col gap-1 text-xs text-muted">
          <span>{t("admin:shared.startTime")}</span>
          <input
            type="datetime-local"
            className={inputClass}
            value={range.start}
            onChange={(e) => resetPage(() => setRange((prev) => ({ ...prev, start: e.target.value })))}
          />
        </label>
        <label className="flex flex-col gap-1 text-xs text-muted">
          <span>{t("admin:shared.endTime")}</span>
          <input
            type="datetime-local"
            className={inputClass}
            value={range.end}
            onChange={(e) => resetPage(() => setRange((prev) => ({ ...prev, end: e.target.value })))}
          />
        </label>
        {fields.map((field) =>
          field.kind === "select" ? (
            <label key={field.key} className="flex flex-col gap-1 text-xs text-muted">
              <span>{field.label}</span>
              <Select
                size="sm"
                className="w-44"
                aria-label={field.label}
                placeholder={t("admin:shared.all")}
                value={filters[field.key] ?? ""}
                onChange={(v) => resetPage(() => setFilters((prev) => ({ ...prev, [field.key]: v })))}
                options={field.options.map((o) => ({ value: o.value, label: o.label }))}
              />
            </label>
          ) : (
            <label key={field.key} className="flex flex-col gap-1 text-xs text-muted">
              <span>{field.label}</span>
              <input
                className={`${inputClass} w-44`}
                placeholder={field.placeholder}
                value={filters[field.key] ?? ""}
                onChange={(e) => resetPage(() => setFilters((prev) => ({ ...prev, [field.key]: e.target.value })))}
              />
            </label>
          ),
        )}
        <div className="ml-auto flex items-center gap-2 text-xs text-muted">
          {exportTable && (
            <LogExportButtons table={exportTable} params={exportParams} onQueued={() => setTaskRefresh((v) => v + 1)} />
          )}
          <button
            type="button"
            className={inputClass}
            disabled={offset === 0 || loading}
            onClick={() => setOffset(Math.max(0, offset - PAGE_SIZE))}
          >
            {t("admin:shared.prevPage")}
          </button>
          <span>
            {Math.floor(offset / PAGE_SIZE) + 1} / {Math.max(1, Math.ceil(total / PAGE_SIZE))} · {t("admin:shared.totalRows", { n: total })}
          </span>
          <button
            type="button"
            className={inputClass}
            disabled={offset + PAGE_SIZE >= total || loading}
            onClick={() => setOffset(offset + PAGE_SIZE)}
          >
            {t("admin:shared.nextPage")}
          </button>
        </div>
      </div>
      {exportTable && <LogExportTaskPanel refresh={taskRefresh} />}
      <DataTable
        columns={columns}
        rows={rows}
        rowKey={(row) => (row as { id?: string }).id ?? JSON.stringify(row).slice(0, 48)}
        loading={loading}
        empty={{ title: emptyTitle, description: emptyDescription }}
      />
    </div>
  );
}

// detail 已由后端统一脱敏，这里只做展示，不额外拼接请求原文
export function DetailCell({ value }: { value: unknown }) {
  if (value === null || value === undefined) return <span className="text-muted">-</span>;
  const text = typeof value === "string" ? value : JSON.stringify(value);
  if (!text || text === "{}") return <span className="text-muted">-</span>;
  return (
    <details className="max-w-[26rem]">
      <summary className="cursor-pointer truncate font-mono text-xs">{text.slice(0, 56)}</summary>
      <pre className="mt-2 max-h-64 overflow-auto whitespace-pre-wrap break-all rounded bg-surface p-2 font-mono text-[11px]">
        {text}
      </pre>
    </details>
  );
}

export function TimeCell({ value }: { value: string }) {
  return <span className="whitespace-nowrap text-xs text-muted">{new Date(value).toLocaleString()}</span>;
}

export function ShortId({ value }: { value?: string | null }) {
  if (!value) return <span className="text-muted">-</span>;
  return (
    <span className="font-mono text-xs" title={value}>
      {value.slice(0, 8)}
    </span>
  );
}

/**
 * 任务状态 → 文案键。用平铺键而不是 `exportTask.pending` 这种点号路径：
 * i18next 默认把点号当嵌套层级，而 admin:shared 整块是平铺结构，写成路径会在页面上露出键名。
 */
const EXPORT_TASK_STATUS_KEYS: Record<LogExportTaskStatus, string> = {
  pending: "exportTaskPending",
  running: "exportTaskRunning",
  done: "exportTaskDone",
  failed: "exportTaskFailed",
  expired: "exportTaskExpired",
};

/**
 * Spec 17-2：日志导出入口（TXT / Excel / 异步）。
 * 用带 Authorization 的 fetch 取 Blob 再触发下载（token 在请求头里，不能走 window.open）；
 * 失败时把后端错误原文（超 5000 行 / 跨度超 31 天等提示）展示给用户，无原文才退回本地化兜底文案。
 * 「异步导出」把当前筛选条件交给任务台账：超过同步上限不再让你缩小范围，而是排队生成文件。
 */
export function LogExportButtons({
  table,
  params,
  onQueued,
}: {
  table: LogExportTable;
  params?: Record<string, string>;
  onQueued?: () => void;
}) {
  const { t } = useI18n();
  const { error: toastError, success: toastSuccess } = useToast();
  const [busy, setBusy] = useState<LogExportFormat | null>(null);
  const [queuing, setQueuing] = useState(false);

  const download = async (format: LogExportFormat) => {
    setBusy(format);
    try {
      await exportLogs(table, format, params);
    } catch (e) {
      const message = (e as Error).message.trim();
      toastError(message || t("admin:shared.exportFailed"));
    } finally {
      setBusy(null);
    }
  };

  const queue = async () => {
    setQueuing(true);
    try {
      await createLogExportTask(table, "xlsx", params);
      toastSuccess(t("admin:shared.exportQueued"));
      onQueued?.();
    } catch (e) {
      const message = (e as Error).message.trim();
      toastError(message || t("admin:shared.exportFailed"));
    } finally {
      setQueuing(false);
    }
  };

  const formats: { format: LogExportFormat; label: string }[] = [
    { format: "txt", label: t("admin:shared.exportTxt") },
    { format: "xlsx", label: t("admin:shared.exportExcel") },
  ];
  return (
    <span className="flex items-center gap-2">
      {formats.map(({ format, label }) => (
        <button
          key={format}
          type="button"
          className={inputClass}
          disabled={busy !== null}
          data-testid={`log-export-${format}`}
          onClick={() => void download(format)}
        >
          {busy === format ? t("admin:shared.busy") : label}
        </button>
      ))}
      <button
        type="button"
        className={inputClass}
        disabled={queuing || busy !== null}
        data-testid="log-export-async"
        onClick={() => void queue()}
      >
        {queuing ? t("admin:shared.busy") : t("admin:shared.exportAsync")}
      </button>
    </span>
  );
}

/**
 * 异步导出任务单独占一行，不塞进按钮工具栏：工具栏里的按钮会随状态增删而整行重排，
 * 重排那一次点击会被浏览器判定到父容器上（第 16(a) 项的同类坑）。
 * 存在未终态任务时每 5 秒刷新一次，全部落定即停止轮询。
 */
export function LogExportTaskPanel({ refresh }: { refresh: number }) {
  const { t } = useI18n();
  const { error: toastError } = useToast();
  const [tasks, setTasks] = useState<LogExportTask[]>([]);
  const [busyId, setBusyId] = useState<string | null>(null);

  useEffect(() => {
    let stopped = false;
    void (async () => {
      try {
        const res = await fetchLogExportTasks();
        if (!stopped) setTasks(res.items);
      } catch {
        // 列表拉不到就保留上一次结果：任务真失败时下载接口会给错误原文
      }
    })();
    return () => {
      stopped = true;
    };
  }, [refresh]);

  const active = tasks.some((task) => task.status === "pending" || task.status === "running");
  useEffect(() => {
    if (!active) return;
    const timer = setInterval(() => {
      void fetchLogExportTasks().then((res) => setTasks(res.items)).catch(() => undefined);
    }, 5000);
    return () => clearInterval(timer);
  }, [active]);

  const downloadTask = async (task: LogExportTask) => {
    setBusyId(task.id);
    try {
      await downloadLogExportTask(task);
    } catch (e) {
      const message = (e as Error).message.trim();
      toastError(message || t("admin:shared.exportFailed"));
    } finally {
      setBusyId(null);
    }
  };

  if (tasks.length === 0) return null;

  return (
    <div className="rounded-lg border border-line bg-surface-raised px-3 py-2" data-testid="log-export-task-panel">
      <p className="mb-1 text-xs font-medium text-muted">{t("admin:shared.exportTasks")}</p>
      <ul className="flex flex-col gap-1">
        {tasks.map((task) => (
          <li key={task.id} className="flex items-center gap-3 text-xs">
            <span className="min-w-0 flex-1 truncate text-foreground">
              {task.file_name || `${task.log_table}.${task.format}`}
            </span>
            <span className="shrink-0 text-muted tabular-nums" data-testid={`log-export-task-status-${task.id}`}>
              {t(`admin:shared.${EXPORT_TASK_STATUS_KEYS[task.status]}`)}
              {task.status === "done" ? ` · ${task.row_count}` : ""}
              {task.error ? ` · ${task.error}` : ""}
            </span>
            {task.downloadable && (
              <button
                type="button"
                className={inputClass}
                disabled={busyId === task.id}
                data-testid={`log-export-task-download-${task.id}`}
                onClick={() => void downloadTask(task)}
              >
                {busyId === task.id ? t("admin:shared.busy") : t("admin:shared.exportTaskDownload")}
              </button>
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}
