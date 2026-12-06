"use client";

/**
 * Spec 17-6：公开页（首页 / 登录 / 注册 / 定价 / 联系 / 协议页入口等）的统一语言入口。
 *
 * 形态是一个线性 globe 图标按钮 + 点击后选单（桌面下拉、移动端底部面板），
 * 顶栏里只占一个 44px 的圆：之前桌面是四语 chips 横排，宽度会把右侧的「控制台」按钮
 * 挤出可视区。四语仍然全部可达，切换行为不变——写 rpicx-locale cookie 立即生效，
 * 不跳转、不改 URL，用户停在当前页面路径。
 */
import { LocaleSwitcher } from "@/components/locale-switcher";

export function PublicLocaleNav({ className = "" }: { className?: string }) {
  return (
    <div className={`flex items-center ${className}`} data-testid="public-locale-nav">
      <LocaleSwitcher variant="icon" testId="public-locale-switcher" />
    </div>
  );
}
