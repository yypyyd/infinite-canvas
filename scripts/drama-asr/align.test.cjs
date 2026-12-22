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

test("decode a real Mandarin recording with the runtime model", { skip: !process.env.DRAMA_ASR_MODEL_DIR }, () => {
    const { readWave } = require("sherpa-onnx-node");
    const { samples, sampleRate } = readWave(process.env.DRAMA_ASR_MODEL_DIR + "/test_wavs/1.wav");
    assert.equal(sampleRate, 16000);
    const pcm = Buffer.from(samples.buffer, samples.byteOffset, samples.byteLength);
    const result = recognize({ pcm, lines: ["重点呢想谈三个问题", "首先呢就是这一轮全球金融动荡的表现"] });
    assert.equal(result.cues?.length, 2);
    assert.ok(result.cues[0].end <= result.cues[1].start && result.cues[1].start < 2.6);
});
