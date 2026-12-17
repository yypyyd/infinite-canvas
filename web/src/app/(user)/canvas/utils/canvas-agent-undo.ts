import type { AgentToolName, AgentToolResult } from "@/services/api/agent";
import type { CanvasConnection, CanvasNodeData } from "../types";
import type { AgentCanvasState } from "./canvas-agent-context";

type NodeChange = { id: string; kind: "created" | "deleted" | "position" | "geometry" | "text"; index?: number; before?: CanvasNodeData; after?: CanvasNodeData };
type Removed<T> = { index?: number; item: T };
export type CanvasAgentPatch = { nodes: NodeChange[]; addedConnections: CanvasConnection[]; removedConnections: (CanvasConnection & { index?: number })[] };

export function createAgentPatch(name: AgentToolName, result: AgentToolResult, before: AgentCanvasState, after: AgentCanvasState): CanvasAgentPatch {
    const patch: CanvasAgentPatch = { nodes: [], addedConnections: [], removedConnections: [] };
    if (result.status !== "success") return patch;
    if (name === "canvas.delete") {
        const ids = new Set(result.nodeIds);
        before.nodes.forEach((node, index) => {
            if (ids.has(node.id)) patch.nodes.push({ id: node.id, kind: "deleted", before: node, index });
        });
        if (patch.nodes.length !== ids.size) throw new Error("缺少该操作的修改前记录");
        const remaining = new Set(after.connections.map((edge) => edge.id));
        before.connections.forEach((edge, index) => {
            if (!remaining.has(edge.id) && (ids.has(edge.fromNodeId) || ids.has(edge.toNodeId))) patch.removedConnections.push({ ...edge, index });
        });
        return patch;
    }
    const batch = name === "canvas.apply_ops";
    const createdIds = new Set(result.images?.map((item) => item.nodeId) || (result.video ? [result.video.nodeId] : result.audio ? [result.audio.nodeId] : name === "canvas.add_text" || name === "canvas.add_config" ? [result.nodeId!] : []));
    const ids = batch || name === "canvas.arrange" ? new Set(result.nodeIds) : name === "canvas.update_text" ? [result.nodeId!] : createdIds;
    const previousNodes = new Map(before.nodes.map((node) => [node.id, node]));
    const nextNodes = new Map(after.nodes.map((node) => [node.id, node]));
    for (const id of ids) {
        const previous = previousNodes.get(id),
            next = nextNodes.get(id);
        if (batch && !next) throw new Error("批量操作后的节点缺失");
        const kind = batch ? (previous ? "geometry" : "created") : createdIds.has(id) ? "created" : name === "canvas.arrange" ? "position" : "text";
        if (kind !== "created" && !previous) throw new Error("缺少该操作的修改前记录");
        patch.nodes.push({ id, kind, before: kind === "created" ? undefined : previous, after: next });
    }
    const previousEdges = new Set(before.connections.map((edge) => edge.id));
    patch.addedConnections = after.connections.filter((edge) => {
        if (batch) return !previousEdges.has(edge.id);
        if (createdIds.has(edge.fromNodeId) || createdIds.has(edge.toNodeId)) {
            const target = nextNodes.get(edge.toNodeId);
            return !previousEdges.has(edge.id) || (createdIds.has(edge.toNodeId) && Boolean(target?.metadata?.sourceNodeIds?.includes(edge.fromNodeId)));
        }
        return name === "canvas.connect" && edge.fromNodeId === result.fromNodeId && edge.toNodeId === result.toNodeId && !previousEdges.has(edge.id);
    });
    return patch;
}

// 连线顺序决定参考图编号。按原下标归并，保留其余项的相对顺序。
function restoreDeleted<T extends { id: string }>(current: Map<string, T>, removed: Removed<T>[]) {
    if (!removed.length) return current;
    const restored = new Map<string, T>();
    let i = 0;
    for (const item of current.values()) {
        while (i < removed.length && (removed[i].index ?? Infinity) <= restored.size) {
            const value = removed[i++].item;
            restored.set(value.id, value);
        }
        restored.set(item.id, item);
    }
    for (; i < removed.length; i++) restored.set(removed[i].item.id, removed[i].item);
    return restored;
}

function sameNode(a: CanvasNodeData, b: CanvasNodeData) {
    return (
        a.id === b.id &&
        a.type === b.type &&
        a.title === b.title &&
        a.width === b.width &&
        a.height === b.height &&
        a.position.x === b.position.x &&
        a.position.y === b.position.y &&
        Object.keys({ ...a.metadata, ...b.metadata }).every((key) => JSON.stringify(a.metadata?.[key as keyof NonNullable<CanvasNodeData["metadata"]>]) === JSON.stringify(b.metadata?.[key as keyof NonNullable<CanvasNodeData["metadata"]>]))
    );
}

// Apply to a copy so a conflict never leaves a half-reverted canvas.
export function revertAgentPatches(state: AgentCanvasState, patches: CanvasAgentPatch[]): AgentCanvasState {
    let nodes = new Map(state.nodes.map((node) => [node.id, node]));
    let edges = new Map(state.connections.map((edge) => [edge.id, edge]));
    const conflict = (): never => {
        throw new Error("本轮涉及的节点或连线已有后续修改，无法安全撤销；画布内容已保留");
    };
    for (const patch of patches) {
        const deleted: Removed<CanvasNodeData>[] = [];
        const created = new Set<string>();
        for (const change of patch.nodes) {
            const current = nodes.get(change.id);
            if (change.kind === "deleted") {
                if (!change.before || (current && !sameNode(current, change.before))) return conflict();
                if (!current) deleted.push({ item: change.before, index: change.index });
            } else if (change.kind === "created") {
                if (!current) continue;
                if (!change.after || !sameNode(current, change.after)) conflict();
                created.add(change.id);
                nodes.delete(change.id);
            } else {
                if (!current || !change.after || !change.before) {
                    conflict();
                    continue;
                }
                if (change.kind === "position") {
                    if (current.position.x !== change.after.position.x || current.position.y !== change.after.position.y) conflict();
                    nodes.set(change.id, { ...current, position: change.before.position });
                } else if (change.kind === "geometry") {
                    if (current.position.x !== change.after.position.x || current.position.y !== change.after.position.y || current.width !== change.after.width || current.height !== change.after.height) conflict();
                    nodes.set(change.id, { ...current, position: change.before.position, width: change.before.width, height: change.before.height });
                } else {
                    if (current.title !== change.after.title || current.metadata?.content !== change.after.metadata?.content) conflict();
                    nodes.set(change.id, { ...current, title: change.before.title, metadata: { ...current.metadata, content: change.before.metadata?.content } });
                }
            }
        }
        nodes = restoreDeleted(nodes, deleted);
        for (const edge of patch.addedConnections) {
            const current = edges.get(edge.id);
            if (current && (current.fromNodeId !== edge.fromNodeId || current.toNodeId !== edge.toNodeId)) conflict();
            edges.delete(edge.id);
        }
        if (patch.removedConnections.length) {
            const pair = (edge: CanvasConnection) => JSON.stringify([edge.fromNodeId, edge.toNodeId]);
            const pairs = new Set(Array.from(edges.values(), pair));
            const missing: Removed<CanvasConnection>[] = [];
            for (const { index, ...item } of patch.removedConnections) {
                if (!nodes.has(item.fromNodeId) || !nodes.has(item.toNodeId)) conflict();
                const current = edges.get(item.id);
                if (current && pair(current) !== pair(item)) conflict();
                if (pairs.has(pair(item))) continue;
                pairs.add(pair(item));
                missing.push({ item, index });
            }
            edges = restoreDeleted(edges, missing);
        }
        if (created.size) {
            for (const edge of edges.values()) if (created.has(edge.fromNodeId) || created.has(edge.toNodeId)) conflict();
        }
    }
    return { nodes: [...nodes.values()], connections: [...edges.values()] };
}
