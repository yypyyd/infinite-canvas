import { expect, test } from "bun:test";
import { subtitleAtTime, wrapSubtitleLines } from "../src/lib/browser-video-compose";

const cues = [
    { text: "先停下", startSec: 1.25, endSec: 3.2 },
    { text: "再向前", startSec: 3.2, endSec: 4.8 },
];

test("竖屏换行不会让短尾单字独占一行", () => {
    for (const text of ["这是今天第二次测试字幕的表现", "首先呢就是这一轮全球金融动荡的表现"]) {
        const lines = wrapSubtitleLines(text, true);
        expect(lines.join("")).toBe(text);
        expect(lines.every((s) => s.length >= 4 && s.length <= 13)).toBe(true);
    }
});

test("相邻字幕的边界只显示新的一句", () => {
    expect(subtitleAtTime(cues, 0)).toBe("");
    expect(subtitleAtTime(cues, 3.2 - 1 / 30)).toBe("先停下");
    expect(subtitleAtTime(cues, 3.2)).toBe("再向前");
    expect(subtitleAtTime(cues, 4.8)).toBe("");
});

test("预览与导出按原片时钟命中裁切后的字幕", () => {
    const trimStart = 1.7;
    for (let frame = 0; frame < 96; frame++) {
        const text = subtitleAtTime(cues, trimStart + frame / 30);
        expect(text).toBe(frame < 45 ? "先停下" : frame < 93 ? "再向前" : "");
    }
});
