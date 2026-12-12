import { imageReferenceLabel } from "@/lib/image-reference-prompt";
import { videoReferenceLabel } from "@/lib/video-reference";
import { CanvasNodeType, type CanvasConnection, type CanvasNodeData } from "../types";

export type CanvasResourceKind = "image" | "video" | "audio" | "text";

export type CanvasResourceReference = {
    id: string;
    nodeId: string;
    kind: CanvasResourceKind;
    label: string;
    title: string;
    previewUrl?: string;
    text?: string;
    active: boolean;
};

export function indexCanvasResources(nodes: CanvasNodeData[], connections: CanvasConnection[]) {
    const nodeById = new Map(nodes.map((node) => [node.id, node]));
    const inputsByTargetId = new Map<string, CanvasNodeData[]>();
    const configTargetBySourceId = new Map<string, string>();
    connections.forEach((connection) => {
        const source = nodeById.get(connection.fromNodeId);
        const target = nodeById.get(connection.toNodeId);
        if (source && resourceKind(source)) {
            const inputs = inputsByTargetId.get(connection.toNodeId);
            if (inputs) inputs.push(source);
            else inputsByTargetId.set(connection.toNodeId, [source]);
        }
        if (target?.type === CanvasNodeType.Config && !configTargetBySourceId.has(connection.fromNodeId)) configTargetBySourceId.set(connection.fromNodeId, connection.toNodeId);
    });

    function generationNodes(nodeId: string) {
        const target = configTargetBySourceId.get(nodeId);
        const siblings = target === undefined ? undefined : inputsByTargetId.get(target)?.filter((node) => node.id !== nodeId);
        return siblings?.length ? siblings : inputsByTargetId.get(nodeId) || [];
    }

    function mentions(nodeId: string) {
        const inputs = generationNodes(nodeId);
        const self = nodeById.get(nodeId);
        return buildCanvasMentionReferences(inputs.length || !self ? inputs : [self]);
    }
    return { generationNodes, mentions };
}

export function buildCanvasMentionReferences(nodes: CanvasNodeData[]) {
    const counts: Record<CanvasResourceKind, number> = { image: 0, video: 0, audio: 0, text: 0 };
    return nodes.flatMap((node): CanvasResourceReference[] => {
        const kind = resourceKind(node);
        if (!kind) return [];
        const index = counts[kind]++;
        const label = labelForKind(kind, index);
        return [
            {
                id: node.id,
                nodeId: node.id,
                kind,
                label,
                title: node.title || label,
                previewUrl: node.metadata?.content,
                text: node.type === CanvasNodeType.Text ? node.metadata?.content || node.metadata?.prompt : undefined,
                active: true,
            },
        ];
    });
}

export function labelForKind(kind: CanvasResourceKind, index: number) {
    if (kind === "image") return imageReferenceLabel(index);
    if (kind === "video") return videoReferenceLabel("video", index);
    if (kind === "audio") return videoReferenceLabel("audio", index);
    return `文本${index + 1}`;
}

function resourceKind(node: CanvasNodeData): CanvasResourceKind | null {
    if (node.type === CanvasNodeType.Image && node.metadata?.content) return "image";
    if (node.type === CanvasNodeType.Video && node.metadata?.content) return "video";
    if (node.type === CanvasNodeType.Audio && node.metadata?.content) return "audio";
    if (node.type === CanvasNodeType.Text && (node.metadata?.content || node.metadata?.prompt)) return "text";
    return null;
}
