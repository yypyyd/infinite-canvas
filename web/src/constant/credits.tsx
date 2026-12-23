import type { ComponentProps } from "react";
import { Zap } from "lucide-react";

export function CreditSymbol({ className, ...props }: ComponentProps<"span">) {
    return (
        <span {...props} className={`inline-flex items-center justify-center ${className || ""}`}>
            <Zap className="size-[1em] fill-current" strokeWidth={2.4} />
        </span>
    );
}

export type PricingRule = {
    model: string;
    modality: string;
    operation: string;
    unit: string;
    resolutionTier?: string;
    billingMode?: "fixed" | "ratio";
    credits: number | null;
    minCredits?: number;
    modelRatio?: number;
    completionRatio?: number;
    enabled?: boolean;
};

export type UserSpecPricing = {
    model: string;
    modality: string;
    operation: string;
    unit: string;
    resolutionTier?: string;
    ratio: number;
};

export type UserSpecPricingIndex = Record<string, number>;

type CreditQuoteOptions = {
    pricingRules?: PricingRule[];
    specPricing?: UserSpecPricing[] | UserSpecPricingIndex;
    currentGroupRatio?: number | null;
    channelRatio?: number | null;
    videoChannelRatio?: number | null;
    groupRatios?: Record<string, number>;
    userGroup?: string;
    model: string;
    modality: string;
    operation?: string;
    unit?: string;
    count?: string | number;
    size?: string;
    resolution?: string;
    resolutionTier?: string;
};

export function requestCreditQuote(options: CreditQuoteOptions) {
    const request = normalizePricingRequest(options);
    const rules = options.pricingRules || [];
    const rule = selectPricingRule(rules, request) || (request.modality === "video" && request.unit === "second" && selectPricingRule(rules, { ...request, unit: "request" }));
    if (!rule) return { credits: 0, matched: false };
    const quantity = rule.unit === "request" ? 1 : request.quantity;
    const baseRatio = userSpecRatio(options.specPricing, { ...request, unit: rule.unit }) ?? positiveRatio(options.currentGroupRatio) ?? groupRatio(options.groupRatios, options.userGroup);
    const channelRatio = nonNegativeRatio(request.modality === "video" ? (options.videoChannelRatio ?? options.channelRatio) : options.channelRatio) ?? 1;
    const ratio = Math.round(baseRatio * channelRatio * 10000) / 10000;
    if (ratio <= 0) return { credits: 0, matched: true };
    const credits = calculateRuleCredits(rule, quantity, ratio);
    return { credits: Math.max(credits, Math.max(0, Number(rule.minCredits) || 0)), matched: true };
}

export function hasUserSpecPricing(items: UserSpecPricing[] | UserSpecPricingIndex | undefined, rule: Pick<PricingRule, "model" | "modality" | "operation" | "unit" | "resolutionTier">) {
    return userSpecPricingRatio(items, rule) !== null;
}

export function userSpecPricingRatio(items: UserSpecPricing[] | UserSpecPricingIndex | undefined, rule: Pick<PricingRule, "model" | "modality" | "operation" | "unit" | "resolutionTier">) {
    return userSpecRatio(items, normalizeRule(rule as PricingRule));
}

export function pricingSpecKey(rule: Pick<PricingRule, "model" | "modality" | "operation" | "unit" | "resolutionTier">) {
    const normalized = normalizeRule(rule as PricingRule);
    return [normalized.model, normalized.modality, normalized.operation, normalized.unit, normalized.resolutionTier].join("\u0000");
}

type NormalizedCreditRequest = {
    model: string;
    modality: string;
    operation: string;
    unit: string;
    resolutionTier: string;
    quantity: number;
};

function normalizePricingRequest(options: { model: string; modality: string; operation?: string; unit?: string; count?: string | number; size?: string; resolution?: string; resolutionTier?: string }): NormalizedCreditRequest {
    const modality = normalizeToken(options.modality);
    const unit = normalizeToken(options.unit || (modality === "image" ? "image" : modality === "video" ? "second" : "request"));
    const size = options.size || "";
    return {
        model: options.model.trim(),
        modality,
        operation: normalizeToken(options.operation || (modality === "text" ? "completion" : modality === "audio" ? "speech" : "generation")),
        unit,
        resolutionTier: normalizeResolutionTier(options.resolutionTier || resolutionTierForRequest(modality, size, options.resolution || "")),
        quantity: Math.max(1, Math.floor(Math.abs(Number(options.count)) || 1)),
    };
}

function selectPricingRule(rules: PricingRule[], request: NormalizedCreditRequest) {
    const media = request.modality === "image" || request.modality === "video";
    return rules.find((raw) => {
        if (raw.enabled === false || (raw.billingMode !== "ratio" && raw.credits == null) || raw.model.trim() !== request.model) return false;
        const rule = normalizeRule(raw);
        if (rule.modality !== request.modality || rule.operation !== request.operation || rule.unit !== request.unit) return false;
        return media ? Boolean(rule.resolutionTier) && rule.resolutionTier === request.resolutionTier : !rule.resolutionTier;
    });
}

function normalizeRule(rule: PricingRule): NormalizedCreditRequest {
    return {
        model: rule.model.trim(),
        modality: normalizeToken(rule.modality),
        operation: normalizeToken(rule.operation),
        unit: normalizeToken(rule.unit),
        resolutionTier: normalizeResolutionTier(rule.resolutionTier || ""),
        quantity: 1,
    };
}

function calculateRuleCredits(rule: PricingRule, quantity: number, ratio: number) {
    const normalizedRatio = ratio > 0 ? ratio : 1;
    if (rule.billingMode === "ratio") {
        const modelRatio = Number(rule.modelRatio) > 0 ? Number(rule.modelRatio) : 1;
        return Math.ceil(quantity * modelRatio * normalizedRatio);
    }
    return Math.ceil((Number(rule.credits) || 0) * quantity * normalizedRatio);
}

function userSpecRatio(items: UserSpecPricing[] | UserSpecPricingIndex | undefined, request: NormalizedCreditRequest) {
    if (items && !Array.isArray(items)) {
        const ratio = Number(items[[request.model, request.modality, request.operation, request.unit, request.resolutionTier].join("\u0000")]);
        return Number.isFinite(ratio) && ratio > 0 && ratio <= 1 ? ratio : null;
    }
    for (const item of items || []) {
        const ratio = Number(item.ratio);
        if (!Number.isFinite(ratio) || ratio <= 0 || ratio > 1) continue;
        const rule = normalizeRule({ ...item, credits: 0 });
        if (rule.model === request.model && rule.modality === request.modality && rule.operation === request.operation && rule.unit === request.unit && rule.resolutionTier === request.resolutionTier) return ratio;
    }
    return null;
}

function groupRatio(items?: Record<string, number>, userGroup?: string) {
    const group = normalizeToken(userGroup || "default");
    const value = Number(items?.[group]);
    if (value > 0) return value;
    const defaultValue = Number(items?.default);
    return defaultValue > 0 ? defaultValue : 1;
}

function positiveRatio(value?: number | null) {
    const ratio = Number(value);
    return Number.isFinite(ratio) && ratio > 0 ? ratio : null;
}

function nonNegativeRatio(value?: number | null) {
    if (value === null || value === undefined) return null;
    const ratio = Number(value);
    return Number.isFinite(ratio) && ratio >= 0 ? ratio : null;
}

function resolutionTierForRequest(modality: string, size: string, resolution: string) {
    if (modality === "image") return imageResolutionTier(size);
    if (modality === "video") return videoResolutionTier(resolution || size);
    return "";
}

function imageResolutionTier(size: string) {
    const dimensions = imageRequestDimensions(size);
    if (dimensions) {
        const pixels = dimensions.width * dimensions.height;
        if (pixels <= 2048 * 1024) return "1k";
        if (pixels <= 2048 * 2048) return "2k";
        return "4k";
    }
    return "1k";
}

function imageRequestDimensions(size: string) {
    const normalized = size.trim().toLowerCase();
    const dimensionMatch = normalized.match(/^(\d+)x(\d+)$/);
    if (dimensionMatch) {
        return { width: Number(dimensionMatch[1]), height: Number(dimensionMatch[2]) };
    }
    const ratioMatch = normalized.match(/^(\d+):(\d+)$/);
    if (!ratioMatch) return null;
    const ratioWidth = Number(ratioMatch[1]);
    const ratioHeight = Number(ratioMatch[2]);
    if (!ratioWidth || !ratioHeight) return null;
    const isLandscape = ratioWidth >= ratioHeight;
    const longRatio = isLandscape ? ratioWidth / ratioHeight : ratioHeight / ratioWidth;
    const shortSide = 1024;
    const longSide = Math.round(shortSide * longRatio);
    return isLandscape ? { width: longSide, height: shortSide } : { width: shortSide, height: longSide };
}

function videoResolutionTier(value: string) {
    const normalized = normalizeToken(value);
    if (!normalized || normalized === "auto" || normalized === "medium" || normalized === "high") return "720p";
    if (normalized === "low") return "480p";
    if (normalized.includes("4k") || normalized.includes("2160")) return "4k";
    if (normalized.includes("1080")) return "1080p";
    if (normalized.includes("720")) return "720p";
    if (normalized.includes("480")) return "480p";
    return normalizeResolutionTier(normalized);
}

function normalizeResolutionTier(value: string) {
    const normalized = normalizeToken(value);
    if (normalized === "low") return "1k";
    if (normalized === "medium") return "2k";
    if (normalized === "high") return "4k";
    if (normalized === "480") return "480p";
    if (normalized === "720") return "720p";
    if (normalized === "1080") return "1080p";
    if (normalized === "2160") return "4k";
    if (normalized.includes("4k")) return "4k";
    return normalized;
}

function normalizeToken(value: string) {
    return value.trim().toLowerCase();
}
