import { expect, test } from "bun:test";
import fc from "fast-check";

import {
    findActiveMentionInPlainText,
    findActiveMentionInSegment,
    hasMentionLabel,
    normalizePastedText,
    removeAdjacentMentionLabel,
    removeMentionLabel,
    replaceTextRange,
    sortMentionLabels,
    tokenizeMentionValue,
} from "../src/app/(user)/canvas/utils/canvas-mention-editor";

test("tokenizeMentionValue handles @图片1..@图片10 without splitting 图片10 or 图1", () => {
    const labels = sortMentionLabels(["图片1", "图片2", "图片10", "视频1"]);
    const prompt = "杜胖@图片1，与分镜1末尾画面连接@视频1，林小满@图片2@图片10，城堡以图1为主@图片12。";
    const tokens = tokenizeMentionValue(prompt, labels);

    expect(tokens).toEqual([
        { type: "text", value: "杜胖@" },
        { type: "mention", label: "图片1" },
        { type: "text", value: "，与分镜1末尾画面连接@" },
        { type: "mention", label: "视频1" },
        { type: "text", value: "，林小满@" },
        { type: "mention", label: "图片2" },
        { type: "text", value: "@" },
        { type: "mention", label: "图片10" },
        { type: "text", value: "，城堡以图1为主@图片12。" },
    ]);
});

test("tokenizeMentionValue is lossless across arbitrary prompts and labels", () => {
    const labels = ["图片1", "图片2", "图片10", "视频1", "音频1", "文本1"];
    const piece = fc.constantFrom("杜胖", "@", "图片1", "图片2", "图片10", "图片12", "视频1", "图1", "，", " ", "\n", "a", "0");
    fc.assert(
        fc.property(
            fc.array(piece, { maxLength: 30 }).map((parts) => parts.join("")),
            (text) => {
                const tokens = tokenizeMentionValue(text, labels);
                const rebuilt = tokens.map((token) => (token.type === "mention" ? token.label : token.value)).join("");
                expect(rebuilt).toBe(text);
            },
        ),
        { numRuns: 300 },
    );
});

test("hasMentionLabel and removeMentionLabel respect digit boundaries", () => {
    expect(hasMentionLabel("杜胖@图片1，你好", "图片1")).toBe(true);
    expect(hasMentionLabel("杜胖@图片10，你好", "图片1")).toBe(false);
    expect(hasMentionLabel("杜胖@图片10，你好", "图片10")).toBe(true);
    expect(removeMentionLabel("图片10 和 图片1 你好", "图片1")).toBe("图片10 和 你好");
    expect(removeMentionLabel("帮我把图片1 改成夜景", "图片1")).toBe("帮我把 改成夜景");
});

test("findActiveMentionInPlainText triggers after Chinese, punctuation, and chips, but never across resolved chips or punctuation", () => {
    const labels = ["图片1", "图片2", "图片10", "视频1"];
    expect(findActiveMentionInPlainText("杜胖@", 3, labels)).toEqual({ start: 2, end: 3, query: "" });
    expect(findActiveMentionInPlainText("杜胖@图", 4, labels)).toEqual({ start: 2, end: 4, query: "图" });
    expect(findActiveMentionInPlainText("杜胖@图片1@", 7, labels)).toEqual({ start: 6, end: 7, query: "" });
    expect(findActiveMentionInPlainText("杜胖@图片1", 6, labels)).toBeNull();
    expect(findActiveMentionInPlainText("连接@视频1，九个人", 10, labels)).toBeNull();
    expect(findActiveMentionInSegment("@图片2你好", 0, labels)).toBeNull();
    expect(findActiveMentionInSegment("@图片1", 0, labels)).toEqual({ start: 0, end: 4, query: "图片1" });
});

test("removeAdjacentMentionLabel deletes complete chips even next to @ or Chinese text", () => {
    const labels = ["图片1", "图片10"];
    expect(removeAdjacentMentionLabel("杜胖@图片1，你好", 6, labels, "Backspace")).toEqual({ next: "杜胖@，你好", caret: 3 });
    expect(removeAdjacentMentionLabel("杜胖@图片10 ", 8, labels, "Backspace")).toEqual({ next: "杜胖@", caret: 3 });
    expect(removeAdjacentMentionLabel("杜胖@图片1，你好", 3, labels, "Delete")).toEqual({ next: "杜胖@，你好", caret: 3 });
    expect(removeAdjacentMentionLabel("杜胖@图片12", 6, labels, "Backspace")).toBeNull();
});

test("replaceTextRange and normalizePastedText preserve caret offsets cleanly", () => {
    expect(replaceTextRange("杜胖@图片1，@林小满", 7, 8, "图片2 ")).toEqual({ next: "杜胖@图片1，图片2 林小满", caret: 11 });
    expect(normalizePastedText("第一行\r\n第二行\r第三行")).toBe("第一行\n第二行\n第三行");
});
