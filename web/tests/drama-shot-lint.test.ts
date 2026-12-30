import { existsSync, readFileSync } from "node:fs";
import { describe, expect, test } from "bun:test";

import { analyzeDramaShots, canonicalVoiceFamily, normalizeShotSizeLabel } from "../src/lib/drama-shot-lint";
import type { DramaAsset, DramaShot } from "../src/services/api/drama";

function makeShot(partial: Partial<DramaShot>): DramaShot {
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
        sceneAssetId: "scene-1",
        characterAssetIds: [],
        continueFromPrev: false,
        durationSec: 4,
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

const femaleAsset = {
    id: "a-girl",
    name: "苏窈",
    kind: "character",
    description: "女主，落魄阵道天才少女",
    lockPrompt: "",
    voiceId: "onyx",
    voiceInstructions: "",
} as unknown as DramaAsset;

const zhouAsset = {
    id: "a-zhou",
    name: "周齐",
    kind: "character",
    description: "外门弟子",
    lockPrompt: "",
    voiceId: "echo",
    voiceInstructions: "青年男声",
} as unknown as DramaAsset;

describe("drama shot lint", () => {
    test("voice family maps aliases to real underlying SiliconFlow voice", () => {
        expect(canonicalVoiceFamily("ash")).toBe(canonicalVoiceFamily("onyx"));
        expect(canonicalVoiceFamily("cedar")).toBe(canonicalVoiceFamily("alloy"));
        expect(canonicalVoiceFamily("fable")).not.toBe(canonicalVoiceFamily("onyx"));
    });

    test("shot size falls back to keyframe prompt and prefers explicit field", () => {
        expect(normalizeShotSizeLabel("", "面部特写，冷光").label).toBe("特写");
        expect(normalizeShotSizeLabel("中景", "面部特写").label).toBe("中景");
        expect(normalizeShotSizeLabel("", "没有景别词的描写").label).toBe("未标注");
    });

    test("catches real drama craft defects without false positives on move-name quotes", () => {
        const shots = [
            makeShot({
                id: "s1",
                sortOrder: 1,
                dialogue: "使出“野猪突刺”!",
                speakerAssetId: zhouAsset.id,
                cameraMove: "缓推",
                visualPrompt: "陆莽沉腰跨步使出“野猪突刺”，衣摆翻飞。",
                durationSec: 4,
            }),
            makeShot({
                id: "s2",
                sortOrder: 2,
                dialogue: "进山三年，我连引气都费劲。可我得赢下秋试，给叔父换药。",
                speakerAssetId: zhouAsset.id,
                dialogueMode: "voiceover",
                cameraMove: "猛切贴地中全景，沿冲撞方向短促跟拍",
                visualPrompt: "陆莽猛蹬泥地撞树。",
                durationSec: 9,
            }),
            makeShot({
                id: "s4",
                sortOrder: 4,
                dialogue: "哟，野猪大侠又练上野猪突刺了？三天后秋试再输，你就得滚出山门！领不到暖阳丹，你那瘸腿叔父拿啥过冬？",
                speakerAssetId: zhouAsset.id,
                cameraMove: "缓慢推近周齐",
                visualPrompt: "从雪谷断松的爆裂声切回杂役院剑鞘敲击木栏的笃响。周齐轻敲木栏。",
                durationSec: 14,
                audioMode: "native",
            }),
            makeShot({
                id: "s6",
                sortOrder: 6,
                dialogue: "现在认输，还能少挨几剑。",
                speakerAssetId: zhouAsset.id,
                dialogueStartSec: 5,
                dialogueDurationSec: undefined,
                cameraMove: "平稳向前推进",
                visualPrompt: "秋试铜锣骤响，画外执事清晰报幕：“外门秋试，杂役陆莽对沈清河！”报幕结束后观武席爆发短促欢呼。",
                durationSec: 10,
            }),
            makeShot({
                id: "s10",
                sortOrder: 10,
                dialogue: "你不要命了？！",
                speakerAssetId: zhouAsset.id,
                dialogueStartSec: 4.2,
                cameraMove: "竖屏低机位从陆莽后脚急推，随碎石迸裂迅速抬升，最后急切沈清河眼部特写。",
                visualPrompt: "沈清河瞳孔骤缩，惊恐喊出声。剑尖与胸口尚未接触便硬切黑，绝不提前展示胜负。",
                durationSec: 7,
            }),
            makeShot({
                id: "s-girl",
                sortOrder: 11,
                dialogue: "等等！",
                speakerAssetId: femaleAsset.id,
                audioMode: "tts",
                durationSec: 3,
            }),
        ];
        const script = ["【第1集】", "执事（画外）：外门秋试，杂役陆莽对沈清河！", "周齐：现在认输，还能少挨几剑。", "陆莽：这句剧本台词绝对不能丢，一定别漏！"].join("\n");
        const map = new Map<string, DramaAsset>([
            [femaleAsset.id, femaleAsset],
            [zhouAsset.id, zhouAsset],
        ]);
        const summary = analyzeDramaShots(shots, { assetsById: map, episodeScript: script, paceStyle: "fast", voiceMode: "tts" });

        const codesOf = (id: string) => summary.entries.find((e) => e.shot.id === id)!.issues.map((i) => i.code);
        // 招式名引号不串声、不超限（6 字）
        expect(codesOf("s1")).not.toContain("quoted_speech_in_visual");
        expect(codesOf("s1")).not.toContain("dialogue_over_limit");
        // 镜 2：猛切词
        expect(codesOf("s2")).toContain("camera_cut_word");
        // 镜 4：43 汉字超 fast 出镜上限 22；画面含切回
        expect(codesOf("s4")).toContain("dialogue_over_limit");
        expect(codesOf("s4")).toContain("editorial_cut_in_visual");
        // 镜 6：引号执事串声、开口前 5s 空场
        expect(codesOf("s6")).toContain("quoted_speech_in_visual");
        expect(codesOf("s6")).toContain("long_dialogue_lead_in");
        // 镜 10：运镜急切特写、画面硬切黑、开口前 4.2s 空场
        expect(codesOf("s10")).toContain("camera_cut_word");
        expect(codesOf("s10")).toContain("editorial_cut_in_visual");
        expect(codesOf("s10")).toContain("long_dialogue_lead_in");
        // 苏窈女声配 onyx 男声
        expect(codesOf("s-girl")).toContain("voice_gender_mismatch");

        // 整集级：执事报幕与陆莽台词漏拆被识别；周齐部分台词保留不被误判整句漏
        expect(summary.episodeNotes.some((n) => n.includes("外门秋试") && n.includes("这句剧本台词绝对不能丢"))).toBe(true);
        expect(summary.episodeNotes.some((n) => n.includes("现在认输"))).toBe(false);
    });

    test("detects same shot-size monotony run and missing TTS audio", () => {
        const shots = [1, 2, 3, 4].map((i) =>
            makeShot({
                id: `m${i}`,
                sortOrder: i,
                shotSize: "中景",
                dialogue: i === 2 ? "哼。" : "",
                audioMode: "tts",
                audioStorageKey: undefined,
            }),
        );
        const summary = analyzeDramaShots(shots, { assetsById: new Map(), paceStyle: "standard" });
        expect(summary.entries[2].issues.map((x) => x.code)).toContain("same_size_run");
        const unshotTts = summary.entries[1].issues.find((x) => x.code === "missing_tts_audio");
        // 未拍镜头未生成 TTS 是正常预制作状态，只给 info 提示，绝不计入硬伤刷红屏
        expect(unshotTts?.severity).toBe("info");
        expect(summary.entries[1].hasBlockingIssue).toBe(false);

        // 已拍出视频却缺 TTS 配音才构成导出阻断硬伤
        const shotWithVideo = makeShot({ id: "sv", sortOrder: 5, dialogue: "台词一句", audioMode: "tts", videoStorageKey: "videos/v.mp4", audioStorageKey: "" });
        const summary2 = analyzeDramaShots([shotWithVideo], { assetsById: new Map(), paceStyle: "standard" });
        const shotTts = summary2.entries[0].issues.find((x) => x.code === "missing_tts_audio");
        expect(shotTts?.severity).toBe("error");
        expect(summary2.entries[0].hasBlockingIssue).toBe(true);
    });

    const realPath = [process.env.DRAMA_AUDIT_JSON || "", ".tmp/drama-audit/ep1-detail.json", "../.tmp/drama-audit/ep1-detail.json"].find((p) => p && existsSync(p)) || "";
    test.skipIf(!existsSync(realPath))("real online episode shots trigger expected craft findings", () => {
        const doc = JSON.parse(readFileSync(realPath, "utf-8"));
        const map = new Map<string, DramaAsset>((doc.assets as DramaAsset[]).map((a) => [a.id, a]));
        const summary = analyzeDramaShots(doc.shots as DramaShot[], {
            assetsById: map,
            episodeScript: doc.episode?.script || "",
            paceStyle: doc.project?.paceStyle || "standard",
            voiceMode: doc.project?.voiceMode || "tts",
        });
        expect(summary.entries.length).toBe(10);
        const codes = (idx: number) => summary.entries[idx].issues.map((i) => i.code);
        expect(codes(1)).toContain("camera_cut_word"); // 镜 2 猛切
        expect(codes(3)).toContain("dialogue_over_limit"); // 镜 4 43 汉字
        expect(codes(3)).toContain("editorial_cut_in_visual"); // 镜 4 切回
        expect(codes(5)).toContain("quoted_speech_in_visual"); // 镜 6 执事报幕引号
        expect(codes(5)).toContain("long_dialogue_lead_in"); // 镜 6 开口 5s
        expect(codes(9)).toContain("camera_cut_word"); // 镜 10 急切特写
        expect(codes(9)).toContain("editorial_cut_in_visual"); // 镜 10 硬切黑
        expect(codes(9)).toContain("action_prelude_lead_in"); // 镜 10 开口 4.2s 前有蹬地暴冲动作蓄势
        expect(codes(9)).not.toContain("long_dialogue_lead_in");
        // 未拍镜头标注缺片为 info 级别，不混入 error/warn 噪音
        expect(codes(1)).not.toContain("missing_video");
    });

    test("voice lint respects native vs tts mode and speed separation", () => {
        const maleA = { id: "m1", name: "甲", kind: "character", description: "青年男", voiceId: "alloy", voiceInstructions: "" } as unknown as DramaAsset;
        const maleB = { id: "m2", name: "乙", kind: "character", description: "中年男", voiceId: "cedar", voiceInstructions: "" } as unknown as DramaAsset;
        const map = new Map<string, DramaAsset>([
            [maleA.id, maleA],
            [maleB.id, maleB],
            [femaleAsset.id, femaleAsset],
        ]);
        const mkPair = (mode: "native" | "tts") => [
            makeShot({ id: "n1", sortOrder: 1, dialogue: "第一句", speakerAssetId: maleA.id, audioMode: mode, durationSec: 4 }),
            makeShot({ id: "n2", sortOrder: 2, dialogue: "第二句", speakerAssetId: maleB.id, audioMode: mode, durationSec: 4 }),
            makeShot({ id: "n3", sortOrder: 3, dialogue: "等等！", speakerAssetId: femaleAsset.id, audioMode: mode, durationSec: 3 }),
        ];
        const nativeSummary = analyzeDramaShots(mkPair("native"), { assetsById: map, voiceMode: "native" });
        expect(nativeSummary.episodeNotes.some((n) => n.includes("原生对白"))).toBe(true);
        expect(nativeSummary.entries.some((e) => e.issues.some((i) => i.code === "voice_gender_mismatch"))).toBe(false);
        expect(nativeSummary.episodeNotes.some((n) => n.includes("共用同一底层音色"))).toBe(false);

        const ttsSummary = analyzeDramaShots(mkPair("tts"), { assetsById: map, voiceMode: "tts" });
        expect(ttsSummary.entries.find((e) => e.shot.id === "n3")!.issues.map((i) => i.code)).toContain("voice_gender_mismatch");
        expect(ttsSummary.episodeNotes.some((n) => n.includes("共用同一底层音色") && n.includes("甲") && n.includes("乙"))).toBe(true);

        // 同底层音色族但语速拉开 >= 0.05 时不报撞声
        map.set(maleB.id, { ...maleB, voiceInstructions: "沉稳男声 [speed=0.88]" });
        const speedSeparated = analyzeDramaShots(mkPair("tts"), { assetsById: map, voiceMode: "tts" });
        expect(speedSeparated.episodeNotes.some((n) => n.includes("共用同一底层音色"))).toBe(false);
    });
});

test("lead-in lint separates physical action build-up from dead air", () => {
    const res = analyzeDramaShots(
        [
            makeShot({
                id: "prelude",
                durationSec: 7,
                dialogue: "你不要命了？！",
                dialogueMode: "onscreen",
                dialogueStartSec: 3.6,
                visualPrompt: "陆莽后脚蹬下青石迸裂炸开，迎着剑尖暴冲，沈清河白袍掀起瞳孔骤缩",
            }),
            makeShot({
                id: "deadair",
                durationSec: 7,
                dialogue: "现在认输吧。",
                dialogueMode: "onscreen",
                dialogueStartSec: 3.6,
                visualPrompt: "两人静静站着对视，远处云缓缓飘动",
            }),
        ],
        { voiceMode: "native" },
    );
    const codes = res.entries.map((e) => e.issues.map((i) => i.code));
    expect(codes[0]).not.toContain("long_dialogue_lead_in");
    expect(codes[0]).toContain("action_prelude_lead_in");
    expect(codes[1]).toContain("long_dialogue_lead_in");
});

test("script missing lines / wrong speaker / out-of-order count as script fidelity errors (no fake green summary)", () => {
    const script = `[陆莽·旁白]：“进山三年，我连引气都费劲。”\n[周齐]：“滚！”\n[沈清河]：“现在认输，还能少挨几剑。”`;
    const luAsset = { id: "a-lu", name: "陆莽" } as unknown as DramaAsset;
    const shenAsset = { id: "a-shen", name: "沈清河" } as unknown as DramaAsset;
    const map = new Map<string, DramaAsset>([
        [luAsset.id, luAsset],
        [zhouAsset.id, zhouAsset],
        [shenAsset.id, shenAsset],
    ]);
    const ok = analyzeDramaShots(
        [
            makeShot({ id: "a", sortOrder: 1, dialogue: "进山三年，我连引气都费劲。", speakerAssetId: luAsset.id, dialogueMode: "voiceover" }),
            makeShot({ id: "b", sortOrder: 2, dialogue: "滚！", speakerAssetId: zhouAsset.id, dialogueMode: "onscreen" }),
            makeShot({ id: "c", sortOrder: 3, dialogue: "现在认输，还能少挨几剑。", speakerAssetId: shenAsset.id, dialogueMode: "onscreen" }),
        ],
        { assetsById: map, episodeScript: script, voiceMode: "tts" },
    );
    expect(ok.scriptErrorCount).toBe(0);

    // 漏掉「滚！」，scriptErrorCount 必须 >0（镜头墙不得亮绿）
    const missingOne = analyzeDramaShots(
        [
            makeShot({ id: "a", sortOrder: 1, dialogue: "进山三年，我连引气都费劲。", speakerAssetId: luAsset.id, dialogueMode: "voiceover" }),
            makeShot({ id: "c", sortOrder: 2, dialogue: "现在认输，还能少挨几剑。", speakerAssetId: shenAsset.id, dialogueMode: "onscreen" }),
        ],
        { assetsById: map, episodeScript: script, voiceMode: "tts" },
    );
    expect(missingOne.scriptErrorCount).toBe(1);

    // 塞错说话人（周齐的「滚！」写进沈清河镜头）也必须计为剧本保真问题
    const wrongSpeaker = analyzeDramaShots(
        [
            makeShot({ id: "a", sortOrder: 1, dialogue: "进山三年，我连引气都费劲。", speakerAssetId: luAsset.id, dialogueMode: "voiceover" }),
            makeShot({ id: "b", sortOrder: 2, dialogue: "滚！", speakerAssetId: shenAsset.id, dialogueMode: "onscreen" }),
            makeShot({ id: "c", sortOrder: 3, dialogue: "现在认输，还能少挨几剑。", speakerAssetId: shenAsset.id, dialogueMode: "onscreen" }),
        ],
        { assetsById: map, episodeScript: script, voiceMode: "tts" },
    );
    expect(wrongSpeaker.scriptErrorCount).toBeGreaterThanOrEqual(1);

    // 错序（先认输后滚）计为 1 项错序
    const swapped = analyzeDramaShots(
        [
            makeShot({ id: "a", sortOrder: 1, dialogue: "进山三年，我连引气都费劲。", speakerAssetId: luAsset.id, dialogueMode: "voiceover" }),
            makeShot({ id: "c", sortOrder: 2, dialogue: "现在认输，还能少挨几剑。", speakerAssetId: shenAsset.id, dialogueMode: "onscreen" }),
            makeShot({ id: "b", sortOrder: 3, dialogue: "滚！", speakerAssetId: zhouAsset.id, dialogueMode: "onscreen" }),
        ],
        { assetsById: map, episodeScript: script, voiceMode: "tts" },
    );
    expect(swapped.scriptErrorCount).toBe(1);
});

import { computeScriptLineCoverage, extractScriptSpokenLines } from "../src/lib/drama-shot-lint";

describe("drama script parser & named VO coverage parity with Go", () => {
    test("filters BGM variants, handles half-width scene colon, strips VO suffixes consistently", () => {
        const script = ["【场景:青霜剑阁演武场】", "BGM：激昂鼓点渐起", "bgm（古筝转急）", "画外音：“十年生死两茫茫。”", "[陆莽（画外）]：“你心里要有数”", "[沈清河（OS）]：“别轻敌”", "[陆莽（os）]：小心台阶", "场景：转场到后院", "[周齐]：“后院见”"].join(
            "\n",
        );
        const lines = extractScriptSpokenLines(script);
        expect(lines.length).toBe(5);
        expect(lines[0]).toEqual({ speaker: "旁白", text: "十年生死两茫茫。", scene: "青霜剑阁演武场", isVoiceover: true });
        expect(lines[1]).toEqual({ speaker: "陆莽", text: "你心里要有数", scene: "青霜剑阁演武场", isVoiceover: true });
        expect(lines[2]).toEqual({ speaker: "沈清河", text: "别轻敌", scene: "青霜剑阁演武场", isVoiceover: true });
        expect(lines[3]).toEqual({ speaker: "陆莽", text: "小心台阶", scene: "青霜剑阁演武场", isVoiceover: true });
        expect(lines[4]).toEqual({ speaker: "周齐", text: "后院见", scene: "转场到后院", isVoiceover: false });
    });

    test("named VO coverage matches backend strictly (onscreen or anonymous speaker counts as missing)", () => {
        const script = "[陆莽·旁白]：“我心里只有一个念头”";
        expect(computeScriptLineCoverage(script, [{ dialogue: "我心里只有一个念头", dialogueMode: "onscreen", speakerName: "陆莽" }]).missing.length).toBe(1);
        expect(computeScriptLineCoverage(script, [{ dialogue: "我心里只有一个念头", dialogueMode: "voiceover", speakerName: "" }]).missing.length).toBe(1);
        expect(computeScriptLineCoverage(script, [{ dialogue: "我心里只有一个念头", dialogueMode: "voiceover", speakerName: "陆莽" }]).missing.length).toBe(0);
        expect(computeScriptLineCoverage(script, [{ dialogue: "我心里只有一个念头", dialogueMode: "voiceover", speakerName: "陆莽" }]).outOfOrder).toBe(false);
    });
});

test("drama shot lint flags voice speed contradiction when slow description pairs with fast speed tag", () => {
    const spAsset = {
        id: "a-elder-slow",
        name: "铁母",
        kind: "character",
        description: "苍老妇人",
        lockPrompt: "",
        voiceId: "sage",
        voiceInstructions: "[speed=1.18] 苍老低缓，语速偏慢",
    } as unknown as DramaAsset;
    const res = analyzeDramaShots(
        [
            makeShot({
                id: "s-slow",
                speakerAssetId: spAsset.id,
                dialogue: "孩子们，慢些走，莫要摔着。",
                dialogueMode: "onscreen",
                audioMode: "tts",
            }),
        ],
        { voiceMode: "tts", assetsById: new Map([[spAsset.id, spAsset]]) },
    );
    expect(res.entries[0].issues.map((i) => i.code)).toContain("voice_speed_contradiction");
    expect(res.entries[0].hasBlockingIssue).toBe(false);
});
