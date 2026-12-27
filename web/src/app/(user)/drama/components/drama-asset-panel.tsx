"use client";

import { memo, useMemo, useState } from "react";
import { Button, Popconfirm, Segmented, Tooltip } from "antd";
import { Box, Loader2, Lock, MapPin, Mic, Plus, RefreshCw, Sparkles, Trash2, User } from "lucide-react";

import { cn } from "@/lib/utils";
import type { DramaAsset, DramaAssetKind } from "@/services/api/drama";
import { workspaceFileUrl } from "@/services/api/workspace";
import { useUserStore } from "@/stores/use-user-store";
import { elapsedSecondsSince, formatElapsed } from "./drama-layout-utils";

type AssetFilterKind = "all" | DramaAssetKind;

const KIND_LABELS: Record<DramaAssetKind, string> = {
    character: "角色",
    scene: "场景",
    prop: "道具",
};

type DramaAssetPanelProps = {
    assets: DramaAsset[];
    busyKey: string | null;
    nowMs: number;
    onGeneratePending: () => Promise<void>;
    onCreateAsset: (kind: DramaAssetKind) => void;
    onEditAsset: (asset: DramaAsset) => void;
    onQuickGenAsset: (assetId: string) => Promise<void>;
    onDeleteAsset: (assetId: string) => Promise<void>;
};

export const DramaAssetPanel = memo(function DramaAssetPanel({
    assets,
    busyKey,
    nowMs,
    onGeneratePending,
    onCreateAsset,
    onEditAsset,
    onQuickGenAsset,
    onDeleteAsset,
}: DramaAssetPanelProps) {
    const userId = useUserStore((s) => s.user?.id || "");
    const organizationId = useUserStore((s) => s.user?.organizationId || "");
    const [kindFilter, setKindFilter] = useState<AssetFilterKind>("all");

    const hasPendingAssets = useMemo(() => assets.some((a) => !a.locked && !a.imageStorageKey && a.status !== "generating"), [assets]);

    const filteredAssets = useMemo(() => {
        if (kindFilter === "all") return assets;
        return assets.filter((a) => a.kind === kindFilter);
    }, [assets, kindFilter]);

    return (
        <div className="flex min-h-0 flex-1 flex-col overflow-hidden">
            {/* Sticky Top Toolbar */}
            <div className="flex shrink-0 flex-col gap-2 border-b border-border/60 px-2.5 py-2">
                <div className="flex items-center justify-between gap-1">
                    {hasPendingAssets ? (
                        <Button size="small" type="primary" ghost icon={<Sparkles className="size-3" />} loading={busyKey === "assets:batch"} onClick={() => void onGeneratePending()}>
                            一键定妆
                        </Button>
                    ) : (
                        <span className="text-[11px] text-muted-foreground">共 {assets.length} 个设定</span>
                    )}
                    <Button
                        size="small"
                        type="text"
                        icon={<Plus className="size-3.5" />}
                        onClick={() => onCreateAsset(kindFilter === "all" ? "character" : kindFilter)}
                    >
                        新建
                    </Button>
                </div>
                <Segmented
                    size="small"
                    block
                    value={kindFilter}
                    onChange={(v) => setKindFilter(v as AssetFilterKind)}
                    options={[
                        { label: "全部", value: "all" },
                        { label: "角色", value: "character" },
                        { label: "场景", value: "scene" },
                        { label: "道具", value: "prop" },
                    ]}
                />
            </div>

            {/* Single Scroll Area: 2-Column Asset Card Grid */}
            <div className="thin-scrollbar min-h-0 flex-1 overflow-y-auto px-2.5 py-2">
                {filteredAssets.length === 0 ? (
                    <div className="rounded-xl border border-dashed border-border p-4 text-center text-[11px] leading-relaxed text-muted-foreground">
                        {assets.length === 0 ? "粘贴剧本并拆镜或点击「一键生成」，系统会自动提取角色与场景设定" : "当前分类暂无设定，可点击右上角新建"}
                    </div>
                ) : (
                    <div className="grid grid-cols-2 gap-2">
                        {filteredAssets.map((asset) => {
                            const KindIcon = asset.kind === "character" ? User : asset.kind === "scene" ? MapPin : Box;
                            const elapsed = elapsedSecondsSince(asset.updatedAt, nowMs);
                            const isGenerating = asset.status === "generating" || busyKey === `asset:${asset.id}`;
                            const isStuck = asset.status === "generating" && elapsed >= 90;
                            const isFailed = asset.status === "failed";
                            return (
                                <div
                                    key={asset.id}
                                    onClick={() => onEditAsset(asset)}
                                    className="group flex cursor-pointer flex-col overflow-hidden rounded-xl border border-border bg-card transition hover:border-primary/45"
                                >
                                    <div className="relative aspect-[3/4] w-full overflow-hidden bg-muted">
                                        {asset.imageStorageKey ? (
                                            <img src={workspaceFileUrl(asset.imageStorageKey, userId, organizationId, "thumb")} alt={asset.name} className="h-full w-full object-cover" />
                                        ) : (
                                            <div className="flex h-full w-full flex-col items-center justify-center gap-1 p-2 text-center text-muted-foreground">
                                                {isGenerating ? (
                                                    <>
                                                        <Loader2 className="size-4 animate-spin text-primary" />
                                                        <span className="text-[10px]">{formatElapsed(elapsed)}</span>
                                                    </>
                                                ) : (
                                                    <KindIcon className="size-5 opacity-50" />
                                                )}
                                            </div>
                                        )}
                                        <span className="absolute left-1.5 top-1.5 rounded bg-black/60 px-1.5 py-0.5 text-[10px] leading-none text-white">
                                            {KIND_LABELS[asset.kind]}
                                        </span>
                                    </div>

                                    <div className="flex flex-col gap-1 p-1.5">
                                        <div className="flex items-center gap-1">
                                            <span className="min-w-0 flex-1 truncate text-xs font-medium text-foreground" title={asset.name}>
                                                {asset.name}
                                            </span>
                                            {asset.locked ? <Lock className="size-3 shrink-0 text-primary" /> : null}
                                            {asset.refAudioStorageKey ? <Mic className="size-3 shrink-0 text-emerald-500" /> : null}
                                        </div>

                                        <div className="flex items-center justify-between gap-1" onClick={(e) => e.stopPropagation()}>
                                            {isFailed ? (
                                                <Tooltip title={asset.errorMessage || "生成失败"}>
                                                    <Button
                                                        size="small"
                                                        type="link"
                                                        danger
                                                        icon={<RefreshCw className="size-3" />}
                                                        loading={busyKey === `asset:${asset.id}`}
                                                        onClick={() => void onQuickGenAsset(asset.id)}
                                                        className="!h-5 !px-0 !text-[11px]"
                                                    >
                                                        失败重试
                                                    </Button>
                                                </Tooltip>
                                            ) : isStuck ? (
                                                <Tooltip title="长时间未返回，强制换号重试">
                                                    <Button
                                                        size="small"
                                                        type="link"
                                                        icon={<RefreshCw className="size-3" />}
                                                        loading={busyKey === `asset:${asset.id}`}
                                                        onClick={() => void onQuickGenAsset(asset.id)}
                                                        className="!h-5 !px-0 !text-[11px]"
                                                    >
                                                        卡死重试
                                                    </Button>
                                                </Tooltip>
                                            ) : isGenerating ? (
                                                <span className="truncate text-[10px] text-primary">生成中 {formatElapsed(elapsed)}</span>
                                            ) : !asset.imageStorageKey ? (
                                                <Button
                                                    size="small"
                                                    type="link"
                                                    icon={<Sparkles className="size-3" />}
                                                    loading={busyKey === `asset:${asset.id}`}
                                                    onClick={() => void onQuickGenAsset(asset.id)}
                                                    className="!h-5 !px-0 !text-[11px]"
                                                >
                                                    待定妆
                                                </Button>
                                            ) : (
                                                <div className="flex items-center gap-0.5">
                                                    <span className="text-[10px] text-muted-foreground">已定妆</span>
                                                    <Tooltip title="重绘定妆图">
                                                        <Button
                                                            size="small"
                                                            type="text"
                                                            icon={<RefreshCw className="size-3 text-muted-foreground" />}
                                                            loading={busyKey === `asset:${asset.id}`}
                                                            onClick={() => void onQuickGenAsset(asset.id)}
                                                            className="!h-5 !w-5 !min-w-0 !p-0"
                                                        />
                                                    </Tooltip>
                                                </div>
                                            )}

                                            <Popconfirm title={`删除设定「${asset.name}」？`} onConfirm={() => void onDeleteAsset(asset.id)}>
                                                <Button size="small" type="text" danger icon={<Trash2 className="size-3" />} className="!h-5 !w-5 !min-w-0 !p-0" />
                                            </Popconfirm>
                                        </div>
                                    </div>
                                </div>
                            );
                        })}
                    </div>
                )}
            </div>
        </div>
    );
});
