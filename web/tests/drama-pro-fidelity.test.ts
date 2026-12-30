import { describe, expect, test } from "bun:test";

import { planComposeTimeline, prepareSubtitleLines } from "../src/lib/browser-video-compose";
import { fadeBoundarySeconds, planCanOverlapForTimeline, planTtsVoiceSync } from "../src/lib/drama-preview-sync";
import { analyzeDramaShots, computeScriptLineCoverage, extractScriptSpokenLines } from "../src/lib/drama-shot-lint";
import { dramaVideoModelRequiresKeyframe } from "../src/lib/video-reference";
import type { DramaAsset, DramaShot } from "../src/services/api/drama";

function mkShot(partial: Partial<DramaShot>): DramaShot {
    return {
        id: partial.id || "s1",
        sortOrder: partial.sortOrder ?? 1,
        title: partial.title || "镜头",
        shotSize: "",
        cameraAngle: "",
        staging: "",
        performance: "",
        soundDesign: "",
        beatTag: "",
        lightingNote: "",
        keyframePrompt: "",
        visualPrompt: "",
        cameraMove: "缓推",
        dialogue: "",
        dialogueMode: "onscreen",
        speakerAssetId: "",
        sceneAssetId: "scene-a",
        characterAssetIds: [],
        continueFromPrev: false,
        durationSec: 5,
        videoDurationMs: 0,
        audioDurationMs: 0,
        subtitles: [],
        inspectStatus: "",
        status: "pending",
        manualSubtitles: false,
        audioMode: "tts",
        ...partial,
    } as DramaShot;
}

describe("drama pro preview timing & dissolve fidelity", () => {
    test("TTS preview never leaks pre-speech syllable before dialogueStartSec (no 咔/噗)", () => {
        // 旧代码 pos = Math.max(0, srcTime - start) 在开口前 play 16ms 才暂停：新逻辑开口前必须只 pause 不 play
        for (const srcTime of [0, 0.2, 0.75, 0.768]) {
            const action = planTtsVoiceSync({
                srcTime,
                dialogueStartSec: 0.8,
                voiceDurationSec: 2.0,
                currentVoiceTime: 0,
                isPaused: true,
                audioReady: true,
            });
            expect(action.kind).toBe("pause");
        }
    });

    test("TTS voice enters window with clean seek-to-zero before play even from dirty pause position", () => {
        const action = planTtsVoiceSync({
            srcTime: 0.792, // pos = -0.008，已进入 -0.03 容差窗
            dialogueStartSec: 0.8,
            voiceDurationSec: 2.0,
            currentVoiceTime: 0.016, // 上次残留偏移
            isPaused: true,
            audioReady: true,
        });
        expect(action.kind).toBe("seek-and-play");
        expect(action.kind === "seek-and-play" ? action.targetPos : -1).toBe(0);

        // 播放中轻微偏差（0.04s）不反复 seek；大偏差（0.2s）立即对齐
        expect(
            planTtsVoiceSync({ srcTime: 1.5, dialogueStartSec: 0.8, voiceDurationSec: 2, currentVoiceTime: 0.74, isPaused: false, audioReady: true }).kind,
        ).toBe("keep");
        expect(
            planTtsVoiceSync({ srcTime: 1.5, dialogueStartSec: 0.8, voiceDurationSec: 2, currentVoiceTime: 0.5, isPaused: false, audioReady: true }).kind,
        ).toBe("seek");

        // 配音播完后只暂停不重播
        expect(
            planTtsVoiceSync({ srcTime: 2.85, dialogueStartSec: 0.8, voiceDurationSec: 2.0, currentVoiceTime: 2.05, isPaused: false, audioReady: true }).kind,
        ).toBe("pause");
    });

    test("tail-frame continuation same-scene boundary disables cross-dissolve in fade transition", () => {
        const canOverlap = planCanOverlapForTimeline([
            { continueFromPrev: false, sceneAssetId: "sc1" },
            { continueFromPrev: true, sceneAssetId: "sc1" }, // 同场景尾帧接力：必须硬切防重影
            { continueFromPrev: true, sceneAssetId: "sc2" }, // 跨场景边界：允许淡变转场
            { continueFromPrev: false, sceneAssetId: "sc2" },
        ]);
        expect(canOverlap).toEqual([true, false, true, true]);

        const plan = planComposeTimeline([4, 4, 4, 4], "fade", 30, canOverlap);
        expect(plan.overlaps[1]).toBe(0);
        expect(plan.overlaps[2]).toBeGreaterThan(0);
        expect(plan.overlaps[3]).toBeGreaterThan(0);
        // 硬切边界前一个镜头不得与后一个镜头双层重叠
        const boundary1Frames = plan.frames.filter((f) => f.layers.some((l) => l.clipIndex === 1) && f.layers.some((l) => l.clipIndex === 0));
        expect(boundary1Frames.length).toBe(0);
        expect(plan.durationSec).toBeCloseTo(plan.durations.reduce((a, b) => a + b, 0) - plan.overlaps.reduce((a, b) => a + b, 0), 4);

        expect(fadeBoundarySeconds(4, 4)).toBeCloseTo(0.35, 4);
        expect(fadeBoundarySeconds(0.8, 4)).toBeCloseTo(0.2, 4);
    });

    test("oversized manual subtitles compact losslessly into <=6 lines while keeping readable font size", () => {
        const manual95 = "诸位听真！今日这场外门秋试，自有宗门铁律公断，谁若敢徇私舞弊、暗中递招、场外喧哗，一经发现便当场逐出青云宗，永不收录！都给我把眼睛睁大看清楚擂台规矩，切莫自误！";
        const res95 = prepareSubtitleLines(manual95, true);
        expect(res95.compacted).toBe(true);
        expect(res95.lines.length).toBeLessThanOrEqual(6);
        expect(res95.lines.join("").replace(/\s/g, "")).toBe(manual95.replace(/\s/g, ""));
        // 关键专业要求：95 字字幕不能被缩成看不清的小字，字号系数应保持在 0.8 以上（约 33–40px）
        expect(res95.fontScale).toBeGreaterThanOrEqual(0.8);

        const manual200 = manual95 + manual95 + "最后再加一句必须完整念完不吞字的收尾台词，让大家听得清清楚楚明明白白。";
        const res200 = prepareSubtitleLines(manual200, true);
        expect(res200.lines.length).toBeLessThanOrEqual(6);
        expect(res200.lines.join("").replace(/\s/g, "")).toBe(manual200.replace(/\s/g, ""));
        expect(res200.fontScale).toBeGreaterThanOrEqual(0.5);

        // 普通两行台词完全保持原断行不变
        const normal = prepareSubtitleLines("现在认输，还能少挨几剑。", true);
        expect(normal.compacted).toBe(false);
        expect(normal.fontScale).toBe(1);
        expect(normal.lines.join("\n")).toBe("现在认输，还能少挨几剑。");
    });

    test("video model keyframe requirement matches backend ReferenceMode semantics", () => {
        const defs = [
            { id: "muse", referenceMode: "asset" },
            { id: "seedance", referenceMode: "mixed" },
            { id: "t2v-only", referenceMode: "none" },
            { id: "unset-mode" },
        ];
        expect(dramaVideoModelRequiresKeyframe(defs, "muse")).toBe(true);
        expect(dramaVideoModelRequiresKeyframe(defs, "seedance")).toBe(true);
        expect(dramaVideoModelRequiresKeyframe(defs, "t2v-only")).toBe(false);
        expect(dramaVideoModelRequiresKeyframe(defs, "unset-mode")).toBe(true);
        expect(dramaVideoModelRequiresKeyframe(defs, "not-configured-model")).toBe(false);
    });
});

describe("script coverage & lint parity with backend", () => {
    const script = ["【场景：青云宗外门擂台·正午】", "周齐：“我现在认输，还能少挨几剑。”", "旁白：擂台下鸦雀无声，众人屏住呼吸。", "画面特写：韩厉带着弟子踏进院门。"].join("\n");

    test("parser skips tech labels, tracks scene, keeps short exclamations and joins multi-quotes cleanly", () => {
        const lines = extractScriptSpokenLines(script);
        expect(lines.length).toBe(2);
        expect(lines[0]).toMatchObject({ speaker: "周齐", text: "我现在认输，还能少挨几剑。", scene: "青云宗外门擂台·正午" });
        expect(lines[1].speaker).toBe("旁白");

        const rich = extractScriptSpokenLines("周齐：“滚！”\n林惊澜：“先交丹药。” 韩厉一愣，握紧了剑。 “不然今天谁也别想离开这里！”\n音效：轰隆巨响！");
        expect(rich.length).toBe(2);
        expect(rich[0].text).toBe("滚！");
        expect(rich[1].text).toBe("先交丹药。不然今天谁也别想离开这里！");
        expect(rich[1].text).not.toContain("韩厉一愣");
    });

    test("global bigram fragment spoofing fails; verbatim single-speaker contiguous coverage passes", () => {
        // 把原句拆成 2~3 字碎片塞进别人或分散镜头：旧 bigram 覆盖会误报已覆盖，新口径必须判漏
        const spoofed = computeScriptLineCoverage("周齐：我能踩出武道剑意震惊全场！", [
            { dialogue: "我能", dialogueMode: "onscreen", speakerName: "周齐" },
            { dialogue: "踩出武道", dialogueMode: "onscreen", speakerName: "沈清河" },
            { dialogue: "剑意震惊全场", dialogueMode: "onscreen", speakerName: "韩厉" },
        ]);
        expect(spoofed.missing.length).toBe(1);

        // 原话完整逐字在「别人」的台词轨里也算张冠李戴，必须报漏
        const wrongSpeaker = computeScriptLineCoverage("周齐：我能踩出武道剑意震惊全场！", [
            { dialogue: "我能踩出武道剑意震惊全场！", dialogueMode: "onscreen", speakerName: "沈清河" },
        ]);
        expect(wrongSpeaker.missing.length).toBe(1);

        // 本人单镜原话完整 → 通过
        const exact = computeScriptLineCoverage("周齐：我能踩出武道剑意震惊全场！", [
            { dialogue: "我能踩出武道剑意震惊全场！", dialogueMode: "onscreen", speakerName: "周齐" },
        ]);
        expect(exact.missing.length).toBe(0);

        // 按原句边界拆给本人两个连续镜头（拼接守恒） → 通过
        const splitOk = computeScriptLineCoverage("周齐：我能踩出武道剑意震惊全场！", [
            { dialogue: "我能踩出武道剑意", dialogueMode: "onscreen", speakerName: "周齐" },
            { dialogue: "震惊全场", dialogueMode: "onscreen", speakerName: "周齐" },
        ]);
        expect(splitOk.missing.length).toBe(0);

        // 纯旁白句：出镜口型（onscreen）镜头不算旁白轨已覆盖
        const voMiss = computeScriptLineCoverage("旁白：擂台下鸦雀无声，众人屏住呼吸。", [
            { dialogue: "擂台下鸦雀无声，众人屏住呼吸。", dialogueMode: "onscreen", speakerName: "" },
        ]);
        expect(voMiss.missing.length).toBe(1);
        const voOk = computeScriptLineCoverage("旁白：擂台下鸦雀无声，众人屏住呼吸。", [
            { dialogue: "擂台下鸦雀无声，众人屏住呼吸。", dialogueMode: "voiceover", speakerName: "" },
        ]);
        expect(voOk.missing.length).toBe(0);
    });

    test("out-of-order placement is flagged even when every line is verbatim present", () => {
        const res = computeScriptLineCoverage("周齐：第一句台词。\n沈清河：第二句台词。", [
            { dialogue: "第二句台词。", dialogueMode: "onscreen", speakerName: "沈清河" },
            { dialogue: "第一句台词。", dialogueMode: "onscreen", speakerName: "周齐" },
        ]);
        expect(res.missing.length).toBe(0);
        expect(res.outOfOrder).toBe(true);
    });

    test("unshot shots still get planned speech-speed warning and same-size jump cut warning across shot status", () => {
        const assetsById = new Map<string, DramaAsset>([
            ["a1", { id: "a1", name: "周齐", kind: "character" } as unknown as DramaAsset],
        ]);
        const summary = analyzeDramaShots(
            [
                mkShot({ id: "u1", sortOrder: 1, shotSize: "中景", dialogue: "这句话实在是太长太长太长太长太长太长太长太长太长了，绝对说不完", durationSec: 3.5, speakerAssetId: "a1" }),
                mkShot({ id: "u2", sortOrder: 2, shotSize: "中全景", dialogue: "下一句", durationSec: 4, speakerAssetId: "a1", videoStorageKey: "videos/v2.mp4", status: "ready", inspectStatus: "passed" }),
            ],
            { assetsById, paceStyle: "fast" },
        );
        // 第二镜中全景归一为中景族 → 与第一镜同景别直切（即使第二镜已拍、第一镜未拍也要提醒）
        expect(summary.entries[1].issues.map((i) => i.code)).toContain("same_size_jump_cut");
        // 第一镜未拍但计划发声窗口语速超限 → 给出 warn（而非旧代码因 !hasVideo 直接不报）
        const fastIssue = summary.entries[0].issues.find((i) => i.code === "speech_overload_trimmed");
        expect(fastIssue?.severity).toBe("warn");
    });
});
