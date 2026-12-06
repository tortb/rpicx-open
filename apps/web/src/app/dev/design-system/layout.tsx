import { notFound } from "next/navigation";

// Spec 17-15：设计系统展示页从生产下线。对外路径 /design-system 已删除（自然 404），
// 这份组件夹具只在开发环境可达（生产构建里访问它同样 404），供组件契约 e2e 与本地验收使用。
export default function DevDesignSystemLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  if (process.env.NODE_ENV === "production") notFound();
  return children;
}
