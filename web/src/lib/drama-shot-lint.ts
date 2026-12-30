import type { DramaAsset, DramaShot } from "@/services/api/drama";

export type DramaIssueSeverity = "error" | "warn" | "info";

export type DramaShotIssue = {
    code: string;
    severity: DramaIssueSeverity;
    short: string;
    message: string;
};

export type DramaShotLintEntry = {
    shot: DramaShot;
    issues: DramaShotIssue[];
    shotSizeLabel: string;
    shotSizeFromPrompt: boolean;
    effectiveDurationSec: number;
    speechWindowSec: number;
    hanCount: number;
    charsPerSecond: number;
    speakerName: string;
    isVoiceover: boolean;
    hasVideo: boolean;
    inspectState: "passed" | "unavailable" | "pending" | "failed" | "unshot";
    hasBlockingIssue: boolean;
    hasWarning: boolean;
};

export type DramaShotSizeBucket = {
    label: string;
    count: number;
};

export type DramaEpisodeLintSummary = {
    entries: DramaShotLintEntry[];
    totalPlannedSec: number;
    totalTrimmedShotSec: number;
    avgShotSec: number;
    medianShotSec: number;
    totalDialogueHan: number;
    shotSizeBuckets: DramaShotSizeBucket[];
    errorCount: number;
    warnCount: number;
    scriptErrorCount: number;
    riskyShotCount: number;
    episodeNotes: string[];
    maxShotSec: number;
    paceLabel: string;
};

const SHOT_SIZE_ORDER = ["大特写", "特写", "近景", "中近景", "中景", "全景", "远景", "未标注"];

const MALE_VOICE_IDS = new Set(["alloy", "cedar", "echo", "verse", "onyx", "ash", "fable", "alex", "charles", "benjamin", "david"]);
const FEMALE_VOICE_IDS = new Set(["nova", "coral", "shimmer", "sage", "ballad", "marin", "anna", "bella", "claire", "diana"]);

function countHan(text: string): number {
    let n = 0;
    for (const ch of text || "") {
        if (ch >= "一" && ch <= "鿿") n++;
    }
    return n;
}

function normalizeHanKey(text: string): string {
    return (text || "").replace(/[^一-鿿0-9a-zA-Z]/g, "");
}

export function canonicalVoiceFamily(voiceId: string): string {
    switch ((voiceId || "").trim().toLowerCase()) {
        case "alloy":
        case "cedar":
        case "alex":
            return "alex";
        case "echo":
        case "verse":
        case "charles":
            return "charles";
        case "onyx":
        case "ash":
        case "benjamin":
            return "benjamin";
        case "fable":
        case "david":
            return "david";
        case "nova":
        case "anna":
            return "anna";
        case "coral":
        case "bella":
            return "bella";
        case "sage":
        case "ballad":
        case "claire":
            return "claire";
        case "shimmer":
        case "marin":
        case "diana":
            return "diana";
        default:
            return (voiceId || "").trim().toLowerCase();
    }
}

export function normalizeShotSizeLabel(raw: string | undefined, keyframePrompt?: string, cameraMove?: string): { label: string; fromPrompt: boolean } {
    const s = (raw || "").trim();
    const infer = (src: string): string => {
        if (!src) return "";
        if (/眼部特写|瞳孔特写|大特写/.test(src)) return "大特写";
        if (/面部特写|脸部特写|特写镜头|特写/.test(src)) return "特写";
        if (/中近景|半身/.test(src)) return "中近景";
        if (/近景|胸像/.test(src)) return "近景";
        if (/中全景/.test(src)) return "中景";
        if (/中景|膝上/.test(src)) return "中景";
        if (/大远景|超远景/.test(src)) return "远景";
        if (/远景/.test(src)) return "远景";
        if (/全景|全身/.test(src)) return "全景";
        return "";
    };
    if (s) {
        const direct = infer(s);
        if (direct) return { label: direct, fromPrompt: false };
        return { label: s, fromPrompt: false };
    }
    const fromKf = infer(keyframePrompt || "");
    if (fromKf) return { label: fromKf, fromPrompt: true };
    const firstMoveClause = (cameraMove || "").split(/[，,。；;]/)[0] || "";
    const fromMove = infer(firstMoveClause);
    return { label: fromMove || "未标注", fromPrompt: Boolean(fromMove) };
}

export type ScriptSpokenLine = { speaker: string; text: string; scene: string; isVoiceover: boolean };

const NON_CHARACTER_SPEAKER_EXACT = new Set([
    "画面",
    "画面特写",
    "画面描述",
    "画面提示",
    "镜头",
    "镜头提示",
    "镜头语言",
    "特写",
    "特写镜头",
    "近景",
    "中景",
    "全景",
    "远景",
    "大特写",
    "音效",
    "声效",
    "配乐",
    "音乐",
    "背景音乐",
    "BGM",
    "bgm",
    "环境音",
    "动作",
    "动作提示",
    "字幕",
    "屏幕字",
    "场景",
    "环境",
    "道具",
    "光线",
    "光影",
    "色调",
    "导演",
    "导演备注",
    "备注",
    "注",
    "提示",
    "转场",
    "剪辑",
    "切镜",
    "黑场",
    "定格",
    "片头",
    "片尾",
    "字数",
    "时长",
    "景别",
    "运镜",
    "机位",
]);

function isNonCharacterSpeakerLabel(label: string): boolean {
    const s = (label || "").trim();
    if (!s || s.includes("旁白")) return false;
    if (/(?:^|[^a-z0-9])(?:BGM|SFX)(?:$|[^a-z0-9])/i.test(s)) return true;
    const head = s.split("·")[0].trim();
    if (NON_CHARACTER_SPEAKER_EXACT.has(head) || NON_CHARACTER_SPEAKER_EXACT.has(s) || /(?:^|[^a-z0-9])(?:BGM|SFX)(?:$|[^a-z0-9])/i.test(head)) return true;
    return ["画面", "镜头", "音效", "声效", "配乐", "动作", "字幕", "转场", "景别", "运镜"].some((p) => s.startsWith(p));
}

// 与后端 dramaExtractScriptQuoteSegments 一致：拼接所有成对引号片段（跳过中间动作插叙），必要时补逗号。
function extractScriptQuoteSegments(body: string): string {
    const re = /“([^”]+)”|"([^"]+)"|「([^」]+)」/g;
    const parts: string[] = [];
    let m: RegExpExecArray | null;
    while ((m = re.exec(body)) !== null) {
        const seg = (m[1] ?? m[2] ?? m[3] ?? "").trim();
        if (seg) parts.push(seg);
    }
    if (!parts.length) return body.trim().replace(/^[“”"「」\s]+|[“”"」\s]+$/g, "");
    let out = "";
    for (let i = 0; i < parts.length; i++) {
        const p = parts[i];
        if (i > 0) {
            const pr = out.slice(-1);
            const nr = p[0] || "";
            if (!"。！？!?，,—；;、".includes(pr) && !"。！？!?，,、".includes(nr)) out += "，";
        }
        out += p;
    }
    return out;
}

export function extractScriptSpokenLines(script: string): ScriptSpokenLine[] {
    const out: ScriptSpokenLine[] = [];
    let curScene = "";
    for (const rawLine of (script || "").split("\n")) {
        const line = rawLine.trim();
        if (!line || line.startsWith("#")) continue;
        if (line.startsWith("【")) {
            const sc = line.match(/^【场景[：:]\s*([^】]+)】/);
            if (sc) curScene = sc[1].trim();
            continue;
        }
        let speaker = "";
        let body = "";
        let hasExplicitBracket = false;
        const bracket = line.match(/^\s*\[([^\]\n]{1,24})\]\s*[：:]\s*(.*)$/);
        if (bracket) {
            speaker = bracket[1].trim();
            body = bracket[2].trim();
            hasExplicitBracket = true;
        } else {
            const sepMatch = line.match(/^([^：:]{1,12})[：:](.*)$/);
            if (sepMatch) {
                speaker = sepMatch[1].trim();
                body = sepMatch[2].trim();
            }
        }
        if (!body) continue;
        const rawSpeakerLabel = speaker;
        if (rawSpeakerLabel === "场景") {
            curScene = body;
            continue;
        }
        if (isNonCharacterSpeakerLabel(rawSpeakerLabel)) continue;
        const hadQuote = /“[^”]+”|"[^"]+"|「[^」]+」/.test(body);
        const isVoiceover = /旁白|内心|画外|os/i.test(rawSpeakerLabel);
        speaker = speaker.replace(/·旁白|·内心|·画外音?|[（(]\s*(?:旁白|内心|画外音?|os)\s*[）)]/gi, "").trim();
        if (!speaker || speaker === "画外音" || speaker.includes("旁白")) speaker = "旁白";
        body = body.replace(/（[^）]{0,20}）|\([^)]{0,20}\)/g, " ");
        body = extractScriptQuoteSegments(body).replace(/\s+/g, " ").trim();
        const hanCount = countHan(body);
        let minHan = 4;
        if (hasExplicitBracket || (speaker !== "旁白" && hadQuote && rawSpeakerLabel !== "")) minHan = 1;
        if (hanCount >= minHan) out.push({ speaker, text: body, scene: curScene, isVoiceover });
    }
    return out;
}

function hanOnlyKey(text: string): string {
    return (text || "").replace(/[^一-鿿]/g, "");
}

function shortAliasName(name: string): string {
    let s = (name || "").trim();
    for (const sep of ["（", "("]) {
        const idx = s.indexOf(sep);
        if (idx > 0) s = s.slice(0, idx).trim();
    }
    return s.toLowerCase();
}

function shotSpeakerMatchesLine(shotSpeakerName: string, lineSpeaker: string): boolean {
    if (!shotSpeakerName || lineSpeaker === "旁白") return false;
    const candFull = shotSpeakerName.trim().toLowerCase();
    const targetFull = lineSpeaker.trim().toLowerCase();
    if (!candFull || !targetFull) return false;
    const candAlias = shortAliasName(shotSpeakerName);
    return candFull === targetFull || (candAlias !== "" && candAlias === shortAliasName(lineSpeaker));
}

// 与后端 computeDramaMissingScriptNotes 同一口径：剧本原句逐字出现在某单镜（或连续同说话人拆句镜头）且说话人一致，才算未遗漏。
export function computeScriptLineCoverage(script: string, shots: Array<{ dialogue: string; dialogueMode?: string; speakerName: string }>): { missing: ScriptSpokenLine[]; outOfOrder: boolean } {
    const lines = extractScriptSpokenLines(script);
    const shotHan = shots.map((s) => hanOnlyKey(s.dialogue));
    const used = new Array<boolean>(shots.length).fill(false);
    const missing: ScriptSpokenLine[] = [];
    const hitStarts: number[] = [];
    for (const line of lines) {
        const lineHan = hanOnlyKey(line.text);
        if (!lineHan) continue;
        let foundStart = -1;
        for (let i = 0; i < shots.length && foundStart < 0; i++) {
            if (used[i]) continue;
            for (let end = i; end < Math.min(shots.length, i + 4); end++) {
                let ok = true;
                const sb: string[] = [];
                for (let k = i; k <= end; k++) {
                    const s = shots[k];
                    const sSp = (s.speakerName || "").trim();
                    const modeIsVo = s.dialogueMode === "voiceover";
                    const spOk = line.speaker === "旁白" || line.speaker === "" ? modeIsVo : line.isVoiceover ? modeIsVo && Boolean(sSp) && shotSpeakerMatchesLine(sSp, line.speaker) : Boolean(sSp) && shotSpeakerMatchesLine(sSp, line.speaker);
                    if (used[k] || !spOk) {
                        ok = false;
                        break;
                    }
                    sb.push(shotHan[k]);
                }
                if (ok && sb.join("").includes(lineHan)) {
                    foundStart = i;
                    for (let k = i; k <= end; k++) used[k] = true;
                    break;
                }
            }
        }
        if (foundStart < 0) missing.push(line);
        else hitStarts.push(foundStart);
    }
    let outOfOrder = false;
    for (let i = 1; i < hitStarts.length; i++) {
        if (hitStarts[i] < hitStarts[i - 1]) {
            outOfOrder = true;
            break;
        }
    }
    return { missing, outOfOrder };
}

const CAMERA_CUT_TOKENS = ["切镜", "切至", "切到", "切入", "切换", "转切", "跳切", "急切", "快切", "硬切", "猛切", "切特写", "切眼部", "切近景", "切中景", "切全景", "换机位", "换角度", "另一机位", "分屏", "切黑", "黑场"];

function cameraMoveHasCut(text: string): boolean {
    const s = text || "";
    return CAMERA_CUT_TOKENS.some((t) => s.includes(t)) || (s.includes("切") && s.includes("特写"));
}

function hasSpeechPrefixBeforeQuote(prompt: string, quoteStart: number): boolean {
    const before = prompt.slice(Math.max(0, quoteStart - 18), quoteStart);
    const lastSep = Math.max(before.lastIndexOf("，"), before.lastIndexOf("。"), before.lastIndexOf("；"), before.lastIndexOf("\n"));
    const clausePrefix = lastSep >= 0 ? before.slice(lastSep + 1) : before;
    if (clausePrefix.includes("画外") || clausePrefix.includes("：") || before.slice(-1) === ":") return true;
    return ["说道", "喊道", "吼道", "低喝", "怒喝", "喝道", "质问", "问道", "答道", "回道", "报幕", "念道", "自语", "低语", "耳语", "骂道", "笑道", "叹道", "说", "喊", "吼", "问", "答", "喝", "念", "讲", "道"].some((v) => clausePrefix.includes(v));
}

const TIME_OF_DAY_WORDS = ["黎明", "清晨", "破晓", "早晨", "上午", "正午", "午后", "黄昏", "傍晚", "薄暮", "入夜", "夜晚", "深夜", "子夜", "白昼", "白天", "晴昼"];
const COLOR_TEMP_WORDS = ["暖白", "暖黄", "金黄", "冷青", "冷蓝", "冷白", "惨白", "幽绿", "暖金", "橙红"];

function pickWords(text: string, vocab: string[]): string[] {
    return vocab.filter((w) => (text || "").includes(w));
}

function inferGenderHint(asset: DramaAsset | undefined): "female" | "male" | "" {
    if (!asset) return "";
    const ins = asset.voiceInstructions || "";
    if (ins.includes("女声") || ins.includes("女性")) return "female";
    if (ins.includes("男声") || ins.includes("男性")) return "male";
    const text = `${asset.name || ""} ${asset.description || ""} ${asset.lockPrompt || ""}`;
    if (/女主|少女|姑娘|师姐|师妹|女子|老妇|夫人|皇后|贵妃|公主|女孩|女性/.test(text)) return "female";
    if (/男主|少年|师兄|师弟|男子|老者|长老|老翁|男孩|男性/.test(text)) return "male";
    return "";
}

function sameScene(a: DramaShot, b: DramaShot): boolean {
    if (a.sceneAssetId && b.sceneAssetId) return a.sceneAssetId === b.sceneAssetId;
    const an = ((a as DramaShot & { sceneName?: string }).sceneName || "").trim();
    const bn = ((b as DramaShot & { sceneName?: string }).sceneName || "").trim();
    return Boolean(an && bn && an === bn);
}

function ttsSpeedTagOf(ins?: string): number {
    const m = /\[speed=([0-9]+(?:\.[0-9]+)?)\]/.exec(ins || "");
    const v = m ? Number(m[1]) : NaN;
    return Number.isFinite(v) ? v : 1.0;
}

export function analyzeDramaShots(
    shots: DramaShot[],
    options: {
        assetsById: ReadonlyMap<string, DramaAsset>;
        episodeScript?: string;
        paceStyle?: string;
        voiceMode?: string;
    },
): DramaEpisodeLintSummary {
    const sorted = [...shots].sort((a, b) => a.sortOrder - b.sortOrder);
    const paceFast = options.paceStyle === "fast";
    const maxShotSec = paceFast ? 8 : 10;
    const maxOnscreenHan = paceFast ? 22 : 24;
    const maxVoiceoverHan = paceFast ? 26 : 30;

    const rawEntries: DramaShotLintEntry[] = sorted.map((shot) => {
        const issues: DramaShotIssue[] = [];
        const assetsById = options.assetsById;
        const speakerAsset = shot.speakerAssetId ? assetsById.get(shot.speakerAssetId) : undefined;
        const speakerName = speakerAsset?.name || (shot.dialogue.trim() ? "未指定说话人" : "—");
        const isVoiceover = shot.dialogueMode === "voiceover";
        const sizeInfo = normalizeShotSizeLabel(shot.shotSize, shot.keyframePrompt, shot.cameraMove);
        const rawDur = Math.max(0.5, (shot.videoDurationMs || shot.durationSec * 1000 || 5000) / 1000);
        const trimStart = shot.trimStartSec && shot.trimStartSec > 0 ? Math.min(shot.trimStartSec, Math.max(0, rawDur - 0.3)) : 0;
        const trimEnd = shot.trimEndSec && shot.trimEndSec > trimStart + 0.25 ? Math.min(shot.trimEndSec, rawDur) : rawDur;
        const effectiveDurationSec = Math.max(0.25, trimEnd - trimStart);
        const hasVideo = Boolean(shot.videoStorageKey);
        const leadInSec = Math.max(0, (shot.dialogueStartSec ?? trimStart) - trimStart);
        const speechWindowSec = Math.max(0.3, effectiveDurationSec - leadInSec);
        const han = countHan(shot.dialogue);

        let inspectState: DramaShotLintEntry["inspectState"] = "unshot";
        if (hasVideo) {
            if (shot.inspectStatus === "passed") inspectState = "passed";
            else if (shot.inspectStatus === "unavailable") inspectState = "unavailable";
            else if (shot.inspectStatus === "pending" || shot.status === "inspecting") inspectState = "pending";
            else inspectState = "failed";
        }

        const defaultAudio = options.voiceMode || "native";
        const mode = shot.audioMode || defaultAudio;
        if (han > 0 && mode === "tts" && !shot.audioStorageKey) {
            issues.push({
                code: "missing_tts_audio",
                severity: hasVideo ? "error" : "info",
                short: hasVideo ? "缺配音音频" : "待配TTS",
                message: hasVideo ? "该镜已拍出画面且为 TTS 配音模式，但尚未生成配音音频；导出前必须先生成配音，否则哑巴片保护会拦截导出。" : "该镜尚未拍摄，TTS 配音会在正式出片管线的配音阶段自动合成（手动导出前若仍缺失，系统会拦截哑巴片）。",
            });
        }

        const hanLimit = isVoiceover ? maxVoiceoverHan : maxOnscreenHan;
        if (han > hanLimit) {
            issues.push({
                code: "dialogue_over_limit",
                severity: "error",
                short: `台词${han}字超限`,
                message: `单镜台词 ${han} 个汉字，超过${isVoiceover ? "画外音" : "出镜对白"}单镜上限 ${hanLimit} 字（${paceFast ? "快节奏" : "标准"}档建议），演员一口气说不完或被迫机器人语速；应拆成相邻短镜。`,
            });
        }
        const charsPerSecond = han > 0 ? han / speechWindowSec : 0;
        if (han > 0 && charsPerSecond > 4.5) {
            issues.push({
                code: "speech_overload_trimmed",
                severity: hasVideo ? "error" : "warn",
                short: `语速${charsPerSecond.toFixed(1)}字/s`,
                message: `${hasVideo ? "裁切后" : "按计划预估的"}发声窗口仅 ${speechWindowSec.toFixed(1)}s（已扣开口前 ${leadInSec.toFixed(1)}s），${han} 个汉字对应语速 ${charsPerSecond.toFixed(1)} 字/秒，超过自然中文对白上限 4.5 字/秒；${hasVideo ? "建议重拍加长时长或重新生成配音" : "建议在拍摄前先拆短台词或调大时长"}。`,
            });
        }

        // visualPrompt 引号台词串声（排除招式名等非发声语境引号）
        const vp = shot.visualPrompt || "";
        const quoteRe = /“([^”]+)”|「([^」]+)」/g;
        let qm: RegExpExecArray | null;
        let foreignQuote: string | null = null;
        while ((qm = quoteRe.exec(vp)) !== null) {
            const inner = (qm[1] || qm[2] || "").trim();
            if (countHan(inner) < 3) continue;
            const normInner = normalizeHanKey(inner);
            const normDialogue = normalizeHanKey(shot.dialogue);
            if (normDialogue && normInner && normDialogue.includes(normInner)) continue;
            if (hasSpeechPrefixBeforeQuote(vp, qm.index) || inner.includes("，") || inner.includes("！")) {
                foreignQuote = inner;
                break;
            }
        }
        if (!foreignQuote && vp.includes("画外") && vp.includes("：“")) {
            foreignQuote = "画外报幕台词";
        }
        if (foreignQuote) {
            issues.push({
                code: "quoted_speech_in_visual",
                severity: "warn",
                short: "画面引号串声",
                message: `画面提示词里写入了不属于本镜台词轨的引号发声内容（如「${foreignQuote.slice(0, 22)}」）。原生音频视频模型会照此配音，导致口型错配或两人抢话。`,
            });
        }

        if (cameraMoveHasCut(shot.cameraMove)) {
            issues.push({
                code: "camera_cut_word",
                severity: "warn",
                short: "运镜含切镜词",
                message: `运镜「${shot.cameraMove}」混入切镜词，模型可能在一个镜头中途跳切机位或景别；单镜应只保留一种连续运镜。`,
            });
        }

        if (/硬切黑|切黑|匹配切入|切回|跳切/.test(vp)) {
            issues.push({
                code: "editorial_cut_in_visual",
                severity: "warn",
                short: "画面含剪辑指令",
                message: "画面动作提示词夹带「硬切黑 / 匹配切入 / 切回」等剪辑转场语言，会诱导视频模型在单镜内部插黑场或切走，转场应交给分镜切换完成。",
            });
        }

        if (han > 0 && leadInSec > 2.2) {
            const preludeText = `${shot.visualPrompt || ""} ${shot.keyframePrompt || ""}`;
            const actionPrelude = (shot.dialogueMode || "onscreen") === "onscreen" && ["蹬", "迸裂", "炸开", "暴冲", "冲上", "掀起", "撞", "刺", "劈", "斩", "砸", "碎", "腾", "扑", "挥剑", "拔剑"].filter((v) => preludeText.includes(v)).length >= 2;
            if (actionPrelude) {
                issues.push({
                    code: "action_prelude_lead_in",
                    severity: "info",
                    short: `动作铺垫${leadInSec.toFixed(1)}s后开口`,
                    message: `台词在原片第 ${(shot.dialogueStartSec ?? 0).toFixed(1)}s 开口，前段画面有蹬地/裂石/暴冲等实质动作蓄势，属于刻意动作铺垫而非干站冷场；预览时确认惊呼落在慢放或动作爆点上即可。`,
                });
            } else {
                issues.push({
                    code: "long_dialogue_lead_in",
                    severity: "warn",
                    short: `开口前空${leadInSec.toFixed(1)}s`,
                    message: `台词要在原片第 ${(shot.dialogueStartSec ?? 0).toFixed(1)}s 才开口（开口前空场 ${leadInSec.toFixed(1)}s 且无强动作铺垫），容易显得拖沓冷场；剥除串声报幕后尤其要核对。`,
                });
            }
        }

        return {
            shot,
            issues,
            shotSizeLabel: sizeInfo.label,
            shotSizeFromPrompt: sizeInfo.fromPrompt,
            effectiveDurationSec,
            speechWindowSec,
            hanCount: han,
            charsPerSecond,
            speakerName,
            isVoiceover,
            hasVideo,
            inspectState,
            hasBlockingIssue: false,
            hasWarning: false,
        };
    });

    // 相邻镜头连续性规则（同景别平铺 / 跳切 / 越轴 / 光线突变）
    for (let i = 0; i < rawEntries.length; i++) {
        const cur = rawEntries[i];
        const prev = i > 0 ? rawEntries[i - 1] : null;
        const knownSize = cur.shotSizeLabel !== "未标注";
        if (prev && knownSize && cur.shotSizeLabel === prev.shotSizeLabel) {
            let run = 2;
            for (let j = i - 2; j >= 0 && rawEntries[j].shotSizeLabel === cur.shotSizeLabel; j--) run++;
            if (run >= 3) {
                cur.issues.push({
                    code: "same_size_run",
                    severity: "warn",
                    short: `同景别连排${run}镜`,
                    message: `连续 ${run} 镜都是「${cur.shotSizeLabel}」，缺少景别递进与视觉反差（建议在情绪点穿插近景/特写反应或道具细节）。`,
                });
            } else if (sameScene(prev.shot, cur.shot) && !cur.shot.continueFromPrev) {
                cur.issues.push({
                    code: "same_size_jump_cut",
                    severity: "warn",
                    short: "同景别直切",
                    message: `与上一镜同场景、同为「${cur.shotSizeLabel}」景别族且未用尾帧接力，直接对切容易产生跳切/换位突兀感（未拍与已拍交界同样需检查）；建议拉开景别差或明确机位变化。`,
                });
            }
        }

        if (prev && sameScene(prev.shot, cur.shot) && !cur.shot.continueFromPrev) {
            // 保守越轴检测：相邻两镜 staging 都明确写了角色在左/右子句且左右对调
            const leftRightChars = (staging: string) => {
                const left = new Set<string>();
                const right = new Set<string>();
                for (const clause of (staging || "").split(/[，,。；;]/)) {
                    if (clause.includes("左")) {
                        for (const c of options.assetsById.values()) {
                            if (c.kind === "character" && c.name && clause.includes(c.name)) left.add(c.name);
                        }
                    }
                    if (clause.includes("右")) {
                        for (const c of options.assetsById.values()) {
                            if (c.kind === "character" && c.name && clause.includes(c.name)) right.add(c.name);
                        }
                    }
                }
                return { left, right };
            };
            const prevStg = (prev.shot.staging || "").trim();
            const curStg = (cur.shot.staging || "").trim();
            if (prevStg && curStg) {
                const pl = leftRightChars(prevStg);
                const cl = leftRightChars(curStg);
                outer: for (const a of pl.left) {
                    for (const b of pl.right) {
                        if (a !== b && cl.left.has(b) && cl.right.has(a)) {
                            cur.issues.push({
                                code: "axis_flip_suspect",
                                severity: "warn",
                                short: "疑似越轴换位",
                                message: `与上一镜相比「${a} / ${b}」左右站位对调且未标尾帧接力，若机位未绕到轴线另一侧会造成空间方向混乱。`,
                            });
                            break outer;
                        }
                    }
                }
            }

            const prevTime = pickWords(prev.shot.lightingNote || "", TIME_OF_DAY_WORDS);
            const curTime = pickWords(cur.shot.lightingNote || "", TIME_OF_DAY_WORDS);
            if (prevTime.length && curTime.length && !curTime.some((w) => prevTime.includes(w))) {
                // 同一天内「黎明→清晨」这类渐进天色正常，跨正午/夜晚等大跳才提示
                const isGradual = (prevTime.includes("黎明") || prevTime.includes("破晓")) && curTime.includes("清晨");
                if (!isGradual) {
                    cur.issues.push({
                        code: "lighting_time_jump",
                        severity: "warn",
                        short: "时段光线跳变",
                        message: `同场景时段光线从「${prevTime.join("/")}」跳到「${curTime.join("/")}」，若剧本无时间流逝交代会穿帮。`,
                    });
                }
            }
        }

        // 说话人声线性别错配（仅 TTS 配音镜头由角色 voiceId 决定嗓音；native 原声由视频模型现场发声）
        if (cur.hanCount > 0 && cur.shot.speakerAssetId && (cur.shot.audioMode || options.voiceMode || "native") === "tts") {
            const spAsset = options.assetsById.get(cur.shot.speakerAssetId);
            if (spAsset) {
                const hint = inferGenderHint(spAsset);
                const vid = (spAsset.voiceId || "").trim().toLowerCase();
                if (hint === "female" && (!vid || MALE_VOICE_IDS.has(vid))) {
                    cur.issues.push({
                        code: "voice_gender_mismatch",
                        severity: "error",
                        short: vid ? "女声配了男嗓" : "女声未配音色",
                        message: `女性角色「${spAsset.name}」当前音色为 ${vid || "空（会落到默认男声）"}，会念成男声；请为她在资产面板选择女声。`,
                    });
                } else if (hint === "male" && FEMALE_VOICE_IDS.has(vid)) {
                    cur.issues.push({
                        code: "voice_gender_mismatch",
                        severity: cur.hasVideo ? "error" : "warn",
                        short: "男声配了女嗓",
                        message: `男性角色「${spAsset.name}」音色 ${vid} 属于女声池，会念成女声。`,
                    });
                }
                const spIns = spAsset.voiceInstructions || "";
                if (/拖长|缓慢|慢条斯理|气息从容|语速偏慢|语速较慢|沉缓/.test(spIns) && ttsSpeedTagOf(spIns) > 1.06) {
                    cur.issues.push({
                        code: "voice_speed_contradiction",
                        severity: "warn",
                        short: "语速与声线矛盾",
                        message: `「${spAsset.name}」声线描述要求拖长/缓慢，但语速标签为 ${ttsSpeedTagOf(spIns).toFixed(2)}，听起来会又急又慢自相矛盾；建议重新分配声线或手动调低 [speed]。`,
                    });
                }
            }
        }
    }

    const entries = rawEntries.map((e) => ({
        ...e,
        hasBlockingIssue: e.issues.some((x) => x.severity === "error"),
        hasWarning: e.issues.some((x) => x.severity === "warn"),
    }));

    // 整集级汇总提示
    const episodeNotes: string[] = [];
    // 1. 音色族共用（仅统计实际走 TTS 的说话人；同底层音色但语速差 >= 5% 已被区分，不误报撞声）
    const parseTtsSpeed = (ins?: string) => {
        const m = /\[speed=([0-9]+(?:\.[0-9]+)?)\]/.exec(ins || "");
        const v = m ? Number(m[1]) : NaN;
        return Number.isFinite(v) ? v : 1.0;
    };
    const voiceOwners = new Map<string, { name: string; speed: number }[]>();
    const ttsSpeakerIds = new Set<string>();
    const nativeSpeakerNames = new Set<string>();
    for (const e of entries) {
        if (e.hanCount <= 0 || !e.shot.speakerAssetId) continue;
        const mode = e.shot.audioMode || options.voiceMode || "native";
        const sp = options.assetsById.get(e.shot.speakerAssetId);
        if (mode === "tts") ttsSpeakerIds.add(e.shot.speakerAssetId);
        else if (sp && e.shot.dialogueMode !== "voiceover") nativeSpeakerNames.add(sp.name);
    }
    for (const aid of ttsSpeakerIds) {
        const a = options.assetsById.get(aid);
        if (!a || !a.voiceId || a.voiceId.startsWith("speech:")) continue;
        const fam = canonicalVoiceFamily(a.voiceId);
        if (!fam) continue;
        const list = voiceOwners.get(fam) || [];
        if (!list.some((x) => x.name === a.name)) list.push({ name: a.name, speed: parseTtsSpeed(a.voiceInstructions) });
        voiceOwners.set(fam, list);
    }
    const sharedGroups: string[] = [];
    for (const [fam, list] of voiceOwners.entries()) {
        const colliding = new Set<string>();
        for (let i = 0; i < list.length; i++) {
            for (let j = i + 1; j < list.length; j++) {
                if (Math.abs(list[i].speed - list[j].speed) < 0.05) {
                    colliding.add(list[i].name);
                    colliding.add(list[j].name);
                }
            }
        }
        if (colliding.size >= 2) sharedGroups.push(`${Array.from(colliding).join("、")}（底层音色 ${fam}）`);
    }
    if (sharedGroups.length > 0) {
        episodeNotes.push(`本集 TTS 配音角色存在「共用同一底层音色且语速接近」的撞声：${sharedGroups.join("；")}。对话容易听不出是谁在说，建议在角色资产里换不同声线。`);
    }
    if (nativeSpeakerNames.size >= 2) {
        episodeNotes.push(
            `当前项目「声音方案」为「原生对白」：${Array.from(nativeSpeakerNames).slice(0, 6).join("、")}${nativeSpeakerNames.size > 6 ? " 等" : ""} 的出镜台词由视频模型逐镜即兴发声，同一角色跨镜音色可能漂移（旁白仍走角色配音），上方音色撞车检查只对「角色配音（TTS）」镜头判定。若希望每个角色全程固定不同嗓音，可在「项目设置 → 声音方案」切换为「角色配音」。`,
        );
    }

    // 2. 剧本原台词遗漏与顺序核对（与后端一致：单镜/连续同说话人逐字包含 + 说话人一致，不做全剧碎片 bigram 放水）
    const coverage = computeScriptLineCoverage(
        options.episodeScript || "",
        entries.map((e) => ({
            dialogue: e.shot.dialogue,
            dialogueMode: e.shot.dialogueMode,
            speakerName: e.speakerName !== "未指定说话人" && e.speakerName !== "—" ? e.speakerName : "",
        })),
    );
    if (coverage.missing.length > 0) {
        const missText = coverage.missing.map((l) => `${l.speaker}：「${l.text.slice(0, 26)}」`);
        episodeNotes.push(
            `剧本中有 ${coverage.missing.length} 句原台词未逐字落到对应说话人的分镜台词轨（可能被改写、拆开塞入非本人镜头、写进画面提示词串声或直接漏拆）：${missText.slice(0, 4).join("、")}${missText.length > 4 ? " 等" : ""}。可点「重新拆镜」自动按剧本逐字对齐，或在下方手动补镜。`,
        );
    }
    if (coverage.outOfOrder) {
        episodeNotes.push("部分剧本原话已落到分镜，但出场先后顺序与剧本台词顺序不一致（疑似非线性乱序或闪回错位）；若剧本本身非倒叙插叙结构，建议点「重新拆镜」按剧本顺序重排。");
    }

    // 3. 景别标注缺失率与时长节奏
    const unlabeledCount = entries.filter((e) => e.shotSizeLabel === "未标注").length;
    if (entries.length >= 4 && unlabeledCount / entries.length > 0.5) {
        episodeNotes.push(`${entries.length} 个分镜中有 ${unlabeledCount} 个未填写标准景别字段（镜头墙已尝试从画面提示词推断）。重新拆镜可自动获得景别、机位、站位与节拍标签，让景别递进和导演节奏检查更准确。`);
    }

    const durs = entries.map((e) => Math.max(0.5, e.shot.durationSec || 4)).sort((a, b) => a - b);
    const totalPlannedSec = durs.reduce((s, x) => s + x, 0);
    const medianShotSec = durs.length ? (durs.length % 2 === 1 ? durs[(durs.length - 1) / 2] : (durs[durs.length / 2 - 1] + durs[durs.length / 2]) / 2) : 0;
    const avgShotSec = durs.length ? totalPlannedSec / durs.length : 0;
    if (entries.length >= 4) {
        const overCount = entries.filter((e) => !e.hasVideo && e.shot.durationSec > maxShotSec).length;
        if (overCount >= Math.ceil(entries.length / 3)) {
            episodeNotes.push(`有 ${overCount} 个未拍镜头计划时长超过${paceFast ? "快节奏" : "标准"}档单镜上限 ${maxShotSec}s（常见于一镜塞入「起势+交锋+结果」多个动作节拍）。短剧感更依赖 2–5s 干净短镜与明确特写爆点。`);
        }
    }

    const closeUpCount = entries.filter((e) => e.shotSizeLabel === "特写" || e.shotSizeLabel === "大特写" || e.shotSizeLabel === "近景").length;
    if (entries.length >= 6 && closeUpCount === 0) {
        episodeNotes.push("整集景别全部集中在「中景 / 全景」等中远景，没有任何近景或特写镜头承载眼神、呼吸与关键道具细节。建议在放狠话、顿悟、绝杀等情绪爆点穿插 2–3 个特写短镜。");
    }

    // 景别分布桶（按常用顺序排）
    const bucketMap = new Map<string, number>();
    for (const e of entries) bucketMap.set(e.shotSizeLabel, (bucketMap.get(e.shotSizeLabel) || 0) + 1);
    const shotSizeBuckets: DramaShotSizeBucket[] = Array.from(bucketMap.entries())
        .sort((a, b) => {
            const ia = SHOT_SIZE_ORDER.indexOf(a[0]);
            const ib = SHOT_SIZE_ORDER.indexOf(b[0]);
            return (ia < 0 ? 99 : ia) - (ib < 0 ? 99 : ib);
        })
        .map(([label, count]) => ({ label, count }));

    return {
        entries,
        totalPlannedSec,
        totalTrimmedShotSec: entries.filter((e) => e.hasVideo).reduce((s, e) => s + e.effectiveDurationSec, 0),
        avgShotSec,
        medianShotSec,
        totalDialogueHan: entries.reduce((s, e) => s + e.hanCount, 0),
        shotSizeBuckets,
        errorCount: entries.reduce((s, e) => s + e.issues.filter((x) => x.severity === "error").length, 0),
        warnCount: entries.reduce((s, e) => s + e.issues.filter((x) => x.severity === "warn").length, 0),
        scriptErrorCount: coverage.missing.length + (coverage.outOfOrder ? 1 : 0),
        riskyShotCount: entries.filter((e) => e.hasBlockingIssue || e.hasWarning).length,
        episodeNotes,
        maxShotSec,
        paceLabel: paceFast ? "快节奏（单镜≤8s，出镜≤22字）" : "标准节奏（单镜≤10s，出镜≤24字）",
    };
}
