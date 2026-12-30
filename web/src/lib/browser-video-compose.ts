import { ALL_FORMATS, AudioBufferSink, AudioBufferSource, BlobSource, BufferTarget, CanvasSink, CanvasSource, Input, Mp4OutputFormat, Output, QUALITY_HIGH, QUALITY_MEDIUM, getFirstEncodableAudioCodec, getFirstEncodableVideoCodec } from "mediabunny";

import { buildDramaBgmGainSchedule } from "./drama-bgm-ducking";

export type BrowserComposeSubtitle = {
    text: string;
    startSec: number;
    endSec: number;
};

export type BrowserComposeClip = {
    id: string;
    title?: string;
    videoUrl: string;
    trimStartSec?: number;
    trimEndSec?: number;
    muteOriginal?: boolean;
    voiceUrl?: string;
    voiceStartSec?: number;
    requireDialogue?: boolean;
    subtitles?: BrowserComposeSubtitle[];
};

// 预览和导出均使用原素材时间。相邻字幕交界的那一帧只显示下一句。
export function subtitleAtTime(lines: BrowserComposeSubtitle[] | undefined, sourceSec: number) {
    const t = Math.round(sourceSec * 1000) / 1000;
    return (
        lines
            ?.filter((line) => line.startSec <= t && t < line.endSec)
            .map((line) => line.text.trim())
            .filter(Boolean)
            .join("\n") ?? ""
    );
}

export type BrowserComposeProgress = {
    percent: number;
    message: string;
};

export type BrowserComposeOptions = {
    clips: BrowserComposeClip[];
    aspectRatio: string;
    resolution: string;
    transition?: string;
    bgmUrl?: string;
    bgmVolume?: number;
    bgmDuckIntervals?: { start: number; end: number }[];
    fps?: number;
    signal?: AbortSignal;
    onProgress?: (progress: BrowserComposeProgress) => void;
};

export type BrowserComposeResult = {
    blob: Blob;
    durationSec: number;
    width: number;
    height: number;
};

export function isBrowserMp4ComposeSupported(): boolean {
    return typeof window !== "undefined" && typeof VideoEncoder !== "undefined" && typeof AudioEncoder !== "undefined";
}

export function resolveComposeOutputSize(aspectRatio: string, resolution: string): { width: number; height: number } {
    const shortEdge = resolution === "1080p" ? 1080 : resolution === "480p" ? 480 : 720;
    const even = (n: number) => Math.max(2, Math.round(n / 2) * 2);
    switch (aspectRatio) {
        case "16:9":
            return { width: even((shortEdge * 16) / 9), height: shortEdge };
        case "1:1":
            return { width: shortEdge, height: shortEdge };
        case "3:4":
            return { width: shortEdge, height: even((shortEdge * 4) / 3) };
        case "4:3":
            return { width: even((shortEdge * 4) / 3), height: shortEdge };
        default:
            return { width: shortEdge, height: even((shortEdge * 16) / 9) };
    }
}

export function wrapSubtitleLines(text: string, portrait: boolean): string[] {
    const cleaned = text.replace(/\r/g, "").trim();
    if (!cleaned) return [];
    const maxChars = portrait ? 13 : 20;
    const rawLines = cleaned
        .split("\n")
        .map((l) => l.trim())
        .filter(Boolean);
    const out: string[] = [];
    for (const raw of rawLines) {
        const chars = Array.from(raw);
        let idx = 0;
        while (idx < chars.length) {
            if (chars.length - idx <= maxChars) {
                out.push(chars.slice(idx).join(""));
                break;
            }
            let cut = idx + Math.min(maxChars, Math.floor((chars.length - idx) / 2));
            for (let j = Math.min(chars.length - 4, idx + maxChars - 1); j >= idx + Math.floor(maxChars * 0.5); j--) {
                if ("，,、。！？!? ".includes(chars[j])) {
                    cut = j + 1;
                    break;
                }
            }
            out.push(
                chars
                    .slice(idx, cut)
                    .join("")
                    .replace(/[，,、\s]+$/, ""),
            );
            idx = cut;
        }
    }
    return out.slice(0, 3);
}

function drawSubtitlesOnCanvas(ctx: CanvasRenderingContext2D, width: number, height: number, text: string) {
    const portrait = height > width;
    const lines = wrapSubtitleLines(text, portrait);
    if (!lines.length) return;
    const shortEdge = Math.min(width, height);
    const fontSize = Math.max(30, Math.round(shortEdge * 0.048));
    const lineStep = Math.round(fontSize * 1.32);
    const bottomY = Math.round(height * (portrait ? 0.85 : 0.9));
    const borderW = Math.max(4, Math.round(shortEdge * 0.008));

    ctx.save();
    ctx.font = `700 ${fontSize}px "PingFang SC", "Microsoft YaHei", "Noto Sans CJK SC", "Hiragino Sans GB", sans-serif`;
    ctx.textAlign = "center";
    ctx.textBaseline = "bottom";
    ctx.lineJoin = "round";
    ctx.lineWidth = borderW;
    ctx.strokeStyle = "rgba(0, 0, 0, 0.94)";
    ctx.fillStyle = "#ffffff";
    ctx.shadowColor = "rgba(0, 0, 0, 0.55)";
    ctx.shadowBlur = 4;
    ctx.shadowOffsetX = 0;
    ctx.shadowOffsetY = 3;

    for (let i = 0; i < lines.length; i++) {
        const y = Math.max(fontSize + 10, bottomY - (lines.length - 1 - i) * lineStep);
        ctx.strokeText(lines[i], width / 2, y);
        ctx.fillText(lines[i], width / 2, y);
    }
    ctx.restore();
}

type ScheduledAudioSegment = {
    buffer: AudioBuffer;
    startSec: number;
    offsetSec: number;
    durationSec: number;
    volume: number;
    fadeInSec?: number;
    fadeOutSec?: number;
};

function computeSegmentsRmsGain(segments: ScheduledAudioSegment[], targetRms = 0.16): number {
    let sumSq = 0;
    let totalSamples = 0;
    for (const seg of segments) {
        const ch = seg.buffer.getChannelData(0);
        const startIdx = Math.max(0, Math.floor(seg.offsetSec * seg.buffer.sampleRate));
        const endIdx = Math.min(ch.length, startIdx + Math.floor(seg.durationSec * seg.buffer.sampleRate));
        const step = Math.max(1, Math.floor((endIdx - startIdx) / 4000));
        for (let i = startIdx; i < endIdx; i += step) {
            const v = ch[i];
            sumSq += v * v;
            totalSamples++;
        }
    }
    if (totalSamples === 0) return 1.0;
    const rms = Math.sqrt(sumSq / totalSamples);
    if (!Number.isFinite(rms) || rms < 0.004) return 1.0;
    return Math.min(2.5, Math.max(0.45, targetRms / rms));
}

function throwIfAborted(signal?: AbortSignal) {
    if (signal?.aborted) throw new Error("已取消本地合成");
}

async function fetchMediaBlob(url: string, signal?: AbortSignal): Promise<Blob> {
    const res = await fetch(url, { credentials: "same-origin", signal });
    if (!res.ok) throw new Error(`素材拉取失败（HTTP ${res.status}）`);
    return res.blob();
}

async function decodeAudioBlob(blob: Blob): Promise<AudioBuffer | null> {
    const arrayBuffer = await blob.arrayBuffer();
    const AudioCtx = window.AudioContext || (window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext;
    if (!AudioCtx) return null;
    const ctx = new AudioCtx();
    try {
        return await ctx.decodeAudioData(arrayBuffer.slice(0));
    } catch {
        return null;
    } finally {
        await ctx.close().catch(() => undefined);
    }
}

export async function composeVideosInBrowser(options: BrowserComposeOptions): Promise<BrowserComposeResult> {
    if (!isBrowserMp4ComposeSupported()) {
        throw new Error("当前浏览器不支持 WebCodecs 硬件编码，请使用最新版 Chrome、Edge 或 Safari 16.4+");
    }
    if (!options.clips.length) {
        throw new Error("没有可合成的视频分镜");
    }

    const { width, height } = resolveComposeOutputSize(options.aspectRatio || "9:16", options.resolution || "720p");
    const fps = options.fps || 30;
    const frameDur = 1 / fps;
    const transition = options.transition === "fade" ? "fade" : "cut";
    const totalClips = options.clips.length;
    const report = (percent: number, message: string) => options.onProgress?.({ percent: Math.min(99, Math.max(0, Math.round(percent))), message });

    const format = new Mp4OutputFormat({ fastStart: "in-memory" });
    const videoCodec = await getFirstEncodableVideoCodec(format.getSupportedVideoCodecs(), { width, height });
    if (!videoCodec) {
        throw new Error("当前设备不支持浏览器端 MP4 视频编码");
    }
    const audioCodec = await getFirstEncodableAudioCodec(format.getSupportedAudioCodecs(), { numberOfChannels: 2, sampleRate: 44100 });

    const canvas = document.createElement("canvas");
    canvas.width = width;
    canvas.height = height;
    const ctx = canvas.getContext("2d", { alpha: false });
    if (!ctx) throw new Error("浏览器 Canvas 初始化失败");

    const target = new BufferTarget();
    const output = new Output({ format, target });
    const videoSource = new CanvasSource(canvas, { codec: videoCodec, quality: QUALITY_HIGH, keyFrameInterval: 2 });
    output.addVideoTrack(videoSource, { frameRate: fps });

    let audioSource: AudioBufferSource | null = null;
    if (!audioCodec && options.clips.some((clip) => clip.voiceUrl || clip.requireDialogue)) throw new Error("浏览器不支持音轨编码，无法导出带对白的视频");
    if (audioCodec) {
        audioSource = new AudioBufferSource({ codec: audioCodec, quality: QUALITY_MEDIUM });
        output.addAudioTrack(audioSource);
    }

    await output.start();

    const scheduledAudio: ScheduledAudioSegment[] = [];
    let globalCursorSec = 0;

    try {
        for (let i = 0; i < totalClips; i++) {
            throwIfAborted(options.signal);
            const clip = options.clips[i];
            const clipLabel = clip.title || `第 ${i + 1} 镜`;
            const basePct = (i / totalClips) * 82;
            report(basePct, `正在拉取 ${clipLabel}（${i + 1}/${totalClips}）...`);

            const videoBlob = await fetchMediaBlob(clip.videoUrl, options.signal);
            throwIfAborted(options.signal);

            const input = new Input({ formats: ALL_FORMATS, source: new BlobSource(videoBlob) });
            try {
                const videoTrack = await input.getPrimaryVideoTrack();
                if (!videoTrack) throw new Error(`${clipLabel} 缺少有效视频轨`);
                const rawDuration = await videoTrack.computeDuration();
                if (!Number.isFinite(rawDuration) || rawDuration <= 0.1) throw new Error(`${clipLabel} 时长无效`);

                const trimStart = clip.trimStartSec && clip.trimStartSec > 0 ? Math.min(clip.trimStartSec, Math.max(0, rawDuration - 0.3)) : 0;
                const trimEnd = clip.trimEndSec && clip.trimEndSec > trimStart + 0.25 ? Math.min(clip.trimEndSec, rawDuration) : rawDuration;
                const clipDur = Math.max(0.25, trimEnd - trimStart);
                const clipStartGlobal = globalCursorSec;

                // Extract audio chunks from clip if original audio is kept, with per-clip loudness leveling
                if (audioSource && !clip.muteOriginal) {
                    const audioTrack = await input.getPrimaryAudioTrack();
                    if (!audioTrack && clip.requireDialogue && !clip.voiceUrl) throw new Error(`${clipLabel} 缺少对白音轨`);
                    if (audioTrack) {
                        const audioSink = new AudioBufferSink(audioTrack);
                        const origVol = clip.voiceUrl ? 0.28 : 1.0;
                        const clipSegments: ScheduledAudioSegment[] = [];
                        for await (const wrapped of audioSink.buffers(trimStart, trimEnd)) {
                            throwIfAborted(options.signal);
                            const relStart = wrapped.timestamp - trimStart;
                            const offset = relStart < 0 ? -relStart : 0;
                            const targetStart = Math.max(0, relStart);
                            const maxAvail = Math.min(wrapped.buffer.duration - offset, clipDur - targetStart);
                            if (maxAvail > 0.005) {
                                clipSegments.push({
                                    buffer: wrapped.buffer,
                                    startSec: clipStartGlobal + targetStart,
                                    offsetSec: offset,
                                    durationSec: maxAvail,
                                    volume: origVol,
                                });
                            }
                        }
                        if (!clipSegments.length && clip.requireDialogue && !clip.voiceUrl) throw new Error(`${clipLabel} 对白音轨读取失败`);
                        if (clipSegments.length > 0) {
                            const levelGain = clip.voiceUrl ? 1.0 : computeSegmentsRmsGain(clipSegments);
                            for (const seg of clipSegments) {
                                seg.volume *= levelGain;
                                scheduledAudio.push(seg);
                            }
                        }
                    }
                }

                if (audioSource && clip.voiceUrl) {
                    const voiceBlob = await fetchMediaBlob(clip.voiceUrl, options.signal);
                    const voiceBuf = await decodeAudioBlob(voiceBlob);
                    if (!voiceBuf) throw new Error(`${clipLabel} 的配音解码失败，已停止导出`);
                    const relative = (clip.voiceStartSec ?? 0) - trimStart;
                    const delay = Math.max(0, relative);
                    const offset = Math.max(0, -relative);
                    const duration = Math.min(voiceBuf.duration - offset, clipDur - delay);
                    if (duration <= 0) throw new Error(`${clipLabel} 的配音不在裁切区间内`);
                    scheduledAudio.push({ buffer: voiceBuf, startSec: clipStartGlobal + delay, offsetSec: offset, durationSec: duration, volume: 1 });
                }

                // Decode & encode video frames at fixed 30fps using GPU-accelerated WebCodecs
                const frameCount = Math.max(1, Math.round(clipDur * fps));
                const timestamps = Array.from({ length: frameCount }, (_, idx) => Math.min(trimEnd - 0.001, trimStart + idx * frameDur));
                const sink = new CanvasSink(videoTrack, { width, height, fit: "cover", poolSize: 2 });
                const fadeDur = transition === "fade" && totalClips > 1 && clipDur >= 0.6 ? Math.min(0.22, clipDur / 4) : 0;

                let frameIdx = 0;
                for await (const wrapped of sink.canvasesAtTimestamps(timestamps)) {
                    throwIfAborted(options.signal);
                    const relSec = frameIdx * frameDur;
                    ctx.fillStyle = "#000000";
                    ctx.fillRect(0, 0, width, height);
                    if (!wrapped) throw new Error(`${clipLabel} 有画面未能解码，已停止导出`);
                    ctx.drawImage(wrapped.canvas, 0, 0, width, height);

                    const text = subtitleAtTime(clip.subtitles, trimStart + relSec);
                    if (text) drawSubtitlesOnCanvas(ctx, width, height, text);

                    // Optional fade-in / fade-out black veil
                    if (fadeDur > 0) {
                        let blackAlpha = 0;
                        if (i > 0 && relSec < fadeDur) {
                            blackAlpha = Math.max(blackAlpha, 1 - relSec / fadeDur);
                        }
                        if (i < totalClips - 1 && clipDur - relSec < fadeDur) {
                            blackAlpha = Math.max(blackAlpha, 1 - (clipDur - relSec) / fadeDur);
                        }
                        if (blackAlpha > 0.01) {
                            ctx.fillStyle = `rgba(0,0,0,${Math.min(1, blackAlpha).toFixed(3)})`;
                            ctx.fillRect(0, 0, width, height);
                        }
                    }

                    await videoSource.add(globalCursorSec, frameDur);
                    globalCursorSec += frameDur;
                    frameIdx++;

                    if (frameIdx % 10 === 0 || frameIdx === frameCount) {
                        const pct = basePct + (frameIdx / frameCount) * (82 / totalClips);
                        report(pct, `正在本地硬件编码 ${clipLabel}（${i + 1}/${totalClips}）...`);
                    }
                }
            } finally {
                input.dispose();
            }
        }

        // Mix audio offline (original audio + TTS voiceovers + optional looped BGM)
        if (audioSource && globalCursorSec > 0.1) {
            throwIfAborted(options.signal);
            report(86, "正在本地混音配音与背景音乐...");
            const sampleRate = 44100;
            const totalSamples = Math.max(1, Math.ceil(globalCursorSec * sampleRate));
            const offlineCtx = new OfflineAudioContext(2, totalSamples, sampleRate);
            const limiter = offlineCtx.createDynamicsCompressor();
            limiter.threshold.setValueAtTime(-3, 0);
            limiter.knee.setValueAtTime(6, 0);
            limiter.ratio.setValueAtTime(8, 0);
            limiter.attack.setValueAtTime(0.003, 0);
            limiter.release.setValueAtTime(0.12, 0);
            limiter.connect(offlineCtx.destination);

            for (const seg of scheduledAudio) {
                const srcNode = offlineCtx.createBufferSource();
                srcNode.buffer = seg.buffer;
                const gainNode = offlineCtx.createGain();
                gainNode.gain.setValueAtTime(seg.volume, seg.startSec);
                srcNode.connect(gainNode);
                gainNode.connect(limiter);
                srcNode.start(seg.startSec, seg.offsetSec, seg.durationSec);
            }

            if (options.bgmUrl) {
                try {
                    const bgmBlob = await fetchMediaBlob(options.bgmUrl, options.signal);
                    const bgmBuf = await decodeAudioBlob(bgmBlob);
                    if (bgmBuf && bgmBuf.duration > 0.1) {
                        const bgmVol = Math.min(1, Math.max(0.01, options.bgmVolume ?? 0.22));
                        const fadeIn = Math.min(0.5, globalCursorSec / 4);
                        const fadeOut = Math.min(0.8, globalCursorSec / 3);
                        const srcNode = offlineCtx.createBufferSource();
                        srcNode.buffer = bgmBuf;
                        srcNode.loop = true;
                        const gainNode = offlineCtx.createGain();
                        gainNode.gain.setValueAtTime(0.001, 0);
                        gainNode.gain.linearRampToValueAtTime(bgmVol, fadeIn);
                        gainNode.gain.setValueAtTime(bgmVol, Math.max(fadeIn, globalCursorSec - fadeOut));
                        gainNode.gain.linearRampToValueAtTime(0.001, globalCursorSec);
                        const duckGain = offlineCtx.createGain();
                        const schedule = buildDramaBgmGainSchedule(options.bgmDuckIntervals || [], globalCursorSec);
                        schedule.forEach((point, idx) => {
                            if (idx === 0) duckGain.gain.setValueAtTime(point.value, point.time);
                            else duckGain.gain.linearRampToValueAtTime(point.value, point.time);
                        });
                        srcNode.connect(gainNode);
                        gainNode.connect(duckGain);
                        duckGain.connect(offlineCtx.destination);
                        srcNode.start(0, 0, globalCursorSec);
                    }
                } catch {
                    // Ignore BGM decode error
                }
            }

            const mixedBuffer = await offlineCtx.startRendering();
            throwIfAborted(options.signal);
            report(93, "正在封装 MP4 音轨...");
            await audioSource.add(mixedBuffer);
            audioSource.close();
        }

        videoSource.close();
        report(97, "正在封装最终 MP4 文件...");
        await output.finalize();

        if (!target.buffer) throw new Error("MP4 输出缓冲区为空");
        report(100, "本地合成完成");
        return {
            blob: new Blob([target.buffer], { type: "video/mp4" }),
            durationSec: globalCursorSec,
            width,
            height,
        };
    } catch (err) {
        await output.cancel().catch(() => undefined);
        throw err;
    }
}
