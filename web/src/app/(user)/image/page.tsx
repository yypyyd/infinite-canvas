"use client";

import { ArrowLeft, ArrowRight, BookOpen, CheckSquare, ClipboardPaste, Download, FolderPlus, History, ImagePlus, LoaderCircle, PanelRightClose, PanelRightOpen, PenLine, Plus, Sparkles, Trash2, Upload } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { App, Button, Checkbox, Drawer, Image, Modal, Tag, Tooltip, Typography } from "antd";

import { AssetPickerModal, type InsertAssetPayload } from "@/app/(user)/canvas/components/asset-picker-modal";
import { CanvasImageSettingsPopover } from "@/app/(user)/canvas/components/canvas-image-settings-popover";
import { flushActiveWorkspaceChanges } from "@/components/layout/workspace-provider";
import { ModelPicker } from "@/components/model-picker";
import { PromptSelectDialog } from "@/components/prompts/prompt-select-dialog";
import { CreditSymbol, requestCreditQuote } from "@/constant/credits";
import { findCommercePreset } from "@/constant/commerce-presets";
import { creativePresets, findCreativePreset } from "@/constant/creative-presets";
import { imageReferenceLabel } from "@/lib/image-reference-prompt";
import { useOpenMedia } from "@/hooks/use-open-media";
import { supportsImageQuality, supportsImageReferences, clampImageConfigForModel } from "@/lib/image-model-capabilities";
import { useConfigStore, useEffectiveConfig, type AiConfig } from "@/stores/use-config-store";
import { nanoid } from "nanoid";
import { formatBytes, formatDuration, getDataUrlByteSize, normalizeImageCount, readImageMeta } from "@/lib/image-utils";
import { requestEdit, requestGeneration } from "@/services/api/image";
import { deleteStoredGenerationRecord, GENERATION_HISTORY_CHANGED_EVENT, readWorkbenchGenerationRecords, saveGenerationRecord, type GenerationRecordStatus } from "@/services/generation-history";
import { resolveImageUrl, resolveImageVariantUrl, storeGeneratedImage, uploadImage } from "@/services/image-storage";
import { workspaceOwnerId } from "@/services/workspace-changes";
import { useAssetStore } from "@/stores/use-asset-store";
import { useUserStore } from "@/stores/use-user-store";
import { usePricingStore } from "@/stores/use-pricing-store";
import type { ReferenceImage } from "@/types/image";

type GeneratedImage = {
    id: string;
    dataUrl: string;
    storageKey?: string;
    durationMs: number;
    width: number;
    height: number;
    bytes: number;
    mimeType?: string;
};

type GenerationResult = {
    id: string;
    status: "pending" | "success" | "failed";
    image?: GeneratedImage;
    error?: string;
};

type GenerationLog = {
    id: string;
    ownerId: string;
    createdAt: number;
    title: string;
    prompt: string;
    time: string;
    model: string;
    config: GenerationLogConfig;
    references: ReferenceImage[];
    durationMs: number;
    successCount: number;
    failCount: number;
    imageCount: number;
    size: string;
    quality: string;
    status: GenerationRecordStatus;
    images: GeneratedImage[];
    thumbnails: string[];
    requestIds: string[];
    completedRequestIds: string[];
    failedRequestIds: string[];
};

type GenerationLogConfig = Pick<AiConfig, "model" | "imageModel" | "quality" | "size" | "count">;

function resultsFromLog(log: GenerationLog): GenerationResult[] {
    const images = log.images.map((image) => ({ id: image.id, status: "success" as const, image }));
    if (log.status !== "生成中") return images;
    return [...images, ...Array.from({ length: Math.max(0, log.imageCount - log.successCount - log.failCount) }, () => ({ id: nanoid(), status: "pending" as const }))];
}

export default function ImagePage() {
    const { message } = App.useApp();
    const openMedia = useOpenMedia();
    const fileInputRef = useRef<HTMLInputElement>(null);
    const config = useConfigStore((state) => state.config);
    const effectiveConfig = useEffectiveConfig();
    const updateConfig = useConfigStore((state) => state.updateConfig);
    const isAiConfigReady = useConfigStore((state) => state.isAiConfigReady);
    const openConfigDialog = useConfigStore((state) => state.openConfigDialog);
    const pricingRules = useConfigStore((state) => state.publicSettings?.modelChannel.pricingRules);
    const groupRatios = useConfigStore((state) => state.publicSettings?.modelChannel.groupRatios);
    const managedModels = useConfigStore((state) => state.publicSettings?.modelChannel.models);
    const fileMaxAgeDays = useConfigStore((state) => state.publicSettings?.fileMaxAgeDays || 0);
    const userGroup = useUserStore((state) => state.user?.group || "default");
    const specPricing = usePricingStore((state) => state.specPricing);
    const currentGroupRatio = usePricingStore((state) => state.groupRatio);
    const historyOwnerId = useUserStore((state) => (state.user ? workspaceOwnerId(state.user.id, state.user.organizationId) : "guest"));
    const addAsset = useAssetStore((state) => state.addAsset);
    const [prompt, setPrompt] = useState("");
    const [references, setReferences] = useState<ReferenceImage[]>([]);
    const [results, setResults] = useState<GenerationResult[]>([]);
    const [logs, setLogs] = useState<GenerationLog[]>([]);
    const [running, setRunning] = useState(false);
    const [logsOpen, setLogsOpen] = useState(false);
    const [historyExpanded, setHistoryExpanded] = useState(true);
    const [promptDialogOpen, setPromptDialogOpen] = useState(false);
    const [assetPickerOpen, setAssetPickerOpen] = useState(false);
    const [startedAt, setStartedAt] = useState(0);
    const [elapsedMs, setElapsedMs] = useState(0);
    const [selectedLogIds, setSelectedLogIds] = useState<string[]>([]);
    const [previewLog, setPreviewLog] = useState<GenerationLog | null>(null);
    const [deleteConfirmOpen, setDeleteConfirmOpen] = useState(false);

    const model = effectiveConfig.imageModel || effectiveConfig.model;
    const modelDefinition = managedModels?.find((item) => item.id === model);
    const supportsReferences = supportsImageReferences(model, managedModels);
    const supportsQuality = supportsImageQuality(model);
    const imageOperation = supportsReferences && references.length ? "edit" : "generation";
    const canGenerate = Boolean(prompt.trim());
    const generationCount = normalizeImageCount(config.count, 10);
    const creditQuote = requestCreditQuote({
        pricingRules,
        specPricing,
        currentGroupRatio,
        groupRatios,
        userGroup,
        model,
        modality: "image",
        operation: imageOperation,
        unit: "image",
        count: generationCount,
        size: effectiveConfig.size,
    });

    useEffect(() => {
        if (!running || !startedAt) return;
        const timer = window.setInterval(() => setElapsedMs(performance.now() - startedAt), 1000);
        return () => window.clearInterval(timer);
    }, [running, startedAt]);

    useEffect(() => {
        const params = new URLSearchParams(window.location.search);
        const presetId = params.get("preset");
        const preset = findCreativePreset(presetId) || findCommercePreset(presetId);
        const promptParam = params.get("prompt");
        if (preset) setPrompt(preset.prompt);
        else if (promptParam) setPrompt(promptParam);
    }, []);

    useEffect(() => {
        setSelectedLogIds([]);
        setPreviewLog(null);
        setResults([]);
        void refreshLogs();
    }, [historyOwnerId]);

    useEffect(() => {
        let refreshVersion = 0;
        const refresh = () => {
            const version = ++refreshVersion;
            void readStoredLogs(historyOwnerId).then((nextLogs) => {
                if (version === refreshVersion) setLogs(nextLogs);
            });
        };
        window.addEventListener(GENERATION_HISTORY_CHANGED_EVENT, refresh);
        return () => window.removeEventListener(GENERATION_HISTORY_CHANGED_EVENT, refresh);
    }, [historyOwnerId]);

    useEffect(() => {
        const activeLogId = previewLog?.id;
        if (!activeLogId) return;
        const nextLog = logs.find((log) => log.id === activeLogId);
        if (!nextLog) return;
        setPreviewLog(nextLog);
        setResults(resultsFromLog(nextLog));
    }, [logs, previewLog?.id]);

    const handleImageModelChange = (value: string) => {
        const next = clampImageConfigForModel({ size: effectiveConfig.size, quality: effectiveConfig.quality }, value, managedModels?.find((item) => item.id === value)?.resolutionTiers);
        updateConfig("imageModel", value);
        if (next.size !== effectiveConfig.size) updateConfig("size", next.size);
        if (next.quality !== effectiveConfig.quality) updateConfig("quality", next.quality);
    };

    const addReferences = async (files?: FileList | File[] | null) => {
        const imageFiles = Array.from(files || []).filter((file) => file.type.startsWith("image/"));
        if (!imageFiles.length) return;
        const nextReferences = await Promise.all(
            imageFiles.map(async (file) => {
                const image = await uploadImage(file);
                return { id: nanoid(), name: file.name, type: image.mimeType, dataUrl: image.url, storageKey: image.storageKey };
            }),
        );
        setReferences((value) => [...value, ...nextReferences]);
    };

    const addReferencesFromClipboard = async () => {
        try {
            const items = await navigator.clipboard.read();
            const blobs = await Promise.all(items.flatMap((item) => item.types.filter((type) => type.startsWith("image/")).map((type) => item.getType(type))));
            if (!blobs.length) {
                message.error("剪切板里没有可读取的图片");
                return;
            }
            const nextReferences = await Promise.all(
                blobs.map(async (blob, index) => {
                    const image = await uploadImage(blob);
                    return { id: nanoid(), name: `clipboard-${index + 1}.png`, type: image.mimeType, dataUrl: image.url, storageKey: image.storageKey };
                }),
            );
            setReferences((value) => [...value, ...nextReferences]);
            message.success(`已读取 ${nextReferences.length} 张参考图`);
        } catch {
            message.error("剪切板里没有可读取的图片");
        }
    };

    const generate = async () => {
        const text = prompt.trim();
        if (!text) {
            message.error("请输入生图提示词");
            return;
        }
        if (!isAiConfigReady(effectiveConfig, model)) {
            message.warning("请先完成配置");
            openConfigDialog(true);
            return;
        }

        const snapshot = buildRequestSnapshot();
        if (!snapshot) return;

        setElapsedMs(0);
        setRunning(true);
        setPreviewLog(null);
        setResults(Array.from({ length: generationCount }, () => ({ id: nanoid(), status: "pending" })));
        const batchStartedAt = performance.now();
        setStartedAt(batchStartedAt);
        const requestIds = Array.from({ length: generationCount }, () => crypto.randomUUID());
        const pendingLog = buildLog({
            ownerId: historyOwnerId,
            prompt: text,
            model,
            config: { ...snapshot.config, count: String(generationCount) },
            references: snapshot.references,
            durationMs: 0,
            successCount: 0,
            failCount: 0,
            status: "生成中",
            images: [],
            requestIds,
        });
        const logImages: GeneratedImage[] = [];
        let completedCount = 0;
        let generationSuccessCount = 0;
        let failCount = 0;
        let storageFailCount = 0;
        let firstFailure: unknown;
        let firstStorageFailure: unknown;
        let generationStarted = false;
        const completedRequestIds: string[] = [];
        const failedRequestIds: string[] = [];

        try {
            await saveLog(pendingLog);
            await flushActiveWorkspaceChanges({ domains: ["generation_record"] });
            generationStarted = true;
            await Promise.all(
                Array.from({ length: generationCount }, (_, index) =>
                    runGenerationSlot(index, snapshot, requestIds[index])
                        .then(async (image) => {
                            generationSuccessCount += 1;
                            try {
                                const stored = await storeGeneratedImage(image);
                                const logImage = { ...image, dataUrl: stored.url, storageKey: stored.storageKey, width: stored.width, height: stored.height, bytes: stored.bytes, mimeType: stored.mimeType };
                                logImages.push(logImage);
                                completedRequestIds.push(requestIds[index]);
                                setResults((value) => updateResultAt(value, index, { status: "success", image: logImage }));
                            } catch (error) {
                                storageFailCount += 1;
                                failCount += 1;
                                firstStorageFailure ||= error;
                                firstFailure ||= error;
                                failedRequestIds.push(requestIds[index]);
                            }
                        })
                        .catch((error) => {
                            failCount += 1;
                            firstFailure ||= error;
                            failedRequestIds.push(requestIds[index]);
                        })
                        .finally(async () => {
                            completedCount += 1;
                            await saveLog({
                                ...pendingLog,
                                durationMs: performance.now() - batchStartedAt,
                                successCount: logImages.length,
                                failCount,
                                status: completedCount < generationCount ? "生成中" : logImages.length ? (failCount ? "部分失败" : "成功") : "失败",
                                images: [...logImages],
                                thumbnails: logImages.map((image) => image.dataUrl),
                                completedRequestIds: [...completedRequestIds],
                                failedRequestIds: [...failedRequestIds],
                            });
                        }),
                ),
            );
            await flushActiveWorkspaceChanges({ domains: ["generation_record"] });
            if (storageFailCount) {
                const detail = firstStorageFailure instanceof Error ? firstStorageFailure.message : "保存失败";
                logImages.length ? message.warning(`已生成 ${generationSuccessCount} 张图片，其中 ${storageFailCount} 张未写入生成记录`) : message.error(`图片已生成，但生成记录保存失败：${detail}`);
            } else if (generationSuccessCount && failCount) {
                message.warning(`成功生成 ${generationSuccessCount} 张，失败 ${failCount} 张`);
            } else {
                generationSuccessCount ? message.success("图片已生成") : message.error(firstFailure instanceof Error ? firstFailure.message : "生成失败");
            }
        } catch (error) {
            const errorMessage = error instanceof Error ? error.message : "生成记录保存失败";
            if (!generationStarted) {
                const failedLog = { ...pendingLog, durationMs: performance.now() - batchStartedAt, failCount: generationCount, failedRequestIds: [...requestIds], status: "失败" as const };
                await saveLog(failedLog);
                setResults((current) => current.map((item) => (item.status === "pending" ? { ...item, status: "failed" as const, error: errorMessage } : item)));
            }
            message.error(errorMessage);
        } finally {
            setRunning(false);
        }
    };

    const downloadImage = (image: GeneratedImage, _index: number) => {
        openMedia(image.dataUrl);
    };

    const addResultToReferences = async (image: GeneratedImage, index: number) => {
        const stored = await storeGeneratedImage(image);
        setReferences((value) => [...value, { id: nanoid(), name: `result-${index + 1}.png`, type: stored.mimeType, dataUrl: stored.url, storageKey: stored.storageKey }]);
        message.success("已加入参考图");
    };

    const saveResultToAssets = async (image: GeneratedImage, index: number) => {
        const stored = await storeGeneratedImage(image);
        addAsset({
            kind: "image",
            title: `生成结果 ${index + 1}`,
            coverUrl: stored.url,
            tags: [],
            source: "AI 生图",
            data: { dataUrl: stored.url, storageKey: stored.storageKey, width: stored.width, height: stored.height, bytes: stored.bytes, mimeType: stored.mimeType },
            metadata: { source: "image-page", prompt },
        });
        message.success("已加入我的素材");
    };

    const insertPickedAsset = async (payload: InsertAssetPayload) => {
        if (payload.kind === "text") {
            setPrompt(payload.content);
        } else if (payload.kind === "image") {
            if (!supportsReferences) {
                message.warning("当前模型不支持参考图");
                setAssetPickerOpen(false);
                return;
            }
            const stored = await uploadImage(payload.dataUrl);
            setReferences((value) => [...value, { id: nanoid(), name: payload.title, type: stored.mimeType, dataUrl: stored.url, storageKey: stored.storageKey }]);
        } else {
            message.warning("AI 生图只能使用文本或图片素材");
        }
        setAssetPickerOpen(false);
    };

    const createSession = () => {
        setPrompt("");
        setReferences([]);
        setResults([]);
        setElapsedMs(0);
        setStartedAt(0);
        setSelectedLogIds([]);
        setPreviewLog(null);
    };

    const deleteSelectedLogs = () => {
        void Promise.all(selectedLogIds.map((id) => deleteStoredGenerationRecord(historyOwnerId, "image", id))).then(refreshLogs);
        if (previewLog && selectedLogIds.includes(previewLog.id)) {
            setPreviewLog(null);
            setResults([]);
        }
        setSelectedLogIds([]);
        setDeleteConfirmOpen(false);
    };

    const saveLog = async (log: GenerationLog) => {
        await saveGenerationRecord(historyOwnerId, "image", serializeLog(log) as unknown as Record<string, unknown>);
        setLogs((current) => [log, ...current.filter((item) => item.id !== log.id)].sort((a, b) => b.createdAt - a.createdAt));
    };

    const refreshLogs = async () => setLogs(await readStoredLogs(historyOwnerId));

    const previewGenerationLog = async (log: GenerationLog) => {
        setPreviewLog(log);
        setLogsOpen(false);
        setPrompt(log.prompt);
        setReferences(log.references || []);
        if (log.config.imageModel || log.model) updateConfig("imageModel", log.config.imageModel || log.model);
        if (log.config.quality) updateConfig("quality", log.config.quality);
        if (log.config.size) updateConfig("size", log.config.size);
        if (log.config.count) updateConfig("count", log.config.count);
        setResults(resultsFromLog(log));
    };

    const buildRequestSnapshot = () => {
        const text = prompt.trim();
        if (!text) {
            message.error("请输入生图提示词");
            return null;
        }
        if (!isAiConfigReady(effectiveConfig, model)) {
            message.warning("请先完成配置");
            openConfigDialog(true);
            return null;
        }
        return { text, config: { ...effectiveConfig, model, count: "1", quality: supportsQuality ? effectiveConfig.quality : "auto" }, references: supportsReferences ? [...references] : [] };
    };

    const runGenerationSlot = async (index: number, snapshot: { text: string; config: AiConfig; references: ReferenceImage[] }, idempotencyKey?: string) => {
        const itemStartedAt = performance.now();
        try {
            const result = snapshot.references.length ? await requestEdit(snapshot.config, snapshot.text, snapshot.references, undefined, { idempotencyKey }) : await requestGeneration(snapshot.config, snapshot.text, { idempotencyKey });
            const image = result[0];
            if (!image) throw new Error("接口没有返回图片");
            const meta = await readImageMeta(image.dataUrl);
            const nextImage = { ...image, durationMs: performance.now() - itemStartedAt, width: meta.width, height: meta.height, bytes: image.bytes || getDataUrlByteSize(image.dataUrl) };
            setResults((value) => updateResultAt(value, index, { status: "success", image: nextImage }));
            return nextImage;
        } catch (error) {
            setResults((value) => updateResultAt(value, index, { status: "failed", error: error instanceof Error ? error.message : "生成失败" }));
            throw error;
        }
    };

    const retryResult = (index: number) => {
        const snapshot = buildRequestSnapshot();
        if (!snapshot) return;
        setPreviewLog(null);
        setResults((value) => updateResultAt(value, index, { status: "pending", error: undefined, image: undefined }));
        void runGenerationSlot(index, snapshot).catch(() => {});
    };

    const resultGridClass =
        results.length === 1
            ? "mx-auto grid max-w-xl grid-cols-1 gap-5"
            : results.length === 2
              ? "mx-auto grid max-w-4xl grid-cols-1 gap-5 sm:grid-cols-2"
              : results.length === 3
                ? "mx-auto grid max-w-6xl grid-cols-1 gap-4 sm:grid-cols-3"
                : "mx-auto grid max-w-[1440px] grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4";

    return (
        <div className="flex h-full min-h-0 overflow-hidden bg-background text-foreground">
            <div className="relative flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden">
                <div className="pointer-events-none absolute inset-x-0 top-0 h-56 bg-[radial-gradient(ellipse_65%_55%_at_50%_-20%,rgba(139,92,246,0.16),transparent_72%)] dark:bg-[radial-gradient(ellipse_65%_55%_at_50%_-20%,rgba(192,132,252,0.16),transparent_72%)]" />

                <header className="relative z-10 flex h-13 shrink-0 items-center justify-between gap-3 border-b border-border/50 bg-background/80 px-5 backdrop-blur-md lg:px-7">
                    <div className="flex min-w-0 items-center gap-3">
                        <h1 className="shrink-0 text-[16px] font-bold tracking-[-0.02em]">AI 生图</h1>
                        {model ? <span className="hidden truncate rounded-md bg-surface-2/90 px-2 py-0.5 font-mono text-[11px] text-muted-foreground sm:inline-flex">{modelDefinition?.name || model}</span> : null}
                        {previewLog ? (
                            <span className="hidden truncate rounded-full bg-accent-soft px-2.5 py-0.5 text-xs font-medium text-primary md:inline-flex">历史 · {previewLog.title}</span>
                        ) : fileMaxAgeDays ? (
                            <span className="hidden truncate text-xs text-muted-foreground lg:inline">图片保留 {fileMaxAgeDays} 天，请及时下载</span>
                        ) : null}
                    </div>
                    <div className="flex shrink-0 items-center gap-1">
                        {running ? (
                            <span className="mr-1 inline-flex items-center gap-1.5 rounded-full bg-accent-soft px-2.5 py-1 font-mono text-xs text-primary">
                                <LoaderCircle className="size-3.5 animate-spin" />
                                <span>{formatDuration(elapsedMs)}</span>
                            </span>
                        ) : null}
                        <button type="button" onClick={createSession} className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-lg px-2.5 text-muted-foreground transition hover:bg-muted hover:text-foreground">
                            <Plus className="size-3.5" />
                            <span className="text-xs font-medium leading-none">新会话</span>
                        </button>
                        <button type="button" onClick={() => setLogsOpen(true)} className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-lg px-2.5 text-muted-foreground transition hover:bg-muted hover:text-foreground lg:hidden">
                            <History className="size-3.5" />
                            <span className="text-xs font-medium leading-none">记录 {logs.length}</span>
                        </button>
                        {!historyExpanded ? (
                            <button
                                type="button"
                                onClick={() => setHistoryExpanded(true)}
                                className="hidden h-8 cursor-pointer items-center gap-1.5 rounded-full border border-primary/40 bg-accent-soft px-3 text-primary transition hover:bg-primary hover:text-white lg:inline-flex"
                            >
                                <PanelRightOpen className="size-3.5" />
                                <span className="text-xs font-medium leading-none">展开记录 ({logs.length})</span>
                            </button>
                        ) : null}
                    </div>
                </header>

                <main className={`thin-scrollbar relative min-h-0 flex-1 overflow-y-auto px-5 pt-6 lg:px-8 ${references.length ? "pb-72" : "pb-56"}`}>
                    {results.length ? (
                        <div className="flex min-h-[calc(100%-2rem)] items-center">
                            <div className={`w-full ${resultGridClass}`}>
                                {results.map((result, index) =>
                                    result.status === "success" && result.image ? (
                                        <ResultImageCard key={result.id} image={result.image} index={index} canEdit={supportsReferences} onEdit={addResultToReferences} onDownload={downloadImage} onSaveAsset={saveResultToAssets} />
                                    ) : result.status === "failed" ? (
                                        <FailedImageCard key={result.id} error={result.error || "生成失败"} onRetry={() => retryResult(index)} />
                                    ) : (
                                        <PendingImageCard key={result.id} />
                                    ),
                                )}
                            </div>
                        </div>
                    ) : (
                        <div className="mx-auto flex min-h-[calc(100%-1rem)] max-w-4xl flex-col items-center justify-center py-6 text-center">
                            <span className="mb-4 flex size-12 items-center justify-center rounded-2xl bg-gradient-to-br from-primary/20 via-indigo-500/15 to-transparent text-primary">
                                <ImagePlus className="size-5" />
                            </span>
                            <h2 className="text-2xl font-bold tracking-[-0.03em] sm:text-3xl">开始你的视觉创作</h2>
                            <p className="mt-2 max-w-lg text-sm leading-6 text-muted-foreground">在下方暗房创作舱输入描述或直接粘贴参考图，也可点选风格预设快速创作。</p>

                            <div className="mt-7 grid w-full grid-cols-2 gap-2.5 text-left sm:grid-cols-3">
                                {creativePresets.map((preset) => (
                                    <button
                                        key={preset.id}
                                        type="button"
                                        className="group flex cursor-pointer items-center gap-3 overflow-hidden rounded-2xl bg-card/85 p-2 text-left transition hover:-translate-y-0.5 hover:bg-card hover:shadow-[var(--shadow-gallery)]"
                                        onClick={() => setPrompt(preset.prompt)}
                                        title={preset.description}
                                    >
                                        <img src={preset.thumb} alt="" loading="lazy" decoding="async" className="size-12 shrink-0 rounded-xl object-cover transition duration-500 group-hover:scale-105" />
                                        <span className="min-w-0 flex-1 pr-1">
                                            <span className="block truncate text-xs font-semibold text-foreground group-hover:text-primary">{preset.title}</span>
                                            <span className="mt-0.5 block truncate text-[11px] text-muted-foreground">{preset.description}</span>
                                        </span>
                                    </button>
                                ))}
                            </div>

                            <div className="mt-5 flex flex-wrap justify-center gap-5">
                                <button type="button" onClick={() => setPromptDialogOpen(true)} className="inline-flex cursor-pointer items-center gap-1.5 bg-transparent text-muted-foreground transition hover:text-primary">
                                    <BookOpen className="size-3.5" />
                                    <span className="text-xs font-medium">浏览灵感模板</span>
                                </button>
                                <button type="button" onClick={() => setAssetPickerOpen(true)} className="inline-flex cursor-pointer items-center gap-1.5 bg-transparent text-muted-foreground transition hover:text-primary">
                                    <FolderPlus className="size-3.5" />
                                    <span className="text-xs font-medium">导入我的素材</span>
                                </button>
                            </div>
                        </div>
                    )}
                </main>

                <div className="pointer-events-none absolute inset-x-0 bottom-0 z-20 flex justify-center bg-gradient-to-t from-background via-background/90 to-transparent px-3 pb-4 pt-12 sm:px-6 sm:pb-5">
                    <div className="studio-glass pointer-events-auto w-full max-w-[780px] rounded-[24px] p-3.5 transition focus-within:border-primary/45">
                        {supportsReferences && references.length > 0 ? (
                            <div
                                className="thin-scrollbar mb-3 flex items-center gap-2 overflow-x-auto pb-0.5"
                                onWheel={(event) => {
                                    if (event.currentTarget.scrollWidth <= event.currentTarget.clientWidth) return;
                                    event.preventDefault();
                                    event.currentTarget.scrollLeft += event.deltaY;
                                }}
                            >
                                {references.map((item, index) => (
                                    <div key={item.id} className="group relative size-14 shrink-0 overflow-hidden rounded-xl border border-border bg-surface-2">
                                        <img src={resolveImageVariantUrl(item.storageKey, item.dataUrl, "thumb")} alt={item.name} loading="lazy" decoding="async" className="size-full object-cover" />
                                        <span className="absolute bottom-1 left-1 rounded bg-black/70 px-1 py-0.5 font-mono text-[9px] font-medium leading-none text-white backdrop-blur-sm">{imageReferenceLabel(index)}</span>
                                        <ReferenceOrderButtons index={index} total={references.length} onMove={(offset) => setReferences((value) => moveListItem(value, index, offset))} />
                                        <button
                                            type="button"
                                            className="absolute right-1 top-1 hidden size-5 cursor-pointer items-center justify-center rounded-md bg-black/75 text-white group-hover:flex"
                                            onClick={() => setReferences((value) => value.filter((ref) => ref.id !== item.id))}
                                            aria-label="移除参考图"
                                        >
                                            <Trash2 className="size-3" />
                                        </button>
                                    </div>
                                ))}
                                <button
                                    type="button"
                                    className="flex size-14 shrink-0 cursor-pointer flex-col items-center justify-center gap-1 rounded-xl border border-dashed border-border-strong bg-surface-2/60 text-muted-foreground transition hover:border-primary/50 hover:text-primary"
                                    onClick={() => fileInputRef.current?.click()}
                                    aria-label="添加参考图"
                                >
                                    <Plus className="size-4" />
                                </button>
                            </div>
                        ) : null}

                        <div className="rounded-xl border border-border/70 bg-background/45 px-3.5 py-2 transition focus-within:border-primary/45">
                            <textarea
                                value={prompt}
                                onChange={(event) => setPrompt(event.target.value)}
                                onKeyDown={(event) => {
                                    if ((event.ctrlKey || event.metaKey) && event.key === "Enter" && canGenerate && !running) {
                                        event.preventDefault();
                                        void generate();
                                    }
                                }}
                                onPaste={(event) => {
                                    if (!supportsReferences) return;
                                    const pastedImages = Array.from(event.clipboardData?.files || []).filter((file) => file.type.startsWith("image/"));
                                    if (pastedImages.length) void addReferences(pastedImages);
                                }}
                                rows={2}
                                placeholder="描述你想要的画面：主体、光影、材质与构图（Ctrl + Enter 快速生成，支持直接粘贴图片）"
                                className="thin-scrollbar max-h-32 w-full resize-none bg-transparent text-sm leading-6 text-foreground placeholder:text-muted-foreground/75 outline-none"
                            />
                        </div>

                        <div className="mt-2.5 flex flex-wrap items-center justify-between gap-2">
                            <div className="flex min-w-0 flex-wrap items-center gap-1.5">
                                <ModelPicker
                                    config={effectiveConfig}
                                    value={model}
                                    onChange={handleImageModelChange}
                                    capability="image"
                                    side="top"
                                    className="!h-8 max-w-[175px] !rounded-xl !border-border/80 !bg-surface-2/80 !px-2.5 !text-xs"
                                    onMissingConfig={() => openConfigDialog(false)}
                                />
                                <CanvasImageSettingsPopover
                                    config={effectiveConfig}
                                    model={model}
                                    operation={imageOperation}
                                    maxCount={10}
                                    placement="topLeft"
                                    onConfigChange={(key, value) => updateConfig(key, value)}
                                    buttonClassName="!h-8 !max-w-[180px] !justify-start !rounded-xl !border !border-border/80 !px-2.5 !text-xs"
                                />

                                {supportsReferences ? (
                                    <>
                                        <Tooltip title="上传参考图">
                                            <button
                                                type="button"
                                                className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-xl border border-border/80 bg-surface-2/75 px-2.5 text-muted-foreground transition hover:border-primary/45 hover:text-foreground"
                                                onClick={() => fileInputRef.current?.click()}
                                                aria-label="上传参考图"
                                            >
                                                <Upload className="size-3.5" />
                                                {references.length > 0 ? <span className="font-mono text-[11px] font-medium leading-none">{references.length}</span> : null}
                                            </button>
                                        </Tooltip>
                                        <Tooltip title="从剪贴板读取参考图">
                                            <button
                                                type="button"
                                                className="flex size-8 cursor-pointer items-center justify-center rounded-xl border border-border/80 bg-surface-2/75 text-muted-foreground transition hover:border-primary/45 hover:text-foreground"
                                                onClick={() => void addReferencesFromClipboard()}
                                                aria-label="从剪贴板读取参考图"
                                            >
                                                <ClipboardPaste className="size-3.5" />
                                            </button>
                                        </Tooltip>
                                    </>
                                ) : null}
                                <Tooltip title="灵感模板">
                                    <button
                                        type="button"
                                        className="flex size-8 cursor-pointer items-center justify-center rounded-xl border border-border/80 bg-surface-2/75 text-muted-foreground transition hover:border-primary/45 hover:text-foreground"
                                        onClick={() => setPromptDialogOpen(true)}
                                        aria-label="灵感模板"
                                    >
                                        <BookOpen className="size-3.5" />
                                    </button>
                                </Tooltip>
                                <Tooltip title="我的素材">
                                    <button
                                        type="button"
                                        className="flex size-8 cursor-pointer items-center justify-center rounded-xl border border-border/80 bg-surface-2/75 text-muted-foreground transition hover:border-primary/45 hover:text-foreground"
                                        onClick={() => setAssetPickerOpen(true)}
                                        aria-label="我的素材"
                                    >
                                        <FolderPlus className="size-3.5" />
                                    </button>
                                </Tooltip>
                            </div>

                            <button
                                type="button"
                                disabled={!canGenerate || running}
                                onClick={() => void generate()}
                                className="studio-gradient-btn inline-flex h-9 shrink-0 cursor-pointer items-center justify-center gap-2 rounded-xl px-5 transition disabled:cursor-not-allowed disabled:opacity-45"
                            >
                                {running ? <LoaderCircle className="size-4 animate-spin" /> : <Sparkles className="size-4" />}
                                <span className="text-xs font-semibold leading-none text-white">{running ? "生成中" : "开始生成"}</span>
                                {creditQuote.matched ? (
                                    <span className="inline-flex items-center gap-0.5 rounded-full bg-white/18 px-2 py-0.5 font-mono text-[11px] font-medium leading-none tabular-nums text-white">
                                        <CreditSymbol />
                                        {creditQuote.credits.toLocaleString()}
                                    </span>
                                ) : null}
                            </button>
                        </div>
                    </div>
                </div>
            </div>

            <aside className={`hidden shrink-0 flex-col border-l border-border/65 bg-sidebar/88 transition-[width] duration-200 lg:flex ${historyExpanded ? "w-[304px] xl:w-[340px]" : "w-[52px] items-center py-3"}`}>
                {historyExpanded ? (
                    <>
                        <div className="flex h-13 shrink-0 items-center justify-between gap-2 border-b border-border/50 px-3.5">
                            <div className="flex min-w-0 items-center gap-2">
                                <History className="size-4 shrink-0 text-primary" />
                                <span className="truncate text-[13px] font-semibold tracking-[-0.01em] text-foreground">生成记录</span>
                                <span className="rounded-full bg-surface-2 px-2 py-0.5 font-mono text-[10.5px] leading-none tabular-nums text-muted-foreground">{logs.length}</span>
                            </div>
                            <div className="flex shrink-0 items-center gap-1">
                                <button
                                    type="button"
                                    onClick={() => setLogsOpen(true)}
                                    className="inline-flex h-7 cursor-pointer items-center gap-1 rounded-lg px-2 text-muted-foreground transition hover:bg-surface-2 hover:text-foreground"
                                    title="批量管理记录"
                                >
                                    <CheckSquare className="size-3.5" />
                                    <span className="text-[11.5px] font-medium leading-none">管理</span>
                                </button>
                                <button
                                    type="button"
                                    onClick={() => setHistoryExpanded(false)}
                                    className="inline-flex h-7 cursor-pointer items-center gap-1 rounded-lg px-2 text-muted-foreground transition hover:bg-surface-2 hover:text-foreground"
                                    title="收起生成记录"
                                >
                                    <PanelRightClose className="size-3.5" />
                                    <span className="text-[11.5px] font-medium leading-none">收起</span>
                                </button>
                            </div>
                        </div>

                        <div className="thin-scrollbar flex min-h-0 flex-1 flex-col gap-2.5 overflow-y-auto p-3">
                            {logs.map((log) => {
                                const active = previewLog?.id === log.id;
                                const thumbs = log.thumbnails.filter(Boolean).slice(0, 4);
                                return (
                                    <button
                                        key={log.id}
                                        type="button"
                                        onClick={() => void previewGenerationLog(log)}
                                        className={`group flex w-full shrink-0 cursor-pointer items-stretch gap-3 rounded-2xl border p-2.5 text-left transition ${
                                            active ? "border-primary/65 bg-accent-soft/75 shadow-[0_0_24px_-8px_rgba(139,92,246,0.5)]" : "border-border/75 bg-card/75 hover:border-primary/40 hover:bg-card"
                                        }`}
                                    >
                                        <div className="relative size-[72px] shrink-0 overflow-hidden rounded-xl border border-border/70 bg-surface-2">
                                            {thumbs.length >= 2 ? (
                                                <div className={`grid size-full gap-[1px] bg-background/80 ${thumbs.length > 2 ? "grid-cols-2 grid-rows-2" : "grid-cols-2"}`}>
                                                    {thumbs.map((src, idx) => (
                                                        <img key={`${log.id}-t-${idx}`} src={src} alt="" loading="lazy" decoding="async" className="size-full object-cover" />
                                                    ))}
                                                </div>
                                            ) : thumbs[0] ? (
                                                <img src={thumbs[0]} alt={log.title} loading="lazy" decoding="async" className="size-full object-cover transition duration-300 group-hover:scale-105" />
                                            ) : (
                                                <span className="flex size-full items-center justify-center text-muted-foreground">
                                                    {log.status === "生成中" ? <LoaderCircle className="size-5 animate-spin text-primary" /> : <ImagePlus className="size-5 opacity-70" />}
                                                </span>
                                            )}
                                            {log.imageCount > 1 ? <span className="absolute bottom-1 right-1 rounded-md bg-black/75 px-1.5 py-0.5 font-mono text-[10px] font-medium leading-none text-white backdrop-blur-sm">×{log.imageCount}</span> : null}
                                        </div>

                                        <div className="flex min-w-0 flex-1 flex-col justify-between py-0.5">
                                            <span className="line-clamp-2 text-[12.5px] font-medium leading-[1.4] text-foreground">{log.prompt || log.title}</span>
                                            <div className="mt-2 flex flex-wrap items-center gap-x-2 gap-y-1">
                                                {log.status === "生成中" ? (
                                                    <span className="inline-flex items-center gap-1 rounded-full bg-primary/15 px-2 py-0.5 text-[10.5px] font-medium leading-none text-primary">
                                                        <LoaderCircle className="size-2.5 animate-spin" />
                                                        <span>
                                                            生成中 {log.successCount + log.failCount}/{log.imageCount}
                                                        </span>
                                                    </span>
                                                ) : log.failCount > 0 && log.successCount === 0 ? (
                                                    <span className="rounded-full bg-destructive/15 px-2 py-0.5 text-[10.5px] font-medium leading-none text-destructive">失败</span>
                                                ) : (
                                                    <span className="font-mono text-[10.5px] leading-none text-muted-foreground">{log.imageCount} 张</span>
                                                )}
                                                <span className="truncate font-mono text-[10.5px] leading-none tabular-nums text-muted-foreground/80">{log.time.replace(/^\d{4}\//, "")}</span>
                                            </div>
                                        </div>
                                    </button>
                                );
                            })}
                            {!logs.length ? (
                                <div className="flex flex-1 flex-col items-center justify-center rounded-2xl border border-dashed border-border/80 p-6 text-center">
                                    <History className="size-5 text-muted-foreground/60" />
                                    <span className="mt-2 text-xs font-medium text-muted-foreground">暂无生成记录</span>
                                    <span className="mt-1 text-[11px] text-muted-foreground/75">生成完成后作品会自动归档于此</span>
                                </div>
                            ) : null}
                        </div>
                    </>
                ) : (
                    <div className="flex flex-col items-center gap-2.5 px-1.5">
                        <button
                            type="button"
                            onClick={() => setHistoryExpanded(true)}
                            className="flex w-10 cursor-pointer flex-col items-center gap-1.5 rounded-2xl border border-primary/35 bg-accent-soft/80 px-1 py-3 text-primary transition hover:bg-primary hover:text-white"
                            title="展开生成记录"
                        >
                            <PanelRightOpen className="size-4 shrink-0" />
                            <span className="text-[11px] font-semibold leading-tight tracking-widest [writing-mode:vertical-rl]">展开记录</span>
                            <span className="rounded-full bg-background/80 px-1.5 py-0.5 font-mono text-[10px] leading-none tabular-nums text-foreground">{logs.length}</span>
                        </button>
                    </div>
                )}
            </aside>

            <input
                ref={fileInputRef}
                type="file"
                accept="image/*"
                multiple
                className="hidden"
                onChange={(event) => {
                    void addReferences(event.target.files);
                    event.target.value = "";
                }}
            />
            <Drawer title="生成记录" placement="right" size="default" open={logsOpen} onClose={() => setLogsOpen(false)}>
                <LogPanel
                    logs={logs}
                    selectedLogIds={selectedLogIds}
                    activeLogId={previewLog?.id}
                    onSelectedLogIdsChange={setSelectedLogIds}
                    onCreateSession={createSession}
                    onDeleteSelected={() => setDeleteConfirmOpen(true)}
                    onPreviewLog={(log) => void previewGenerationLog(log)}
                />
            </Drawer>
            <PromptSelectDialog open={promptDialogOpen} onOpenChange={setPromptDialogOpen} onSelect={setPrompt} />
            <AssetPickerModal open={assetPickerOpen} defaultTab="my-assets" onInsert={(payload) => void insertPickedAsset(payload)} onClose={() => setAssetPickerOpen(false)} />
            <Modal title="删除生成记录" open={deleteConfirmOpen} onCancel={() => setDeleteConfirmOpen(false)} onOk={deleteSelectedLogs} okText="删除" okButtonProps={{ danger: true }} cancelText="取消">
                确定删除选中的 {selectedLogIds.length} 条生成记录吗？
            </Modal>
        </div>
    );
}

function ResultImageCard({
    image,
    index,
    canEdit,
    onEdit,
    onDownload,
    onSaveAsset,
}: {
    image: GeneratedImage;
    index: number;
    canEdit: boolean;
    onEdit: (image: GeneratedImage, index: number) => void;
    onDownload: (image: GeneratedImage, index: number) => void;
    onSaveAsset: (image: GeneratedImage, index: number) => void;
}) {
    const previewSrc = resolveImageVariantUrl(image.storageKey, image.dataUrl, "preview");
    const [imageReady, setImageReady] = useState(false);

    useEffect(() => {
        setImageReady(false);
    }, [previewSrc]);

    return (
        <div className="group relative aspect-square overflow-hidden rounded-2xl border border-border/70 bg-surface-2 transition duration-300 hover:border-primary/45 hover:shadow-[var(--shadow-gallery)]">
            {!imageReady ? (
                <div className="absolute inset-0 z-10 flex flex-col items-center justify-center gap-2 bg-surface-2 text-sm text-muted-foreground">
                    <div
                        className="pointer-events-none absolute inset-0 opacity-65"
                        style={{
                            backgroundImage: "radial-gradient(circle, rgba(139, 92, 246, 0.3) 1.3px, transparent 1.5px)",
                            backgroundSize: "16px 16px",
                        }}
                    />
                    <LoaderCircle className="relative size-6 animate-spin text-primary" />
                    <span className="relative">加载中</span>
                </div>
            ) : null}
            <Image
                src={previewSrc}
                preview={imageReady ? { src: image.dataUrl } : false}
                alt={`生成结果 ${index + 1}`}
                loading="lazy"
                decoding="async"
                onLoad={() => setImageReady(true)}
                onError={() => setImageReady(true)}
                className={`aspect-square object-cover transition-opacity ${imageReady ? "opacity-100" : "opacity-0"}`}
            />
            {imageReady ? (
                <>
                    <div className="pointer-events-none absolute left-3 top-3 rounded-full bg-black/55 px-2.5 py-1 font-mono text-[10px] text-white/90 opacity-0 backdrop-blur-md transition group-hover:opacity-100">
                        {image.width}×{image.height} · {formatBytes(image.bytes)} · {formatDuration(image.durationMs)}
                    </div>
                    <div className="absolute bottom-3 right-3 z-10 flex items-center gap-1.5 opacity-95 transition sm:opacity-0 sm:group-hover:opacity-100">
                        <Tooltip title="下载原图">
                            <button
                                type="button"
                                onClick={() => onDownload(image, index)}
                                className="flex size-8 cursor-pointer items-center justify-center rounded-full border border-white/15 bg-black/60 text-white backdrop-blur-md transition hover:border-primary hover:bg-primary"
                                aria-label="下载"
                            >
                                <Download className="size-3.5" />
                            </button>
                        </Tooltip>
                        {canEdit ? (
                            <Tooltip title="加入参考图">
                                <button
                                    type="button"
                                    onClick={() => void onEdit(image, index)}
                                    className="flex size-8 cursor-pointer items-center justify-center rounded-full border border-white/15 bg-black/60 text-white backdrop-blur-md transition hover:border-primary hover:bg-primary"
                                    aria-label="加入参考图"
                                >
                                    <PenLine className="size-3.5" />
                                </button>
                            </Tooltip>
                        ) : null}
                        <Tooltip title="添加到素材">
                            <button
                                type="button"
                                onClick={() => void onSaveAsset(image, index)}
                                className="flex size-8 cursor-pointer items-center justify-center rounded-full border border-white/15 bg-black/60 text-white backdrop-blur-md transition hover:border-primary hover:bg-primary"
                                aria-label="添加到素材"
                            >
                                <FolderPlus className="size-3.5" />
                            </button>
                        </Tooltip>
                    </div>
                </>
            ) : null}
        </div>
    );
}

function PendingImageCard() {
    return (
        <div className="relative aspect-square overflow-hidden rounded-2xl border border-primary/25 bg-card/80">
            <div
                className="absolute inset-0 opacity-65"
                style={{
                    backgroundImage: "radial-gradient(circle, rgba(139, 92, 246, 0.3) 1.3px, transparent 1.5px)",
                    backgroundSize: "16px 16px",
                }}
            />
            <div className="pointer-events-none absolute inset-0 bg-[radial-gradient(circle_at_50%_45%,rgba(139,92,246,0.16),transparent_65%)]" />
            <div className="absolute inset-0 flex flex-col items-center justify-center gap-2.5 text-sm text-muted-foreground">
                <LoaderCircle className="size-6 animate-spin text-primary" />
                <span className="font-medium">正在绘制画面...</span>
            </div>
        </div>
    );
}

function FailedImageCard({ error, onRetry }: { error: string; onRetry: () => void }) {
    return (
        <div className="overflow-hidden rounded-2xl border border-destructive/30 bg-destructive/5">
            <div className="flex aspect-square flex-col items-center justify-center gap-3 p-5 text-center">
                <div className="text-sm font-semibold text-destructive">生成失败</div>
                <Typography.Paragraph ellipsis={{ rows: 4 }} className="!mb-0 !text-xs !text-destructive/80">
                    {error}
                </Typography.Paragraph>
            </div>
            <div className="flex justify-end border-t border-destructive/20 p-3">
                <Button size="small" danger onClick={onRetry}>
                    重试
                </Button>
            </div>
        </div>
    );
}

function updateResultAt(results: GenerationResult[], index: number, next: Partial<GenerationResult>) {
    return results.map((item, itemIndex) => (itemIndex === index ? { ...item, ...next } : item));
}

function LogPanel({
    logs,
    selectedLogIds,
    activeLogId,
    onSelectedLogIdsChange,
    onCreateSession,
    onDeleteSelected,
    onPreviewLog,
}: {
    logs: GenerationLog[];
    selectedLogIds: string[];
    activeLogId?: string;
    onSelectedLogIdsChange: (ids: string[]) => void;
    onCreateSession: () => void;
    onDeleteSelected: () => void;
    onPreviewLog: (log: GenerationLog) => void;
}) {
    const allSelected = Boolean(logs.length) && selectedLogIds.length === logs.length;
    const toggleAll = () => onSelectedLogIdsChange(allSelected ? [] : logs.map((log) => log.id));

    return (
        <>
            <div className="mb-3 flex items-center justify-between gap-3">
                <div className="flex flex-wrap gap-2">
                    <Button size="small" icon={<Plus className="size-3.5" />} onClick={onCreateSession}>
                        新建
                    </Button>
                    <Button size="small" icon={<CheckSquare className="size-3.5" />} disabled={!logs.length} onClick={toggleAll}>
                        {allSelected ? "取消" : "全选"}
                    </Button>
                    <Button size="small" danger icon={<Trash2 className="size-3.5" />} disabled={!selectedLogIds.length} onClick={onDeleteSelected}>
                        删除
                    </Button>
                </div>
                <span className="font-mono text-xs tabular-nums text-muted-foreground">{logs.length} 条</span>
            </div>
            <div className="flex flex-col gap-1.5">
                {logs.map((log) => (
                    <LogCard
                        key={log.id}
                        log={log}
                        selected={selectedLogIds.includes(log.id)}
                        active={activeLogId === log.id}
                        onSelectedChange={(checked) => onSelectedLogIdsChange(checked ? [...selectedLogIds, log.id] : selectedLogIds.filter((id) => id !== log.id))}
                        onClick={() => onPreviewLog(log)}
                    />
                ))}
                {!logs.length ? <div className="flex min-h-48 items-center justify-center rounded-xl border border-dashed border-border-strong text-center text-sm text-muted-foreground">暂无生成记录</div> : null}
            </div>
        </>
    );
}

function LogCard({ log, selected, active, onSelectedChange, onClick }: { log: GenerationLog; selected: boolean; active: boolean; onSelectedChange: (checked: boolean) => void; onClick: () => void }) {
    const thumbnails = (log.thumbnails || []).filter(Boolean).slice(0, 4);

    return (
        <button type="button" className={`block w-full cursor-pointer rounded-xl border px-2.5 py-2.5 text-left transition ${active ? "border-primary/40 bg-accent-soft text-foreground" : "border-transparent hover:bg-muted/70"}`} onClick={onClick}>
            <div className="grid grid-cols-[minmax(128px,1fr)_auto] gap-2">
                <div className="grid min-w-0 grid-cols-[auto_minmax(0,1fr)] items-start gap-2">
                    <Checkbox className="mt-0.5" checked={selected} onClick={(event) => event.stopPropagation()} onChange={(event) => onSelectedChange(event.target.checked)} />
                    <div className="min-w-0">
                        <div className="truncate text-sm font-semibold leading-5">{log.title}</div>
                        {thumbnails.length ? (
                            <div className="mt-2 flex gap-1 overflow-hidden">
                                {thumbnails.map((image, index) => (
                                    <img key={`${log.id}-${index}`} src={image} alt="" loading="lazy" decoding="async" className="size-8 shrink-0 rounded-md object-cover" />
                                ))}
                            </div>
                        ) : null}
                    </div>
                </div>
                <div className="grid justify-items-end gap-1.5">
                    {log.status === "生成中" ? (
                        <Tag icon={<LoaderCircle className="size-3 animate-spin" />} className="m-0 flex h-6 items-center rounded-md px-1.5 text-xs leading-none" color="processing">
                            生成中 {log.successCount + log.failCount}/{log.imageCount}
                        </Tag>
                    ) : (
                        <div className="flex gap-1">
                            <Tag className="m-0 flex h-6 items-center rounded-md px-1.5 text-xs leading-none" color="green">
                                成功 {log.successCount ?? log.imageCount}
                            </Tag>
                            {log.failCount ? (
                                <Tag className="m-0 flex h-6 items-center rounded-md px-1.5 text-xs leading-none" color="red">
                                    失败 {log.failCount}
                                </Tag>
                            ) : null}
                        </div>
                    )}
                    <div className="flex flex-wrap justify-end gap-1">
                        <Tag className="m-0 flex h-6 items-center rounded-md px-1.5 text-xs leading-none">{log.imageCount} 张</Tag>
                        <Tag className="m-0 flex h-6 items-center rounded-md px-1.5 text-xs leading-none" color="purple">
                            {formatDuration(log.durationMs)}
                        </Tag>
                    </div>
                    <div className="text-[11px] text-muted-foreground">{log.time}</div>
                </div>
            </div>
        </button>
    );
}

async function readStoredLogs(ownerId: string) {
    if (typeof window === "undefined") return [];
    try {
        const values = await readWorkbenchGenerationRecords<GenerationLog>(ownerId, "image");
        const logs = await Promise.all(values.map(normalizeLog));
        return logs.sort((a, b) => (b.createdAt || 0) - (a.createdAt || 0));
    } catch {
        return [];
    }
}

async function normalizeLog(log: Partial<GenerationLog>): Promise<GenerationLog> {
    const references = await Promise.all(
        (log.references || []).map(async (item) => ({
            ...item,
            dataUrl: await resolveImageUrl(item.storageKey, item.dataUrl),
        })),
    );
    const images = await Promise.all(
        (log.images || []).map(async (item) => ({
            ...item,
            dataUrl: await resolveImageUrl(item.storageKey, item.dataUrl),
        })),
    );
    const config = normalizeLogConfig(log);
    return {
        id: log.id || nanoid(),
        ownerId: log.ownerId || "guest",
        createdAt: log.createdAt || Date.now(),
        title: log.title || log.model || "未命名",
        prompt: log.prompt || log.title || "",
        time: log.time || new Date().toLocaleString("zh-CN", { hour12: false }),
        model: log.model || config.imageModel || "",
        config,
        references,
        durationMs: log.durationMs || 0,
        successCount: log.successCount ?? log.imageCount ?? 0,
        failCount: log.failCount || 0,
        imageCount: log.imageCount || log.successCount || 0,
        size: log.size || config.size || "",
        quality: log.quality || config.quality || "",
        status: log.status || "成功",
        images,
        thumbnails: images.map((image) => resolveImageVariantUrl(image.storageKey, image.dataUrl, "thumb")).filter(Boolean),
        requestIds: log.requestIds || [],
        completedRequestIds: log.completedRequestIds || [],
        failedRequestIds: log.failedRequestIds || [],
    };
}

function serializeLog(log: GenerationLog): GenerationLog {
    return {
        ...log,
        references: log.references.map((item) => ({ ...item, dataUrl: item.storageKey ? "" : item.dataUrl })),
        images: log.images.map((image) => ({ ...image, dataUrl: image.storageKey ? "" : image.dataUrl })),
        thumbnails: [],
    };
}

function normalizeLogConfig(log: Partial<GenerationLog>): GenerationLogConfig {
    return {
        model: log.config?.model || log.model || "",
        imageModel: log.config?.imageModel || log.model || "",
        quality: log.config?.quality || log.quality || "",
        size: log.config?.size || log.size || "",
        count: log.config?.count || String(log.imageCount || log.successCount || 1),
    };
}

function moveListItem<T>(items: T[], index: number, offset: number) {
    const targetIndex = index + offset;
    if (targetIndex < 0 || targetIndex >= items.length) return items;
    const next = [...items];
    [next[index], next[targetIndex]] = [next[targetIndex], next[index]];
    return next;
}

function ReferenceOrderButtons({ index, total, onMove }: { index: number; total: number; onMove: (offset: number) => void }) {
    if (total <= 1) return null;
    return (
        <div className="absolute inset-x-0.5 bottom-0.5 hidden justify-between group-hover:flex">
            <Button size="small" className="!h-5 !w-5 !min-w-5 !rounded-full !bg-white/90 !p-0 !shadow-sm" icon={<ArrowLeft className="size-2.5" />} disabled={index <= 0} onClick={() => onMove(-1)} />
            <Button size="small" className="!h-5 !w-5 !min-w-5 !rounded-full !bg-white/90 !p-0 !shadow-sm" icon={<ArrowRight className="size-2.5" />} disabled={index >= total - 1} onClick={() => onMove(1)} />
        </div>
    );
}

function buildLog({
    ownerId,
    prompt,
    model,
    config,
    references,
    durationMs,
    successCount,
    failCount,
    status,
    images,
    requestIds,
}: {
    ownerId: string;
    prompt: string;
    model: string;
    config: GenerationLogConfig;
    references: ReferenceImage[];
    durationMs: number;
    successCount: number;
    failCount: number;
    status: GenerationLog["status"];
    images: GeneratedImage[];
    requestIds: string[];
}): GenerationLog {
    const logConfig = {
        model: config.model,
        imageModel: config.imageModel,
        quality: config.quality,
        size: config.size,
        count: config.count,
    };
    return {
        id: nanoid(),
        ownerId,
        createdAt: Date.now(),
        title: prompt.slice(0, 12) || "未命名",
        prompt,
        time: new Date().toLocaleString("zh-CN", { hour12: false }),
        model,
        config: logConfig,
        references,
        durationMs,
        successCount,
        failCount,
        imageCount: Number(logConfig.count) || successCount,
        size: logConfig.size,
        quality: logConfig.quality,
        status,
        images,
        thumbnails: images.map((image) => image.dataUrl).filter(Boolean),
        requestIds,
        completedRequestIds: [],
        failedRequestIds: [],
    };
}
