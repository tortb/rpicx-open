"use client";

import { AppNav } from "@/components/app-nav";
import { ToastProvider } from "@/components/user-toast";
import { AnnouncementBar } from "@/components/announcement-bar";
import { FooterBar } from "@/components/footer-bar";
import { useAuth } from "@/lib/auth-context";

export default function AppLayout({ children }: { children: React.ReactNode }) {
  // 在布局层恢复会话，确保所有子页面能感知认证状态
  useAuth();

  return (
    <>
      <AnnouncementBar />
      <div className="min-h-screen bg-background text-foreground md:flex">
        <AppNav />
        <div className="min-w-0 flex-1">
          <ToastProvider>
            {/* 条款重大变更重确认：登录进控制台即拦截，确认前不可关闭（在 ToastProvider 内以复用 toast） */}
            
            {children}
          </ToastProvider>
        </div>
      </div>
      <FooterBar />
    </>
  );
}
