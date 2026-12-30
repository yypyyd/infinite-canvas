"use client";

import type { ReactNode } from "react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { App, Button, Progress, Tag } from "antd";
import { Download, Film, Pause, Play, RotateCcw, Sparkles, Square } from "lucide-react";
import { saveAs } from "file-saver";

import {
    composeVideosInBrowser,
    computeDramaSubtitleLayout,
    computeSpeechLevel,
    computeVoiceLevelGain,
    isBrowserMp4ComposeSupported,
    planComposeTimeline,
    resolveComposeOutputSize,
    subtitleAtTime,
    type BrowserComposeClip,
} from "@/lib/browser-video-compose";
import { planCanOverlapForTimeline, planDramaVoiceIntervals } from "@/lib/drama-preview-sync";
import { buildDramaBgmDuckIntervals, dramaBgmGainAt } from "@/lib/drama-bgm-ducking";
import { cn } from "@/lib/utils";
import { fetchDramaEpisodeDetail, type DramaEpisode, type DramaProject, type DramaShot } from "@/services/api/drama";
import { workspaceFileUrl } from "@/services/api/workspace";
import { useUserStore } from "@/stores/use-user-store";
import { DramaPublishKitModal } from "./drama-publish-kit-modal";

type DramaEpisodePlayerProps = {
    project: DramaProject;
    episode: DramaEpisode;
    shots: DramaShot[];
    onSelectShot?: (shotId: string) => void;
    middleContent?: ReactNode;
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

function voiceGainKey(item: TimelineItem): string {
    return `${item.voiceUrl || ""}#${item.trimStart.toFixed(3)}#${(item.shot.dialogueStartSec || 0).toFixed(3)}#${item.duration.toFixed(3)}`;
}

export function DramaEpisodePlayer({ project, episode, shots, onSelectShot, middleContent }: DramaEpisodePlayerProps) {
    const { message, modal } = App.useApp();
    const userId = useUserStore((s) => s.user?.id || "");
    const organizationId = useUserStore((s) => s.user?.organizationId || "");

    const videoRefA = useRef<HTMLVideoElement>(null);
    const videoRefB = useRef<HTMLVideoElement>(null);
    const voiceRef = useRef<HTMLAudioElement>(null);
    const bgmRef = useRef<HTMLAudioElement>(null);
    const abortRef = useRef<AbortController | null>(null);
    const frameBoxRef = useRef<HTMLDivElement>(null);
    const dissolveRafRef = useRef<number | null>(null);
    const dissolveBusyRef = useRef(false);
    const dissolveStateRef = useRef<{ nextIdx: number; p: number } | null>(null);

    // TTS 预览响度归一：仅把 TTS 配音 <audio> 接入 Web Audio（<video> 绝不接，否则 muteOriginal 失效），
    // 解码与增益计算全部走纯内存缓存，绝不写入 localStorage / IndexedDB。
    const voiceAudioCtxRef = useRef<AudioContext | null>(null);
    const voiceGainNodeRef = useRef<GainNode | null>(null);
    const voiceSourceConnectedRef = useRef(false);
    const voiceGainCacheRef = useRef<Map<string, Promise<number>>>(new Map());
    const voiceGainValueRef = useRef<Map<string, number>>(new Map());
    const voiceDurCacheRef = useRef<Map<string, number>>(new Map());
    const voiceKeyRef = useRef("");

    const voiceTargetRef = useRef<{ item: TimelineItem; posSec: number } | null>(null);
    const voiceShouldPlayRef = useRef(false);
    const syncVoiceNowRef = useRef<() => void>(() => undefined);

    const [activeSlot, setActiveSlot] = useState<0 | 1>(0);
    const activeSlotRef = useRef<0 | 1>(0);
    const [activeIdx, setActiveIdx] = useState(0);
    const [playing, setPlaying] = useState(false);
    const playingRef = useRef(false);
    const activeIdxRef = useRef(0);
    const clipRelTimeRef = useRef(0);
    const pausedPosRef = useRef<{ idx: number; mediaTime: number } | null>(null);
    const voiceRetryRef = useRef<{ key: string; at: number }>({ key: "", at: 0 });
    const [clipRelTime, setClipRelTime] = useState(0);
    const setPlayingBoth = useCallback((next: boolean) => {
        playingRef.current = next;
        setPlaying(next);
    }, []);
    const [subtitleOverride, setSubtitleOverride] = useState<{ idx: number; sourceSec: number } | null>(null);
    const [exporting, setExporting] = useState(false);
    const [exportPercent, setExportPercent] = useState(0);
    const [exportText, setExportText] = useState("");
    const [lastExport, setLastExport] = useState<{ url: string; name: string } | null>(null);
    const [publishKitOpen, setPublishKitOpen] = useState(false);
    const [frameBoxSize, setFrameBoxSize] = useState<{ w: number; h: number }>({ w: 0, h: 0 });

    useEffect(() => {
        return () => {
            if (lastExport) URL.revokeObjectURL(lastExport.url);
        };
    }, [lastExport]);

    useEffect(() => {
        const vo = voiceRef.current;
        const onMeta = () => syncVoiceNowRef.current();
        vo?.addEventListener("loadedmetadata", onMeta);
        return () => {
            vo?.removeEventListener("loadedmetadata", onMeta);
            if (dissolveRafRef.current !== null) cancelAnimationFrame(dissolveRafRef.current);
            voiceGainCacheRef.current.clear();
            voiceGainValueRef.current.clear();
            voiceDurCacheRef.current.clear();
            voiceGainNodeRef.current?.disconnect();
            voiceGainNodeRef.current = null;
            const ctx = voiceAudioCtxRef.current;
            voiceAudioCtxRef.current = null;
            if (ctx) void ctx.close().catch(() => undefined);
        };
    }, []);

    const sortedShots = useMemo(() => [...shots].sort((a, b) => a.sortOrder - b.sortOrder), [shots]);

    const timeline = useMemo(() => {
        const base: TimelineItem[] = [];
        for (const shot of sortedShots) {
            if (!shot.videoStorageKey) continue;
            const rawDur = Math.max(0.5, (shot.videoDurationMs || shot.durationSec * 1000 || 5000) / 1000);
            const trimStart = shot.trimStartSec && shot.trimStartSec > 0 ? Math.min(shot.trimStartSec, Math.max(0, rawDur - 0.3)) : 0;
            const trimEnd = shot.trimEndSec && shot.trimEndSec > trimStart + 0.25 ? Math.min(shot.trimEndSec, rawDur) : rawDur;
            const duration = Math.max(0.25, trimEnd - trimStart);
            const audioMode = shot.audioMode || project.voiceMode || "native";
            const useTTS = audioMode === "tts" && Boolean(shot.audioStorageKey);
            base.push({
                shot,
                videoUrl: workspaceFileUrl(shot.videoStorageKey, userId, organizationId),
                voiceUrl: useTTS ? workspaceFileUrl(shot.audioStorageKey, userId, organizationId) : undefined,
                muteOriginal: useTTS && shot.dialogueMode !== "voiceover",
                trimStart,
                trimEnd,
                duration,
                globalStart: 0,
            });
        }
        // 与导出共用同一 planComposeTimeline：尾帧接力同场边界退回硬切避免重影，starts 扣掉叠化重叠时长。
        const canOverlap = planCanOverlapForTimeline(base.map((b) => b.shot));
        const plan = planComposeTimeline(
            base.map((b) => b.duration),
            episode.transition || "cut",
            30,
            canOverlap,
        );
        const items: TimelineItem[] = base.map((b, i) => ({ ...b, globalStart: plan.starts[i], duration: plan.durations[i] }));
        return { items, overlaps: plan.overlaps, totalDuration: plan.durationSec, canOverlap };
    }, [episode.transition, organizationId, project.voiceMode, sortedShots, userId]);

    const { items, overlaps, totalDuration, canOverlap } = timeline;
    const hasContinuationHardCut = (episode.transition || "cut") === "fade" && overlaps.some((o, i) => i > 0 && o === 0 && !canOverlap[i]);

    const passed = shots.filter((s) => s.videoStorageKey && s.status === "ready" && s.inspectStatus === "passed").length;
    const incompleteShots = episode.status === "running" || shots.length === 0 || items.length < shots.length;
    const inspectIncomplete = !incompleteShots && passed < shots.length;
    const bgmUrl = episode.bgmStorageKey ? workspaceFileUrl(episode.bgmStorageKey, userId, organizationId) : "";
    const baseBgmVolume = Math.min(1, Math.max(0, episode.bgmVolume ?? 0.22));
    const duckIntervals = useMemo(
        () =>
            buildDramaBgmDuckIntervals(
                items.map((item) => ({
                    startSec: item.globalStart,
                    endSec: item.globalStart + item.duration,
                    trimStartSec: item.trimStart,
                    dialogueStartSec: item.shot.dialogueStartSec || 0,
                    dialogue: item.shot.dialogue,
                    subtitles: item.shot.subtitles,
                    voiceDurationSec: item.shot.audioDurationMs ? item.shot.audioDurationMs / 1000 : undefined,
                })),
            ),
        [items],
    );
    const clampedActiveIdx = items.length > 0 ? Math.min(activeIdx, items.length - 1) : 0;
    const currentItem = items[clampedActiveIdx] || null;

    useEffect(() => {
        const el = frameBoxRef.current;
        if (!el) return;
        const update = () => setFrameBoxSize({ w: el.clientWidth, h: el.clientHeight });
        update();
        const ro = new ResizeObserver(update);
        ro.observe(el);
        return () => ro.disconnect();
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [items.length > 0]);

    const getVideoEl = useCallback((slot: 0 | 1) => (slot === 0 ? videoRefA.current : videoRefB.current), []);

    const ensureVoiceAudioGraph = useCallback(() => {
        const vo = voiceRef.current;
        if (!vo || typeof window === "undefined") return;
        try {
            if (!voiceAudioCtxRef.current) {
                const ctx = new AudioContext();
                const gain = ctx.createGain();
                gain.gain.value = 1;
                gain.connect(ctx.destination);
                voiceAudioCtxRef.current = ctx;
                voiceGainNodeRef.current = gain;
            }
            const ctx = voiceAudioCtxRef.current;
            if (!voiceSourceConnectedRef.current && ctx && voiceGainNodeRef.current) {
                const src = ctx.createMediaElementSource(vo);
                src.connect(voiceGainNodeRef.current);
                voiceSourceConnectedRef.current = true;
            }
            if (ctx && ctx.state === "suspended") void ctx.resume().catch(() => undefined);
            if (voiceSourceConnectedRef.current) vo.volume = 1;
        } catch {
            // Web Audio 不可用时保持原生 <audio> 播放
        }
    }, []);

    const lookupVoiceGain = useCallback((item: TimelineItem, gKey: string): Promise<number> => {
        const existing = voiceGainCacheRef.current.get(gKey);
        if (existing) return existing;
        const promise = (async () => {
            try {
                if (!item.voiceUrl || typeof OfflineAudioContext === "undefined") return 1;
                const res = await fetch(item.voiceUrl);
                if (!res.ok) return 1;
                const arr = await res.arrayBuffer();
                const off = new OfflineAudioContext(1, 1, 44100);
                const voiceBuf = await off.decodeAudioData(arr);
                if (!voiceBuf || voiceBuf.duration <= 0.05) return 1;
                voiceDurCacheRef.current.set(gKey, voiceBuf.duration);
                const relative = (item.shot.dialogueStartSec || 0) - item.trimStart;
                const delay = Math.max(0, relative);
                const offset = Math.max(0, -relative);
                const duration = Math.min(voiceBuf.duration - offset, item.duration - delay);
                if (duration <= 0.05) return 1;
                const level = computeSpeechLevel(voiceBuf, offset, duration);
                const gain = computeVoiceLevelGain(level);
                return Number.isFinite(gain) && gain > 0 ? Math.min(2, Math.max(0.4, gain)) : 1;
            } catch {
                return 1;
            }
        })();
        voiceGainCacheRef.current.set(gKey, promise);
        void promise.then((g) => {
            voiceGainValueRef.current.set(gKey, g);
            if (voiceKeyRef.current === gKey && voiceGainNodeRef.current && voiceAudioCtxRef.current) {
                voiceGainNodeRef.current.gain.setTargetAtTime(g, voiceAudioCtxRef.current.currentTime, 0.025);
            }
        });
        return promise;
    }, []);

    const voiceDurationFor = useCallback((item: TimelineItem) => {
        const cached = voiceDurCacheRef.current.get(voiceGainKey(item));
        if (cached && cached > 0) return cached;
        return item.shot.audioDurationMs > 0 ? item.shot.audioDurationMs / 1000 : 0;
    }, []);

    const updateVoiceTargetAtGlobal = useCallback(
        (globalSec: number) => {
            voiceTargetRef.current = planDramaVoiceIntervals(items, voiceDurationFor, globalSec);
        },
        [items, voiceDurationFor],
    );

    // 唯一配音驱动器：只根据全局时间轴求得的 { item, posSec } 同步，开口前不开播、句间静默即暂停、叠化不提前切走尾字。
    const syncVoiceNow = useCallback(() => {
        const vo = voiceRef.current;
        if (!vo) return;
        const target = voiceTargetRef.current;
        const shouldPlay = voiceShouldPlayRef.current;
        const voiceUrl = target?.item.voiceUrl;
        if (!target || !voiceUrl || !shouldPlay) {
            if (!vo.paused) vo.pause();
            return;
        }
        const voiceItem = target.item;
        if (vo.getAttribute("src") !== voiceUrl) {
            vo.pause();
            vo.src = voiceUrl;
            vo.setAttribute("src", voiceUrl);
            vo.volume = 1;
            vo.load();
        }
        const gKey = voiceGainKey(voiceItem);
        voiceKeyRef.current = gKey;
        if (voiceGainNodeRef.current && voiceAudioCtxRef.current) {
            const known = voiceGainValueRef.current.get(gKey) ?? 1;
            voiceGainNodeRef.current.gain.setTargetAtTime(known, voiceAudioCtxRef.current.currentTime, 0.02);
        }
        void lookupVoiceGain(voiceItem, gKey);

        const fallbackDur = voiceDurationFor(voiceItem) || NaN;
        const voiceDur = Number.isFinite(vo.duration) && vo.duration > 0 ? vo.duration : fallbackDur;
        const pos = target.posSec;
        if (!Number.isFinite(voiceDur) || voiceDur <= 0 || pos < -0.005 || pos >= voiceDur - 0.005) {
            if (!vo.paused) vo.pause();
            return;
        }
        if (vo.readyState < 1 || vo.error) {
            if (!vo.paused) vo.pause();
            return;
        }
        const targetPos = Math.min(Math.max(0, pos), Math.max(0, voiceDur - 0.01));
        if (vo.paused) {
            const nowMs = typeof performance !== "undefined" ? performance.now() : Date.now();
            // 同一个配音地址 play 被拒绝时最多每 350ms 重试一次，绝不每帧重设 currentTime 再 play 刷屏
            if (voiceRetryRef.current.key === voiceUrl && nowMs - voiceRetryRef.current.at < 350) return;
            voiceRetryRef.current = { key: voiceUrl, at: nowMs };
            try {
                if (Math.abs(vo.currentTime - targetPos) > 0.015) vo.currentTime = targetPos;
            } catch {
                return;
            }
            const playPromise = vo.play();
            if (playPromise && typeof playPromise.catch === "function") {
                playPromise.catch(() => {
                    voiceRetryRef.current = { key: voiceUrl, at: typeof performance !== "undefined" ? performance.now() : Date.now() };
                });
            }
        } else if (Math.abs(vo.currentTime - targetPos) > 0.08) {
            try {
                vo.currentTime = targetPos;
            } catch {
                // Ignore seek races
            }
        }
    }, [lookupVoiceGain, voiceDurationFor]);

    useEffect(() => {
        syncVoiceNowRef.current = syncVoiceNow;
    }, [syncVoiceNow]);

    const preloadSlot = useCallback(
        (slot: 0 | 1, item: TimelineItem | undefined) => {
            const el = getVideoEl(slot);
            if (!el || !item) return;
            const srcChanged = el.getAttribute("data-src") !== item.videoUrl;
            if (srcChanged) {
                el.src = item.videoUrl;
                el.setAttribute("data-src", item.videoUrl);
                el.load();
                // 仅在真正换源时把预载槽位归零；同槽位同素材绝不重置 currentTime，防止暂停/自然停尾时画面跳回第 0 秒
                try {
                    if (Math.abs(el.currentTime - item.trimStart) > 0.01) el.currentTime = item.trimStart;
                } catch {
                    // Will seek once metadata loads
                }
            }
            el.muted = item.muteOriginal;
            el.volume = item.voiceUrl && !item.muteOriginal ? 0.28 : 1;
        },
        [getVideoEl],
    );

    const resetVideoInlineStyles = useCallback(() => {
        for (const el of [videoRefA.current, videoRefB.current]) {
            if (el) {
                el.style.opacity = "";
                el.style.zIndex = "";
            }
        }
    }, []);

    const cancelDissolve = useCallback(() => {
        if (dissolveRafRef.current !== null) {
            cancelAnimationFrame(dissolveRafRef.current);
            dissolveRafRef.current = null;
        }
        dissolveBusyRef.current = false;
        dissolveStateRef.current = null;
        setSubtitleOverride(null);
        resetVideoInlineStyles();
    }, [resetVideoInlineStyles]);

    const stopAll = useCallback(() => {
        cancelDissolve();
        videoRefA.current?.pause();
        videoRefB.current?.pause();
        voiceRef.current?.pause();
        voiceShouldPlayRef.current = false;
        voiceTargetRef.current = null;
        if (bgmRef.current) {
            bgmRef.current.pause();
            bgmRef.current.volume = baseBgmVolume;
        }
        setPlayingBoth(false);
    }, [baseBgmVolume, cancelDissolve, setPlayingBoth]);

    // Keep first clip & next standby clip preloaded so shot transitions never flash black
    useEffect(() => {
        const cur = items[clampedActiveIdx];
        const next = items[clampedActiveIdx + 1];
        const curSlot = activeSlotRef.current;
        const standbySlot: 0 | 1 = curSlot === 0 ? 1 : 0;
        // 仅当当前槽位还没有这一镜素材时才补预载；暂停中绝不动当前正在显示的 <video> 播放头
        if (cur && !playing) {
            const curEl = getVideoEl(curSlot);
            if (curEl && curEl.getAttribute("data-src") !== cur.videoUrl) preloadSlot(curSlot, cur);
        }
        if (next) preloadSlot(standbySlot, next);
    }, [clampedActiveIdx, items, playing, preloadSlot, getVideoEl]);

    const startItem = useCallback(
        (idx: number, autoPlay: boolean, resumeMediaTime?: number) => {
            cancelDissolve();
            if (autoPlay) ensureVoiceAudioGraph();
            const target = items[idx];
            if (!target) {
                stopAll();
                return;
            }
            activeIdxRef.current = idx;
            const startAt = typeof resumeMediaTime === "number" && Number.isFinite(resumeMediaTime) ? Math.max(target.trimStart, Math.min(target.trimEnd - 0.04, resumeMediaTime)) : target.trimStart;
            const relAt = Math.max(0, startAt - target.trimStart);
            clipRelTimeRef.current = relAt;
            pausedPosRef.current = { idx, mediaTime: startAt };
            if (autoPlay) setPlayingBoth(true);

            const curSlot = activeSlotRef.current;
            const standbySlot: 0 | 1 = curSlot === 0 ? 1 : 0;
            const curEl = getVideoEl(curSlot);
            const standbyEl = getVideoEl(standbySlot);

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
            setClipRelTime(relAt);
            const vid = getVideoEl(nextSlot);
            if (vid) {
                if (vid.getAttribute("data-src") !== target.videoUrl) {
                    vid.src = target.videoUrl;
                    vid.setAttribute("data-src", target.videoUrl);
                }
                vid.muted = target.muteOriginal;
                vid.volume = target.voiceUrl && !target.muteOriginal ? 0.28 : 1;
                const applySeek = () => {
                    try {
                        vid.currentTime = startAt;
                    } catch {
                        // Seek after metadata ready
                    }
                };
                if (Math.abs(vid.currentTime - startAt) > 0.01) {
                    applySeek();
                    if (vid.readyState < 1) vid.addEventListener("loadedmetadata", applySeek, { once: true });
                }
                if (autoPlay) {
                    const playPromise = vid.play();
                    if (playPromise && typeof playPromise.catch === "function") {
                        playPromise.catch(() => {
                            if (playingRef.current && activeSlotRef.current === nextSlot) {
                                pausedPosRef.current = { idx, mediaTime: startAt };
                                stopAll();
                                message.error("视频加载或自动播放受阻，请点播放按钮重试");
                            }
                        });
                    }
                }
            }
            const upcomingSlot: 0 | 1 = nextSlot === 0 ? 1 : 0;
            preloadSlot(upcomingSlot, items[idx + 1]);

            resetVideoInlineStyles();
            // 配音初始位置按当前真实源时间对应的全局时间轴求交集：恢复播放时直接从原位置续播配音，绝不从头重念
            const globalAt = target.globalStart + (startAt - target.trimStart);
            updateVoiceTargetAtGlobal(globalAt);
            voiceShouldPlayRef.current = autoPlay;
            syncVoiceNow();

            const bgm = bgmRef.current;
            if (bgm && bgmUrl) {
                bgm.volume = dramaBgmGainAt(globalAt, duckIntervals, baseBgmVolume);
                if (autoPlay) {
                    if (bgm.paused) {
                        bgm.currentTime = globalAt % Math.max(1, bgm.duration || 999);
                        void bgm.play().catch(() => undefined);
                    }
                } else {
                    bgm.pause();
                }
            }
        },
        [baseBgmVolume, bgmUrl, cancelDissolve, duckIntervals, ensureVoiceAudioGraph, getVideoEl, items, message, preloadSlot, resetVideoInlineStyles, setPlayingBoth, stopAll, syncVoiceNow, updateVoiceTargetAtGlobal],
    );

    const handleTogglePlay = () => {
        if (!items.length) return;
        ensureVoiceAudioGraph();
        if (playingRef.current) {
            const vid = getVideoEl(activeSlotRef.current);
            const idx = Math.min(activeIdxRef.current, items.length - 1);
            const mediaTime = vid && Number.isFinite(vid.currentTime) && vid.currentTime > 0 ? vid.currentTime : items[idx]?.trimStart || 0;
            // 暂停（含叠化中点暂停）记录当前镜精确播放头，恢复时从该帧续播而不倒带前镜 0 秒
            pausedPosRef.current = { idx, mediaTime };
            stopAll();
            return;
        }
        const p = pausedPosRef.current;
        if (p && items[p.idx]) startItem(p.idx, true, p.mediaTime);
        else startItem(0, true);
    };

    const handleRestart = () => {
        if (!items.length) return;
        ensureVoiceAudioGraph();
        pausedPosRef.current = null;
        startItem(0, true);
    };

    // 与导出 (1-p)*A + p*B 完全一致的叠化：B 放在上层 zIndex=20、opacity 从 0→1 叠在 A 上；
    // 收尾只做状态交接，绝不把 nextEl.currentTime 倒回 trimStart 重播前 0.35s。
    const beginCrossDissolve = useCallback(
        (nextIdx: number, curSlot: 0 | 1, curEl: HTMLVideoElement, curItem: TimelineItem, fadeSec: number) => {
            const next = items[nextIdx];
            const standbySlot: 0 | 1 = curSlot === 0 ? 1 : 0;
            const nextEl = getVideoEl(standbySlot);
            if (!next || !nextEl || fadeSec <= 0) return;
            ensureVoiceAudioGraph();
            dissolveBusyRef.current = true;
            dissolveStateRef.current = { nextIdx, p: 0 };
            setSubtitleOverride(null);

            nextEl.pause();
            if (nextEl.getAttribute("data-src") !== next.videoUrl) {
                nextEl.src = next.videoUrl;
                nextEl.setAttribute("data-src", next.videoUrl);
            }
            nextEl.muted = next.muteOriginal;
            nextEl.volume = next.voiceUrl && !next.muteOriginal ? 0.28 : 1;
            try {
                nextEl.currentTime = next.trimStart;
            } catch {
                // seek on metadata
            }
            nextEl.style.zIndex = "20";
            curEl.style.zIndex = "10";
            nextEl.style.opacity = "0";
            curEl.style.opacity = "1";
            const dissolvePlayPromise = nextEl.play();
            if (dissolvePlayPromise && typeof dissolvePlayPromise.catch === "function") {
                dissolvePlayPromise.catch(() => {
                    if (dissolveBusyRef.current && playingRef.current) {
                        pausedPosRef.current = { idx: nextIdx, mediaTime: next.trimStart };
                        stopAll();
                        message.warning("叠化切入镜头播放受阻，已暂停连播，点播放可从当前位置继续");
                    }
                });
            }

            const t0 = performance.now();
            const step = (now: number) => {
                if (!dissolveBusyRef.current || !playingRef.current) return;
                const p = Math.min(1, Math.max(0, (now - t0) / (fadeSec * 1000)));
                dissolveStateRef.current = { nextIdx, p };
                nextEl.style.opacity = String(p);
                curEl.style.opacity = "1";
                if (p >= 0.5) {
                    setSubtitleOverride((prev) => (prev && prev.idx === nextIdx ? prev : { idx: nextIdx, sourceSec: nextEl.currentTime }));
                }
                const curT = curEl.currentTime;
                setClipRelTime(Math.max(0, Math.min(curItem.duration, curT - curItem.trimStart)));
                if (p < 1) {
                    dissolveRafRef.current = requestAnimationFrame(step);
                    return;
                }
                dissolveRafRef.current = null;
                dissolveBusyRef.current = false;
                dissolveStateRef.current = null;
                curEl.pause();
                curEl.style.opacity = "0";
                curEl.style.zIndex = "0";
                curEl.volume = curItem.voiceUrl && !curItem.muteOriginal ? 0.28 : 1;
                nextEl.style.opacity = "1";
                nextEl.volume = next.voiceUrl && !next.muteOriginal ? 0.28 : 1;
                nextEl.style.zIndex = "10";
                setSubtitleOverride(null);
                activeSlotRef.current = standbySlot;
                setActiveSlot(standbySlot);
                activeIdxRef.current = nextIdx;
                setActiveIdx(nextIdx);
                const nextRel = Math.max(0, nextEl.currentTime - next.trimStart);
                clipRelTimeRef.current = nextRel;
                pausedPosRef.current = { idx: nextIdx, mediaTime: nextEl.currentTime };
                setClipRelTime(nextRel);
                preloadSlot(standbySlot === 0 ? 1 : 0, items[nextIdx + 1]);
            };
            dissolveRafRef.current = requestAnimationFrame(step);
        },
        [ensureVoiceAudioGraph, getVideoEl, items, message, preloadSlot, stopAll],
    );

    useEffect(() => {
        if (!playing || !currentItem) return;
        let frame = 0;
        let lastTick = -1;
        const tick = () => {
            // 先把下一帧排上再执行逻辑：任何 data-src 切换、切槽过渡或素材刷新都不能让 RAF 链永久断掉
            if (!playingRef.current) return;
            frame = requestAnimationFrame(tick);
            const vid = getVideoEl(activeSlotRef.current);
            if (!vid) return;
            const nextItem = items[clampedActiveIdx + 1];
            if (vid.getAttribute("data-src") !== currentItem.videoUrl) {
                // 播放中用户换 Take（组件 JSX 的 <video> 由命令式设置 src）：这里真正换上新 src、保持相对进度续播，并让下一帧继续跑
                const seekTo = Math.max(currentItem.trimStart, Math.min(currentItem.trimEnd - 0.05, currentItem.trimStart + clipRelTimeRef.current));
                vid.src = currentItem.videoUrl;
                vid.setAttribute("data-src", currentItem.videoUrl);
                vid.muted = currentItem.muteOriginal;
                vid.volume = currentItem.voiceUrl && !currentItem.muteOriginal ? 0.28 : 1;
                vid.load();
                const applySeek = () => {
                    try {
                        vid.currentTime = seekTo;
                    } catch {
                        // ignore seek race
                    }
                };
                if (vid.readyState >= 1) applySeek();
                else vid.addEventListener("loadedmetadata", applySeek, { once: true });
                if (playingRef.current) {
                    const p = vid.play();
                    if (p && typeof p.catch === "function") {
                        p.catch(() => {
                            if (playingRef.current) {
                                pausedPosRef.current = { idx: clampedActiveIdx, mediaTime: currentItem.trimStart };
                                stopAll();
                            }
                        });
                    }
                }
                return;
            }
            if (dissolveBusyRef.current) {
                const st = dissolveStateRef.current;
                if (st) {
                    const nextEl = getVideoEl(activeSlotRef.current === 0 ? 1 : 0);
                    const nextIt = items[st.nextIdx];
                    if (nextEl && nextIt) {
                        nextEl.volume = Math.min(1, (nextIt.voiceUrl ? 0.28 : 1) * Math.sin(st.p * Math.PI * 0.5));
                        vid.volume = Math.min(1, (currentItem.voiceUrl ? 0.28 : 1) * Math.cos(st.p * Math.PI * 0.5));
                    }
                }
                const gNow = currentItem.globalStart + (vid.currentTime - currentItem.trimStart);
                voiceShouldPlayRef.current = !vid.paused || dissolveBusyRef.current;
                updateVoiceTargetAtGlobal(gNow);
                syncVoiceNow();
                if (bgmRef.current && bgmUrl) {
                    bgmRef.current.volume = dramaBgmGainAt(gNow, duckIntervals, baseBgmVolume);
                }
                return;
            }
            const t = vid.currentTime;
            const fadeOv = nextItem ? overlaps[clampedActiveIdx + 1] || 0 : 0;
            if (nextItem && fadeOv > 0 && t >= currentItem.trimEnd - fadeOv) {
                beginCrossDissolve(clampedActiveIdx + 1, activeSlotRef.current, vid, currentItem, fadeOv);
                return;
            }
            if (t >= currentItem.trimEnd - 0.015 || (t >= currentItem.trimEnd - 0.08 && vid.paused && vid.ended)) {
                if (clampedActiveIdx + 1 < items.length) startItem(clampedActiveIdx + 1, true);
                else {
                    pausedPosRef.current = null;
                    stopAll();
                }
                return;
            }
            voiceShouldPlayRef.current = !vid.paused && vid.readyState >= 2;
            const globalNow = currentItem.globalStart + (t - currentItem.trimStart);
            updateVoiceTargetAtGlobal(globalNow);
            syncVoiceNow();
            if (bgmRef.current && bgmUrl) {
                bgmRef.current.volume = dramaBgmGainAt(globalNow, duckIntervals, baseBgmVolume);
            }
            if (t - lastTick >= 1 / 30 || t < lastTick) {
                lastTick = t;
                const rel = Math.max(0, t - currentItem.trimStart);
                clipRelTimeRef.current = rel;
                setClipRelTime(rel);
            }
        };
        frame = requestAnimationFrame(tick);
        return () => {
            cancelAnimationFrame(frame);
            if (bgmRef.current) bgmRef.current.volume = baseBgmVolume;
        };
    }, [playing, currentItem, activeSlot, getVideoEl, clampedActiveIdx, items, overlaps, startItem, stopAll, bgmUrl, baseBgmVolume, duckIntervals, beginCrossDissolve, syncVoiceNow, updateVoiceTargetAtGlobal]);

    const handleSlotEnded = (slot: 0 | 1) => {
        if (slot !== activeSlotRef.current || !playingRef.current || dissolveBusyRef.current) return;
        if (clampedActiveIdx + 1 < items.length) {
            startItem(clampedActiveIdx + 1, true);
        } else {
            pausedPosRef.current = null;
            stopAll();
        }
    };

    const subtitleItem = subtitleOverride && items[subtitleOverride.idx] ? items[subtitleOverride.idx] : currentItem;
    const subtitleSourceSec = subtitleOverride ? subtitleOverride.sourceSec : currentItem ? currentItem.trimStart + clipRelTime : 0;
    const activeSubtitleText = subtitleItem ? subtitleAtTime(subtitleItem.shot.subtitles, subtitleSourceSec) : "";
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
        for (const item of items) {
            const mode = item.shot.audioMode || project.voiceMode || "native";
            if (item.shot.dialogue.trim() && mode === "tts" && !item.voiceUrl) {
                message.error(`第 ${item.shot.sortOrder} 镜「${item.shot.title}」有台词但缺少配音音频，请先生成配音（或切换为原声）后再导出，避免导出无声对白片`);
                return;
            }
        }
        const playedIds = new Set(items.map((i) => i.shot.id));
        const skippedOrders = sortedShots.filter((s) => !playedIds.has(s.id)).map((s) => s.sortOrder);
        if (skippedOrders.length > 0) {
            const confirmed = await new Promise<boolean>((resolve) => {
                modal.confirm({
                    title: "部分分镜尚未拍出，导出会跳接跳过",
                    content: `第 ${skippedOrders.join("、")} 镜尚未生成视频，导出将在已拍镜头之间直接衔接跳过这些镜头（不会用黑底字幕补齐）。确定只导出已拍的 ${items.length} 镜吗？`,
                    okText: "只导出已拍镜头",
                    cancelText: "取消",
                    onOk: () => resolve(true),
                    onCancel: () => resolve(false),
                });
            });
            if (!confirmed) return;
        }
        stopAll();
        const controller = new AbortController();
        abortRef.current = controller;
        setExporting(true);
        setExportPercent(0);
        setExportText("正在核对最新分镜状态...");

        try {
            const latest = await fetchDramaEpisodeDetail(episode.id);
            if (latest.episode.status === "running") {
                throw new Error("剧集仍在拍摄中，请等待当前批次完成后再导出");
            }
            if (latest.shots.length !== shots.length) {
                throw new Error("分镜镜头数已变化，请刷新页面后再导出");
            }
            const latestById = new Map(latest.shots.map((s) => [s.id, s]));
            for (const item of items) {
                const ls = latestById.get(item.shot.id);
                if (!ls || !ls.videoStorageKey || ls.videoStorageKey !== item.shot.videoStorageKey || ls.updatedAt !== item.shot.updatedAt) {
                    throw new Error(`第 ${item.shot.sortOrder} 镜的素材、裁切或字幕刚刚更新，请等待页面刷新后重试导出`);
                }
            }
            const clips: BrowserComposeClip[] = items.map((item) => ({
                id: item.shot.id,
                title: item.shot.title,
                videoUrl: item.videoUrl,
                trimStartSec: item.trimStart,
                trimEndSec: item.trimEnd,
                muteOriginal: item.muteOriginal,
                voiceUrl: item.voiceUrl,
                voiceStartSec: item.shot.dialogueStartSec,
                voiceDurationSec: item.shot.audioDurationMs ? item.shot.audioDurationMs / 1000 : undefined,
                requireDialogue: Boolean(item.shot.dialogue.trim()),
                dialogue: item.shot.dialogue,
                subtitles: item.shot.subtitles || [],
            }));
            const result = await composeVideosInBrowser({
                clips,
                aspectRatio: project.aspectRatio || "9:16",
                resolution: project.resolution || "720p",
                transition: episode.transition || "cut",
                canOverlap,
                bgmUrl: bgmUrl || undefined,
                bgmVolume: episode.bgmVolume ?? 0.22,
                bgmDuckIntervals: duckIntervals,
                signal: controller.signal,
                onProgress: (p) => {
                    setExportPercent(p.percent);
                    setExportText(p.message);
                },
            });
            const fileName = `${project.title || "漫剧"}-${episode.title || "成片"}${incompleteShots ? "-已拍部分" : ""}.mp4`;
            saveAs(result.blob, fileName);
            setLastExport({ url: URL.createObjectURL(result.blob), name: fileName });
            const skippedTip = skippedOrders.length > 0 ? `（已跳过第 ${skippedOrders.join("、")} 镜）` : "";
            message.success(`${incompleteShots ? "已拍部分" : "成片"}合成完成（${result.durationSec.toFixed(1)}s）${skippedTip}，已开始下载 MP4`, 5);
            if (result.warnings?.length) message.warning(result.warnings.join("；"), 6);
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
    const ratioParts = (project.aspectRatio || "9:16").split(":").map(Number);
    const aspectVal = ratioParts.length === 2 && ratioParts[0] > 0 && ratioParts[1] > 0 ? ratioParts[0] / ratioParts[1] : 9 / 16;
    const renderedVideoW = frameBoxSize.w > 0 && frameBoxSize.h > 0 ? Math.min(frameBoxSize.w, frameBoxSize.h * aspectVal) : frameBoxSize.w || 180;
    const renderedVideoH = frameBoxSize.w > 0 && frameBoxSize.h > 0 ? Math.min(frameBoxSize.h, frameBoxSize.w / aspectVal) : renderedVideoW / aspectVal;
    const composeSize = useMemo(() => resolveComposeOutputSize(project.aspectRatio || "9:16", project.resolution || "720p"), [project.aspectRatio, project.resolution]);
    const subtitleDisplay = useMemo(() => computeDramaSubtitleLayout(activeSubtitleText, composeSize.width, composeSize.height), [activeSubtitleText, composeSize.width, composeSize.height]);
    // 预览与导出共用同一套画布布局，按渲染视频尺寸与导出画布尺寸的比例等比缩放（竖屏横屏字号比例恒为 1）
    const previewScale = renderedVideoW / composeSize.width;
    const previewFontPx = Math.max(4, subtitleDisplay.fontSizePx * previewScale);
    const lineHeightPx = subtitleDisplay.stepPx * previewScale;
    const letterboxBottom = Math.max(0, ((frameBoxSize.h || 0) - renderedVideoH) / 2);
    const baselineBottomGap = (composeSize.height - subtitleDisplay.bottomY) * previewScale + letterboxBottom;
    // CSS 行盒底部到字形基线的距离约为 lineHeight/2 - 0.38*fontSize，换算后让预览基线精确落在导出的 bottomY 对应位置
    const previewBottomPx = Math.max(2, baselineBottomGap - lineHeightPx / 2 + 0.38 * previewFontPx);
    const strokePx = Math.max(1.2, subtitleDisplay.borderW * previewScale).toFixed(2);
    const previewTextStroke = [
        `${strokePx}px 0 0 rgba(0,0,0,0.92)`,
        `-${strokePx}px 0 0 rgba(0,0,0,0.92)`,
        `0 ${strokePx}px 0 rgba(0,0,0,0.92)`,
        `0 -${strokePx}px 0 rgba(0,0,0,0.92)`,
        `${strokePx}px ${strokePx}px 0 rgba(0,0,0,0.92)`,
        `-${strokePx}px ${strokePx}px 0 rgba(0,0,0,0.92)`,
        `${strokePx}px -${strokePx}px 0 rgba(0,0,0,0.92)`,
        `-${strokePx}px -${strokePx}px 0 rgba(0,0,0,0.92)`,
        "0 2px 5px rgba(0,0,0,0.5)",
    ].join(", ");

    return (
        <div className="flex min-h-0 flex-1 flex-col overflow-hidden">
            {/* Sticky Top: Player + Segmented Scrubber */}
            <div className="flex shrink-0 flex-col gap-2 border-b border-border/60 p-3">
                <div className="flex items-center justify-between gap-2">
                    <span className="text-xs font-semibold text-foreground">整集无缝连播</span>
                    <div className="flex items-center gap-1.5">
                        <Tag color={incompleteShots ? "default" : passed === shots.length ? "success" : "processing"} className="!mr-0">
                            通过 {passed}/{shots.length}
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
                            <div ref={frameBoxRef} className={cn("relative mx-auto w-full overflow-hidden", isPortrait ? "h-[min(460px,52vh)]" : "aspect-video max-h-[52vh]")}>
                                <video
                                    ref={videoRefA}
                                    playsInline
                                    preload="auto"
                                    onEnded={() => handleSlotEnded(0)}
                                    onClick={handleTogglePlay}
                                    className={cn("absolute inset-0 h-full w-full cursor-pointer object-contain", activeSlot === 0 ? "z-10 opacity-100" : "pointer-events-none z-0 opacity-0")}
                                />
                                <video
                                    ref={videoRefB}
                                    playsInline
                                    preload="auto"
                                    onEnded={() => handleSlotEnded(1)}
                                    onClick={handleTogglePlay}
                                    className={cn("absolute inset-0 h-full w-full cursor-pointer object-contain", activeSlot === 1 ? "z-10 opacity-100" : "pointer-events-none z-0 opacity-0")}
                                />
                                {activeSubtitleText ? (
                                    <div className="pointer-events-none absolute inset-x-0 flex justify-center px-2" style={{ bottom: `${previewBottomPx.toFixed(2)}px`, zIndex: 30 }}>
                                        <span
                                            className="whitespace-pre-line text-center font-bold text-white"
                                            style={{
                                                fontSize: `${previewFontPx.toFixed(2)}px`,
                                                lineHeight: `${lineHeightPx.toFixed(2)}px`,
                                                textShadow: previewTextStroke,
                                            }}
                                        >
                                            {subtitleDisplay.lines.join("\n")}
                                        </span>
                                    </div>
                                ) : null}
                            </div>
                            <audio ref={voiceRef} preload="auto" />
                            {bgmUrl ? <audio ref={bgmRef} src={bgmUrl} loop preload="auto" /> : null}

                            <div className="flex items-center justify-between gap-2 bg-black/75 px-3 py-1.5 text-[11px] text-white">
                                <div className="flex items-center gap-1.5">
                                    <button type="button" onClick={handleTogglePlay} className="inline-flex size-6 cursor-pointer items-center justify-center rounded-full bg-white/15 hover:bg-white/25">
                                        {playing ? <Pause className="size-3.5" /> : <Play className="size-3.5" />}
                                    </button>
                                    <button type="button" onClick={handleRestart} title="从头连播" className="inline-flex size-6 cursor-pointer items-center justify-center rounded-full bg-white/10 hover:bg-white/20">
                                        <RotateCcw className="size-3" />
                                    </button>
                                    <span className="tabular-nums">
                                        {formatClock(globalCurrentSec)} / {formatClock(totalDuration)}
                                    </span>
                                </div>
                                <div className="flex min-w-0 items-center gap-1.5">
                                    <span className="truncate opacity-80">
                                        #{currentItem.shot.sortOrder} {currentItem.shot.title}
                                    </span>
                                    {onSelectShot ? (
                                        <button
                                            type="button"
                                            onClick={() => {
                                                if (playing) stopAll();
                                                onSelectShot(currentItem.shot.id);
                                            }}
                                            className="shrink-0 cursor-pointer rounded px-1.5 py-0.5 text-white/75 hover:bg-white/10 hover:text-white"
                                        >
                                            <span className="text-[11px] leading-none">精调本镜</span>
                                        </button>
                                    ) : null}
                                </div>
                            </div>
                        </div>

                        {/* Multi-Shot Segmented Scrubber：点击只跳连播位置，不切换右栏 Tab 打断播放 */}
                        <div className="flex items-center gap-1">
                            {items.map((item, idx) => {
                                const active = idx === clampedActiveIdx;
                                const flexWeight = Math.max(1, item.duration);
                                return (
                                    <button
                                        key={item.shot.id}
                                        type="button"
                                        style={{ flexGrow: flexWeight }}
                                        onClick={() => {
                                            ensureVoiceAudioGraph();
                                            startItem(idx, playing);
                                        }}
                                        title={`#${item.shot.sortOrder} ${item.shot.title} (${item.duration.toFixed(1)}s)`}
                                        className={cn("h-2 cursor-pointer rounded-full transition", active ? "bg-primary" : idx < clampedActiveIdx ? "bg-primary/45" : "bg-muted-foreground/25 hover:bg-primary/60")}
                                    />
                                );
                            })}
                        </div>
                    </>
                ) : (
                    <div className="flex h-36 flex-col items-center justify-center gap-1.5 rounded-xl border border-dashed border-border bg-muted/30 text-center text-xs text-muted-foreground">
                        <Film className="size-5 opacity-50" />
                        <span>暂无可连播的分镜视频</span>
                        <span className="px-4 text-[11px]">拍完分镜后即可连播并在本地导出 MP4</span>
                    </div>
                )}

                {hasContinuationHardCut ? <span className="text-[11px] text-muted-foreground">柔缓淡变已开启；尾帧接力镜头边界自动保持硬切，避免连续动作叠出重影。</span> : null}
                {incompleteShots && items.length > 0 ? (
                    <span className="text-[11px] text-muted-foreground">
                        尚未拍齐全部镜头（已拍 {items.length}/{shots.length} 镜），当前仅含已拍镜头；补齐后即可导出完整成片。
                    </span>
                ) : inspectIncomplete ? (
                    <span className="text-[11px] text-muted-foreground">
                        全部 {shots.length} 镜均已拍出；画面视觉质检通过 {passed}/{shots.length}，可先预览确认后直接导出成片。
                    </span>
                ) : null}
            </div>

            {/* Middle Single Scroll Area */}
            <div className="thin-scrollbar flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto p-3">{middleContent}</div>

            {/* Sticky Bottom Primary Action Bar */}
            <div className="flex shrink-0 flex-col gap-2 border-t border-border bg-card p-3">
                {exporting ? (
                    <div className="flex flex-col gap-1.5 rounded-xl border border-primary/30 bg-primary/5 p-2.5">
                        <div className="flex items-center justify-between gap-2 text-xs">
                            <span className="truncate text-foreground">{exportText}</span>
                            <Button size="small" danger type="text" icon={<Square className="size-3" />} onClick={handleCancelExport}>
                                取消
                            </Button>
                        </div>
                        <Progress percent={exportPercent} size="small" status="active" />
                    </div>
                ) : (
                    <>
                        <div className="flex items-center gap-2">
                            <Button type="primary" block icon={<Download className="size-3.5" />} disabled={!items.length} onClick={() => void handleExportMp4()}>
                                {incompleteShots ? "导出已拍镜头 MP4" : "导出成片 MP4"}
                            </Button>
                            {lastExport ? (
                                <a href={lastExport.url} download={lastExport.name} className="shrink-0">
                                    <Button icon={<Download className="size-3.5" />} title="重新下载刚才合成的 MP4" />
                                </a>
                            ) : null}
                        </div>
                        <Button block icon={<Sparkles className="size-3.5" />} disabled={!shots.length} onClick={() => setPublishKitOpen(true)}>
                            高光封面与平台发布文案
                        </Button>
                    </>
                )}
            </div>

            <DramaPublishKitModal open={publishKitOpen} onClose={() => setPublishKitOpen(false)} project={project} episode={episode} shots={shots} />
        </div>
    );
}
