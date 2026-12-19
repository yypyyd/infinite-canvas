import { fetchServerPublicModelChannel } from "@/lib/seo-data";
import { ApiDocsClient } from "./api-docs-client";

export const dynamic = "force-dynamic";

export default async function ModelSquarePage() {
    const initialModelChannel = await fetchServerPublicModelChannel();
    return <ApiDocsClient initialModelChannel={initialModelChannel} />;
}
