import type { ChatCompletionMessage } from "@/services/api/image";
import { videoKeyframeLabel } from "@/lib/video-reference";
import type { ReferenceImage } from "@/types/image";
import type { ReferenceAudio, ReferenceVideo } from "@/types/media";
import { CanvasNodeType, type CanvasConnection, type CanvasNodeData } from "../types";
import { indexCanvasResources, labelForKind, sanitizeCustomResourceLabel } from "../utils/canvas-resource-references";
import { tokenizeMentionValue } from "../utils/canvas-mention-editor";

export type NodeGenerationContext = {
    prompt: string;
    referenceImages: ReferenceImage[];
    referenceVideos: ReferenceVideo[];
    referenceAudios: ReferenceAudio[];
    textCount: number;
    imageCount: number;
    videoCount: number;
    audioCount: number;
};

export type NodeGenerationInput = {
    nodeId: string;
    type: "text" | "image" | "video" | "audio";
    title: string;
    resourceLabel?: string;
    text?: string;
    image?: ReferenceImage;
    video?: ReferenceVideo;
    audio?: ReferenceAudio;
};

export type NodeReferenceCapabilities = { image: boolean; video: boolean; audio: boolean; maxImages?: number; maxVideos?: number; maxAudios?: number; maxMedia?: number; referenceMode?: string };

export function buildNodeGenerationContext(nodeId: string, nodes: CanvasNodeData[], connections: CanvasConnection[], prompt: string, capabilities?: NodeReferenceCapabilities): NodeGenerationContext {
    const inputs = filterNodeGenerationInputs(buildNodeGenerationInputs(indexCanvasResources(nodes, connections).generationNodes(nodeId)), capabilities);
    const sourceNode = nodes.find((node) => node.id === nodeId);
    if (sourceNode?.type === CanvasNodeType.Config && Boolean(sourceNode.metadata?.composerContent?.trim())) {
        return buildComposerGenerationContext(inputs, prompt, capabilities?.referenceMode === "mixed", sourceNode.metadata?.videoKeyframeIds);
    }

    const resolvedPrompt = resolveCustomMentionLabelsForModel(prompt, inputs);
    const upstreamText = inputs
        .map((input) => input.text)
        .filter(Boolean)
        .join("\n\n");
    return generationContext(inputs, upstreamText ? `${resolvedPrompt}\n\n${upstreamText}` : resolvedPrompt, inputs.filter((input) => input.type === "text").length);
}

function resolveCustomMentionLabelsForModel(prompt: string, inputs: NodeGenerationInput[]) {
    if (!prompt || !inputs.length) return prompt;
    const counts = { image: 0, video: 0, audio: 0, text: 0 };
    const usedLabels = new Set<string>();
    const customToModelLabel = new Map<string, string>();
    for (const input of inputs) {
        const defaultLabel = labelForKind(input.type, counts[input.type]++);
        const custom = sanitizeCustomResourceLabel(input.resourceLabel);
        let label = custom || defaultLabel;
        if (custom) {
            let suffix = 2;
            while (usedLabels.has(label)) label = `${custom}${suffix++}`;
            if (label !== defaultLabel) {
                customToModelLabel.set(label, `${defaultLabel}（${label}）`);
            }
        }
        usedLabels.add(label);
    }
    if (!customToModelLabel.size) return prompt;
    const tokens = tokenizeMentionValue(prompt, Array.from(customToModelLabel.keys()));
    return tokens.map((token) => (token.type === "mention" ? customToModelLabel.get(token.label) || token.label : token.value)).join("");
}

function generationContext(inputs: NodeGenerationInput[], prompt: string, textCount: number): NodeGenerationContext {
    const referenceImages = inputs.map((input) => input.image).filter((image): image is ReferenceImage => Boolean(image));
    const referenceVideos = inputs.map((input) => input.video).filter((video): video is ReferenceVideo => Boolean(video));
    const referenceAudios = inputs.map((input) => input.audio).filter((audio): audio is ReferenceAudio => Boolean(audio));

    return {
        prompt,
        referenceImages,
        referenceVideos,
        referenceAudios,
        textCount,
        imageCount: referenceImages.length,
        videoCount: referenceVideos.length,
        audioCount: referenceAudios.length,
    };
}

export function filterNodeGenerationInputs(inputs: NodeGenerationInput[], capabilities?: NodeReferenceCapabilities) {
    if (!capabilities) return inputs;
    let imageCount = 0;
    let videoCount = 0;
    let audioCount = 0;
    let mediaCount = 0;
    return inputs.filter((input) => {
        if (input.type === "text") return true;
        if (capabilities.maxMedia !== undefined && capabilities.maxMedia > 0 && mediaCount >= capabilities.maxMedia) return false;
        if (input.type === "image" && capabilities.image && (capabilities.maxImages === undefined || imageCount < capabilities.maxImages)) imageCount += 1;
        else if (input.type === "video" && capabilities.video && (capabilities.maxVideos === undefined || videoCount < capabilities.maxVideos)) videoCount += 1;
        else if (input.type === "audio" && capabilities.audio && (capabilities.maxAudios === undefined || audioCount < capabilities.maxAudios)) audioCount += 1;
        else return false;
        mediaCount += 1;
        return true;
    });
}

function buildComposerGenerationContext(inputs: NodeGenerationInput[], prompt: string, separateImages = false, keyframeIds: string[] = []): NodeGenerationContext {
    const inputByNodeId = new Map(inputs.map((input) => [input.nodeId, input]));
    const selectedInputs: NodeGenerationInput[] = separateImages ? inputs.filter((input) => input.type === "image") : [];
    const labelByNodeId = new Map<string, string>();
    const textBlocks: string[] = [];
    const counts = { image: 0, video: 0, audio: 0, text: 0 };
    const frames = keyframeIds.filter((id) => selectedInputs.some((input) => input.nodeId === id));
    for (const input of selectedInputs) {
        const frameIndex = frames.indexOf(input.nodeId);
        labelByNodeId.set(input.nodeId, frameIndex >= 0 ? videoKeyframeLabel(frameIndex, frames.length) : `@image${++counts.image}`);
    }
    let lastIndex = 0;
    let nextPrompt = "";

    for (const match of prompt.matchAll(/@\[node:([^\]]+)\]/g)) {
        if (match.index === undefined) continue;
        nextPrompt += prompt.slice(lastIndex, match.index);
        const input = inputByNodeId.get(match[1]);
        if (input) {
            let label = labelByNodeId.get(input.nodeId);
            if (!label) {
                label = labelForKind(input.type, counts[input.type]++);
                labelByNodeId.set(input.nodeId, label);
                if (input.type === "text") textBlocks.push(`【${label}】\n${input.text || ""}`);
                else selectedInputs.push(input);
            }
            nextPrompt += input.type === "text" ? `【${label}】` : label;
        }
        lastIndex = match.index + match[0].length;
    }

    nextPrompt += prompt.slice(lastIndex);
    if (textBlocks.length) nextPrompt = `${nextPrompt.trim()}\n\n${textBlocks.join("\n\n")}`;
    return generationContext(selectedInputs, nextPrompt, counts.text);
}

export function buildNodeGenerationInputs(resources: CanvasNodeData[]): NodeGenerationInput[] {
    return resources.flatMap(({ id, title, type, metadata }): NodeGenerationInput[] => {
        const resourceLabel = sanitizeCustomResourceLabel(metadata?.resourceLabel) || undefined;
        const input = { nodeId: id, title, resourceLabel };
        const name = title || id;
        const storageKey = metadata?.storageKey;
        const url = metadata?.content;
        if (type === CanvasNodeType.Text) return [{ ...input, type, text: url || metadata?.prompt }];
        if (!metadata || !url) return [];
        if (type === CanvasNodeType.Image) return [{ ...input, type, image: { id, name: `${name}.png`, type: metadata.mimeType || "image/png", dataUrl: url, storageKey } }];
        const media = { id, url, storageKey, durationMs: metadata.durationMs };
        if (type === CanvasNodeType.Audio) return [{ ...input, type, audio: { ...media, name: `${name}.mp3`, type: metadata.mimeType || "audio/mpeg" } }];
        if (type === CanvasNodeType.Video) return [{ ...input, type, video: { ...media, name: `${name}.mp4`, type: metadata.mimeType || "video/mp4", bytes: metadata.bytes, width: metadata.naturalWidth, height: metadata.naturalHeight } }];
        return [];
    });
}

export function buildNodeChatMessages(context: NodeGenerationContext): ChatCompletionMessage[] {
    if (!context.referenceImages.length) {
        return [{ role: "user", content: context.prompt }];
    }

    return [
        {
            role: "user",
            content: [{ type: "text" as const, text: context.prompt }, ...context.referenceImages.map((image) => ({ type: "image_url" as const, image_url: { url: image.dataUrl } }))],
        },
    ];
}

export async function hydrateNodeGenerationContext(context: NodeGenerationContext) {
    const { imageToDataUrl } = await import("@/services/image-storage");
    return { ...context, referenceImages: await Promise.all(context.referenceImages.map(async (image) => ({ ...image, dataUrl: await imageToDataUrl(image) }))) };
}
