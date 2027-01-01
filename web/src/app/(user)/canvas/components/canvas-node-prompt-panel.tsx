"use client";

import { useEffect, useState } from "react";
import { AlertTriangle, ArrowUp, Expand, LoaderCircle, Square } from "lucide-react";
import { Button, theme as antdTheme } from "antd";

import { ModelPicker } from "@/components/model-picker";
import { isUserTextModelId } from "@/services/api/user-text-providers";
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
import { CanvasPromptLibrary } from "./canvas-prompt-library";
import { CanvasAudioSettingsPopover, type CanvasAudioSettingKey } from "./canvas-audio-settings-popover";
import { CanvasResourceMentionTextarea } from "./canvas-resource-mention-textarea";
import { CanvasVideoSettingsPopover } from "./canvas-video-settings-popover";
import { CanvasVideoReferences } from "./canvas-video-references";
import type { ReferenceImage } from "@/types/image";
import { CanvasNodeType, type CanvasGenerationMode, type CanvasNodeData } from "../types";
import type { CanvasResourceReference } from "../utils/canvas-resource-references";
import { canvasVideoModelPatch, resolveCanvasVideoConfig } from "../utils/canvas-video-config";

export type CanvasNodeGenerationMode = CanvasGenerationMode;

type CanvasNodePromptPanelProps = {
    node: CanvasNodeData;
    isRunning: boolean;
    onPromptChange: (nodeId: string, prompt: string) => void;
    onConfigChange: (nodeId: string, patch: Partial<CanvasNodeData["metadata"]>) => void;
    onGenerate: (nodeId: string, mode: CanvasNodeGenerationMode, prompt: string) => void;
    onStop: (nodeId: string) => void;
    mentionReferences?: CanvasResourceReference[];
    referenceImages?: ReferenceImage[];
    referenceLimitWarning?: string;
    onMentionReference?: (reference: CanvasResourceReference) => void;
    mentionMenuDisabled?: boolean;
    onImageSettingsOpenChange?: (open: boolean) => void;
    onOpenPromptEditor?: (nodeId: string) => void;
};

export function CanvasNodePromptPanel({
    node,
    isRunning,
    onPromptChange,
    onConfigChange,
    onGenerate,
    onStop,
    mentionReferences = [],
    referenceImages = [],
    referenceLimitWarning,
    onMentionReference,
    mentionMenuDisabled = false,
    onImageSettingsOpenChange,
    onOpenPromptEditor,
}: CanvasNodePromptPanelProps) {
    const globalConfig = useEffectiveConfig();
    const pricingRules = useConfigStore((state) => state.publicSettings?.modelChannel.pricingRules);
    const groupRatios = useConfigStore((state) => state.publicSettings?.modelChannel.groupRatios);
    const managedModels = useConfigStore((state) => state.publicSettings?.modelChannel.models);
    const apiSetting = useConfigStore((state) => state.publicSettings?.api);
    const userGroup = useUserStore((state) => state.user?.group || "default");
    const specPricing = usePricingStore((state) => state.specPricing);
    const currentGroupRatio = usePricingStore((state) => state.groupRatio);
    const channelRatio = usePricingStore((state) => state.channelRatio) ?? apiSetting?.webBillingRatio;
    const videoChannelRatio = usePricingStore((state) => state.videoChannelRatio) ?? apiSetting?.webVideoBillingRatio ?? apiSetting?.webBillingRatio;
    const openConfigDialog = useConfigStore((state) => state.openConfigDialog);
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const { token } = antdTheme.useToken();
    const mode = defaultMode(node.type);
    const baseConfig = buildNodeConfig(globalConfig, node, mode);
    const config = mode === "video" ? resolveCanvasVideoConfig(baseConfig, managedModels, pricingRules) : baseConfig;
    const imageSupportsReferences = supportsImageReferences(config.model, managedModels);
    const referenceCapabilities = mode === "video" ? videoReferenceCapabilities(config.model, managedModels) : { image: mode === "text" || (mode === "image" && imageSupportsReferences), video: false, audio: false };
    const videoReferenceLimitWarning =
        referenceLimitWarning ||
        (mode === "video" && referenceCapabilities.image && "maxImages" in referenceCapabilities && referenceCapabilities.maxImages > 0 && referenceImages.length > referenceCapabilities.maxImages
            ? `当前模型最多支持 ${referenceCapabilities.maxImages} 张参考图，已连接 ${referenceImages.length} 张，请断开多余连线或切换模型`
            : null);
    const visibleMentionReferences = mentionReferences.filter(
        (reference) => reference.kind === "text" || (reference.kind === "image" && referenceCapabilities.image) || (reference.kind === "video" && referenceCapabilities.video) || (reference.kind === "audio" && referenceCapabilities.audio),
    );
    const hasTextContent = node.type === CanvasNodeType.Text && Boolean(node.metadata?.content?.trim());
    const hasImageContent = node.type === CanvasNodeType.Image && Boolean(node.metadata?.content);
    const isEditingExistingContent = hasTextContent || hasImageContent;
    const [prompt, setPrompt] = useState(() => resolvePromptDraft(node, isEditingExistingContent));
    const isCurrentBYOK = (mode === "text" || mode === "audio") && isUserTextModelId(config.model);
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
        operation: mode === "text" ? "completion" : mode === "audio" ? "speech" : hasImageContent && imageSupportsReferences ? "edit" : "generation",
        unit: mode === "image" ? "image" : mode === "video" ? "second" : "request",
        count: mode === "image" ? normalizeImageCount(config.count) : mode === "video" ? config.videoSeconds : 1,
        size: config.size,
        resolution: config.vquality,
    });

    useEffect(() => {
        setPrompt(resolvePromptDraft(node, isEditingExistingContent));
        // 只在切换节点或草稿本身变化时同步，生成开始写入的 metadata.prompt 不能反过来重置输入框
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [node.id, node.metadata?.promptDraft]);

    const updatePrompt = (value: string) => {
        setPrompt(value);
        onPromptChange(node.id, value);
    };

    const submit = () => {
        const text = prompt.trim();
        if (!text || isRunning) return;
        onGenerate(node.id, mode, text);
    };

    return (
        <div
            data-canvas-no-zoom
            className="rounded-2xl border p-3 shadow-2xl backdrop-blur"
            style={{ background: theme.toolbar.panel, borderColor: theme.toolbar.border, color: theme.node.text }}
            onMouseDown={(event) => event.stopPropagation()}
            onPointerDown={(event) => event.stopPropagation()}
            onWheel={(event) => event.stopPropagation()}
        >
            <CanvasResourceMentionTextarea
                value={prompt}
                references={visibleMentionReferences}
                onReferenceSelect={onMentionReference}
                mentionMenuDisabled={mentionMenuDisabled}
                onChange={updatePrompt}
                onSubmit={submit}
                className="thin-scrollbar h-24 w-full resize-none rounded-xl border px-3 py-2 text-sm leading-6 outline-none"
                style={{ background: theme.node.fill, borderColor: theme.node.stroke, color: theme.node.text }}
                placeholder={promptPlaceholder(mode, hasImageContent, hasTextContent, imageSupportsReferences)}
            />

            {mode === "video" && videoReferenceCapabilities(config.model, managedModels).referenceMode === "mixed" ? (
                <CanvasVideoReferences images={referenceImages} keyframeIds={node.metadata?.videoKeyframeIds || []} onChange={(videoKeyframeIds) => onConfigChange(node.id, { videoKeyframeIds })} />
            ) : null}
            {videoReferenceLimitWarning ? (
                <div className="mt-2 flex items-start gap-1.5 rounded-lg border px-2.5 py-1.5 text-xs leading-5" style={{ background: token.colorWarningBg, borderColor: token.colorWarningBorder, color: token.colorWarningText }}>
                    <AlertTriangle className="mt-0.5 size-3.5 shrink-0" />
                    <span>{videoReferenceLimitWarning}</span>
                </div>
            ) : null}
            <div className="mt-2 grid min-w-0 grid-cols-[minmax(0,1fr)_auto] items-center gap-2">
                <div className="flex min-w-0 items-center gap-2">
                    <CanvasPromptLibrary onSelect={updatePrompt} />
                    {onOpenPromptEditor ? <Button type="text" size="small" icon={<Expand className="size-4" />} onClick={() => onOpenPromptEditor(node.id)} aria-label="展开提示词编辑器" /> : null}
                    {mode === "image" ? (
                        <>
                            <ModelPicker
                                config={config}
                                value={config.model}
                                onChange={(model) => onConfigChange(node.id, canvasImageModelPatch(config, model, managedModels))}
                                capability="image"
                                className="!h-10 !w-auto !min-w-0 flex-1"
                                onMissingConfig={() => openConfigDialog(true)}
                            />
                            <CanvasImageSettingsPopover
                                config={config}
                                model={config.model}
                                operation={hasImageContent && imageSupportsReferences ? "edit" : "generation"}
                                placement="topLeft"
                                buttonClassName="!h-10 !w-full !min-w-0 !max-w-[132px] !justify-start !rounded-full !px-3"
                                onConfigChange={(key, value) => onConfigChange(node.id, key === "count" ? { count: Number(value) || 1 } : { [key]: value })}
                                onMissingConfig={() => openConfigDialog(true)}
                                onOpenChange={onImageSettingsOpenChange}
                            />
                        </>
                    ) : mode === "video" ? (
                        <>
                            <ModelPicker
                                config={config}
                                value={config.model}
                                onChange={(model) => onConfigChange(node.id, canvasVideoModelPatch(config, model, managedModels, pricingRules))}
                                capability="video"
                                className="!h-10 !w-auto !min-w-0 flex-1"
                                onMissingConfig={() => openConfigDialog(true)}
                            />
                            <CanvasVideoSettingsPopover config={config} buttonClassName="!h-10 !w-full !min-w-0 !max-w-[132px] !justify-start !rounded-full !px-3" onConfigChange={(key, value) => onConfigChange(node.id, videoConfigPatch(key, value))} />
                        </>
                    ) : mode === "audio" ? (
                        <>
                            <ModelPicker config={config} value={config.model} onChange={(model) => onConfigChange(node.id, { model })} capability="audio" className="!h-10 !w-auto !min-w-0 flex-1" onMissingConfig={() => openConfigDialog(true)} />
                            <CanvasAudioSettingsPopover config={config} buttonClassName="!h-10 !w-full !min-w-0 !max-w-[132px] !justify-start !rounded-full !px-3" onConfigChange={(key, value) => onConfigChange(node.id, audioConfigPatch(key, value))} />
                        </>
                    ) : (
                        <ModelPicker config={config} value={config.model} onChange={(model) => onConfigChange(node.id, { model })} capability="text" className="!h-10 !w-auto !min-w-0 flex-1" onMissingConfig={() => openConfigDialog(true)} />
                    )}
                </div>
                <Button
                    type="primary"
                    className="!h-10 !min-w-16 shrink-0 !rounded-full !px-3"
                    danger={isRunning}
                    disabled={!isRunning && !prompt.trim()}
                    onClick={() => (isRunning ? onStop(node.id) : submit())}
                    aria-label={isRunning ? "停止生成" : "生成"}
                >
                    <span className="flex items-center gap-1.5">
                        {isRunning ? (
                            <>
                                <LoaderCircle className="size-4 animate-spin" />
                                <Square className="size-3.5 fill-current" />
                                <span className="text-xs font-medium">停止</span>
                            </>
                        ) : (
                            <>
                                {isCurrentBYOK ? (
                                    <span className="text-xs font-medium">自有</span>
                                ) : creditQuote.matched ? (
                                    <span className="inline-flex items-center gap-1 text-xs font-medium tabular-nums">
                                        <CreditSymbol />
                                        {creditQuote.credits.toLocaleString()}
                                    </span>
                                ) : null}
                                <ArrowUp className="size-4" />
                            </>
                        )}
                    </span>
                </Button>
            </div>
        </div>
    );
}

function defaultMode(type: CanvasNodeData["type"]): CanvasNodeGenerationMode {
    return type === CanvasNodeType.Text ? "text" : type === CanvasNodeType.Video ? "video" : type === CanvasNodeType.Audio ? "audio" : "image";
}

function buildNodeConfig(globalConfig: AiConfig, node: CanvasNodeData, mode: CanvasNodeGenerationMode): AiConfig {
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

function resolvePromptDraft(node: CanvasNodeData, isEditingExistingContent: boolean) {
    return node.metadata?.promptDraft ?? (isEditingExistingContent ? "" : node.metadata?.prompt || "");
}

function promptPlaceholder(mode: CanvasNodeGenerationMode, hasImageContent: boolean, hasTextContent: boolean, imageSupportsReferences: boolean) {
    if (mode === "video") return "描述要生成的视频内容";
    if (mode === "audio") return "描述要生成的音频内容";
    if (mode === "image") return hasImageContent && imageSupportsReferences ? "请输入你想要把这张图修改成什么" : "描述要生成的图片内容";
    return hasTextContent ? "请输入你想要将本段文本修改成什么" : "请输入你想要生成的文本内容";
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
