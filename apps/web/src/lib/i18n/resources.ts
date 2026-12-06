// 语言资源聚合。source of truth 是 public/locales/<locale>/<namespace>.json，
// 这里在构建期静态导入，使 SSR 与客户端首帧都拿到同步文案（避免 key 闪烁）；
// 同时 public/locales 仍作为新增语言/翻译协作的目录约定。
// 新增 namespace：在 config.NAMESPACES 登记，并在此处补齐 4 语言的 import。
import zhCNCommon from "../../../public/locales/zh-CN/common.json";
import zhCNAuth from "../../../public/locales/zh-CN/auth.json";
import zhCNSettings from "../../../public/locales/zh-CN/settings.json";
import zhCNProjects from "../../../public/locales/zh-CN/projects.json";
import zhCNErrors from "../../../public/locales/zh-CN/errors.json";
import zhCNAdmin from "../../../public/locales/zh-CN/admin.json";
import zhCNSite from "../../../public/locales/zh-CN/site.json";

import zhTWCommon from "../../../public/locales/zh-TW/common.json";
import zhTWAuth from "../../../public/locales/zh-TW/auth.json";
import zhTWSettings from "../../../public/locales/zh-TW/settings.json";
import zhTWProjects from "../../../public/locales/zh-TW/projects.json";
import zhTWErrors from "../../../public/locales/zh-TW/errors.json";
import zhTWAdmin from "../../../public/locales/zh-TW/admin.json";
import zhTWSite from "../../../public/locales/zh-TW/site.json";

import enCommon from "../../../public/locales/en/common.json";
import enAuth from "../../../public/locales/en/auth.json";
import enSettings from "../../../public/locales/en/settings.json";
import enProjects from "../../../public/locales/en/projects.json";
import enErrors from "../../../public/locales/en/errors.json";
import enAdmin from "../../../public/locales/en/admin.json";
import enSite from "../../../public/locales/en/site.json";

import frCommon from "../../../public/locales/fr/common.json";
import frAuth from "../../../public/locales/fr/auth.json";
import frSettings from "../../../public/locales/fr/settings.json";
import frProjects from "../../../public/locales/fr/projects.json";
import frErrors from "../../../public/locales/fr/errors.json";
import frAdmin from "../../../public/locales/fr/admin.json";
import frSite from "../../../public/locales/fr/site.json";

export const resources = {
  "zh-CN": {
    common: zhCNCommon,
    auth: zhCNAuth,
    settings: zhCNSettings,
    projects: zhCNProjects,
    errors: zhCNErrors,
    admin: zhCNAdmin,
    site: zhCNSite,
  },
  "zh-TW": {
    common: zhTWCommon,
    auth: zhTWAuth,
    settings: zhTWSettings,
    projects: zhTWProjects,
    errors: zhTWErrors,
    admin: zhTWAdmin,
    site: zhTWSite,
  },
  en: {
    common: enCommon,
    auth: enAuth,
    settings: enSettings,
    projects: enProjects,
    errors: enErrors,
    admin: enAdmin,
    site: enSite,
  },
  fr: {
    common: frCommon,
    auth: frAuth,
    settings: frSettings,
    projects: frProjects,
    errors: frErrors,
    admin: frAdmin,
    site: frSite,
  },
} as const;
