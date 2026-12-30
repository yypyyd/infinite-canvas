export const VIDEO_REFERENCE_LIMITS = {
    imageMaxBytes: 20 * 1024 * 1024,
    videoMaxBytes: 200 * 1024 * 1024,
    audioMaxBytes: 50 * 1024 * 1024,
    requestMaxBytes: 320 * 1024 * 1024,
};

export type VideoModelDefinition = { id: string; maxReferenceImages?: number; maxReferenceVideos?: number; maxReferenceAudios?: number; maxReferenceMedia?: number; supportsAudioOutput?: boolean; referenceMode?: string };

export function videoReferenceCapabilities(model: string, definitions?: VideoModelDefinition[]) {
    const definition = definitions?.find((item) => item.id === model);
    const maxImages = positiveInteger(definition?.maxReferenceImages);
    const maxVideos = positiveInteger(definition?.maxReferenceVideos);
    const maxAudios = positiveInteger(definition?.maxReferenceAudios);
    const maxMedia = positiveInteger(definition?.maxReferenceMedia);
    return { image: maxImages > 0, video: maxVideos > 0, audio: maxAudios > 0, maxImages, maxVideos, maxAudios, maxMedia, supportsAudioOutput: definition?.supportsAudioOutput === true, referenceMode: definition?.referenceMode };
}

export function videoKeyframeLabel(index: number, total: number) {
    return index === 0 ? "首帧" : index === total - 1 ? "尾帧" : `中间帧 ${index}`;
}

function positiveInteger(value?: number) {
    return Math.max(0, Math.floor(Number(value) || 0));
}

// 与后端 GenerateDramaShotVideo 对齐：模型在公开模型表内且 referenceMode 非 "none" 时必须先有首帧，
// 防止无首帧时把角色白底定妆立绘当作开场首帧浪费算力。
export function dramaVideoModelRequiresKeyframe(definitions: Array<{ id: string; referenceMode?: string }> | undefined | null, model?: string): boolean {
    const m = (model || "").trim();
    if (!m || !definitions?.length) return false;
    const def = definitions.find((item) => item.id === m);
    return Boolean(def) && def!.referenceMode !== "none";
}

export function videoReferenceLabel(kind: "image" | "video" | "audio", index: number) {
    if (kind === "image") return `图片${index + 1}`;
    if (kind === "video") return `视频${index + 1}`;
    return `音频${index + 1}`;
}
