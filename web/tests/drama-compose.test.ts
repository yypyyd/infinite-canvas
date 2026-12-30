import { describe, expect, test } from "bun:test";

import { composeVideosInBrowser, computeDramaSubtitleLayout, computeSegmentsRms, computeSegmentsRmsGain, computeVoiceLevelGain, planComposeTimeline, subtitleAtTime, wrapSubtitleLines } from "../src/lib/browser-video-compose";
import { computeDramaVoiceSchedule, planDramaVoiceIntervals } from "../src/lib/drama-preview-sync";

describe("drama compose timeline", () => {
    test("cut transition has zero overlap and single full-alpha layer on every frame", () => {
        const plan = planComposeTimeline([4.8, 6.0, 3.2], "cut", 30);
        expect(plan.starts).toEqual([0, 4.8, 10.8]);
        expect(plan.overlaps).toEqual([0, 0, 0]);
        expect(plan.durationSec).toBeCloseTo(14, 4);
        for (const f of plan.frames) {
            expect(f.layers.length).toBe(1);
            expect(f.layers[0].alpha).toBe(1);
            expect(f.layers[0].localSec).toBeGreaterThanOrEqual(0);
            expect(f.layers[0].localSec).toBeLessThanOrEqual(plan.durations[f.layers[0].clipIndex]);
            expect(f.subtitleClipIndex).toBe(f.layers[0].clipIndex);
        }
        expect(plan.lastFrameForClip).toEqual([143, 323, plan.frames.length - 1]);
    });

    test("fade transition is true cross-dissolve without black frames or stacked subtitles", () => {
        const plan = planComposeTimeline([4.8, 6.0, 3.2], "fade", 30);
        expect(plan.overlaps).toEqual([0, 0.35, 0.35]);
        expect(plan.starts).toEqual([0, 4.45, 10.1]);
        // 重叠区从总时长里扣除，不是额外插黑场
        expect(plan.durationSec).toBeCloseTo(13.3, 2);
        expect(plan.durationSec).toBeLessThan(14);

        let twoLayerCount = 0;
        for (const f of plan.frames) {
            expect(f.layers.length).toBeLessThanOrEqual(2);
            expect(f.layers.some((l) => l.clipIndex === f.subtitleClipIndex)).toBe(true);
            if (f.layers.length === 2) {
                twoLayerCount++;
                // 底层 alpha=1，顶层 alpha 从 0 单调升到 1 -> (1-p)*A + p*B
                expect(f.layers[0].alpha).toBe(1);
                expect(f.layers[1].alpha).toBeGreaterThanOrEqual(0);
                expect(f.layers[1].alpha).toBeLessThanOrEqual(1);
                expect(f.layers[0].localSec).toBeLessThanOrEqual(plan.durations[f.layers[0].clipIndex]);
                expect(f.layers[1].localSec).toBeGreaterThanOrEqual(0);
            }
        }
        expect(twoLayerCount).toBeGreaterThan(15);
        // 重叠区字幕切换点只在主导方切换时发生一次，不整段同时显示两条
        const overlapFrames = plan.frames.filter((f) => f.layers.length === 2 && f.layers[0].clipIndex === 0 && f.layers[1].clipIndex === 1);
        const firstB = overlapFrames.findIndex((f) => f.subtitleClipIndex === 1);
        expect(firstB).toBeGreaterThan(0);
        for (let i = firstB; i < overlapFrames.length; i++) {
            expect(overlapFrames[i].subtitleClipIndex).toBe(1);
        }
    });

    test("short shots cap cross-dissolve to 25% of shot duration", () => {
        const plan = planComposeTimeline([0.8, 0.8], "fade", 30);
        expect(plan.overlaps[1]).toBeCloseTo(0.2, 4);
        expect(plan.durationSec).toBeCloseTo(1.4, 1);
        for (const f of plan.frames) {
            for (const layer of f.layers) {
                expect(layer.alpha).toBeGreaterThanOrEqual(0);
                expect(layer.alpha).toBeLessThanOrEqual(1);
            }
        }
    });

    test("wrapSubtitleLines never drops characters or lines and avoids leading punctuation", () => {
        const long = "诸位且听我说，这一场外门秋试并非儿戏！胜负自有公断，若是再敢喧哗扰乱擂台秩序，便按门规逐出山门，绝不留情！都听清楚了吗？";
        const lines = wrapSubtitleLines(long, true);
        expect(lines.length).toBeGreaterThanOrEqual(4);
        expect(lines.join("")).toBe(long);
        for (const line of lines) {
            expect(line.length).toBeLessThanOrEqual(17);
            expect(/^[，。！？、,.!?；;：:]/.test(line)).toBe(false);
        }
        // 短尾行不会出现 1~3 字孤行（整段末行）
        expect(Array.from(lines[lines.length - 1]).length).toBeGreaterThanOrEqual(4);
    });

    test("subtitleAtTime picks newest overlapping cue without concatenating", () => {
        const cues = [
            { text: "第一句", startSec: 1, endSec: 3 },
            { text: "第二句", startSec: 2, endSec: 4 },
        ];
        expect(subtitleAtTime(cues, 1.5)).toBe("第一句");
        expect(subtitleAtTime(cues, 2.5)).toBe("第二句");
        expect(subtitleAtTime(cues, 4)).toBe("");
    });

    test("RMS gain accounts for all channels (including anti-phase stereo) and clamps range", () => {
        const l = new Float32Array(16000).fill(0.1);
        const r = new Float32Array(16000).fill(-0.1);
        const fakeBuf = { numberOfChannels: 2, getChannelData: (ch: number) => (ch === 0 ? l : r), duration: 1, sampleRate: 16000 } as unknown as AudioBuffer;
        const segs = [{ buffer: fakeBuf, startSec: 0, offsetSec: 0, durationSec: 1, volume: 1 }];
        expect(computeSegmentsRms(segs)).toBeCloseTo(0.1, 3);
        const gain = computeSegmentsRmsGain(segs, 0.17, 0.5, 3.5);
        expect(gain).toBeGreaterThan(1.5);
        expect(gain).toBeLessThanOrEqual(3.5);
    });
    test("wrapSubtitleLines avoids splitting common disyllabic words and measure phrases within hard width", () => {
        const lines1 = wrapSubtitleLines("第一句不应和第二句叠在一起显示", true);
        expect(lines1.join("")).toBe("第一句不应和第二句叠在一起显示");
        expect(lines1.some((l) => l.endsWith("第二"))).toBe(false);
        for (const l of lines1) expect(Array.from(l).length).toBeLessThanOrEqual(14);

        const long = "第二句覆盖了前一句且完整保留所有长句字数，不会截断第四行以后的内容，也不会把标点放到行首来。";
        const lines2 = wrapSubtitleLines(long, true);
        expect(lines2.join("")).toBe(long);
        expect(lines2.some((l) => l.endsWith("保"))).toBe(false);
        for (const l of lines2) expect(Array.from(l).length).toBeLessThanOrEqual(14);
    });

    test("computeVoiceLevelGain compresses loudness difference monotonically without ever inverting quiet/loud", () => {
        // 专家 A 实测复现：极轻低语 gatedRms=0.012/peak=0.07 vs 暴怒咆哮 gatedRms=0.19/peak=0.96（输入响者比轻者高约 +24dB）
        const quiet = { gatedRms: 0.012, peak: 0.07 };
        const normal = { gatedRms: 0.065, peak: 0.42 };
        const loud = { gatedRms: 0.19, peak: 0.96 };
        const gq = computeVoiceLevelGain(quiet);
        const gn = computeVoiceLevelGain(normal);
        const gl = computeVoiceLevelGain(loud);
        // 任何情况下线性增益都在安全限幅内，绝不出现 20 倍噪底放大
        for (const g of [gq, gn, gl]) {
            expect(g).toBeGreaterThanOrEqual(0.4);
            expect(g).toBeLessThanOrEqual(2.0);
        }
        // 单调非倒挂：安静段乘增益后仍然轻于响段，且差距被收窄（约 2.6 倍压缩后差，但顺序绝对不倒挂）
        const inGapDb = 20 * Math.log10(loud.gatedRms / quiet.gatedRms);
        const outGapDb = 20 * Math.log10((loud.gatedRms * gl) / (quiet.gatedRms * gq));
        expect(outGapDb).toBeGreaterThan(3);
        expect(outGapDb).toBeLessThan(inGapDb);
        // 峰值保护：boost 后峰值绝不超 0.85
        expect(quiet.peak * gq).toBeLessThanOrEqual(0.85);
        expect(loud.peak * gl).toBeLessThanOrEqual(0.85);
        // 退化输入与超低底噪：不放大底噪
        expect(computeVoiceLevelGain({ gatedRms: 0.0005, peak: 0.01 })).toBe(1.0);
        expect(computeVoiceLevelGain({ gatedRms: 0.05, peak: 1.4 })).toBeLessThan(1.0);
    });

    test("wrapSubtitleLines never splits four-character idioms across line breaks", () => {
        const idioms = ["徇私舞弊", "落井下石", "仗势欺人", "背信弃义"];
        for (const idiom of idioms) {
            for (let pad = 9; pad <= 12; pad++) {
                const text = "你竟在这大殿之上狂妄".slice(0, pad) + idiom + "罪不容诛啊";
                for (const portrait of [true, false]) {
                    const lines = wrapSubtitleLines(text, portrait);
                    expect(lines.join("")).toBe(text);
                    expect(lines.some((l) => l.includes(idiom))).toBe(true);
                }
            }
        }
    });
});

describe("global-timeline TTS preview voice planner (aligned with export voiceSeg)", () => {
    const mk = (voiceUrl: string | undefined, trimStart: number, globalStart: number, duration: number, dialogueStartSec: number) => ({
        voiceUrl,
        trimStart,
        globalStart,
        duration,
        shot: { dialogueStartSec },
    });
    test("never plays before startGlobal and pauses in inter-line silence gaps", () => {
        const items = [mk("/a.mp3", 0, 10, 5, 0.8), mk("/b.mp3", 0, 14.6, 5, 0.6)];
        const durs = new Map([
            ["/a.mp3", 3.0],
            ["/b.mp3", 3.0],
        ]);
        const durFor = (it: (typeof items)[number]) => (it.voiceUrl ? durs.get(it.voiceUrl) || 0 : 0);
        // a 全局发声区间 [10.8, 13.8)，b 为 [15.2, 18.2)
        expect(planDramaVoiceIntervals(items, durFor, 10.79)).toBeNull();
        const atStart = planDramaVoiceIntervals(items, durFor, 10.8);
        expect(atStart?.item.voiceUrl).toBe("/a.mp3");
        expect(atStart?.posSec).toBeCloseTo(0, 5);
        expect(planDramaVoiceIntervals(items, durFor, 14.5)).toBeNull();
        expect(planDramaVoiceIntervals(items, durFor, 13.85)).toBeNull();
        expect(planDramaVoiceIntervals(items, durFor, 16.0)?.item.voiceUrl).toBe("/b.mp3");
    });

    test("cross-dissolve overlap does not cut off outgoing tail before next onset; newer onset takes over on real overlap", () => {
        // a 在 [9.95, 15.35) 有 5.4s 配音；b 从 14.6 叠化进入，开口在 15.2（b startGlobal=15.2）
        const items = [mk("/prev.mp3", 0, 9.15, 5.8, 0.8), mk("/next.mp3", 0, 14.6, 5, 0.6)];
        const durs = new Map([
            ["/prev.mp3", 5.4],
            ["/next.mp3", 4.0],
        ]);
        const durFor = (it: (typeof items)[number]) => (it.voiceUrl ? durs.get(it.voiceUrl) || 0 : 0);
        // p=0.5（约 14.775，旧逻辑切给下一镜但下一镜 15.2 才开口 -> 旧逻辑把上一镜尾音提前 0.575s 杀掉）
        const atMid = planDramaVoiceIntervals(items, durFor, 14.775);
        expect(atMid?.item.voiceUrl).toBe("/prev.mp3");
        expect(atMid?.posSec).toBeCloseTo(14.775 - 9.95, 4);
        // 下一镜真正开口后（15.25 > 15.2）较晚开口者接管，避免双声重叠
        expect(planDramaVoiceIntervals(items, durFor, 15.25)?.item.voiceUrl).toBe("/next.mp3");
    });

    test("respects trimStart cutting into TTS buffer via offsetSec", () => {
        // dialogueStartSec=0.4 早于 trimStart=1.2，说明入点裁进了配音中段：offset=0.8、delay=0、startGlobal=globalStart=5
        const items = [mk("/cut.mp3", 1.2, 5, 4.0, 0.4)];
        const durFor = () => 3.0;
        expect(planDramaVoiceIntervals(items, durFor, 4.99)).toBeNull();
        const hit = planDramaVoiceIntervals(items, durFor, 5.5);
        expect(hit?.posSec).toBeCloseTo(0.8 + 0.5, 4);
        // duration = min(3.0 - 0.8, 4.0 - 0) = 2.2 -> endGlobal = 7.2
        expect(planDramaVoiceIntervals(items, durFor, 7.2)).toBeNull();
    });

    test("export computeDramaVoiceSchedule matches preview planDramaVoiceIntervals at every time point (incl. overlaps & trimStart cuts)", () => {
        // 包含：0 秒开口重叠、trimStart 裁进中段（offset>0）、短促插话夹在长句中间后被续播、同 startGlobal 并列
        const items = [
            mk("/a.mp3", 0, 0, 5.0, 0.35), // 全局 [0.35, 4.8]
            mk("/b.mp3", 0, 4.65, 4.5, 0), // 全局 [4.65, 9.15]（与 A 尾部重叠 0.15s）
            mk("/c.mp3", 1.2, 5.0, 5.0, 0.4), // trimStart=1.2 裁进中段 offset=0.8 -> 全局 [5.0, 7.2] 内含 2.2s
            mk("/d.mp3", 0, 5.3, 1.0, 0.05), // 5.35 起的 0.95s 短插话（叠在 C 中段）
            mk("/e.mp3", 1.0, 6.0, 5.0, 0.5), // trimStart=1.0 早于 dialogueStartSec=0.5 -> delay=0, offset=0.5, startGlobal=6.0 与某段重叠
        ];
        const durs = new Map([
            ["/a.mp3", 4.45],
            ["/b.mp3", 4.5],
            ["/c.mp3", 3.0],
            ["/d.mp3", 0.95],
            ["/e.mp3", 3.5],
        ]);
        const durFor = (it: { voiceUrl?: string }) => durs.get(it.voiceUrl || "") || 0;
        const pieces = computeDramaVoiceSchedule(items, durFor);

        // 排程片段彼此互不重叠
        for (let i = 1; i < pieces.length; i++) {
            expect(pieces[i].startGlobal).toBeGreaterThanOrEqual(pieces[i - 1].startGlobal + pieces[i - 1].durationSec - 1e-3);
        }
        // 非重叠 A 段自然完整结束在 4.65（被 B 5? B startGlobal=4.65，A 结束在 min(4.8, 4.65)=4.65）
        const firstPiece = pieces[0];
        expect(firstPiece.index).toBe(0);
        expect(firstPiece.startGlobal).toBeCloseTo(0.35, 3);
        expect(firstPiece.startGlobal + firstPiece.durationSec).toBeCloseTo(4.65, 3);

        // 遍历 0..12s 每 5ms（共 2400 个采样点）：非边界 4ms 邻域内，预览裁决与导出排程命中同一 index 且缓冲偏移完全一致
        const boundaries = new Set<number>();
        for (const p of pieces) {
            boundaries.add(Math.round(p.startGlobal * 1000));
            boundaries.add(Math.round(p.endGlobal * 1000));
        }
        let checked = 0;
        for (let ms = 0; ms <= 12000; ms += 5) {
            let nearBoundary = false;
            for (const b of boundaries) {
                if (Math.abs(b - ms) <= 4) {
                    nearBoundary = true;
                    break;
                }
            }
            if (nearBoundary) continue;
            const g = ms / 1000;
            const preview = planDramaVoiceIntervals(items, durFor, g);
            const piece = pieces.find((p) => g >= p.startGlobal && g < p.endGlobal);
            expect(Boolean(piece)).toBe(Boolean(preview));
            if (preview && piece) {
                expect(piece.index).toBe(items.indexOf(preview.item));
                expect(piece.offsetSec + (g - piece.startGlobal)).toBeCloseTo(preview.posSec, 9);
            }
            checked++;
        }
        expect(checked).toBeGreaterThan(2000);
    });

    test("computeDramaVoiceSchedule is bit-exact with preview at random & exact boundary points", () => {
        let seed = 20261231;
        const rand = () => {
            seed = (seed * 1103515245 + 12345) >>> 0;
            return seed / 4294967296;
        };
        let totalMismatches = 0;
        for (let trial = 0; trial < 60; trial++) {
            const items = Array.from({ length: 7 }, (_, i) => mk(`/r${i}.mp3`, rand() * 2.5, rand() * 40, 3 + rand() * 6, rand() * 1.2));
            const durs = new Map(items.map((it) => [it.voiceUrl, 1 + rand() * 6]));
            const durFor = (it: { voiceUrl?: string }) => durs.get(it.voiceUrl || "") || 0;
            const pieces = computeDramaVoiceSchedule(items, durFor);
            const samples: number[] = [];
            for (let k = 0; k < 2000; k++) samples.push(rand() * 48);
            for (const p of pieces) samples.push(p.startGlobal, p.endGlobal, p.startGlobal - 1e-7, p.endGlobal - 1e-7);
            for (const g of samples) {
                const preview = planDramaVoiceIntervals(items, durFor, g);
                const piece = pieces.find((p) => g >= p.startGlobal && g < p.endGlobal);
                if (Boolean(piece) !== Boolean(preview)) {
                    totalMismatches++;
                    continue;
                }
                if (preview && piece) {
                    if (piece.index !== items.indexOf(preview.item) || Math.abs(piece.offsetSec + (g - piece.startGlobal) - preview.posSec) > 1e-6) {
                        totalMismatches++;
                    }
                }
            }
        }
        expect(totalMismatches).toBe(0);
    });

    test("preview and export subtitle layout share exact font/line spacing ratio for portrait & landscape", () => {
        const texts = ["正常一句短台词。", "他为什么一定要在今天晚上动手，难道就不能再等一等吗？我还没有问清楚当年叔父被逐出师门的真相。", "长".repeat(140) + "。", "极".repeat(230) + "。"];
        for (const [w, h] of [
            [720, 1280],
            [1280, 720],
        ]) {
            const renderedH = 400;
            const renderedW = renderedH * (w / h);
            for (const text of texts) {
                const layout = computeDramaSubtitleLayout(text, w, h);
                expect(layout.fontSizePx).toBeGreaterThan(0);
                // 预览字号（按渲染视频宽等比缩放）与导出在渲染尺寸上的字号必须 1:1
                const previewFontPx = layout.fontSizePx * (renderedW / w);
                const exportFontOnRender = layout.fontSizePx * (renderedH / h);
                expect(previewFontPx / exportFontOnRender).toBeCloseTo(1, 6);
                // 最宽一行估算宽度绝不超过画面宽度 88.5%
                const estWidest = Math.max(...layout.lines.map((l) => [...l].reduce((a, ch) => a + (ch.codePointAt(0)! > 0x2e7f ? 1 : 0.55), 0) * layout.fontSizePx));
                expect(estWidest / w).toBeLessThanOrEqual(0.885);
                // 最后一行落在安全线 bottomY，首行不越过 18% 安全上沿
                expect(layout.bottomY).toBe(Math.round(h * (h > w ? 0.8 : 0.88)));
                expect(layout.bottomY - (layout.lines.length - 1) * layout.stepPx).toBeGreaterThanOrEqual(Math.round(h * 0.18) - 1);
            }
        }
    });
});
