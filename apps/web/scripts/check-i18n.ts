#!/usr/bin/env npx tsx
/**
 * i18n 完整性检查（Spec 13）：
 *  1. 每个 namespace 的四语文件 key 集合一致（以 zh-CN 为基准，缺 key = 阻断）；
 *  2. 同一 key 的 {{占位符}} 在四语中一致（不一致 = 阻断）；
 *  3. 基准语言非空的 key 在其它语言为空串 = 阻断（漏翻）；
 *  4. 源码中引用的 site: / admin:siteInfo 文案 key 必须真实存在（拼写防呆）。
 *
 * 用法：npx tsx scripts/check-i18n.ts；退出码非 0 = 存在问题。
 */
import * as fs from "node:fs";
import * as path from "node:path";

const ROOT = path.resolve(__dirname, "..");
const LOCALES_DIR = path.join(ROOT, "public", "locales");
const SRC_DIR = path.join(ROOT, "src");
const LOCALES = ["zh-CN", "zh-TW", "en", "fr"];
const BASE = "zh-CN";
/**
 * 空译文按错误处理的命名空间（Spec 13 起新增的 namespace 由本检查强约束；
 * 历史 namespace 中个别空值是仓储既有选择，例如 en/fr 的 status.heatmap.incidentUnit
 * 由标签承担复数语义，此时只提示、不阻断）。
 */
const STRICT_NAMESPACES = new Set(["site"]);
const NAMESPACES = fs.readdirSync(path.join(LOCALES_DIR, BASE)).filter((f) => f.endsWith(".json")).map((f) => f.replace(/\.json$/, ""));

type Json = Record<string, unknown>;

const errors: string[] = [];
const warnings: string[] = [];

function readJson(file: string): Json {
  return JSON.parse(fs.readFileSync(file, "utf-8")) as Json;
}

function flatten(obj: Json, prefix = ""): Map<string, string> {
  const out = new Map<string, string>();
  for (const [k, v] of Object.entries(obj)) {
    const key = prefix ? `${prefix}.${k}` : k;
    if (v !== null && typeof v === "object") {
      for (const [ik, iv] of flatten(v as Json, key)) out.set(ik, iv);
    } else {
      out.set(key, String(v));
    }
  }
  return out;
}

function placeholders(value: string): string[] {
  return [...value.matchAll(/\{\{\s*(\w+)\s*\}\}/g)].map((m) => m[1]).sort();
}

const baseMaps = new Map<string, Map<string, string>>();
for (const ns of NAMESPACES) {
  const file = path.join(LOCALES_DIR, BASE, `${ns}.json`);
  baseMaps.set(ns, flatten(readJson(file)));
}

for (const locale of LOCALES) {
  if (locale === BASE) continue;
  for (const ns of NAMESPACES) {
    const file = path.join(LOCALES_DIR, locale, `${ns}.json`);
    if (!fs.existsSync(file)) {
      errors.push(`[missing-file] ${locale}/${ns}.json 不存在`);
      continue;
    }
    const map = flatten(readJson(file));
    const base = baseMaps.get(ns)!;
    for (const [key, baseValue] of base) {
      if (!map.has(key)) {
        errors.push(`[missing-key] ${locale}/${ns}.json 缺少 ${key}`);
        continue;
      }
      const value = map.get(key)!;
      if (baseValue.trim() !== "" && value.trim() === "") {
        const note = `[empty-value] ${locale}/${ns}.json ${key} 为空（基准语言非空）`;
        if (STRICT_NAMESPACES.has(ns)) errors.push(note);
        else warnings.push(note);
      }
      const bp = placeholders(baseValue).join(",");
      const vp = placeholders(value).join(",");
      if (bp !== vp) {
        errors.push(`[placeholder-mismatch] ${locale}/${ns}.json ${key} 占位符不一致（基准 [${bp}] vs 实际 [${vp}]）`);
      }
    }
    for (const key of map.keys()) {
      if (!base.has(key)) warnings.push(`[extra-key] ${locale}/${ns}.json 多出 ${key}`);
    }
  }
}

// ---- 源码引用检查（仅覆盖 Spec 13 新引入的 key 前缀，避免历史文案误报）----
function walk(dir: string): string[] {
  const out: string[] = [];
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (entry.name === "node_modules" || entry.name.startsWith(".")) continue;
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) out.push(...walk(full));
    else if (/\.(tsx?|jsx?)$/.test(entry.name)) out.push(full);
  }
  return out;
}

const siteMap = baseMaps.get("site");
const adminMap = baseMaps.get("admin");
const usageRe = /["'`](site|admin):([A-Za-z0-9_.]+)["'`]/g;

for (const file of walk(SRC_DIR)) {
  const content = fs.readFileSync(file, "utf-8");
  for (const match of content.matchAll(usageRe)) {
    const ns = match[1];
    const key = match[2];
    if (ns === "site" && siteMap) {
      if (!siteMap.has(key)) errors.push(`[unknown-key] ${path.relative(ROOT, file)} 引用了不存在的 site:${key}`);
    }
    if (ns === "admin" && adminMap && key.startsWith("siteInfo.")) {
      if (!adminMap.has(key)) errors.push(`[unknown-key] ${path.relative(ROOT, file)} 引用了不存在的 admin:${key}`);
    }
  }
}

for (const w of warnings) console.warn(w);
if (errors.length > 0) {
  for (const e of errors) console.error(e);
  console.error(`\ni18n 完整性检查失败：${errors.length} 个问题`);
  process.exit(1);
}
console.log(`i18n 完整性检查通过（${NAMESPACES.length} 个 namespace × ${LOCALES.length} 种语言）`);
