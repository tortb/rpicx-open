import { redirect } from "next/navigation";

import { ROUTES } from "@/lib/routes";

export default function AdminIndexPage() {
  redirect(ROUTES.admin.dashboard);
}
