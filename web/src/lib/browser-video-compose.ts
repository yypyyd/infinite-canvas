import { ALL_FORMATS, AudioBufferSink, AudioBufferSource, BlobSource, BufferTarget, CanvasSink, CanvasSource, Input, Mp4OutputFormat, Output, QUALITY_HIGH, QUALITY_MEDIUM, getFirstEncodableAudioCodec, getFirstEncodableVideoCodec } from "mediabunny";

import { buildDramaBgmDuckIntervals, buildDramaBgmGainSchedule, type DramaBgmDuckInterval } from "./drama-bgm-ducking";
import { computeDramaVoiceSchedule } from "./drama-preview-sync";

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
    voiceDurationSec?: number;
    requireDialogue?: boolean;
    dialogue?: string;
    subtitles?: BrowserComposeSubtitle[];
};

// 预览和导出均使用原素材时间。相邻字幕偶有重叠时只显示最新开始的一句，不叠字。
export function subtitleAtTime(lines: BrowserComposeSubtitle[] | undefined, sourceSec: number) {
    const t = Math.round(sourceSec * 1000) / 1000;
    let best: BrowserComposeSubtitle | null = null;
    for (const line of lines || []) {
        if (line.startSec <= t && t < line.endSec) {
            if (!best || line.startSec >= best.startSec) best = line;
        }
    }
    return best ? best.text.trim() : "";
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
    canOverlap?: boolean[];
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
    warnings: string[];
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

const SUBTITLE_NO_LINE_START = "，。！？、,.!?；;：:」』”’）》】";
const SUBTITLE_BREAK_CHARS = "，,、。！？!?；;：: ";
const SUBTITLE_NO_BREAK_AFTER = "第0123456789一二三四五六七八九十两";
const SUBTITLE_MEASURE_WORDS = "句个次件条下声段招式步名位人";
// 常见双字词不在中间拆行（避免「保/留」「第二/句」「认输」被劈开）
const SUBTITLE_NO_SPLIT_WORDS = new Set([
    "我们",
    "你们",
    "他们",
    "自己",
    "一个",
    "这个",
    "那个",
    "什么",
    "怎么",
    "为何",
    "为什么",
    "可以",
    "不能",
    "不要",
    "不敢",
    "不会",
    "没有",
    "知道",
    "明白",
    "出来",
    "进来",
    "回去",
    "过来",
    "就是",
    "还是",
    "已经",
    "现在",
    "今天",
    "明天",
    "昨天",
    "这么",
    "那么",
    "真的",
    "好像",
    "觉得",
    "应该",
    "一定",
    "必须",
    "开始",
    "继续",
    "结束",
    "说话",
    "告诉",
    "看见",
    "听到",
    "出手",
    "动手",
    "跪下",
    "认输",
    "赢下",
    "输给",
    "保护",
    "保留",
    "完整",
    "截断",
    "内容",
    "行首",
    "师兄",
    "师弟",
    "师父",
    "师叔",
    "长老",
    "执事",
    "姑娘",
    "少爷",
    "小姐",
    "叔父",
    "父亲",
    "母亲",
    "兄弟",
    "朋友",
    "对手",
    "敌人",
    "主人",
    "先生",
    "秋试",
    "山门",
    "宗门",
    "剑阁",
    "灵力",
    "暖阳",
    "丹药",
    "剑法",
    "招式",
    "短矛",
    "铁矛",
    "野猪",
    "伤口",
    "鲜血",
    "性命",
    "江山",
    "天下",
]);

// 常见四字成语/惯用语，四个字的任意内部边界都不拆行（避免「徇私/舞弊」「落井/下石」劈开成语）
const SUBTITLE_NO_SPLIT_IDIOMS = new Set([
    "徇私舞弊",
    "光明磊落",
    "义不容辞",
    "理直气壮",
    "义正词严",
    "横行霸道",
    "为非作歹",
    "仗势欺人",
    "落井下石",
    "恩将仇报",
    "背信弃义",
    "睚眦必报",
    "穷凶极恶",
    "不知死活",
    "不自量力",
    "螳臂当车",
    "以卵击石",
    "首当其冲",
    "白手起家",
    "出人头地",
    "惊天动地",
    "排山倒海",
    "翻天覆地",
    "山清水秀",
    "风花雪月",
    "生死存亡",
    "七上八下",
    "三心二意",
    "画蛇添足",
    "井底之蛙",
    "守株待兔",
    "亡羊补牢",
    "狐假虎威",
    "狼吞虎咽",
    "千军万马",
    "势如破竹",
    "一鼓作气",
    "背水一战",
    "破釜沉舟",
    "卧薪尝胆",
    "三顾茅庐",
    "完璧归赵",
    "负荆请罪",
    "纸上谈兵",
]);

// 按语义标点与双字词边界换行；完整保留所有字符（绝不静默截断第 4 行之后的内容），并避开标点行首、虚词行首与 1~3 字孤尾。

// 按语义标点与双字词边界换行；完整保留所有字符（绝不静默截断第 4 行之后的内容），并避开标点行首、虚词行首与 1~3 字孤尾。
export function wrapSubtitleLines(text: string, portrait: boolean): string[] {
    const cleaned = text.replace(/\r/g, "").trim();
    if (!cleaned) return [];
    const maxChars = portrait ? 13 : 20;
    const hardMax = portrait ? 14 : 22;
    const minTail = 4;
    const minBreak = Math.max(minTail, Math.floor(maxChars * 0.55));
    const rawLines = cleaned
        .split("\n")
        .map((l) => l.trim())
        .filter(Boolean);
    const out: string[] = [];

    const isValidCut = (chars: string[], cut: number, absStart: number): boolean => {
        if (cut <= absStart || cut >= chars.length) return false;
        const prev = chars[cut - 1];
        const next = chars[cut];
        if (SUBTITLE_NO_LINE_START.includes(next)) return false;
        if (SUBTITLE_NO_BREAK_AFTER.includes(prev) && SUBTITLE_MEASURE_WORDS.includes(next)) return false;
        if (SUBTITLE_NO_SPLIT_WORDS.has(prev + next)) return false;
        for (const start of [cut - 3, cut - 2, cut - 1]) {
            if (start >= 0 && start + 4 <= chars.length && SUBTITLE_NO_SPLIT_IDIOMS.has(chars.slice(start, start + 4).join(""))) return false;
        }
        return true;
    };

    for (const raw of rawLines) {
        const chars = Array.from(raw);
        let idx = 0;
        while (idx < chars.length) {
            const rem = chars.length - idx;
            if (rem <= maxChars) {
                out.push(chars.slice(idx).join(""));
                break;
            }
            let chosenCut = -1;
            // 1. 标点优先：在 [minBreak, hardMax] 内找最接近 maxChars 的标点后断点（不突破 hardMax 宽度上限）
            let bestScore = Number.POSITIVE_INFINITY;
            for (let j = idx + minBreak - 1; j < Math.min(chars.length, idx + hardMax); j++) {
                const c = chars[j];
                if (!SUBTITLE_BREAK_CHARS.includes(c) && !SUBTITLE_NO_LINE_START.includes(c)) continue;
                const cut = j + 1;
                const tailLen = chars.length - cut;
                if (tailLen > 0 && tailLen < minTail) continue;
                if (!isValidCut(chars, cut, idx)) continue;
                const score = Math.abs(cut - idx - maxChars) * 10 + (cut - idx > maxChars ? 3 : 0);
                if (score < bestScore) {
                    bestScore = score;
                    chosenCut = cut;
                }
            }
            // 2. 无合适标点：优先 <= maxChars 的非词中切点，其次尝试 ±1 避让双字词
            if (chosenCut < 0) {
                const baseCut = idx + maxChars;
                const candidates = [baseCut, baseCut - 1, baseCut + 1, baseCut - 2, baseCut + 2, Math.floor(idx + rem / 2)];
                for (const rawCand of candidates) {
                    const cand = Math.max(idx + minBreak, Math.min(Math.min(chars.length - 1, idx + hardMax), rawCand));
                    if (cand - idx < minBreak) continue;
                    const tailLen = chars.length - cand;
                    if (tailLen > 0 && tailLen < minTail) continue;
                    if (isValidCut(chars, cand, idx)) {
                        chosenCut = cand;
                        break;
                    }
                }
            }
            if (chosenCut < 0) {
                chosenCut = Math.min(chars.length - 1, idx + maxChars);
                const tail = chars.length - chosenCut;
                if (tail > 0 && tail < minTail && chosenCut - idx - (minTail - tail) >= minTail) chosenCut -= minTail - tail;
            }
            out.push(chars.slice(idx, chosenCut).join(""));
            idx = chosenCut;
        }
    }
    return out;
}

// 手动超长字幕防铺一脸：正常台词保持原有断行与字号；超过 maxLines（默认 6 行）时对原文按字数均衡重排，
// 优先在句号/逗号等标点之后断行且避开标点行首，使各行字数均匀，保住与全片一致的 ~36–40px 可读字号。
export function prepareSubtitleLines(text: string, portrait: boolean, maxLines = 6): { lines: string[]; fontScale: number; compacted: boolean } {
    const base = wrapSubtitleLines(text, portrait);
    if (base.length <= maxLines || maxLines < 1) return { lines: base, fontScale: 1, compacted: false };
    const chars = Array.from(text.replace(/\r/g, "").replace(/\s+/g, " ").trim());
    const total = chars.length;
    const targetPerLine = Math.max(8, Math.ceil(total / maxLines));
    const hardMax = targetPerLine + 3;
    const lines: string[] = [];
    let idx = 0;
    for (let g = 0; g < maxLines && idx < total; g++) {
        const groupsLeft = maxLines - g;
        const rem = total - idx;
        if (groupsLeft === 1 || rem <= hardMax) {
            lines.push(chars.slice(idx).join("").trim());
            idx = total;
            break;
        }
        const ideal = Math.min(hardMax, Math.max(Math.ceil(rem / groupsLeft), Math.ceil(rem / (groupsLeft + 0.2))));
        let bestCut = Math.min(rem - (groupsLeft - 1), ideal);
        let bestScore = Number.POSITIVE_INFINITY;
        for (let delta = -4; delta <= 2; delta++) {
            const cut = Math.min(rem - (groupsLeft - 1), Math.max(4, Math.round(ideal) + delta));
            if (cut <= 0 || cut >= rem) continue;
            const prev = chars[idx + cut - 1];
            const next = chars[idx + cut];
            let score = Math.abs(cut - ideal) * 1.6;
            if (SUBTITLE_NO_LINE_START.includes(next)) score += 80;
            if ("。！？!?；;".includes(prev)) score -= 10;
            else if ("，,、：:".includes(prev)) score -= 5;
            if (score < bestScore) {
                bestScore = score;
                bestCut = cut;
            }
        }
        lines.push(
            chars
                .slice(idx, idx + bestCut)
                .join("")
                .trim(),
        );
        idx += bestCut;
    }
    if (idx < total) lines[lines.length - 1] += chars.slice(idx).join("");
    const cleanLines = lines.filter(Boolean);
    const maxLineChars = cleanLines.reduce((m, l) => Math.max(m, Array.from(l).length), 1);
    const idealCharsAtFullSize = portrait ? 15.5 : 24;
    const fontScale = Math.max(0.5, Math.min(1, idealCharsAtFullSize / maxLineChars));
    return { lines: cleanLines, fontScale, compacted: true };
}

export type DramaSubtitleLayout = {
    lines: string[];
    fontScale: number;
    fontSizePx: number;
    stepPx: number;
    bottomY: number; // 最后一行基线所在 Y（从画布顶部算）
    borderW: number;
};

// 预览与导出共用的确定性字幕布局（短边基准字号、88% 宽上限、底对齐行距压缩）：
// 预览端用目标画布分辨率算出本布局后按「实际渲染视频宽 / 画布宽」等比缩放，横屏/竖屏/长字幕的字号、行距、位置都与导出严格一致。
export function computeDramaSubtitleLayout(text: string, width: number, height: number): DramaSubtitleLayout {
    const portrait = height > width;
    const { lines, fontScale } = prepareSubtitleLines(text, portrait, 6);
    const shortEdge = Math.min(width, height);
    if (!lines.length || width <= 0 || height <= 0) {
        return { lines, fontScale, fontSizePx: 0, stepPx: 0, bottomY: 0, borderW: 0 };
    }
    let fontSize = Math.max(22, Math.round(shortEdge * 0.056 * fontScale));
    // 与 wrap 字数上限兼容的确定性字宽估算（CJK/全角标点 1em、半角字符 0.55em），保证预览无 canvas ctx 时与导出同一结果
    const estLineWidth = (s: string) => {
        let w = 0;
        for (const ch of s) {
            const code = ch.codePointAt(0) || 0;
            w += code > 0x2e7f ? fontSize : fontSize * 0.55;
        }
        return w;
    };
    const widest = lines.reduce((m, l) => Math.max(m, estLineWidth(l)), 0);
    if (widest > width * 0.88) {
        fontSize = Math.max(14, Math.floor((fontSize * (width * 0.88)) / widest));
    }
    const lineStep = Math.round(fontSize * 1.28);
    const bottomY = Math.round(height * (portrait ? 0.8 : 0.88));
    const minTopY = Math.round(height * 0.18);
    const maxAllowedStep = lines.length > 1 ? Math.max(Math.round(fontSize * 0.95), Math.floor((bottomY - minTopY) / (lines.length - 1))) : lineStep;
    const stepPx = Math.min(lineStep, maxAllowedStep);
    const borderW = Math.max(3, Math.round(shortEdge * 0.009 * fontScale));
    return { lines, fontScale, fontSizePx: fontSize, stepPx, bottomY, borderW };
}

function drawSubtitlesOnCanvas(ctx: CanvasRenderingContext2D, width: number, height: number, text: string) {
    const layout = computeDramaSubtitleLayout(text, width, height);
    if (!layout.lines.length) return;
    const fontFamily = '"PingFang SC", "Microsoft YaHei", "Noto Sans CJK SC", "Hiragino Sans GB", sans-serif';

    ctx.save();
    ctx.font = `700 ${layout.fontSizePx}px ${fontFamily}`;
    ctx.textAlign = "center";
    ctx.textBaseline = "bottom";
    ctx.lineJoin = "round";
    ctx.lineWidth = layout.borderW;
    ctx.strokeStyle = "rgba(0, 0, 0, 0.92)";
    ctx.fillStyle = "#ffffff";
    ctx.shadowColor = "rgba(0, 0, 0, 0.45)";
    ctx.shadowBlur = 6;
    ctx.shadowOffsetX = 0;
    ctx.shadowOffsetY = 2;

    // 底对齐排版：最后一行固定落在安全线 bottomY，其余行向上均匀堆叠，行数变化时底部不跳位
    for (let i = 0; i < layout.lines.length; i++) {
        const y = layout.bottomY - (layout.lines.length - 1 - i) * layout.stepPx;
        ctx.strokeText(layout.lines[i], width / 2, y);
        ctx.fillText(layout.lines[i], width / 2, y);
    }
    ctx.restore();
}

export type ComposeTimelineLayer = {
    clipIndex: number;
    localSec: number;
    alpha: number;
};

export type ComposeTimelineFrame = {
    index: number;
    globalSec: number;
    layers: ComposeTimelineLayer[];
    subtitleClipIndex: number;
    subtitleLocalSec: number;
};

export type ComposeTimelinePlan = {
    fps: number;
    frameDur: number;
    durationSec: number;
    starts: number[];
    durations: number[];
    overlaps: number[];
    frames: ComposeTimelineFrame[];
    lastFrameForClip: number[];
};

// 纯函数生成成片帧级时间轴：cut 为严格零间隙硬切；fade 为相邻镜头首尾重叠交叉叠化（(1-p)*A + p*B），绝不插黑闪帧。
export function planComposeTimeline(durations: number[], transition?: string, fps = 30, canOverlap?: boolean[]): ComposeTimelinePlan {
    const n = durations.length;
    const safeFps = Number.isFinite(fps) && fps > 0 ? fps : 30;
    const frameDur = 1 / safeFps;
    const cleanDurations = durations.map((d) => (Number.isFinite(d) && d > 0 ? d : 0.25));
    const useCross = transition === "fade" && n > 1;
    const overlaps: number[] = cleanDurations.map((_, i) => {
        if (i === 0 || !useCross || canOverlap?.[i] === false) return 0;
        const ov = Math.min(0.35, cleanDurations[i] / 4, cleanDurations[i - 1] / 4);
        return Math.round(ov * 10000) / 10000;
    });
    const starts: number[] = [];
    let cursor = 0;
    for (let i = 0; i < n; i++) {
        if (i > 0) cursor -= overlaps[i];
        starts.push(Math.round(cursor * 10000) / 10000);
        cursor += cleanDurations[i];
    }
    const rawTotal = n > 0 ? starts[n - 1] + cleanDurations[n - 1] : 0;
    const totalFrames = Math.max(1, Math.round(rawTotal / frameDur));
    const durationSec = Math.round(totalFrames * frameDur * 10000) / 10000;
    const frames: ComposeTimelineFrame[] = [];
    const lastFrameForClip = cleanDurations.map(() => -1);

    for (let k = 0; k < totalFrames; k++) {
        const g = Math.round(k * frameDur * 10000) / 10000;
        const active: number[] = [];
        for (let i = 0; i < n; i++) {
            if (g >= starts[i] - 1e-6 && g < starts[i] + cleanDurations[i] - 1e-6) active.push(i);
        }
        if (!active.length) {
            let fallback = 0;
            for (let i = 0; i < n; i++) {
                if (starts[i] <= g + 1e-6) fallback = i;
            }
            active.push(fallback);
        }
        let layers: ComposeTimelineLayer[];
        let subtitleClipIndex = active[active.length - 1];
        if (active.length >= 2) {
            const a = active[0];
            const b = active[active.length - 1];
            const overlapWindow = Math.max(1e-4, starts[a] + cleanDurations[a] - starts[b]);
            const p = Math.min(1, Math.max(0, (g - starts[b]) / overlapWindow));
            layers = [
                { clipIndex: a, localSec: Math.min(cleanDurations[a], Math.max(0, g - starts[a])), alpha: 1 },
                { clipIndex: b, localSec: Math.min(cleanDurations[b], Math.max(0, g - starts[b])), alpha: Math.round(p * 1000) / 1000 },
            ];
            subtitleClipIndex = p < 0.5 ? a : b;
        } else {
            const i = active[0];
            layers = [{ clipIndex: i, localSec: Math.min(cleanDurations[i], Math.max(0, g - starts[i])), alpha: 1 }];
        }
        const subtitleLocalSec = Math.min(cleanDurations[subtitleClipIndex], Math.max(0, g - starts[subtitleClipIndex]));
        for (const layer of layers) lastFrameForClip[layer.clipIndex] = k;
        frames.push({ index: k, globalSec: k * frameDur, layers, subtitleClipIndex, subtitleLocalSec });
    }
    return { fps: safeFps, frameDur, durationSec, starts, durations: cleanDurations, overlaps, frames, lastFrameForClip };
}

type ScheduledAudioSegment = {
    buffer: AudioBuffer;
    startSec: number;
    offsetSec: number;
    durationSec: number;
    volume: number;
};

// 跨所有声道计算片段平均 RMS 功率（只读左声道会低估或误判立体声相位抵消素材）。
export function computeSegmentsRms(segments: ScheduledAudioSegment[]): number {
    let sumSq = 0;
    let totalSamples = 0;
    for (const seg of segments) {
        const chCount = seg.buffer.numberOfChannels || 1;
        const startIdx = Math.max(0, Math.floor(seg.offsetSec * seg.buffer.sampleRate));
        const chLen = seg.buffer.getChannelData(0).length;
        const endIdx = Math.min(chLen, startIdx + Math.floor(seg.durationSec * seg.buffer.sampleRate));
        if (endIdx <= startIdx) continue;
        const step = Math.max(1, Math.floor((endIdx - startIdx) / 3000));
        for (let ch = 0; ch < chCount; ch++) {
            const data = seg.buffer.getChannelData(ch);
            for (let i = startIdx; i < endIdx; i += step) {
                const v = data[i];
                sumSq += v * v;
                totalSamples++;
            }
        }
    }
    if (!totalSamples) return 0;
    const rms = Math.sqrt(sumSq / totalSamples);
    return Number.isFinite(rms) ? rms : 0;
}

export function computeSegmentsRmsGain(segments: ScheduledAudioSegment[], targetRms = 0.16, minGain = 0.5, maxGain = 3.5): number {
    const rms = computeSegmentsRms(segments);
    if (rms < 0.004) return 1.0;
    return Math.min(maxGain, Math.max(minGain, targetRms / rms));
}

export type SpeechLevelStats = {
    gatedRms: number;
    peak: number;
};

// 按 20ms 窗 RMS 的 85 分位测「有效发音音节电平」（排除句间停顿与头尾静音干扰），并统计峰值余量。
export function computeSpeechLevel(buffer: AudioBuffer, offsetSec: number, durationSec: number): SpeechLevelStats {
    const sr = buffer.sampleRate || 44100;
    const chCount = Math.max(1, buffer.numberOfChannels || 1);
    const len = buffer.getChannelData(0).length;
    const startIdx = Math.max(0, Math.min(len, Math.floor(offsetSec * sr)));
    const endIdx = Math.max(startIdx, Math.min(len, startIdx + Math.floor(durationSec * sr)));
    if (endIdx <= startIdx) return { gatedRms: 0, peak: 0 };
    const win = Math.max(1, Math.floor(sr * 0.02));
    const winRms: number[] = [];
    let peak = 0;
    const chans: Float32Array[] = [];
    for (let ch = 0; ch < chCount; ch++) chans.push(buffer.getChannelData(ch));
    for (let w = startIdx; w < endIdx; w += win) {
        const wEnd = Math.min(endIdx, w + win);
        let sumSq = 0;
        for (let i = w; i < wEnd; i++) {
            for (let ch = 0; ch < chCount; ch++) {
                const v = chans[ch][i] || 0;
                const av = Math.abs(v);
                if (av > peak) peak = av;
                sumSq += v * v;
            }
        }
        const count = (wEnd - w) * chCount;
        if (count > 0) winRms.push(Math.sqrt(sumSq / count));
    }
    winRms.sort((x, y) => x - y);
    const gatedRms = winRms.length ? winRms[Math.min(winRms.length - 1, Math.floor(winRms.length * 0.85))] : 0;
    return { gatedRms, peak };
}

// 门控响度对齐（非倒挂的半对数压缩）：把各镜头有效音节 RMS 向参考电平 targetRms 拉近 45%（指数 0.45），线性增益夹在 [0.5, 1.9]。
// 数学性质：对任意 A > B 的两段电平（peakCap 不触发削波时），输出对数差为 0.55 × 原始对数差——只收窄响度差、永不把「小声耳语」推得比「大声怒吼」还响，
// 也不会把气声底噪放大 20 倍。峰值余量上限防止 boost 后削波；预览 <audio> GainNode 与导出混音共用同一函数。
export function computeVoiceLevelGain(stats: SpeechLevelStats, targetRms = 0.075): number {
    if (!Number.isFinite(stats.gatedRms) || stats.gatedRms < 0.0015) return 1.0;
    const ratio = targetRms / stats.gatedRms;
    const compressed = Math.pow(ratio, 0.45);
    const rawGain = Math.max(0.5, Math.min(1.9, compressed));
    if (stats.peak > 0) {
        const peakCap = Math.max(0.15, 0.85 / stats.peak);
        return Math.min(rawGain, peakCap);
    }
    return rawGain;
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

type OpenedVideoClip = {
    input: Input;
    iter: AsyncGenerator<{ canvas: HTMLCanvasElement | OffscreenCanvas } | null, void, unknown>;
};

export async function composeVideosInBrowser(options: BrowserComposeOptions): Promise<BrowserComposeResult> {
    if (!isBrowserMp4ComposeSupported()) {
        throw new Error("当前浏览器不支持 WebCodecs 硬件编码，请使用最新版 Chrome、Edge 或 Safari 16.4+");
    }
    if (!options.clips.length) {
        throw new Error("没有可合成的视频分镜");
    }

    const warnings: string[] = [];
    const { width, height } = resolveComposeOutputSize(options.aspectRatio || "9:16", options.resolution || "720p");
    let compactedSubtitles = 0;
    for (const clip of options.clips) {
        for (const sub of clip.subtitles || []) {
            if (sub.text && prepareSubtitleLines(sub.text, height > width, 6).compacted) compactedSubtitles++;
        }
    }
    if (compactedSubtitles > 0) {
        warnings.push(`${compactedSubtitles} 条手动字幕偏长（默认排版超过 6 行），导出时已均衡合并为 6 行内并保持可读字号完整显示；建议在「分镜字幕」里拆成多条分时字幕更利于观众跟读`);
    }
    const fps = options.fps || 30;
    const transition = options.transition === "fade" ? "fade" : "cut";
    const totalClips = options.clips.length;
    const report = (percent: number, message: string) => options.onProgress?.({ percent: Math.min(99, Math.max(0, Math.round(percent))), message });

    // 先探明各镜头素材真实时长与有效裁切区间，据此规划叠化/硬切时间轴
    const trimRanges: { trimStart: number; trimEnd: number; clipDur: number }[] = [];
    for (let i = 0; i < totalClips; i++) {
        throwIfAborted(options.signal);
        const clip = options.clips[i];
        const clipLabel = clip.title || `第 ${i + 1} 镜`;
        report((i / totalClips) * 8, `正在读取 ${clipLabel} 素材信息...`);
        const videoBlob = await fetchMediaBlob(clip.videoUrl, options.signal);
        const probe = new Input({ formats: ALL_FORMATS, source: new BlobSource(videoBlob) });
        const vTrack = await probe.getPrimaryVideoTrack();
        if (!vTrack) {
            probe.dispose();
            throw new Error(`${clipLabel} 缺少有效视频轨`);
        }
        const rawDuration = await vTrack.computeDuration();
        probe.dispose();
        if (!Number.isFinite(rawDuration) || rawDuration <= 0.1) throw new Error(`${clipLabel} 时长无效`);
        const trimStart = clip.trimStartSec && clip.trimStartSec > 0 ? Math.min(clip.trimStartSec, Math.max(0, rawDuration - 0.3)) : 0;
        const trimEnd = clip.trimEndSec && clip.trimEndSec > trimStart + 0.25 ? Math.min(clip.trimEndSec, rawDuration) : rawDuration;
        const clipDur = Math.max(0.25, trimEnd - trimStart);
        trimRanges.push({ trimStart, trimEnd, clipDur });
    }

    const plan = planComposeTimeline(
        trimRanges.map((r) => r.clipDur),
        transition,
        fps,
        options.canOverlap,
    );

    const format = new Mp4OutputFormat({ fastStart: "in-memory" });
    const videoCodec = await getFirstEncodableVideoCodec(format.getSupportedVideoCodecs(), { width, height });
    if (!videoCodec) {
        throw new Error("当前设备不支持浏览器端 MP4 视频编码");
    }
    const audioCodec = await getFirstEncodableAudioCodec(format.getSupportedAudioCodecs(), { numberOfChannels: 2, sampleRate: 44100 });
    if (!audioCodec && options.clips.some((clip) => clip.voiceUrl || clip.requireDialogue)) throw new Error("浏览器不支持音轨编码，无法导出带对白的视频");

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
    if (audioCodec) {
        audioSource = new AudioBufferSource({ codec: audioCodec, quality: QUALITY_MEDIUM });
        output.addAudioTrack(audioSource);
    }

    await output.start();

    // 环境音/原生发声挂 clipGain（负责叠化等功率交叉淡变与首尾防爆音微淡变）；
    // 独立 TTS 配音轨不挂 clipGain，避免叠化 0.35s 余弦尾包络把最后 0.15s 余量里的末音节压低吃掉，直连 limiter 只做 6ms 去爆音微包络。
    type ClipAudioBucket = { segments: ScheduledAudioSegment[]; crossIn: number; crossOut: number };
    const audioBuckets: ClipAudioBucket[] = options.clips.map((_, i) => ({
        segments: [],
        crossIn: plan.overlaps[i] || 0,
        crossOut: i < totalClips - 1 ? plan.overlaps[i + 1] || 0 : 0,
    }));
    const ttsBuffers = new Map<number, { buffer: AudioBuffer; volume: number }>();
    const openClips = new Map<number, OpenedVideoClip>();
    let globalCursorSec = plan.durationSec;

    const closeClip = (idx: number) => {
        const entry = openClips.get(idx);
        if (entry) {
            entry.input.dispose();
            openClips.delete(idx);
        }
    };
    const closeAllClips = () => {
        for (const idx of Array.from(openClips.keys())) closeClip(idx);
    };

    const openClipForEncoding = async (i: number): Promise<OpenedVideoClip> => {
        const existing = openClips.get(i);
        if (existing) return existing;
        const clip = options.clips[i];
        const clipLabel = clip.title || `第 ${i + 1} 镜`;
        const range = trimRanges[i];
        report(8 + (i / totalClips) * 10, `正在准备 ${clipLabel} 画面与声音...`);
        const videoBlob = await fetchMediaBlob(clip.videoUrl, options.signal);
        throwIfAborted(options.signal);
        const input = new Input({ formats: ALL_FORMATS, source: new BlobSource(videoBlob) });
        try {
            const videoTrack = await input.getPrimaryVideoTrack();
            if (!videoTrack) throw new Error(`${clipLabel} 缺少有效视频轨`);
            const { trimStart, trimEnd, clipDur } = range;
            const clipGlobalStart = plan.starts[i];

            // 原声轨：跨声道 RMS 归一；有独立 TTS 配音时压作低音量环境底轨
            if (audioSource && !clip.muteOriginal) {
                const audioTrack = await input.getPrimaryAudioTrack();
                if (!audioTrack && clip.requireDialogue && !clip.voiceUrl) throw new Error(`${clipLabel} 缺少对白音轨`);
                if (audioTrack) {
                    const audioSink = new AudioBufferSink(audioTrack);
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
                                startSec: clipGlobalStart + targetStart,
                                offsetSec: offset,
                                durationSec: maxAvail,
                                volume: clip.voiceUrl ? 0.28 : 1.0,
                            });
                        }
                    }
                    if (!clipSegments.length && clip.requireDialogue && !clip.voiceUrl) throw new Error(`${clipLabel} 对白音轨读取失败`);
                    if (clipSegments.length > 0) {
                        let nativeGain = 1.0;
                        if (clip.requireDialogue && !clip.voiceUrl) {
                            let combinedPeak = 0;
                            let weightedRms = 0;
                            let durSum = 0;
                            for (const seg of clipSegments) {
                                const st = computeSpeechLevel(seg.buffer, seg.offsetSec, seg.durationSec);
                                if (st.peak > combinedPeak) combinedPeak = st.peak;
                                weightedRms += st.gatedRms * seg.durationSec;
                                durSum += seg.durationSec;
                            }
                            const meanGated = durSum > 0 ? weightedRms / durSum : 0;
                            if (combinedPeak < 0.012 || meanGated < 0.0015) {
                                throw new Error(`${clipLabel} 原片人声响度接近静音，请重新拍摄或生成配音后再导出`);
                            }
                            nativeGain = computeVoiceLevelGain({ gatedRms: meanGated, peak: combinedPeak });
                        } else if (clip.voiceUrl) {
                            nativeGain = 0.28;
                        }
                        for (const seg of clipSegments) {
                            seg.volume = nativeGain;
                            audioBuckets[i].segments.push(seg);
                        }
                    }
                }
            }

            // 独立 TTS 配音：也做响度归一，避免角色之间声音忽大忽小
            if (audioSource && clip.voiceUrl) {
                const voiceBlob = await fetchMediaBlob(clip.voiceUrl, options.signal);
                const voiceBuf = await decodeAudioBlob(voiceBlob);
                if (!voiceBuf) throw new Error(`${clipLabel} 的配音解码失败，已停止导出`);
                const relative = (clip.voiceStartSec ?? 0) - trimStart;
                const delay = Math.max(0, relative);
                const offset = Math.max(0, -relative);
                const duration = Math.min(voiceBuf.duration - offset, clipDur - delay);
                if (duration <= 0) throw new Error(`${clipLabel} 的配音不在裁切区间内`);
                const vLevel = computeSpeechLevel(voiceBuf, offset, duration);
                if (clip.requireDialogue && (vLevel.peak < 0.012 || vLevel.gatedRms < 0.0015)) {
                    throw new Error(`${clipLabel} 的配音文件接近无声，请重新生成配音`);
                }
                ttsBuffers.set(i, { buffer: voiceBuf, volume: computeVoiceLevelGain(vLevel) });
            }

            const sink = new CanvasSink(videoTrack, { width, height, fit: "cover", poolSize: 2 });
            // 收集该镜头在所有帧（含叠化重叠帧）中按播放顺序需要的源时间戳
            const sourceTimes: number[] = [];
            for (const frame of plan.frames) {
                for (const layer of frame.layers) {
                    if (layer.clipIndex !== i) continue;
                    sourceTimes.push(Math.min(trimEnd - 0.001, trimStart + layer.localSec));
                }
            }
            const iter = sink.canvasesAtTimestamps(sourceTimes)[Symbol.asyncIterator]() as OpenedVideoClip["iter"];
            const opened: OpenedVideoClip = { input, iter };
            openClips.set(i, opened);
            return opened;
        } catch (err) {
            input.dispose();
            throw err;
        }
    };

    try {
        for (const frame of plan.frames) {
            throwIfAborted(options.signal);
            const firstActive = frame.layers[0].clipIndex;
            // 关闭已完成使用的镜头，确保解码器并发数不超过 2 个
            for (const openIdx of Array.from(openClips.keys())) {
                if (plan.lastFrameForClip[openIdx] < frame.index) closeClip(openIdx);
            }
            for (const layer of frame.layers) {
                if (!openClips.has(layer.clipIndex)) await openClipForEncoding(layer.clipIndex);
            }

            ctx.globalAlpha = 1;
            ctx.fillStyle = "#000000";
            ctx.fillRect(0, 0, width, height);
            for (const layer of frame.layers) {
                const opened = openClips.get(layer.clipIndex);
                if (!opened) throw new Error(`第 ${layer.clipIndex + 1} 镜画面初始化失败`);
                const nextVal = await opened.iter.next();
                if (nextVal.done || !nextVal.value) {
                    throw new Error(`${options.clips[layer.clipIndex].title || `第 ${layer.clipIndex + 1} 镜`} 有画面未能解码，已停止导出`);
                }
                ctx.globalAlpha = layer.alpha;
                ctx.drawImage(nextVal.value.canvas, 0, 0, width, height);
            }
            ctx.globalAlpha = 1;

            const subClip = options.clips[frame.subtitleClipIndex];
            if (subClip) {
                const localSourceSec = trimRanges[frame.subtitleClipIndex].trimStart + frame.subtitleLocalSec;
                const text = subtitleAtTime(subClip.subtitles, localSourceSec);
                if (text) drawSubtitlesOnCanvas(ctx, width, height, text);
            }

            await videoSource.add(frame.globalSec, plan.frameDur);
            if (frame.index % 10 === 0 || frame.index === plan.frames.length - 1) {
                const pct = 12 + (frame.index / Math.max(1, plan.frames.length - 1)) * 70;
                report(pct, `正在本地硬件编码画面（${Math.min(totalClips, firstActive + 1)}/${totalClips}）...`);
            }
        }
        closeAllClips();

        // 混音（原声归一 + TTS 配音归一 + 叠化交叉淡变 + 压限防爆音 + BGM 避让）
        if (audioSource && globalCursorSec > 0.05) {
            throwIfAborted(options.signal);
            report(86, "正在本地混音配音与背景音乐...");
            const sampleRate = 44100;
            const totalSamples = Math.max(1, Math.ceil(globalCursorSec * sampleRate));
            const offlineCtx = new OfflineAudioContext(2, totalSamples, sampleRate);
            const limiter = offlineCtx.createDynamicsCompressor();
            limiter.threshold.setValueAtTime(-4, 0);
            limiter.knee.setValueAtTime(0, 0);
            limiter.ratio.setValueAtTime(20, 0);
            limiter.attack.setValueAtTime(0.001, 0);
            limiter.release.setValueAtTime(0.1, 0);
            // WaveShaper tanh 硬顶：输入被限制在 [-1, 1]，输出严格不超过 ±0.95（-0.44 dBFS），物理杜绝超 0dBFS 削波
            const ceiling = offlineCtx.createWaveShaper();
            const curve = new Float32Array(4096);
            const norm = Math.tanh(1.15);
            for (let i = 0; i < curve.length; i++) {
                const x = (i / (curve.length - 1)) * 2 - 1;
                curve[i] = (Math.tanh(1.15 * x) / norm) * 0.95;
            }
            ceiling.curve = curve;
            ceiling.oversample = "2x";
            limiter.connect(ceiling);
            ceiling.connect(offlineCtx.destination);

            audioBuckets.forEach((bucket, i) => {
                if (!bucket.segments.length) return;
                const clipStart = plan.starts[i];
                const clipEnd = Math.min(globalCursorSec, clipStart + plan.durations[i]);
                const clipGain = offlineCtx.createGain();
                const micro = 0.012;
                const clipSpan = Math.max(0.05, clipEnd - clipStart);
                const crossIn = Math.min(bucket.crossIn, clipSpan * 0.45);
                const crossOut = Math.min(bucket.crossOut, clipSpan * 0.45);

                // 等功率 sin/cos 包络：重叠区两路功率之和守恒，消除线性淡变在重叠中点的 -3dB 凹陷
                const envPts: { t: number; v: number }[] = [];
                if (crossIn > 0.005) {
                    for (let k = 0; k <= 16; k++) {
                        const p = k / 16;
                        envPts.push({ t: clipStart + crossIn * p, v: Math.max(0.0001, Math.sin(p * Math.PI * 0.5)) });
                    }
                } else {
                    envPts.push({ t: clipStart, v: 1 });
                }
                const fadeOutStart = crossOut > 0.005 ? Math.max(clipStart + crossIn, clipEnd - crossOut) : Math.max(clipStart, clipEnd - micro);
                const fadeOutEnd = crossOut > 0.005 ? clipEnd : Math.max(fadeOutStart, clipEnd);
                envPts.push({ t: fadeOutStart, v: 1 });
                if (fadeOutEnd > fadeOutStart) {
                    for (let k = 1; k <= 16; k++) {
                        const p = k / 16;
                        envPts.push({ t: fadeOutStart + (fadeOutEnd - fadeOutStart) * p, v: Math.max(0.0001, Math.cos(p * Math.PI * 0.5)) });
                    }
                } else {
                    envPts.push({ t: clipEnd, v: 0.0001 });
                }
                const cleanedPts: { t: number; v: number }[] = [];
                for (const pt of envPts) {
                    const t = Math.min(clipEnd, Math.max(clipStart, Math.round(pt.t * 100000) / 100000));
                    const last = cleanedPts[cleanedPts.length - 1];
                    if (last && t <= last.t) {
                        last.v = pt.v;
                        continue;
                    }
                    cleanedPts.push({ t, v: pt.v });
                }
                clipGain.gain.setValueAtTime(cleanedPts[0].v, cleanedPts[0].t);
                for (let k = 1; k < cleanedPts.length; k++) {
                    clipGain.gain.linearRampToValueAtTime(cleanedPts[k].v, cleanedPts[k].t);
                }
                clipGain.connect(limiter);

                for (const seg of bucket.segments) {
                    if (seg.startSec >= globalCursorSec) continue;
                    const srcNode = offlineCtx.createBufferSource();
                    srcNode.buffer = seg.buffer;
                    const gainNode = offlineCtx.createGain();
                    gainNode.gain.setValueAtTime(seg.volume, Math.max(0, seg.startSec));
                    srcNode.connect(gainNode);
                    gainNode.connect(clipGain);
                    const playDur = Math.min(seg.durationSec, Math.max(0, globalCursorSec - seg.startSec));
                    if (playDur > 0.005) srcNode.start(Math.max(0, seg.startSec), seg.offsetSec, playDur);
                }
            });

            // 独立 TTS 轨直达 limiter：6ms 起止微包络防咔哒，绝不做 0.35s 叠化淡出，护住台词尾字。
            // 发声区间用与预览 planDramaVoiceIntervals 相同的裁决器预排程，确保重叠边界下预览与导出播放完全一致的源缓冲区间。
            const scheduleItems = options.clips.map((c, idx) => ({
                voiceUrl: ttsBuffers.has(idx) ? c.voiceUrl : undefined,
                trimStart: trimRanges[idx].trimStart,
                globalStart: plan.starts[idx],
                duration: trimRanges[idx].clipDur,
                shot: { dialogueStartSec: c.voiceStartSec ?? 0 },
            }));
            const rawVoiceDurByItem = new Map(scheduleItems.map((it, idx) => [it, ttsBuffers.get(idx)?.buffer.duration ?? 0]));
            const voicePieces = computeDramaVoiceSchedule(scheduleItems, (it) => rawVoiceDurByItem.get(it) ?? 0);
            for (const piece of voicePieces) {
                const meta = ttsBuffers.get(piece.index);
                if (!meta) continue;
                const startT = Math.max(0, piece.startGlobal);
                const endT = Math.min(globalCursorSec, piece.endGlobal);
                if (endT <= startT) continue;
                const micro = Math.min(0.006, (endT - startT) / 3);
                const srcNode = offlineCtx.createBufferSource();
                srcNode.buffer = meta.buffer;
                const gainNode = offlineCtx.createGain();
                gainNode.gain.setValueAtTime(0, startT);
                gainNode.gain.linearRampToValueAtTime(meta.volume, startT + micro);
                gainNode.gain.setValueAtTime(meta.volume, endT - micro);
                gainNode.gain.linearRampToValueAtTime(0, endT);
                srcNode.connect(gainNode);
                gainNode.connect(limiter);
                srcNode.start(startT, piece.offsetSec, endT - startT);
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
                        // 叠化后镜头时间轴有重叠，按真实 starts 重新计算人声避让区间，保持预览与导出一致
                        const duckIntervals: DramaBgmDuckInterval[] = options.clips.some((c) => c.subtitles?.length || c.dialogue)
                            ? buildDramaBgmDuckIntervals(
                                  options.clips.map((c, i) => ({
                                      startSec: plan.starts[i],
                                      endSec: plan.starts[i] + plan.durations[i],
                                      trimStartSec: trimRanges[i].trimStart,
                                      dialogueStartSec: c.voiceStartSec ?? 0,
                                      dialogue: c.dialogue,
                                      subtitles: c.subtitles,
                                      voiceDurationSec: c.voiceDurationSec,
                                  })),
                              )
                            : options.bgmDuckIntervals || [];
                        const schedule = buildDramaBgmGainSchedule(duckIntervals, globalCursorSec);
                        schedule.forEach((point, idx) => {
                            if (idx === 0) duckGain.gain.setValueAtTime(point.value, point.time);
                            else duckGain.gain.linearRampToValueAtTime(point.value, point.time);
                        });
                        srcNode.connect(gainNode);
                        gainNode.connect(duckGain);
                        duckGain.connect(limiter);
                        srcNode.start(0, 0, globalCursorSec);
                    } else {
                        warnings.push("背景音乐解码结果为空，本次导出未混入背景音乐");
                    }
                } catch (bgmErr) {
                    if (options.signal?.aborted) throw bgmErr;
                    warnings.push("背景音乐文件加载或解码失败，本次导出未混入背景音乐");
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
            warnings,
        };
    } catch (err) {
        closeAllClips();
        await output.cancel().catch(() => undefined);
        throw err;
    }
}
