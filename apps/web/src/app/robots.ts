import type { MetadataRoute } from "next";

const BASE = (process.env.NEXT_PUBLIC_SITE_URL ?? "http://localhost:3000").replace(/\/+$/, "");

export default function robots(): MetadataRoute.Robots {
  return {
    rules: {
      userAgent: "*",
      allow: "/",
      disallow: ["/admin", "/api", "/auth", "/settings", "/projects", "/library", "/trash", "/shared", "/albums", "/links", "/s/"],
    },
    sitemap: `${BASE}/sitemap.xml`,
  };
}