import { apiGet } from "@/services/api/request";

export type EffectivePricingSource = "user_spec" | "group" | "default";
export type EffectivePricingChannel = "web" | "api_key";

export type EffectivePricingItem = {
    model: string;
    modality: string;
    operation: string;
    unit: string;
    resolutionTier: string;
    baseRatio?: number;
    effectiveRatio: number;
    source: EffectivePricingSource;
};

export type EffectivePricingResponse = {
    channel?: EffectivePricingChannel;
    group: string;
    groupRatio: number;
    channelRatio?: number;
    videoChannelRatio?: number;
    items: EffectivePricingItem[];
};

export function fetchEffectivePricing(channel?: EffectivePricingChannel) {
    return apiGet<EffectivePricingResponse>("/api/v1/pricing", channel ? { channel } : undefined);
}
