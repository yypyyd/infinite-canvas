"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { App, Button, Input, Modal, Segmented, Select, Slider, Spin, Switch, Tag, Tooltip } from "antd";
import { Copy, Download, Film, Image as ImageIcon, RefreshCw, Sparkles } from "lucide-react";
import { saveAs } from "file-saver";

import { useCopyText } from "@/hooks/use-copy-text";
import { cn } from "@/lib/utils";
import { generateDramaPublishKit, type DramaEpisode, type DramaProject, type DramaPublishKit, type DramaShot } from "@/services/api/drama";
import { workspaceFileUrl } from "@/services/api/workspace";
import { useUserStore } from "@/stores/use-user-store";

type DramaPublishKitModalProps = {
    open: boolean;
    onClose: () => void;
    project: DramaProject;
    episode: DramaEpisode;
    shots: DramaShot[];
};

const PLATFORM_FIELDS: Array<{ label: string; badgeColor: string; key: "douyinTitle" | "videoChannelTitle" | "xiaohongshuTitle" }> = [
    { label: "抖音", badgeColor: "blue", key: "douyinTitle" },
    { label: "视频号", badgeColor: "green", key: "videoChannelTitle" },
    { label: "小红书", badgeColor: "magenta", key: "xiaohongshuTitle" },
];

function resolveCoverCanvasSize(aspectRatio: string): { width: number; height: number } {
    switch (aspectRatio) {
        case "16:9":
            return { width: 1280, height: 720 };
        case "4:3":
            return { width: 960, height: 720 };
        case "3:4":
            return { width: 720, height: 960 };
        case "1:1":
            return { width: 1080, height: 1080 };
        default:
            return { width: 720, height: 1280 };
    }
}

function wrapHeadlineLines(ctx: CanvasRenderingContext2D, text: string, maxWidth: number): string[] {
    const clean = text.trim();
    if (!clean) return [];
    const lines: string[] = [];
    let current = "";
    for (const ch of clean) {
        if (ch === "\n") {
            if (current) lines.push(current);
            current = "";
            continue;
        }
        const next = current + ch;
        if (current && ctx.measureText(next).width > maxWidth) {
            lines.push(current);
            current = ch;
        } else {
            current = next;
        }
    }
    if (current) lines.push(current);
    return lines.slice(0, 3);
}

function drawCoverSource(ctx: CanvasRenderingContext2D, source: CanvasImageSource, srcW: number, srcH: number, dstW: number, dstH: number) {
    if (!srcW || !srcH) return;
    const scale = Math.max(dstW / srcW, dstH / srcH);
    const drawW = srcW * scale;
    const drawH = srcH * scale;
    const dx = (dstW - drawW) / 2;
    const dy = (dstH - drawH) / 2;
    ctx.drawImage(source, dx, dy, drawW, drawH);
}

export function DramaPublishKitModal({ open, onClose, project, episode, shots }: DramaPublishKitModalProps) {
    const { message } = App.useApp();
    const copyText = useCopyText();
    const userId = useUserStore((s) => s.user?.id || "");
    const organizationId = useUserStore((s) => s.user?.organizationId || "");

    const canvasRef = useRef<HTMLCanvasElement>(null);
    const videoRef = useRef<HTMLVideoElement>(null);
    const loadedImageRef = useRef<HTMLImageElement | null>(null);
    const fetchedEpisodeIdRef = useRef<string>("");

    const [loadingKit, setLoadingKit] = useState(false);
    const [kit, setKit] = useState<DramaPublishKit | null>(null);
    const [selectedShotId, setSelectedShotId] = useState<string>("");
    const [seekSec, setSeekSec] = useState(0);
    const [videoDuration, setVideoDuration] = useState(0);
    const [showTitle, setShowTitle] = useState(true);
    const [titleStyle, setTitleStyle] = useState<"gold" | "minimal">("gold");
    const [headline, setHeadline] = useState("");
    const [subline, setSubline] = useState("");
    const [frameReadyTick, setFrameReadyTick] = useState(0);

    const coverShots = useMemo(() => shots.filter((s) => Boolean(s.videoStorageKey || s.keyframeStorageKey)), [shots]);
    const selectedShot = useMemo(() => coverShots.find((s) => s.id === selectedShotId) || coverShots[0] || null, [coverShots, selectedShotId]);
    const canvasSize = useMemo(() => resolveCoverCanvasSize(project.aspectRatio || "9:16"), [project.aspectRatio]);

    const selectedVideoUrl = selectedShot?.videoStorageKey ? workspaceFileUrl(selectedShot.videoStorageKey, userId, organizationId) : "";
    const selectedImageUrl = !selectedVideoUrl && selectedShot?.keyframeStorageKey ? workspaceFileUrl(selectedShot.keyframeStorageKey, userId, organizationId) : "";

    const fetchKit = useCallback(async () => {
        fetchedEpisodeIdRef.current = episode.id;
        setLoadingKit(true);
        try {
            const res = await generateDramaPublishKit(episode.id);
            setKit(res);
            setHeadline(res.coverHeadline || episode.title || project.title);
            setSubline(res.coverSubline || `第${episode.episodeNo}集 · ${project.title}`);
            if (res.coverShotId && coverShots.some((s) => s.id === res.coverShotId)) {
                setSelectedShotId(res.coverShotId);
            } else if (coverShots[0]) {
                setSelectedShotId((prev) => (prev && coverShots.some((s) => s.id === prev) ? prev : coverShots[0].id));
            }
        } catch (error) {
            fetchedEpisodeIdRef.current = "";
            message.error(error instanceof Error ? error.message : "生成发布文案失败");
        } finally {
            setLoadingKit(false);
        }
    }, [coverShots, episode.episodeNo, episode.id, episode.title, message, project.title]);

    useEffect(() => {
        if (!open) return;
        if (!selectedShotId && coverShots[0]) {
            setSelectedShotId(coverShots[0].id);
        }
        if (fetchedEpisodeIdRef.current !== episode.id) {
            setKit(null);
            setHeadline(episode.title || project.title);
            setSubline(`第${episode.episodeNo}集 · ${project.title}`);
            void fetchKit();
        }
    }, [coverShots, episode.episodeNo, episode.id, episode.title, fetchKit, open, project.title, selectedShotId]);

    useEffect(() => {
        if (!open || !selectedImageUrl) {
            loadedImageRef.current = null;
            return;
        }
        let cancelled = false;
        const img = new window.Image();
        img.crossOrigin = "anonymous";
        img.onload = () => {
            if (cancelled) return;
            loadedImageRef.current = img;
            setFrameReadyTick((t) => t + 1);
        };
        img.src = selectedImageUrl;
        return () => {
            cancelled = true;
        };
    }, [open, selectedImageUrl]);

    const renderCanvas = useCallback(() => {
        const canvas = canvasRef.current;
        if (!canvas) return;
        const ctx = canvas.getContext("2d");
        if (!ctx) return;

        const { width, height } = canvasSize;
        if (canvas.width !== width || canvas.height !== height) {
            canvas.width = width;
            canvas.height = height;
        }

        ctx.fillStyle = "#0b0d12";
        ctx.fillRect(0, 0, width, height);

        const vid = videoRef.current;
        if (selectedVideoUrl && vid && vid.readyState >= 2 && vid.videoWidth > 0) {
            drawCoverSource(ctx, vid, vid.videoWidth, vid.videoHeight, width, height);
        } else if (selectedImageUrl && loadedImageRef.current && loadedImageRef.current.naturalWidth > 0) {
            drawCoverSource(ctx, loadedImageRef.current, loadedImageRef.current.naturalWidth, loadedImageRef.current.naturalHeight, width, height);
        }

        if (!showTitle) return;

        const isPortrait = height >= width;
        const shortSide = Math.min(width, height);

        const gradStart = height * (isPortrait ? 0.54 : 0.48);
        const grad = ctx.createLinearGradient(0, gradStart, 0, height);
        grad.addColorStop(0, "rgba(0, 0, 0, 0)");
        grad.addColorStop(0.55, "rgba(0, 0, 0, 0.56)");
        grad.addColorStop(1, "rgba(0, 0, 0, 0.88)");
        ctx.fillStyle = grad;
        ctx.fillRect(0, gradStart, width, height - gradStart);

        const cleanHeadline = headline.trim();
        const cleanSubline = subline.trim();
        const headlineFontSize = Math.round(shortSide * (isPortrait ? 0.115 : 0.105));
        const sublineFontSize = Math.round(shortSide * (isPortrait ? 0.042 : 0.04));
        const fontFamily = '"PingFang SC", "Microsoft YaHei", "Noto Sans SC", system-ui, sans-serif';

        ctx.textAlign = "center";
        ctx.textBaseline = "middle";

        ctx.font = `900 ${headlineFontSize}px ${fontFamily}`;
        const lines = wrapHeadlineLines(ctx, cleanHeadline, width * 0.86);
        const lineHeight = headlineFontSize * 1.2;
        const bottomMargin = height * (isPortrait ? 0.1 : 0.09);
        const totalHeadlineHeight = lines.length * lineHeight;
        const cursorY = height - bottomMargin - totalHeadlineHeight / 2;

        if (cleanSubline) {
            ctx.font = `700 ${sublineFontSize}px ${fontFamily}`;
            const badgeY = height - bottomMargin - totalHeadlineHeight - sublineFontSize * 1.35;
            const padX = sublineFontSize * 0.75;
            const badgeH = sublineFontSize * 1.65;
            const textW = ctx.measureText(cleanSubline).width;
            const badgeW = Math.min(width * 0.84, textW + padX * 2);
            const rx = (width - badgeW) / 2;
            const ry = badgeY - badgeH / 2;
            const radius = badgeH / 2;

            ctx.save();
            ctx.beginPath();
            ctx.roundRect(rx, ry, badgeW, badgeH, radius);
            ctx.fillStyle = titleStyle === "gold" ? "rgba(245, 158, 11, 0.92)" : "rgba(15, 23, 42, 0.72)";
            ctx.fill();
            if (titleStyle === "minimal") {
                ctx.strokeStyle = "rgba(255, 255, 255, 0.45)";
                ctx.lineWidth = 2;
                ctx.stroke();
            }
            ctx.fillStyle = titleStyle === "gold" ? "#111827" : "#f8fafc";
            ctx.fillText(cleanSubline, width / 2, badgeY + 1, width * 0.8);
            ctx.restore();
        }

        if (lines.length > 0) {
            ctx.save();
            ctx.font = `900 ${headlineFontSize}px ${fontFamily}`;
            ctx.lineJoin = "round";
            const startY = cursorY - ((lines.length - 1) * lineHeight) / 2;
            lines.forEach((line, idx) => {
                const y = startY + idx * lineHeight;
                ctx.shadowColor = "rgba(0, 0, 0, 0.82)";
                ctx.shadowBlur = Math.round(shortSide * 0.025);
                ctx.shadowOffsetY = Math.round(shortSide * 0.008);

                if (titleStyle === "gold") {
                    ctx.lineWidth = Math.max(8, Math.round(headlineFontSize * 0.14));
                    ctx.strokeStyle = "#111827";
                    ctx.strokeText(line, width / 2, y);
                    const textGrad = ctx.createLinearGradient(0, y - headlineFontSize / 2, 0, y + headlineFontSize / 2);
                    textGrad.addColorStop(0, "#fffbeb");
                    textGrad.addColorStop(0.55, "#fde68a");
                    textGrad.addColorStop(1, "#f59e0b");
                    ctx.fillStyle = textGrad;
                    ctx.fillText(line, width / 2, y);
                } else {
                    ctx.lineWidth = Math.max(5, Math.round(headlineFontSize * 0.08));
                    ctx.strokeStyle = "rgba(0, 0, 0, 0.75)";
                    ctx.strokeText(line, width / 2, y);
                    ctx.fillStyle = "#ffffff";
                    ctx.fillText(line, width / 2, y);
                }
            });
            ctx.restore();
        }
    }, [canvasSize, headline, selectedImageUrl, selectedVideoUrl, showTitle, subline, titleStyle]);

    useEffect(() => {
        if (!open) return;
        renderCanvas();
    }, [frameReadyTick, open, renderCanvas]);

    const handleSelectCoverShot = (id: string) => {
        setSelectedShotId(id);
        setSeekSec(0);
        setVideoDuration(0);
    };

    const handleSeek = (val: number) => {
        setSeekSec(val);
        const vid = videoRef.current;
        if (vid && Number.isFinite(val)) {
            vid.currentTime = Math.min(Math.max(0, val), Math.max(0, (vid.duration || val) - 0.04));
        }
    };

    const handleDownloadCover = () => {
        const canvas = canvasRef.current;
        if (!canvas || !selectedShot) {
            message.warning("请先等待至少一个分镜生成首帧或视频");
            return;
        }
        renderCanvas();
        canvas.toBlob((blob) => {
            if (!blob) {
                message.error("封面导出失败，请重试");
                return;
            }
            const fileName = `${project.title || "漫剧"}-${episode.title || "分集"}-封面.png`;
            saveAs(blob, fileName);
            message.success("高清封面 PNG 已下载");
        }, "image/png");
    };

    const handleCopyAll = () => {
        if (!kit) return;
        const hashTags = kit.tags.map((t) => `#${t}`).join(" ");
        const bundle = [`【抖音标题】${kit.douyinTitle}`, `【视频号标题】${kit.videoChannelTitle}`, `【小红书标题】${kit.xiaohongshuTitle}`, `【剧情导语】${kit.summary}`, `【推荐话题】${hashTags}`].join("\n");
        copyText(bundle, "已复制全套发布文案与话题标签");
    };

    const isPortrait = canvasSize.height >= canvasSize.width;

    return (
        <Modal
            open={open}
            onCancel={onClose}
            footer={null}
            width={920}
            centered
            title={
                <div className="flex items-center gap-2">
                    <Sparkles className="size-4 text-primary" />
                    <span>高光封面与平台发布文案</span>
                    <Tag color="blue" className="!mr-0">
                        浏览器本地出图 · 0 算力
                    </Tag>
                </div>
            }
        >
            <div className="grid grid-cols-1 gap-5 pt-2 md:grid-cols-12">
                {/* Left 5 Cols: Cover Generator (max-h-[72vh] + sticky bottom download) */}
                <div className="flex max-h-[72vh] flex-col overflow-hidden md:col-span-5">
                    <div className="mb-2 flex shrink-0 items-center justify-between gap-2">
                        <span className="text-xs font-semibold text-foreground">
                            1. 截取高光封面（{canvasSize.width}×{canvasSize.height}）
                        </span>
                        {kit?.coverShotOrder ? (
                            <Tag color="gold" className="!mr-0">
                                AI 推荐镜 #{kit.coverShotOrder}
                            </Tag>
                        ) : null}
                    </div>

                    {coverShots.length > 0 ? (
                        <>
                            <div className="thin-scrollbar flex min-h-0 flex-1 flex-col gap-2.5 overflow-y-auto pr-1">
                                <Select
                                    size="small"
                                    value={selectedShot?.id}
                                    onChange={handleSelectCoverShot}
                                    options={coverShots.map((s) => ({
                                        label: `#${s.sortOrder} ${s.title}${s.videoStorageKey ? "" : "（首帧）"}`,
                                        value: s.id,
                                    }))}
                                />

                                {/* Horizontal Storyboard Frame Strip */}
                                <div className="thin-scrollbar flex items-center gap-1.5 overflow-x-auto pb-1">
                                    {coverShots.map((s) => {
                                        const active = s.id === selectedShot?.id;
                                        return (
                                            <button
                                                key={s.id}
                                                type="button"
                                                onClick={() => handleSelectCoverShot(s.id)}
                                                title={`#${s.sortOrder} ${s.title}`}
                                                className={cn(
                                                    "relative h-12 w-12 shrink-0 cursor-pointer overflow-hidden rounded-lg border bg-muted transition",
                                                    active ? "border-primary ring-1 ring-primary/40" : "border-border opacity-80 hover:opacity-100",
                                                )}
                                            >
                                                {s.keyframeStorageKey ? (
                                                    <img src={workspaceFileUrl(s.keyframeStorageKey, userId, organizationId, "thumb")} alt={s.title} className="h-full w-full object-cover" />
                                                ) : (
                                                    <div className="flex h-full w-full items-center justify-center bg-black/80 text-white/70">
                                                        <Film className="size-3.5" />
                                                    </div>
                                                )}
                                                <span className="absolute bottom-0.5 right-0.5 rounded bg-black/70 px-1 text-[9px] leading-tight text-white">#{s.sortOrder}</span>
                                            </button>
                                        );
                                    })}
                                </div>

                                {selectedVideoUrl ? (
                                    <video
                                        ref={videoRef}
                                        key={selectedVideoUrl}
                                        src={selectedVideoUrl}
                                        crossOrigin="anonymous"
                                        muted
                                        playsInline
                                        preload="auto"
                                        className="hidden"
                                        onLoadedMetadata={(e) => {
                                            const vid = e.currentTarget;
                                            const dur = Number.isFinite(vid.duration) ? vid.duration : 0;
                                            setVideoDuration(dur);
                                            const target = dur > 0.4 ? Math.min(dur - 0.1, Math.max(0.25, dur * 0.35)) : 0;
                                            setSeekSec(target);
                                            vid.currentTime = target;
                                        }}
                                        onLoadedData={() => setFrameReadyTick((t) => t + 1)}
                                        onSeeked={() => setFrameReadyTick((t) => t + 1)}
                                    />
                                ) : null}

                                <div className="flex items-center justify-center overflow-hidden rounded-xl border border-border bg-black/90 p-2">
                                    <canvas ref={canvasRef} className={isPortrait ? "max-h-[260px] w-auto rounded-lg object-contain shadow-md" : "max-h-[210px] w-full rounded-lg object-contain shadow-md"} />
                                </div>

                                {selectedVideoUrl && videoDuration > 0.2 ? (
                                    <div className="flex flex-col gap-1">
                                        <div className="flex items-center justify-between text-[11px] text-muted-foreground">
                                            <span>
                                                拖动微调定格：{seekSec.toFixed(2)}s / {videoDuration.toFixed(1)}s
                                            </span>
                                            <div className="flex items-center gap-1">
                                                {[0.2, 0.5, 0.8].map((ratio) => (
                                                    <button
                                                        key={ratio}
                                                        type="button"
                                                        onClick={() => handleSeek(Number((videoDuration * ratio).toFixed(2)))}
                                                        className="cursor-pointer rounded border border-border bg-muted/40 px-1.5 py-0.5 text-muted-foreground transition hover:border-primary hover:text-primary"
                                                    >
                                                        <span className="text-[10px] leading-none">{Math.round(ratio * 100)}%</span>
                                                    </button>
                                                ))}
                                            </div>
                                        </div>
                                        <Slider min={0} max={Math.max(0.1, Number((videoDuration - 0.05).toFixed(2)))} step={0.05} value={seekSec} onChange={handleSeek} />
                                    </div>
                                ) : null}

                                <div className="flex flex-col gap-2 rounded-xl border border-border bg-muted/20 p-2.5">
                                    <div className="flex items-center justify-between gap-2">
                                        <span className="text-xs font-medium text-foreground">叠加封面花字</span>
                                        <div className="flex items-center gap-2">
                                            {showTitle ? (
                                                <Segmented
                                                    size="small"
                                                    value={titleStyle}
                                                    onChange={(v) => setTitleStyle(v as "gold" | "minimal")}
                                                    options={[
                                                        { label: "燃系金白", value: "gold" },
                                                        { label: "极简白字", value: "minimal" },
                                                    ]}
                                                />
                                            ) : null}
                                            <Switch size="small" checked={showTitle} onChange={setShowTitle} />
                                        </div>
                                    </div>
                                    {showTitle ? (
                                        <>
                                            <Input size="small" value={headline} onChange={(e) => setHeadline(e.target.value)} placeholder="封面主标题（建议 4–10 字）" />
                                            <Input size="small" value={subline} onChange={(e) => setSubline(e.target.value)} placeholder="顶部副标 / 集数标签" />
                                        </>
                                    ) : null}
                                </div>
                            </div>

                            {/* Sticky Bottom Action */}
                            <div className="mt-2.5 shrink-0 border-t border-border pt-2.5">
                                <Button type="primary" block icon={<Download className="size-3.5" />} onClick={handleDownloadCover}>
                                    下载高清封面 PNG
                                </Button>
                            </div>
                        </>
                    ) : (
                        <div className="flex h-60 flex-col items-center justify-center gap-2 rounded-xl border border-dashed border-border bg-muted/20 text-center text-xs text-muted-foreground">
                            <ImageIcon className="size-6 opacity-50" />
                            <span>本集尚未生成分镜首帧或视频，出图后即可实时截取封面</span>
                        </div>
                    )}
                </div>

                {/* Right 7 Cols: Platform Copy & Tags (max-h-[72vh] + sticky bottom copy all) */}
                <div className="flex max-h-[72vh] flex-col overflow-hidden md:col-span-7">
                    <div className="mb-2 flex shrink-0 items-center justify-between gap-2">
                        <span className="text-xs font-semibold text-foreground">2. 抖音 / 视频号 / 小红书发布文案与标签</span>
                        <Button size="small" icon={<RefreshCw className="size-3" />} loading={loadingKit} onClick={() => void fetchKit()}>
                            重新生成文案
                        </Button>
                    </div>

                    {loadingKit && !kit ? (
                        <div className="flex h-72 flex-col items-center justify-center gap-2.5 rounded-xl border border-border bg-muted/20">
                            <Spin />
                            <span className="text-xs text-muted-foreground">正在结合本集剧情与分镜提炼爆款封面语与发布文案...</span>
                        </div>
                    ) : kit ? (
                        <>
                            <div className="thin-scrollbar flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto pr-1">
                                {/* Merged Compact Platform Titles Card */}
                                <div className="flex flex-col gap-2 rounded-xl border border-border bg-muted/20 p-3">
                                    <span className="text-[11px] font-medium text-muted-foreground">各平台推荐标题</span>
                                    <div className="flex flex-col gap-2">
                                        {PLATFORM_FIELDS.map((item) => (
                                            <div key={item.key} className="flex items-center gap-2">
                                                <Tag color={item.badgeColor} className="!mr-0 w-14 shrink-0 text-center">
                                                    {item.label}
                                                </Tag>
                                                <Input
                                                    size="small"
                                                    value={kit[item.key]}
                                                    onChange={(e) => setKit((prev) => (prev ? { ...prev, [item.key]: e.target.value } : prev))}
                                                    className="flex-1"
                                                />
                                                <Tooltip title={`复制${item.label}标题`}>
                                                    <Button size="small" type="text" icon={<Copy className="size-3.5" />} onClick={() => copyText(kit[item.key], `已复制${item.label}标题`)} />
                                                </Tooltip>
                                            </div>
                                        ))}
                                    </div>
                                </div>

                                <div className="flex flex-col gap-1.5 rounded-xl border border-border bg-muted/20 p-3">
                                    <div className="flex items-center justify-between gap-2">
                                        <span className="text-[11px] font-medium text-muted-foreground">剧情导语 / 发布简介</span>
                                        <Button size="small" type="text" icon={<Copy className="size-3" />} onClick={() => copyText(kit.summary, "已复制剧情简介")}>
                                            复制
                                        </Button>
                                    </div>
                                    <Input.TextArea rows={3} value={kit.summary} onChange={(e) => setKit((prev) => (prev ? { ...prev, summary: e.target.value } : prev))} />
                                </div>

                                <div className="flex flex-col gap-1.5 rounded-xl border border-border bg-muted/20 p-3">
                                    <div className="flex items-center justify-between gap-2">
                                        <span className="text-[11px] font-medium text-muted-foreground">推荐话题标签</span>
                                        <Button size="small" type="text" icon={<Copy className="size-3" />} onClick={() => copyText(kit.tags.map((t) => `#${t}`).join(" "), "已复制全部话题标签")}>
                                            复制全部标签
                                        </Button>
                                    </div>
                                    <div className="flex flex-wrap gap-1.5">
                                        {kit.tags.map((tag) => (
                                            <Tag key={tag} color="purple" className="!mr-0 cursor-pointer" onClick={() => copyText(`#${tag}`, `已复制 #${tag}`)}>
                                                #{tag}
                                            </Tag>
                                        ))}
                                    </div>
                                </div>
                            </div>

                            {/* Sticky Bottom Action */}
                            <div className="mt-2.5 shrink-0 border-t border-border pt-2.5">
                                <Button type="primary" ghost block icon={<Copy className="size-3.5" />} onClick={handleCopyAll}>
                                    一键复制全套发布文案与标签
                                </Button>
                            </div>
                        </>
                    ) : (
                        <div className="flex h-60 flex-col items-center justify-center gap-2 rounded-xl border border-dashed border-border bg-muted/20 text-xs text-muted-foreground">
                            <span>点击右上角「重新生成文案」一键提炼各平台标题与标签</span>
                        </div>
                    )}
                </div>
            </div>
        </Modal>
    );
}
