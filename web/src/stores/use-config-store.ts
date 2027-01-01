"use client";

import { useMemo } from "react";
import { create } from "zustand";

import { apiGet } from "@/services/api/request";
import type { AdminPublicSettings } from "@/services/api/admin";
import { fetchUserTextProviders, formatUserTextModelId, isUserTextModelId, normalizeUserProviderModality, parseUserTextModelId, type UserProviderModality, type UserTextProvider } from "@/services/api/user-text-providers";

export type AiConfig = {
    model: string;
    imageModel: string;
    videoModel: string;
    textModel: string;
    textReasoningEffort: string;
    textContextWindow: string;
    textMaxOutputTokens: string;
    textTemperature: string;
    audioModel: string;
    audioKind: "speech" | "music" | "sfx";
    audioVoice: string;
    audioFormat: string;
    audioSpeed: string;
    audioInstructions: string;
    videoSeconds: string;
    vquality: string;
    videoGenerateAudio: string;
    videoKeyframeIds?: string[];
    videoWatermark: string;
    systemPrompt: string;
    models: string[];
    imageModels: string[];
    videoModels: string[];
    textModels: string[];
    audioModels: string[];
    quality: string;
    size: string;
    count: string;
    canvasImageCount: string;
    /** "transparent" 生成透明背景；空为默认。 */
    background?: string;
    /** "gif" 生成循环动图；空为默认图片。 */
    imageFormat?: string;
};

const AI_PREFERENCE_KEYS = [
    "model",
    "imageModel",
    "videoModel",
    "textModel",
    "textReasoningEffort",
    "textContextWindow",
    "textMaxOutputTokens",
    "textTemperature",
    "audioModel",
    "audioKind",
    "audioVoice",
    "audioFormat",
    "audioSpeed",
    "audioInstructions",
    "videoSeconds",
    "vquality",
    "videoGenerateAudio",
    "videoWatermark",
    "quality",
    "size",
    "count",
    "canvasImageCount",
] as const;
type AiPreferenceKey = (typeof AI_PREFERENCE_KEYS)[number];
export type AiPreferences = Pick<AiConfig, AiPreferenceKey>;

export type ModelCapability = "image" | "video" | "text" | "audio";

export const defaultConfig: AiConfig = {
    model: "gpt-image-2.6",
    imageModel: "gpt-image-2.6",
    videoModel: "grok-imagine-video",
    textModel: "gpt-5.5",
    textReasoningEffort: "",
    textContextWindow: "131072",
    textMaxOutputTokens: "16384",
    textTemperature: "",
    audioModel: "gpt-4o-mini-tts",
    audioKind: "speech",
    audioVoice: "alloy",
    audioFormat: "mp3",
    audioSpeed: "1",
    audioInstructions: "",
    videoSeconds: "6",
    vquality: "720",
    videoGenerateAudio: "true",
    videoWatermark: "false",
    systemPrompt: "",
    models: [],
    imageModels: [],
    videoModels: [],
    textModels: [],
    audioModels: [],
    quality: "auto",
    size: "1:1",
    count: "1",
    canvasImageCount: "3",
};

type ConfigStore = {
    config: AiConfig;
    publicSettings: AdminPublicSettings | null;
    isPublicSettingsLoading: boolean;
    userTextProviders: UserTextProvider[];
    userTextProvidersLoaded: boolean;
    isConfigOpen: boolean;
    shouldPromptContinue: boolean;
    updateConfig: <K extends keyof AiConfig>(key: K, value: AiConfig[K]) => void;
    applyAiPreferences: (preferences: unknown) => void;
    loadPublicSettings: () => Promise<void>;
    loadUserTextProviders: (token?: string) => Promise<void>;
    setUserTextProviders: (providers: UserTextProvider[]) => void;
    clearUserTextProviders: () => void;
    isAiConfigReady: (config: AiConfig, model: string) => boolean;
    openConfigDialog: (shouldPromptContinue?: boolean) => void;
    setConfigDialogOpen: (isOpen: boolean) => void;
    clearPromptContinue: () => void;
};

function userModelsFromProviders(providers: UserTextProvider[], modality: UserProviderModality) {
    const result: string[] = [];
    for (const provider of providers) {
        if (!provider.enabled || normalizeUserProviderModality(provider.modality) !== modality) continue;
        for (const modelName of provider.models || []) {
            const trimmed = modelName.trim();
            if (trimmed) result.push(formatUserTextModelId(provider.id, trimmed));
        }
    }
    return Array.from(new Set(result));
}

function userAudioModelsFromProviders(providers: UserTextProvider[]) {
    return Array.from(new Set([...userModelsFromProviders(providers, "audio"), ...userModelsFromProviders(providers, "music"), ...userModelsFromProviders(providers, "sfx")]));
}

export function audioProviderModalityForKind(kind?: string): UserProviderModality {
    if (kind === "music") return "music";
    if (kind === "sfx") return "sfx";
    return "audio";
}

export function audioModelsForKind(audioModels: string[], providers: UserTextProvider[], kind?: string) {
    const modality = audioProviderModalityForKind(kind);
    return audioModels.filter((modelId) => {
        if (!isUserTextModelId(modelId)) return modality === "audio";
        const parsed = parseUserTextModelId(modelId);
        const provider = parsed ? providers.find((item) => item.id === parsed.providerId) : undefined;
        return Boolean(provider && provider.enabled && normalizeUserProviderModality(provider.modality) === modality);
    });
}

function resolveEffectiveConfig(config: AiConfig, modelChannel: AdminPublicSettings["modelChannel"] | null, userTextProviders: UserTextProvider[], userTextProvidersLoaded: boolean) {
    const userTextModels = userModelsFromProviders(userTextProviders, "text");
    const userAudioModels = userAudioModelsFromProviders(userTextProviders);
    if (!modelChannel) {
        if (!userTextModels.length && !userAudioModels.length) return config;
        return {
            ...config,
            models: Array.from(new Set([...config.models, ...userTextModels, ...userAudioModels])),
            textModels: Array.from(new Set([...config.textModels, ...userTextModels])),
            audioModels: Array.from(new Set([...config.audioModels, ...userAudioModels])),
        };
    }
    const managedModels = enabledManagedModels(modelChannel);
    const platformModels = managedModels.length ? managedModels.map((item) => item.id) : modelChannel.availableModels;
    const platformTextModels = modelsByManagedCapability(managedModels, "text") || filterModelsByCapability(platformModels, "text");
    const platformAudioModels = modelsByManagedCapability(managedModels, "audio") || filterModelsByCapability(platformModels, "audio");
    const models = Array.from(new Set([...platformModels, ...userTextModels, ...userAudioModels]));
    const textModels = Array.from(new Set([...platformTextModels, ...userTextModels]));
    const imageModels = modelsByManagedCapability(managedModels, "image") || filterModelsByCapability(platformModels, "image");
    const videoModels = modelsByManagedCapability(managedModels, "video") || filterModelsByCapability(platformModels, "video");
    const audioModels = Array.from(new Set([...platformAudioModels, ...userAudioModels]));
    const fallbackTextModel = validDefault(modelChannel.defaultTextModel, textModels) || preferredModel(textModels, isTextModelName);
    const fallbackModel = validDefault(modelChannel.defaultModel, textModels) || fallbackTextModel;
    const fallbackImageModel = validDefault(modelChannel.defaultImageModel, imageModels) || preferredModel(imageModels, isImageModelName);
    const fallbackVideoModel = validDefault(modelChannel.defaultVideoModel, videoModels) || preferredModel(videoModels, isVideoModelName);
    const audioKind: AiConfig["audioKind"] = config.audioKind === "music" || config.audioKind === "sfx" ? config.audioKind : "speech";
    const compatibleAudioModels = audioKind === "speech" ? audioModels : userModelsFromProviders(userTextProviders, audioKind);
    const fallbackAudioModel = (audioKind === "speech" ? preferredModel(compatibleAudioModels, isAudioModelName) : "") || compatibleAudioModels[0] || "";
    const keepPendingUserModel = (selected: string) => !userTextProvidersLoaded && isUserTextModelId(selected);
    const selectedAudioModel = compatibleAudioModels.includes(config.audioModel) || keepPendingUserModel(config.audioModel) ? config.audioModel : fallbackAudioModel;
    return {
        ...config,
        audioKind,
        models,
        imageModels,
        videoModels,
        textModels,
        audioModels,
        model: textModels.includes(config.model) || keepPendingUserModel(config.model) ? config.model : fallbackModel,
        imageModel: imageModels.includes(config.imageModel) ? config.imageModel : fallbackImageModel,
        videoModel: videoModels.includes(config.videoModel) ? config.videoModel : fallbackVideoModel,
        textModel: textModels.includes(config.textModel) || keepPendingUserModel(config.textModel) ? config.textModel : fallbackTextModel || fallbackModel,
        audioModel: selectedAudioModel,
        systemPrompt: modelChannel.systemPrompt,
    };
}

function enabledManagedModels(modelChannel: AdminPublicSettings["modelChannel"]) {
    const available = new Set(modelChannel.availableModels || []);
    return (modelChannel.models || []).filter((item) => item.enabled !== false && item.id && (available.size === 0 || available.has(item.id))).sort((a, b) => (a.sort || 0) - (b.sort || 0));
}

function modelsByManagedCapability(models: AdminPublicSettings["modelChannel"]["models"], capability: ModelCapability) {
    if (!models.length) return null;
    return models.filter((item) => item.modality === capability).map((item) => item.id);
}

function validDefault(model: string, models: string[]) {
    return models.includes(model) ? model : "";
}

function preferredModel(models: string[], predicate: (model: string) => boolean) {
    return models.find(predicate) || "";
}

function isVideoModelName(model: string) {
    const value = model.toLowerCase();
    return value.includes("seedance") || value.includes("video") || value.includes("sora") || value.includes("veo") || value.includes("kling") || value.includes("wan") || value.includes("hailuo");
}

function isImageModelName(model: string) {
    const value = model.toLowerCase();
    return (
        !isVideoModelName(model) &&
        !isAudioModelName(model) &&
        (value.includes("seedream") ||
            value.includes("gpt-image") ||
            value.includes("image") ||
            value.includes("dall-e") ||
            value.includes("dalle") ||
            value.includes("imagen") ||
            value.includes("flux") ||
            value.includes("sdxl") ||
            value.includes("stable-diffusion") ||
            value.includes("midjourney"))
    );
}

function isAudioModelName(model: string) {
    const value = model.toLowerCase();
    return value.includes("audio") || value.includes("tts") || value.includes("speech") || value.includes("voice") || value.includes("music") || value.includes("sound");
}

function isTextModelName(model: string) {
    if (isUserTextModelId(model)) return true;
    return !isImageModelName(model) && !isVideoModelName(model) && !isAudioModelName(model);
}

export function modelMatchesCapability(model: string, capability?: ModelCapability) {
    if (!capability) return true;
    if (capability === "image") return isImageModelName(model);
    if (capability === "video") return isVideoModelName(model);
    if (capability === "audio") return isAudioModelName(model);
    return isTextModelName(model);
}

export function filterModelsByCapability(models: string[], capability?: ModelCapability) {
    return capability ? models.filter((model) => modelMatchesCapability(model, capability)) : models;
}

export function selectableModelsByCapability(config: AiConfig, capability?: ModelCapability) {
    if (!capability) return config.models;
    return config[modelListKey(capability)];
}

function modelListKey(capability: ModelCapability) {
    return `${capability}Models` as "imageModels" | "videoModels" | "textModels" | "audioModels";
}

function isAiConfigReady(_config: AiConfig, model: string) {
    return Boolean(model.trim());
}

export const useConfigStore = create<ConfigStore>()((set, get) => ({
    config: defaultConfig,
    publicSettings: null,
    isPublicSettingsLoading: false,
    userTextProviders: [],
    userTextProvidersLoaded: false,
    isConfigOpen: false,
    shouldPromptContinue: false,
    updateConfig: (key, value) =>
        set((state) => ({
            config: {
                ...state.config,
                [key]: value,
            },
        })),
    applyAiPreferences: (preferences) => set((state) => ({ config: { ...state.config, ...normalizeAiPreferences(preferences) } })),
    loadPublicSettings: async () => {
        if (get().isPublicSettingsLoading) return;
        set({ isPublicSettingsLoading: true });
        try {
            set({ publicSettings: await apiGet<AdminPublicSettings>("/api/settings") });
        } finally {
            set({ isPublicSettingsLoading: false });
        }
    },
    loadUserTextProviders: async (token) => {
        try {
            const providers = await fetchUserTextProviders(token);
            set({ userTextProviders: Array.isArray(providers) ? providers : [], userTextProvidersLoaded: true });
        } catch {
            set({ userTextProvidersLoaded: true });
        }
    },
    setUserTextProviders: (userTextProviders) => set({ userTextProviders, userTextProvidersLoaded: true }),
    clearUserTextProviders: () => set({ userTextProviders: [], userTextProvidersLoaded: false }),
    isAiConfigReady: (config, model) => isAiConfigReady(config, model),
    openConfigDialog: (shouldPromptContinue = false) => set({ isConfigOpen: true, shouldPromptContinue }),
    setConfigDialogOpen: (isConfigOpen) => set({ isConfigOpen }),
    clearPromptContinue: () => set({ shouldPromptContinue: false }),
}));

export function useEffectiveConfig() {
    const config = useConfigStore((state) => state.config);
    const modelChannel = useConfigStore((state) => state.publicSettings?.modelChannel || null);
    const userTextProviders = useConfigStore((state) => state.userTextProviders);
    const userTextProvidersLoaded = useConfigStore((state) => state.userTextProvidersLoaded);
    return useMemo(() => resolveEffectiveConfig(config, modelChannel, userTextProviders, userTextProvidersLoaded), [config, modelChannel, userTextProviders, userTextProvidersLoaded]);
}

export function aiPreferencesFromConfig(config: AiConfig): AiPreferences {
    return Object.fromEntries(AI_PREFERENCE_KEYS.map((key) => [key, config[key]])) as AiPreferences;
}

function normalizeAiPreferences(value: unknown): Partial<AiPreferences> {
    if (!value || typeof value !== "object") return {};
    const source = value as Record<string, unknown>;
    const preferences: Partial<Record<AiPreferenceKey, string>> = {};
    AI_PREFERENCE_KEYS.forEach((key) => {
        const item = source[key];
        if (typeof item === "string") preferences[key] = item;
    });
    if (preferences.audioKind !== "music" && preferences.audioKind !== "sfx") preferences.audioKind = "speech";
    return preferences as Partial<AiPreferences>;
}

/** 改过名的模型：旧画布节点上保存的仍是旧名字。 */
const RENAMED_MODELS: Record<string, string> = { "gpt-image-2": "gpt-image-2.6" };

/** 画布节点保存的模型已不在模型目录里、而它改名后的模型在目录里时，返回新名字；其余原样返回。 */
export function resolveSavedModel(model?: string) {
    const renamed = model ? RENAMED_MODELS[model] : undefined;
    if (!renamed) return model;
    const models = useConfigStore.getState().publicSettings?.modelChannel.models || [];
    return !models.some((item) => item.id === model) && models.some((item) => item.id === renamed) ? renamed : model;
}

/** Images per request allowed for a model (the built-in pool renders one). */
export function modelImageCountLimit(models: AdminPublicSettings["modelChannel"]["models"] | undefined, model?: string, fallback = 15) {
    const limit = models?.find((item) => item.id === model)?.maxImageCount;
    return limit && limit > 0 ? Math.min(limit, fallback) : fallback;
}
