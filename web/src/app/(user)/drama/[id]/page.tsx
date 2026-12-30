"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useParams, useRouter } from "next/navigation";
import { App, Button, Drawer, Empty, Segmented, Spin, Tooltip } from "antd";
import { AlertCircle, BookOpen, CheckCircle2, GalleryVerticalEnd, LayoutGrid, LayoutList, Loader2, Plus, RefreshCw, Sparkles, Wand2 } from "lucide-react";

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
    type DramaProject,
    type DramaShot,
    type DramaStylePreset,
    type DramaVolume,
    type SaveDramaEpisodePayload,
    type SaveDramaProjectPayload,
    type SaveDramaShotPayload,
} from "@/services/api/drama";
import { useUserStore } from "@/stores/use-user-store";
import { DramaAssetModal } from "../components/drama-asset-modal";
import { DramaAssetPanel } from "../components/drama-asset-panel";
import { DramaBookImportModal } from "../components/drama-book-import-modal";
import { matchesShotFilter, stageIndex, type ShotFilterKey } from "../components/drama-layout-utils";
import { DramaProjectModal } from "../components/drama-project-modal";
import { DramaScriptPanel } from "../components/drama-script-panel";
import { DramaShotCard } from "../components/drama-shot-card";
import { DramaShotWall } from "../components/drama-shot-wall";
import { DramaShotInspector } from "../components/drama-shot-inspector";
import { DramaStudioHeader } from "../components/drama-studio-header";
import { DramaVolumePanel } from "../components/drama-volume-panel";

type ViewportTier = "desktop" | "laptop" | "compact";

const DRAWER_BODY_STYLE = { padding: 0, display: "flex", flexDirection: "column" as const, overflow: "hidden" };

export default function DramaStudioPage() {
    const params = useParams<{ id: string }>();
    const router = useRouter();
    const { message } = App.useApp();
    const projectId = String(params?.id || "");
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
    const [leftTab, setLeftTab] = useState<"episodes" | "assets">("episodes");
    const [scriptDraft, setScriptDraft] = useState("");
    const [scriptExpandOverride, setScriptExpandOverride] = useState<{ episodeId: string; expanded: boolean } | null>(null);
    const [shotFilter, setShotFilter] = useState<ShotFilterKey>("all");
    const [shotViewMode, setShotViewMode] = useState<"list" | "grid" | "wall">("list");
    const [loading, setLoading] = useState(true);
    const [busyKey, setBusyKey] = useState<string | null>(null);
    const [nowMs, setNowMs] = useState(() => Date.now());

    // SSR-safe responsive 3-tier layout state (default "desktop" matches SSR CSS breakpoints with zero hydration mismatch)
    const [viewportTier, setViewportTier] = useState<ViewportTier>("desktop");
    const [leftInlineOpen, setLeftInlineOpen] = useState(true);
    const [leftDrawerOpen, setLeftDrawerOpen] = useState(false);
    const [rightInlineOpen, setRightInlineOpen] = useState(true);
    const [rightDrawerOpen, setRightDrawerOpen] = useState(false);

    const [projectModalOpen, setProjectModalOpen] = useState(false);
    const [importModalOpen, setImportModalOpen] = useState(false);
    const [assetModalOpen, setAssetModalOpen] = useState(false);
    const [editingAsset, setEditingAsset] = useState<DramaAsset | null>(null);
    const [newAssetKind, setNewAssetKind] = useState<DramaAssetKind>("character");
    const pollInFlightRef = useRef(false);
    const projectPollRef = useRef(false);

    useEffect(() => {
        const mqDesktop = window.matchMedia("(min-width: 1440px)");
        const mqLaptop = window.matchMedia("(min-width: 1024px)");
        const syncTier = () => {
            if (mqDesktop.matches) {
                setViewportTier("desktop");
                setLeftDrawerOpen(false);
                setRightDrawerOpen(false);
            } else if (mqLaptop.matches) {
                setViewportTier("laptop");
                setRightDrawerOpen(false);
            } else {
                setViewportTier("compact");
            }
        };
        syncTier();
        mqDesktop.addEventListener("change", syncTier);
        mqLaptop.addEventListener("change", syncTier);
        return () => {
            mqDesktop.removeEventListener("change", syncTier);
            mqLaptop.removeEventListener("change", syncTier);
        };
    }, []);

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
    const liveEditingAsset = useMemo(() => (editingAsset ? assetsById.get(editingAsset.id) || editingAsset : null), [assetsById, editingAsset]);

    const { pendingCount, reviewCount, passedCount, filteredShots, pendingChecks, missingVideos } = useMemo(() => {
        let pending = 0;
        let review = 0;
        let passed = 0;
        const checks: DramaShot[] = [];
        for (const s of shots) {
            if (!s.videoStorageKey) {
                pending += 1;
            } else if (s.inspectStatus === "passed" && s.status === "ready") {
                passed += 1;
            } else {
                review += 1;
                checks.push(s);
            }
        }
        const filtered = shotFilter === "all" ? shots : shots.filter((s) => matchesShotFilter(s, shotFilter));
        return {
            pendingCount: pending,
            reviewCount: review,
            passedCount: passed,
            filteredShots: filtered,
            pendingChecks: checks,
            missingVideos: pending,
        };
    }, [shotFilter, shots]);

    const shotIndexById = useMemo(() => new Map(shots.map((s, idx) => [s.id, idx])), [shots]);

    const saveScriptIfDirty = useCallback(async () => {
        if (!episode || scriptDraft === (episode.script || "")) return;
        const updated = await updateDramaEpisode(episode.id, { script: scriptDraft });
        setEpisode(updated);
    }, [episode, scriptDraft]);

    const handleRunPipeline = useCallback(
        async (reparseScript = false, inspectOnly = false) => {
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
        },
        [busyKey, episode, message, saveScriptIfDirty],
    );

    const handleCancelPipeline = useCallback(async () => {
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
    }, [episode, loadEpisode, message]);

    const handleParseScriptOnly = useCallback(async () => {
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
    }, [busyKey, episode, message, saveScriptIfDirty]);

    const handleCreateEpisode = useCallback(async () => {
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
    }, [loadEpisode, message, project]);

    const handleDeleteEpisode = useCallback(
        async (epId: string) => {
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
        },
        [activeEpisodeId, episodes, loadEpisode, message],
    );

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

    const handleUpdateEpisode = useCallback(
        async (payload: SaveDramaEpisodePayload) => {
            if (!episode) return;
            try {
                const updated = await updateDramaEpisode(episode.id, payload);
                setEpisode(updated);
                setEpisodes((prev) => prev.map((e) => (e.id === updated.id ? { ...e, ...updated } : e)));
            } catch (error) {
                message.error(error instanceof Error ? error.message : "更新分集失败");
            }
        },
        [episode, message],
    );

    const handleAddShot = async () => {
        if (!episode) return;
        try {
            const created = await createDramaShot(episode.id, { visualPrompt: "" });
            setShots((prev) => [...prev, created]);
            setSelectedShotId(created.id);
            setPanelTab("shot");
            if (viewportTier === "compact") setRightDrawerOpen(true);
            else if (!rightInlineOpen) setRightInlineOpen(true);
        } catch (error) {
            message.error(error instanceof Error ? error.message : "新增分镜失败");
        }
    };

    const replaceShotInList = useCallback((updated: DramaShot) => {
        setShots((prev) => prev.map((s) => (s.id === updated.id ? updated : s)));
    }, []);

    const handleUpdateShot = useCallback(
        async (shotId: string, payload: SaveDramaShotPayload, options?: { silent?: boolean }) => {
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
        },
        [loadEpisode, message, replaceShotInList],
    );

    const handleDeleteShot = useCallback(
        async (shotId: string) => {
            try {
                await deleteDramaShot(shotId);
                setShots((prev) => prev.filter((s) => s.id !== shotId));
                if (episode) await loadEpisode(episode.id, true);
                setSelectedShotId((prev) => {
                    if (prev === shotId) {
                        setPanelTab("compose");
                        return "";
                    }
                    return prev;
                });
                message.success("分镜已删除");
            } catch (error) {
                message.error(error instanceof Error ? error.message : "删除分镜失败");
            }
        },
        [episode, loadEpisode, message],
    );

    const handleMoveShot = useCallback(
        async (index: number, delta: -1 | 1) => {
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
        },
        [episode, loadEpisode, message, shots],
    );

    const runShotAction = useCallback(
        async (key: string, fn: () => Promise<DramaShot>, okMsg: string) => {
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
        },
        [loadEpisode, message, replaceShotInList],
    );

    const handleSendToCanvas = useCallback(
        async (shotId: string) => {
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
        },
        [message, project, router],
    );

    const handleSyncFromCanvas = useCallback(
        async (shotId: string) => {
            await runShotAction(`sync:${shotId}`, () => syncDramaShotFromCanvas(shotId), "已从画布同步最新精修视频");
        },
        [runShotAction],
    );

    const handleQuickGenAsset = useCallback(
        async (assetId: string) => {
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
        },
        [message],
    );

    const handleDeleteAsset = useCallback(
        async (assetId: string) => {
            try {
                await deleteDramaAsset(assetId);
                setAssets((prev) => prev.filter((a) => a.id !== assetId));
                message.success("设定已删除");
            } catch (error) {
                message.error(error instanceof Error ? error.message : "删除设定失败");
            }
        },
        [message],
    );

    const handleGeneratePendingAssets = useCallback(async () => {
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
    }, [message, project, refreshProjectOverview]);

    const handleAdaptVolume = useCallback(
        async (volumeId: string, paceMode: "fast" | "standard", replaceUnstarted: boolean) => {
            setBusyKey(`vol:${volumeId}`);
            try {
                const updated = await adaptDramaVolume(volumeId, { paceMode, replaceUnstarted });
                setVolumes((prev) =>
                    prev.map((v) =>
                        v.id === updated.id
                            ? {
                                  ...v,
                                  status: updated.status,
                                  paceMode: updated.paceMode,
                                  adaptError: updated.adaptError,
                                  adaptMessage: updated.adaptMessage,
                                  canResume: updated.canResume,
                              }
                            : v,
                    ),
                );
                message.success("已启动后台编剧，完成后会自动更新分集目录");
            } catch (error) {
                message.error(error instanceof Error ? error.message : "启动卷级编剧失败");
            } finally {
                setBusyKey(null);
            }
        },
        [message],
    );

    const handleEnqueueEpisodes = useCallback(
        async (episodeIds: string[]) => {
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
        },
        [message, project, refreshProjectOverview],
    );

    const handleQueueControl = useCallback(
        async (action: "pause" | "resume" | "clear") => {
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
        },
        [message, project, refreshProjectOverview],
    );

    const handleSelectEpisode = useCallback(
        (epId: string) => {
            setActiveEpisodeId(epId);
            setSelectedShotId("");
            setPanelTab("compose");
            setShotFilter("all");
            if (viewportTier !== "desktop") setLeftDrawerOpen(false);
            void loadEpisode(epId);
        },
        [loadEpisode, viewportTier],
    );

    const handleSelectShot = useCallback(
        (shotId: string) => {
            setSelectedShotId(shotId);
            setPanelTab("shot");
            if (viewportTier === "compact") setRightDrawerOpen(true);
            else if (!rightInlineOpen) setRightInlineOpen(true);
        },
        [rightInlineOpen, viewportTier],
    );

    const handleToggleLeft = useCallback(() => {
        if (viewportTier === "desktop") setLeftInlineOpen((v) => !v);
        else setLeftDrawerOpen((v) => !v);
    }, [viewportTier]);

    const handleToggleRight = useCallback(() => {
        if (viewportTier === "compact") setRightDrawerOpen((v) => !v);
        else setRightInlineOpen((v) => !v);
    }, [viewportTier]);

    const handleBack = useCallback(() => {
        router.push("/drama");
    }, [router]);

    const handleOpenImport = useCallback(() => setImportModalOpen(true), []);
    const handleOpenSettings = useCallback(() => setProjectModalOpen(true), []);

    const handleGenerateKeyframe = useCallback(
        (shotId: string) => {
            void runShotAction(`kf:${shotId}`, () => generateDramaShotKeyframe(shotId), "已提交后台生成首帧，完成后自动刷新");
        },
        [runShotAction],
    );

    const handleGenerateVideo = useCallback(
        (shotId: string) => {
            void runShotAction(`vid:${shotId}`, () => generateDramaShotVideo(shotId), "已提交后台拍视频，完成后自动显示");
        },
        [runShotAction],
    );

    const handleGenerateAudio = useCallback(
        (shotId: string) => {
            void runShotAction(`aud:${shotId}`, () => generateDramaShotAudio(shotId), "角色配音已生成");
        },
        [runShotAction],
    );

    const handleInspectShot = useCallback(
        (shotId: string) => {
            void runShotAction(`ins:${shotId}`, async () => (await inspectDramaShot(shotId)).shot, "质检与对时已完成");
        },
        [runShotAction],
    );

    const handleToggleShotLock = useCallback(
        (shotId: string, locked: boolean) => {
            void handleUpdateShot(shotId, { locked });
        },
        [handleUpdateShot],
    );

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
    const needReview = !isRunning && (pendingChecks.length > 0 || (missingVideos > 0 && shots.length > missingVideos));
    const curStageIdx = needReview ? stageIndex(missingVideos ? "videos" : "inspect") : episode ? stageIndex(episode.pipelineStage) : -1;
    const scriptExpanded = episode ? (scriptExpandOverride?.episodeId === episode.id ? scriptExpandOverride.expanded : shots.length === 0) : true;

    const leftOpen = viewportTier === "desktop" ? leftInlineOpen : leftDrawerOpen;
    const rightOpen = viewportTier === "compact" ? rightDrawerOpen : rightInlineOpen;

    const leftSidebarContent = (
        <div className="flex h-full min-h-0 flex-col overflow-hidden bg-card/60">
            <div className="shrink-0 border-b border-border px-2.5 py-2">
                <Segmented
                    block
                    size="small"
                    value={leftTab}
                    onChange={(v) => setLeftTab(v as "episodes" | "assets")}
                    options={[
                        { label: `分卷分集 (${episodes.length})`, value: "episodes" },
                        { label: `设定集 (${assets.length})`, value: "assets" },
                    ]}
                />
            </div>

            {leftTab === "episodes" ? (
                <DramaVolumePanel
                    volumes={volumes}
                    episodes={episodes}
                    activeEpisodeId={activeEpisodeId}
                    busyKey={busyKey}
                    onSelectEpisode={handleSelectEpisode}
                    onCreateEpisode={handleCreateEpisode}
                    onDeleteEpisode={handleDeleteEpisode}
                    onAdaptVolume={handleAdaptVolume}
                    onEnqueueEpisodes={handleEnqueueEpisodes}
                    onPauseQueue={() => handleQueueControl("pause")}
                    onResumeQueue={() => handleQueueControl("resume")}
                    onClearQueue={() => handleQueueControl("clear")}
                />
            ) : (
                <DramaAssetPanel
                    assets={assets}
                    busyKey={busyKey}
                    nowMs={nowMs}
                    onGeneratePending={handleGeneratePendingAssets}
                    onCreateAsset={(kind) => {
                        setEditingAsset(null);
                        setNewAssetKind(kind);
                        setAssetModalOpen(true);
                    }}
                    onEditAsset={(asset) => {
                        setEditingAsset(asset);
                        setAssetModalOpen(true);
                    }}
                    onQuickGenAsset={handleQuickGenAsset}
                    onDeleteAsset={handleDeleteAsset}
                />
            )}
        </div>
    );

    const rightInspectorNode = episode ? (
        <DramaShotInspector
            project={project}
            episode={episode}
            assets={assets}
            shots={shots}
            shot={selectedShot}
            panelTab={panelTab}
            isVisible={rightOpen}
            onPanelTabChange={setPanelTab}
            onSelectShot={handleSelectShot}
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
    ) : null;

    return (
        <div className="flex h-full flex-col overflow-hidden bg-background text-foreground">
            {/* Single-line 44px Studio Header */}
            <DramaStudioHeader
                project={project}
                episode={episode}
                shotCount={shots.length}
                curStageIdx={curStageIdx}
                isRunning={Boolean(isRunning)}
                busyKey={busyKey}
                leftOpen={leftOpen}
                rightOpen={rightOpen}
                onBack={handleBack}
                onToggleLeft={handleToggleLeft}
                onToggleRight={handleToggleRight}
                onOpenImport={handleOpenImport}
                onOpenSettings={handleOpenSettings}
                onRunPipeline={() => void handleRunPipeline(false)}
                onCancelPipeline={() => void handleCancelPipeline()}
            />

            {/* Route 1 Responsive 3-Tier Body (0 outer scroll) */}
            <div className="flex min-h-0 flex-1 overflow-hidden">
                {/* Left Sidebar: inline >= 1440px, overlay Drawer < 1440px */}
                {viewportTier === "desktop" ? (
                    <aside className={cn("hidden shrink-0 flex-col overflow-hidden border-r border-border", leftInlineOpen ? "min-[1440px]:flex min-[1440px]:w-[260px]" : "")}>{leftInlineOpen ? leftSidebarContent : null}</aside>
                ) : (
                    <Drawer open={leftDrawerOpen} onClose={() => setLeftDrawerOpen(false)} placement="left" size={300} title="分集目录与全剧设定" styles={{ body: DRAWER_BODY_STYLE }}>
                        {leftSidebarContent}
                    </Drawer>
                )}

                {/* Center Main Area: single vertical scroll */}
                <section className="thin-scrollbar flex min-h-0 min-w-0 flex-1 flex-col gap-3 overflow-y-auto p-3 sm:p-4">
                    {episode ? (
                        <>
                            {/* Live Pipeline Status Banner */}
                            {episode.status === "running" || episode.pipelineError || episode.pipelineMessage || needReview ? (
                                <div
                                    className={cn(
                                        "flex flex-wrap items-center justify-between gap-2.5 rounded-xl border px-3 py-2 text-xs",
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
                                            {episode.pipelineError || (needReview ? `质检通过 ${passedCount}/${shots.length} 镜 · ${pendingChecks.length} 镜待复核${missingVideos ? ` · ${missingVideos} 镜缺视频` : ""}` : episode.pipelineMessage)}
                                        </span>
                                    </div>
                                    {needReview && pendingChecks.length > 0 ? (
                                        <Tooltip title="仅核对未通过且未锁定的镜头，不生成图片、视频或配音。视觉模型按现有配置计费。">
                                            <Button size="small" icon={<RefreshCw className="size-3.5" />} disabled={Boolean(busyKey) || pendingChecks.every((s) => s.locked)} onClick={() => void handleRunPipeline(false, true)}>
                                                仅重试质检
                                            </Button>
                                        </Tooltip>
                                    ) : null}
                                    {episode.status === "running" ? <span className="shrink-0 text-[11px] opacity-75">后台执行中 · 可放心关闭页面</span> : null}
                                </div>
                            ) : null}

                            {/* Collapsible Script Input Panel */}
                            <DramaScriptPanel
                                episode={episode}
                                scriptDraft={scriptDraft}
                                expanded={scriptExpanded}
                                shotCount={shots.length}
                                isRunning={Boolean(isRunning)}
                                busyKey={busyKey}
                                onToggleExpanded={() => setScriptExpandOverride({ episodeId: episode.id, expanded: !scriptExpanded })}
                                onScriptChange={setScriptDraft}
                                onScriptBlur={() => void saveScriptIfDirty()}
                                onParseScript={() => void handleParseScriptOnly()}
                                onRunPipeline={() => void handleRunPipeline(shots.length === 0)}
                            />

                            {/* Storyboard Toolbar: Filter + View Mode + Add Shot */}
                            <div className="flex flex-wrap items-center justify-between gap-2">
                                <div className="flex flex-wrap items-center gap-2">
                                    <span className="text-sm font-semibold text-foreground">分镜工作台 ({shots.length})</span>
                                    {shots.length > 0 && shotViewMode !== "wall" ? (
                                        <Segmented
                                            size="small"
                                            value={shotFilter}
                                            onChange={(v) => setShotFilter(v as ShotFilterKey)}
                                            options={[
                                                { label: `全部 ${shots.length}`, value: "all" },
                                                { label: `待拍 ${pendingCount}`, value: "pending" },
                                                { label: `待质检 ${reviewCount}`, value: "review" },
                                                { label: `已通过 ${passedCount}`, value: "passed" },
                                            ]}
                                        />
                                    ) : null}
                                </div>

                                <div className="flex items-center gap-1.5">
                                    <Segmented
                                        size="small"
                                        value={shotViewMode}
                                        onChange={(v) => setShotViewMode(v as "list" | "grid" | "wall")}
                                        options={[
                                            {
                                                value: "list",
                                                label: (
                                                    <span className="inline-flex items-center gap-1">
                                                        <LayoutList className="size-3.5" />
                                                        <span className="hidden sm:inline">列表</span>
                                                    </span>
                                                ),
                                            },
                                            {
                                                value: "grid",
                                                label: (
                                                    <span className="inline-flex items-center gap-1">
                                                        <LayoutGrid className="size-3.5" />
                                                        <span className="hidden sm:inline">网格</span>
                                                    </span>
                                                ),
                                            },
                                            {
                                                value: "wall",
                                                label: (
                                                    <span className="inline-flex items-center gap-1">
                                                        <GalleryVerticalEnd className="size-3.5" />
                                                        <span className="hidden sm:inline">镜头墙</span>
                                                    </span>
                                                ),
                                            },
                                        ]}
                                    />
                                    <Button size="small" icon={<Plus className="size-3.5" />} onClick={() => void handleAddShot()}>
                                        手动加镜
                                    </Button>
                                </div>
                            </div>

                            {/* Storyboard Shot Cards (@container adaptive grid/list) */}
                            {shots.length === 0 ? (
                                <div className="flex flex-col items-center justify-center gap-3 rounded-2xl border border-dashed border-border bg-card/50 py-14 text-center">
                                    <Empty description="暂无分镜，在上方粘贴剧本并点击「一键出片」或「AI 拆镜」" />
                                </div>
                            ) : shotViewMode === "wall" ? (
                                <DramaShotWall
                                    shots={shots}
                                    episodeScript={scriptDraft || episode?.script || ""}
                                    paceStyle={project.paceStyle}
                                    voiceMode={project.voiceMode}
                                    aspectRatio={project.aspectRatio || "9:16"}
                                    selectedShotId={selectedShotId}
                                    assetsById={assetsById}
                                    onSelect={handleSelectShot}
                                />
                            ) : filteredShots.length === 0 ? (
                                <div className="flex flex-col items-center justify-center gap-3 rounded-2xl border border-dashed border-border bg-card/50 py-12 text-center">
                                    <Empty description="当前筛选条件下暂无分镜" />
                                    <Button size="small" onClick={() => setShotFilter("all")}>
                                        查看全部分镜
                                    </Button>
                                </div>
                            ) : (
                                <div className="@container pb-6">
                                    <div className={shotViewMode === "grid" ? "grid grid-cols-1 gap-3 @[440px]:grid-cols-2 @[720px]:grid-cols-3 @[1020px]:grid-cols-4" : "flex flex-col gap-2.5"}>
                                        {filteredShots.map((shot) => {
                                            const realIdx = shotIndexById.get(shot.id) ?? 0;
                                            const prevShotHasVideo = realIdx > 0 && Boolean(shots[realIdx - 1]?.videoStorageKey);
                                            const shotBusy = shot.status === "keyframe_running" || shot.status === "video_running" || shot.status === "inspecting";
                                            return (
                                                <DramaShotCard
                                                    key={shot.id}
                                                    shot={shot}
                                                    index={realIdx}
                                                    totalCount={shots.length}
                                                    aspectRatio={project.aspectRatio || "9:16"}
                                                    defaultVideoModel={project.videoModel || ""}
                                                    prevShotHasVideo={prevShotHasVideo}
                                                    viewMode={shotViewMode}
                                                    isSelected={shot.id === selectedShotId}
                                                    assetsById={assetsById}
                                                    busyKey={busyKey}
                                                    nowMs={shotBusy ? nowMs : 0}
                                                    onSelect={handleSelectShot}
                                                    onToggleLock={handleToggleShotLock}
                                                    onMove={handleMoveShot}
                                                    onGenerateKeyframe={handleGenerateKeyframe}
                                                    onGenerateVideo={handleGenerateVideo}
                                                    onGenerateAudio={handleGenerateAudio}
                                                    onInspectShot={handleInspectShot}
                                                    onSendToCanvas={handleSendToCanvas}
                                                    onSyncFromCanvas={handleSyncFromCanvas}
                                                    onDeleteShot={handleDeleteShot}
                                                />
                                            );
                                        })}
                                    </div>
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
                            <Empty description="请在左侧新建分集或点击顶部「更多 → 导入原著」上传小说/表格" />
                        </div>
                    )}
                </section>

                {/* Right Sidebar: inline >= 1024px (360px laptop / 380px desktop), Drawer < 1024px */}
                {episode ? (
                    viewportTier !== "compact" ? (
                        <aside className={cn("hidden shrink-0 flex-col overflow-hidden border-l border-border bg-card", rightInlineOpen ? "lg:flex lg:w-[360px] min-[1440px]:w-[380px]" : "")}>{rightInlineOpen ? rightInspectorNode : null}</aside>
                    ) : (
                        <Drawer
                            open={rightDrawerOpen}
                            onClose={() => setRightDrawerOpen(false)}
                            placement="right"
                            size="min(92vw, 400px)"
                            title={panelTab === "shot" && selectedShot ? `分镜 #${selectedShot.sortOrder} · 精调` : "整集连播与导出"}
                            styles={{ body: DRAWER_BODY_STYLE }}
                        >
                            {rightInspectorNode}
                        </Drawer>
                    )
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
