import { useTranslation } from "react-i18next";
import { NAMESPACES } from "./locale";
import { DEFAULT_LOCALE, isSupportedLocale, type Locale } from "./locale";

// 日期/数字/货币一律走 Intl：新增语言时无需改动任何格式化逻辑。
// 组件内用 useFormatter()（跟随当前语言），非组件场景显式传 locale。

export type IntlLocaleInput = Locale | string | undefined | null;

function toIntlLocale(locale: IntlLocaleInput): string {
  return isSupportedLocale(locale) ? locale : DEFAULT_LOCALE;
}

export function formatDateTime(
  value: Date | string | number | null | undefined,
  locale: IntlLocaleInput,
  options: Intl.DateTimeFormatOptions = { dateStyle: "medium", timeStyle: "short" },
  fallback = "—"
): string {
  if (value === null || value === undefined || value === "") return fallback;
  const date = value instanceof Date ? value : new Date(value);
  if (Number.isNaN(date.getTime())) return fallback;
  return new Intl.DateTimeFormat(toIntlLocale(locale), options).format(date);
}

export function formatDate(
  value: Date | string | number | null | undefined,
  locale: IntlLocaleInput,
  options: Intl.DateTimeFormatOptions = { dateStyle: "medium" },
  fallback = "—"
): string {
  return formatDateTime(value, locale, options, fallback);
}

export function formatNumber(
  value: number | null | undefined,
  locale: IntlLocaleInput,
  options: Intl.NumberFormatOptions = {},
  fallback = "—"
): string {
  if (value === null || value === undefined || !Number.isFinite(value)) return fallback;
  return new Intl.NumberFormat(toIntlLocale(locale), options).format(value);
}

/** 货币：入参为最小单位（分），Intl 负责小数位与符号位置。 */
export function formatCurrency(
  minorUnits: number | null | undefined,
  currency: string,
  locale: IntlLocaleInput,
  fallback = "—"
): string {
  if (minorUnits === null || minorUnits === undefined || !Number.isFinite(minorUnits)) return fallback;
  const fractionDigits = minorUnits % 100 === 0 ? 0 : 2;
  return new Intl.NumberFormat(toIntlLocale(locale), {
    style: "currency",
    currency,
    minimumFractionDigits: fractionDigits,
    maximumFractionDigits: fractionDigits,
  }).format(minorUnits / 100);
}

const BYTE_UNITS = ["B", "KB", "MB", "GB", "TB", "PB"] as const;

export function formatBytes(
  bytes: number | null | undefined,
  locale: IntlLocaleInput,
  fallback = "—"
): string {
  if (bytes === null || bytes === undefined || !Number.isFinite(bytes)) return fallback;
  if (bytes <= 0) return `0 ${BYTE_UNITS[0]}`;
  let unit = 0;
  let value = bytes;
  while (value >= 1024 && unit < BYTE_UNITS.length - 1) {
    value /= 1024;
    unit += 1;
  }
  const maximumFractionDigits = unit === 0 ? 0 : value >= 100 ? 0 : 1;
  return `${formatNumber(value, locale, { maximumFractionDigits })} ${BYTE_UNITS[unit]}`;
}

/** 组件内格式化（跟随当前语言）。 */
export function useFormatter() {
  const { i18n } = useTranslation([...NAMESPACES]);
  const resolved = i18n.resolvedLanguage;
  const locale: Locale = isSupportedLocale(resolved) ? resolved : DEFAULT_LOCALE;
  return {
    locale,
    dateTime: (value: Date | string | number | null | undefined, options?: Intl.DateTimeFormatOptions) =>
      formatDateTime(value, locale, options),
    date: (value: Date | string | number | null | undefined, options?: Intl.DateTimeFormatOptions) =>
      formatDate(value, locale, options),
    number: (value: number | null | undefined, options?: Intl.NumberFormatOptions) =>
      formatNumber(value, locale, options),
    currency: (minorUnits: number | null | undefined, currency: string) =>
      formatCurrency(minorUnits, currency, locale),
    bytes: (bytes: number | null | undefined) => formatBytes(bytes, locale),
  };
}
