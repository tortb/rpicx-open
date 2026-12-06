"use client";

/**
 * 兼容层：用户端历史代码从 `@/components/user-toast` 引入 ToastProvider / useToast。
 * Spec 10 起统一到 `@/components/ui/toast` 的单一实现，这里仅做转发。
 */
export { ToastProvider, useToast } from "@/components/ui/toast";
