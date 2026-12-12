import { describe, expect, test } from "bun:test";
import fc from "fast-check";

import { CanvasNodeType, type CanvasConnection, type CanvasNodeData } from "../src/app/(user)/canvas/types";
import { createAgentPatch, revertAgentPatches } from "../src/app/(user)/canvas/utils/canvas-agent-undo";
import { fitNodeSize, nodeSizeFromRatio } from "../src/app/(user)/canvas/utils/canvas-node-size";
import { CN_IPV4_RANGES, CN_IPV6_RANGES } from "../src/lib/china-ip-ranges";
import { clearWorkspaceProjectConflict, commitWorkspaceChanges, readPendingWorkspaceChanges, rebasePendingWorkspaceChanges, setWorkspaceActorId, stageWorkspaceDelete, stageWorkspaceRecord } from "../src/services/workspace-changes";

// Minimal browser event-target shim for workspace-changes.ts in Bun test runtime.
if (typeof globalThis.window === "undefined") {
    const target = new EventTarget();
    (globalThis as unknown as { window: EventTarget }).window = target;
}

function makeTextNode(id: string, x: number, y: number, w: number, h: number, content: string): CanvasNodeData {
    return {
        id,
        type: CanvasNodeType.Text,
        title: `Title-${id}`,
        position: { x, y },
        width: w,
        height: h,
        metadata: { content },
    };
}

describe("Canvas Agent Undo/Revert Property Tests", () => {
    test("apply_ops + revertAgentPatches restores exact geometry and edges across arbitrary canvases", () => {
        fc.assert(
            fc.property(fc.integer({ min: 1, max: 6 }), fc.integer({ min: -1000, max: 1000 }), fc.integer({ min: -1000, max: 1000 }), fc.integer({ min: 100, max: 800 }), fc.integer({ min: 100, max: 800 }), (count, dx, dy, newW, newH) => {
                const beforeNodes = Array.from({ length: count }, (_, i) => makeTextNode(`n-${i}`, i * 200, i * 150, 240, 160, `hello-${i}`));
                const beforeEdges: CanvasConnection[] = count > 1 ? [{ id: "e-0", fromNodeId: "n-0", toNodeId: "n-1" }] : [];
                const afterNodes = [...beforeNodes.map((node, i) => (i === 0 ? { ...node, position: { x: node.position.x + dx, y: node.position.y + dy }, width: newW, height: newH } : node)), makeTextNode("n-new", 500, 500, 300, 200, "agent-created")];
                const afterEdges: CanvasConnection[] = [...beforeEdges, { id: "e-new", fromNodeId: "n-0", toNodeId: "n-new" }];

                const patch = createAgentPatch("canvas.apply_ops", { callId: "c1", status: "success", nodeIds: ["n-0", "n-new"] }, { nodes: beforeNodes, connections: beforeEdges }, { nodes: afterNodes, connections: afterEdges });
                const reverted = revertAgentPatches({ nodes: afterNodes, connections: afterEdges }, [patch]);

                expect(reverted.nodes.map((n) => n.id)).toEqual(beforeNodes.map((n) => n.id));
                expect(reverted.nodes[0].position).toEqual(beforeNodes[0].position);
                expect(reverted.nodes[0].width).toBe(beforeNodes[0].width);
                expect(reverted.nodes[0].height).toBe(beforeNodes[0].height);
                expect(reverted.connections).toEqual(beforeEdges);
            }),
            { numRuns: 100 },
        );
    });

    test("revertAgentPatches throws on subsequent user edit and never half-mutates input state", () => {
        fc.assert(
            fc.property(fc.integer({ min: 1, max: 500 }), fc.string({ minLength: 1, maxLength: 40 }), (shift, userEdit) => {
                const before = { nodes: [makeTextNode("n-1", 10, 20, 200, 100, "orig")], connections: [] as CanvasConnection[] };
                const after = { nodes: [makeTextNode("n-1", 10 + shift, 20, 200, 100, "orig")], connections: [] as CanvasConnection[] };
                const patch = createAgentPatch("canvas.arrange", { callId: "c2", status: "success", nodeIds: ["n-1"] }, before, after);

                // User moves node again after agent arranged it.
                const diverged = { nodes: [makeTextNode("n-1", 10 + shift + 1, 20, 200, 100, userEdit)], connections: [] as CanvasConnection[] };
                const snapshot = JSON.stringify(diverged);

                expect(() => revertAgentPatches(diverged, [patch])).toThrow();
                expect(JSON.stringify(diverged)).toBe(snapshot);
            }),
            { numRuns: 100 },
        );
    });
});

describe("Workspace Cloud Sync State Machine Property Tests", () => {
    test("concurrent local edits survive commit and remote conflicts fork non-destructive copies", () => {
        fc.assert(
            fc.property(fc.integer({ min: 1, max: 20 }), fc.integer({ min: 1, max: 20 }), fc.string({ minLength: 1, maxLength: 24 }), (baseVersion, remoteDelta, title) => {
                const actor = `actor-${baseVersion}-${remoteDelta}`;
                const owner = `${actor}:org-1`;
                const projectId = `proj-${baseVersion}-${remoteDelta}`;
                setWorkspaceActorId(actor);

                // 1. Stage v1, start commit, stage newer v2 before commit finishes -> v2 MUST survive.
                stageWorkspaceRecord(owner, "canvas_project", projectId, { id: projectId, title: `${title}-v1` }, baseVersion);
                const batch = readPendingWorkspaceChanges(owner, actor);
                expect(batch.length).toBe(1);

                stageWorkspaceRecord(owner, "canvas_project", projectId, { id: projectId, title: `${title}-v2` }, baseVersion);
                commitWorkspaceChanges(batch, [{ domain: "canvas_project", objectId: projectId, version: baseVersion + 1 }]);

                const afterCommit = readPendingWorkspaceChanges(owner, actor);
                expect(afterCommit.length).toBe(1);
                expect(afterCommit[0].data.title).toBe(`${title}-v2`);
                expect(afterCommit[0].version).toBe(baseVersion + 1);

                // 2. Remote advances past local version -> rebase MUST fork a distinct conflict copy.
                const remoteVersion = baseVersion + 1 + remoteDelta;
                const rebased = rebasePendingWorkspaceChanges(owner, [{ domain: "canvas_project", objectId: projectId, version: remoteVersion, deleted: false, data: { id: projectId, title: "remote" }, updatedAt: new Date().toISOString() }]);
                expect(rebased.conflictCopies.length).toBe(1);
                const copyId = rebased.conflictCopies[0].id;
                expect(copyId).not.toBe(projectId);

                const remaining = readPendingWorkspaceChanges(owner, actor);
                expect(remaining.some((item) => item.objectId === projectId)).toBe(false);
                expect(remaining.some((item) => item.objectId === copyId && item.version === 0)).toBe(true);

                // Clean up state for next case.
                commitWorkspaceChanges(remaining, []);
                clearWorkspaceProjectConflict(owner, projectId);
            }),
            { numRuns: 50 },
        );
    });

    test("pending deletes against modified remote projects are skipped instead of clobbering remote edits", () => {
        setWorkspaceActorId("actor-del");
        const owner = "actor-del:org-1";
        stageWorkspaceDelete(owner, "canvas_project", "proj-del", 1);
        const rebased = rebasePendingWorkspaceChanges(owner, [{ domain: "canvas_project", objectId: "proj-del", version: 2, deleted: false, data: { id: "proj-del", title: "newer" }, updatedAt: new Date().toISOString() }]);
        expect(rebased.skippedDeletes).toBe(1);
        expect(readPendingWorkspaceChanges(owner, "actor-del").length).toBe(0);
    });
});

describe("Canvas Node Size & Aspect Ratio Property Tests", () => {
    test("fitNodeSize respects bounds and preserves original aspect ratio", () => {
        fc.assert(
            fc.property(fc.integer({ min: 1, max: 8192 }), fc.integer({ min: 1, max: 8192 }), fc.integer({ min: 64, max: 2048 }), fc.integer({ min: 64, max: 2048 }), (w, h, maxW, maxH) => {
                const fitted = fitNodeSize(w, h, maxW, maxH);
                expect(fitted.width).toBeGreaterThan(0);
                expect(fitted.height).toBeGreaterThan(0);
                expect(fitted.width).toBeLessThanOrEqual(maxW + 1e-9);
                expect(fitted.height).toBeLessThanOrEqual(maxH + 1e-9);
                expect(Math.abs(fitted.width / fitted.height - w / h)).toBeLessThan(1e-6);
            }),
            { numRuns: 200 },
        );
    });

    test("oversized decimal dimensions never produce NaN geometry", () => {
        fc.assert(
            fc.property(fc.integer({ min: 309, max: 500 }), fc.constantFrom("x", ":"), (digits, separator) => {
                const side = "9".repeat(digits);
                expect(nodeSizeFromRatio(`${side}${separator}${side}`, 640, 360)).toEqual({ width: 640, height: 360 });
            }),
        );
    });

    test("nodeSizeFromRatio fits inside base box while keeping valid ratios", () => {
        fc.assert(
            fc.property(fc.integer({ min: 1, max: 40 }), fc.integer({ min: 1, max: 40 }), fc.integer({ min: 100, max: 1000 }), fc.integer({ min: 100, max: 1000 }), (rw, rh, baseW, baseH) => {
                const res = nodeSizeFromRatio(`${rw}:${rh}`, baseW, baseH);
                expect(res).not.toBeNull();
                if (!res) return;
                expect(res.width).toBeLessThanOrEqual(baseW + 1e-9);
                expect(res.height).toBeLessThanOrEqual(baseH + 1e-9);
                const ratio = rw / rh;
                if (ratio >= 0.25 && ratio <= 4) {
                    expect(Math.abs(res.width / res.height - ratio)).toBeLessThan(1e-6);
                }
            }),
            { numRuns: 200 },
        );
    });
});

describe("China IP Ranges Binary Search Invariants", () => {
    test("CN_IPV4_RANGES and CN_IPV6_RANGES are strictly sorted and non-overlapping", () => {
        expect(CN_IPV4_RANGES.length).toBeGreaterThan(4000);
        for (let i = 0; i < CN_IPV4_RANGES.length; i++) {
            const [start, end] = CN_IPV4_RANGES[i];
            expect(start).toBeLessThanOrEqual(end);
            if (i > 0) expect(CN_IPV4_RANGES[i - 1][1]).toBeLessThan(start);
        }
        expect(CN_IPV6_RANGES.length).toBeGreaterThan(2000);
        for (let i = 0; i < CN_IPV6_RANGES.length; i++) {
            const start = BigInt(`0x${CN_IPV6_RANGES[i][0]}`);
            const end = BigInt(`0x${CN_IPV6_RANGES[i][1]}`);
            expect(start <= end).toBe(true);
            if (i > 0) expect(BigInt(`0x${CN_IPV6_RANGES[i - 1][1]}`) < start).toBe(true);
        }
    });
});
