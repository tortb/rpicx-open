// Spec 12 §5.2 静态守卫：长期凭据不得进浏览器存储。
// 只扫 src/**（e2e 用例外除外：spec12 要刻意写入旧键来验证平滑迁移）。
// 豁免方式是在违规行尾加 `// auth-storage:legacy`，且只允许出现在 src/lib/auth.ts，
// 数量封顶——平滑迁移下线后这些行必须一起删掉，否则门禁挡住新增。
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, posix } from "node:path";

const SRC_DIR = "src";
const EXTENSIONS = [".ts", ".tsx", ".js", ".jsx", ".mjs"];
const LEGACY_MARKER = "auth-storage:legacy";
const LEGACY_ALLOWED_FILE = "src/lib/auth.ts";
const LEGACY_MAX_MARKERS = 6;

const storageApi = /(?:window\.)?(?:local|session)Storage|document\.cookie\s*=/i;
const tokenish = /token|refresh|_rt\b|authorization/i;
const queryToken = /access_token=|refresh_token=/i;

/** @type {string[]} */
const violations = [];

function collectFiles(dir) {
  /** @type {string[]} */
  const out = [];
  for (const entry of readdirSync(dir)) {
    const path = join(dir, entry);
    if (statSync(path).isDirectory()) out.push(...collectFiles(path));
    else if (EXTENSIONS.some((ext) => path.endsWith(ext))) out.push(path);
  }
  return out;
}

let markerCount = 0;
for (const file of collectFiles(SRC_DIR).sort()) {
  const rel = file.split(/[\\/]/).join(posix.sep);
  const lines = readFileSync(file, "utf8").split(/\r?\n/);
  lines.forEach((line, index) => {
    const marked = line.includes(LEGACY_MARKER);
    if (marked) {
      markerCount += 1;
      if (rel !== LEGACY_ALLOWED_FILE) {
        violations.push(`${rel}:${index + 1} 豁免标记只允许出现在 ${LEGACY_ALLOWED_FILE}`);
      }
      return;
    }
    if (queryToken.test(line)) {
      violations.push(`${rel}:${index + 1} 令牌出现在 URL 查询串里：${line.trim()}`);
      return;
    }
    if (storageApi.test(line) && tokenish.test(line)) {
      violations.push(`${rel}:${index + 1} 令牌写进浏览器存储或可读写 Cookie：${line.trim()}`);
    }
  });
}

if (markerCount > LEGACY_MAX_MARKERS) {
  violations.push(`${LEGACY_MARKER} 豁免行数 ${markerCount} 超过上限 ${LEGACY_MAX_MARKERS}：长期凭据的落盘面不能继续扩大`);
}

if (violations.length > 0) {
  console.error("check-auth-storage: 发现长期凭据落盘（Spec 12 §5.2）：");
  for (const violation of violations) console.error(`  - ${violation}`);
  process.exit(1);
}
console.log(`check-auth-storage: src/** 无令牌落盘（豁免 ${markerCount} 处）`);
