import { expect, test } from "bun:test";
import fc from "fast-check";
import { CanvasNodeType as Kind, type CanvasNodeData, type CanvasConnection, type CanvasAssistantMessage } from "../src/app/(user)/canvas/types";
import { indexCanvasResources } from "../src/app/(user)/canvas/utils/canvas-resource-references";
import { buildNodeGenerationContext, buildNodeGenerationInputs, filterNodeGenerationInputs } from "../src/app/(user)/canvas/components/canvas-node-generation";
import {
    arrangeFlowRects,
    arrangeRects,
    computeAgentMediaOrigin,
    computeSafeArea,
    findFreeSlot,
    fitRectInSafeArea,
    gridColumnsForCount,
    rectsOverlap,
    resolveVerticalResizeOverlaps,
    viewportAnimationDuration,
    type AgentLayoutNode,
} from "../src/app/(user)/canvas/utils/canvas-layout";
import { createAgentPatch, revertAgentPatches } from "../src/app/(user)/canvas/utils/canvas-agent-undo";
import { connectionBounds } from "../src/app/(user)/canvas/utils/canvas-connection-bounds";
import type { AgentSessionTimeline } from "../src/services/api/agent";
import { assistantMessageIsActive, reduceAgentEvent, replayAgentTimeline } from "../src/app/(user)/canvas/utils/canvas-agent-events";
import { requestCreditQuote, type PricingRule } from "../src/constant/credits";
import { normalizeVideoRatio, resolveVideoSettings, videoOutputSize } from "../src/lib/video-format";

const coord = fc.integer({ min: -5000, max: 5000 });
const size = fc.integer({ min: 1, max: 1000 });
const rect = fc.record({ x: coord, y: coord, width: size, height: size });
const gap = fc.integer({ min: 0, max: 64 });
const media = fc.constantFrom(Kind.Audio, Kind.Image, Kind.Text, Kind.Video);
function node(id: string, type: Kind, content = id): CanvasNodeData {
    return { id, type, title: id, metadata: { content }, position: { x: 0, y: 0 }, width: 128, height: 128 };
}
function edge(fromNodeId: string, toNodeId: string): CanvasConnection {
    return { id: `${fromNodeId}-${toNodeId}`, fromNodeId, toNodeId };
}
const graph = fc.array(fc.tuple(fc.oneof(media, fc.constant(Kind.Config)), fc.boolean()), { minLength: 1, maxLength: 18 }).chain((items) => {
    const nodes = items.map(([type, present], i) => node(String(i), type, present ? `v${i}` : ""));
    const id = fc.integer({ min: 0, max: items.length }).map(String); // Also exercise dangling endpoints.
    return fc
        .uniqueArray(
            fc.tuple(id, id).map(([a, b]) => edge(a, b)),
            { selector: (e) => e.id, maxLength: 45 },
        )
        .map((connections) => ({ nodes, connections }));
});

test("76a4e7c: ordered config siblings take priority, only mentions may fall back to self", () => {
    fc.assert(
        fc.property(graph, ({ nodes, connections }) => {
            const index = indexCanvasResources(nodes, connections);
            const find = (id: string) => nodes.find((n) => n.id === id);
            const usable = (n?: CanvasNodeData) => n && n.type !== Kind.Config && n.metadata?.content;
            const incoming = (id?: string) => connections.filter((e) => e.toNodeId === id && usable(find(e.fromNodeId))).map((e) => e.fromNodeId);
            for (const n of nodes) {
                const config = connections.find((e) => e.fromNodeId === n.id && find(e.toNodeId)?.type === Kind.Config);
                const others = incoming(config?.toNodeId).filter((id) => id !== n.id);
                const expected = others.length ? others : incoming(n.id);
                expect(buildNodeGenerationInputs(index.generationNodes(n.id)).map((r) => r.nodeId)).toEqual(expected);
                expect(index.mentions(n.id).map((r) => r.nodeId)).toEqual(expected.length || !usable(n) ? expected : [n.id]);
            }
        }),
        { numRuns: 400 },
    );
});

test("b14fb48: media limits are stable, ordered and do not count text", () => {
    fc.assert(
        fc.property(fc.array(media), fc.nat(5), fc.nat(5), fc.nat(5), fc.nat(8), (types, image, video, audio, total) => {
            const inputs = buildNodeGenerationInputs(types.map((type, i) => node(String(i), type)));
            const caps = { image: !!image, video: !!video, audio: !!audio, maxImages: image, maxVideos: video, maxAudios: audio, maxMedia: total };
            const limited = filterNodeGenerationInputs(inputs, caps);
            const remaining = { image, video, audio };
            const expected = inputs.filter(({ type }) => type === "text" || remaining[type]-- > 0);
            const keep = expected.filter((r) => r.type !== "text").slice(0, total || Infinity);
            expect(limited).toEqual(expected.filter((r) => r.type === "text" || keep.includes(r)));
            expect(filterNodeGenerationInputs(limited, caps)).toEqual(limited);
        }),
    );
});

test("468cd97: keyframes have their own order and repeated tokens never duplicate media", () => {
    fc.assert(
        fc.property(fc.shuffledSubarray(["a", "b", "c", "d"], { minLength: 1 }), fc.integer({ min: 1, max: 5 }), (frames, repeats) => {
            const ids = ["a", "b", "c", "d"];
            const prompt = ids.map((id) => `@[node:${id}]`).join(" ");
            const config = node("cfg", Kind.Config);
            config.metadata = { composerContent: prompt, videoKeyframeIds: frames };
            const result = buildNodeGenerationContext(
                "cfg",
                [config, ...ids.map((id) => node(id, Kind.Image))],
                ids.map((id) => edge(id, "cfg")),
                prompt.repeat(repeats),
                { image: true, video: false, audio: false, referenceMode: "mixed" },
            );
            const refs = ids.filter((id) => !frames.includes(id));
            const labels = ids.map((id) => (!frames.includes(id) ? `@image${refs.indexOf(id) + 1}` : frames[0] === id ? "首帧" : frames.at(-1) === id ? "尾帧" : `中间帧 ${frames.indexOf(id)}`));
            expect(result.prompt).toBe(labels.join(" ").repeat(repeats));
            expect(result.referenceImages.map((r) => r.id)).toEqual(ids);
        }),
    );
});

test("delete + undo preserves drawing order, media and connection order after JSON round trip", () => {
    fc.assert(
        fc.property(graph, fc.array(fc.boolean()), ({ nodes, connections }, mask) => {
            const ids = new Set(
                nodes
                    .filter((_, i) => mask[i])
                    .reverse()
                    .map((n) => n.id),
            );
            const valid = connections.filter((e) => +e.fromNodeId < nodes.length && +e.toNodeId < nodes.length);
            const before = { nodes, connections: valid };
            const after = { nodes: nodes.filter((n) => !ids.has(n.id)), connections: valid.filter((e) => !ids.has(e.fromNodeId) && !ids.has(e.toNodeId)) };
            const patch = createAgentPatch("canvas.delete", { callId: "c", status: "success", nodeIds: [...ids] }, before, after);
            expect(revertAgentPatches(after, [JSON.parse(JSON.stringify(patch))])).toEqual(before);
        }),
        { numRuns: 400 },
    );
});

test("saved deletion receipts keep their node and edge fields across a deployment", () => {
    fc.assert(
        fc.property(fc.string({ minLength: 1 }), (content) => {
            const image = node("photo", Kind.Image, content);
            const config = node("cfg", Kind.Config);
            const link = edge(image.id, config.id);
            const before = { nodes: [config, image], connections: [link] };
            const after = { nodes: [config], connections: [] };
            const saved = { nodes: [{ id: image.id, kind: "deleted" as const, before: image }], addedConnections: [], removedConnections: [link] };
            expect(revertAgentPatches(after, [saved])).toEqual(before);
            const patch = createAgentPatch("canvas.delete", { callId: "c", status: "success", nodeIds: [image.id] }, before, after);
            expect(patch.nodes[0]).toMatchObject(saved.nodes[0]);
            expect(patch.removedConnections[0]).toMatchObject(link);
            const edited = { nodes: [config, node(image.id, Kind.Image, content + "!")], connections: [] };
            const snapshot = structuredClone(edited);
            expect(() => revertAgentPatches(edited, [patch])).toThrow();
            expect(edited).toEqual(snapshot);
        }),
    );
});

test("6502c5a: repeated edits of the same node have a single inverse and new edges block the entire undo", () => {
    fc.assert(
        fc.property(coord, size, fc.integer({ min: 2, max: 10 }), (x, width, count) => {
            const before = { nodes: [node("a", Kind.Text)], connections: [] };
            const after = { nodes: [{ ...before.nodes[0], position: { x, y: 0 }, width }, node("b", Kind.Image)], connections: [] };
            const patch = createAgentPatch("canvas.apply_ops", { callId: "c", status: "success", nodeIds: [...Array(count).fill("a"), "b"] }, before, after);
            expect(revertAgentPatches(after, [patch])).toEqual(before);
            const edited = { ...after, connections: [edge("a", "b")] };
            const copy = structuredClone(edited);
            expect(() => revertAgentPatches(edited, [patch])).toThrow();
            expect(edited).toEqual(copy);
        }),
    );
});

test("c02ef5c: grid and linear layouts preserve size and separate every pair", () => {
    fc.assert(
        fc.property(fc.array(rect, { minLength: 1, maxLength: 50 }), fc.constantFrom("horizontal", "vertical", "grid"), gap, (items, mode, spacing) => {
            const placed = arrangeRects(items, mode, spacing);
            expect(placed.map(({ width, height }) => [width, height])).toEqual(items.map(({ width, height }) => [width, height]));
            expect(placed[0].x).toBe(Math.min(...items.map((r) => r.x)));
            expect(placed[0].y).toBe(Math.min(...items.map((r) => r.y)));
            for (const [i, a] of placed.entries())
                for (const b of placed.slice(i + 1)) {
                    expect(a.x + a.width + spacing <= b.x || a.y + a.height + spacing <= b.y).toBe(true);
                }
        }),
    );
});

test("c02ef5c: a chain beyond the previous 500-step cap always ends at a free slot", () => {
    fc.assert(
        fc.property(rect, gap, fc.constantFrom("right", "down", "left", "up"), fc.integer({ min: 501, max: 650 }), (r, g, direction, length) => {
            const dx = direction === "left" ? -1 : direction === "right" ? 1 : 0;
            const dy = direction === "up" ? -1 : direction === "down" ? 1 : 0;
            const at = (i: number) => ({ ...r, x: r.x + i * dx * (r.width + g), y: r.y + i * dy * (r.height + g) });
            const obstacles = Array.from({ length }, (_, i) => at(i));
            const result = { ...r, ...findFreeSlot(r, obstacles, direction, g) };
            expect(result).toEqual(at(length));
            expect(obstacles.some((o) => rectsOverlap(result, o))).toBe(false);
        }),
        { numRuns: 24 },
    );
});

test("c02ef5c: fit centers the view within the safe area with bounded animation time", () => {
    fc.assert(
        fc.property(rect, size, size, size, (r, width, height, inset) => {
            const area = computeSafeArea(width, height, { right: inset, top: 112, bottom: 80 });
            const view = fitRectInSafeArea(r, area);
            expect(view.x + (r.x + r.width / 2) * view.k).toBeCloseTo((area.left + area.right) / 2);
            expect(view.y + (r.y + r.height / 2) * view.k).toBeCloseTo((area.top + area.bottom) / 2);
            const ms = viewportAnimationDuration({ x: 0, y: 0, k: 1 }, view, area);
            expect(ms >= 200 && ms <= 600).toBe(true);
        }),
    );
});

test("terminal run events close pending questions and confirmations", () => {
    fc.assert(
        fc.property(fc.constantFrom("run.completed", "run.failed", "run.cancelled", "tool.reverted"), fc.constantFrom("pending", "answering", "failed"), fc.uuid(), (type, status, callId) => {
            const message: CanvasAssistantMessage = {
                id: "m",
                role: "assistant",
                mode: "ask",
                text: "",
                isLoading: true,
                confirmation: { runId: "r", callId, name: "canvas.delete", arguments: { nodeIds: ["a"] }, status: "pending" },
                stages: [
                    { kind: "ask", label: "", status: "pending", ask: { runId: "r", callId: "ask", question: "?", options: [], status } },
                    { kind: "delete", callId, label: "", status: "pending" },
                ],
            };
            const result = reduceAgentEvent(message, { id: "e", runId: "r", type, sequence: 8, data: {}, createdAt: new Date(0).toISOString() }, "r", []);
            expect(assistantMessageIsActive(result)).toBe(false);
            expect(result.stages?.[1].status).toBe("failed");
        }),
    );
});

test("0448f88, 1dddda3, de461e6: rounded video dimensions retain orientation and switching models clamps settings", () => {
    fc.assert(
        fc.property(fc.constantFrom("9:16", "16:9"), fc.constantFrom("480p", "720p", "1080p", "4k"), fc.integer({ min: 1, max: 600 }), (ratio, resolution, seconds) => {
            const size = videoOutputSize(resolution, ratio);
            expect(normalizeVideoRatio(size)).toBe(ratio);
            const settings = resolveVideoSettings({ size, vquality: "unsupported", videoSeconds: "0" }, { id: "test", resolutionTiers: [resolution], durations: [seconds] });
            expect([settings.ratio, settings.resolution, settings.seconds]).toEqual([ratio, resolution, seconds]);
        }),
    );
});

test("6f15267, 70a4b32: first applicable price wins, flat video charges are independent of duration", () => {
    fc.assert(
        fc.property(fc.nat(1000), fc.integer({ min: 1, max: 600 }), fc.boolean(), (credits, count, perSecond) => {
            const rule: PricingRule = { model: "m", modality: "video", operation: "generation", unit: perSecond ? "second" : "request", resolutionTier: "720p", credits };
            const pricingRules = [{ ...rule, enabled: false }, { ...rule, resolutionTier: "480p" }, rule, { ...rule, credits: credits + 1 }];
            expect(requestCreditQuote({ pricingRules, model: "m", modality: "video", count, resolution: "720p" })).toEqual({ matched: true, credits: credits * (perSecond ? count : 1) });
        }),
    );
});

test("connection bounds contain the cubic even when the target is behind the source", () => {
    fc.assert(
        fc.property(rect, rect, fc.integer({ min: 0, max: 1024 }), (a, b, step) => {
            const bounds = connectionBounds({ ...node("a", Kind.Text), position: a, ...a }, { ...node("b", Kind.Image), position: b, ...b });
            const t = step / 1024,
                u = 1 - t;
            const x0 = a.x + a.width,
                y0 = a.y + a.height / 2,
                y1 = b.y + b.height / 2;
            const c = Math.max(50, Math.abs(x0 - b.x) / 2);
            const x = u ** 3 * x0 + 3 * u * u * t * (x0 + c) + 3 * u * t * t * (b.x - c) + t ** 3 * b.x;
            const y = (u ** 3 + 3 * u * u * t) * y0 + (3 * u * t * t + t ** 3) * y1;
            expect(bounds.left <= x && x <= bounds.right && bounds.top <= y && y <= bounds.bottom).toBe(true);
        }),
    );
});

test("terminal timeline replay drops stale loading state and preserves ordered unique references", () => {
    fc.assert(
        fc.property(fc.array(fc.constantFrom("a", "b", "missing")), fc.constantFrom("completed", "failed", "cancelled"), fc.string({ minLength: 1 }), (ids, status, content) => {
            const timeline = {
                messages: [{ role: "user", id: "q", content }],
                runs: [{ run: { id: "r", status }, messageId: "q", referenceNodeIds: ids, events: [{ type: "message.stream", sequence: 1, data: { content } }] }],
            } as AgentSessionTimeline;
            const [user, reply] = replayAgentTimeline(timeline, [node("b", Kind.Image), node("a", Kind.Text)]);
            expect(user.references?.map((r) => r.id)).toEqual([...new Set(ids)].filter((id) => id !== "missing"));
            expect(assistantMessageIsActive(reply)).toBe(false);
            expect(reply.text).toBe(content);
        }),
    );
});

test("agent 2D stage layout stacks siblings vertically, keeps audio below, and aligns continuation videos", () => {
    const runId = "run-1";
    const nodes: AgentLayoutNode[] = [{ id: "script", type: "text", x: 0, y: 0, width: 340, height: 480, runId }];
    const push = (next: AgentLayoutNode) => {
        nodes.push(next);
        return next;
    };

    const char1Pos = computeAgentMediaOrigin({ type: "image", runId, sourceNodeIds: [], blockWidth: 360, blockHeight: 640, nodes, viewportCenter: { x: 400, y: 300 } });
    const char1 = push({ id: "char1", type: "image", ...char1Pos, width: 360, height: 640, runId, sourceNodeIds: [] });

    const char2Pos = computeAgentMediaOrigin({ type: "image", runId, sourceNodeIds: [], blockWidth: 360, blockHeight: 640, nodes, viewportCenter: { x: 400, y: 300 } });
    const char2 = push({ id: "char2", type: "image", ...char2Pos, width: 360, height: 640, runId, sourceNodeIds: [] });
    expect(char2.x).toBe(char1.x);
    expect(char2.y).toBeGreaterThanOrEqual(char1.y + char1.height);

    const kf1Pos = computeAgentMediaOrigin({ type: "image", runId, sourceNodeIds: ["char1"], blockWidth: 360, blockHeight: 640, nodes, viewportCenter: { x: 400, y: 300 } });
    const kf1 = push({ id: "kf1", type: "image", ...kf1Pos, width: 360, height: 640, runId, sourceNodeIds: ["char1"] });
    const kf2Pos = computeAgentMediaOrigin({ type: "image", runId, sourceNodeIds: ["char1", "char2"], blockWidth: 360, blockHeight: 640, nodes, viewportCenter: { x: 400, y: 300 } });
    const kf2 = push({ id: "kf2", type: "image", ...kf2Pos, width: 360, height: 640, runId, sourceNodeIds: ["char1", "char2"] });
    expect(kf2.x).toBe(kf1.x);
    expect(kf2.y).toBeGreaterThanOrEqual(kf1.y + kf1.height);

    const audio1Pos = computeAgentMediaOrigin({ type: "audio", runId, sourceNodeIds: ["script"], blockWidth: 340, blockHeight: 120, nodes, viewportCenter: { x: 400, y: 300 } });
    const audio1 = push({ id: "audio1", type: "audio", ...audio1Pos, width: 340, height: 120, runId, sourceNodeIds: ["script"] });
    expect(audio1.x).toBe(0);
    expect(audio1.y).toBeGreaterThanOrEqual(480);

    const vid1Pos = computeAgentMediaOrigin({ type: "video", runId, sourceNodeIds: ["kf1", "char1"], blockWidth: 236, blockHeight: 420, nodes, viewportCenter: { x: 400, y: 300 } });
    const vid1 = push({ id: "vid1", type: "video", ...vid1Pos, width: 236, height: 420, runId, sourceNodeIds: ["kf1", "char1"] });
    const ext1Pos = computeAgentMediaOrigin({ type: "image", model: "frame-extract", runId, sourceNodeIds: ["vid1"], blockWidth: 236, blockHeight: 420, nodes, viewportCenter: { x: 400, y: 300 } });
    const ext1 = push({ id: "ext1", type: "image", model: "frame-extract", ...ext1Pos, width: 236, height: 420, runId, sourceNodeIds: ["vid1"] });
    const vid2Pos = computeAgentMediaOrigin({ type: "video", runId, sourceNodeIds: ["ext1", "char1"], blockWidth: 236, blockHeight: 420, nodes, viewportCenter: { x: 400, y: 300 } });
    const vid2 = push({ id: "vid2", type: "video", ...vid2Pos, width: 236, height: 420, runId, sourceNodeIds: ["ext1", "char1"] });
    expect(ext1.x).toBe(vid1.x);
    expect(vid2.x).toBe(vid1.x);
    expect(vid2.y).toBeGreaterThanOrEqual(ext1.y + ext1.height);

    const composedPos = computeAgentMediaOrigin({ type: "video", isComposed: true, runId, sourceNodeIds: ["vid1", "vid2", "audio1"], blockWidth: 236, blockHeight: 420, nodes, viewportCenter: { x: 400, y: 300 } });
    expect(composedPos.x).toBeGreaterThan(vid1.x + vid1.width);
    expect(gridColumnsForCount(4, 360, 640)).toBe(2);
});

test("arrangeFlowRects separates all pairs and resolveVerticalResizeOverlaps clears downward growth", () => {
    fc.assert(
        fc.property(graph, gap, ({ nodes, connections }, spacing) => {
            const items: AgentLayoutNode[] = nodes.map((item, idx) => ({
                id: item.id,
                type: item.type,
                x: idx * 50,
                y: 0,
                width: 120 + (idx % 3) * 40,
                height: 100 + (idx % 4) * 30,
                isComposed: idx === nodes.length - 1 && item.type === Kind.Video,
            }));
            const validEdges = connections.filter((e) => +e.fromNodeId < items.length && +e.toNodeId < items.length);
            const placed = arrangeFlowRects(items, validEdges, spacing);
            expect(placed.map(({ width, height }) => [width, height])).toEqual(items.map(({ width, height }) => [width, height]));
            for (const [i, a] of placed.entries()) {
                for (const b of placed.slice(i + 1)) {
                    expect(a.x + a.width + spacing <= b.x || b.x + b.width + spacing <= a.x || a.y + a.height + spacing <= b.y || b.y + b.height + spacing <= a.y).toBe(true);
                }
            }
        }),
        { numRuns: 120 },
    );

    const resized = resolveVerticalResizeOverlaps(
        "a",
        [
            { id: "a", position: { x: 100, y: 0 }, width: 360, height: 640 },
            { id: "b", position: { x: 100, y: 280 }, width: 360, height: 240 },
            { id: "c", position: { x: 100, y: 560 }, width: 360, height: 240 },
        ],
        36,
    );
    expect(resized[0].position).toEqual({ x: 100, y: 0 });
    expect(resized[1].position.y).toBe(676);
    expect(resized[2].position.y).toBe(952);
});
