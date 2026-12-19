import type { MetadataRoute } from "next";

import { SITE_URL } from "@/constant/env";

export const dynamic = "force-dynamic";

const PUBLIC_ROUTES: { path: string; changeFrequency: NonNullable<MetadataRoute.Sitemap[number]["changeFrequency"]>; priority: number }[] = [
    { path: "", changeFrequency: "daily", priority: 1 },
    { path: "/prompts", changeFrequency: "daily", priority: 0.9 },
    { path: "/api-docs", changeFrequency: "daily", priority: 0.9 },
    { path: "/api-docs/integration", changeFrequency: "weekly", priority: 0.8 },
    { path: "/api-docs/integration/image", changeFrequency: "weekly", priority: 0.8 },
    { path: "/api-docs/integration/video", changeFrequency: "weekly", priority: 0.8 },
    { path: "/api-docs/integration/audio", changeFrequency: "weekly", priority: 0.8 },
];

export default function sitemap(): MetadataRoute.Sitemap {
    const lastModified = new Date();
    return PUBLIC_ROUTES.map(({ path, changeFrequency, priority }) => ({
        url: `${SITE_URL}${path}`,
        lastModified,
        changeFrequency,
        priority,
    }));
}
