"use client";

import { ArrowLeft, ArrowRight, BookOpen, CheckSquare, ClipboardPaste, Download, Film, FolderPlus, History, LoaderCircle, Music2, PanelRightClose, PanelRightOpen, Plus, Sparkles, Trash2, Upload, VideoIcon } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { App, Button, Checkbox, Drawer, Modal, Tag, Tooltip, Typography } from "antd";
import { nanoid } from "nanoid";

import { AssetPickerModal, type InsertAssetPayload } from "@/app/(user)/canvas/components/asset-picker-modal";
import { CanvasVideoSettingsPopover } from "@/app/(user)/canvas/components/canvas-video-settings-popover";
import { flushActiveWorkspaceChanges } from "@/components/layout/workspace-provider";
import { ModelPicker } from "@/components/model-picker";
import { PromptSelectDialog } from "@/components/prompts/prompt-select-dialog";
import { normalizeVideoResolutionValue } from "@/components/video-settings-panel";
import { CreditSymbol, requestCreditQuote } from "@/constant/credits";
import { formatBytes, formatDuration } from "@/lib/image-utils";
import { resolveVideoPricingSettings, videoOutputSize } from "@/lib/video-format";
import { useOpenMedia } from "@/hooks/use-open-media";
import { videoKeyframeLabel, videoReferenceCapabilities, videoReferenceLabel, VIDEO_REFERENCE_LIMITS } from "@/lib/video-reference";
import { resolveMediaUrl, uploadMediaFile } from "@/services/file-storage";
import { deleteStoredGenerationRecord, GENERATION_HISTORY_CHANGED_EVENT, readWorkbenchGenerationRecords, saveGenerationRecord, type GenerationRecordStatus } from "@/services/generation-history";
import { resolveImageUrl, resolveImageVariantUrl, uploadImage } from "@/services/image-storage";
import { workspaceOwnerId } from "@/services/workspace-changes";
import { requestVideoGeneration, storeGeneratedVideo } from "@/services/api/video";
import { useAssetStore } from "@/stores/use-asset-store";
import { useConfigStore, useEffectiveConfig, type AiConfig } from "@/stores/use-config-store";
import { useUserStore } from "@/stores/use-user-store";
import { usePricingStore } from "@/stores/use-pricing-store";
import type { ReferenceImage } from "@/types/image";
import type { ReferenceAudio, ReferenceVideo } from "@/types/media";

type GeneratedVideo = {
    id: string;
    url: string;
    storageKey: string;
    durationMs: number;
    width: number;
    height: number;
    bytes: number;
    mimeType: string;
};

type GenerationResult = {
    id: string;
    status: "pending" | "success" | "failed";
    video?: GeneratedVideo;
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
    keyframes: ReferenceImage[];
    videoReferences: ReferenceVideo[];
    audioReferences: ReferenceAudio[];
    durationMs: number;
    size: string;
    resolution: string;
    seconds: string;
    status: GenerationRecordStatus;
    video?: GeneratedVideo;
    error?: string;
    requestId: string;
};

type GenerationLogConfig = Pick<AiConfig, "model" | "videoModel" | "size" | "vquality" | "videoSeconds" | "videoGenerateAudio" | "videoWatermark">;

const videoDirectorPresets = [
    {
        id: "cyber-chase",
        camera: "低机位跟拍",
        title: "赛博雨夜疾驰",
        thumb: "/video-bento-cover.jpg",
        prompt: "低机位电影跟拍镜头，雨夜霓虹街道上流线型黑色跑车疾驰而过，潮湿柏油路面反射紫蓝霓虹光轨，水花飞溅慢动作，电影宽银幕景深与体积雾氛围。",
    },
    {
        id: "starry-drone",
        camera: "航拍缓推",
        title: "紫夜星海倒影",
        thumb: "/home-gallery/home-v3-23.webp",
        prompt: "史诗感无人机缓慢推进航拍，深邃紫靛蓝银河星空在静谧镜面湖泊中微微荡漾，远山薄雾轻柔流动，星光闪烁，电影级自然延时运镜。",
    },
    {
        id: "concrete-pan",
        camera: "平稳横移",
        title: "清水建筑光影",
        thumb: "/home-gallery/home-v3-26.webp",
        prompt: "极简建筑大师风格，摄影机平稳缓慢横移穿过清水混凝土几何走廊，午后金色阳光随时间推移在墙面投射出利落光影渐变，空气微尘轻浮。",
    },
    {
        id: "editorial-closeup",
        camera: "慢动作特写",
        title: "高定电影人像",
        thumb: "/home-gallery/editorial-portrait.jpg",
        prompt: "85mm 电影定焦特写缓慢推近，极简黑衣时尚人物在深色影棚侧逆光中微微转眸，发丝与布料随微风轻柔拂动，胶片质感浅景深。",
    },
] as const;

function resultsFromLog(log: GenerationLog): GenerationResult[] {
    if (log.video) return [{ id: log.video.id, status: "success", video: log.video }];
    if (log.status === "生成中") return [{ id: log.id, status: "pending" }];
    return [{ id: log.id, status: "failed", error: log.error || "生成失败" }];
}

export default function VideoPage() {
    const { message } = App.useApp();
    const openMedia = useOpenMedia();
    const fileInputRef = useRef<HTMLInputElement>(null);
    const uploadTarget = useRef<"references" | "keyframes">("references");
    const managedModels = useConfigStore((state) => state.publicSettings?.modelChannel.models);
    const effectiveConfig = useEffectiveConfig();
    const updateConfig = useConfigStore((state) => state.updateConfig);
    const isAiConfigReady = useConfigStore((state) => state.isAiConfigReady);
    const openConfigDialog = useConfigStore((state) => state.openConfigDialog);
    const pricingRules = useConfigStore((state) => state.publicSettings?.modelChannel.pricingRules);
    const groupRatios = useConfigStore((state) => state.publicSettings?.modelChannel.groupRatios);
    const fileMaxAgeDays = useConfigStore((state) => state.publicSettings?.fileMaxAgeDays || 0);
    const addAsset = useAssetStore((state) => state.addAsset);
    const userGroup = useUserStore((state) => state.user?.group || "default");
    const specPricing = usePricingStore((state) => state.specPricing);
    const currentGroupRatio = usePricingStore((state) => state.groupRatio);
    const historyOwnerId = useUserStore((state) => (state.user ? workspaceOwnerId(state.user.id, state.user.organizationId) : "guest"));
    const [prompt, setPrompt] = useState("");
    const [references, setReferences] = useState<ReferenceImage[]>([]);
    const [keyframes, setKeyframes] = useState<ReferenceImage[]>([]);
    const [uploading, setUploading] = useState(false);
    const [videoReferences, setVideoReferences] = useState<ReferenceVideo[]>([]);
    const [audioReferences, setAudioReferences] = useState<ReferenceAudio[]>([]);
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

    const model = effectiveConfig.videoModel || effectiveConfig.model;
    const modelDefinition = managedModels?.find((item) => item.id === model);
    const videoSettings = resolveVideoPricingSettings(effectiveConfig, modelDefinition, model, pricingRules);
    const referenceCapabilities = videoReferenceCapabilities(model, managedModels);
    const imageReferenceLimit = referenceCapabilities.maxImages;
    const supportsKeyframes = referenceCapabilities.referenceMode === "mixed";
    const imageCount = references.length + keyframes.length;
    const hasAnyReference = Boolean(keyframes.length || references.length || videoReferences.length || audioReferences.length);
    const supportsAnyMediaReference = referenceCapabilities.image || referenceCapabilities.video || referenceCapabilities.audio;
    const referenceAccept = [referenceCapabilities.image ? "image/*" : "", referenceCapabilities.video ? "video/mp4,video/quicktime" : "", referenceCapabilities.audio ? "audio/mpeg,audio/wav,audio/x-wav,.mp3,.wav" : ""].filter(Boolean).join(",");
    const canGenerate = Boolean(prompt.trim()) && !uploading;
    const creditQuote = requestCreditQuote({
        pricingRules,
        specPricing,
        currentGroupRatio,
        groupRatios,
        userGroup,
        model,
        modality: "video",
        operation: "generation",
        unit: "second",
        count: videoSettings.seconds,
        size: videoSettings.ratio,
        resolution: videoSettings.resolution,
    });

    const popoverConfig: AiConfig = {
        ...effectiveConfig,
        model,
        videoModel: model,
        size: videoSettings.ratio,
        vquality: videoSettings.resolution,
        videoSeconds: String(videoSettings.seconds),
    };

    useEffect(() => {
        const promptParam = new URLSearchParams(window.location.search).get("prompt");
        if (promptParam) setPrompt(promptParam);
    }, []);

    useEffect(() => {
        if (!running || !startedAt) return;
        const timer = window.setInterval(() => setElapsedMs(performance.now() - startedAt), 1000);
        return () => window.clearInterval(timer);
    }, [running, startedAt]);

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

    useEffect(() => {
        setReferences((current) => current.slice(0, Math.max(0, imageReferenceLimit - (supportsKeyframes ? keyframes.length : 0))));
        if (!supportsKeyframes && keyframes.length) setKeyframes([]);
        else if (keyframes.length > imageReferenceLimit) setKeyframes((current) => current.slice(0, imageReferenceLimit));
        setVideoReferences((current) => current.slice(0, referenceCapabilities.maxVideos));
        setAudioReferences((current) => current.slice(0, referenceCapabilities.maxAudios));
    }, [imageReferenceLimit, referenceCapabilities.maxAudios, referenceCapabilities.maxVideos, supportsKeyframes, keyframes.length]);

    const addReferences = async (files?: FileList | File[] | null, target = "references") => {
        if (uploading) return;
        setUploading(true);
        try {
            const selectedFiles = Array.from(files || []).filter((file) => target !== "keyframes" || file.type.startsWith("image/"));
            const unsupported = selectedFiles.filter((file) =>
                file.type.startsWith("image/") ? !referenceCapabilities.image : file.type.startsWith("video/") ? !referenceCapabilities.video : isSupportedAudioFile(file) ? !referenceCapabilities.audio : true,
            );
            if (unsupported.length) message.warning("已忽略当前模型不支持的参考素材");
            let remainingMedia = referenceCapabilities.maxMedia > 0 ? Math.max(0, referenceCapabilities.maxMedia - imageCount - videoReferences.length - audioReferences.length) : Number.POSITIVE_INFINITY;
            const imageFiles = referenceCapabilities.image
                ? selectedFiles.filter((file) => file.type.startsWith("image/") && file.size <= VIDEO_REFERENCE_LIMITS.imageMaxBytes).slice(0, Math.min(Math.max(0, imageReferenceLimit - imageCount), remainingMedia))
                : [];
            remainingMedia -= imageFiles.length;
            const videoFiles = referenceCapabilities.video
                ? selectedFiles.filter((file) => file.type.startsWith("video/") && file.size <= VIDEO_REFERENCE_LIMITS.videoMaxBytes).slice(0, Math.min(Math.max(0, referenceCapabilities.maxVideos - videoReferences.length), remainingMedia))
                : [];
            remainingMedia -= videoFiles.length;
            const audioFiles = referenceCapabilities.audio
                ? selectedFiles.filter((file) => isSupportedAudioFile(file) && file.size <= VIDEO_REFERENCE_LIMITS.audioMaxBytes).slice(0, Math.min(Math.max(0, referenceCapabilities.maxAudios - audioReferences.length), remainingMedia))
                : [];
            if (referenceCapabilities.image && selectedFiles.some((file) => file.type.startsWith("image/") && file.size > VIDEO_REFERENCE_LIMITS.imageMaxBytes)) message.warning("已忽略超过 20MB 的参考图");
            if (referenceCapabilities.video && selectedFiles.some((file) => file.type.startsWith("video/") && file.size > VIDEO_REFERENCE_LIMITS.videoMaxBytes)) message.warning("已忽略超过 200MB 的参考视频");
            if (referenceCapabilities.audio && selectedFiles.some((file) => isSupportedAudioFile(file) && file.size > VIDEO_REFERENCE_LIMITS.audioMaxBytes)) message.warning("已忽略超过 50MB 的参考音频");
            const nextReferences = await Promise.all(
                imageFiles.map(async (file) => {
                    const image = await uploadImage(file);
                    return { id: nanoid(), name: file.name, type: image.mimeType, dataUrl: image.url, storageKey: image.storageKey };
                }),
            );
            const nextVideoReferences = await Promise.all(
                videoFiles.map(async (file) => {
                    const video = await uploadMediaFile(file, "video-reference");
                    return { id: nanoid(), name: file.name, type: video.mimeType, url: video.url, storageKey: video.storageKey, bytes: video.bytes, width: video.width, height: video.height, durationMs: video.durationMs };
                }),
            );
            const nextAudioReferences = filterAudioReferencesByDuration(
                audioReferences,
                await Promise.all(
                    audioFiles.map(async (file) => {
                        const audio = await uploadMediaFile(file, "audio-reference");
                        return { id: nanoid(), name: file.name, type: audio.mimeType, url: audio.url, storageKey: audio.storageKey, durationMs: audio.durationMs };
                    }),
                ),
                message.warning,
            );
            if (target === "keyframes") setKeyframes((value) => [...value, ...nextReferences]);
            else setReferences((value) => [...value, ...nextReferences]);
            setVideoReferences((value) => [...value, ...nextVideoReferences].slice(0, referenceCapabilities.maxVideos));
            setAudioReferences((value) => [...value, ...nextAudioReferences].slice(0, referenceCapabilities.maxAudios));
        } catch (error) {
            message.error(error instanceof Error ? error.message : "素材上传失败");
        } finally {
            setUploading(false);
        }
    };

    const addReferencesFromClipboard = async (target: "references" | "keyframes") => {
        if (!referenceCapabilities.image) {
            message.warning("当前模型不支持参考图");
            return;
        }
        try {
            const items = await navigator.clipboard.read();
            const blobs = await Promise.all(items.flatMap((item) => item.types.filter((type) => type.startsWith("image/")).map((type) => item.getType(type))));
            if (!blobs.length) {
                message.error("剪切板里没有可读取的图片");
                return;
            }
            await addReferences(
                blobs.map((blob, index) => new File([blob], `clipboard-${index + 1}.png`, { type: blob.type })),
                target,
            );
        } catch {
            message.error("剪切板里没有可读取的图片");
        }
    };

    const handleVideoModelChange = (nextModel: string) => {
        const nextDefinition = managedModels?.find((item) => item.id === nextModel);
        const nextSettings = resolveVideoPricingSettings(effectiveConfig, nextDefinition, nextModel, pricingRules);
        updateConfig("videoModel", nextModel);
        updateConfig("size", nextSettings.ratio);
        updateConfig("vquality", nextSettings.resolution);
        updateConfig("videoSeconds", String(nextSettings.seconds));
    };

    const generate = async () => {
        const snapshot = buildRequestSnapshot();
        if (!snapshot) return;
        setElapsedMs(0);
        setRunning(true);
        setPreviewLog(null);
        setResults([{ id: nanoid(), status: "pending" }]);
        const batchStartedAt = performance.now();
        setStartedAt(batchStartedAt);
        const requestId = crypto.randomUUID();
        const pendingLog = buildLog({
            ownerId: historyOwnerId,
            prompt: snapshot.text,
            model,
            config: snapshot.config,
            references: snapshot.references,
            keyframes: snapshot.keyframes,
            videoReferences: snapshot.videoReferences,
            audioReferences: snapshot.audioReferences,
            durationMs: 0,
            status: "生成中",
            requestId,
        });
        try {
            await saveLog(pendingLog);
            await flushActiveWorkspaceChanges({ domains: ["generation_record"] });
            const stored = await storeGeneratedVideo(await requestVideoGeneration(snapshot.config, snapshot.text, snapshot.references, snapshot.videoReferences, snapshot.audioReferences, { idempotencyKey: requestId, keyframes: snapshot.keyframes }));
            const [outputWidth, outputHeight] = videoOutputSize(snapshot.config.vquality, snapshot.config.size).split("x").map(Number);
            const nextVideo: GeneratedVideo = {
                id: nanoid(),
                url: stored.url,
                storageKey: stored.storageKey,
                durationMs: performance.now() - batchStartedAt,
                width: stored.width || outputWidth,
                height: stored.height || outputHeight,
                bytes: stored.bytes,
                mimeType: stored.mimeType,
            };
            setResults([{ id: nextVideo.id, status: "success", video: nextVideo }]);
            await saveLog({ ...pendingLog, durationMs: nextVideo.durationMs, status: "成功", video: nextVideo });
            await flushActiveWorkspaceChanges().catch(() => {});
            message.success("视频已生成");
        } catch (error) {
            const errorMessage = error instanceof Error ? error.message : "生成失败";
            setResults([{ id: nanoid(), status: "failed", error: errorMessage }]);
            await saveLog({ ...pendingLog, durationMs: performance.now() - batchStartedAt, status: "失败", error: errorMessage });
            await flushActiveWorkspaceChanges().catch(() => {});
            message.error(errorMessage);
        } finally {
            setRunning(false);
        }
    };

    const buildRequestSnapshot = () => {
        const text = prompt.trim();
        if (!text) {
            message.error("请输入视频提示词");
            return null;
        }
        if (!isAiConfigReady(effectiveConfig, model)) {
            message.warning("请先完成配置");
            openConfigDialog(true);
            return null;
        }
        let remainingMedia = referenceCapabilities.maxMedia > 0 ? referenceCapabilities.maxMedia : Number.POSITIVE_INFINITY;
        const effectiveKeyframes = supportsKeyframes ? keyframes : [];
        remainingMedia -= effectiveKeyframes.length;
        const effectiveReferences = referenceCapabilities.image ? references.slice(0, Math.min(referenceCapabilities.maxImages, remainingMedia)) : [];
        remainingMedia -= effectiveReferences.length;
        const effectiveVideoReferences = referenceCapabilities.video ? videoReferences.slice(0, Math.min(referenceCapabilities.maxVideos, remainingMedia)) : [];
        remainingMedia -= effectiveVideoReferences.length;
        const effectiveAudioReferences = referenceCapabilities.audio ? audioReferences.slice(0, Math.min(referenceCapabilities.maxAudios, remainingMedia)) : [];
        return { text, config: buildVideoConfig(effectiveConfig, model, videoSettings), references: effectiveReferences, keyframes: effectiveKeyframes, videoReferences: effectiveVideoReferences, audioReferences: effectiveAudioReferences };
    };

    const retryResult = () => {
        void generate();
    };

    const downloadVideo = (video: GeneratedVideo) => {
        openMedia(video.url);
    };

    const saveResultToAssets = (video: GeneratedVideo) => {
        addAsset({
            kind: "video",
            title: "生成视频",
            coverUrl: "",
            tags: [],
            source: "AI 视频",
            data: { url: video.url, storageKey: video.storageKey, width: video.width, height: video.height, bytes: video.bytes, mimeType: video.mimeType },
            metadata: { source: "video-page", prompt },
        });
        message.success("已加入我的素材");
    };

    const insertPickedAsset = async (payload: InsertAssetPayload) => {
        if (payload.kind === "text") {
            setPrompt(payload.content);
        } else if (payload.kind === "image" && referenceCapabilities.image) {
            if (imageCount >= imageReferenceLimit || uploading) {
                message.warning(`关键帧和参考图合计最多 ${imageReferenceLimit} 张`);
                return;
            }
            const stored = await uploadImage(payload.dataUrl);
            setReferences((value) => [...value, { id: nanoid(), name: payload.title, type: stored.mimeType, dataUrl: stored.url, storageKey: stored.storageKey }].slice(0, imageReferenceLimit - keyframes.length));
        } else if (payload.kind === "video" && referenceCapabilities.video) {
            const hasRoom = referenceCapabilities.maxMedia === 0 || imageCount + videoReferences.length + audioReferences.length < referenceCapabilities.maxMedia;
            if (!hasRoom) {
                message.warning(`当前模型最多支持 ${referenceCapabilities.maxMedia} 个参考素材`);
                return;
            }
            setVideoReferences((value) => [...value, { id: nanoid(), name: payload.title, type: "video/mp4", url: payload.url, storageKey: payload.storageKey, width: payload.width, height: payload.height }].slice(0, referenceCapabilities.maxVideos));
        } else {
            message.warning("当前模型不支持该类型的参考素材");
        }
        setAssetPickerOpen(false);
    };

    const createSession = () => {
        setPrompt("");
        setReferences([]);
        setKeyframes([]);
        setVideoReferences([]);
        setAudioReferences([]);
        setResults([]);
        setElapsedMs(0);
        setStartedAt(0);
        setSelectedLogIds([]);
        setPreviewLog(null);
    };

    const deleteSelectedLogs = () => {
        void Promise.all(selectedLogIds.map((id) => deleteStoredGenerationRecord(historyOwnerId, "video", id))).then(refreshLogs);
        if (previewLog && selectedLogIds.includes(previewLog.id)) {
            setPreviewLog(null);
            setResults([]);
        }
        setSelectedLogIds([]);
        setDeleteConfirmOpen(false);
    };

    const saveLog = async (log: GenerationLog) => {
        await saveGenerationRecord(historyOwnerId, "video", serializeLog(log) as unknown as Record<string, unknown>);
        setLogs((current) => [log, ...current.filter((item) => item.id !== log.id)].sort((a, b) => b.createdAt - a.createdAt));
        setPreviewLog((current) => (current?.id === log.id ? log : current));
    };

    const refreshLogs = async () => setLogs(await readStoredLogs(historyOwnerId));

    const previewGenerationLog = (log: GenerationLog) => {
        setPreviewLog(log);
        setLogsOpen(false);
        setPrompt(log.prompt);
        setReferences(log.references || []);
        setKeyframes(log.keyframes || []);
        setVideoReferences(log.videoReferences || []);
        setAudioReferences(log.audioReferences || []);
        if (log.config.videoModel || log.model) updateConfig("videoModel", log.config.videoModel || log.model);
        if (log.config.size) updateConfig("size", log.config.size);
        if (log.config.vquality) updateConfig("vquality", log.config.vquality);
        if (log.config.videoSeconds) updateConfig("videoSeconds", log.config.videoSeconds);
        if (log.config.videoGenerateAudio) updateConfig("videoGenerateAudio", log.config.videoGenerateAudio);
        if (log.config.videoWatermark) updateConfig("videoWatermark", log.config.videoWatermark);
        setResults(resultsFromLog(log));
    };

    const triggerUpload = (target: "references" | "keyframes") => {
        uploadTarget.current = target;
        fileInputRef.current?.click();
    };

    const referenceUploadHint = [
        referenceCapabilities.image ? `图片(最多${imageReferenceLimit}张)` : "",
        referenceCapabilities.video ? `视频(最多${referenceCapabilities.maxVideos}个)` : "",
        referenceCapabilities.audio ? `音频(最多${referenceCapabilities.maxAudios}个)` : "",
    ]
        .filter(Boolean)
        .join(" / ");

    return (
        <div className="flex h-full min-h-0 overflow-hidden bg-background text-foreground">
            <div className="relative flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden">
                <div className="pointer-events-none absolute inset-x-0 top-0 h-56 bg-[radial-gradient(ellipse_65%_55%_at_50%_-20%,rgba(139,92,246,0.16),transparent_72%)] dark:bg-[radial-gradient(ellipse_65%_55%_at_50%_-20%,rgba(192,132,252,0.16),transparent_72%)]" />

                <header className="relative z-10 flex h-13 shrink-0 items-center justify-between gap-3 border-b border-border/50 bg-background/80 px-5 backdrop-blur-md lg:px-7">
                    <div className="flex min-w-0 items-center gap-3">
                        <h1 className="shrink-0 text-[16px] font-bold tracking-[-0.02em]">AI 视频</h1>
                        {model ? <span className="hidden truncate rounded-md bg-surface-2/90 px-2 py-0.5 font-mono text-[11px] text-muted-foreground sm:inline-flex">{modelDefinition?.name || model}</span> : null}
                        {previewLog ? (
                            <span className="hidden truncate rounded-full bg-accent-soft px-2.5 py-0.5 text-xs font-medium text-primary md:inline-flex">历史 · {previewLog.title}</span>
                        ) : fileMaxAgeDays ? (
                            <span className="hidden truncate text-xs text-muted-foreground lg:inline">视频保留 {fileMaxAgeDays} 天，请及时下载</span>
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

                <main className={`thin-scrollbar relative min-h-0 flex-1 overflow-y-auto px-4 pt-5 lg:px-7 ${hasAnyReference ? "pb-72" : "pb-56"}`}>
                    {results.length ? (
                        <div className="mx-auto flex max-w-4xl flex-col gap-5">
                            {results.map((result) =>
                                result.status === "success" && result.video ? (
                                    <ResultVideoCard key={result.id} video={result.video} onDownload={downloadVideo} onSaveAsset={saveResultToAssets} />
                                ) : result.status === "failed" ? (
                                    <FailedVideoCard key={result.id} error={result.error || "生成失败"} onRetry={retryResult} />
                                ) : (
                                    <PendingVideoCard key={result.id} elapsedMs={elapsedMs} />
                                ),
                            )}
                        </div>
                    ) : (
                        <div className="mx-auto flex min-h-[calc(100%-1rem)] max-w-4xl flex-col items-center justify-center py-4 text-center">
                            <div className="inline-flex items-center gap-1.5 rounded-full border border-primary/25 bg-accent-soft px-3 py-1 font-mono text-[10.5px] uppercase tracking-[0.16em] text-primary">
                                <Film className="size-3" />
                                <span>CINEMA DIRECTOR STAGE</span>
                            </div>
                            <h2 className="mt-3.5 text-2xl font-bold tracking-[-0.03em] sm:text-[30px]">让静态画面流动起来</h2>
                            <p className="mt-2 max-w-lg text-[13.5px] leading-6 text-muted-foreground">输入运镜与主体动作描述，支持上传首尾帧、参考图与音视频素材，或点选下方导演分镜快速开拍。</p>

                            <div className="mt-6 grid w-full grid-cols-2 gap-3 text-left lg:grid-cols-4">
                                {videoDirectorPresets.map((shot) => (
                                    <button
                                        key={shot.id}
                                        type="button"
                                        onClick={() => setPrompt(shot.prompt)}
                                        className="group relative aspect-[16/10] cursor-pointer overflow-hidden rounded-2xl border border-border/75 bg-surface-2 text-left transition duration-300 hover:-translate-y-0.5 hover:border-primary/55 hover:shadow-[var(--shadow-gallery)]"
                                    >
                                        <img src={shot.thumb} alt={shot.title} loading="lazy" decoding="async" className="size-full object-cover transition duration-700 group-hover:scale-[1.07]" />
                                        <span className="pointer-events-none absolute inset-0 bg-gradient-to-t from-black/90 via-black/30 to-black/15" />
                                        <span className="pointer-events-none absolute left-2.5 top-2.5 rounded-full border border-white/15 bg-black/50 px-2 py-0.5 font-mono text-[10px] leading-none text-white/90 backdrop-blur-md">{shot.camera}</span>
                                        <span className="pointer-events-none absolute inset-x-0 bottom-0 p-3">
                                            <span className="block truncate text-[13px] font-semibold leading-snug text-white">{shot.title}</span>
                                            <span className="mt-0.5 block truncate text-[11px] leading-tight text-white/70">点击填入导演分镜</span>
                                        </span>
                                    </button>
                                ))}
                            </div>

                            <div className="mt-5 flex flex-wrap justify-center gap-2.5">
                                {supportsKeyframes ? (
                                    <button
                                        type="button"
                                        disabled={uploading || imageCount >= imageReferenceLimit}
                                        onClick={() => triggerUpload("keyframes")}
                                        className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-full border border-border/80 bg-card/85 px-3.5 text-muted-foreground transition hover:border-primary/45 hover:text-foreground disabled:opacity-45"
                                    >
                                        <Film className="size-3.5 text-primary" />
                                        <span className="text-xs font-medium leading-none">上传首尾关键帧</span>
                                    </button>
                                ) : null}
                                {supportsAnyMediaReference ? (
                                    <button
                                        type="button"
                                        disabled={uploading}
                                        onClick={() => triggerUpload("references")}
                                        className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-full border border-border/80 bg-card/85 px-3.5 text-muted-foreground transition hover:border-primary/45 hover:text-foreground disabled:opacity-45"
                                    >
                                        <Upload className="size-3.5 text-primary" />
                                        <span className="text-xs font-medium leading-none">上传参考素材</span>
                                    </button>
                                ) : null}
                                <button
                                    type="button"
                                    onClick={() => setPromptDialogOpen(true)}
                                    className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-full border border-border/80 bg-card/85 px-3.5 text-muted-foreground transition hover:border-primary/45 hover:text-foreground"
                                >
                                    <BookOpen className="size-3.5 text-primary" />
                                    <span className="text-xs font-medium leading-none">浏览灵感模板</span>
                                </button>
                                <button
                                    type="button"
                                    onClick={() => setAssetPickerOpen(true)}
                                    className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-full border border-border/80 bg-card/85 px-3.5 text-muted-foreground transition hover:border-primary/45 hover:text-foreground"
                                >
                                    <FolderPlus className="size-3.5 text-primary" />
                                    <span className="text-xs font-medium leading-none">导入我的素材</span>
                                </button>
                            </div>
                        </div>
                    )}
                </main>

                <div className="pointer-events-none absolute inset-x-0 bottom-0 z-20 flex justify-center bg-gradient-to-t from-background via-background/85 to-transparent px-3 pb-3.5 pt-10 sm:px-6 sm:pb-4">
                    <div className="studio-glass pointer-events-auto w-full max-w-[840px] rounded-[26px] p-3 ring-1 ring-inset ring-white/[0.06] transition focus-within:border-primary/50 focus-within:ring-primary/35">
                        {hasAnyReference ? (
                            <div
                                className="thin-scrollbar mb-2.5 flex items-center gap-2 overflow-x-auto pb-1"
                                onWheel={(event) => {
                                    if (event.currentTarget.scrollWidth <= event.currentTarget.clientWidth) return;
                                    event.preventDefault();
                                    event.currentTarget.scrollLeft += event.deltaY;
                                }}
                            >
                                {keyframes.map((item, index) => (
                                    <div key={item.id} className="group relative size-14 shrink-0 overflow-hidden rounded-xl border border-primary/45 bg-surface-2">
                                        <img src={resolveImageVariantUrl(item.storageKey, item.dataUrl, "thumb")} alt={item.name} loading="lazy" decoding="async" className="size-full object-cover" />
                                        <span className="absolute left-1 top-1 rounded bg-primary/90 px-1 py-0.5 font-mono text-[9px] font-semibold leading-none text-white">{videoKeyframeLabel(index, keyframes.length)}</span>
                                        <ReferenceOrderButtons index={index} total={keyframes.length} onMove={(offset) => setKeyframes((value) => moveListItem(value, index, offset))} />
                                        <button
                                            type="button"
                                            className="absolute right-1 top-1 hidden size-5 cursor-pointer items-center justify-center rounded-md bg-black/70 text-white group-hover:flex"
                                            onClick={() => setKeyframes((value) => value.filter((ref) => ref.id !== item.id))}
                                            aria-label="移除关键帧"
                                        >
                                            <Trash2 className="size-3" />
                                        </button>
                                    </div>
                                ))}
                                {references.map((item, index) => (
                                    <div key={item.id} className="group relative size-14 shrink-0 overflow-hidden rounded-xl border border-border bg-surface-2">
                                        <img src={resolveImageVariantUrl(item.storageKey, item.dataUrl, "thumb")} alt={item.name} loading="lazy" decoding="async" className="size-full object-cover" />
                                        <span className="absolute left-1 top-1 rounded bg-black/70 px-1 py-0.5 font-mono text-[9px] font-medium leading-none text-white">{videoReferenceLabel("image", index)}</span>
                                        <ReferenceOrderButtons index={index} total={references.length} onMove={(offset) => setReferences((value) => moveListItem(value, index, offset))} />
                                        <button
                                            type="button"
                                            className="absolute right-1 top-1 hidden size-5 cursor-pointer items-center justify-center rounded-md bg-black/70 text-white group-hover:flex"
                                            onClick={() => setReferences((value) => value.filter((ref) => ref.id !== item.id))}
                                            aria-label="移除参考图"
                                        >
                                            <Trash2 className="size-3" />
                                        </button>
                                    </div>
                                ))}
                                {videoReferences.map((item, index) => (
                                    <div key={item.id} className="group relative h-14 w-24 shrink-0 overflow-hidden rounded-xl border border-border bg-black">
                                        <video src={item.url} className="size-full object-cover" muted preload="metadata" />
                                        <span className="absolute left-1 top-1 rounded bg-black/70 px-1 py-0.5 font-mono text-[9px] font-medium leading-none text-white">{videoReferenceLabel("video", index)}</span>
                                        <ReferenceOrderButtons index={index} total={videoReferences.length} onMove={(offset) => setVideoReferences((value) => moveListItem(value, index, offset))} />
                                        <button
                                            type="button"
                                            className="absolute right-1 top-1 hidden size-5 cursor-pointer items-center justify-center rounded-md bg-black/70 text-white group-hover:flex"
                                            onClick={() => setVideoReferences((value) => value.filter((ref) => ref.id !== item.id))}
                                            aria-label="移除参考视频"
                                        >
                                            <Trash2 className="size-3" />
                                        </button>
                                    </div>
                                ))}
                                {audioReferences.map((item, index) => (
                                    <div key={item.id} className="group relative flex h-14 w-48 shrink-0 flex-col justify-center gap-1 rounded-xl border border-border bg-card px-2">
                                        <div className="flex min-w-0 items-center gap-1.5 text-[11px] text-muted-foreground">
                                            <Music2 className="size-3.5 shrink-0 text-primary" />
                                            <span className="shrink-0 rounded bg-surface-2 px-1 font-mono text-[9px] text-foreground">{videoReferenceLabel("audio", index)}</span>
                                            <span className="truncate">{item.name}</span>
                                        </div>
                                        <audio src={item.url} controls className="h-6 w-full" preload="metadata" />
                                        <button
                                            type="button"
                                            className="absolute right-1 top-1 hidden size-5 cursor-pointer items-center justify-center rounded-md bg-black/70 text-white group-hover:flex"
                                            onClick={() => setAudioReferences((value) => value.filter((ref) => ref.id !== item.id))}
                                            aria-label="移除参考音频"
                                        >
                                            <Trash2 className="size-3" />
                                        </button>
                                    </div>
                                ))}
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
                                    if (!referenceCapabilities.image) return;
                                    const pastedImages = Array.from(event.clipboardData?.files || []).filter((file) => file.type.startsWith("image/"));
                                    if (pastedImages.length) void addReferences(pastedImages, "references");
                                }}
                                rows={2}
                                placeholder="描述镜头运动、主体动作、场景氛围与光影风格（Ctrl + Enter 快速生成）"
                                className="thin-scrollbar max-h-32 w-full resize-none bg-transparent text-sm leading-6 text-foreground placeholder:text-muted-foreground/75 outline-none"
                            />
                        </div>

                        <div className="mt-2.5 flex flex-wrap items-center justify-between gap-2">
                            <div className="flex min-w-0 flex-wrap items-center gap-1.5">
                                <ModelPicker
                                    config={effectiveConfig}
                                    value={model}
                                    onChange={handleVideoModelChange}
                                    capability="video"
                                    side="top"
                                    className="!h-8 max-w-[175px] !rounded-xl !border-border/80 !bg-surface-2/80 !px-2.5 !text-xs"
                                    onMissingConfig={() => openConfigDialog(false)}
                                />
                                <CanvasVideoSettingsPopover
                                    config={popoverConfig}
                                    placement="topLeft"
                                    onConfigChange={(key, value) => updateConfig(key, value)}
                                    buttonClassName="!h-8 !max-w-[170px] !justify-start !rounded-xl !border !border-border/80 !px-2.5 !text-xs"
                                />

                                {supportsKeyframes ? (
                                    <Tooltip title={`上传首帧、中间帧或尾帧（与参考图合计 ${imageCount}/${imageReferenceLimit}）`}>
                                        <button
                                            type="button"
                                            disabled={uploading || imageCount >= imageReferenceLimit}
                                            className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-xl border border-border/80 bg-surface-2/75 px-2.5 text-muted-foreground transition hover:border-primary/45 hover:text-foreground disabled:cursor-not-allowed disabled:opacity-45"
                                            onClick={() => triggerUpload("keyframes")}
                                        >
                                            <Film className="size-3.5" />
                                            <span className="text-xs font-medium leading-none">{keyframes.length ? `关键帧 ${keyframes.length}` : "关键帧"}</span>
                                        </button>
                                    </Tooltip>
                                ) : null}

                                {supportsAnyMediaReference ? (
                                    <Tooltip title={`上传参考素材：${referenceUploadHint}`}>
                                        <button
                                            type="button"
                                            disabled={uploading}
                                            className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-xl border border-border/80 bg-surface-2/75 px-2.5 text-muted-foreground transition hover:border-primary/45 hover:text-foreground disabled:cursor-not-allowed disabled:opacity-45"
                                            onClick={() => triggerUpload("references")}
                                        >
                                            {uploading ? <LoaderCircle className="size-3.5 animate-spin" /> : <Upload className="size-3.5" />}
                                            <span className="text-xs font-medium leading-none">
                                                {references.length + videoReferences.length + audioReferences.length ? `参考 ${references.length + videoReferences.length + audioReferences.length}` : "参考"}
                                            </span>
                                        </button>
                                    </Tooltip>
                                ) : null}

                                {referenceCapabilities.image ? (
                                    <Tooltip title="从剪贴板读取参考图">
                                        <button
                                            type="button"
                                            disabled={uploading || imageCount >= imageReferenceLimit}
                                            className="flex size-8 cursor-pointer items-center justify-center rounded-xl border border-border/80 bg-surface-2/75 text-muted-foreground transition hover:border-primary/45 hover:text-foreground disabled:cursor-not-allowed disabled:opacity-45"
                                            onClick={() => void addReferencesFromClipboard("references")}
                                            aria-label="从剪贴板读取参考图"
                                        >
                                            <ClipboardPaste className="size-3.5" />
                                        </button>
                                    </Tooltip>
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

            {historyExpanded ? (
                <aside className="hidden w-[316px] shrink-0 flex-col border-l border-border/65 bg-sidebar/88 lg:flex xl:w-[356px]">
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
                            const coverRef = log.keyframes[0] || log.references[0];
                            return (
                                <button
                                    key={log.id}
                                    type="button"
                                    onClick={() => previewGenerationLog(log)}
                                    className={`group flex w-full shrink-0 cursor-pointer items-stretch gap-3 rounded-2xl border p-2.5 text-left transition ${
                                        active ? "border-primary/65 bg-accent-soft/75 shadow-[0_0_24px_-8px_rgba(139,92,246,0.5)]" : "border-border/75 bg-card/75 hover:border-primary/40 hover:bg-card"
                                    }`}
                                >
                                    <div className="relative h-[64px] w-[96px] shrink-0 overflow-hidden rounded-xl border border-border/70 bg-surface-2">
                                        {coverRef?.dataUrl ? (
                                            <img
                                                src={resolveImageVariantUrl(coverRef.storageKey, coverRef.dataUrl, "thumb")}
                                                alt={log.title}
                                                loading="lazy"
                                                decoding="async"
                                                className="size-full object-cover transition duration-300 group-hover:scale-105"
                                            />
                                        ) : log.video?.url ? (
                                            <video src={log.video.url} muted playsInline preload="metadata" className="pointer-events-none size-full object-cover" />
                                        ) : (
                                            <span className="flex size-full items-center justify-center bg-gradient-to-br from-surface-2 to-accent-soft/40 text-muted-foreground">
                                                {log.status === "生成中" ? <LoaderCircle className="size-5 animate-spin text-primary" /> : <VideoIcon className="size-5 text-primary/75" />}
                                            </span>
                                        )}
                                        <span className="absolute bottom-1 right-1 rounded-md bg-black/75 px-1.5 py-0.5 font-mono text-[10px] font-medium leading-none text-white backdrop-blur-sm">{log.seconds}s</span>
                                    </div>

                                    <div className="flex min-w-0 flex-1 flex-col justify-between py-0.5">
                                        <span className="line-clamp-2 text-[12.5px] font-medium leading-[1.4] text-foreground">{log.prompt || log.title}</span>
                                        <div className="mt-2 flex flex-wrap items-center gap-x-2 gap-y-1">
                                            {log.status === "生成中" ? (
                                                <span className="inline-flex items-center gap-1 rounded-full bg-primary/15 px-2 py-0.5 text-[10.5px] font-medium leading-none text-primary">
                                                    <LoaderCircle className="size-2.5 animate-spin" />
                                                    <span>生成中</span>
                                                </span>
                                            ) : log.status !== "成功" ? (
                                                <span className="rounded-full bg-destructive/15 px-2 py-0.5 text-[10.5px] font-medium leading-none text-destructive">{log.status}</span>
                                            ) : (
                                                <span className="font-mono text-[10.5px] leading-none text-muted-foreground">
                                                    {log.resolution}p · {log.size}
                                                </span>
                                            )}
                                            <span className="truncate font-mono text-[10.5px] leading-none tabular-nums text-muted-foreground/80">{log.time.replace(/^\d{4}\//, "")}</span>
                                        </div>
                                    </div>
                                </button>
                            );
                        })}
                        {!logs.length ? (
                            <div className="flex flex-1 flex-col items-center justify-center rounded-2xl border border-dashed border-border/80 p-6 text-center">
                                <Film className="size-5 text-muted-foreground/60" />
                                <span className="mt-2 text-xs font-medium text-muted-foreground">暂无视频记录</span>
                                <span className="mt-1 text-[11px] text-muted-foreground/75">生成完成后成片会自动归档于此</span>
                            </div>
                        ) : null}
                    </div>
                </aside>
            ) : null}

            <input
                ref={fileInputRef}
                type="file"
                accept={referenceAccept || undefined}
                multiple
                className="hidden"
                onChange={(event) => {
                    void addReferences(event.target.files, uploadTarget.current);
                    uploadTarget.current = "references";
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
                    onPreviewLog={previewGenerationLog}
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

function ResultVideoCard({ video, onDownload, onSaveAsset }: { video: GeneratedVideo; onDownload: (video: GeneratedVideo) => void; onSaveAsset: (video: GeneratedVideo) => void }) {
    const [buffering, setBuffering] = useState(false);

    return (
        <div className="overflow-hidden rounded-2xl border border-border/80 bg-card shadow-[var(--shadow-gallery)]">
            <div className="relative overflow-hidden bg-[#07070c]">
                <video
                    src={video.url}
                    controls
                    playsInline
                    preload="metadata"
                    className="aspect-video w-full object-contain"
                    onWaiting={() => setBuffering(true)}
                    onCanPlay={() => setBuffering(false)}
                    onPlaying={() => setBuffering(false)}
                    onError={() => setBuffering(false)}
                />
                {buffering ? (
                    <div className="pointer-events-none absolute inset-0 flex items-center justify-center bg-black/45 text-sm text-white">
                        <LoaderCircle className="mr-2 size-4 animate-spin" />
                        视频加载中
                    </div>
                ) : null}
            </div>
            <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-2 px-4 py-3">
                <div className="flex min-w-0 flex-wrap gap-x-3 gap-y-1 font-mono text-xs text-muted-foreground">
                    <span>
                        {video.width}×{video.height}
                    </span>
                    <span>{formatBytes(video.bytes)}</span>
                    <span>{formatDuration(video.durationMs)}</span>
                </div>
                <div className="flex shrink-0 gap-2">
                    <Button size="small" icon={<FolderPlus className="size-3.5" />} onClick={() => onSaveAsset(video)}>
                        添加到素材
                    </Button>
                    <Button size="small" type="primary" icon={<Download className="size-3.5" />} onClick={() => onDownload(video)}>
                        下载
                    </Button>
                </div>
            </div>
        </div>
    );
}

function PendingVideoCard({ elapsedMs }: { elapsedMs: number }) {
    return (
        <div className="relative aspect-video overflow-hidden rounded-2xl border border-primary/25 bg-card/85">
            <div
                className="absolute inset-0 opacity-65"
                style={{
                    backgroundImage: "radial-gradient(circle, rgba(139, 92, 246, 0.3) 1.3px, transparent 1.5px)",
                    backgroundSize: "18px 18px",
                }}
            />
            <div className="pointer-events-none absolute inset-0 bg-[radial-gradient(circle_at_50%_45%,rgba(139,92,246,0.18),transparent_65%)]" />
            <div className="absolute inset-0 flex flex-col items-center justify-center gap-3 text-sm text-muted-foreground">
                <LoaderCircle className="size-7 animate-spin text-primary" />
                <div className="font-medium text-foreground">正在渲染视频镜头...</div>
                {elapsedMs > 0 ? <span className="font-mono text-xs tabular-nums text-muted-foreground">已等待 {formatDuration(elapsedMs)}</span> : null}
            </div>
        </div>
    );
}

function FailedVideoCard({ error, onRetry }: { error: string; onRetry: () => void }) {
    return (
        <div className="overflow-hidden rounded-2xl border border-destructive/30 bg-destructive/5">
            <div className="flex aspect-video flex-col items-center justify-center gap-3 p-6 text-center">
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
    return (
        <button type="button" className={`block w-full cursor-pointer rounded-xl border px-2.5 py-2.5 text-left transition ${active ? "border-primary/40 bg-accent-soft text-foreground" : "border-transparent hover:bg-muted/70"}`} onClick={onClick}>
            <div className="grid grid-cols-[auto_minmax(0,1fr)_auto] items-start gap-2">
                <Checkbox className="mt-0.5" checked={selected} onClick={(event) => event.stopPropagation()} onChange={(event) => onSelectedChange(event.target.checked)} />
                <div className="min-w-0">
                    <div className="truncate text-sm font-semibold leading-5">{log.title}</div>
                    <div className="mt-2 flex flex-wrap gap-1">
                        <Tag className="m-0 flex h-6 items-center rounded-md px-1.5 text-xs leading-none">{log.size}</Tag>
                        <Tag className="m-0 flex h-6 items-center rounded-md px-1.5 text-xs leading-none">{log.resolution}p</Tag>
                        <Tag className="m-0 flex h-6 items-center rounded-md px-1.5 text-xs leading-none">{log.seconds}s</Tag>
                    </div>
                </div>
                <div className="grid justify-items-end gap-1.5">
                    <Tag
                        icon={log.status === "生成中" ? <LoaderCircle className="size-3 animate-spin" /> : undefined}
                        className="m-0 flex h-6 items-center rounded-md px-1.5 text-xs leading-none"
                        color={log.status === "成功" ? "purple" : log.status === "生成中" ? "processing" : "red"}
                    >
                        {log.status}
                    </Tag>
                    <Tag className="m-0 flex h-6 items-center rounded-md px-1.5 text-xs leading-none" color="green">
                        {formatDuration(log.durationMs)}
                    </Tag>
                </div>
            </div>
        </button>
    );
}

async function readStoredLogs(ownerId: string) {
    if (typeof window === "undefined") return [];
    try {
        const logs = await readWorkbenchGenerationRecords<GenerationLog>(ownerId, "video");
        return (await Promise.all(logs.map(normalizeLog))).sort((a, b) => (b.createdAt || 0) - (a.createdAt || 0));
    } catch {
        return [];
    }
}

async function normalizeLog(log: Partial<GenerationLog>): Promise<GenerationLog> {
    const video = log.video?.storageKey ? { ...log.video, url: await resolveMediaUrl(log.video.storageKey, log.video.url) } : log.video;
    const videoReferences = await Promise.all(
        (log.videoReferences || []).map(async (item) => ({
            ...item,
            url: item.storageKey ? await resolveMediaUrl(item.storageKey, item.url) : item.url,
        })),
    );
    const audioReferences = await Promise.all(
        (log.audioReferences || []).map(async (item) => ({
            ...item,
            url: item.storageKey ? await resolveMediaUrl(item.storageKey, item.url) : item.url,
        })),
    );
    const references = await Promise.all(
        (log.references || []).map(async (item) => ({
            ...item,
            dataUrl: await resolveImageUrl(item.storageKey, item.dataUrl),
        })),
    );
    const keyframes = await Promise.all((log.keyframes || []).map(async (item) => ({ ...item, dataUrl: await resolveImageUrl(item.storageKey, item.dataUrl) })));
    const config = normalizeLogConfig(log);
    return {
        id: log.id || nanoid(),
        ownerId: log.ownerId || "guest",
        createdAt: log.createdAt || Date.now(),
        title: log.title || log.model || "未命名",
        prompt: log.prompt || "",
        time: log.time || new Date().toLocaleString("zh-CN", { hour12: false }),
        model: log.model || config.videoModel || "",
        config,
        references,
        keyframes,
        videoReferences,
        audioReferences,
        durationMs: log.durationMs || 0,
        size: log.size || config.size || "",
        resolution: normalizeResolution(log.resolution || config.vquality || ""),
        seconds: log.seconds || config.videoSeconds || "",
        status: log.status || "成功",
        video,
        error: log.error,
        requestId: log.requestId || "",
    };
}

function serializeLog(log: GenerationLog): GenerationLog {
    return {
        ...log,
        references: log.references.map((item) => ({ ...item, dataUrl: item.storageKey ? "" : item.dataUrl })),
        keyframes: log.keyframes.map((item) => ({ ...item, dataUrl: item.storageKey ? "" : item.dataUrl })),
        videoReferences: log.videoReferences.map((item) => (item.storageKey ? { ...item, url: "" } : item)),
        audioReferences: log.audioReferences.map((item) => (item.storageKey ? { ...item, url: "" } : item)),
        video: log.video?.storageKey ? { ...log.video, url: "" } : log.video,
    };
}

function isSupportedAudioFile(file: File) {
    return file.type === "audio/mpeg" || file.type === "audio/mp3" || file.type === "audio/wav" || file.type === "audio/x-wav" || /\.(mp3|wav)$/i.test(file.name);
}

function filterAudioReferencesByDuration(existing: ReferenceAudio[], next: ReferenceAudio[], warn: (content: string) => void) {
    let total = existing.reduce((sum, item) => sum + (item.durationMs || 0), 0);
    const accepted: ReferenceAudio[] = [];
    let skipped = false;
    for (const item of next) {
        if (item.durationMs && (item.durationMs < 2000 || item.durationMs > 15000)) {
            skipped = true;
            continue;
        }
        if (item.durationMs && total + item.durationMs > 15000) {
            skipped = true;
            continue;
        }
        total += item.durationMs || 0;
        accepted.push(item);
    }
    if (skipped) warn("已忽略不符合时长要求的参考音频：单个 2-15 秒，总时长不超过 15 秒");
    return accepted;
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

function normalizeLogConfig(log: Partial<GenerationLog>): GenerationLogConfig {
    return {
        model: log.config?.model || log.model || "",
        videoModel: log.config?.videoModel || log.model || "",
        size: log.config?.size || log.size || "",
        vquality: normalizeResolution(log.config?.vquality || log.resolution || ""),
        videoSeconds: log.config?.videoSeconds || log.seconds || "",
        videoGenerateAudio: log.config?.videoGenerateAudio || "true",
        videoWatermark: log.config?.videoWatermark || "false",
    };
}

function buildLog({
    ownerId,
    prompt,
    model,
    config,
    references,
    keyframes,
    videoReferences,
    audioReferences,
    durationMs,
    status,
    video,
    error,
    requestId,
}: {
    ownerId: string;
    prompt: string;
    model: string;
    config: AiConfig;
    references: ReferenceImage[];
    keyframes: ReferenceImage[];
    videoReferences: ReferenceVideo[];
    audioReferences: ReferenceAudio[];
    durationMs: number;
    status: GenerationLog["status"];
    video?: GeneratedVideo;
    error?: string;
    requestId: string;
}): GenerationLog {
    const logConfig = {
        model: config.model,
        videoModel: config.videoModel,
        size: config.size,
        vquality: normalizeResolution(config.vquality),
        videoSeconds: config.videoSeconds,
        videoGenerateAudio: config.videoGenerateAudio,
        videoWatermark: config.videoWatermark,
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
        keyframes,
        videoReferences,
        audioReferences,
        durationMs,
        size: logConfig.size,
        resolution: logConfig.vquality,
        seconds: logConfig.videoSeconds,
        status,
        video,
        error,
        requestId,
    };
}

function buildVideoConfig(config: AiConfig, model: string, settings: { ratio: string; resolution: string; seconds: number }): AiConfig {
    return {
        ...config,
        model,
        videoModel: model,
        size: settings.ratio,
        videoSeconds: String(settings.seconds),
        vquality: settings.resolution,
    };
}

function normalizeResolution(value: string) {
    return normalizeVideoResolutionValue(value);
}
