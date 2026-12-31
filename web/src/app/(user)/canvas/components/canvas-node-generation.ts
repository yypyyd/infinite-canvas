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
    const seenTexts = new Set<string>();
    const upstreamText = inputs
        .map((input) => input.text?.trim())
        .filter((text): text is string => {
            if (!text || seenTexts.has(text) || resolvedPrompt.includes(text)) return false;
            seenTexts.add(text);
            return true;
        })
        .join("\n\n");
    const combinedPrompt = upstreamText ? (resolvedPrompt.trim() ? `${resolvedPrompt}\n\n${upstreamText}` : upstreamText) : resolvedPrompt;
    return generationContext(inputs, combinedPrompt, inputs.filter((input) => input.type === "text").length);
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

export function selectNodeGenerationInputsForValidation(
    nodeId: string,
    nodes: CanvasNodeData[],
    connections: CanvasConnection[],
    prompt: string,
    capabilities?: NodeReferenceCapabilities,
): NodeGenerationInput[] {
    const allInputs = buildNodeGenerationInputs(indexCanvasResources(nodes, connections).generationNodes(nodeId));
    const sourceNode = nodes.find((node) => node.id === nodeId);
    if (sourceNode?.type === CanvasNodeType.Config && Boolean(sourceNode.metadata?.composerContent?.trim())) {
        const inputByNodeId = new Map(allInputs.map((input) => [input.nodeId, input]));
        const selected: NodeGenerationInput[] = capabilities?.referenceMode === "mixed" ? allInputs.filter((input) => input.type === "image") : [];
        const seen = new Set(selected.map((input) => input.nodeId));
        for (const match of prompt.matchAll(/@\[node:([^\]]+)\]/g)) {
            const input = inputByNodeId.get(match[1]);
            if (input && !seen.has(input.nodeId)) {
                seen.add(input.nodeId);
                selected.push(input);
            }
        }
        return selected;
    }
    return allInputs;
}

export function findNodeReferenceLimitError(inputs: Pick<NodeGenerationInput, "type">[], capabilities?: NodeReferenceCapabilities): string | null {
    if (!capabilities) return null;
    const imageCount = inputs.filter((input) => input.type === "image").length;
    const videoCount = inputs.filter((input) => input.type === "video").length;
    const audioCount = inputs.filter((input) => input.type === "audio").length;
    if (capabilities.image && capabilities.maxImages !== undefined && capabilities.maxImages > 0 && imageCount > capabilities.maxImages) {
        return `当前视频模型最多支持 ${capabilities.maxImages} 张参考图，当前已连接 ${imageCount} 张，请断开多余连线或切换模型后再生成`;
    }
    if (capabilities.video && capabilities.maxVideos !== undefined && capabilities.maxVideos > 0 && videoCount > capabilities.maxVideos) {
        return `当前视频模型最多支持 ${capabilities.maxVideos} 个参考视频，当前已连接 ${videoCount} 个，请断开多余连线或切换模型后再生成`;
    }
    if (capabilities.audio && capabilities.maxAudios !== undefined && capabilities.maxAudios > 0 && audioCount > capabilities.maxAudios) {
        return `当前视频模型最多支持 ${capabilities.maxAudios} 个参考音频，当前已连接 ${audioCount} 个，请断开多余连线或切换模型后再生成`;
    }
    if (capabilities.maxMedia !== undefined && capabilities.maxMedia > 0) {
        const supportedMediaCount = (capabilities.image ? imageCount : 0) + (capabilities.video ? videoCount : 0) + (capabilities.audio ? audioCount : 0);
        if (supportedMediaCount > capabilities.maxMedia) {
            return `当前视频模型最多支持 ${capabilities.maxMedia} 个参考素材，当前已连接 ${supportedMediaCount} 个，请断开多余连线或切换模型后再生成`;
        }
    }
    return null;
}

export type SavedVideoReferences = {
    referenceImages: ReferenceImage[];
    referenceVideos: ReferenceVideo[];
    referenceAudios: ReferenceAudio[];
};

export function classifySavedReferenceKind(ref: string): "image" | "video" | "audio" {
    const value = ref.trim();
    if (value.startsWith("video:") || value.startsWith("video-reference:") || /\.(mp4|webm|mov|m4v)(\?|$)/i.test(value)) return "video";
    if (value.startsWith("audio:") || value.startsWith("audio-reference:") || /\.(mp3|wav|m4a|ogg|aac|flac)(\?|$)/i.test(value)) return "audio";
    return "image";
}

export function shouldRestoreSavedVideoReferences(
    node: CanvasNodeData,
    sourceNode: CanvasNodeData,
    directContext: Pick<NodeGenerationContext, "referenceImages" | "referenceVideos" | "referenceAudios">,
): boolean {
    if (node.type !== CanvasNodeType.Video || sourceNode.id !== node.id) return false;
    const saved = node.metadata?.references?.filter(Boolean) || [];
    if (!saved.length) return false;
    const directTotal = directContext.referenceImages.length + directContext.referenceVideos.length + directContext.referenceAudios.length;
    if (directTotal === 0) return true;
    const savedSet = new Set(saved);
    const directUrls = [
        ...directContext.referenceImages.map((img) => img.storageKey || img.url || img.dataUrl),
        ...directContext.referenceVideos.map((vid) => vid.storageKey || vid.url),
        ...directContext.referenceAudios.map((aud) => aud.storageKey || aud.url),
    ].filter(Boolean);
    return directContext.referenceImages.length === 0 && directContext.referenceAudios.length === 0 && directContext.referenceVideos.length > 0 && directUrls.every((url) => !savedSet.has(url));
}

export function hasParentVideoLineageEdge(nodeId: string, nodes: CanvasNodeData[], connections: CanvasConnection[], savedUrls: string[]): boolean {
    const savedSet = new Set(savedUrls);
    const nodeById = new Map(nodes.map((item) => [item.id, item]));
    return connections.some((connection) => {
        if (connection.toNodeId !== nodeId) return false;
        const parent = nodeById.get(connection.fromNodeId);
        if (parent?.type !== CanvasNodeType.Video) return false;
        const parentKey = parent.metadata?.storageKey || parent.metadata?.content || "";
        return !parentKey || !savedSet.has(parentKey);
    });
}

export async function resolveSavedVideoReferences(
    savedUrls: string[] | undefined,
    nodes: CanvasNodeData[],
    resolvers?: { resolveImage?: (storageKey?: string, fallback?: string) => Promise<string>; resolveMedia?: (storageKey?: string, fallback?: string) => Promise<string> },
): Promise<SavedVideoReferences | null> {
    const urls = savedUrls?.map((item) => item.trim()).filter(Boolean) || [];
    if (!urls.length) return { referenceImages: [], referenceVideos: [], referenceAudios: [] };
    const resolveImage = resolvers?.resolveImage || (await import("@/services/image-storage")).resolveImageUrl;
    const resolveMedia = resolvers?.resolveMedia || (await import("@/services/file-storage")).resolveMediaUrl;

    const referenceImages: ReferenceImage[] = [];
    const referenceVideos: ReferenceVideo[] = [];
    const referenceAudios: ReferenceAudio[] = [];

    for (let index = 0; index < urls.length; index += 1) {
        const ref = urls[index];
        const matched = nodes.find((item) => item.metadata?.storageKey === ref || item.metadata?.content === ref);
        if (matched?.type === CanvasNodeType.Image) {
            const storageKey = matched.metadata?.storageKey || (ref.startsWith("image:") ? ref : undefined);
            const dataUrl = storageKey ? await resolveImage(storageKey, matched.metadata?.content || "") : matched.metadata?.content || ref;
            if (!dataUrl) return null;
            referenceImages.push({ id: matched.id, name: `${matched.title || matched.id}.png`, type: matched.metadata?.mimeType || "image/png", dataUrl, storageKey });
            continue;
        }
        if (matched?.type === CanvasNodeType.Video) {
            const storageKey = matched.metadata?.storageKey || (ref.startsWith("video:") || ref.startsWith("video-reference:") ? ref : undefined);
            const url = storageKey ? await resolveMedia(storageKey, matched.metadata?.content || "") : matched.metadata?.content || ref;
            if (!url) return null;
            referenceVideos.push({
                id: matched.id,
                name: `${matched.title || matched.id}.mp4`,
                type: matched.metadata?.mimeType || "video/mp4",
                url,
                storageKey,
                durationMs: matched.metadata?.durationMs,
                bytes: matched.metadata?.bytes,
                width: matched.metadata?.naturalWidth,
                height: matched.metadata?.naturalHeight,
            });
            continue;
        }
        if (matched?.type === CanvasNodeType.Audio) {
            const storageKey = matched.metadata?.storageKey || (ref.startsWith("audio:") || ref.startsWith("audio-reference:") ? ref : undefined);
            const url = storageKey ? await resolveMedia(storageKey, matched.metadata?.content || "") : matched.metadata?.content || ref;
            if (!url) return null;
            referenceAudios.push({ id: matched.id, name: `${matched.title || matched.id}.mp3`, type: matched.metadata?.mimeType || "audio/mpeg", url, storageKey, durationMs: matched.metadata?.durationMs });
            continue;
        }
        const kind = classifySavedReferenceKind(ref);
        if (kind === "video") {
            const isStorageKey = ref.startsWith("video:") || ref.startsWith("video-reference:");
            const url = isStorageKey ? await resolveMedia(ref, "") : ref;
            if (!url) return null;
            referenceVideos.push({ id: `saved-video-${index}`, name: `reference-${index}.mp4`, type: "video/mp4", url, storageKey: isStorageKey ? ref : undefined });
        } else if (kind === "audio") {
            const isStorageKey = ref.startsWith("audio:") || ref.startsWith("audio-reference:");
            const url = isStorageKey ? await resolveMedia(ref, "") : ref;
            if (!url) return null;
            referenceAudios.push({ id: `saved-audio-${index}`, name: `reference-${index}.mp3`, type: "audio/mpeg", url, storageKey: isStorageKey ? ref : undefined });
        } else {
            const isStorageKey = ref.startsWith("image:");
            const dataUrl = isStorageKey ? await resolveImage(ref, "") : ref;
            if (!dataUrl) return null;
            referenceImages.push({ id: `saved-image-${index}`, name: `reference-${index}.png`, type: "image/png", dataUrl, storageKey: isStorageKey ? ref : undefined });
        }
    }
    return { referenceImages, referenceVideos, referenceAudios };
}
