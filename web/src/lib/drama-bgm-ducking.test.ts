import { describe, expect, test } from "bun:test";
import { buildDramaBgmDuckIntervals, dramaBgmGainAt } from "./drama-bgm-ducking";

describe("漫剧 BGM 人声避让", () => {
    const items = [
        {
            startSec: 0,
            endSec: 4,
            trimStartSec: 0,
            dialogueStartSec: 0.5,
            dialogue: "你竟敢背叛宗门，今日我绝不饶你。",
            subtitles: [{ text: "你竟敢背叛宗门", startSec: 0.5, endSec: 2.5 }],
        },
        {
            startSec: 4,
            endSec: 7,
            trimStartSec: 2, // 原片 2s 处裁入，成片从 4s 开始
            dialogueStartSec: 2.2,
            dialogue: "师兄且慢动手。",
            subtitles: [{ text: "师兄且慢动手", startSec: 2.2, endSec: 3.6 }],
        },
    ];

    test("按字幕生成全局人声区间并合并间隙过短的段落", () => {
        const intervals = buildDramaBgmDuckIntervals(items, { mergeGapSec: 0.7, padSec: 0.25 });
        // 第一段字幕 0.5..2.5 ± 0.25 => 0.25..2.75；第二段原片 2.2..3.6 减去裁切 2s，加片头偏移 4 => 4.2..5.6 ± 0.25 => 3.95..5.85
        // 2.75 与 3.95 间隔 1.2s > 0.7s，不合并
        expect(intervals.length).toBe(2);
        expect(intervals[0].start).toBeCloseTo(0.25, 2);
        expect(intervals[0].end).toBeCloseTo(2.75, 2);
        expect(intervals[1].start).toBeCloseTo(3.95, 2);
        expect(intervals[1].end).toBeCloseTo(5.85, 2);
    });

    test("对白时压低 BGM，间隙与纯动作段落恢复基准音量且边界平滑", () => {
        const intervals = buildDramaBgmDuckIntervals(items, { mergeGapSec: 0.7, padSec: 0.25 });
        const base = 0.22;
        expect(dramaBgmGainAt(1.5, intervals, base)).toBeCloseTo(base * 0.32, 3);
        expect(dramaBgmGainAt(3.35, intervals, base)).toBeCloseTo(base, 3); // 两段之间的纯动作间隙
        expect(dramaBgmGainAt(0.0, intervals, base)).toBeCloseTo(base, 3); // 0.25 - fade(0.28) 之前
        const midFade = dramaBgmGainAt(0.25 - 0.14, intervals, base);
        expect(midFade).toBeGreaterThan(base * 0.32);
        expect(midFade).toBeLessThan(base);
        expect(dramaBgmGainAt(100, intervals, base)).toBeCloseTo(base, 3);
    });

    test("无字幕时按台词字数和开口时间估算发声窗口", () => {
        const intervals = buildDramaBgmDuckIntervals([{ startSec: 10, endSec: 16, trimStartSec: 1, dialogueStartSec: 1.5, dialogue: "一二三四五六七八九十" }]);
        expect(intervals.length).toBe(1);
        expect(intervals[0].start).toBeLessThanOrEqual(10.6);
        expect(intervals[0].end).toBeGreaterThanOrEqual(13);
    });
});
