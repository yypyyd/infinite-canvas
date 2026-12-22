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
function align(lines, result) {
    const spoken = phones(result.text);
    const starts = result.timestamps.filter((_, i) => result.tokens[i].startsWith("▁"));
    const expected = lines.map(phones);
    const words = expected.flat();
    if (!spoken.length) return { issue: "未识别到台词" };
    if (!words.length || !starts.length || Math.abs(starts.length - spoken.length) > Math.max(2, spoken.length * 0.15)) {
        return { issue: "语音时间戳不可靠，请复核" };
    }
    const matches = [];
    let x = 0, y = 0, missing = 0;
    for (const part of diffArrays(words, spoken)) {
        if (part.removed) {
            missing = Math.max(missing, part.count);
            x += part.count;
        } else if (part.added) {
            y += part.count;
        } else {
            for (let i = 0; i < part.count; i++) {
                matches[x++] = starts[Math.floor(y++ * starts.length / spoken.length)];
            }
        }
    }
    const matched = matches.filter(Number.isFinite).length;
    if (matched >= 4 && words.length - matches.length >= 4 && matched >= spoken.length * 0.85) {
        return { issue: "对白末尾缺少整段台词", truncated: true };
    }
    if (missing >= 3 || matched < Math.max(words.length, spoken.length) * 0.75) {
        return { issue: "疑似漏词、错词或多余人声，请复核原声" };
    }
    const cues = [];
    let offset = 0;
    for (const line of expected) {
        const hits = matches.slice(offset, offset + line.length).filter(Number.isFinite);
        offset += line.length;
        if (!hits.length || hits.length < line.length * 0.65) return { issue: "有整句台词未能可靠对齐" };
        const prevEnd = cues.length ? cues.at(-1).start + 0.12 : 0;
        const start = Math.max(prevEnd, hits[0] + 0.08);
        const end = Math.max(start + 0.32, hits.at(-1) + 0.38);
        if (cues.length) cues.at(-1).end = Math.min(cues.at(-1).end, start);
        cues.push({ start, end });
    }
    return { cues };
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
    const stream = asr.createStream();
    stream.acceptWaveform({ sampleRate: 16000, samples: new Float32Array(pcm.buffer, pcm.byteOffset, pcm.length / 4) });
    asr.decode(stream);
    const result = asr.getResult(stream);
    if (!input.lines?.length) return { text: result.text };
    return { text: result.text, ...align(input.lines, result) };
}

if (require.main === module) {
    const output = recognize(JSON.parse(fs.readFileSync(0, "utf8")));
    process.stdout.write(JSON.stringify(output), () => { process.exitCode = 0; });
}
module.exports = { align, recognize };
