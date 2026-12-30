// Only the local API process supplies 16 kHz mono float32 PCM and script lines.
const fs = require("node:fs");
const path = require("node:path");
const { diffArrays } = require("diff");
const { pinyin } = require("pinyin-pro");

function phones(text) {
    const clean = text.normalize("NFKC").replace(/[^\p{L}\p{N}]/gu, "").toLowerCase();
    return pinyin(clean, { type: "array", toneType: "none", nonZh: "consecutive" });
}

// The Chinese byte-BPE vocabulary marks the first token of each character with ▁.
// Keep script spelling and align only matching syllables, including homophones.
function energyEnvelope(pcm, sampleRate = 16000, hopSec = 0.02) {
    if (!(pcm instanceof Float32Array) || pcm.length < sampleRate * 0.5) return null;
    const hop = Math.round(sampleRate * hopSec);
    const nFrames = Math.floor(pcm.length / hop);
    if (nFrames < 10) return null;
    const db = new Float32Array(nFrames);
    for (let f = 0; f < nFrames; f++) {
        let sum = 0;
        const base = f * hop;
        for (let i = 0; i < hop; i++) {
            const v = pcm[base + i];
            sum += v * v;
        }
        db[f] = 20 * Math.log10(Math.sqrt(sum / hop) + 1e-6);
    }
    const sorted = Array.from(db).sort((a, b) => a - b);
    const floor = sorted[Math.floor(sorted.length * 0.2)];
    const peak = sorted[Math.floor(sorted.length * 0.85)];
    if (peak - floor < 8) return null; // 信号过平，不强行按能量裁剪
    const thresh = Math.max(floor + 7, peak - 28);
    const active = Array.from(db, (v) => v >= thresh);
    return { active, hopSec, duration: pcm.length / sampleRate };
}

function envelopeStart(env, winStart, winEnd) {
    const a = Math.max(0, Math.floor(winStart / env.hopSec));
    const b = Math.min(env.active.length, Math.ceil(winEnd / env.hopSec));
    for (let f = a; f < b; f++) {
        if (env.active[f]) return f * env.hopSec;
    }
    return null;
}

function envelopeEnd(env, winStart, winEnd) {
    const a = Math.max(0, Math.floor(winStart / env.hopSec));
    const b = Math.min(env.active.length, Math.ceil(winEnd / env.hopSec));
    for (let f = b - 1; f >= a; f--) {
        if (env.active[f]) return (f + 1) * env.hopSec;
    }
    return null;
}

// pcm（可选）为 16kHz 单声道 Float32Array，用于在静音谷底收紧首尾并与实际音频总长相夹取。
function align(lines, result, pcm) {
    const spoken = phones(result.text);
    const starts = result.timestamps.filter((_, i) => result.tokens[i].startsWith("▁"));
    const expected = lines.map(phones);
    const words = expected.flat();
    if (!spoken.length) return { issue: "未识别到台词" };
    if (!words.length || !starts.length || Math.abs(starts.length - spoken.length) > Math.max(2, spoken.length * 0.15)) {
        return { issue: "语音时间戳不可靠，请复核" };
    }
    const matches = [];
    let x = 0, y = 0, missing = 0, totalRemoved = 0, lastMatchedWord = -1;
    for (const part of diffArrays(words, spoken)) {
        if (part.removed) {
            missing = Math.max(missing, part.count);
            totalRemoved += part.count;
            x += part.count;
        } else if (part.added) {
            y += part.count;
        } else {
            for (let i = 0; i < part.count; i++) {
                matches[x++] = starts[Math.floor(y++ * starts.length / spoken.length)];
            }
            lastMatchedWord = x - 1;
        }
    }
    const missingTail = Math.max(0, words.length - 1 - lastMatchedWord);
    const matched = matches.filter(Number.isFinite).length;
    if (matched >= 4 && missingTail >= 4 && matched >= spoken.length * 0.85) {
        return { issue: "对白末尾缺少整段台词", truncated: true };
    }
    if (missing >= 3 || totalRemoved >= 5 || matched < Math.max(words.length, spoken.length) * 0.75) {
        return { issue: "疑似漏词、错词或多余人声，请复核原声" };
    }
    const lineHits = [];
    let offset = 0;
    for (const line of expected) {
        const hits = matches.slice(offset, offset + line.length).filter(Number.isFinite);
        offset += line.length;
        if (!hits.length || hits.length < line.length * 0.65) return { issue: "有整句台词未能可靠对齐" };
        lineHits.push(hits);
    }
    const deltas = starts.slice(1).map((t, i) => t - starts[i]).filter((d) => d > 0.05 && d < 0.8).sort((a, b) => a - b);
    const medianDelta = deltas.length ? deltas[Math.floor(deltas.length / 2)] : 0.2;
    const tailHold = Math.min(0.34, Math.max(0.18, medianDelta * 0.95));

    const env = energyEnvelope(pcm);
    const cues = [];
    let prevSpeechEnd = 0;
    for (let i = 0; i < lineHits.length; i++) {
        const hits = lineHits[i];
        const h0 = hits[0], hl = hits[hits.length - 1];
        const minStart = i === 0 ? 0 : cues[i - 1].start + 0.12;
        let start = Math.max(minStart, h0 - 0.01);
        let end = Math.max(start + 0.16, hl + tailHold);
        if (i + 1 < lineHits.length && lineHits[i + 1].length) {
            const nextOnset = lineHits[i + 1][0];
            // 相邻句之间的长间隙取中点分界，不整段塞给前一句
            const gapMid = (hl + nextOnset) / 2;
            end = Math.min(end, Math.max(start + 0.14, gapMid));
        }
        if (env) {
            const prevLimit = i === 0 ? 0 : Math.max(minStart, prevSpeechEnd + 0.01);
            const sLow = Math.max(prevLimit, h0 - 0.14);
            const sHigh = Math.min(nextBound(i, lineHits, hl), h0 + 0.12);
            const fs = sHigh > sLow ? envelopeStart(env, sLow, sHigh) : null;
            if (fs !== null && fs >= prevLimit - 0.001) {
                start = Math.max(minStart, Math.max(prevLimit, fs - 0.04));
            }
            start = Math.max(minStart, Math.min(start, env.duration - 0.08));
            const nextOnset = i + 1 < lineHits.length && lineHits[i + 1].length ? lineHits[i + 1][0] : env.duration;
            const eLow = Math.max(start + 0.12, hl - 0.06);
            const eHigh = Math.min(env.duration, Math.max(eLow + 0.05, Math.min(nextOnset - 0.04, hl + 0.75)));
            const le = eHigh > eLow ? envelopeEnd(env, eLow, eHigh) : null;
            if (le !== null) {
                // 包络既允许把字幕尾提前收，也允许在 hl+0.45 安全窗内顺延覆盖长拖腔尾音
                end = Math.min(env.duration, Math.max(start + 0.1, Math.min(le + 0.06, Math.max(end, hl + 0.45))));
                if (end < hl) end = Math.min(env.duration, hl + 0.05);
            } else {
                end = Math.min(env.duration, end);
            }
            prevSpeechEnd = end;
        }
        cues.push({ start, end });
        if (env) cues[i].end = Math.min(cues[i].end, env.duration);
    }
    for (let i = 0; i < cues.length; i++) {
        if (i + 1 < cues.length) {
            cues[i + 1].start = Math.max(cues[i].start + 0.12, cues[i + 1].start);
            cues[i].end = Math.min(cues[i].end, cues[i + 1].start);
        }
        if (cues[i].end <= cues[i].start) cues[i].end = cues[i].start + 0.08;
    }
    for (const c of cues) {
        c.start = Math.max(0, Math.round(c.start * 100) / 100);
        c.end = Math.round(Math.max(c.start + 0.06, c.end) * 100) / 100;
    }
    if (env) {
        for (const c of cues) c.end = Math.min(Math.round(env.duration * 100) / 100, c.end);
    }
    return { cues };
}

function nextBound(i, lineHits, hl) {
    return i + 1 < lineHits.length && lineHits[i + 1].length ? lineHits[i + 1][0] - 0.02 : hl + 0.8;
}

function recognize(input) {
    const { OfflineRecognizer } = require("sherpa-onnx-node");
    const dir = process.env.DRAMA_ASR_MODEL_DIR || path.join(__dirname, "model");
    const asr = new OfflineRecognizer({
        featConfig: { sampleRate: 16000, featureDim: 80 },
        modelConfig: {
            zipformerCtc: { model: path.join(dir, "model.int8.onnx") },
            tokens: path.join(dir, "tokens.txt"),
            numThreads: 2, provider: "cpu", debug: 0,
        },
    });
    const pcm = Buffer.from(input.pcm, "base64");
    const samples = new Float32Array(pcm.buffer, pcm.byteOffset, pcm.length / 4);
    const stream = asr.createStream();
    stream.acceptWaveform({ sampleRate: 16000, samples });
    asr.decode(stream);
    const result = asr.getResult(stream);
    if (!input.lines?.length) return { text: result.text };
    return { text: result.text, ...align(input.lines, result, samples) };
}

if (require.main === module) {
    const output = recognize(JSON.parse(fs.readFileSync(0, "utf8")));
    process.stdout.write(JSON.stringify(output), () => { process.exitCode = 0; });
}
module.exports = { align, recognize };
