import type { MetadataRoute } from "next";

import { brandingIcons, fetchSiteBranding } from "@/lib/site-branding";

// Spec 17-10：Android / iOS「添加到主屏幕」用的清单，图标同样跟随后台 Logo。
export default async function manifest(): Promise<MetadataRoute.Manifest> {
  const branding = await fetchSiteBranding();
  const name = branding.name || "rpicx-open";
  return {
    name,
    short_name: name,
    start_url: "/",
    scope: "/",
    display: "standalone",
    icons: brandingIcons(branding),
  };
}
