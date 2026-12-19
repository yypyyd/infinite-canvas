import { buildLlmsTxt } from "@/lib/seo-data";

export const dynamic = "force-dynamic";

export async function GET() {
    const body = await buildLlmsTxt();
    return new Response(body, {
        headers: {
            "content-type": "text/plain; charset=utf-8",
            "cache-control": "public, max-age=300",
        },
    });
}
