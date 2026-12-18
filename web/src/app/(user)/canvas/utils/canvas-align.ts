import type { CanvasNodeData } from "../types";

export type AlignMode = "left" | "centerX" | "right" | "top" | "centerY" | "bottom";
export type DistributeMode = "horizontal" | "vertical";
export type SnapGuide = { axis: "x" | "y"; value: number; start: number; end: number };

const SNAP_THRESHOLD_PX = 8;

/** 拖动节点时计算与其余未选中节点的边缘/中心吸附位移及辅助参考线。 */
export function computeDragSnap(moving: CanvasNodeData[], others: CanvasNodeData[], rawDx: number, rawDy: number, scale: number): { dx: number; dy: number; guides: SnapGuide[] } {
    if (!moving.length || !others.length) return { dx: rawDx, dy: rawDy, guides: [] };
    const threshold = SNAP_THRESHOLD_PX / Math.max(scale, 0.1);
    const minX = Math.min(...moving.map((node) => node.position.x + rawDx));
    const maxX = Math.max(...moving.map((node) => node.position.x + node.width + rawDx));
    const midX = (minX + maxX) / 2;
    const minY = Math.min(...moving.map((node) => node.position.y + rawDy));
    const maxY = Math.max(...moving.map((node) => node.position.y + node.height + rawDy));
    const midY = (minY + maxY) / 2;

    let bestDx = 0;
    let bestXDist = threshold;
    let bestXGuide: SnapGuide | null = null;
    let bestDy = 0;
    let bestYDist = threshold;
    let bestYGuide: SnapGuide | null = null;

    const movingXs = [minX, midX, maxX];
    const movingYs = [minY, midY, maxY];

    for (const target of others) {
        const tx = [target.position.x, target.position.x + target.width / 2, target.position.x + target.width];
        const ty = [target.position.y, target.position.y + target.height / 2, target.position.y + target.height];
        for (const source of movingXs) {
            for (const anchor of tx) {
                const diff = anchor - source;
                const dist = Math.abs(diff);
                if (dist < bestXDist) {
                    bestXDist = dist;
                    bestDx = diff;
                    bestXGuide = { axis: "x", value: anchor, start: Math.min(minY, target.position.y) - 24, end: Math.max(maxY, target.position.y + target.height) + 24 };
                }
            }
        }
        for (const source of movingYs) {
            for (const anchor of ty) {
                const diff = anchor - source;
                const dist = Math.abs(diff);
                if (dist < bestYDist) {
                    bestYDist = dist;
                    bestDy = diff;
                    bestYGuide = { axis: "y", value: anchor, start: Math.min(minX, target.position.x) - 24, end: Math.max(maxX, target.position.x + target.width) + 24 };
                }
            }
        }
    }

    const guides: SnapGuide[] = [];
    if (bestXGuide) guides.push(bestXGuide);
    if (bestYGuide) guides.push(bestYGuide);
    return { dx: rawDx + bestDx, dy: rawDy + bestDy, guides };
}

/** 计算多个选中节点对齐后的目标坐标映射。 */
export function computeAlignedPositions(nodes: CanvasNodeData[], mode: AlignMode): Map<string, { x: number; y: number }> {
    const result = new Map<string, { x: number; y: number }>();
    if (nodes.length < 2) return result;
    const minX = Math.min(...nodes.map((n) => n.position.x));
    const maxX = Math.max(...nodes.map((n) => n.position.x + n.width));
    const midX = (minX + maxX) / 2;
    const minY = Math.min(...nodes.map((n) => n.position.y));
    const maxY = Math.max(...nodes.map((n) => n.position.y + n.height));
    const midY = (minY + maxY) / 2;

    for (const node of nodes) {
        let { x, y } = node.position;
        if (mode === "left") x = minX;
        else if (mode === "centerX") x = midX - node.width / 2;
        else if (mode === "right") x = maxX - node.width;
        else if (mode === "top") y = minY;
        else if (mode === "centerY") y = midY - node.height / 2;
        else if (mode === "bottom") y = maxY - node.height;
        result.set(node.id, { x, y });
    }
    return result;
}

/** 计算多个选中节点等距分布后的目标坐标映射（至少 3 个节点）。 */
export function computeDistributedPositions(nodes: CanvasNodeData[], mode: DistributeMode): Map<string, { x: number; y: number }> {
    const result = new Map<string, { x: number; y: number }>();
    if (nodes.length < 3) return result;
    const sorted = [...nodes].sort((a, b) => (mode === "horizontal" ? a.position.x - b.position.x : a.position.y - b.position.y));
    const first = sorted[0];
    const last = sorted[sorted.length - 1];
    if (mode === "horizontal") {
        const span = last.position.x + last.width - first.position.x;
        const totalWidth = sorted.reduce((sum, n) => sum + n.width, 0);
        const gap = (span - totalWidth) / (sorted.length - 1);
        let cursor = first.position.x;
        for (const node of sorted) {
            result.set(node.id, { x: cursor, y: node.position.y });
            cursor += node.width + gap;
        }
    } else {
        const span = last.position.y + last.height - first.position.y;
        const totalHeight = sorted.reduce((sum, n) => sum + n.height, 0);
        const gap = (span - totalHeight) / (sorted.length - 1);
        let cursor = first.position.y;
        for (const node of sorted) {
            result.set(node.id, { x: node.position.x, y: cursor });
            cursor += node.height + gap;
        }
    }
    return result;
}
