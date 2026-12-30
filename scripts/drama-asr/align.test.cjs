const test = require("node:test");
const assert = require("node:assert/strict");
const { align, recognize } = require("./index.cjs");

function transcript(text, start = 2.4) {
    const tokens = Array.from(text, (c) => "▁" + c);
    const timestamps = tokens.map((_, i) => start + i * 0.2);
    return { text, tokens, timestamps };
}

test("silence, laughter and a missing ending cannot stand in for a line", () => {
    assert.ok(align(["你先走"], transcript("")).issue);
    assert.ok(align(["接着说"], transcript("哈哈哈哈哈")).issue);
    assert.equal(align(["我以为是风", "原来有人在敲门"], transcript("我以为是风")).truncated, true);
    assert.ok(align(["走吧", "别"], transcript("走吧")).issue);
});

test("align script syllables to speech and keep original wording", () => {
    const { cues } = align(["不要碰我的衣角", "慢点走"], transcript("不要碰我的一脚慢点走", 4.48));
    assert.equal(cues.length, 2);
    assert.ok(cues[0].start > 4.4 && cues[0].start < 4.7);
    assert.ok(cues[0].end <= cues[1].start);
});

test("multi-token Chinese characters have one onset", () => {
    const result = align(["向前", "出发"], { text:"向前出发", tokens:["▁a","b","c","▁d","▁e","▁f"], timestamps:[0.4,0.44,0.48,0.56,3.12,3.32] });
    assert.ok(result.cues[1].start > 3.1 && result.cues[1].start < 3.3);
});

test("short adjacent lines sharing a timestamp keep positive cue durations", () => {
    const result = align(["滚", "走"], { text: "滚走", tokens: ["▁滚", "▁走"], timestamps: [0.5, 0.5] });
    assert.equal(result.cues?.length, 2);
    assert.ok(result.cues[0].end > result.cues[0].start && result.cues[0].end <= result.cues[1].start);
});

test("subtitles appear on syllable onset and do not swallow long inter-line pauses", () => {
    const r = {
        text: "我这就走你先保重",
        tokens: ["▁我", "▁这", "▁就", "▁走", "▁你", "▁先", "▁保", "▁重"],
        timestamps: [0.4, 0.62, 0.84, 1.06, 4.0, 4.22, 4.44, 4.66],
    };
    // "我这就走" is 4 chars, adjust tokens length to 4+4=8
    r.text = "我这就走你先保重";
    r.tokens = ["▁我", "▁这", "▁就", "▁走", "▁你", "▁先", "▁保", "▁重"];
    r.timestamps = [0.4, 0.62, 0.84, 1.06, 4.0, 4.22, 4.44, 4.66];
    const { cues } = align(["我这就走", "你先保重"], r);
    assert.ok(cues && cues.length === 2, JSON.stringify(cues));
    assert.ok(cues[0].start >= 0 && cues[0].start <= 0.41, `cue0 start too late: ${cues[0].start}`);
    assert.ok(cues[1].start >= 3.9 && cues[1].start <= 4.01, `cue1 start too late: ${cues[1].start}`);
    assert.ok(cues[0].end <= cues[1].start && cues[0].end <= 2.0, `cue0 end spans pause: ${cues[0].end}`);
    assert.ok(cues[1].end >= 4.6 && cues[1].end <= 5.05, `cue1 end unnatural: ${cues[1].end}`);
});

test("16kHz PCM energy envelope trims subtitle tails inside silence and clamps to audio length", () => {
    const sr = 16000;
    const pcm = new Float32Array(Math.round(1.5 * sr)); // 1.5s total audio
    const fillTone = (t0, t1) => {
        for (let i = Math.round(t0 * sr); i < Math.round(t1 * sr); i++) {
            pcm[i] = 0.35 * Math.sin((2 * Math.PI * 180 * i) / sr);
        }
    };
    fillTone(0.40, 0.80); // line 1 speech ends at 0.80s
    fillTone(0.95, 1.30); // line 2 speech ends at 1.30s, audio ends 1.5s
    const r = {
        text: "往前走别回头",
        tokens: ["▁往", "▁前", "▁走", "▁别", "▁回", "▁头"],
        timestamps: [0.40, 0.52, 0.62, 0.95, 1.08, 1.20],
    };
    const { cues } = align(["往前走", "别回头"], r, pcm);
    assert.ok(cues && cues.length === 2);
    assert.ok(cues[0].end <= 0.92, `cue0 tail overshoots silence: ${cues[0].end}`);
    assert.ok(cues[0].end >= 0.78, `cue0 tail cuts speech: ${cues[0].end}`);
    assert.ok(cues[1].start <= 0.96 && cues[1].start >= 0.80, `cue1 start bad: ${cues[1].start}`);
    assert.ok(cues[1].end <= 1.5, `cue exceeds audio duration: ${cues[1].end}`);
    assert.ok(cues[1].end >= 1.25, `cue1 cuts last syllable: ${cues[1].end}`);
    assert.ok(cues[0].end <= cues[1].start);
});

test("decode a real Mandarin recording with the runtime model", { skip: !process.env.DRAMA_ASR_MODEL_DIR }, () => {
    const { readWave } = require("sherpa-onnx-node");
    const { samples, sampleRate } = readWave(process.env.DRAMA_ASR_MODEL_DIR + "/test_wavs/1.wav");
    assert.equal(sampleRate, 16000);
    const pcm = Buffer.from(samples.buffer, samples.byteOffset, samples.byteLength);
    const result = recognize({ pcm, lines: ["重点呢想谈三个问题", "首先呢就是这一轮全球金融动荡的表现"] });
    assert.equal(result.cues?.length, 2);
    assert.ok(result.cues[0].end <= result.cues[1].start && result.cues[1].start < 2.6);
});
