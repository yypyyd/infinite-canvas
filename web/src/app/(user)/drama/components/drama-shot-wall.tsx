"use client";

import { useMemo, useState } from "react";
import { Alert, Checkbox, Empty, Tag, Tooltip } from "antd";
import { Layers } from "lucide-react";

const TAG_ERROR = "!mr-0 !border-rose-500/35 !bg-rose-500/12 !text-rose-700 dark:!bg-rose-500/20 dark:!text-rose-300";
const TAG_WARN = "!mr-0 !border-orange-500/35 !bg-orange-500/12 !text-orange-700 dark:!bg-orange-500/20 dark:!text-amber-300";
const TAG_INFO = "!mr-0 !border-sky-500/30 !bg-sky-500/10 !text-sky-700 dark:!bg-sky-500/20 dark:!text-sky-300";

import { analyzeDramaShots, type DramaShotLintEntry } from "@/lib/drama-shot-lint";
import type { DramaAsset, DramaShot } from "@/services/api/drama";
import { workspaceFileUrl } from "@/services/api/workspace";
import { cn } from "@/lib/utils";
import { useUserStore } from "@/stores/use-user-store";

type DramaShotWallProps = {
    shots: DramaShot[];
    episodeScript: string;
    paceStyle?: string;
    voiceMode?: string;
    aspectRatio?: string;
    selectedShotId?: string;
    assetsById: ReadonlyMap<string, DramaAsset>;
    onSelect: (shotId: string) => void;
};

const BUCKET_COLORS: Record<string, string> = {
    大特写: "bg-primary",
    特写: "bg-primary/85",
    近景: "bg-sky-500",
    中近景: "bg-sky-400",
    中景: "bg-emerald-500",
    全景: "bg-orange-500",
    远景: "bg-violet-500",
    未标注: "bg-muted-foreground/30",
};

function inspectBadge(entry: DramaShotLintEntry) {
    if (!entry.hasVideo) return <Tag className="!mr-0">未拍</Tag>;
    if (entry.inspectState === "passed") return <Tag className="!mr-0 !border-emerald-500/35 !bg-emerald-500/12 !text-emerald-700 dark:!bg-emerald-500/20 dark:!text-emerald-300">质检通过</Tag>;
    if (entry.inspectState === "unavailable") return <Tag className={TAG_INFO}>质检未跑通</Tag>;
    if (entry.inspectState === "pending") return <Tag className={TAG_INFO}>质检中</Tag>;
    return <Tag className="!mr-0 !border-amber-500/35 !bg-amber-500/12 !text-amber-800 dark:!bg-amber-500/20 dark:!text-amber-300">待复核</Tag>;
}

function statusDotClass(entry: DramaShotLintEntry): string {
    if (entry.hasBlockingIssue) return "bg-destructive";
    if (entry.hasWarning) return "bg-amber-500";
    if (entry.inspectState === "passed") return "bg-emerald-500";
    if (entry.inspectState === "unavailable") return "bg-sky-500";
    return "bg-muted-foreground/30";
}

export function DramaShotWall({ shots, episodeScript, paceStyle, voiceMode, aspectRatio = "9:16", selectedShotId, assetsById, onSelect }: DramaShotWallProps) {
    const thumbAspect = aspectRatio === "16:9" ? "16 / 9" : aspectRatio === "1:1" ? "1 / 1" : aspectRatio === "4:3" ? "4 / 3" : aspectRatio === "3:4" ? "3 / 4" : "9 / 16";
    const userId = useUserStore((s) => s.user?.id || "");
    const organizationId = useUserStore((s) => s.user?.organizationId || "");
    const [onlyRisky, setOnlyRisky] = useState(false);

    const summary = useMemo(() => analyzeDramaShots(shots, { assetsById, episodeScript, paceStyle, voiceMode }), [assetsById, episodeScript, paceStyle, shots, voiceMode]);

    const visibleEntries = useMemo(() => (onlyRisky ? summary.entries.filter((e) => e.hasBlockingIssue || e.hasWarning) : summary.entries), [onlyRisky, summary.entries]);
    const totalBuckets = summary.entries.length || 1;

    return (
        <div className="flex flex-col gap-3 pb-6">
            <div className="flex flex-col gap-2.5 rounded-2xl border border-border bg-card p-3">
                <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex items-center gap-2">
                        <Layers className="size-4 text-primary" />
                        <span className="text-sm font-semibold text-foreground">导演镜头墙</span>
                        <span className="text-xs text-muted-foreground">零算力分镜体检 · 点击镜头进入精修 · 景别右上角/角标带 * 为脚本推断</span>
                    </div>
                    <div className="flex flex-wrap items-center gap-2">
                        {summary.errorCount > 0 ? <Tag className={TAG_ERROR}>交付硬伤 {summary.errorCount}</Tag> : null}
                        {summary.scriptErrorCount > 0 ? <Tag className={TAG_ERROR}>剧本保真硬伤 {summary.scriptErrorCount}</Tag> : null}
                        {summary.warnCount > 0 ? <Tag className={TAG_WARN}>拍摄前工艺提醒 {summary.warnCount}</Tag> : null}
                        {summary.errorCount === 0 && summary.warnCount === 0 && summary.scriptErrorCount === 0 ? (
                            <Tag className="!mr-0 !border-emerald-500/35 !bg-emerald-500/12 !text-emerald-700 dark:!text-emerald-300">未见镜头硬伤 · 剧本逐字对齐</Tag>
                        ) : null}
                        <Checkbox disabled={summary.riskyShotCount === 0} checked={onlyRisky} onChange={(e) => setOnlyRisky(e.target.checked)}>
                            <span className="text-xs">只看风险镜头 ({summary.riskyShotCount})</span>
                        </Checkbox>
                    </div>
                </div>

                <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-muted-foreground">
                    <span>
                        预估总时长 <strong className="font-semibold text-foreground">{summary.totalPlannedSec.toFixed(1)}s</strong>
                    </span>
                    <span>
                        已拍成片 <strong className="font-semibold text-foreground">{summary.totalTrimmedShotSec.toFixed(1)}s</strong>
                    </span>
                    <span>
                        中位计划镜长 <strong className="font-semibold text-foreground">{summary.medianShotSec.toFixed(1)}s</strong>
                    </span>
                    <span>
                        台词 <strong className="font-semibold text-foreground">{summary.totalDialogueHan}</strong> 字
                    </span>
                    <span className="text-muted-foreground/80">{summary.paceLabel}</span>
                </div>

                {summary.shotSizeBuckets.length > 0 ? (
                    <div className="flex flex-wrap items-center gap-2">
                        <div className="flex h-1.5 min-w-28 flex-1 overflow-hidden rounded-full bg-muted">
                            {summary.shotSizeBuckets.map((b) => (
                                <div key={b.label} className={BUCKET_COLORS[b.label] || "bg-muted-foreground/30"} style={{ width: `${(b.count / totalBuckets) * 100}%` }} />
                            ))}
                        </div>
                        <div className="flex flex-wrap items-center gap-x-2.5 gap-y-1">
                            {summary.shotSizeBuckets.map((b) => (
                                <span key={b.label} className="inline-flex items-center gap-1 text-[11px] text-muted-foreground">
                                    <span className={cn("size-1.5 rounded-full", BUCKET_COLORS[b.label] || "bg-muted-foreground/30")} />
                                    {b.label} {b.count}
                                </span>
                            ))}
                        </div>
                    </div>
                ) : null}

                {summary.episodeNotes.length > 0 ? (
                    <Alert
                        type={summary.scriptErrorCount > 0 ? "error" : "info"}
                        showIcon
                        className="!py-2"
                        message={
                            <span className="text-xs font-medium">
                                {summary.scriptErrorCount > 0 ? `剧本保真硬伤与整集提示（${summary.episodeNotes.length}）` : `导演整集提示（${summary.episodeNotes.length}）`}
                            </span>
                        }
                        description={
                            <ul className="m-0 flex list-disc flex-col gap-1 pl-4 text-xs leading-relaxed text-muted-foreground">
                                {summary.episodeNotes.map((note, idx) => (
                                    <li key={idx}>{note}</li>
                                ))}
                            </ul>
                        }
                    />
                ) : null}
            </div>

            {visibleEntries.length === 0 ? (
                <div className="flex flex-col items-center justify-center gap-2 rounded-2xl border border-dashed border-border bg-card/50 py-10">
                    <Empty description="当前筛选下没有风险镜头" />
                    <Checkbox checked={onlyRisky} onChange={(e) => setOnlyRisky(e.target.checked)}>
                        <span className="text-xs">查看全部镜头</span>
                    </Checkbox>
                </div>
            ) : (
                <div className="@container">
                    <div className="grid grid-cols-2 gap-2.5 @[480px]:grid-cols-3 @[680px]:grid-cols-4 @[960px]:grid-cols-5 @[1200px]:grid-cols-6">
                        {visibleEntries.map((entry) => {
                            const { shot } = entry;
                            const isSelected = shot.id === selectedShotId;
                            const thumbUrl = shot.keyframeStorageKey ? workspaceFileUrl(shot.keyframeStorageKey, userId, organizationId, "thumb") : "";
                            const craftIssues = entry.issues.filter((i) => i.severity === "error" || i.severity === "warn").sort((a, b) => (a.severity === b.severity ? 0 : a.severity === "error" ? -1 : 1));
                            const infoIssues = entry.issues.filter((i) => i.severity === "info");
                            const shownIssues = craftIssues.slice(0, 2);
                            const extraCount = craftIssues.length - shownIssues.length;
                            const overPlannedSec = !entry.hasVideo && shot.durationSec > summary.maxShotSec;
                            const tooltipContent = (
                                <div className="flex max-w-xs flex-col gap-1 text-xs">
                                    <div className="font-semibold">
                                        第 {shot.sortOrder} 镜 · {(shot.title || "未命名").slice(0, 14)}（{entry.shotSizeLabel}
                                        {entry.shotSizeFromPrompt ? "·推断" : ""}）
                                    </div>
                                    {shot.cameraMove ? <div>运镜：{shot.cameraMove}</div> : null}
                                    {shot.lightingNote ? <div>光线：{shot.lightingNote}</div> : null}
                                    {craftIssues.length > 0 || infoIssues.length > 0 ? (
                                        <ul className="m-0 list-disc pl-4 leading-snug">
                                            {craftIssues.map((iss) => (
                                                <li key={iss.code} className="mb-1">
                                                    {iss.message}
                                                </li>
                                            ))}
                                            {infoIssues.map((iss) => (
                                                <li key={iss.code} className="text-white/65">
                                                    {iss.message}
                                                </li>
                                            ))}
                                        </ul>
                                    ) : (
                                        <div>未发现景别/台词/运镜/声线问题</div>
                                    )}
                                </div>
                            );

                            const infoTag = craftIssues.length === 0 ? infoIssues[0] : undefined;
                            const slateText = (shot.visualPrompt || shot.keyframePrompt || "待出首帧").replace(/\s+/g, " ");
                            return (
                                <Tooltip key={shot.id} title={tooltipContent} placement="right">
                                    <div
                                        role="button"
                                        tabIndex={0}
                                        onClick={() => onSelect(shot.id)}
                                        onKeyDown={(e) => {
                                            if (e.key === "Enter" || e.key === " ") {
                                                e.preventDefault();
                                                onSelect(shot.id);
                                            }
                                        }}
                                        className={cn(
                                            "flex cursor-pointer flex-col overflow-hidden rounded-xl border bg-card transition hover:border-primary/60 hover:ring-1 hover:ring-primary/20",
                                            isSelected ? "border-primary ring-1 ring-primary/25" : entry.hasBlockingIssue ? "border-destructive/60" : entry.hasWarning ? "border-amber-500/45" : "border-border",
                                        )}
                                    >
                                        <div className={cn("relative w-full overflow-hidden", thumbUrl ? "bg-muted" : "bg-muted/65")} style={{ aspectRatio: thumbAspect }}>
                                            {thumbUrl ? (
                                                // eslint-disable-next-line @next/next/no-img-element
                                                <img src={thumbUrl} alt={`镜 ${shot.sortOrder}`} loading="lazy" className="h-full w-full object-cover" />
                                            ) : (
                                                <div className="flex h-full w-full flex-col justify-center gap-1 px-2.5 pb-5 pt-5">
                                                    {shot.cameraMove ? <div className="truncate text-[10px] leading-3 text-muted-foreground">运镜：{shot.cameraMove}</div> : null}
                                                    <p className="m-0 line-clamp-2 text-[11px] leading-4 text-foreground/80">{slateText}</p>
                                                </div>
                                            )}
                                            <div className="absolute left-1.5 top-1.5 flex items-center gap-1 rounded bg-black/65 px-1.5 py-0.5">
                                                <span className="text-[11px] font-semibold leading-none text-white">#{shot.sortOrder}</span>
                                            </div>
                                            <div className="absolute right-1.5 top-1.5 flex items-center gap-1">
                                                {shot.continueFromPrev ? <span className="rounded bg-primary px-1.5 py-0.5 text-[10px] font-medium leading-none text-primary-foreground">接尾帧</span> : null}
                                                <span className={cn("rounded px-1.5 py-0.5 text-[11px] leading-none text-white", overPlannedSec ? "bg-rose-600/90" : "bg-black/65")}>
                                                    {entry.effectiveDurationSec.toFixed(1)}
                                                    {overPlannedSec ? "s超" : "s"}
                                                </span>
                                            </div>
                                            <div className="absolute inset-x-1.5 bottom-1.5 flex items-center justify-between gap-1">
                                                <span className={cn("rounded px-1.5 py-0.5 text-[10px] leading-none", entry.shotSizeLabel === "未标注" ? "bg-black/55 text-white/80" : "bg-black/70 text-white")}>
                                                    {entry.shotSizeLabel}
                                                    {entry.shotSizeFromPrompt && entry.shotSizeLabel !== "未标注" ? "*" : ""}
                                                </span>
                                                {entry.isVoiceover ? <span className="rounded bg-primary/90 px-1.5 py-0.5 text-[10px] leading-none text-primary-foreground">画外音</span> : null}
                                            </div>
                                        </div>

                                        <div className="flex flex-col gap-1.5 p-2">
                                            <div className="flex items-center justify-between gap-1.5">
                                                <div className="flex min-w-0 items-center gap-1.5">
                                                    <span className={cn("size-2 shrink-0 rounded-full", statusDotClass(entry))} />
                                                    <span className="truncate text-xs font-medium text-foreground">{entry.hanCount > 0 ? entry.speakerName : "无台词"}</span>
                                                </div>
                                                {entry.hanCount > 0 ? <span className="shrink-0 text-[11px] text-muted-foreground">{entry.hanCount}字</span> : null}
                                            </div>

                                            <p className="m-0 line-clamp-2 min-h-8 text-xs leading-4 text-muted-foreground">{shot.dialogue || "—"}</p>

                                            <div className="flex flex-wrap items-center gap-1">
                                                {inspectBadge(entry)}
                                                {shownIssues.map((iss) => (
                                                    <Tag key={iss.code} className={cn(iss.severity === "error" ? TAG_ERROR : TAG_WARN, "!px-1.5 !text-[11px]")}>
                                                        {iss.short}
                                                    </Tag>
                                                ))}
                                                {infoTag ? (
                                                    <Tag className={cn(TAG_INFO, "!px-1.5 !text-[11px]")} title={infoTag.message}>
                                                        {infoTag.short}
                                                    </Tag>
                                                ) : null}
                                                {extraCount > 0 ? <Tag className="!mr-0 !px-1">+{extraCount}</Tag> : null}
                                            </div>
                                        </div>
                                    </div>
                                </Tooltip>
                            );
                        })}
                    </div>
                </div>
            )}
        </div>
    );
}
