"use client";

import type { CSSProperties } from "react";
import { AlertTriangle, Image as ImageIcon, LoaderCircle, MessageSquare, Music2, Play, Settings2, Square, Video } from "lucide-react";
import { Button, Segmented, theme as antdTheme } from "antd";

import { ModelPicker } from "@/components/model-picker";
import { isUserTextModelId, parseUserTextModelId } from "@/services/api/user-text-providers";
import { canvasImageModelPatch } from "../utils/canvas-image-config";
import { defaultConfig, resolveSavedModel, useConfigStore, useEffectiveConfig, type AiConfig } from "@/stores/use-config-store";
import { CreditSymbol, requestCreditQuote } from "@/constant/credits";
import { useUserStore } from "@/stores/use-user-store";
import { usePricingStore } from "@/stores/use-pricing-store";
import { canvasThemes } from "@/lib/canvas-theme";
import { normalizeImageCount } from "@/lib/image-utils";
import { supportsImageReferences } from "@/lib/image-model-capabilities";
import { videoReferenceCapabilities } from "@/lib/video-reference";
import { useThemeStore } from "@/stores/use-theme-store";
import { CanvasImageSettingsPopover } from "./canvas-image-settings-popover";
import { CanvasAudioSettingsPopover, type CanvasAudioSettingKey } from "./canvas-audio-settings-popover";
import { CanvasVideoSettingsPopover } from "./canvas-video-settings-popover";
import type { CanvasGenerationMode, CanvasNodeData, CanvasNodeMetadata } from "../types";
import { canvasVideoModelPatch, resolveCanvasVideoConfig } from "../utils/canvas-video-config";

type CanvasConfigNodePanelProps = {
    node: CanvasNodeData;
    isRunning: boolean;
    inputSummary: { textCount: number; imageCount: number; videoCount: number; audioCount: number };
    onConfigChange: (nodeId: string, patch: Partial<CanvasNodeMetadata>) => void;
    onGenerate: (nodeId: string) => void;
    onStop: (nodeId: string) => void;
    onComposerToggle: () => void;
};

export function CanvasConfigNodePanel({ node, isRunning, inputSummary, onConfigChange, onGenerate, onStop, onComposerToggle }: CanvasConfigNodePanelProps) {
    const globalConfig = useEffectiveConfig();
    const pricingRules = useConfigStore((state) => state.publicSettings?.modelChannel.pricingRules);
    const groupRatios = useConfigStore((state) => state.publicSettings?.modelChannel.groupRatios);
    const managedModels = useConfigStore((state) => state.publicSettings?.modelChannel.models);
    const userTextProvidersLoaded = useConfigStore((state) => state.userTextProvidersLoaded);
    const apiSetting = useConfigStore((state) => state.publicSettings?.api);
    const userGroup = useUserStore((state) => state.user?.group || "default");
    const specPricing = usePricingStore((state) => state.specPricing);
    const currentGroupRatio = usePricingStore((state) => state.groupRatio);
    const channelRatio = usePricingStore((state) => state.channelRatio) ?? apiSetting?.webBillingRatio;
    const videoChannelRatio = usePricingStore((state) => state.videoChannelRatio) ?? apiSetting?.webVideoBillingRatio ?? apiSetting?.webBillingRatio;
    const openConfigDialog = useConfigStore((state) => state.openConfigDialog);
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const { token } = antdTheme.useToken();
    const mode = node.metadata?.generationMode || "image";
    const baseConfig = buildNodeConfig(globalConfig, node, mode);
    const config = mode === "video" ? resolveCanvasVideoConfig(baseConfig, managedModels, pricingRules) : baseConfig;
    const imageSupportsReferences = supportsImageReferences(config.model, managedModels);
    const videoCapabilities = videoReferenceCapabilities(config.model, managedModels);
    const supportsImageInput = mode === "text" || (mode === "image" && imageSupportsReferences) || (mode === "video" && videoCapabilities.image);
    const supportsVideoInput = mode === "video" && videoCapabilities.video;
    const supportsAudioInput = mode === "video" && videoCapabilities.audio;
    const count = normalizeImageCount(config.count);
    const creditQuote = requestCreditQuote({
        pricingRules,
        specPricing,
        currentGroupRatio,
        channelRatio,
        videoChannelRatio,
        groupRatios,
        userGroup,
        model: config.model,
        modality: mode,
        operation: mode === "text" ? "completion" : mode === "audio" ? "speech" : mode === "image" && imageSupportsReferences && inputSummary.imageCount ? "edit" : "generation",
        unit: mode === "image" ? "image" : mode === "video" ? "second" : "request",
        count: mode === "image" ? count : mode === "video" ? config.videoSeconds : 1,
        size: config.size,
        resolution: config.vquality,
    });
    const chipStyle = { background: theme.node.fill, borderColor: theme.node.stroke, color: theme.node.text };
    const hasAnyInput = Boolean(inputSummary.textCount || (supportsImageInput && inputSummary.imageCount) || (supportsVideoInput && inputSummary.videoCount) || (supportsAudioInput && inputSummary.audioCount));
    const hasComposerContent = Boolean((node.metadata?.composerContent ?? node.metadata?.prompt ?? "").trim());
    const canGenerate = hasComposerContent || (mode === "audio" ? inputSummary.textCount > 0 : hasAnyInput);
    const savedModelId = resolveSavedModel(node.metadata?.model);
    const isSavedBYOK = isUserTextModelId(savedModelId);
    const isCurrentBYOK = (mode === "text" || mode === "audio") && isUserTextModelId(config.model);
    const isModelUnavailable = Boolean(
        savedModelId &&
        (isSavedBYOK
            ? userTextProvidersLoaded && !(mode === "audio" ? globalConfig.audioModels : globalConfig.textModels).includes(savedModelId)
            : managedModels?.length && !managedModels.some((item) => item.enabled !== false && item.id === savedModelId)),
    );

    return (
        <div className="flex h-full w-full cursor-move flex-col px-3 pb-3 pt-7 text-sm" style={{ color: theme.node.text }} onWheel={(event) => event.stopPropagation()}>
            <div className="mb-2 flex items-center justify-between gap-3">
                <div className="shrink-0 text-sm font-semibold">生成配置</div>
                <div className="cursor-default" onMouseDown={(event) => event.stopPropagation()}>
                    <Segmented
                        size="small"
                        className="canvas-config-mode !rounded-md !p-0.5"
                        value={mode}
                        onChange={(value) => onConfigChange(node.id, { generationMode: value as CanvasGenerationMode })}
                        options={[
                            {
                                value: "image",
                                label: (
                                    <span className="inline-flex items-center gap-1">
                                        <ImageIcon className="size-3.5" />
                                        生图
                                    </span>
                                ),
                            },
                            {
                                value: "text",
                                label: (
                                    <span className="inline-flex items-center gap-1">
                                        <MessageSquare className="size-3.5" />
                                        文本
                                    </span>
                                ),
                            },
                            {
                                value: "video",
                                label: (
                                    <span className="inline-flex items-center gap-1">
                                        <Video className="size-3.5" />
                                        视频
                                    </span>
                                ),
                            },
                            {
                                value: "audio",
                                label: (
                                    <span className="inline-flex items-center gap-1">
                                        <Music2 className="size-3.5" />
                                        音频
                                    </span>
                                ),
                            },
                        ]}
                    />
                </div>
            </div>

            <div className="mb-2 flex flex-wrap gap-1.5">
                <InputChip label="提示词" value={`${inputSummary.textCount} 个`} style={chipStyle} />
                {supportsImageInput ? <InputChip label="图片" value={`${inputSummary.imageCount} 张`} style={chipStyle} /> : null}
                {supportsVideoInput ? <InputChip label="参考视频" value={`${inputSummary.videoCount} 个`} style={chipStyle} /> : null}
                {supportsAudioInput ? <InputChip label="参考音频" value={`${inputSummary.audioCount} 个`} style={chipStyle} /> : null}
                <button type="button" className="inline-flex h-7 cursor-pointer items-center gap-1 rounded-md border px-2 text-[11px]" style={chipStyle} onMouseDown={(event) => event.stopPropagation()} onClick={onComposerToggle}>
                    <Settings2 className="size-3.5" />
                    组装提示词
                </button>
            </div>

            <div className={`mb-2 grid min-w-0 cursor-default items-center gap-2 ${mode === "image" || mode === "video" || mode === "audio" ? "grid-cols-[minmax(0,1fr)_148px]" : "grid-cols-1"}`} onMouseDown={(event) => event.stopPropagation()}>
                <ModelPicker
                    className="canvas-compact-control h-10"
                    config={config}
                    value={config.model}
                    onChange={(model) => onConfigChange(node.id, mode === "video" ? canvasVideoModelPatch(config, model, managedModels, pricingRules) : mode === "image" ? canvasImageModelPatch(config, model, managedModels) : { model })}
                    capability={mode}
                    onMissingConfig={() => openConfigDialog(true)}
                    fullWidth
                />
                {mode === "video" ? (
                    <CanvasVideoSettingsPopover
                        config={config}
                        placement="topRight"
                        buttonClassName="canvas-compact-control !h-10 !w-full !justify-start !rounded-lg !px-2"
                        onConfigChange={(key, value) => onConfigChange(node.id, videoConfigPatch(key, value))}
                    />
                ) : mode === "image" ? (
                    <CanvasImageSettingsPopover
                        config={config}
                        model={config.model}
                        operation={imageSupportsReferences && inputSummary.imageCount ? "edit" : "generation"}
                        placement="topRight"
                        autoAdjustOverflow={false}
                        buttonClassName="canvas-compact-control !h-10 !w-full !justify-start !rounded-lg !px-2"
                        onConfigChange={(key, value) => onConfigChange(node.id, key === "count" ? { count: Number(value) || 1 } : { [key]: value })}
                    />
                ) : mode === "audio" ? (
                    <CanvasAudioSettingsPopover
                        config={config}
                        placement="topRight"
                        buttonClassName="canvas-compact-control !h-10 !w-full !justify-start !rounded-lg !px-2"
                        onConfigChange={(key, value) => onConfigChange(node.id, audioConfigPatch(key, value))}
                    />
                ) : null}
            </div>

            {isModelUnavailable ? (
                <div className="mb-1.5 flex items-center gap-1.5 rounded-lg border px-2 py-1 text-[11px]" style={{ borderColor: token.colorWarningBorder, background: token.colorWarningBg, color: token.colorWarningText }}>
                    <AlertTriangle className="size-3.5 shrink-0" />
                    <span className="truncate">{isSavedBYOK ? `自有模型「${parseUserTextModelId(savedModelId)?.upstreamModel || savedModelId}」已停用或删除，请在上方重新选择` : `模型「${savedModelId}」已下线，请在上方重新选择`}</span>
                </div>
            ) : null}

            <Button
                type="primary"
                className="mt-auto !h-9 !w-full !cursor-pointer !rounded-lg"
                danger={isRunning}
                disabled={!isRunning && !canGenerate}
                onMouseDown={(event) => event.stopPropagation()}
                onClick={() => (isRunning ? onStop(node.id) : onGenerate(node.id))}
            >
                <span className="inline-flex items-center gap-1.5">
                    {isRunning ? (
                        <>
                            <LoaderCircle className="size-4 animate-spin" />
                            <Square className="size-3.5 fill-current" />
                            <span>停止</span>
                        </>
                    ) : (
                        <>
                            {isCurrentBYOK ? (
                                <span className="inline-flex items-center rounded bg-white/15 px-1.5 py-0.5 text-[11px] leading-none">自有 · 0 算力</span>
                            ) : creditQuote.matched ? (
                                <span className="inline-flex items-center gap-1">
                                    <CreditSymbol />
                                    {creditQuote.credits.toLocaleString()}
                                </span>
                            ) : null}
                            <Play className="size-4" />
                        </>
                    )}
                    {!isRunning ? <span>开始生成</span> : null}
                </span>
            </Button>
        </div>
    );
}

function InputChip({ label, value, style }: { label: string; value: string; style: CSSProperties }) {
    return (
        <div className="inline-flex h-7 items-center gap-1 rounded-md border px-2 text-[11px]" style={style}>
            <span>{label}</span>
            <span className="font-medium">{value}</span>
        </div>
    );
}

function buildNodeConfig(globalConfig: AiConfig, node: CanvasNodeData, mode: CanvasGenerationMode): AiConfig {
    const defaultModel = mode === "image" ? globalConfig.imageModel : mode === "video" ? globalConfig.videoModel : mode === "audio" ? globalConfig.audioModel : globalConfig.textModel;
    return {
        ...globalConfig,
        model: resolveSavedModel(node.metadata?.model) || defaultModel || (mode === "audio" ? defaultConfig.audioModel : globalConfig.model || defaultConfig.model),
        quality: node.metadata?.quality || globalConfig.quality || defaultConfig.quality,
        size: node.metadata?.size || globalConfig.size || defaultConfig.size,
        videoSeconds: node.metadata?.seconds || globalConfig.videoSeconds || defaultConfig.videoSeconds,
        vquality: node.metadata?.vquality || globalConfig.vquality || defaultConfig.vquality,
        videoGenerateAudio: node.metadata?.generateAudio || globalConfig.videoGenerateAudio || defaultConfig.videoGenerateAudio,
        videoKeyframeIds: node.metadata?.videoKeyframeIds,
        videoWatermark: node.metadata?.watermark || globalConfig.videoWatermark || defaultConfig.videoWatermark,
        audioKind: node.metadata?.audioKind || globalConfig.audioKind || defaultConfig.audioKind,
        audioVoice: node.metadata?.audioVoice || globalConfig.audioVoice || defaultConfig.audioVoice,
        audioFormat: node.metadata?.audioFormat || globalConfig.audioFormat || defaultConfig.audioFormat,
        audioSpeed: node.metadata?.audioSpeed || globalConfig.audioSpeed || defaultConfig.audioSpeed,
        audioInstructions: node.metadata?.audioInstructions || globalConfig.audioInstructions || defaultConfig.audioInstructions,
        count: String(node.metadata?.count || (mode === "image" ? globalConfig.canvasImageCount || globalConfig.count : globalConfig.count) || defaultConfig.count),
    };
}

function videoConfigPatch(key: keyof AiConfig, value: string) {
    if (key === "videoSeconds") return { seconds: value };
    if (key === "videoGenerateAudio") return { generateAudio: value };
    if (key === "videoWatermark") return { watermark: value };
    return { [key]: value };
}

function audioConfigPatch(key: CanvasAudioSettingKey, value: string) {
    if (key === "audioKind") return { audioKind: value as "speech" | "music" | "sfx" };
    if (key === "model") return { model: value };
    if (key === "audioVoice") return { audioVoice: value };
    if (key === "audioFormat") return { audioFormat: value };
    if (key === "audioSpeed") return { audioSpeed: value };
    return { audioInstructions: value };
}
