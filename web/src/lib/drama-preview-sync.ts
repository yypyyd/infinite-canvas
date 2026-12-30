// 连播预览与导出对齐的纯决策函数：零 DOM 依赖，便于 bun test 精确回归。

export type TtsVoiceAction = { kind: "pause" } | { kind: "seek-and-play"; targetPos: number } | { kind: "seek"; targetPos: number } | { kind: "keep" };

// 规则：
// 1) pos = srcTime - dialogueStartSec，绝不先 Math.max(0) 把负数夹成 0（否则开口前空场会先放出十几毫秒首音节再被暂停，啃掉声母）。
// 2) pos < -0.03（尚未轮到开口）或 pos >= 配音时长（台词已结束）一律只 pause 不 play。
// 3) 进入 [-0.03, dur) 发声窗且音频处于暂停态时，必须先 seek 到 targetPos 再 play，保证从 0.000s 干净起音不残留旧偏移。
// 4) 已在播时仅在偏差 > 80ms 才 seek，避免每帧 seek 打断连续发音。
export function planTtsVoiceSync(params: { srcTime: number; dialogueStartSec: number; voiceDurationSec: number; currentVoiceTime: number; isPaused: boolean; audioReady: boolean }): TtsVoiceAction {
    const { srcTime, dialogueStartSec, voiceDurationSec, currentVoiceTime, isPaused, audioReady } = params;
    if (!Number.isFinite(srcTime) || !Number.isFinite(voiceDurationSec) || voiceDurationSec <= 0) return { kind: "pause" };
    const pos = srcTime - Math.max(0, dialogueStartSec || 0);
    if (pos < -0.03 || pos >= voiceDurationSec) return { kind: "pause" };
    if (!audioReady) return { kind: "pause" };
    const targetPos = Math.min(Math.max(0, pos), Math.max(0, voiceDurationSec - 0.01));
    if (isPaused) return { kind: "seek-and-play", targetPos };
    if (Math.abs(currentVoiceTime - targetPos) > 0.08) return { kind: "seek", targetPos };
    return { kind: "keep" };
}

// 尾帧接力（ContinueFromPrev）且同场景的边界即使全局开了「柔缓淡变」也保持硬切：
// 尾帧本身就是前镜最后一帧，叠化交叉淡化会把连续动作叠出双重影像。
export function planCanOverlapForTimeline(shots: Array<{ continueFromPrev?: boolean; sceneAssetId?: string; sceneName?: string }>): boolean[] {
    return shots.map((cur, i) => {
        if (i === 0 || !cur.continueFromPrev) return true;
        const prev = shots[i - 1];
        const prevScene = prev.sceneAssetId || "";
        const curScene = cur.sceneAssetId || "";
        const prevName = (prev.sceneName || "").trim();
        const curName = (cur.sceneName || "").trim();
        const sameScene = prevScene && curScene ? prevScene === curScene : prevName && curName ? prevName === curName : !prevScene || !curScene;
        return !sameScene;
    });
}

export function fadeBoundarySeconds(prevDuration: number, nextDuration: number): number {
    const v = Math.min(0.35, prevDuration / 4, nextDuration / 4);
    return v > 0.02 ? Math.round(v * 10000) / 10000 : 0;
}

type RawVoiceSeg = {
    index: number;
    startGlobal: number;
    endGlobal: number;
    offsetSec: number;
};

type VoicePlanItem = { voiceUrl?: string; trimStart: number; globalStart: number; duration: number; shot: { dialogueStartSec?: number } };

function buildRawVoiceSegs<T extends VoicePlanItem>(items: T[], voiceDurationFor: (item: T) => number): RawVoiceSeg[] {
    const segs: RawVoiceSeg[] = [];
    for (let index = 0; index < items.length; index++) {
        const item = items[index];
        if (!item.voiceUrl) continue;
        const voiceStart = Math.max(0, item.shot.dialogueStartSec || 0);
        const relative = voiceStart - item.trimStart;
        const delay = Math.max(0, relative);
        const offsetSec = Math.max(0, -relative);
        const rawDur = voiceDurationFor(item);
        if (!Number.isFinite(rawDur) || rawDur <= 0) continue;
        const durationSec = Math.min(rawDur - offsetSec, item.duration - delay);
        if (durationSec <= 0.005) continue;
        const startGlobal = item.globalStart + delay;
        segs.push({ index, startGlobal, endGlobal: startGlobal + durationSec, offsetSec });
    }
    return segs;
}

// 与预览历史规则完全一致：g 落在区间 [startGlobal, endGlobal-0.005) 内的配音中，startGlobal 最晚（同值取靠后者）者胜出。
// 严格左闭区间：globalSec < startGlobal 一律不命中（开口前绝不开播，无负向容差导致提前计时）。
function pickVoiceSegIndexAt(segs: RawVoiceSeg[], globalSec: number): number {
    let bestIdx = -1;
    let bestStart = -Infinity;
    for (const s of segs) {
        if (globalSec < s.startGlobal || globalSec >= s.endGlobal - 0.005) continue;
        if (bestIdx < 0 || s.startGlobal >= bestStart) {
            bestIdx = s.index;
            bestStart = s.startGlobal;
        }
    }
    return bestIdx;
}

export type DramaVoiceSchedulePiece = {
    index: number; // 传入 items 的原始下标
    startGlobal: number; // 该发声片段在全局成片时间轴的起播秒（含）
    endGlobal: number; // 该发声片段在全局成片时间轴的结束秒（不含，精确切点，避免 start+dur 浮点回加漂移）
    offsetSec: number; // 该片段在源配音 buffer 内的起始偏移秒
    durationSec: number; // 该片段播放时长秒
};

// 供导出的混音排程使用：按 pickVoiceSegIndexAt 的真实边界 [s.startGlobal, s.endGlobal - 0.005) 切分精确半开区间，
// 用与预览完全相同的裁决器逐微区间判定归属（不做小数位舍入、不丢弃短微区间），仅合并 endGlobal === 下段 startGlobal 的同归属相邻段。
// 数学上保证任意采样点 g（含精确切点本身）满足 g ∈ [piece.startGlobal, piece.endGlobal) 时预览命中同一 index 且缓冲偏移一致。
export function computeDramaVoiceSchedule<T extends VoicePlanItem>(items: T[], voiceDurationFor: (item: T) => number): DramaVoiceSchedulePiece[] {
    const segs = buildRawVoiceSegs(items, voiceDurationFor);
    if (!segs.length) return [];
    const cutSet = new Set<number>();
    for (const s of segs) {
        cutSet.add(s.startGlobal);
        cutSet.add(s.endGlobal - 0.005);
    }
    const cuts = Array.from(cutSet).sort((a, b) => a - b);
    const pieces: DramaVoiceSchedulePiece[] = [];
    const segByIndex = new Map(segs.map((s) => [s.index, s]));
    for (let k = 0; k + 1 < cuts.length; k++) {
        const a = cuts[k];
        const b = cuts[k + 1];
        if (!(b > a)) continue;
        const mid = a + (b - a) / 2;
        const sampleAt = mid > a && mid < b ? mid : a;
        const idx = pickVoiceSegIndexAt(segs, sampleAt);
        if (idx < 0) continue;
        const raw = segByIndex.get(idx);
        if (!raw) continue;
        const startGlobal = a;
        const endGlobal = b;
        const last = pieces[pieces.length - 1];
        if (last && last.index === idx && last.endGlobal === startGlobal) {
            last.endGlobal = endGlobal;
            last.durationSec = endGlobal - last.startGlobal;
            continue;
        }
        pieces.push({
            index: idx,
            startGlobal,
            endGlobal,
            offsetSec: Math.max(0, raw.offsetSec + (startGlobal - raw.startGlobal)),
            durationSec: endGlobal - startGlobal,
        });
    }
    return pieces;
}

// 按全局成片时间轴 g 求当前唯一该播的 TTS 片段与配音缓冲内偏移 posSec（与导出 computeDramaVoiceSchedule 共用同一裁决器）。
// 好处：
// - 叠化中点不切走上一镜尾字：只要 g 仍落在上一镜配音区间内且下一镜尚未开口，就继续播上一镜；两区间重叠时较晚开口者接管。
// - 开口前绝不开播（globalSec < startGlobal 直接返回 null，结构上杜绝提前几十毫秒漏出首音节）。
export function planDramaVoiceIntervals<T extends VoicePlanItem>(items: T[], voiceDurationFor: (item: T) => number, globalSec: number): { item: T; posSec: number } | null {
    if (!Number.isFinite(globalSec)) return null;
    const segs = buildRawVoiceSegs(items, voiceDurationFor);
    const idx = pickVoiceSegIndexAt(segs, globalSec);
    if (idx < 0) return null;
    const seg = segs.find((s) => s.index === idx);
    if (!seg) return null;
    return { item: items[idx], posSec: Math.max(0, seg.offsetSec + (globalSec - seg.startGlobal)) };
}
