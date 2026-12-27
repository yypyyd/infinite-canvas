"use client";

import { memo, useCallback, useMemo, useState } from "react";
import { Button, Checkbox, Modal, Popconfirm, Segmented, Switch, Tag, Tooltip } from "antd";
import { AlertCircle, BookOpen, CheckCircle2, ChevronDown, ChevronRight, Clock, Film, ListChecks, ListOrdered, Loader2, Pause, Play, Plus, Sparkles, Trash2, Wand2, X } from "lucide-react";

import { cn } from "@/lib/utils";
import type { DramaEpisode, DramaVolume } from "@/services/api/drama";

type DramaVolumePanelProps = {
    volumes: DramaVolume[];
    episodes: DramaEpisode[];
    activeEpisodeId: string;
    busyKey: string | null;
    onSelectEpisode: (epId: string) => void;
    onCreateEpisode: () => Promise<void>;
    onDeleteEpisode: (epId: string) => Promise<void>;
    onAdaptVolume: (volumeId: string, paceMode: "fast" | "standard", replaceUnstarted: boolean) => Promise<void>;
    onEnqueueEpisodes: (episodeIds: string[]) => Promise<void>;
    onPauseQueue: () => Promise<void>;
    onResumeQueue: () => Promise<void>;
    onClearQueue: () => Promise<void>;
};

function formatCompactWords(n: number): string {
    if (n >= 10000) return `${(n / 10000).toFixed(1)}万字`;
    if (n >= 1000) return `${(n / 1000).toFixed(1)}k字`;
    return `${n}字`;
}

type EpisodeRowProps = {
    ep: DramaEpisode;
    active: boolean;
    batchMode: boolean;
    checked: boolean;
    canDelete: boolean;
    onSelect: (epId: string) => void;
    onToggleCheck: (epId: string) => void;
    onDelete: (epId: string) => Promise<void>;
};

const EpisodeRow = memo(function EpisodeRow({ ep, active, batchMode, checked, canDelete, onSelect, onToggleCheck, onDelete }: EpisodeRowProps) {
    return (
        <div
            onClick={() => onSelect(ep.id)}
            className={cn(
                "group flex cursor-pointer items-center justify-between gap-1.5 rounded-lg px-2 py-1.5 transition",
                active ? "bg-primary/12 text-primary" : "text-foreground hover:bg-muted",
            )}
        >
            <div className="flex min-w-0 flex-1 items-center gap-1.5">
                {batchMode ? (
                    <span onClick={(e) => e.stopPropagation()} className="inline-flex shrink-0">
                        <Checkbox checked={checked} disabled={ep.status === "running"} onChange={() => onToggleCheck(ep.id)} />
                    </span>
                ) : null}
                {ep.status === "running" ? (
                    <Loader2 className="size-3.5 shrink-0 animate-spin text-primary" />
                ) : ep.status === "completed" && ep.passedShotCount === ep.shotCount && ep.shotCount > 0 ? (
                    <CheckCircle2 className="size-3.5 shrink-0 text-emerald-500" />
                ) : ep.status === "review" ? (
                    <Tooltip title={`待复核，质检通过 ${ep.passedShotCount}/${ep.shotCount} 镜`}>
                        <AlertCircle className="size-3.5 shrink-0 text-amber-500" />
                    </Tooltip>
                ) : ep.status === "failed" ? (
                    <AlertCircle className="size-3.5 shrink-0 text-destructive" />
                ) : ep.queueStatus === "queued" ? (
                    <Clock className="size-3.5 shrink-0 text-amber-500" />
                ) : (
                    <Film className="size-3.5 shrink-0 opacity-55" />
                )}
                <span className="min-w-0 flex-1 truncate text-xs font-medium" title={ep.title}>
                    {ep.title}
                </span>
            </div>
            <div className="flex shrink-0 items-center gap-1" onClick={(e) => e.stopPropagation()}>
                {ep.queueStatus === "queued" ? (
                    <Tag color="gold" className="!mr-0 !px-1 !text-[10px] !leading-4">
                        排队
                    </Tag>
                ) : ep.queueStatus === "paused" ? (
                    <Tag color="default" className="!mr-0 !px-1 !text-[10px] !leading-4">
                        暂停
                    </Tag>
                ) : null}
                <span className="text-[11px] tabular-nums text-muted-foreground">
                    {ep.readyShotCount}/{ep.shotCount}
                </span>
                {canDelete ? (
                    <Popconfirm title={`删除「${ep.title}」？`} onConfirm={() => void onDelete(ep.id)}>
                        <button type="button" className="hidden cursor-pointer rounded p-0.5 text-muted-foreground hover:text-destructive group-hover:inline-flex">
                            <Trash2 className="size-3" />
                        </button>
                    </Popconfirm>
                ) : null}
            </div>
        </div>
    );
});

export function DramaVolumePanel({
    volumes,
    episodes,
    activeEpisodeId,
    busyKey,
    onSelectEpisode,
    onCreateEpisode,
    onDeleteEpisode,
    onAdaptVolume,
    onEnqueueEpisodes,
    onPauseQueue,
    onResumeQueue,
    onClearQueue,
}: DramaVolumePanelProps) {
    const [collapsed, setCollapsed] = useState<Record<string, boolean>>({});
    const [batchMode, setBatchMode] = useState(false);
    const [selectedIds, setSelectedIds] = useState<string[]>([]);
    const [adaptTarget, setAdaptTarget] = useState<DramaVolume | null>(null);
    const [paceMode, setPaceMode] = useState<"fast" | "standard">("fast");
    const [replaceUnstarted, setReplaceUnstarted] = useState(true);

    const { queuedCount, pausedCount, validSelectedIds, selectedSet, unstartedEpisodeIds, episodesByVolume, ungroupedEpisodes } = useMemo(() => {
        let queued = 0;
        let paused = 0;
        const selectableSet = new Set<string>();
        const unstarted: string[] = [];
        const volIdSet = new Set(volumes.map((v) => v.id));
        const byVol = new Map<string, DramaEpisode[]>();
        const ungrouped: DramaEpisode[] = [];

        for (const ep of episodes) {
            if (ep.queueStatus === "queued") queued += 1;
            else if (ep.queueStatus === "paused") paused += 1;
            if (ep.status !== "running") selectableSet.add(ep.id);
            if (ep.status !== "running" && ep.status !== "completed") unstarted.push(ep.id);

            if (ep.volumeId && volIdSet.has(ep.volumeId)) {
                const list = byVol.get(ep.volumeId);
                if (list) list.push(ep);
                else byVol.set(ep.volumeId, [ep]);
            } else {
                ungrouped.push(ep);
            }
        }

        const valid = selectedIds.filter((id) => selectableSet.has(id));
        return {
            queuedCount: queued,
            pausedCount: paused,
            validSelectedIds: valid,
            selectedSet: new Set(valid),
            unstartedEpisodeIds: unstarted,
            episodesByVolume: byVol,
            ungroupedEpisodes: ungrouped,
        };
    }, [episodes, selectedIds, volumes]);

    const toggleSelect = useCallback((epId: string) => {
        setSelectedIds((prev) => (prev.includes(epId) ? prev.filter((id) => id !== epId) : [...prev, epId]));
    }, []);

    const toggleBatchMode = () => {
        setBatchMode((prev) => {
            if (prev) setSelectedIds([]);
            return !prev;
        });
    };

    const toggleAllUnstarted = () => {
        if (!unstartedEpisodeIds.length) return;
        const allSelected = unstartedEpisodeIds.every((id) => selectedSet.has(id));
        if (allSelected) {
            setSelectedIds((prev) => prev.filter((id) => !unstartedEpisodeIds.includes(id)));
        } else {
            setSelectedIds((prev) => Array.from(new Set([...prev, ...unstartedEpisodeIds])));
        }
    };

    const toggleVolumeSelect = (volEps: DramaEpisode[]) => {
        const candidates = volEps.filter((e) => e.status !== "running" && e.status !== "completed").map((e) => e.id);
        if (!candidates.length) return;
        const allSelected = candidates.every((id) => selectedSet.has(id));
        if (allSelected) {
            const candidateSet = new Set(candidates);
            setSelectedIds((prev) => prev.filter((id) => !candidateSet.has(id)));
        } else {
            setSelectedIds((prev) => Array.from(new Set([...prev, ...candidates])));
        }
    };

    const handleConfirmEnqueue = async () => {
        if (!validSelectedIds.length) return;
        await onEnqueueEpisodes(validSelectedIds);
        setSelectedIds([]);
        setBatchMode(false);
    };

    const handleConfirmAdapt = async () => {
        if (!adaptTarget) return;
        const targetId = adaptTarget.id;
        setAdaptTarget(null);
        await onAdaptVolume(targetId, paceMode, replaceUnstarted);
    };

    const showQueueBar = batchMode || validSelectedIds.length > 0 || queuedCount > 0 || pausedCount > 0;
    const canDeleteEpisode = episodes.length > 1;

    return (
        <div className="flex min-h-0 flex-1 flex-col overflow-hidden">
            {/* Sticky Top Toolbar */}
            <div className="flex shrink-0 items-center justify-between gap-1 border-b border-border/60 px-2.5 py-2">
                <Button size="small" type="text" icon={<Plus className="size-3.5" />} loading={busyKey === "ep:create"} onClick={() => void onCreateEpisode()}>
                    新建集
                </Button>
                <Button
                    size="small"
                    type={batchMode ? "primary" : "text"}
                    ghost={batchMode}
                    icon={<ListChecks className="size-3.5" />}
                    disabled={episodes.length === 0}
                    onClick={toggleBatchMode}
                >
                    {batchMode ? "退出批量" : "批量连拍"}
                </Button>
            </div>

            {/* Middle Single Scrollable Directory */}
            <div className="thin-scrollbar flex min-h-0 flex-1 flex-col gap-1.5 overflow-y-auto px-2.5 py-2">
                {volumes.length === 0 && episodes.length === 0 ? (
                    <div className="rounded-xl border border-dashed border-border p-4 text-center text-[11px] leading-relaxed text-muted-foreground">
                        暂无分集，点击上方「新建集」或在顶部「更多」中导入小说原著
                    </div>
                ) : null}

                {volumes.map((vol) => {
                    const volEps = episodesByVolume.get(vol.id) || [];
                    const isCollapsed = Boolean(collapsed[vol.id]);
                    const isAdapting = vol.status === "adapting";
                    const failed = vol.status === "failed";
                    const selectableCount = volEps.filter((e) => e.status !== "running" && e.status !== "completed").length;
                    return (
                        <div key={vol.id} className="flex flex-col gap-1 rounded-xl border border-border/80 bg-background/60 p-2">
                            <div className="flex items-start justify-between gap-1">
                                <button
                                    type="button"
                                    onClick={() => setCollapsed((prev) => ({ ...prev, [vol.id]: !prev[vol.id] }))}
                                    className="flex min-w-0 flex-1 cursor-pointer items-center gap-1 text-left text-foreground"
                                >
                                    {isCollapsed ? <ChevronRight className="size-3.5 shrink-0 text-muted-foreground" /> : <ChevronDown className="size-3.5 shrink-0 text-muted-foreground" />}
                                    <BookOpen className="size-3 shrink-0 text-primary" />
                                    <span className="truncate text-xs font-semibold leading-snug" title={vol.title}>
                                        {vol.title}
                                    </span>
                                </button>
                                <span className="shrink-0 text-[10px] text-muted-foreground">
                                    {vol.chapterCount}章 · {formatCompactWords(vol.wordCount)}
                                </span>
                            </div>

                            {isAdapting ? (
                                <div className="flex items-center gap-1.5 rounded-md bg-primary/10 px-2 py-1 text-[11px] text-primary">
                                    <Loader2 className="size-3 shrink-0 animate-spin" />
                                    <span className="line-clamp-2">{vol.adaptMessage || "AI 正在按短剧节奏分集..."}</span>
                                </div>
                            ) : (
                                <div className="flex flex-wrap items-center gap-1 pt-0.5">
                                    <Button
                                        size="small"
                                        type={volEps.length === 0 ? "primary" : "default"}
                                        ghost={volEps.length === 0}
                                        icon={<Wand2 className="size-3" />}
                                        disabled={vol.chapterCount === 0}
                                        loading={busyKey === `vol:${vol.id}`}
                                        onClick={() => {
                                            setAdaptTarget(vol);
                                            setPaceMode(vol.paceMode === "standard" ? "standard" : "fast");
                                            setReplaceUnstarted(vol.resumeReplaceUnstarted ?? true);
                                        }}
                                        className="!h-6 !px-2 !text-[11px]"
                                    >
                                        {failed ? (vol.canResume ? "继续编剧" : "重试分集") : volEps.length > 0 ? "重编分集" : "AI 短剧分集"}
                                    </Button>
                                    {batchMode && selectableCount > 0 ? (
                                        <Button size="small" type="text" className="!h-6 !px-1.5 !text-[11px]" onClick={() => toggleVolumeSelect(volEps)}>
                                            选未拍({selectableCount})
                                        </Button>
                                    ) : null}
                                </div>
                            )}

                            {failed ? (
                                <div role="status" className="flex items-start gap-1.5 pt-1 text-destructive">
                                    <AlertCircle className="mt-0.5 size-3.5 shrink-0" />
                                    <span className="min-w-0 text-xs leading-relaxed wrap-anywhere">{vol.adaptError || "编剧中断，请重试"}</span>
                                </div>
                            ) : null}

                            {!isCollapsed && volEps.length > 0 ? (
                                <div className="flex flex-col gap-0.5 pt-1">
                                    {volEps.map((ep) => (
                                        <EpisodeRow
                                            key={ep.id}
                                            ep={ep}
                                            active={ep.id === activeEpisodeId}
                                            batchMode={batchMode}
                                            checked={selectedSet.has(ep.id)}
                                            canDelete={canDeleteEpisode}
                                            onSelect={onSelectEpisode}
                                            onToggleCheck={toggleSelect}
                                            onDelete={onDeleteEpisode}
                                        />
                                    ))}
                                </div>
                            ) : null}
                        </div>
                    );
                })}

                {ungroupedEpisodes.length > 0 ? (
                    <div className="flex flex-col gap-0.5">
                        {volumes.length > 0 ? <span className="px-1 pt-1 text-[10px] font-medium text-muted-foreground">独立分集</span> : null}
                        {ungroupedEpisodes.map((ep) => (
                            <EpisodeRow
                                key={ep.id}
                                ep={ep}
                                active={ep.id === activeEpisodeId}
                                batchMode={batchMode}
                                checked={selectedSet.has(ep.id)}
                                canDelete={canDeleteEpisode}
                                onSelect={onSelectEpisode}
                                onToggleCheck={toggleSelect}
                                onDelete={onDeleteEpisode}
                            />
                        ))}
                    </div>
                ) : null}
            </div>

            {/* Sticky Bottom Queue Control Bar (only when batch mode or queue active) */}
            {showQueueBar ? (
                <div className="flex shrink-0 flex-col gap-1.5 border-t border-border bg-card px-2.5 py-2">
                    {batchMode ? (
                        <div className="flex flex-col gap-1.5">
                            <div className="flex items-center justify-between gap-1 text-[11px]">
                                <Button size="small" type="link" className="!h-auto !p-0 !text-[11px]" disabled={unstartedEpisodeIds.length === 0} onClick={toggleAllUnstarted}>
                                    全选未拍 ({unstartedEpisodeIds.length})
                                </Button>
                                <span className="text-muted-foreground">已选 {validSelectedIds.length} 集</span>
                            </div>
                            <div className="flex items-center gap-1.5">
                                <Button
                                    size="small"
                                    type="primary"
                                    block
                                    icon={<ListOrdered className="size-3" />}
                                    disabled={validSelectedIds.length === 0}
                                    loading={busyKey === "queue:enqueue"}
                                    onClick={() => void handleConfirmEnqueue()}
                                >
                                    加入连拍队列 ({validSelectedIds.length})
                                </Button>
                                {validSelectedIds.length > 0 ? (
                                    <Button size="small" type="text" icon={<X className="size-3" />} onClick={() => setSelectedIds([])} title="清空勾选" />
                                ) : null}
                            </div>
                        </div>
                    ) : null}

                    {queuedCount > 0 || pausedCount > 0 ? (
                        <div className="flex items-center justify-between gap-1 rounded-lg border border-amber-500/30 bg-amber-500/10 px-2 py-1 text-[11px]">
                            <span className="truncate font-medium text-foreground">{queuedCount > 0 ? `排队中 ${queuedCount} 集` : `队列已暂停 (${pausedCount} 集)`}</span>
                            <div className="flex shrink-0 items-center gap-0.5">
                                {queuedCount > 0 ? (
                                    <Button size="small" type="text" icon={<Pause className="size-3" />} loading={busyKey === "queue:pause"} onClick={() => void onPauseQueue()} title="暂停队列" />
                                ) : (
                                    <Button size="small" type="text" icon={<Play className="size-3" />} loading={busyKey === "queue:resume"} onClick={() => void onResumeQueue()} title="继续队列" />
                                )}
                                <Button size="small" type="text" danger icon={<X className="size-3" />} loading={busyKey === "queue:clear"} onClick={() => void onClearQueue()} title="清空队列" />
                            </div>
                        </div>
                    ) : null}
                </div>
            ) : null}

            {/* Volume Adapt Pace Picker Modal */}
            <Modal
                open={Boolean(adaptTarget)}
                onCancel={() => setAdaptTarget(null)}
                onOk={() => void handleConfirmAdapt()}
                okText={adaptTarget?.canResume && paceMode === adaptTarget.paceMode && replaceUnstarted === adaptTarget.resumeReplaceUnstarted ? "继续编剧" : "开始 AI 短剧分集"}
                cancelText="取消"
                width={460}
                centered
                title={
                    <div className="flex items-center gap-2">
                        <Sparkles className="size-4 text-primary" />
                        <span>AI 短剧编剧 · {adaptTarget?.title}</span>
                    </div>
                }
            >
                <div className="flex flex-col gap-3.5 pt-2">
                    <p className="m-0 text-xs leading-relaxed text-muted-foreground">
                        本卷共 {adaptTarget?.chapterCount} 章，约 {formatCompactWords(adaptTarget?.wordCount || 0)}。系统会分批规划并逐集写稿，完成后一起更新目录。分批与自动重试会调用所选文本模型，费用按模型渠道计算。
                    </p>
                    {adaptTarget?.canResume ? <p className="m-0 text-xs leading-relaxed text-primary">已保存上次进度。沿用原文、模型和编排设置时会跳过已完成的部分，调整后将重新编排。</p> : null}
                    <div className="flex flex-col gap-1.5">
                        <span className="text-xs font-medium text-foreground">短剧节奏档位</span>
                        <Segmented
                            block
                            value={paceMode}
                            onChange={(v) => setPaceMode(v as "fast" | "standard")}
                            options={[
                                { label: "快节奏爽剧（45–60s / 集）", value: "fast" },
                                { label: "标准动态漫（60–90s / 集）", value: "standard" },
                            ]}
                        />
                    </div>
                    {(adaptTarget?.episodeCount || 0) > 0 ? (
                        <div className="flex items-center justify-between rounded-lg border border-border bg-muted/20 px-3 py-2">
                            <span className="text-xs text-foreground">整卷完成后替换未拆镜草稿，保留已拍及排队分集</span>
                            <Switch size="small" checked={replaceUnstarted} onChange={setReplaceUnstarted} />
                        </div>
                    ) : null}
                </div>
            </Modal>
        </div>
    );
}
