"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { App, Button, Progress, Tag } from "antd";
import { Download, Film, Pause, Play, RotateCcw, Sparkles, Square } from "lucide-react";
import { saveAs } from "file-saver";

import { composeVideosInBrowser, isBrowserMp4ComposeSupported, type BrowserComposeClip } from "@/lib/browser-video-compose";
import { cn } from "@/lib/utils";
import type { DramaEpisode, DramaProject, DramaShot } from "@/services/api/drama";
import { workspaceFileUrl } from "@/services/api/workspace";
import { useUserStore } from "@/stores/use-user-store";
import { DramaPublishKitModal } from "./drama-publish-kit-modal";

type DramaEpisodePlayerProps = {
    project: DramaProject;
    episode: DramaEpisode;
    shots: DramaShot[];
    onSelectShot?: (shotId: string) => void;
};

type TimelineItem = {
    shot: DramaShot;
    videoUrl: string;
    voiceUrl?: string;
    muteOriginal: boolean;
    trimStart: number;
    trimEnd: number;
    duration: number;
    globalStart: number;
};

function formatClock(sec: number): string {
    const clamped = Math.max(0, Math.floor(sec));
    const m = Math.floor(clamped / 60);
    const s = clamped % 60;
    return `${m < 10 ? "0" : ""}${m}:${s < 10 ? "0" : ""}${s}`;
}

export function DramaEpisodePlayer({ project, episode, shots, onSelectShot }: DramaEpisodePlayerProps) {
    const { message } = App.useApp();
    const userId = useUserStore((s) => s.user?.id || "");
    const organizationId = useUserStore((s) => s.user?.organizationId || "");

    const videoRefA = useRef<HTMLVideoElement>(null);
    const videoRefB = useRef<HTMLVideoElement>(null);
    const voiceRef = useRef<HTMLAudioElement>(null);
    const bgmRef = useRef<HTMLAudioElement>(null);
    const abortRef = useRef<AbortController | null>(null);

    const [activeSlot, setActiveSlot] = useState<0 | 1>(0);
    const activeSlotRef = useRef<0 | 1>(0);
    const [activeIdx, setActiveIdx] = useState(0);
    const [playing, setPlaying] = useState(false);
    const [clipRelTime, setClipRelTime] = useState(0);
    const [exporting, setExporting] = useState(false);
    const [exportPercent, setExportPercent] = useState(0);
    const [exportText, setExportText] = useState("");
    const [lastExportUrl, setLastExportUrl] = useState<string>("");
    const [publishKitOpen, setPublishKitOpen] = useState(false);

    useEffect(() => {
        return () => {
            if (lastExportUrl) URL.revokeObjectURL(lastExportUrl);
        };
    }, [lastExportUrl]);

    const items = useMemo<TimelineItem[]>(() => {
        let cursor = 0;
        const list: TimelineItem[] = [];
        for (const shot of shots) {
            if (!shot.videoStorageKey) continue;
            const rawDur = Math.max(0.5, (shot.videoDurationMs || shot.durationSec * 1000 || 5000) / 1000);
            const trimStart = shot.trimStartSec && shot.trimStartSec > 0 ? Math.min(shot.trimStartSec, Math.max(0, rawDur - 0.3)) : 0;
            const trimEnd = shot.trimEndSec && shot.trimEndSec > trimStart + 0.25 ? Math.min(shot.trimEndSec, rawDur) : rawDur;
            const duration = Math.max(0.25, trimEnd - trimStart);
            const audioMode = shot.audioMode || project.voiceMode || "native";
            const useTTS = audioMode === "tts" && Boolean(shot.audioStorageKey);
            list.push({
                shot,
                videoUrl: workspaceFileUrl(shot.videoStorageKey, userId, organizationId),
                voiceUrl: useTTS ? workspaceFileUrl(shot.audioStorageKey, userId, organizationId) : undefined,
                muteOriginal: useTTS,
                trimStart,
                trimEnd,
                duration,
                globalStart: cursor,
            });
            cursor += duration;
        }
        return list;
    }, [organizationId, project.voiceMode, shots, userId]);

    const totalDuration = useMemo(() => items.reduce((acc, item) => acc + item.duration, 0), [items]);
    const bgmUrl = episode.bgmStorageKey ? workspaceFileUrl(episode.bgmStorageKey, userId, organizationId) : "";
    const currentItem = items[Math.min(activeIdx, Math.max(0, items.length - 1))] || null;

    useEffect(() => {
        if (activeIdx >= items.length && items.length > 0) setActiveIdx(0);
    }, [activeIdx, items.length]);

    const getVideoEl = useCallback((slot: 0 | 1) => (slot === 0 ? videoRefA.current : videoRefB.current), []);

    const preloadSlot = useCallback(
        (slot: 0 | 1, item: TimelineItem | undefined) => {
            const el = getVideoEl(slot);
            if (!el || !item) return;
            if (el.getAttribute("data-src") !== item.videoUrl) {
                el.src = item.videoUrl;
                el.setAttribute("data-src", item.videoUrl);
                el.load();
            }
            el.muted = item.muteOriginal;
            try {
                if (Math.abs(el.currentTime - item.trimStart) > 0.08) el.currentTime = item.trimStart;
            } catch {
                // Will seek once metadata loads
            }
        },
        [getVideoEl],
    );

    const stopAll = useCallback(() => {
        videoRefA.current?.pause();
        videoRefB.current?.pause();
        voiceRef.current?.pause();
        bgmRef.current?.pause();
        setPlaying(false);
    }, []);

    // Keep first clip & next standby clip preloaded so shot transitions never flash black
    useEffect(() => {
        const cur = items[Math.min(activeIdx, Math.max(0, items.length - 1))];
        const next = items[activeIdx + 1];
        const curSlot = activeSlotRef.current;
        const standbySlot: 0 | 1 = curSlot === 0 ? 1 : 0;
        if (cur && !playing) preloadSlot(curSlot, cur);
        if (next) preloadSlot(standbySlot, next);
    }, [activeIdx, items, playing, preloadSlot]);

    const startItem = useCallback(
        (idx: number, autoPlay: boolean) => {
            const target = items[idx];
            if (!target) {
                stopAll();
                return;
            }
            const curSlot = activeSlotRef.current;
            const standbySlot: 0 | 1 = curSlot === 0 ? 1 : 0;
            const curEl = getVideoEl(curSlot);
            const standbyEl = getVideoEl(standbySlot);

            // If standby slot already has target preloaded, swap cleanly with zero flicker
            let nextSlot: 0 | 1 = curSlot;
            if (standbyEl && standbyEl.getAttribute("data-src") === target.videoUrl && curSlot !== standbySlot) {
                curEl?.pause();
                nextSlot = standbySlot;
                activeSlotRef.current = nextSlot;
                setActiveSlot(nextSlot);
            } else if (standbyEl) {
                standbyEl.pause();
            }

            setActiveIdx(idx);
            setClipRelTime(0);
            const vid = getVideoEl(nextSlot);
            if (vid) {
                if (vid.getAttribute("data-src") !== target.videoUrl) {
                    vid.src = target.videoUrl;
                    vid.setAttribute("data-src", target.videoUrl);
                }
                vid.muted = target.muteOriginal;
                if (Math.abs(vid.currentTime - target.trimStart) > 0.08) {
                    try {
                        vid.currentTime = target.trimStart;
                    } catch {
                        // Seek on loadedmetadata
                    }
                }
                if (autoPlay) void vid.play().catch(() => undefined);
            }
            // Immediately warm up the following shot in the other slot
            const upcomingSlot: 0 | 1 = nextSlot === 0 ? 1 : 0;
            preloadSlot(upcomingSlot, items[idx + 1]);

            const vo = voiceRef.current;
            if (vo) {
                if (target.voiceUrl) {
                    vo.src = target.voiceUrl;
                    vo.currentTime = 0;
                    if (autoPlay) void vo.play().catch(() => undefined);
                } else {
                    vo.pause();
                    vo.removeAttribute("src");
                }
            }
            const bgm = bgmRef.current;
            if (bgm && bgmUrl) {
                bgm.volume = Math.min(1, Math.max(0, episode.bgmVolume ?? 0.22));
                if (autoPlay) {
                    if (bgm.paused) {
                        bgm.currentTime = target.globalStart % Math.max(1, bgm.duration || 999);
                        void bgm.play().catch(() => undefined);
                    }
                } else {
                    bgm.pause();
                }
            }
        },
        [bgmUrl, episode.bgmVolume, getVideoEl, items, preloadSlot, stopAll],
    );

    const handleTogglePlay = () => {
        if (!items.length) return;
        if (playing) {
            stopAll();
        } else {
            setPlaying(true);
            startItem(activeIdx >= items.length ? 0 : activeIdx, true);
        }
    };

    const handleRestart = () => {
        if (!items.length) return;
        setPlaying(true);
        startItem(0, true);
    };

    const handleSlotTimeUpdate = (slot: 0 | 1) => {
        if (slot !== activeSlotRef.current) return;
        const vid = getVideoEl(slot);
        if (!vid || !currentItem) return;
        const rel = Math.max(0, vid.currentTime - currentItem.trimStart);
        setClipRelTime(rel);
        if (playing && vid.currentTime >= currentItem.trimEnd - 0.05) {
            if (activeIdx + 1 < items.length) {
                startItem(activeIdx + 1, true);
            } else {
                stopAll();
            }
        }
    };

    const handleSlotEnded = (slot: 0 | 1) => {
        if (slot !== activeSlotRef.current || !playing) return;
        if (activeIdx + 1 < items.length) {
            startItem(activeIdx + 1, true);
        } else {
            stopAll();
        }
    };

    const activeSubtitleText = useMemo(() => {
        if (!currentItem) return "";
        const subs = currentItem.shot.subtitles || [];
        const matched = subs.filter((s) => s.text.trim() && clipRelTime >= s.startSec && clipRelTime <= s.endSec).map((s) => s.text.trim());
        return matched.join("\n");
    }, [clipRelTime, currentItem]);

    const globalCurrentSec = currentItem ? currentItem.globalStart + clipRelTime : 0;

    const handleExportMp4 = async () => {
        if (!items.length) {
            message.warning("本集还没有已拍摄完成的视频分镜");
            return;
        }
        if (!isBrowserMp4ComposeSupported()) {
            message.error("当前浏览器不支持 WebCodecs 本地硬件合成，请升级到最新版 Chrome / Edge / Safari");
            return;
        }
        stopAll();
        const controller = new AbortController();
        abortRef.current = controller;
        setExporting(true);
        setExportPercent(0);
        setExportText("准备本地合成...");

        try {
            const clips: BrowserComposeClip[] = items.map((item) => ({
                id: item.shot.id,
                title: item.shot.title,
                videoUrl: item.videoUrl,
                trimStartSec: item.trimStart,
                trimEndSec: item.trimEnd,
                muteOriginal: item.muteOriginal,
                voiceUrl: item.voiceUrl,
                subtitles: item.shot.subtitles || [],
            }));
            const result = await composeVideosInBrowser({
                clips,
                aspectRatio: project.aspectRatio || "9:16",
                resolution: project.resolution || "720p",
                transition: episode.transition || "cut",
                bgmUrl: bgmUrl || undefined,
                bgmVolume: episode.bgmVolume ?? 0.22,
                signal: controller.signal,
                onProgress: (p) => {
                    setExportPercent(p.percent);
                    setExportText(p.message);
                },
            });
            const fileName = `${project.title || "漫剧"}-${episode.title || "成片"}.mp4`;
            saveAs(result.blob, fileName);
            setLastExportUrl((prev) => {
                if (prev) URL.revokeObjectURL(prev);
                return URL.createObjectURL(result.blob);
            });
            message.success(`本地合成完成（${result.durationSec.toFixed(1)}s），已开始下载 MP4`);
        } catch (error) {
            const msg = error instanceof Error ? error.message : "本地合成失败";
            if (msg.includes("已取消")) message.info(msg);
            else message.error(msg);
        } finally {
            setExporting(false);
            abortRef.current = null;
        }
    };

    const handleCancelExport = () => {
        abortRef.current?.abort();
    };

    const isPortrait = (project.aspectRatio || "9:16") === "9:16" || project.aspectRatio === "3:4";

    return (
        <div className="flex flex-col gap-2.5">
            <div className="flex items-center justify-between gap-2">
                <span className="text-xs font-semibold text-foreground">整集无缝连播预览</span>
                <div className="flex items-center gap-1.5">
                    <Tag color="green" className="!mr-0">
                        本地渲染 · 0 服务器内存
                    </Tag>
                    {totalDuration > 0 ? (
                        <Tag color="blue" className="!mr-0">
                            {items.length} 镜 · {totalDuration.toFixed(1)}s
                        </Tag>
                    ) : null}
                </div>
            </div>

            {items.length > 0 && currentItem ? (
                <>
                    <div className="relative overflow-hidden rounded-xl border border-border bg-black">
                        <div className={cn("relative mx-auto w-full", isPortrait ? "h-[360px]" : "h-[210px]")}>
                            <video
                                ref={videoRefA}
                                playsInline
                                preload="auto"
                                onTimeUpdate={() => handleSlotTimeUpdate(0)}
                                onEnded={() => handleSlotEnded(0)}
                                onClick={handleTogglePlay}
                                className={cn("absolute inset-0 h-full w-full cursor-pointer object-contain", activeSlot === 0 ? "z-10 opacity-100" : "pointer-events-none z-0 opacity-0")}
                            />
                            <video
                                ref={videoRefB}
                                playsInline
                                preload="auto"
                                onTimeUpdate={() => handleSlotTimeUpdate(1)}
                                onEnded={() => handleSlotEnded(1)}
                                onClick={handleTogglePlay}
                                className={cn("absolute inset-0 h-full w-full cursor-pointer object-contain", activeSlot === 1 ? "z-10 opacity-100" : "pointer-events-none z-0 opacity-0")}
                            />
                        </div>
                        <audio ref={voiceRef} preload="auto" />
                        {bgmUrl ? <audio ref={bgmRef} src={bgmUrl} loop preload="auto" /> : null}

                        {/* Live Subtitle Overlay */}
                        {activeSubtitleText ? (
                            <div className="pointer-events-none absolute inset-x-3 bottom-8 flex justify-center">
                                <span
                                    className="whitespace-pre-line text-center text-sm font-bold leading-snug text-white"
                                    style={{
                                        textShadow: "0 0 4px rgba(0,0,0,0.95), 0 2px 6px rgba(0,0,0,0.95), 1px 1px 0 #000, -1px -1px 0 #000, 1px -1px 0 #000, -1px 1px 0 #000",
                                    }}
                                >
                                    {activeSubtitleText}
                                </span>
                            </div>
                        ) : null}

                        {/* Bottom Controls Overlay */}
                        <div className="flex items-center justify-between gap-2 bg-black/75 px-3 py-1.5 text-[11px] text-white">
                            <div className="flex items-center gap-1.5">
                                <button type="button" onClick={handleTogglePlay} className="inline-flex size-6 cursor-pointer items-center justify-center rounded-full bg-white/15 hover:bg-white/25">
                                    {playing ? <Pause className="size-3.5" /> : <Play className="size-3.5" />}
                                </button>
                                <button type="button" onClick={handleRestart} title="从头连播" className="inline-flex size-6 cursor-pointer items-center justify-center rounded-full bg-white/10 hover:bg-white/20">
                                    <RotateCcw className="size-3" />
                                </button>
                                <span>
                                    {formatClock(globalCurrentSec)} / {formatClock(totalDuration)}
                                </span>
                            </div>
                            <span className="truncate opacity-80">
                                #{currentItem.shot.sortOrder} {currentItem.shot.title}
                            </span>
                        </div>
                    </div>

                    {/* Multi-Shot Segmented Scrubber */}
                    <div className="flex items-center gap-1">
                        {items.map((item, idx) => {
                            const active = idx === activeIdx;
                            const flexWeight = Math.max(1, item.duration);
                            return (
                                <button
                                    key={item.shot.id}
                                    type="button"
                                    style={{ flexGrow: flexWeight }}
                                    onClick={() => {
                                        startItem(idx, playing);
                                        onSelectShot?.(item.shot.id);
                                    }}
                                    title={`#${item.shot.sortOrder} ${item.shot.title} (${item.duration.toFixed(1)}s)`}
                                    className={cn("h-2 cursor-pointer rounded-full transition", active ? "bg-primary" : idx < activeIdx ? "bg-primary/45" : "bg-muted-foreground/25 hover:bg-primary/60")}
                                />
                            );
                        })}
                    </div>
                </>
            ) : (
                <div className="flex h-44 flex-col items-center justify-center gap-2 rounded-xl border border-dashed border-border bg-muted/30 text-center text-xs text-muted-foreground">
                    <Film className="size-6 opacity-50" />
                    <span>暂无可连播的分镜视频</span>
                    <span className="px-4 text-[11px]">一键全自动拍完分镜后即可 0 等待连播并在本地导出 MP4</span>
                </div>
            )}

            {/* Local Browser MP4 Export Action */}
            {exporting ? (
                <div className="flex flex-col gap-1.5 rounded-xl border border-primary/30 bg-primary/5 p-3">
                    <div className="flex items-center justify-between gap-2 text-xs">
                        <span className="truncate text-foreground">{exportText}</span>
                        <Button size="small" danger type="text" icon={<Square className="size-3" />} onClick={handleCancelExport}>
                            取消
                        </Button>
                    </div>
                    <Progress percent={exportPercent} size="small" status="active" />
                </div>
            ) : (
                <div className="flex flex-col gap-2">
                    <div className="flex items-center gap-2">
                        <Button type="primary" block icon={<Download className="size-3.5" />} disabled={!items.length} onClick={() => void handleExportMp4()}>
                            浏览器本地合成导出 MP4
                        </Button>
                        {lastExportUrl ? (
                            <a href={lastExportUrl} download={`${project.title}-${episode.title}.mp4`} className="shrink-0">
                                <Button icon={<Download className="size-3.5" />} title="重新下载刚才合成的 MP4" />
                            </a>
                        ) : null}
                    </div>
                    <Button block icon={<Sparkles className="size-3.5" />} disabled={!shots.length} onClick={() => setPublishKitOpen(true)}>
                        高光封面与平台发布文案
                    </Button>
                </div>
            )}

            <DramaPublishKitModal open={publishKitOpen} onClose={() => setPublishKitOpen(false)} project={project} episode={episode} shots={shots} />
        </div>
    );
}
