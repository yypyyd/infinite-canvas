export type DramaBgmDuckInterval = { start: number; end: number };

export type DramaBgmDuckSourceItem = {
    startSec: number;
    endSec: number;
    trimStartSec?: number;
    dialogueStartSec?: number;
    dialogue?: string;
    subtitles?: { text: string; startSec: number; endSec: number }[];
    voiceDurationSec?: number;
    hasVoiceTrack?: boolean;
};

export type DramaBgmDuckOptions = {
    mergeGapSec?: number;
    padSec?: number;
};

export const DRAMA_BGM_DUCK_FADE_SEC = 0.2;
export const DRAMA_BGM_DUCK_RATIO = 0.32;

function estimateVoiceDuration(item: DramaBgmDuckSourceItem): number {
    if (item.voiceDurationSec && item.voiceDurationSec > 0) return item.voiceDurationSec;
    const text = (item.dialogue || "").trim();
    if (!text) return 0;
    const hanCount = (text.match(/[一-龥]/g) || []).length;
    const units = hanCount > 0 ? hanCount : Array.from(text).length;
    return units / 4.0 + 0.6;
}

/**
 * 将各镜头字幕（原片时间轴）或台词估算发声窗口换算为全局成片时间轴上的避让区间。
 * 与播放器 subtitleAtTime 使用的原片坐标约定保持一致：global = item.startSec + (sourceSec - trimStartSec)。
 */
export function buildDramaBgmDuckIntervals(items: DramaBgmDuckSourceItem[], options: DramaBgmDuckOptions = {}): DramaBgmDuckInterval[] {
    const padSec = options.padSec ?? 0.25;
    const mergeGapSec = options.mergeGapSec ?? 0.7;
    const raw: DramaBgmDuckInterval[] = [];

    for (const item of items) {
        const trimStart = item.trimStartSec ?? 0;
        const toGlobal = (srcSec: number) => item.startSec + (srcSec - trimStart);
        const subs = (item.subtitles || []).filter((s) => s.endSec > s.startSec);
        if (subs.length > 0) {
            for (const sub of subs) {
                const s = Math.max(0, toGlobal(sub.startSec) - padSec);
                const e = Math.max(s, toGlobal(sub.endSec) + padSec);
                if (e > s) raw.push({ start: s, end: e });
            }
            continue;
        }
        const dur = estimateVoiceDuration(item);
        if (dur <= 0) continue;
        const voiceStartGlobal = item.startSec + Math.max(0, (item.dialogueStartSec ?? 0) - trimStart);
        const s = Math.max(0, voiceStartGlobal - padSec);
        const e = voiceStartGlobal + dur + padSec;
        if (e > s) raw.push({ start: s, end: e });
    }

    raw.sort((a, b) => a.start - b.start || a.end - b.end);
    const merged: DramaBgmDuckInterval[] = [];
    for (const cur of raw) {
        const last = merged[merged.length - 1];
        if (last && cur.start - last.end <= mergeGapSec) {
            last.end = Math.max(last.end, cur.end);
        } else {
            merged.push({ ...cur });
        }
    }
    return merged;
}

/** 分段线性增益曲线：发声区间压到 duckRatio，前后各用 fadeSec 平滑过渡，其余时间保持基准音量。 */
export function dramaBgmGainAt(t: number, intervals: DramaBgmDuckInterval[], baseVolume: number, fadeSec: number = DRAMA_BGM_DUCK_FADE_SEC, duckRatio: number = DRAMA_BGM_DUCK_RATIO): number {
    let factor = 1;
    for (const iv of intervals) {
        if (t < iv.start - fadeSec || t > iv.end + fadeSec) continue;
        let local = 1;
        if (t < iv.start) {
            local = fadeSec > 0 ? 1 - (1 - duckRatio) * ((t - (iv.start - fadeSec)) / fadeSec) : duckRatio;
        } else if (t <= iv.end) {
            local = duckRatio;
        } else {
            local = fadeSec > 0 ? duckRatio + (1 - duckRatio) * ((t - iv.end) / fadeSec) : 1;
        }
        factor = Math.min(factor, Math.max(duckRatio, Math.min(1, local)));
    }
    return baseVolume * factor;
}

/** 生成 OfflineAudioContext 单调递增的参数关键帧，保证导出 MP4 的 BGM 避让曲线与在线试听完全一致。 */
export function buildDramaBgmGainSchedule(intervals: DramaBgmDuckInterval[], totalDurationSec: number, fadeSec: number = DRAMA_BGM_DUCK_FADE_SEC): { time: number; value: number }[] {
    if (totalDurationSec <= 0.05 || intervals.length === 0) return [{ time: 0, value: 1 }];
    const points = new Set<number>([0, totalDurationSec]);
    for (const iv of intervals) {
        for (const t of [iv.start - fadeSec, iv.start, iv.end, iv.end + fadeSec]) {
            const clamped = Math.max(0, Math.min(totalDurationSec, t));
            points.add(Math.round(clamped * 1000) / 1000);
        }
    }
    const sorted = Array.from(points).sort((a, b) => a - b);
    const schedule: { time: number; value: number }[] = [];
    for (const time of sorted) {
        if (schedule.length > 0 && time - schedule[schedule.length - 1].time < 0.002 && time !== totalDurationSec) continue;
        if (time === totalDurationSec && schedule.length > 0 && totalDurationSec - schedule[schedule.length - 1].time < 0.002) {
            schedule[schedule.length - 1] = { time, value: dramaBgmGainAt(time, intervals, 1, fadeSec) };
            continue;
        }
        schedule.push({ time, value: dramaBgmGainAt(time, intervals, 1, fadeSec) });
    }
    return schedule;
}
