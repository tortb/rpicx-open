import { defineConfig, globalIgnores } from "eslint/config";
import nextVitals from "eslint-config-next/core-web-vitals";
import nextTs from "eslint-config-next/typescript";

// Spec 09：禁止组件里硬编码中文字符串，兜底捕获漏掉的 t() 迁移。
// 仅扫 JSX 文本与 JSX 属性字面量（注释、以及 locale 资源文件不在此列）。
// 迁移期以 warn 提示存量；已迁移模块通过 `npm run lint:i18n`（--max-warnings 0）在 CI 里硬门禁。
const HARDCODED_TEXT_SELECTORS = [
  {
    selector: "JSXText[value=/[\\u4e00-\\u9fff]/]",
    message: "硬编码中文文案：请改用 t() 翻译函数（Spec 09）",
  },
  {
    selector: "JSXAttribute > Literal[value=/[\\u4e00-\\u9fff]/]",
    message: "硬编码中文属性文案（如 aria-label/placeholder）：请改用 t()（Spec 09）",
  },
];

const eslintConfig = defineConfig([
  ...nextVitals,
  ...nextTs,
  // Override default ignores of eslint-config-next.
  globalIgnores([
    // Default ignores of eslint-config-next:
    ".next/**",
    "out/**",
    "build/**",
    "next-env.d.ts",
  ]),
  {
    files: ["src/**/*.{ts,tsx}"],
    // i18n 自身目录包含语言标签等允许的中文，不做检查。
    ignores: ["src/lib/i18n/**"],
    rules: {
      "no-restricted-syntax": ["warn", ...HARDCODED_TEXT_SELECTORS],
    },
  },
]);

export default eslintConfig;
