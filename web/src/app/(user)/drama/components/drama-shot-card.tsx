"use client";

import { memo, useMemo, useState } from "react";
import { App, Button, Dropdown, Tag, Tooltip } from "antd";
import type { MenuProps } from "antd";
import { ArrowDown, ArrowUp, ExternalLink, ImagePlus, Link2, Loader2, Lock, MapPin, Mic, MoreHorizontal, Play, RefreshCw, ShieldCheck, Trash2, Unlock, User, Video } from "lucide-react";

import { cn } from "@/lib/utils";
import { dramaVideoModelRequiresKeyframe } from "@/lib/video-reference";
import type { DramaAsset, DramaShot } from "@/services/api/drama";
import { workspaceFileUrl } from "@/services/api/workspace";
import { useConfigStore } from "@/stores/use-config-store";
import { useUserStore } from "@/stores/use-user-store";
import { elapsedSecondsSince, formatElapsed, getGridMediaBoxClass, getListMediaBoxClass } from "./drama-layout-utils";

type DramaShotCardProps = {
    shot: DramaShot;
    index: number;
    totalCount: number;
    aspectRatio: string;
    viewMode: "list" | "grid";
    isSelected: boolean;
    assetsById: Map<string, DramaAsset>;
    busyKey: string | null;
    nowMs: number;
    onSelect: (shotId: string) => void;
    onToggleLock: (shotId: string, locked: boolean) => void;
    onMove: (index: number, delta: -1 | 1) => void | Promise<void>;
    onGenerateKeyframe: (shotId: string) => void;
    onGenerateVideo: (shotId: string) => void;
    onGenerateAudio: (shotId: string) => void;
    onInspectShot: (shotId: string) => void;
    onSendToCanvas: (shotId: string) => void | Promise<void>;
    onSyncFromCanvas: (shotId: string) => void | Promise<void>;
    onDeleteShot: (shotId: string) => void | Promise<void>;
    defaultVideoModel?: string;
    prevShotHasVideo?: boolean;
};

export const DramaShotCard = memo(function DramaShotCard({
    shot,
    index,
    totalCount,
    aspectRatio,
    viewMode,
    isSelected,
    assetsById,
    busyKey,
    nowMs,
    onSelect,
    onToggleLock,
    onMove,
    onGenerateKeyframe,
    onGenerateVideo,
    onGenerateAudio,
    onInspectShot,
    onSendToCanvas,
    onSyncFromCanvas,
    onDeleteShot,
    defaultVideoModel = "",
    prevShotHasVideo = false,
}: DramaShotCardProps) {
    const { modal } = App.useApp();
    const managedModels = useConfigStore((s) => s.publicSettings?.modelChannel.models);
    const userId = useUserStore((s) => s.user?.id || "");
    const organizationId = useUserStore((s) => s.user?.organizationId || "");
    const [mediaOverride, setMediaOverride] = useState<"video" | "keyframe" | null>(null);

    const sceneAsset = assetsById.get(shot.sceneAssetId);
    const charAssets = useMemo(() => (shot.characterAssetIds || []).map((id) => assetsById.get(id)).filter((a): a is DramaAsset => Boolean(a)), [assetsById, shot.characterAssetIds]);

    const hasVideo = Boolean(shot.videoStorageKey);
    const hasKeyframe = Boolean(shot.keyframeStorageKey);
    const activeMedia: "video" | "keyframe" = mediaOverride === "keyframe" && hasKeyframe ? "keyframe" : mediaOverride === "video" && hasVideo ? "video" : hasVideo ? "video" : "keyframe";

    const takeCount = useMemo(() => (shot.takes || []).filter((t) => t.kind === "video" && t.status === "success").length, [shot.takes]);
    const shotBusy = shot.status === "keyframe_running" || shot.status === "video_running" || shot.status === "inspecting";
    const durationLabel = shot.videoDurationMs > 0 ? `${(shot.videoDurationMs / 1000).toFixed(1)}s` : `${shot.durationSec}s`;

    const keyframeUrl = hasKeyframe ? workspaceFileUrl(shot.keyframeStorageKey, userId, organizationId, "thumb") : "";
    const videoUrl = hasVideo ? workspaceFileUrl(shot.videoStorageKey, userId, organizationId) : "";

    // Contextual primary action: no keyframe -> keyframe; no video -> video; needs inspect -> inspect; done -> reshoot video
    const requiresKeyframeBeforeShoot =
        !hasKeyframe && !shot.continueFromPrev && dramaVideoModelRequiresKeyframe(managedModels, shot.videoModel || defaultVideoModel);
    const relayMissingPrev = shot.continueFromPrev && !hasKeyframe && !prevShotHasVideo;
    const shootBlockedReason = relayMissingPrev
        ? "尾帧接力镜头需前镜先拍出视频：请先完成前镜拍摄（也可点右侧菜单单独出「首帧」后开拍）。"
        : requiresKeyframeBeforeShoot
          ? "所选视频模型需先有首帧参考，否则会把角色定妆立绘当作开场画面；请先点「先出首帧」。"
          : "";
    const primaryAction = useMemo(() => {
        if (!hasKeyframe && !hasVideo && (requiresKeyframeBeforeShoot || !shot.continueFromPrev)) {
            return {
                label: requiresKeyframeBeforeShoot ? "先出首帧" : "出首帧",
                icon: <ImagePlus className="size-3" />,
                loading: busyKey === `kf:${shot.id}`,
                onClick: () => onGenerateKeyframe(shot.id),
                ghost: false,
                disabled: false,
            };
        }
        if (!hasVideo) {
            return {
                label: relayMissingPrev ? "先拍前镜" : "拍视频",
                icon: <Video className="size-3" />,
                loading: busyKey === `vid:${shot.id}`,
                onClick: () => onGenerateVideo(shot.id),
                ghost: false,
                disabled: relayMissingPrev || requiresKeyframeBeforeShoot,
            };
        }
        if (shot.inspectStatus !== "passed" || shot.status !== "ready") {
            return {
                label: "质检",
                icon: <ShieldCheck className="size-3" />,
                loading: busyKey === `ins:${shot.id}`,
                onClick: () => onInspectShot(shot.id),
                ghost: false,
                disabled: false,
            };
        }
        return {
            label: "重拍视频",
            icon: <Video className="size-3" />,
            loading: busyKey === `vid:${shot.id}`,
            onClick: () => onGenerateVideo(shot.id),
            ghost: true,
            disabled: false,
        };
    }, [busyKey, hasKeyframe, hasVideo, onGenerateKeyframe, onGenerateVideo, onInspectShot, requiresKeyframeBeforeShoot, relayMissingPrev, shot.continueFromPrev, shot.id, shot.inspectStatus, shot.status]);

    const moreMenuItems = useMemo<MenuProps["items"]>(() => {
        const items: MenuProps["items"] = [
            {
                key: "audio",
                label: "生成配音",
                icon: <Mic className="size-3.5" />,
                onClick: () => onGenerateAudio(shot.id),
            },
            {
                key: "keyframe",
                label: hasKeyframe ? "重出首帧" : "生成首帧",
                icon: <ImagePlus className="size-3.5" />,
                onClick: () => onGenerateKeyframe(shot.id),
            },
            {
                key: "video",
                label: requiresKeyframeBeforeShoot ? "拍视频（请先出首帧）" : "拍视频",
                icon: <Video className="size-3.5" />,
                disabled: requiresKeyframeBeforeShoot || relayMissingPrev,
                onClick: () => {
                    if (!requiresKeyframeBeforeShoot && !relayMissingPrev) onGenerateVideo(shot.id);
                },
            },
            {
                key: "inspect",
                label: "AI 质检与对时",
                icon: <ShieldCheck className="size-3.5" />,
                disabled: !hasVideo,
                onClick: () => onInspectShot(shot.id),
            },
            { type: "divider" },
            {
                key: "canvas",
                label: "画布精修",
                icon: <ExternalLink className="size-3.5" />,
                onClick: () => onSendToCanvas(shot.id),
            },
        ];

        if (shot.canvasProjectId) {
            items.push({
                key: "sync",
                label: "从画布回写",
                icon: <RefreshCw className="size-3.5" />,
                onClick: () => onSyncFromCanvas(shot.id),
            });
        }

        if (viewMode === "grid") {
            items.push(
                { type: "divider" },
                {
                    key: "lock",
                    label: shot.locked ? "解锁分镜" : "锁定分镜",
                    icon: shot.locked ? <Unlock className="size-3.5" /> : <Lock className="size-3.5" />,
                    onClick: () => onToggleLock(shot.id, !shot.locked),
                },
                {
                    key: "up",
                    label: "上移一位",
                    icon: <ArrowUp className="size-3.5" />,
                    disabled: index === 0,
                    onClick: () => onMove(index, -1),
                },
                {
                    key: "down",
                    label: "下移一位",
                    icon: <ArrowDown className="size-3.5" />,
                    disabled: index === totalCount - 1,
                    onClick: () => onMove(index, 1),
                },
            );
        }

        items.push(
            { type: "divider" },
            {
                key: "delete",
                label: "删除分镜",
                danger: true,
                icon: <Trash2 className="size-3.5" />,
                onClick: () => {
                    modal.confirm({
                        title: `删除分镜 #${shot.sortOrder}「${shot.title}」？`,
                        content: "删除后将无法恢复，确认继续吗？",
                        okText: "删除",
                        okButtonProps: { danger: true },
                        cancelText: "取消",
                        onOk: () => onDeleteShot(shot.id),
                    });
                },
            },
        );
        return items;
    }, [
        hasKeyframe,
        hasVideo,
        index,
        modal,
        onDeleteShot,
        onGenerateAudio,
        onGenerateKeyframe,
        onGenerateVideo,
        onInspectShot,
        onMove,
        onSendToCanvas,
        onSyncFromCanvas,
        onToggleLock,
        relayMissingPrev,
        requiresKeyframeBeforeShoot,
        shot.canvasProjectId,
        shot.id,
        shot.locked,
        shot.sortOrder,
        shot.title,
        totalCount,
        viewMode,
    ]);

    const statusTag = shotBusy ? (
        <Tag color="processing" className="!mr-0">
            {shot.status === "keyframe_running" ? "出首帧" : shot.status === "video_running" ? "拍视频" : "质检"} {formatElapsed(elapsedSecondsSince(shot.updatedAt, nowMs))}
        </Tag>
    ) : shot.status === "failed" ? (
        <Tag color="error" className="!mr-0">
            失败
        </Tag>
    ) : shot.inspectStatus === "passed" ? (
        <Tag color="success" className="!mr-0">
            {shot.inspectVerdict === "trim" ? "已裁切" : "已通过"}
        </Tag>
    ) : shot.inspectStatus === "needs_revision" ? (
        <Tag color="warning" className="!mr-0">
            {shot.inspectVerdict === "review_audio" ? "核对声音" : "需返工"}
        </Tag>
    ) : hasVideo && (!shot.inspectStatus || shot.inspectStatus === "unavailable") ? (
        <Tag color="warning" className="!mr-0">
            {shot.inspectStatus === "unavailable" ? "质检未完成" : "待质检"}
        </Tag>
    ) : null;

    const mediaBox = (
        <div
            className={cn(
                "relative shrink-0 overflow-hidden rounded-xl border border-border",
                activeMedia === "video" && hasVideo ? "bg-black/90" : "bg-muted/40",
                viewMode === "list" ? getListMediaBoxClass(aspectRatio) : getGridMediaBoxClass(aspectRatio),
            )}
        >
            {activeMedia === "video" && hasVideo ? (
                <video key={shot.videoStorageKey} src={videoUrl} poster={keyframeUrl || undefined} muted playsInline preload="metadata" className="h-full w-full object-contain" />
            ) : hasKeyframe ? (
                <img src={keyframeUrl} alt={shot.title} className={cn("h-full w-full", viewMode === "grid" ? "object-contain" : "object-cover")} />
            ) : (
                <div className="flex h-full w-full flex-col items-center justify-center gap-1 p-2 text-center text-[10px] text-muted-foreground">
                    {shot.status === "keyframe_running" || shot.status === "video_running" ? (
                        <>
                            <Loader2 className="size-4 animate-spin text-primary" />
                            <span>{shot.status === "video_running" ? "开拍中" : "出首帧"}</span>
                        </>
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

            {/* Corner [视频 | 首帧] switcher when both exist */}
            {hasVideo && hasKeyframe ? (
                <div className="absolute left-1.5 top-1.5 z-10 inline-flex items-center rounded-md bg-black/70 p-0.5 backdrop-blur-xs" onClick={(e) => e.stopPropagation()}>
                    <button type="button" onClick={() => setMediaOverride("video")} className={cn("cursor-pointer rounded px-1.5 py-0.5 transition", activeMedia === "video" ? "bg-primary text-primary-foreground" : "text-white/75 hover:text-white")}>
                        <span className="text-[10px] leading-none">视频</span>
                    </button>
                    <button type="button" onClick={() => setMediaOverride("keyframe")} className={cn("cursor-pointer rounded px-1.5 py-0.5 transition", activeMedia === "keyframe" ? "bg-primary text-primary-foreground" : "text-white/75 hover:text-white")}>
                        <span className="text-[10px] leading-none">首帧</span>
                    </button>
                </div>
            ) : (
                <span className="pointer-events-none absolute left-1.5 top-1.5 rounded bg-black/65 px-1.5 py-0.5 text-[10px] leading-none text-white">{hasVideo ? "视频" : hasKeyframe ? "首帧" : "未出图"}</span>
            )}

            {/* Duration / Take count badge */}
            <span className="pointer-events-none absolute bottom-1.5 left-1.5 rounded bg-black/70 px-1.5 py-0.5 text-[10px] leading-none text-white">
                {takeCount > 1 ? `${takeCount}版 · ` : ""}
                {durationLabel}
            </span>

            {/* Play / Inspect trigger */}
            {hasVideo ? (
                <button
                    type="button"
                    title="在右侧预览与精调"
                    onClick={(e) => {
                        e.stopPropagation();
                        onSelect(shot.id);
                    }}
                    className="absolute bottom-1.5 right-1.5 inline-flex size-6 cursor-pointer items-center justify-center rounded-full bg-black/70 text-white transition hover:bg-primary"
                >
                    <Play className="size-3 fill-current" />
                </button>
            ) : null}
        </div>
    );

    if (viewMode === "grid") {
        return (
            <div onClick={() => onSelect(shot.id)} className={cn("flex cursor-pointer flex-col gap-2 rounded-2xl border bg-card p-2.5 transition", isSelected ? "border-primary ring-1 ring-primary/25" : "border-border hover:border-primary/40")}>
                {mediaBox}

                <div className="flex items-center justify-between gap-1.5">
                    <div className="flex min-w-0 items-center gap-1.5">
                        <span className="inline-flex h-5 shrink-0 items-center rounded-md bg-primary/12 px-1.5 text-[11px] font-bold text-primary">#{shot.sortOrder}</span>
                        <span className="truncate text-xs font-semibold text-foreground" title={shot.title}>
                            {shot.title}
                        </span>
                    </div>
                    <div className="flex shrink-0 items-center gap-1">
                        {shot.locked ? <Lock className="size-3 text-primary" /> : null}
                        {statusTag}
                    </div>
                </div>

                <p className="m-0 truncate text-[11px] text-muted-foreground" title={shot.dialogue || shot.visualPrompt}>
                    {shot.dialogue ? `「${shot.dialogue}」` : shot.visualPrompt || "未填写画面动作描写"}
                </p>

                <div className="mt-auto flex items-center justify-between gap-1.5 pt-0.5" onClick={(e) => e.stopPropagation()}>
                    <Tooltip title={primaryAction.disabled ? shootBlockedReason : undefined}>
                        <span className="flex-1">
                            <Button size="small" type="primary" ghost={primaryAction.ghost} icon={primaryAction.icon} loading={primaryAction.loading} disabled={primaryAction.disabled} onClick={primaryAction.onClick} className="!w-full">
                                {primaryAction.label}
                            </Button>
                        </span>
                    </Tooltip>
                    <Dropdown menu={{ items: moreMenuItems }} trigger={["click"]} placement="bottomRight">
                        <Button size="small" icon={<MoreHorizontal className="size-3.5" />} />
                    </Dropdown>
                </div>
            </div>
        );
    }

    return (
        <div onClick={() => onSelect(shot.id)} className={cn("flex cursor-pointer flex-col gap-3 rounded-2xl border bg-card p-3 transition sm:flex-row", isSelected ? "border-primary ring-1 ring-primary/25" : "border-border hover:border-primary/40")}>
            {mediaBox}

            <div className="flex min-w-0 flex-1 flex-col gap-1.5">
                {/* Header Row: #N Title + Status + [尾帧接力] + [Lock][Up][Down] */}
                <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex min-w-0 flex-wrap items-center gap-1.5">
                        <span className="inline-flex h-5 shrink-0 items-center rounded-md bg-primary/12 px-1.5 text-[11px] font-bold text-primary">#{shot.sortOrder}</span>
                        <span className="truncate text-sm font-semibold text-foreground">{shot.title}</span>
                        {shot.continueFromPrev ? (
                            <Tag color="cyan" className="!mr-0">
                                尾帧接力
                            </Tag>
                        ) : null}
                        {statusTag}
                    </div>

                    <div className="flex shrink-0 items-center gap-0.5" onClick={(e) => e.stopPropagation()}>
                        <Tooltip title={shot.locked ? "已锁定（全自动跳过）" : "锁定该镜"}>
                            <Button size="small" type={shot.locked ? "primary" : "text"} icon={shot.locked ? <Lock className="size-3.5" /> : <Unlock className="size-3.5" />} onClick={() => onToggleLock(shot.id, !shot.locked)} />
                        </Tooltip>
                        <Button size="small" type="text" disabled={index === 0} icon={<ArrowUp className="size-3.5" />} onClick={() => onMove(index, -1)} />
                        <Button size="small" type="text" disabled={index === totalCount - 1} icon={<ArrowDown className="size-3.5" />} onClick={() => onMove(index, 1)} />
                    </div>
                </div>

                {/* Bound Assets & Camera */}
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

                {/* Streamlined Bottom Action Bar: 1 contextual CTA + 画布精修 + ··· More */}
                <div className="mt-auto flex flex-wrap items-center gap-1.5 pt-1" onClick={(e) => e.stopPropagation()}>
                    <Tooltip title={primaryAction.disabled ? shootBlockedReason : undefined}>
                        <span className="inline-flex">
                            <Button size="small" type="primary" ghost={primaryAction.ghost} icon={primaryAction.icon} loading={primaryAction.loading} disabled={primaryAction.disabled} onClick={primaryAction.onClick}>
                                {primaryAction.label}
                            </Button>
                        </span>
                    </Tooltip>
                    <Button size="small" icon={<ExternalLink className="size-3" />} loading={busyKey === `canvas:${shot.id}`} onClick={() => onSendToCanvas(shot.id)}>
                        画布精修
                    </Button>
                    <Dropdown menu={{ items: moreMenuItems }} trigger={["click"]} placement="bottomRight">
                        <Button size="small" icon={<MoreHorizontal className="size-3.5" />} />
                    </Dropdown>
                </div>
            </div>
        </div>
    );
});
