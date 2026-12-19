import { fetchServerPrompts } from "@/lib/seo-data";
import { PromptsClient } from "./prompts-client";

export const dynamic = "force-dynamic";

export default async function PromptsPage() {
    const initialData = await fetchServerPrompts(1, 20);
    return <PromptsClient initialData={initialData} />;
}
