"use client";

import { useMemo } from "react";
import { useI18n } from "@/lib/i18n/provider";

/**
 * 自绘 SVG 折线图（仓库无图表库，不引依赖）。
 *
 * 设计要点：
 * - viewBox + preserveAspectRatio="none" 让图随容器宽度拉伸，描边用
 *   vector-effect="non-scaling-stroke" 保持 1.5px 不变形；坐标文字一律用 HTML 渲染，
 *   避免非等比缩放把字拉糊。
 * - 配色只走 globals.css 的 CSS 变量 token（--accent/--success/--warning/--error/--line/--muted），
 *   深浅主题自动跟随，不写死十六进制。
 * - 空数据 / 单点 / 全 0 都有明确表现，绝不"猜"一个 0% 的线贴在底部误导读数。
 */

export type LinePoint = { label: string; value: number };

const WIDTH = 600;
const PAD_TOP = 10;
const PAD_BOTTOM = 10;

/** 字节数 → B/KB/MB/GB/TB（1024 进制） */
export function formatBytes(value: number): string {
  if (!Number.isFinite(value)) return "-";
  const units = ["B", "KB", "MB", "GB", "TB", "PB"];
  let n = value;
  let i = 0;
  while (Math.abs(n) >= 1024 && i < units.length - 1) {
    n /= 1024;
    i += 1;
  }
  // 字节为整数展示，其余单位保留有效位数（1.05 MB 与 12.3 MB 都读得清）
  const digits = i === 0 ? 0 : Math.abs(n) >= 100 ? 0 : Math.abs(n) >= 10 ? 1 : 2;
  return `${n.toFixed(digits)} ${units[i]}`;
}

/** 毫秒 → ms / s */
export function formatMs(value: number): string {
  if (!Number.isFinite(value)) return "-";
  if (value < 1000) return `${Math.round(value)} ms`;
  return `${(value / 1000).toFixed(2)} s`;
}

/** 计数 → 千分位（大数缩写为 k/万） */
export function formatCount(value: number): string {
  if (!Number.isFinite(value)) return "-";
  if (Math.abs(value) >= 10000) return `${(value / 1000).toFixed(1)}k`;
  return value.toLocaleString("zh-CN", { maximumFractionDigits: 0 });
}

/** 百分比 */
export function formatPercent(value: number): string {
  if (!Number.isFinite(value)) return "-";
  return `${value.toFixed(value >= 10 ? 1 : 2)}%`;
}

/** 带宽：字节/秒 → "12.3 MB/s" */
export function formatBytesPerSec(value: number): string {
  if (!Number.isFinite(value)) return "-";
  return `${formatBytes(value)}/s`;
}

interface LineChartProps {
  points: LinePoint[];
  /** 绘图区高度（px），标签行另计 */
  height?: number;
  /** 线条颜色：传 CSS 变量 token，默认主色 */
  color?: string;
  formatValue?: (value: number) => string;
  /** 空数据时的提示文案 */
  emptyText?: string;
  /** 供读屏器识别的图形说明 */
  ariaLabel?: string;
}

export function LineChart({
  points,
  height = 150,
  color = "var(--accent)",
  formatValue = formatCount,
  emptyText,
  ariaLabel,
}: LineChartProps) {
  const { t } = useI18n();
  // 过滤掉非有限值（后端缺列/null 时不至于整条线 NaN 断裂）
  const items = useMemo(
    () => points.filter((p) => Number.isFinite(p.value)),
    [points],
  );

  const geometry = useMemo(() => {
    if (items.length === 0) return null;
    const innerH = Math.max(20, height - PAD_TOP - PAD_BOTTOM);
    const values = items.map((p) => Math.max(0, p.value));
    // 全 0 时把上界抬到 1，让线贴在底部而不是除以 0
    const max = Math.max(...values, 1);
    const coords = values.map((v, i) => ({
      x: items.length > 1 ? (i * WIDTH) / (items.length - 1) : WIDTH / 2,
      y: PAD_TOP + innerH - (v / max) * innerH,
      value: v,
    }));
    const line = coords.map((c) => `${c.x.toFixed(2)},${c.y.toFixed(2)}`).join(" ");
    const area = `M 0,${(PAD_TOP + innerH).toFixed(2)} L ${line.split(" ").join(" L ")} L ${WIDTH},${(PAD_TOP + innerH).toFixed(2)} Z`;
    return {
      coords,
      line,
      area,
      max,
      innerH,
      // 点多时不画实心点，只保留悬浮热区，避免糊成一片
      showDots: coords.length <= 60,
    };
  }, [items, height]);

  if (!geometry) {
    return (
      <div
        className="flex items-center justify-center rounded-xl border border-dashed border-line bg-surface-raised px-4 text-center text-[12px] text-muted"
        style={{ height }}
      >
        {emptyText ?? t("admin:shared.chartEmpty")}
      </div>
    );
  }

  const first = items[0]?.label ?? "";
  const middle = items[Math.floor((items.length - 1) / 2)]?.label ?? "";
  const last = items[items.length - 1]?.label ?? "";

  return (
    <div className="w-full">
      <div className="mb-1 flex items-baseline justify-between text-[11px] text-muted">
        <span>{t("admin:shared.chartPeak")} {formatValue(geometry.max)}</span>
        <span>0</span>
      </div>
      <svg
        viewBox={`0 0 ${WIDTH} ${height}`}
        width="100%"
        height={height}
        preserveAspectRatio="none"
        role="img"
        aria-label={ariaLabel ?? t("admin:shared.chartAria", { n: items.length })}
        className="block w-full overflow-visible"
      >
        {/* 水平参考线：25/50/75% 三条 + 基线 */}
        {[0.25, 0.5, 0.75, 1].map((ratio) => {
          const y = PAD_TOP + geometry.innerH - ratio * geometry.innerH;
          return (
            <line
              key={ratio}
              x1={0}
              x2={WIDTH}
              y1={y}
              y2={y}
              stroke="var(--line)"
              strokeWidth={1}
              vectorEffect="non-scaling-stroke"
              strokeDasharray={ratio === 1 ? undefined : "3 4"}
            />
          );
        })}
        <line
          x1={0}
          x2={WIDTH}
          y1={PAD_TOP + geometry.innerH}
          y2={PAD_TOP + geometry.innerH}
          stroke="var(--line)"
          strokeWidth={1}
          vectorEffect="non-scaling-stroke"
        />
        {items.length > 1 ? (
          <path d={geometry.area} fill={color} fillOpacity={0.12} stroke="none" />
        ) : null}
        {items.length > 1 ? (
          <polyline
            points={geometry.line}
            fill="none"
            stroke={color}
            strokeWidth={1.6}
            strokeLinejoin="round"
            strokeLinecap="round"
            vectorEffect="non-scaling-stroke"
          />
        ) : null}
        {geometry.showDots
          ? geometry.coords.map((c, i) => (
              <circle key={i} cx={c.x} cy={c.y} r={2.4} fill={color} vectorEffect="non-scaling-stroke" />
            ))
          : null}
        {/* 透明热区：悬浮显示该点 label + value */}
        {geometry.coords.map((c, i) => (
          <circle key={`hit-${i}`} cx={c.x} cy={c.y} r={5} fill="transparent">
            <title>{`${items[i].label} · ${formatValue(items[i].value)}`}</title>
          </circle>
        ))}
      </svg>
      <div className="mt-1 flex items-baseline justify-between gap-2 text-[11px] text-muted">
        <span className="truncate">{first}</span>
        {items.length > 2 ? <span className="truncate text-center">{middle}</span> : null}
        <span className="truncate text-right">{last}</span>
      </div>
    </div>
  );
}
