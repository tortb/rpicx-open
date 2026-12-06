import Link from "next/link";
import type { ReactNode } from "react";
import { useI18n } from "@/lib/i18n/provider";

/**
 * 最小化 Markdown 渲染器（Spec 04：条款 / 指南正文）。
 *
 * 为什么自己写：apps/web/package.json 里没有 react-markdown / marked 等任何
 * Markdown 依赖，而本 Spec 明确禁止为此新增依赖；同时项目 CSP 收紧
 * （object-src 'none'、script-src 限定），用 dangerouslySetInnerHTML 直插
 * HTML 会把后端管理员写的 Markdown 变成存储型 XSS 面。因此这里把 Markdown
 * 解析成 React 元素树：不产生任何原始 HTML，链接协议白名单过滤。
 *
 * 支持范围（条款正文实际用到的语法）：
 * 标题 #..######、段落、无序/有序列表（含缩进嵌套）、表格、引用块 >、
 * 分隔线 ---、围栏代码 ```、**加粗**、*斜体*、`行内代码`、[链接](url)。
 */

// ---------------------------------------------------------------- 链接安全
const UNSAFE_SCHEME = /^(javascript|data|vbscript|file):/i;

type ResolvedLink = { href: string; kind: "external" | "internal" | "anchor" };

// 条款正文之间的互相引用（./用户协议.md 这种）指向各自的独立路由，
// 而不是 /docs/<slug>——seedterms 把条款类文档导入时 slug 为空，按 kind 取当前版本。
const LEGAL_LINK_ROUTES: Record<string, string> = {
  用户协议: "/terms",
  隐私政策: "/privacy",
  内容审核与申诉政策: "/moderation",
};

function legalRouteOf(href: string): string | null {
  const base = href.split("/").pop() ?? "";
  return LEGAL_LINK_ROUTES[base.replace(/\.md$/i, "")] ?? null;
}

/** 相对 .md 链接转文档站绝对地址（Spec 14：站内 /docs 已下线）；其它保持原样，外链加 noopener noreferrer。 */
function resolveHref(rawHref: string, rewriteDocLinks: boolean, locale?: string): ResolvedLink | null {
  const href = rawHref.trim();
  if (!href || UNSAFE_SCHEME.test(href)) return null;
  if (href.startsWith("#")) return { href, kind: "anchor" };

  // ./xxx.md、../xxx.md、xxx.md、/docs/xxx.md → 文档站对应页（含 #锚点）
  if (rewriteDocLinks) {
    const legal = legalRouteOf(href);
    if (legal) return { href: legal + (href.slice(href.indexOf("#")) || ""), kind: "internal" };
    // 文件名可能是中文，不能用 \w 限制
    const doc = href.match(/^(?:\.\.?\/|\/?docs\/)?([^#?]+?)\.md(#[\w-]*)?$/i);
    if (doc) {
      const slug = doc[1]
        .split("/")
        .filter((segment) => segment && segment !== ".")
        .map((segment) => encodeURIComponent(segment))
        .join("/");
      // 跨站目标要走 <a rel="noopener">，不能交给 next/link
      return { href: "#" + slug, kind: "anchor" };
    }
  }

  if (/^(https?:|mailto:|tel:)/i.test(href)) return { href, kind: "external" };
  // S-62：只承认单斜杠开头的站内绝对路径；`//host`（协议相对）会被浏览器解析成跨站目标。
  if (/^\/((?!\/))/.test(href)) return { href, kind: "internal" };
  // 其它协议（javascript:、data: 等）不给可点击入口。
  if (/^[a-z][a-z0-9+.-]*:/i.test(href)) return { href: "#", kind: "internal" };
  return { href, kind: "external" };
}

// ---------------------------------------------------------------- 行内解析
const INLINE = /(\*\*([^*]+)\*\*|\*([^*]+)\*|`([^`]+)`|\[([^\]]+)\]\(([^)\s]+)\))/;

function renderInline(text: string, keyPrefix: string, rewriteDocLinks: boolean, locale?: string): ReactNode[] {
  const nodes: ReactNode[] = [];
  const pattern = new RegExp(INLINE.source, "g");
  let cursor = 0;
  let index = 0;
  let match: RegExpExecArray | null;

  while ((match = pattern.exec(text)) !== null) {
    if (match.index > cursor) nodes.push(text.slice(cursor, match.index));
    const key = `${keyPrefix}-i${index++}`;
    if (match[2] !== undefined) nodes.push(<strong key={key} className="font-semibold text-foreground">{renderInline(match[2], key, rewriteDocLinks, locale)}</strong>);
    else if (match[3] !== undefined) nodes.push(<em key={k0(key)}>{renderInline(match[3], key, rewriteDocLinks, locale)}</em>);
    else if (match[4] !== undefined) nodes.push(<code key={key} className="rounded-md bg-surface px-1.5 py-0.5 font-mono text-[0.9em] text-foreground">{match[4]}</code>);
    else {
      const label = match[5] ?? "";
      const resolved = resolveHref(match[6] ?? "", rewriteDocLinks, locale);
      if (!resolved) nodes.push(label);
      else if (resolved.kind === "external")
        nodes.push(
          <a key={key} href={resolved.href} target="_blank" rel="noopener noreferrer" className="text-accent underline underline-offset-2 hover:brightness-110">
            {label}
          </a>,
        );
      else if (resolved.kind === "internal")
        nodes.push(
          <Link key={key} href={resolved.href} className="text-accent underline underline-offset-2 hover:brightness-110">
            {label}
          </Link>,
        );
      else nodes.push(<a key={key} href={resolved.href} className="text-accent underline underline-offset-2">{label}</a>);
    }
    cursor = match.index + match[0].length;
  }
  if (cursor < text.length) nodes.push(text.slice(cursor));
  return nodes;
}

// <em> 的 key 与内部递归 key 区分开，避免 React 重复 key 警告。
function k0(key: string) {
  return `${key}-em`;
}

// ---------------------------------------------------------------- 块解析
type ListItem = { text: string; level: number; ordered: boolean };

type Block =
  | { type: "heading"; level: number; id: string; text: string }
  | { type: "paragraph"; text: string }
  | { type: "list"; items: ListItem[] }
  | { type: "quote"; lines: string[] }
  | { type: "code"; text: string }
  | { type: "hr" }
  | { type: "table"; head: string[]; rows: string[][] };

const HEADING = /^(#{1,6})\s+(.+?)\s*#*$/;
const LIST_ITEM = /^(\s*)([-*+]|\d+[.)])\s+(.*)$/;
const HR = /^\s*([-*_])\s*(?:\1\s*){2,}$/;

// 表格分隔行：允许字符集 {空白, :, |, -} 且至少一个 `-`。
// 原实现是 /^\s*\|?[\s:|-]*-[\s:|-]*$/：两段无界字符类夹一个字面量，在不含 `-`
// 的长行上二次方回溯（审计报告实测 ~4.8k 字符 21.8s；本轮在 Chromium 复核：
// 80k 全空白行 7.5s、80k 连字符+尾随非法字符 6.4s）——而 /terms、/privacy、/docs
// 都未登录可读且整段在客户端解析，一行超长正文就能冻结每个访客的标签页。
// 改为 hasDash 前置短路 + 单遍线性扫描，并对超长行直接判否（真实分隔行只有几十字符）。
const TABLE_SEPARATOR_MAX = 1024;

function isTableSeparatorLine(line: string): boolean {
  if (line.length === 0 || line.length > TABLE_SEPARATOR_MAX) return false;
  let sawDash = false;
  for (let i = 0; i < line.length; i++) {
    const ch = line[i];
    if (ch === "-") {
      sawDash = true;
      continue;
    }
    if (ch === "|" || ch === ":") continue;
    if (/\s/.test(ch)) continue; // 与旧正则一致：JS \s（含全角空格等 Unicode 空白）
    return false;
  }
  return sawDash;
}

function isTableHead(lines: string[], i: number): boolean {
  const separator = lines[i + 1];
  return lines[i].includes("|") && separator !== undefined && separator.includes("-") && isTableSeparatorLine(separator);
}

function splitRow(line: string): string[] {
  return line.replace(/^\s*\|/, "").replace(/\|\s*$/, "").split("|").map((cell) => cell.trim());
}

function startsNewBlock(line: string, next: string | undefined): boolean {
  return (
    !line.trim() ||
    HEADING.test(line) ||
    HR.test(line) ||
    LIST_ITEM.test(line) ||
    /^\s*>/.test(line) ||
    /^\s*```/.test(line) ||
    isTableHead([line, next ?? ""], 0)
  );
}

export function parseMarkdown(markdown: string): Block[] {
  const lines = markdown.replace(/\r\n?/g, "\n").split("\n");
  const blocks: Block[] = [];
  let seq = 0;
  let i = 0;

  while (i < lines.length) {
    const line = lines[i];
    if (!line.trim()) { i++; continue; }

    // 围栏代码块
    if (/^\s*```/.test(line)) {
      const body: string[] = [];
      i++;
      while (i < lines.length && !/^\s*```/.test(lines[i])) { body.push(lines[i]); i++; }
      i++; // 跳过收尾 ```
      blocks.push({ type: "code", text: body.join("\n") });
      continue;
    }

    if (HR.test(line)) { blocks.push({ type: "hr" }); i++; continue; }

    const heading = line.match(HEADING);
    if (heading) {
      // 文档标题由页面自身渲染为 h1，正文里最低用 h2，保证大纲层级正确。
      blocks.push({ type: "heading", level: Math.min(heading[1].length + 1, 6), id: `sec-${++seq}`, text: heading[2].trim() });
      i++;
      continue;
    }

    if (isTableHead(lines, i)) {
      const head = splitRow(line);
      i += 2;
      const rows: string[][] = [];
      while (i < lines.length && lines[i].includes("|") && lines[i].trim()) { rows.push(splitRow(lines[i])); i++; }
      blocks.push({ type: "table", head, rows });
      continue;
    }

    if (/^\s*>/.test(line)) {
      const quoted: string[] = [];
      while (i < lines.length && /^\s*>/.test(lines[i])) { quoted.push(lines[i].replace(/^\s*>\s?/, "")); i++; }
      blocks.push({ type: "quote", lines: quoted });
      continue;
    }

    if (LIST_ITEM.test(line)) {
      const items: ListItem[] = [];
      while (i < lines.length && LIST_ITEM.test(lines[i])) {
        const m = lines[i].match(LIST_ITEM)!;
        items.push({ text: m[3].trim(), level: Math.floor(m[1].replace(/\t/g, "  ").length / 2), ordered: /\d/.test(m[2]) });
        i++;
        // 续行：缩进的普通段落并入上一条目
        while (i < lines.length && lines[i].trim() && !LIST_ITEM.test(lines[i]) && /^\s{2,}\S/.test(lines[i])) {
          items[items.length - 1].text += ` ${lines[i].trim()}`;
          i++;
        }
      }
      blocks.push({ type: "list", items });
      continue;
    }

    // 段落：连续非空且不是其它块起始的行
    const paragraph: string[] = [line.trim()];
    i++;
    while (i < lines.length && !startsNewBlock(lines[i], lines[i + 1])) { paragraph.push(lines[i].trim()); i++; }
    blocks.push({ type: "paragraph", text: paragraph.join(" ") });
  }

  return blocks;
}

// ---------------------------------------------------------------- 列表嵌套
type ListTree = { text: string; ordered: boolean; children: ListTree[] };

function buildListTree(items: ListItem[]): ListTree[] {
  const roots: ListTree[] = [];
  const stack: { level: number; node: ListTree }[] = [];
  for (const item of items) {
    const node: ListTree = { text: item.text, ordered: item.ordered, children: [] };
    while (stack.length && stack[stack.length - 1].level >= item.level) stack.pop();
    if (stack.length) stack[stack.length - 1].node.children.push(node);
    else roots.push(node);
    stack.push({ level: item.level, node });
  }
  return roots;
}

function renderListTree(nodes: ListTree[], key: string, rewriteDocLinks: boolean, locale?: string): ReactNode {
  const ordered = nodes[0]?.ordered ?? false;
  const Tag = ordered ? "ol" : "ul";
  return (
    <Tag key={key} className={`${ordered ? "list-decimal" : "list-disc"} space-y-1.5 pl-6 text-[14px] leading-relaxed`}>
      {nodes.map((node, idx) => (
        <li key={`${key}-${idx}`} className="marker:text-muted">
          {renderInline(node.text, `${key}-${idx}`, rewriteDocLinks, locale)}
          {node.children.length > 0 && <div className="mt-1.5">{renderListTree(node.children, `${key}-${idx}-sub`, rewriteDocLinks, locale)}</div>}
        </li>
      ))}
    </Tag>
  );
}

// ---------------------------------------------------------------- 渲染入口
const HEADING_CLS: Record<number, string> = {
  2: "mt-10 text-lg font-semibold tracking-[-0.02em] text-foreground",
  3: "mt-8 text-[16px] font-semibold text-foreground",
  4: "mt-6 text-sm font-semibold text-foreground",
  5: "mt-5 text-sm font-medium text-foreground",
  6: "mt-4 text-sm font-medium text-muted",
};

export function MarkdownLite({
  markdown,
  rewriteDocLinks = false,
  className = "space-y-4",
}: {
  markdown: string;
  /** 指南正文开启：把 ./xxx.md 这类相对链接转成文档站绝对地址 */
  rewriteDocLinks?: boolean;
  className?: string;
}) {
  const { t, locale } = useI18n();
  const blocks = parseMarkdown(markdown || "");
  if (blocks.length === 0) {
    return <p className="text-sm text-muted">{t("legal:doc.emptyBody")}</p>;
  }

  return (
    <div className={`text-[14px] leading-relaxed text-foreground/90 ${className}`}>
      {blocks.map((block, idx) => {
        const key = `b${idx}`;
        switch (block.type) {
          case "heading": {
            const Tag = `h${block.level}` as "h2" | "h3" | "h4" | "h5" | "h6";
            return (
              <Tag key={key} id={block.id} className={HEADING_CLS[block.level] ?? HEADING_CLS[6]}>
                {renderInline(block.text, key, rewriteDocLinks, locale)}
              </Tag>
            );
          }
          case "paragraph":
            return <p key={key}>{renderInline(block.text, key, rewriteDocLinks, locale)}</p>;
          case "list":
            return <div key={key}>{renderListTree(buildListTree(block.items), key, rewriteDocLinks, locale)}</div>;
          case "quote":
            return (
              <blockquote key={key} className="border-l-2 border-accent/40 bg-accent-soft/60 px-4 py-3 text-[13px] leading-relaxed text-muted">
                {block.lines.map((line, lineIdx) => (
                  <p key={`${key}-l${lineIdx}`}>{renderInline(line, `${key}-l${lineIdx}`, rewriteDocLinks, locale)}</p>
                ))}
              </blockquote>
            );
          case "code":
            return (
              <pre key={key} className="overflow-x-auto rounded-xl border border-line bg-surface p-4 text-[12px] leading-relaxed">
                <code>{block.text}</code>
              </pre>
            );
          case "hr":
            return <hr key={key} className="my-8 border-line" />;
          case "table":
            return (
              <div key={key} className="overflow-x-auto rounded-xl border border-line">
                <table className="w-full border-collapse text-[13px]">
                  <thead className="bg-surface text-left">
                    <tr>
                      {block.head.map((cell, cellIdx) => (
                        <th key={`${key}-h${cellIdx}`} className="border-b border-line px-4 py-2.5 font-semibold text-foreground">
                          {renderInline(cell, `${key}-h${cellIdx}`, rewriteDocLinks, locale)}
                        </th>
                      ))}
                    </tr>
                  </thead>
                  <tbody>
                    {block.rows.map((row, rowIdx) => (
                      <tr key={`${key}-r${rowIdx}`} className="even:bg-surface/40">
                        {row.map((cell, cellIdx) => (
                          <td key={`${key}-r${rowIdx}-c${cellIdx}`} className="border-b border-line/60 px-4 py-2.5 align-top">
                            {renderInline(cell, `${key}-r${rowIdx}-c${cellIdx}`, rewriteDocLinks, locale)}
                          </td>
                        ))}
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            );
          default:
            return null;
        }
      })}
    </div>
  );
}
