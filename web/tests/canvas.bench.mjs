// bun tests/canvas.bench.mjs from web/. Run separately from unit tests.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdirSync, mkdtempSync, rmdirSync, unlinkSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { pathToFileURL } from "node:url";
import { buildNodeGenerationInputs } from "../src/app/(user)/canvas/components/canvas-node-generation";
import { replayAgentTimeline } from "../src/app/(user)/canvas/utils/canvas-agent-events";
import { indexCanvasResources } from "../src/app/(user)/canvas/utils/canvas-resource-references";
import { arrangeRects, boundsOfRects } from "../src/app/(user)/canvas/utils/canvas-layout";

const base = "edaa8f5c21779670ee20a5ec510dcbe81d2182a3";
const read = (file) => execFileSync("git", ["show", `${base}:web/src/app/(user)/canvas/${file}`], { encoding: "utf8" });
const dir = mkdtempSync(resolve(import.meta.dir, "../.canvas-baseline-"));
const files = ["types.ts", "utils/canvas-agent-events.ts", "utils/canvas-layout.ts", "utils/canvas-resource-references.ts", "components/canvas-node-generation.ts"];
const load = (file) => import(pathToFileURL(join(dir, file)).href);

function compare(label, before, after) {
    assert.deepStrictEqual(after(), before());
    const runs = [[], []];
    const tasks = [before, after];
    for (let i = 0; i < 15; i++) {
        for (const k of i % 2 ? [0, 1] : [1, 0]) {
            const start = performance.now();
            const result = tasks[k]();
            const elapsed = performance.now() - start;
            assert.ok(result);
            if (i >= 4) runs[k].push(elapsed);
        }
    }
    const [a, b] = runs.map((times) => times.sort((x, y) => x - y)[5]);
    console.log(`${label}   ${a.toFixed(4)} ms → ${b.toFixed(4)} ms   ${(a / b).toFixed(1)}×`);
}

try {
    mkdirSync(join(dir, "components"));
    mkdirSync(join(dir, "utils"));
    for (const file of files) writeFileSync(join(dir, file), read(file));
    // The baseline layout calculation lived inside a React callback. Extract only the pure block.
    const page = read("[id]/canvas-client-page.tsx");
    const start = page.indexOf("const originX = Math.min(...resolved.");
    const end = page.indexOf("if (arrangedBounds)", start);
    assert.ok(start >= 0 && end > start);
    files.push("arrange.ts");
    writeFileSync(join(dir, "arrange.ts"), `import {boundsOfRects} from './utils/canvas-layout'; export function arrange(resolved,mode,gap){${page.slice(start, end)}return {positions,arrangedBounds}}`);
    const old = await load("components/canvas-node-generation.ts");
    const { arrange } = await load("arrange.ts");
    const history = await load("utils/canvas-agent-events.ts");
    for (const count of [100, 1000, 5000, 10000]) {
        const nodes = Array.from({ length: count }, (_, i) => ({ id: `node-${i}`, type: i % 2 ? "config" : "image", title: `title-${i}`, metadata: { content: i % 2 ? "" : "pic" }, position: { x: i, y: -i }, width: 70 + (i % 7), height: 80 + (i % 11) }));
        const configs = nodes.filter((n) => n.type === "config");
        const connections = configs.map((n, i) => ({ id: `e${i}`, fromNodeId: nodes[i * 2].id, toNodeId: n.id }));
        compare(
            `输入 ${count}`,
            () => configs.map((n) => old.buildNodeGenerationInputs(n.id, nodes, connections)),
            () => {
                const resources = indexCanvasResources(nodes, connections);
                return configs.map((n) => buildNodeGenerationInputs(resources.generationNodes(n.id)));
            },
        );
        compare(
            `网格 ${count}`,
            () => arrange(nodes, "grid", 40),
            () => {
                const placed = arrangeRects(
                    nodes.map((n) => ({ ...n.position, width: n.width, height: n.height })),
                    "grid",
                    40,
                );
                return { positions: placed.map(({ x, y }, i) => ({ nodeId: nodes[i].id, x, y })), arrangedBounds: boundsOfRects(placed) };
            },
        );
        const messages = Array.from({ length: 200 }, (_, i) => ({ id: `m${i}`, role: "user", content: "text" }));
        const runs = messages.map(({ id }, i) => ({
            run: { id, status: "completed" },
            messageId: id,
            referenceNodeIds: [nodes[i % count].id],
            events: [
                { type: "tool.completed", sequence: 1, data: { callId: id, name: "skill.read", status: "success" }, createdAt: "2020-01-01T00:00:00Z" },
                { type: "run.completed", sequence: 2, data: {}, createdAt: "2020-01-01T00:00:01Z" },
            ],
        }));
        const timeline = { messages, runs };
        compare(
            `回放 ${count}`,
            () => history.replayAgentTimeline(timeline, nodes),
            () => replayAgentTimeline(timeline, nodes),
        );
    }
} finally {
    for (const file of files) if (await Bun.file(join(dir, file)).exists()) unlinkSync(join(dir, file));
    for (const folder of ["components", "utils", "."]) rmdirSync(join(dir, folder));
}
