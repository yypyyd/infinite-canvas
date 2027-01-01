import { apiDelete, apiGet, apiPost } from "@/services/api/request";

export const USER_TEXT_MODEL_PREFIX = "byok:";

export type UserProviderModality = "text" | "audio" | "music" | "sfx";

export type UserTextProvider = {
    id: string;
    userId: string;
    modality?: UserProviderModality;
    name: string;
    baseUrl: string;
    apiKeyHint: string;
    models: string[];
    enabled: boolean;
    createdAt: string;
    updatedAt: string;
};

export type SaveUserTextProviderPayload = {
    id?: string;
    modality?: UserProviderModality;
    name: string;
    baseUrl: string;
    apiKey?: string;
    models: string[];
    enabled: boolean;
};

export type TestUserTextProviderPayload = {
    id?: string;
    modality?: UserProviderModality;
    baseUrl?: string;
    apiKey?: string;
    model?: string;
};

export function normalizeUserProviderModality(modality?: string | null): UserProviderModality {
    const value = modality?.trim().toLowerCase();
    if (value === "audio" || value === "music" || value === "sfx") return value;
    return "text";
}

export function isAudioProviderModality(modality?: string | null): boolean {
    return normalizeUserProviderModality(modality) !== "text";
}

export function userProviderModalityLabel(modality?: string | null): string {
    switch (normalizeUserProviderModality(modality)) {
        case "audio":
            return "配音 TTS";
        case "music":
            return "音乐生成";
        case "sfx":
            return "音效生成";
        default:
            return "文本对话";
    }
}

export type TestUserTextProviderResult = {
    ok: boolean;
    latencyMs: number;
    models: string[];
    message: string;
};

export function isUserTextModelId(modelId?: string | null): boolean {
    return Boolean(modelId && modelId.trim().startsWith(USER_TEXT_MODEL_PREFIX));
}

export function formatUserTextModelId(providerId: string, upstreamModel: string): string {
    return `${USER_TEXT_MODEL_PREFIX}${providerId.trim()}:${upstreamModel.trim()}`;
}

export function parseUserTextModelId(modelId?: string | null): { providerId: string; upstreamModel: string } | null {
    if (!modelId) return null;
    const trimmed = modelId.trim();
    if (!trimmed.startsWith(USER_TEXT_MODEL_PREFIX)) return null;
    const rest = trimmed.slice(USER_TEXT_MODEL_PREFIX.length);
    const separatorIndex = rest.indexOf(":");
    if (separatorIndex <= 0) return null;
    const providerId = rest.slice(0, separatorIndex).trim();
    const upstreamModel = rest.slice(separatorIndex + 1).trim();
    if (!providerId || !upstreamModel) return null;
    return { providerId, upstreamModel };
}

export function formatUserTextModelLabel(modelId: string, providers?: UserTextProvider[]): string {
    const parsed = parseUserTextModelId(modelId);
    if (!parsed) return modelId;
    const provider = providers?.find((item) => item.id === parsed.providerId);
    return provider?.name ? `${parsed.upstreamModel} · ${provider.name}` : parsed.upstreamModel;
}

export function fetchUserTextProviders(token?: string) {
    return apiGet<UserTextProvider[]>("/api/user/text-providers", undefined, token);
}

export function saveUserTextProvider(token: string, payload: SaveUserTextProviderPayload) {
    return apiPost<UserTextProvider>("/api/user/text-providers", payload, token);
}

export function deleteUserTextProvider(token: string, id: string) {
    return apiDelete<boolean>(`/api/user/text-providers/${encodeURIComponent(id)}`, token);
}

export function testUserTextProvider(token: string, payload: TestUserTextProviderPayload) {
    return apiPost<TestUserTextProviderResult>("/api/user/text-providers/test", payload, token, { timeout: 30000 });
}
