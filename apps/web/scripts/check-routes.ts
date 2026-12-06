#!/usr/bin/env npx tsx
/**
 * 路由完整性检查脚本（强化版）
 *
 * 检查四类问题：
 *  1. 注册了（静态）但缺少 page.tsx 文件              → 错误（阻断构建）
 *  2. 注册了（动态）但缺少 page.tsx 文件              → 错误（阻断构建）
 *  3. 导航中引用了但“不在注册表 / 无对应页面 / 非 API”的路径 → 错误（即死链，阻断构建）
 *  4. 注册了但全代码导航无任何引用的“孤儿路由”        → 警告（不阻断构建）
 *
 * 页面发现会忽略 Next.js 路由组 (group) 段，支持 (app)/library 这类结构。
 * 仅扫描“导航上下文”，避免把 API 请求路径（如 apiFetch("/auth/login")）误判为前端死链：
 *  - <Link href="..."> / <a href="...">（含 href={"/x"}、href={cond ? "/x" : "/y"}、href={`/x/${..}`}）
 *  - router.push("/x") / router.replace("/x") / router.prefetch("/x")
 *  - window.location.assign("/x") / window.location.href = "/x"
 *  - redirect(new URL("/x", ...)) / NextResponse.redirect(new URL("/x", ...))
 *  - ROUTES.xxx / ROUTES.admin.yyy（从 routes.ts 解析真实路径）
 *
 * 用法：npx tsx scripts/check-routes.ts
 * 退出码 0 = 通过；非 0 = 发现阻断级问题
 */

import * as fs from "node:fs";
import * as path from "node:path";
import { ALL_STATIC_ROUTES, DYNAMIC_ROUTE_PAGES } from "../src/lib/routes";

const APP_DIR = path.resolve(__dirname, "..", "src", "app");
const SRC_DIR = path.resolve(__dirname, "..", "src");
const ROUTES_FILE = path.resolve(SRC_DIR, "lib", "routes.ts");

// 后端 API 路径统一放行，不视为前端死链
const API_ALLOWLIST = ["/api/"];

// ---------------------------------------------------------------- 反查真实页面
function walkDir(dir: string): string[] {
  const out: string[] = [];
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (entry.name === "node_modules" || entry.name.startsWith(".")) continue;
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) out.push(...walkDir(full));
    else if (/\.(tsx?|jsx?|mjs)$/.test(entry.name)) out.push(full);
  }
  return out;
}

const servedStatic = new Set<string>();
const servedDynamicPrefixes = new Set<string>();
for (const file of walkDir(APP_DIR)) {
  if (!file.endsWith("page.tsx")) continue;
  const relDir = path.dirname(path.relative(APP_DIR, file));
  const segs = relDir.split("/").filter(Boolean).filter((s) => !s.startsWith("(") && s !== ".");
  const dynIdx = segs.findIndex((s) => s.startsWith("["));
  if (dynIdx === -1) {
    servedStatic.add(segs.length ? "/" + segs.join("/") : "/");
  } else {
    servedDynamicPrefixes.add("/" + segs.slice(0, dynIdx).join("/"));
  }
}

// ---------------------------------------------------------------- 1 & 2. 注册表 -> 页面存在性
const missingStatic = ALL_STATIC_ROUTES.filter((r) => !servedStatic.has(r));

const missingDynamic: string[] = [];
for (const key of Object.keys(DYNAMIC_ROUTE_PAGES)) {
  const segs = key.split("/").filter(Boolean);
  const dynIdx = segs.findIndex((s) => s.startsWith("["));
  const prefix = "/" + segs.slice(0, dynIdx).join("/");
  if (!servedDynamicPrefixes.has(prefix)) missingDynamic.push(key);
}

// ---------------------------------------------------------------- 解析 routes.ts 的值映射
const routesSrc = fs.readFileSync(ROUTES_FILE, "utf-8");
const valueMap = new Map<string, string>();
for (const m of routesSrc.matchAll(/(\w+):\s*"([^"]+)"/g)) valueMap.set(m[1], m[2]);
const adminBlock = routesSrc.match(/admin:\s*\{([^}]*)\}/)?.[1] ?? "";
for (const m of adminBlock.matchAll(/(\w+):\s*"([^"]+)"/g)) valueMap.set("admin." + m[1], m[2]);
for (const m of routesSrc.matchAll(/(\w+)\s*=\s*\([^)]*\)\s*=>\s*"([^"]+)"/g)) valueMap.set(m[1], m[2]);

function clean(p: string): string {
  return p.replace(/\$\{[^}]*\}/g, "").split("?")[0].split("#")[0];
}

// ---------------------------------------------------------------- 3. 收集导航引用
const referenced = new Set<string>();
for (const file of walkDir(SRC_DIR)) {
  if (path.resolve(file) === ROUTES_FILE) continue; // 声明本身不算引用
  const content = fs.readFileSync(file, "utf-8");

  for (const m of content.matchAll(/<(Link|a)\b[^>]*?\shref=["'`](\/[^"'`?#]+)["'`]/gi)) {
    referenced.add(clean(m[2]));
  }
  for (const m of content.matchAll(/href=\{([^}]*)\}/g)) {
    const block = m[1];
    for (const q of block.matchAll(/["'`](\/[^"'`?#]+)["'`]/g)) referenced.add(clean(q[1]));
    for (const t of block.matchAll(/`(\/[^`?]*?)(\$\{)?/g)) referenced.add(clean(t[1]));
  }
  for (const m of content.matchAll(/router\.(?:push|replace|prefetch)\s*\(\s*["'`](\/[^"'`?#]+)["'`]/gi)) {
    referenced.add(clean(m[1]));
  }
  for (const m of content.matchAll(/window\.location\.(?:assign|replace|href\s*=)\s*["'`](\/[^"'`?#]+)["'`]/gi)) {
    referenced.add(clean(m[1]));
  }
  for (const m of content.matchAll(/(?:redirect|NextResponse\.redirect)\s*\(\s*new\s+URL\s*\(\s*["'`](\/[^"'`?#]+)["'`]/gi)) {
    referenced.add(clean(m[1]));
  }
  for (const m of content.matchAll(/ROUTES((?:\.[A-Za-z_]\w*)+)/g)) {
    const val = valueMap.get(m[1].slice(1));
    if (val) referenced.add(clean(val));
  }
}

const staticSet = new Set(ALL_STATIC_ROUTES);
const deadRefs: string[] = [];
for (const ref of referenced) {
  if (ref === "/") continue;
  if (staticSet.has(ref)) continue;
  if (API_ALLOWLIST.some((p) => ref.startsWith(p))) continue;
  if ([...servedDynamicPrefixes].some((p) => ref === p || ref.startsWith(p))) continue;
  deadRefs.push(ref);
}
deadRefs.sort();

// ---------------------------------------------------------------- 4. 孤儿路由（仅警告）
const referencedStatic = new Set<string>();
for (const ref of referenced) if (staticSet.has(ref)) referencedStatic.add(ref);
const orphanWarnings: string[] = [];
for (const route of ALL_STATIC_ROUTES) {
  if (route === "/") continue;
  if (!referencedStatic.has(route)) orphanWarnings.push(route);
}

// ---------------------------------------------------------------- 报告
let exitCode = 0;

if (missingStatic.length > 0) {
  console.error("❌ 注册了静态路由但缺少 page.tsx：");
  for (const r of missingStatic) console.error(`   ${r}`);
  exitCode = 1;
} else {
  console.log("✅ 所有注册静态路由都有对应 page.tsx");
}

if (missingDynamic.length > 0) {
  console.error("❌ 注册了动态路由但缺少 page.tsx：");
  for (const r of missingDynamic) console.error(`   ${r}`);
  exitCode = 1;
} else {
  console.log("✅ 所有注册动态路由都有对应 page.tsx");
}

if (deadRefs.length > 0) {
  console.error("❌ 导航中引用了但不在路由注册表 / 无对应页面的路径（死链）：");
  for (const r of deadRefs) console.error(`   ${r}`);
  exitCode = 1;
} else {
  console.log("✅ 所有导航引用都已在注册表中且存在对应页面（无死链）");
}

if (orphanWarnings.length > 0) {
  console.warn("⚠️  注册了但全站导航无引用的孤儿路由（建议清理/补导航，不阻断构建）：");
  for (const r of orphanWarnings) console.warn(`   ${r}`);
} else {
  console.log("✅ 无孤儿静态路由");
}

process.exit(exitCode);
