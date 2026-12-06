"use client";

/**
 * 兼容层：管理后台历史代码从 `@/components/admin/Toast` 引入 ToastProvider / useToast。
 * Spec 10 起统一到 `@/components/ui/toast` 的单一实现，这里仅做转发，保证旧引入路径继续可用。
 */
export { ToastProvider, useToast } from "@/components/ui/toast";
export type { ToastApi, ToastType } from "@/components/ui/toast";
