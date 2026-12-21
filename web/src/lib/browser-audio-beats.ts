import type { DramaShot } from "@/services/api/drama";

export type AudioBeatAnalysis = {
    bpm: number;
    durationSec: number;
    beats: number[];
};

export type ShotBeatTrimPlan = {
    shotId: string;
    shotOrder: number;
    shotTitle: string;
    rawDurationSec: number;
    trimStartSec: number;
    nextTrimEndSec: number;
    clearTrim: boolean;
    deltaSec: number;
};

function roundStep(val: number, step = 0.05): number {
    return Math.round(val / step) * step;
}

/**
 * 纯浏览器端 Web Audio API 节拍与 BPM 分析（零服务器开销、零外部依赖）。
 * 结合低频底鼓包络与全频瞬态通量，输出估算 BPM 及可循环鼓点时间轴。
 */
export async function analyzeAudioBeatsInBrowser(audioUrl: string): Promise<AudioBeatAnalysis> {
    if (typeof window === "undefined") {
        throw new Error("仅支持在浏览器环境分析音频节拍");
    }
    const AudioCtx = window.AudioContext || (window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext;
    if (!AudioCtx) {
        throw new Error("当前浏览器不支持 Web Audio API");
    }

    const res = await fetch(audioUrl, { credentials: "same-origin" });
    if (!res.ok) {
        throw new Error(`读取 BGM 音频失败（HTTP ${res.status}）`);
    }
    const arrayBuffer = await res.arrayBuffer();

    const ctx = new AudioCtx();
    let audioBuffer: AudioBuffer;
    try {
        audioBuffer = await ctx.decodeAudioData(arrayBuffer.slice(0));
    } finally {
        await ctx.close().catch(() => undefined);
    }

    const sampleRate = audioBuffer.sampleRate;
    const durationSec = audioBuffer.duration;
    if (!Number.isFinite(durationSec) || durationSec < 1) {
        throw new Error("BGM 时长过短，无法分析节拍");
    }

    // Mix down up to first 90s to mono for fast, low-memory onset extraction
    const analyzeSamples = Math.min(audioBuffer.length, Math.floor(sampleRate * 90));
    const mono = new Float32Array(analyzeSamples);
    const numChannels = Math.max(1, audioBuffer.numberOfChannels);
    for (let ch = 0; ch < numChannels; ch++) {
        const channelData = audioBuffer.getChannelData(ch);
        for (let i = 0; i < analyzeSamples; i++) {
            mono[i] += channelData[i] / numChannels;
        }
    }

    // 20ms hop energy: low-band (~220Hz IIR for kick/bass) + full-band transients
    const hopSec = 0.02;
    const hopSize = Math.max(1, Math.round(sampleRate * hopSec));
    const numFrames = Math.floor(analyzeSamples / hopSize);
    if (numFrames < 60) {
        throw new Error("BGM 有效音频帧过少，无法检测 BPM");
    }

    const dt = 1 / sampleRate;
    const rc = 1 / (2 * Math.PI * 220);
    const alpha = dt / (rc + dt);

    const lowRms = new Float32Array(numFrames);
    const fullRms = new Float32Array(numFrames);
    let lp = 0;
    for (let f = 0; f < numFrames; f++) {
        const offset = f * hopSize;
        let lowSum = 0;
        let fullSum = 0;
        for (let i = 0; i < hopSize; i++) {
            const x = mono[offset + i];
            lp += alpha * (x - lp);
            lowSum += lp * lp;
            fullSum += x * x;
        }
        lowRms[f] = Math.sqrt(lowSum / hopSize);
        fullRms[f] = Math.sqrt(fullSum / hopSize);
    }

    // Half-wave rectified onset flux
    const flux = new Float32Array(numFrames);
    for (let f = 1; f < numFrames; f++) {
        const dl = Math.max(0, lowRms[f] - lowRms[f - 1]);
        const df = Math.max(0, fullRms[f] - fullRms[f - 1]);
        flux[f] = 0.7 * dl + 0.3 * df;
    }

    // Adaptive local-mean subtraction (±200ms window)
    const onset = new Float32Array(numFrames);
    const winRadius = 10;
    let maxOnset = 0;
    for (let f = 0; f < numFrames; f++) {
        const lo = Math.max(0, f - winRadius);
        const hi = Math.min(numFrames - 1, f + winRadius);
        let sum = 0;
        for (let k = lo; k <= hi; k++) sum += flux[k];
        const mean = sum / (hi - lo + 1);
        const v = Math.max(0, flux[f] - mean * 1.15);
        onset[f] = v;
        if (v > maxOnset) maxOnset = v;
    }
    if (maxOnset <= 1e-6) {
        throw new Error("未能在当前 BGM 中检测到明显鼓点节奏");
    }
    for (let f = 0; f < numFrames; f++) {
        onset[f] /= maxOnset;
    }

    // Autocorrelation over 72–172 BPM with gentle musical prior centered at 116 BPM
    const minBpm = 72;
    const maxBpm = 172;
    const lagMin = Math.max(2, Math.round(60 / maxBpm / hopSec));
    const lagMax = Math.min(Math.floor(numFrames / 3), Math.round(60 / minBpm / hopSec));

    let bestLag = Math.round(60 / 120 / hopSec);
    let bestScore = -1;
    const scores = new Float32Array(lagMax + 2);

    for (let lag = lagMin; lag <= lagMax; lag++) {
        let corr = 0;
        const limit = numFrames - lag;
        for (let i = 0; i < limit; i++) {
            corr += onset[i] * onset[i + lag];
        }
        corr /= Math.max(1, limit);
        const candBpm = 60 / (lag * hopSec);
        const prior = Math.exp(-0.5 * Math.pow(Math.log2(candBpm / 116) / 0.45, 2));
        const score = corr * (0.65 + 0.35 * prior);
        scores[lag] = score;
        if (score > bestScore) {
            bestScore = score;
            bestLag = lag;
        }
    }

    // Parabolic refinement around bestLag
    let refinedLag = bestLag;
    if (bestLag > lagMin && bestLag < lagMax) {
        const y0 = scores[bestLag - 1];
        const y1 = scores[bestLag];
        const y2 = scores[bestLag + 1];
        const denom = y0 - 2 * y1 + y2;
        if (Math.abs(denom) > 1e-9) {
            const shift = 0.5 * ((y0 - y2) / denom);
            if (Math.abs(shift) < 1) refinedLag = bestLag + shift;
        }
    }

    const bpm = Math.max(minBpm, Math.min(maxBpm, Math.round(60 / (refinedLag * hopSec))));
    const beatPeriod = 60 / bpm;

    // Best phase offset in [0, beatPeriod)
    const analyzedDur = numFrames * hopSec;
    const phaseSteps = 40;
    let bestPhase = 0;
    let bestPhaseScore = -1;
    for (let p = 0; p < phaseSteps; p++) {
        const phase = (p / phaseSteps) * beatPeriod;
        let score = 0;
        for (let t = phase; t < analyzedDur; t += beatPeriod) {
            const idx = Math.round(t / hopSec);
            if (idx >= 0 && idx < numFrames) {
                score += onset[idx];
                if (idx > 0) score += onset[idx - 1] * 0.4;
                if (idx + 1 < numFrames) score += onset[idx + 1] * 0.4;
            }
        }
        if (score > bestPhaseScore) {
            bestPhaseScore = score;
            bestPhase = phase;
        }
    }

    // Generate clean beat grid covering the full BGM duration, locally snapping to onset peaks within ±60ms
    const beats: number[] = [];
    const snapFrames = Math.max(1, Math.round(0.06 / hopSec));
    for (let t = bestPhase; t < durationSec; t += beatPeriod) {
        let snapped = t;
        if (t < analyzedDur) {
            const center = Math.round(t / hopSec);
            let peakIdx = center;
            let peakVal = onset[center] || 0;
            for (let k = Math.max(0, center - snapFrames); k <= Math.min(numFrames - 1, center + snapFrames); k++) {
                if (onset[k] > peakVal) {
                    peakVal = onset[k];
                    peakIdx = k;
                }
            }
            if (peakVal >= 0.18) {
                snapped = peakIdx * hopSec;
            }
        }
        beats.push(Number(snapped.toFixed(2)));
    }

    return {
        bpm,
        durationSec,
        beats,
    };
}

/**
 * 按 BGM 循环鼓点时间轴为已出片分镜计算最佳尾部裁切点（trimEndSec）。
 * - 幂等计算：每次以原片尾时长为基准吸附最近鼓点，重复点击不会越切越短。
 * - 台词强保护：严格不把切点落在分时字幕或估算台词发声区间之前，绝不截断半句台词。
 * - 跳过已锁定分镜。
 */
export function computeBeatAlignedTrims(shots: DramaShot[], beats: number[], bgmDurationSec: number, maxTailTrimSec = 0.85): ShotBeatTrimPlan[] {
    if (!beats.length || bgmDurationSec <= 0.5) return [];

    const avgBeatPeriod = beats.length > 1 ? (beats[beats.length - 1] - beats[0]) / (beats.length - 1) : 0.5;
    const effectiveMaxTrim = Math.min(1.2, Math.max(maxTailTrimSec, avgBeatPeriod * 1.15));

    const plans: ShotBeatTrimPlan[] = [];
    let cursor = 0;

    for (const shot of shots) {
        if (!shot.videoStorageKey) continue;

        const rawDur = Math.max(0.5, (shot.videoDurationMs || shot.durationSec * 1000 || 5000) / 1000);
        const trimStart = shot.trimStartSec && shot.trimStartSec > 0 ? Math.min(shot.trimStartSec, Math.max(0, rawDur - 0.3)) : 0;
        const curEnd = shot.trimEndSec && shot.trimEndSec > trimStart + 0.25 ? Math.min(shot.trimEndSec, rawDur) : rawDur;

        if (shot.locked) {
            cursor += Math.max(0.25, curEnd - trimStart);
            continue;
        }

        // Compute dialogue protection floor (absolute timestamp within video)
        let speechSafeEnd = trimStart + Math.min(1.5, rawDur - trimStart);
        const validSubs = (shot.subtitles || []).filter((s) => s.text.trim());
        if (validSubs.length > 0) {
            const maxSubEnd = Math.max(...validSubs.map((s) => s.endSec));
            if (Number.isFinite(maxSubEnd) && maxSubEnd > 0) {
                speechSafeEnd = Math.max(speechSafeEnd, trimStart + maxSubEnd + 0.15);
            }
        } else if (shot.dialogue && shot.dialogue.trim()) {
            const estSpeechSec = shot.dialogue.trim().length / 4.2 + 0.35;
            speechSafeEnd = Math.max(speechSafeEnd, trimStart + Math.min(rawDur - trimStart, estSpeechSec));
        }

        const minSafeEnd = Math.min(rawDur, speechSafeEnd);
        const naturalGlobalEnd = cursor + (rawDur - trimStart);
        const globalFloor = Math.max(cursor + (minSafeEnd - trimStart), naturalGlobalEnd - effectiveMaxTrim);

        // Find the latest looped BGM beat inside [globalFloor, naturalGlobalEnd]
        let bestBeat: number | null = null;
        if (globalFloor < naturalGlobalEnd - 0.04) {
            const startCycle = Math.max(0, Math.floor(globalFloor / bgmDurationSec));
            const endCycle = Math.floor(naturalGlobalEnd / bgmDurationSec);
            for (let c = startCycle; c <= endCycle; c++) {
                const cycleBase = c * bgmDurationSec;
                for (let i = 0; i < beats.length; i++) {
                    const bt = cycleBase + beats[i];
                    if (bt >= globalFloor && bt <= naturalGlobalEnd) {
                        if (bestBeat === null || bt > bestBeat) {
                            bestBeat = bt;
                        }
                    }
                }
            }
        }

        let targetEnd = rawDur;
        if (bestBeat !== null) {
            const candidate = roundStep(trimStart + (bestBeat - cursor), 0.05);
            if (candidate >= minSafeEnd && candidate <= rawDur) {
                targetEnd = rawDur - candidate < 0.06 ? rawDur : candidate;
            }
        }

        const clearTrim = targetEnd >= rawDur - 0.04 && trimStart <= 0;
        const deltaSec = Number((targetEnd - curEnd).toFixed(2));
        if (Math.abs(deltaSec) >= 0.05) {
            plans.push({
                shotId: shot.id,
                shotOrder: shot.sortOrder,
                shotTitle: shot.title,
                rawDurationSec: rawDur,
                trimStartSec: trimStart,
                nextTrimEndSec: Number(targetEnd.toFixed(2)),
                clearTrim,
                deltaSec,
            });
        }

        cursor += Math.max(0.25, targetEnd - trimStart);
    }

    return plans;
}
