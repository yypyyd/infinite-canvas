"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useParams, useRouter } from "next/navigation";
import { App, Button, Empty, Input, Popconfirm, Spin, Tag, Tooltip } from "antd";
import {
    AlertCircle,
    ArrowDown,
    ArrowLeft,
    ArrowUp,
    BookOpen,
    Box,
    CheckCircle2,
    ChevronDown,
    ChevronUp,
    Clapperboard,
    ExternalLink,
    ImagePlus,
    Link2,
    Loader2,
    Lock,
    MapPin,
    Mic,
    Play,
    Plus,
    RefreshCw,
    Settings2,
    ShieldCheck,
    Sparkles,
    Square,
    Trash2,
    Unlock,
    User,
    Video,
    Wand2,
} from "lucide-react";

import { flushActiveWorkspaceChanges } from "@/components/layout/workspace-provider";
import { cn } from "@/lib/utils";
import {
    adaptDramaVolume,
    cancelDramaEpisodePipeline,
    clearDramaProjectQueue,
    createDramaEpisode,
    createDramaShot,
    deleteDramaAsset,
    deleteDramaEpisode,
    deleteDramaShot,
    enqueueDramaProjectQueue,
    fetchDramaEpisodeDetail,
    fetchDramaPresets,
    fetchDramaProjectDetail,
    generateDramaAssetImage,
    generateDramaShotAudio,
    generateDramaShotKeyframe,
    generateDramaShotVideo,
    generatePendingDramaAssets,
    inspectDramaShot,
    parseDramaEpisodeScript,
    pauseDramaProjectQueue,
    reorderDramaShots,
    resumeDramaProjectQueue,
    runDramaEpisodePipeline,
    selectDramaShotTake,
    sendDramaShotToCanvas,
    syncDramaShotFromCanvas,
    updateDramaEpisode,
    updateDramaProject,
    updateDramaShot,
    type DramaAsset,
    type DramaAssetKind,
    type DramaEpisode,
    type DramaPipelineStage,
    type DramaProject,
    type DramaShot,
    type DramaStylePreset,
    type DramaVolume,
    type SaveDramaEpisodePayload,
    type SaveDramaProjectPayload,
    type SaveDramaShotPayload,
} from "@/services/api/drama";
import { workspaceFileUrl } from "@/services/api/workspace";
import { useUserStore } from "@/stores/use-user-store";
import { DramaAssetModal } from "../components/drama-asset-modal";
import { DramaBookImportModal } from "../components/drama-book-import-modal";
import { DramaProjectModal } from "../components/drama-project-modal";
import { DramaShotInspector } from "../components/drama-shot-inspector";
import { DramaVolumePanel } from "../components/drama-volume-panel";

const PIPELINE_STEPS: Array<{ key: DramaPipelineStage; label: string }> = [
    { key: "script", label: "①拆镜" },
    { key: "assets", label: "②定妆" },
    { key: "keyframes", label: "③首帧" },
    { key: "videos", label: "④视频" },
    { key: "inspect", label: "⑤质检" },
    { key: "compose", label: "⑥交付" },
];

function stageIndex(stage: DramaPipelineStage): number {
    if (stage === "done") return PIPELINE_STEPS.length;
    return PIPELINE_STEPS.findIndex((s) => s.key === stage);
}

function elapsedSecondsSince(iso?: string, nowMs = Date.now()): number {
    if (!iso) return 0;
    const ts = Date.parse(iso);
    if (!Number.isFinite(ts)) return 0;
    return Math.max(0, Math.floor((nowMs - ts) / 1000));
}

function formatElapsed(sec: number): string {
    if (sec < 60) return `${sec}s`;
    const m = Math.floor(sec / 60);
    const s = sec % 60;
    return `${m}分${s < 10 ? "0" : ""}${s}秒`;
}

export default function DramaStudioPage() {
    const params = useParams<{ id: string }>();
    const router = useRouter();
    const { message } = App.useApp();
    const projectId = String(params?.id || "");
    const userId = useUserStore((s) => s.user?.id || "");
    const organizationId = useUserStore((s) => s.user?.organizationId || "");

    const [presets, setPresets] = useState<DramaStylePreset[]>([]);
    const [project, setProject] = useState<DramaProject | null>(null);
    const [assets, setAssets] = useState<DramaAsset[]>([]);
    const [volumes, setVolumes] = useState<DramaVolume[]>([]);
    const [episodes, setEpisodes] = useState<DramaEpisode[]>([]);
    const [activeEpisodeId, setActiveEpisodeId] = useState("");
    const [episode, setEpisode] = useState<DramaEpisode | null>(null);
    const [shots, setShots] = useState<DramaShot[]>([]);
    const [selectedShotId, setSelectedShotId] = useState<string>("");
    const [panelTab, setPanelTab] = useState<"compose" | "shot">("compose");
    const [scriptDraft, setScriptDraft] = useState("");
    const [scriptExpanded, setScriptExpanded] = useState(true);
    const [loading, setLoading] = useState(true);
    const [busyKey, setBusyKey] = useState<string | null>(null);
    const [nowMs, setNowMs] = useState(() => Date.now());

    const [projectModalOpen, setProjectModalOpen] = useState(false);
    const [importModalOpen, setImportModalOpen] = useState(false);
    const [assetModalOpen, setAssetModalOpen] = useState(false);
    const [editingAsset, setEditingAsset] = useState<DramaAsset | null>(null);
    const [newAssetKind, setNewAssetKind] = useState<DramaAssetKind>("character");
    const pollInFlightRef = useRef(false);
    const projectPollRef = useRef(false);

    const loadEpisode = useCallback(
        async (epId: string, silent = false) => {
            if (!epId) return;
            if (silent && pollInFlightRef.current) return;
            if (silent) pollInFlightRef.current = true;
            try {
                const detail = await fetchDramaEpisodeDetail(epId);
                setProject(detail.project);
                setEpisode(detail.episode);
                setAssets(detail.assets || []);
                setShots(detail.shots || []);
                setEpisodes((prev) => prev.map((e) => (e.id === detail.episode.id ? detail.episode : e)));
                if (!silent) {
                    setScriptDraft(detail.episode.script || "");
                }
            } catch (error) {
                if (!silent) message.error(error instanceof Error ? error.message : "加载分集失败");
            } finally {
                if (silent) pollInFlightRef.current = false;
            }
        },
        [message],
    );

    const refreshProjectOverview = useCallback(async () => {
        if (!projectId || projectPollRef.current) return;
        projectPollRef.current = true;
        try {
            const detail = await fetchDramaProjectDetail(projectId);
            setProject(detail.project);
            setAssets(detail.assets || []);
            setVolumes(detail.volumes || []);
            setEpisodes(detail.episodes || []);
            if (detail.episodes?.[0] && !detail.episodes.some((item) => item.id === activeEpisodeId)) {
                setActiveEpisodeId(detail.episodes[0].id);
                setSelectedShotId("");
                setPanelTab("compose");
                await loadEpisode(detail.episodes[0].id);
            }
        } catch {
            // Silent poll failure
        } finally {
            projectPollRef.current = false;
        }
    }, [activeEpisodeId, loadEpisode, projectId]);

    const loadProject = useCallback(async () => {
        if (!projectId) return;
        setLoading(true);
        try {
            const [detail, presetList] = await Promise.all([fetchDramaProjectDetail(projectId), fetchDramaPresets()]);
            setPresets(presetList || []);
            setProject(detail.project);
            setAssets(detail.assets || []);
            setVolumes(detail.volumes || []);
            setEpisodes(detail.episodes || []);
            const firstEp = detail.episodes?.[0];
            if (firstEp) {
                setActiveEpisodeId(firstEp.id);
                await loadEpisode(firstEp.id);
            } else {
                setActiveEpisodeId("");
                setEpisode(null);
                setShots([]);
            }
        } catch (error) {
            message.error(error instanceof Error ? error.message : "加载剧目失败");
        } finally {
            setLoading(false);
        }
    }, [loadEpisode, message, projectId]);

    useEffect(() => {
        if (organizationId && projectId) void loadProject();
    }, [loadProject, organizationId, projectId]);

    const hasProjectBgActivity = volumes.some((v) => v.status === "adapting") || episodes.some((e) => e.status === "running" || e.queueStatus === "queued");
    const hasInFlight = hasProjectBgActivity || episode?.status === "running" || assets.some((a) => a.status === "generating") || shots.some((s) => s.status === "keyframe_running" || s.status === "video_running" || s.status === "inspecting");

    // Auto-poll every 2.5s whenever the pipeline, volume adapt, queue, or any single asset/shot is generating in the background!
    useEffect(() => {
        if (!hasInFlight) return;
        const epId = episode?.id;
        const timer = setInterval(() => {
            if (epId) void loadEpisode(epId, true);
            if (hasProjectBgActivity || !epId) void refreshProjectOverview();
        }, 2500);
        return () => clearInterval(timer);
    }, [episode?.id, hasInFlight, hasProjectBgActivity, loadEpisode, refreshProjectOverview]);

    useEffect(() => {
        if (!hasInFlight) return;
        const timer = setInterval(() => setNowMs(Date.now()), 1000);
        return () => clearInterval(timer);
    }, [hasInFlight]);

    const assetsById = useMemo(() => new Map(assets.map((a) => [a.id, a])), [assets]);
    const selectedShot = useMemo(() => shots.find((s) => s.id === selectedShotId) || null, [selectedShotId, shots]);
    const liveEditingAsset = useMemo(() => (editingAsset ? assets.find((a) => a.id === editingAsset.id) || editingAsset : null), [assets, editingAsset]);

    const saveScriptIfDirty = async () => {
        if (!episode || scriptDraft === (episode.script || "")) return;
        const updated = await updateDramaEpisode(episode.id, { script: scriptDraft });
        setEpisode(updated);
    };

    const handleRunPipeline = async (reparseScript = false, inspectOnly = false) => {
        if (!episode || busyKey === "pipeline:parse" || busyKey === "pipeline:run") return;
        setBusyKey("pipeline:run");
        try {
            if (!inspectOnly) await saveScriptIfDirty();
            const updated = await runDramaEpisodePipeline(episode.id, { reparseScript, inspectOnly });
            setEpisode(updated);
            message.success(inspectOnly ? "已启动后台复检，不会重拍或重新配音" : "已启动后台全自动流水线，关闭页面也会继续执行");
        } catch (error) {
            message.error(error instanceof Error ? error.message : "启动失败");
        } finally {
            setBusyKey(null);
        }
    };

    const handleCancelPipeline = async () => {
        if (!episode) return;
        setBusyKey("pipeline:cancel");
        try {
            const updated = await cancelDramaEpisodePipeline(episode.id);
            setEpisode(updated);
            await loadEpisode(episode.id, true);
            message.info("已停止后台流水线，已完成的分镜已保留");
        } catch (error) {
            message.error(error instanceof Error ? error.message : "停止失败");
        } finally {
            setBusyKey(null);
        }
    };

    const handleParseScriptOnly = async () => {
        if (!episode || busyKey === "pipeline:parse" || busyKey === "pipeline:run") return;
        setBusyKey("pipeline:parse");
        try {
            await saveScriptIfDirty();
            const detail = await parseDramaEpisodeScript(episode.id, true);
            setEpisode(detail.episode);
            setAssets(detail.assets || []);
            setShots(detail.shots || []);
            message.success(`剧本拆镜完成，共 ${detail.shots.length} 个镜组`);
        } catch (error) {
            message.error(error instanceof Error ? error.message : "剧本拆镜失败");
        } finally {
            setBusyKey(null);
        }
    };

    const handleCreateEpisode = async () => {
        if (!project) return;
        setBusyKey("ep:create");
        try {
            const created = await createDramaEpisode(project.id, {});
            setEpisodes((prev) => [...prev, created]);
            setActiveEpisodeId(created.id);
            setSelectedShotId("");
            setPanelTab("compose");
            await loadEpisode(created.id);
            message.success(`已新建 ${created.title}`);
        } catch (error) {
            message.error(error instanceof Error ? error.message : "新建分集失败");
        } finally {
            setBusyKey(null);
        }
    };

    const handleDeleteEpisode = async (epId: string) => {
        try {
            await deleteDramaEpisode(epId);
            const remaining = episodes.filter((e) => e.id !== epId);
            setEpisodes(remaining);
            if (activeEpisodeId === epId) {
                const next = remaining[0];
                if (next) {
                    setActiveEpisodeId(next.id);
                    await loadEpisode(next.id);
                } else {
                    setActiveEpisodeId("");
                    setEpisode(null);
                    setShots([]);
                }
            }
            message.success("分集已删除");
        } catch (error) {
            message.error(error instanceof Error ? error.message : "删除分集失败");
        }
    };

    const handleUpdateProject = async (payload: SaveDramaProjectPayload) => {
        if (!project) return;
        setBusyKey("project:save");
        try {
            const updated = await updateDramaProject(project.id, payload);
            setProject(updated);
            if (episode) await loadEpisode(episode.id, true);
            setProjectModalOpen(false);
            message.success("剧目设置已保存");
        } catch (error) {
            message.error(error instanceof Error ? error.message : "保存剧目失败");
        } finally {
            setBusyKey(null);
        }
    };

    const handleUpdateEpisode = async (payload: SaveDramaEpisodePayload) => {
        if (!episode) return;
        try {
            const updated = await updateDramaEpisode(episode.id, payload);
            setEpisode(updated);
            setEpisodes((prev) => prev.map((e) => (e.id === updated.id ? { ...e, ...updated } : e)));
        } catch (error) {
            message.error(error instanceof Error ? error.message : "更新分集失败");
        }
    };

    const handleAddShot = async () => {
        if (!episode) return;
        try {
            const created = await createDramaShot(episode.id, { visualPrompt: "" });
            setShots((prev) => [...prev, created]);
            setSelectedShotId(created.id);
            setPanelTab("shot");
        } catch (error) {
            message.error(error instanceof Error ? error.message : "新增分镜失败");
        }
    };

    const replaceShotInList = (updated: DramaShot) => {
        setShots((prev) => prev.map((s) => (s.id === updated.id ? updated : s)));
    };

    const handleUpdateShot = async (shotId: string, payload: SaveDramaShotPayload, options?: { silent?: boolean }) => {
        if (!options?.silent) setBusyKey(`save:${shotId}`);
        try {
            const updated = await updateDramaShot(shotId, payload);
            replaceShotInList(updated);
            if (!options?.silent && updated.videoStorageKey) await loadEpisode(updated.episodeId, true);
            if (!options?.silent) message.success("分镜已保存");
        } catch (error) {
            if (options?.silent) throw error;
            message.error(error instanceof Error ? error.message : "保存分镜失败");
        } finally {
            if (!options?.silent) setBusyKey(null);
        }
    };

    const handleDeleteShot = async (shotId: string) => {
        try {
            await deleteDramaShot(shotId);
            setShots((prev) => prev.filter((s) => s.id !== shotId));
            if (episode) await loadEpisode(episode.id, true);
            if (selectedShotId === shotId) {
                setSelectedShotId("");
                setPanelTab("compose");
            }
            message.success("分镜已删除");
        } catch (error) {
            message.error(error instanceof Error ? error.message : "删除分镜失败");
        }
    };

    const handleMoveShot = async (index: number, delta: -1 | 1) => {
        if (!episode) return;
        const target = index + delta;
        if (target < 0 || target >= shots.length) return;
        const reordered = [...shots];
        const [moved] = reordered.splice(index, 1);
        reordered.splice(target, 0, moved);
        setShots(reordered.map((s, idx) => ({ ...s, sortOrder: idx + 1 })));
        try {
            const saved = await reorderDramaShots(
                episode.id,
                reordered.map((s) => s.id),
            );
            setShots(saved);
            await loadEpisode(episode.id, true);
        } catch (error) {
            message.error(error instanceof Error ? error.message : "调序失败");
        }
    };

    const runShotAction = async (key: string, fn: () => Promise<DramaShot>, okMsg: string) => {
        setBusyKey(key);
        try {
            const updated = await fn();
            replaceShotInList(updated);
            if (key.startsWith("ins:") && updated.inspectStatus !== "passed") {
                message.warning(updated.inspectSummary || "质检未通过，请查看分镜详情");
            } else {
                message.success(okMsg);
            }
            if (updated.videoStorageKey) await loadEpisode(updated.episodeId, true);
        } catch (error) {
            message.error(error instanceof Error ? error.message : "操作失败");
        } finally {
            setBusyKey(null);
        }
    };

    const handleSendToCanvas = async (shotId: string) => {
        if (!project) return;
        setBusyKey(`canvas:${shotId}`);
        try {
            const res = await sendDramaShotToCanvas(shotId);
            await flushActiveWorkspaceChanges().catch(() => undefined);
            setShots((prev) => prev.map((s) => (s.id === shotId ? { ...s, canvasProjectId: res.canvasProjectId } : s)));
            router.push(`/canvas/${encodeURIComponent(res.canvasProjectId)}?dramaShotId=${encodeURIComponent(shotId)}&dramaProjectId=${encodeURIComponent(project.id)}`);
        } catch (error) {
            message.error(error instanceof Error ? error.message : "发送到无限画布失败");
        } finally {
            setBusyKey(null);
        }
    };

    const handleSyncFromCanvas = async (shotId: string) => {
        await runShotAction(`sync:${shotId}`, () => syncDramaShotFromCanvas(shotId), "已从画布同步最新精修视频");
    };

    const handleQuickGenAsset = async (assetId: string) => {
        setBusyKey(`asset:${assetId}`);
        try {
            const updated = await generateDramaAssetImage(assetId);
            setAssets((prev) => prev.map((a) => (a.id === updated.id ? updated : a)));
            message.success(updated.status === "generating" ? `已提交后台生成「${updated.name}」定妆图，完成后自动刷新` : `「${updated.name}」锚点图已生成`);
        } catch (error) {
            message.error(error instanceof Error ? error.message : "生成锚点图失败");
        } finally {
            setBusyKey(null);
        }
    };

    const handleGeneratePendingAssets = async () => {
        if (!project) return;
        setBusyKey("assets:batch");
        try {
            const res = await generatePendingDramaAssets(project.id);
            if (res.started === 0) {
                message.info("全部设定均已定妆或正在生成中");
            } else {
                message.success(`已提交后台批量定妆 ${res.started} 个设定，完成后自动刷新`);
                await refreshProjectOverview();
            }
        } catch (error) {
            message.error(error instanceof Error ? error.message : "批量定妆失败");
        } finally {
            setBusyKey(null);
        }
    };

    const handleAdaptVolume = async (volumeId: string, paceMode: "fast" | "standard", replaceUnstarted: boolean) => {
        setBusyKey(`vol:${volumeId}`);
        try {
            const updated = await adaptDramaVolume(volumeId, { paceMode, replaceUnstarted });
            setVolumes((prev) => prev.map((v) => (v.id === updated.id ? { ...v, status: updated.status, paceMode: updated.paceMode, adaptError: updated.adaptError, adaptMessage: updated.adaptMessage, canResume: updated.canResume } : v)));
            message.success("已启动后台编剧，完成后会自动更新分集目录");
        } catch (error) {
            message.error(error instanceof Error ? error.message : "启动卷级编剧失败");
        } finally {
            setBusyKey(null);
        }
    };

    const handleEnqueueEpisodes = async (episodeIds: string[]) => {
        if (!project) return;
        setBusyKey("queue:enqueue");
        try {
            const res = await enqueueDramaProjectQueue(project.id, episodeIds);
            message.success(`已将 ${res.queued} 集加入后台连拍队列，服务端按集号串行自动出片`);
            await refreshProjectOverview();
        } catch (error) {
            message.error(error instanceof Error ? error.message : "加入队列失败");
        } finally {
            setBusyKey(null);
        }
    };

    const handleQueueControl = async (action: "pause" | "resume" | "clear") => {
        if (!project) return;
        setBusyKey(`queue:${action}`);
        try {
            if (action === "pause") {
                await pauseDramaProjectQueue(project.id);
                message.info("已暂停连拍队列（当前正在拍的一集将继续完成）");
            } else if (action === "resume") {
                await resumeDramaProjectQueue(project.id);
                message.success("已恢复后台连拍队列");
            } else {
                await clearDramaProjectQueue(project.id);
                message.info("已清空未开始的连拍队列");
            }
            await refreshProjectOverview();
        } catch (error) {
            message.error(error instanceof Error ? error.message : "队列操作失败");
        } finally {
            setBusyKey(null);
        }
    };

    if (loading) {
        return (
            <div className="flex h-full items-center justify-center">
                <Spin size="large" />
            </div>
        );
    }

    if (!project) {
        return (
            <div className="flex h-full flex-col items-center justify-center gap-3">
                <Empty description="未找到该短剧项目" />
                <Button onClick={() => router.push("/drama")}>返回剧目列表</Button>
            </div>
        );
    }

    const isRunning = episode?.status === "running";
    const pendingChecks = shots.filter((s) => s.videoStorageKey && (s.inspectStatus !== "passed" || s.status !== "ready"));
    const missingVideos = shots.filter((s) => !s.videoStorageKey).length;
    const needReview = !isRunning && (pendingChecks.length > 0 || (missingVideos > 0 && shots.length > missingVideos));
    const curStageIdx = needReview ? stageIndex(missingVideos ? "videos" : "inspect") : episode ? stageIndex(episode.pipelineStage) : -1;

    return (
        <div className="flex h-full flex-col overflow-hidden bg-background text-foreground">
            {/* Top Workflow Header */}
            <header className="flex shrink-0 flex-wrap items-center justify-between gap-3 border-b border-border bg-card px-4 py-2.5">
                <div className="flex min-w-0 items-center gap-2.5">
                    <Button size="small" type="text" icon={<ArrowLeft className="size-4" />} onClick={() => router.push("/drama")} />
                    <Clapperboard className="size-4.5 shrink-0 text-primary" />
                    <span className="max-w-[200px] truncate text-sm font-bold text-foreground">{project.title}</span>
                    <Tag className="!mr-0">{project.aspectRatio}</Tag>
                    <Button size="small" type="text" icon={<BookOpen className="size-3.5" />} onClick={() => setImportModalOpen(true)}>
                        导入原著
                    </Button>
                    <Button size="small" type="text" icon={<Settings2 className="size-3.5" />} onClick={() => setProjectModalOpen(true)}>
                        剧目设置
                    </Button>
                </div>

                {/* 6-Stage Pipeline Indicator */}
                {episode ? (
                    <div className="hidden items-center gap-1 xl:flex">
                        {PIPELINE_STEPS.map((step, idx) => {
                            const done = curStageIdx > idx;
                            const active = isRunning && curStageIdx === idx;
                            return (
                                <div key={step.key} className="flex items-center gap-1">
                                    <span
                                        className={cn(
                                            "inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 text-[11px] font-medium transition",
                                            active ? "bg-primary text-primary-foreground" : done ? "bg-emerald-500/15 text-emerald-600 dark:text-emerald-400" : "bg-muted text-muted-foreground",
                                        )}
                                    >
                                        {active ? <Loader2 className="size-3 animate-spin" /> : done ? <CheckCircle2 className="size-3" /> : null}
                                        <span>{step.label}</span>
                                    </span>
                                    {idx < PIPELINE_STEPS.length - 1 ? <span className="text-[10px] text-muted-foreground/50">→</span> : null}
                                </div>
                            );
                        })}
                    </div>
                ) : null}

                {/* Primary One-Click Action */}
                <div className="flex items-center gap-2">
                    {episode ? (
                        isRunning ? (
                            <Button danger icon={<Square className="size-3.5" />} loading={busyKey === "pipeline:cancel"} onClick={() => void handleCancelPipeline()}>
                                停止生成
                            </Button>
                        ) : (
                            <Button type="primary" icon={<Play className="size-3.5" />} loading={busyKey === "pipeline:run"} disabled={busyKey === "pipeline:parse"} onClick={() => void handleRunPipeline(false)}>
                                {episode.status === "failed" || episode.status === "cancelled" ? "继续 / 重试未完成" : shots.length > 0 ? "一键补全分镜" : "一键全自动生成全集"}
                            </Button>
                        )
                    ) : null}
                </div>
            </header>

            {/* 3-Column Studio Body */}
            <div className="flex min-h-0 flex-1 flex-col overflow-y-auto lg:flex-row lg:overflow-hidden">
                {/* Left Sidebar: Volumes & Episodes + Shared Bible Assets */}
                <aside className="thin-scrollbar hidden w-[276px] shrink-0 flex-col border-r border-border bg-card/60 md:flex">
                    <DramaVolumePanel
                        volumes={volumes}
                        episodes={episodes}
                        activeEpisodeId={activeEpisodeId}
                        busyKey={busyKey}
                        onSelectEpisode={(epId) => {
                            setActiveEpisodeId(epId);
                            setSelectedShotId("");
                            setPanelTab("compose");
                            void loadEpisode(epId);
                        }}
                        onCreateEpisode={handleCreateEpisode}
                        onDeleteEpisode={handleDeleteEpisode}
                        onAdaptVolume={handleAdaptVolume}
                        onEnqueueEpisodes={handleEnqueueEpisodes}
                        onPauseQueue={() => handleQueueControl("pause")}
                        onResumeQueue={() => handleQueueControl("resume")}
                        onClearQueue={() => handleQueueControl("clear")}
                    />

                    {/* Shared Assets Bible */}
                    <div className="flex min-h-0 flex-1 flex-col p-3">
                        <div className="mb-2 flex items-center justify-between gap-1">
                            <span className="text-xs font-semibold text-foreground">全剧设定集 ({assets.length})</span>
                            <div className="flex items-center gap-0.5">
                                {assets.some((a) => !a.locked && !a.imageStorageKey && a.status !== "generating") ? (
                                    <Button size="small" type="text" icon={<Sparkles className="size-3" />} loading={busyKey === "assets:batch"} onClick={() => void handleGeneratePendingAssets()}>
                                        一键定妆
                                    </Button>
                                ) : null}
                                <Button
                                    size="small"
                                    type="text"
                                    icon={<Plus className="size-3.5" />}
                                    onClick={() => {
                                        setEditingAsset(null);
                                        setNewAssetKind("character");
                                        setAssetModalOpen(true);
                                    }}
                                >
                                    新建
                                </Button>
                            </div>
                        </div>
                        <div className="thin-scrollbar flex flex-1 flex-col gap-2 overflow-y-auto pr-0.5">
                            {assets.length === 0 ? (
                                <div className="rounded-xl border border-dashed border-border p-4 text-center text-[11px] leading-relaxed text-muted-foreground">粘贴剧本点击「一键全自动生成」将自动提取并建立跨集角色与场景资产库</div>
                            ) : (
                                assets.map((asset) => {
                                    const KindIcon = asset.kind === "character" ? User : asset.kind === "scene" ? MapPin : Box;
                                    return (
                                        <div
                                            key={asset.id}
                                            onClick={() => {
                                                setEditingAsset(asset);
                                                setAssetModalOpen(true);
                                            }}
                                            className="group flex cursor-pointer items-center gap-2.5 rounded-xl border border-border bg-card p-2 transition hover:border-primary/45"
                                        >
                                            <div className="relative size-11 shrink-0 overflow-hidden rounded-lg bg-muted">
                                                {asset.imageStorageKey ? (
                                                    <img src={workspaceFileUrl(asset.imageStorageKey, userId, organizationId, "thumb")} alt={asset.name} className="h-full w-full object-cover" />
                                                ) : (
                                                    <div className="flex h-full w-full items-center justify-center text-muted-foreground">
                                                        {asset.status === "generating" || busyKey === `asset:${asset.id}` ? <Loader2 className="size-4 animate-spin text-primary" /> : <KindIcon className="size-4 opacity-50" />}
                                                    </div>
                                                )}
                                            </div>
                                            <div className="flex min-w-0 flex-1 flex-col gap-0.5">
                                                <div className="flex items-center gap-1">
                                                    <span className="truncate text-xs font-medium text-foreground">{asset.name}</span>
                                                    {asset.locked ? <Lock className="size-3 shrink-0 text-primary" /> : null}
                                                    {asset.refAudioStorageKey ? <Mic className="size-3 shrink-0 text-emerald-500" /> : null}
                                                </div>
                                                <Tooltip title={asset.status === "failed" && asset.errorMessage ? asset.errorMessage : undefined}>
                                                    <span className={cn("truncate text-[11px]", asset.status === "failed" ? "text-destructive" : "text-muted-foreground")}>
                                                        {asset.kind === "character" ? "角色" : asset.kind === "scene" ? "场景" : "道具"} ·{" "}
                                                        {asset.imageStorageKey
                                                            ? "已定妆"
                                                            : asset.status === "generating"
                                                              ? `生成中 ${formatElapsed(elapsedSecondsSince(asset.updatedAt, nowMs))}`
                                                              : asset.status === "failed"
                                                                ? "生成失败（点右侧重试）"
                                                                : "待定妆"}
                                                    </span>
                                                </Tooltip>
                                            </div>
                                            <div
                                                className={cn(
                                                    "flex items-center gap-0.5 transition",
                                                    asset.status === "failed" || (asset.status === "generating" && elapsedSecondsSince(asset.updatedAt, nowMs) >= 90) ? "opacity-100" : "opacity-0 group-hover:opacity-100",
                                                )}
                                                onClick={(e) => e.stopPropagation()}
                                            >
                                                <Tooltip title={asset.status === "generating" ? "强制重新生成（换号重试）" : asset.imageStorageKey ? "重绘定妆图" : "生成定妆锚点图"}>
                                                    <Button
                                                        size="small"
                                                        type="text"
                                                        icon={asset.status === "generating" || asset.status === "failed" ? <RefreshCw className="size-3.5 text-primary" /> : <Sparkles className="size-3.5 text-primary" />}
                                                        loading={busyKey === `asset:${asset.id}`}
                                                        onClick={() => void handleQuickGenAsset(asset.id)}
                                                    />
                                                </Tooltip>
                                                <Popconfirm
                                                    title={`删除设定「${asset.name}」？`}
                                                    onConfirm={() => {
                                                        void deleteDramaAsset(asset.id).then(() => {
                                                            setAssets((prev) => prev.filter((a) => a.id !== asset.id));
                                                            message.success("设定已删除");
                                                        });
                                                    }}
                                                >
                                                    <Button size="small" type="text" danger icon={<Trash2 className="size-3" />} />
                                                </Popconfirm>
                                            </div>
                                        </div>
                                    );
                                })
                            )}
                        </div>
                    </div>
                </aside>

                {/* Center Main Area: Script Card + Storyboard Shot Cards */}
                <section className="thin-scrollbar flex min-w-0 flex-1 flex-col gap-4 overflow-y-auto p-4">
                    {episode ? (
                        <>
                            {/* Live Pipeline Status Banner */}
                            {episode.status === "running" || episode.pipelineError || episode.pipelineMessage || needReview ? (
                                <div
                                    className={cn(
                                        "flex flex-wrap items-center justify-between gap-3 rounded-xl border px-3.5 py-2.5 text-xs",
                                        episode.status === "running"
                                            ? "border-primary/40 bg-primary/10 text-foreground"
                                            : episode.status === "failed"
                                              ? "border-destructive/40 bg-destructive/10 text-destructive"
                                              : "border-border bg-card text-muted-foreground",
                                    )}
                                >
                                    <div className="flex min-w-0 items-center gap-2">
                                        {episode.status === "running" ? (
                                            <Loader2 className="size-4 shrink-0 animate-spin text-primary" />
                                        ) : episode.status === "failed" ? (
                                            <AlertCircle className="size-4 shrink-0 text-destructive" />
                                        ) : needReview || episode.status === "cancelled" ? (
                                            <AlertCircle className="size-4 shrink-0 text-amber-500" />
                                        ) : (
                                            <CheckCircle2 className="size-4 shrink-0 text-emerald-500" />
                                        )}
                                        <span className="break-words">
                                            {episode.pipelineError ||
                                                (needReview
                                                    ? `质检通过 ${shots.length - missingVideos - pendingChecks.length}/${shots.length} 镜 · ${pendingChecks.length} 镜待复核${missingVideos ? ` · ${missingVideos} 镜缺视频` : ""}`
                                                    : episode.pipelineMessage)}
                                        </span>
                                    </div>
                                    {needReview && pendingChecks.length > 0 ? (
                                        <Tooltip title="仅核对未通过且未锁定的镜头，不生成图片、视频或配音。视觉模型按现有配置计费。">
                                            <Button size="small" icon={<RefreshCw className="size-3.5" />} disabled={!!busyKey || pendingChecks.every((s) => s.locked)} onClick={() => void handleRunPipeline(false, true)}>
                                                仅重试质检
                                            </Button>
                                        </Tooltip>
                                    ) : null}
                                    {episode.status === "running" ? <span className="shrink-0 text-[11px] opacity-75">后台执行中 · 可放心关闭页面</span> : null}
                                </div>
                            ) : null}

                            {/* Script Input Card */}
                            <div className="flex flex-col gap-2.5 rounded-2xl border border-border bg-card p-3.5">
                                <div className="flex items-center justify-between gap-2">
                                    <button type="button" onClick={() => setScriptExpanded((v) => !v)} className="flex cursor-pointer items-center gap-2 text-left">
                                        <Wand2 className="size-4 text-primary" />
                                        <span className="text-sm font-semibold leading-none text-foreground">{episode.title} · 剧本输入</span>
                                        {scriptExpanded ? <ChevronUp className="size-4 text-muted-foreground" /> : <ChevronDown className="size-4 text-muted-foreground" />}
                                    </button>
                                    <div className="flex flex-wrap items-center gap-2">
                                        <Button size="small" icon={<Sparkles className="size-3.5" />} loading={busyKey === "pipeline:parse"} disabled={isRunning || busyKey === "pipeline:run"} onClick={() => void handleParseScriptOnly()}>
                                            AI 拆镜（先审再拍）
                                        </Button>
                                        <Button
                                            size="small"
                                            type="primary"
                                            icon={<Play className="size-3.5" />}
                                            loading={busyKey === "pipeline:run"}
                                            disabled={isRunning || busyKey === "pipeline:parse"}
                                            onClick={() => void handleRunPipeline(shots.length === 0)}
                                        >
                                            一键后台出片
                                        </Button>
                                    </div>
                                </div>
                                {scriptExpanded ? (
                                    <>
                                        {episode.sourceChapterRange || episode.hookNote ? (
                                            <div className="flex flex-wrap items-center gap-2 rounded-lg bg-muted/40 px-2.5 py-1.5 text-[11px] text-muted-foreground">
                                                {episode.sourceChapterRange ? (
                                                    <Tag color="blue" className="!mr-0">
                                                        {episode.sourceChapterRange}
                                                    </Tag>
                                                ) : null}
                                                {episode.hookNote ? <span className="line-clamp-2">{episode.hookNote}</span> : null}
                                            </div>
                                        ) : null}
                                        <Input.TextArea
                                            rows={4}
                                            value={scriptDraft}
                                            onChange={(e) => setScriptDraft(e.target.value)}
                                            onBlur={() => void saveScriptIfDirty()}
                                            placeholder="粘贴一集小说片段、故事大纲或完整对白剧本（建议 200–1500 字）... 粘贴后直接点「一键后台出片」，系统自动拆镜、生成角色定妆、首帧、连续视频与质检对时；拍完后可在右侧 0 等待无缝连播并在浏览器本地导出 MP4（不占服务器内存）。"
                                        />
                                    </>
                                ) : null}
                            </div>

                            {/* Storyboard Shots Header */}
                            <div className="flex items-center justify-between gap-2">
                                <div className="flex items-center gap-2">
                                    <span className="text-sm font-semibold text-foreground">分镜工作台 ({shots.length} 镜)</span>
                                    <span className="text-xs text-muted-foreground">点击任意分镜卡片在右侧精调</span>
                                </div>
                                <Button size="small" icon={<Plus className="size-3.5" />} onClick={() => void handleAddShot()}>
                                    手动加镜
                                </Button>
                            </div>

                            {/* Storyboard Shot Cards */}
                            {shots.length === 0 ? (
                                <div className="flex flex-col items-center justify-center gap-3 rounded-2xl border border-dashed border-border bg-card/50 py-14 text-center">
                                    <Empty description="暂无分镜，在上方粘贴剧本并点击「一键后台出片」或「AI 拆镜」" />
                                </div>
                            ) : (
                                <div className="flex flex-col gap-3 pb-8">
                                    {shots.map((shot, idx) => {
                                        const isSelected = shot.id === selectedShotId;
                                        const sceneAsset = assetsById.get(shot.sceneAssetId);
                                        const charAssets = (shot.characterAssetIds || []).map((id) => assetsById.get(id)).filter((a): a is DramaAsset => Boolean(a));
                                        const takeCount = (shot.takes || []).filter((t) => t.kind === "video" && t.status === "success").length;
                                        const shotBusy = shot.status === "keyframe_running" || shot.status === "video_running" || shot.status === "inspecting";
                                        return (
                                            <div
                                                key={shot.id}
                                                onClick={() => {
                                                    setSelectedShotId(shot.id);
                                                    setPanelTab("shot");
                                                }}
                                                className={cn("flex cursor-pointer flex-col gap-3 rounded-2xl border bg-card p-3.5 transition sm:flex-row", isSelected ? "border-primary ring-1 ring-primary/25" : "border-border hover:border-primary/40")}
                                            >
                                                {/* Media Strip: Keyframe + Video */}
                                                <div className="flex shrink-0 gap-2.5">
                                                    <div className="relative h-36 w-24 overflow-hidden rounded-xl border border-border bg-muted/40">
                                                        {shot.keyframeStorageKey ? (
                                                            <img src={workspaceFileUrl(shot.keyframeStorageKey, userId, organizationId, "thumb")} alt={shot.title} className="h-full w-full object-cover" />
                                                        ) : (
                                                            <div className="flex h-full w-full flex-col items-center justify-center gap-1 p-1 text-center text-[10px] text-muted-foreground">
                                                                {shot.status === "keyframe_running" ? (
                                                                    <Loader2 className="size-4 animate-spin text-primary" />
                                                                ) : shot.continueFromPrev ? (
                                                                    <>
                                                                        <Link2 className="size-4 text-primary" />
                                                                        <span>尾帧接力</span>
                                                                    </>
                                                                ) : (
                                                                    <>
                                                                        <ImagePlus className="size-4 opacity-50" />
                                                                        <span>待出首帧</span>
                                                                    </>
                                                                )}
                                                            </div>
                                                        )}
                                                        <span className="absolute bottom-1 left-1 rounded bg-black/65 px-1.5 py-0.5 text-[10px] text-white">首帧</span>
                                                    </div>

                                                    <div className="relative h-36 w-24 overflow-hidden rounded-xl border border-border bg-black/90" onClick={(e) => e.stopPropagation()}>
                                                        {shot.videoStorageKey ? (
                                                            <video key={shot.videoStorageKey} controls preload="metadata" src={workspaceFileUrl(shot.videoStorageKey, userId, organizationId)} className="h-full w-full object-cover" />
                                                        ) : (
                                                            <div className="flex h-full w-full flex-col items-center justify-center gap-1 p-1 text-center text-[10px] text-white/60">
                                                                {shot.status === "video_running" ? (
                                                                    <>
                                                                        <Loader2 className="size-4 animate-spin text-primary" />
                                                                        <span>开拍中</span>
                                                                    </>
                                                                ) : (
                                                                    <>
                                                                        <Video className="size-4 opacity-50" />
                                                                        <span>待开拍</span>
                                                                    </>
                                                                )}
                                                            </div>
                                                        )}
                                                        {takeCount > 0 ? (
                                                            <span className="pointer-events-none absolute left-1 top-1 rounded bg-black/70 px-1.5 py-0.5 text-[10px] text-white">
                                                                {takeCount} 版 · {shot.videoDurationMs > 0 ? `${(shot.videoDurationMs / 1000).toFixed(1)}s` : `${shot.durationSec}s`}
                                                            </span>
                                                        ) : null}
                                                    </div>
                                                </div>

                                                {/* Shot Info & Quick Buttons */}
                                                <div className="flex min-w-0 flex-1 flex-col gap-2">
                                                    <div className="flex flex-wrap items-center justify-between gap-2">
                                                        <div className="flex flex-wrap items-center gap-1.5">
                                                            <span className="inline-flex h-5 items-center rounded-md bg-primary/12 px-1.5 text-[11px] font-bold text-primary">#{shot.sortOrder}</span>
                                                            <span className="text-sm font-semibold text-foreground">{shot.title}</span>
                                                            {shot.continueFromPrev ? (
                                                                <Tag color="cyan" className="!mr-0">
                                                                    尾帧接力
                                                                </Tag>
                                                            ) : null}
                                                            {shotBusy ? (
                                                                <Tag color="processing">
                                                                    {shot.status === "keyframe_running" ? "出首帧" : shot.status === "video_running" ? "拍视频" : "质检"} {formatElapsed(elapsedSecondsSince(shot.updatedAt, nowMs))}
                                                                </Tag>
                                                            ) : null}
                                                            {shot.status === "failed" ? <Tag color="error">失败</Tag> : null}
                                                            {shot.inspectStatus === "passed" ? <Tag color="success">{shot.inspectVerdict === "trim" ? "已裁切" : "质检通过"}</Tag> : null}
                                                            {shot.inspectStatus === "needs_revision" ? <Tag color="warning">{shot.inspectVerdict === "review_audio" ? "核对声音" : "需返工"}</Tag> : null}
                                                            {shot.videoStorageKey && (!shot.inspectStatus || shot.inspectStatus === "unavailable") ? <Tag color="warning">{shot.inspectStatus === "unavailable" ? "质检未完成" : "待质检"}</Tag> : null}
                                                        </div>

                                                        <div className="flex items-center gap-1" onClick={(e) => e.stopPropagation()}>
                                                            <Tooltip title={shot.locked ? "已锁定（全自动跳过）" : "锁定该镜"}>
                                                                <Button
                                                                    size="small"
                                                                    type={shot.locked ? "primary" : "text"}
                                                                    icon={shot.locked ? <Lock className="size-3.5" /> : <Unlock className="size-3.5" />}
                                                                    onClick={() => void handleUpdateShot(shot.id, { locked: !shot.locked })}
                                                                />
                                                            </Tooltip>
                                                            <Button size="small" type="text" disabled={idx === 0} icon={<ArrowUp className="size-3.5" />} onClick={() => void handleMoveShot(idx, -1)} />
                                                            <Button size="small" type="text" disabled={idx === shots.length - 1} icon={<ArrowDown className="size-3.5" />} onClick={() => void handleMoveShot(idx, 1)} />
                                                        </div>
                                                    </div>

                                                    {/* Bound Assets */}
                                                    <div className="flex flex-wrap items-center gap-1.5">
                                                        {sceneAsset ? (
                                                            <span className="inline-flex items-center gap-1 rounded-full border border-border bg-muted/40 px-2 py-0.5 text-[11px] text-foreground">
                                                                <MapPin className="size-3 text-primary" />
                                                                {sceneAsset.name}
                                                            </span>
                                                        ) : null}
                                                        {charAssets.map((c) => (
                                                            <span key={c.id} className="inline-flex items-center gap-1 rounded-full border border-border bg-muted/40 px-2 py-0.5 text-[11px] text-foreground">
                                                                <User className="size-3 text-primary" />
                                                                {c.name}
                                                            </span>
                                                        ))}
                                                        <span className="text-[11px] text-muted-foreground">
                                                            {shot.durationSec}s{shot.cameraMove ? ` · ${shot.cameraMove}` : ""}
                                                        </span>
                                                    </div>

                                                    <p className="m-0 line-clamp-2 text-xs leading-relaxed text-muted-foreground">{shot.visualPrompt || "未填写画面动作描写"}</p>
                                                    {shot.dialogue ? (
                                                        <p className="m-0 flex items-center gap-1.5 rounded-md bg-muted/40 px-2 py-1 text-xs text-foreground">
                                                            {shot.dialogueMode === "voiceover" ? (
                                                                <Tag color="purple" className="!mr-0 shrink-0">
                                                                    旁白
                                                                </Tag>
                                                            ) : null}
                                                            <span className="truncate">「{shot.dialogue}」</span>
                                                        </p>
                                                    ) : null}
                                                    {shot.errorMessage ? <p className="m-0 text-xs text-destructive">{shot.errorMessage}</p> : null}
                                                    {shot.inspectSummary && shot.inspectStatus !== "passed" ? <p className="m-0 line-clamp-2 text-xs leading-relaxed text-muted-foreground">{shot.inspectSummary}</p> : null}

                                                    {/* Bottom Action Bar */}
                                                    <div className="mt-auto flex flex-wrap items-center gap-1.5 pt-1" onClick={(e) => e.stopPropagation()}>
                                                        <Button
                                                            size="small"
                                                            icon={<ImagePlus className="size-3" />}
                                                            loading={busyKey === `kf:${shot.id}`}
                                                            onClick={() => void runShotAction(`kf:${shot.id}`, () => generateDramaShotKeyframe(shot.id), "已提交后台生成首帧，完成后自动刷新")}
                                                        >
                                                            首帧
                                                        </Button>
                                                        <Button
                                                            size="small"
                                                            type="primary"
                                                            ghost
                                                            icon={<Video className="size-3" />}
                                                            loading={busyKey === `vid:${shot.id}`}
                                                            onClick={() => void runShotAction(`vid:${shot.id}`, () => generateDramaShotVideo(shot.id), "已提交后台拍视频，完成后自动显示")}
                                                        >
                                                            {shot.videoStorageKey ? "重拍" : "拍视频"}
                                                        </Button>
                                                        <Button
                                                            size="small"
                                                            icon={<Mic className="size-3" />}
                                                            loading={busyKey === `aud:${shot.id}`}
                                                            onClick={() => void runShotAction(`aud:${shot.id}`, () => generateDramaShotAudio(shot.id), "角色配音已生成")}
                                                        >
                                                            配音
                                                        </Button>
                                                        <Button
                                                            size="small"
                                                            icon={<ShieldCheck className="size-3" />}
                                                            loading={busyKey === `ins:${shot.id}`}
                                                            disabled={!shot.videoStorageKey}
                                                            onClick={() => void runShotAction(`ins:${shot.id}`, async () => (await inspectDramaShot(shot.id)).shot, "质检与对时已完成")}
                                                        >
                                                            质检
                                                        </Button>
                                                        <Button size="small" icon={<ExternalLink className="size-3" />} loading={busyKey === `canvas:${shot.id}`} onClick={() => void handleSendToCanvas(shot.id)}>
                                                            画布精修
                                                        </Button>
                                                        {shot.canvasProjectId ? (
                                                            <Button size="small" icon={<RefreshCw className="size-3" />} loading={busyKey === `sync:${shot.id}`} onClick={() => void handleSyncFromCanvas(shot.id)}>
                                                                回写画布
                                                            </Button>
                                                        ) : null}
                                                    </div>
                                                </div>
                                            </div>
                                        );
                                    })}
                                </div>
                            )}
                        </>
                    ) : volumes.length > 0 ? (
                        <div className="flex flex-1 flex-col items-center justify-center gap-4 rounded-2xl border border-dashed border-border bg-card/50 p-8 text-center">
                            <div className="flex size-12 items-center justify-center rounded-2xl bg-primary/12 text-primary">
                                <BookOpen className="size-6" />
                            </div>
                            <div className="flex max-w-md flex-col gap-1.5">
                                <h3 className="m-0 text-base font-semibold text-foreground">
                                    原著已导入（共 {volumes.length} 卷 · {assets.length} 个设定）
                                </h3>
                                {volumes[0]?.status === "failed" ? (
                                    <p role="status" className="m-0 text-sm leading-relaxed text-destructive wrap-anywhere">
                                        {volumes[0].adaptError || "编剧中断"}。{volumes[0].canResume ? "已保存编剧进度，可从未完成的部分继续。" : "原著仍在，无需重新导入。"}
                                    </p>
                                ) : (
                                    <p className="m-0 text-xs leading-relaxed text-muted-foreground">先为角色定妆，再按卷编写分集。整卷完成后会自动更新目录，试拍第一集确认画风后即可加入连拍队列。</p>
                                )}
                            </div>
                            <div className="flex flex-wrap items-center justify-center gap-2">
                                {volumes[0] && volumes[0].chapterCount > 0 ? (
                                    <Button
                                        type="primary"
                                        icon={<Wand2 className="size-3.5" />}
                                        loading={volumes[0].status === "adapting" || busyKey === `vol:${volumes[0].id}`}
                                        onClick={() => void handleAdaptVolume(volumes[0].id, volumes[0].paceMode === "standard" ? "standard" : "fast", volumes[0].resumeReplaceUnstarted ?? true)}
                                    >
                                        {volumes[0].status === "adapting" ? volumes[0].adaptMessage || "AI 编剧中..." : volumes[0].status === "failed" ? (volumes[0].canResume ? "继续第 1 卷编剧" : "重试第 1 卷分集") : "第 1 卷 · 启动 AI 短剧分集"}
                                    </Button>
                                ) : null}
                                {assets.some((a) => !a.locked && !a.imageStorageKey && a.status !== "generating") ? (
                                    <Button icon={<Sparkles className="size-3.5" />} loading={busyKey === "assets:batch"} onClick={() => void handleGeneratePendingAssets()}>
                                        一键批量定妆 ({assets.filter((a) => !a.locked && !a.imageStorageKey).length})
                                    </Button>
                                ) : null}
                            </div>
                        </div>
                    ) : (
                        <div className="flex flex-1 items-center justify-center">
                            <Empty description="请在左侧新建分集或点击顶部「导入原著」上传小说/表格" />
                        </div>
                    )}
                </section>

                {/* Right Panel: Episode MP4 Preview & Shot Inspector */}
                {episode ? (
                    <DramaShotInspector
                        project={project}
                        episode={episode}
                        assets={assets}
                        shots={shots}
                        shot={selectedShot}
                        panelTab={panelTab}
                        onPanelTabChange={setPanelTab}
                        onSelectShot={(id) => {
                            setSelectedShotId(id);
                            setPanelTab("shot");
                        }}
                        busyKey={busyKey}
                        onUpdateEpisode={handleUpdateEpisode}
                        onUpdateShot={handleUpdateShot}
                        onDeleteShot={handleDeleteShot}
                        onSelectTake={async (shotId, takeId) => {
                            await runShotAction(`take:${shotId}`, () => selectDramaShotTake(shotId, takeId), "已切换分镜采用版本");
                        }}
                        onGenerateKeyframe={(shotId) => runShotAction(`kf:${shotId}`, () => generateDramaShotKeyframe(shotId), "已提交后台生成首帧，完成后自动刷新")}
                        onGenerateVideo={(shotId) => runShotAction(`vid:${shotId}`, () => generateDramaShotVideo(shotId), "已提交后台拍视频，完成后自动显示")}
                        onGenerateAudio={(shotId) => runShotAction(`aud:${shotId}`, () => generateDramaShotAudio(shotId), "角色配音已生成")}
                        onInspectShot={(shotId) => runShotAction(`ins:${shotId}`, async () => (await inspectDramaShot(shotId)).shot, "质检与对时已完成")}
                        onSendToCanvas={handleSendToCanvas}
                        onSyncFromCanvas={handleSyncFromCanvas}
                    />
                ) : null}
            </div>

            <DramaProjectModal open={projectModalOpen} presets={presets} initial={project} submitting={busyKey === "project:save"} onCancel={() => setProjectModalOpen(false)} onSubmit={handleUpdateProject} />

            <DramaBookImportModal
                open={importModalOpen}
                presets={presets}
                projectId={project.id}
                hasExistingVolumes={volumes.length > 0}
                onCancel={() => setImportModalOpen(false)}
                onImported={(detail) => {
                    setImportModalOpen(false);
                    setProject(detail.project);
                    setAssets(detail.assets || []);
                    setVolumes(detail.volumes || []);
                    setEpisodes(detail.episodes || []);
                }}
            />

            <DramaAssetModal
                open={assetModalOpen}
                projectId={project.id}
                initial={liveEditingAsset}
                defaultKind={newAssetKind}
                onCancel={() => {
                    setAssetModalOpen(false);
                    setEditingAsset(null);
                }}
                onSaved={(saved) => {
                    setAssets((prev) => {
                        const exists = prev.some((a) => a.id === saved.id);
                        return exists ? prev.map((a) => (a.id === saved.id ? saved : a)) : [...prev, saved];
                    });
                    setEditingAsset(saved);
                }}
            />
        </div>
    );
}
