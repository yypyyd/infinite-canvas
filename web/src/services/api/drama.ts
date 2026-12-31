import axios from "axios";

import { apiDelete, apiGet, apiPost, organizationHeaders } from "@/services/api/request";

export type DramaAssetKind = "character" | "scene" | "prop";
export type DramaEpisodeStatus = "draft" | "running" | "completed" | "review" | "failed" | "cancelled";
export type DramaPipelineStage = "idle" | "script" | "assets" | "keyframes" | "videos" | "inspect" | "compose" | "done";

export type DramaStylePreset = {
    key: string;
    name: string;
    description: string;
    stylePrompt: string;
};

export type DramaSubtitleLine = {
    text: string;
    startSec: number;
    endSec: number;
};

export type DramaProject = {
    id: string;
    organizationId: string;
    userId: string;
    title: string;
    description: string;
    aspectRatio: string;
    resolution: string;
    styleKey: string;
    stylePrompt: string;
    worldSummary: string;
    voiceMode: "native" | "tts" | string;
    paceStyle?: "standard" | "fast" | string;
    textModel: string;
    imageModel: string;
    videoModel: string;
    audioModel: string;
    coverStorageKey: string;
    episodeCount: number;
    assetCount: number;
    createdAt: string;
    updatedAt: string;
};

export type DramaAsset = {
    id: string;
    organizationId: string;
    projectId: string;
    kind: DramaAssetKind;
    name: string;
    description: string;
    lockPrompt: string;
    imageStorageKey: string;
    voiceId: string;
    voiceInstructions: string;
    refAudioStorageKey: string;
    status: string;
    errorMessage: string;
    locked: boolean;
    createdAt: string;
    updatedAt: string;
};

export type DramaVolume = {
    id: string;
    organizationId: string;
    projectId: string;
    volumeNo: number;
    title: string;
    outline: string;
    highlights: string;
    summary: string;
    paceMode: "fast" | "standard" | string;
    status: "raw" | "adapting" | "adapted" | "failed" | string;
    adaptMessage: string;
    adaptError: string;
    canResume: boolean;
    resumeReplaceUnstarted?: boolean;
    chapterCount: number;
    wordCount: number;
    episodeCount: number;
    createdAt: string;
    updatedAt: string;
};

export type DramaSourceChapter = {
    id: string;
    organizationId: string;
    projectId: string;
    volumeId: string;
    chapterNo: number;
    title: string;
    content: string;
    wordCount: number;
    createdAt: string;
    updatedAt: string;
};

export type DramaEpisode = {
    id: string;
    organizationId: string;
    projectId: string;
    volumeId?: string;
    userId: string;
    episodeNo: number;
    title: string;
    sourceChapterRange?: string;
    hookNote?: string;
    script: string;
    summary: string;
    status: DramaEpisodeStatus;
    queueStatus?: "" | "queued" | "paused" | string;
    queueOrder?: number;
    pipelineStage: DramaPipelineStage;
    pipelineMessage: string;
    pipelineError: string;
    pipelineRunId: string;
    bgmStorageKey: string;
    bgmVolume: number;
    transition: string;
    composedStorageKey: string;
    composedDurationMs: number;
    shotCount: number;
    readyShotCount: number;
    passedShotCount: number;
    createdAt: string;
    updatedAt: string;
};

export type DramaShotTake = {
    id: string;
    organizationId: string;
    projectId: string;
    episodeId: string;
    shotId: string;
    kind: "keyframe" | "video" | "audio" | string;
    model: string;
    compiledPrompt: string;
    storageKey: string;
    durationMs: number;
    generationTaskId: string;
    status: string;
    errorMessage: string;
    inspectVerdict: string;
    inspectSummary: string;
    source: string;
    createdAt: string;
};

export type DramaShot = {
    id: string;
    organizationId: string;
    projectId: string;
    episodeId: string;
    sortOrder: number;
    title: string;
    sceneAssetId: string;
    characterAssetIds: string[];
    propAssetIds: string[];
    speakerAssetId: string;
    dialogueMode?: "onscreen" | "voiceover" | string;
    dialogueStartSec: number;
    endState: string;
    shotSize?: string;
    cameraAngle?: string;
    staging?: string;
    performance?: string;
    soundDesign?: string;
    beatTag?: string;
    manualSubtitles: boolean;
    continueFromPrev: boolean;
    durationSec: number;
    trimAuto?: boolean;
    cameraMove: string;
    lightingNote?: string;
    keyframePrompt?: string;
    visualPrompt: string;
    dialogue: string;
    audioMode: string;
    videoModel: string;
    keyframeStorageKey: string;
    audioStorageKey: string;
    audioDurationMs: number;
    selectedTakeId: string;
    videoStorageKey: string;
    videoDurationMs: number;
    trimStartSec?: number;
    trimEndSec?: number;
    subtitles: DramaSubtitleLine[];
    inspectStatus: string;
    inspectVerdict: string;
    inspectSummary: string;
    canvasProjectId: string;
    status: string;
    errorMessage: string;
    locked: boolean;
    takes: DramaShotTake[];
    createdAt: string;
    updatedAt: string;
};

export type DramaProjectDetail = {
    project: DramaProject;
    assets: DramaAsset[];
    volumes: DramaVolume[];
    episodes: DramaEpisode[];
};

export type DramaBookImportAsset = {
    kind: DramaAssetKind;
    name: string;
    description: string;
    lockPrompt: string;
};

export type DramaBookImportChapter = {
    chapterNo: number;
    title: string;
    excerpt?: string;
    wordCount: number;
};

export type DramaBookImportVolume = {
    volumeNo: number;
    title: string;
    outline: string;
    highlights: string;
    wordCount: number;
    chapters: DramaBookImportChapter[];
};

export type DramaBookImportPlan = {
    previewId: string;
    sourceType: string;
    title: string;
    worldSummary: string;
    assets: DramaBookImportAsset[];
    volumes: DramaBookImportVolume[];
    totalChapters: number;
    totalWords: number;
    warnings?: string[];
};

export type CommitDramaBookImportPayload = {
    previewId: string;
    projectId?: string;
    title?: string;
    aspectRatio?: string;
    resolution?: string;
    styleKey?: string;
    stylePrompt?: string;
    voiceMode?: string;
    textModel?: string;
    imageModel?: string;
    videoModel?: string;
    audioModel?: string;
    worldSummary?: string;
    replaceExisting?: boolean;
    importAssets?: boolean;
};

export type DramaEpisodeDetail = {
    project: DramaProject;
    episode: DramaEpisode;
    assets: DramaAsset[];
    shots: DramaShot[];
};

export type DramaPublishKit = {
    hookTitle: string;
    douyinTitle: string;
    xiaohongshuTitle: string;
    videoChannelTitle: string;
    summary: string;
    tags: string[];
    coverShotId: string;
    coverShotOrder: number;
    coverHeadline: string;
    coverSubline: string;
};

export type SaveDramaProjectPayload = {
    title?: string;
    description?: string;
    aspectRatio?: string;
    resolution?: string;
    styleKey?: string;
    stylePrompt?: string;
    worldSummary?: string;
    voiceMode?: string;
    paceStyle?: string;
    textModel?: string;
    imageModel?: string;
    videoModel?: string;
    audioModel?: string;
    coverStorageKey?: string;
};

export type SaveDramaAssetPayload = {
    id?: string;
    kind: DramaAssetKind;
    name: string;
    description?: string;
    lockPrompt?: string;
    imageStorageKey?: string;
    voiceId?: string;
    voiceInstructions?: string;
    refAudioStorageKey?: string;
    locked?: boolean;
};

export type SaveDramaEpisodePayload = {
    title?: string;
    episodeNo?: number;
    script?: string;
    summary?: string;
    bgmStorageKey?: string;
    bgmVolume?: number;
    transition?: string;
};

export type SaveDramaShotPayload = {
    title?: string;
    sceneAssetId?: string;
    characterAssetIds?: string[];
    propAssetIds?: string[];
    speakerAssetId?: string;
    dialogueMode?: string;
    dialogueStartSec?: number;
    endState?: string;
    shotSize?: string;
    cameraAngle?: string;
    staging?: string;
    performance?: string;
    soundDesign?: string;
    beatTag?: string;
    trimAuto?: boolean;
    manualSubtitles?: boolean;
    continueFromPrev?: boolean;
    durationSec?: number;
    cameraMove?: string;
    lightingNote?: string;
    keyframePrompt?: string;
    visualPrompt?: string;
    dialogue?: string;
    audioMode?: string;
    videoModel?: string;
    keyframeStorageKey?: string;
    audioStorageKey?: string;
    trimStartSec?: number;
    trimEndSec?: number;
    clearTrim?: boolean;
    subtitles?: DramaSubtitleLine[];
    locked?: boolean;
};

export const fetchDramaPresets = () => apiGet<DramaStylePreset[]>("/api/drama/presets");
export const fetchDramaProjects = () => apiGet<DramaProject[]>("/api/drama/projects");
export const createDramaProject = (payload: SaveDramaProjectPayload) => apiPost<DramaProjectDetail>("/api/drama/projects", payload);
export const fetchDramaProjectDetail = (projectId: string) => apiGet<DramaProjectDetail>(`/api/drama/projects/${encodeURIComponent(projectId)}`);
export const updateDramaProject = (projectId: string, payload: SaveDramaProjectPayload) => apiPost<DramaProject>(`/api/drama/projects/${encodeURIComponent(projectId)}`, payload);
export const deleteDramaProject = (projectId: string) => apiDelete<{ ok: boolean }>(`/api/drama/projects/${encodeURIComponent(projectId)}`);

export const saveDramaAsset = (projectId: string, payload: SaveDramaAssetPayload) => apiPost<DramaAsset>(`/api/drama/projects/${encodeURIComponent(projectId)}/assets`, payload);
export const deleteDramaAsset = (assetId: string) => apiDelete<{ ok: boolean }>(`/api/drama/assets/${encodeURIComponent(assetId)}`);
export const generateDramaAssetImage = (assetId: string) => apiPost<DramaAsset>(`/api/drama/assets/${encodeURIComponent(assetId)}/generate-image`, {}, undefined, { timeout: 600_000 });
export const generateDramaAssetVoice = (assetId: string) => apiPost<DramaAsset>(`/api/drama/assets/${encodeURIComponent(assetId)}/generate-voice`, {}, undefined, { timeout: 180_000 });

export const createDramaEpisode = (projectId: string, payload: SaveDramaEpisodePayload) => apiPost<DramaEpisode>(`/api/drama/projects/${encodeURIComponent(projectId)}/episodes`, payload);
export const fetchDramaEpisodeDetail = (episodeId: string) => apiGet<DramaEpisodeDetail>(`/api/drama/episodes/${encodeURIComponent(episodeId)}`);
export const updateDramaEpisode = (episodeId: string, payload: SaveDramaEpisodePayload) => apiPost<DramaEpisode>(`/api/drama/episodes/${encodeURIComponent(episodeId)}`, payload);
export const deleteDramaEpisode = (episodeId: string) => apiDelete<{ ok: boolean }>(`/api/drama/episodes/${encodeURIComponent(episodeId)}`);
export const parseDramaEpisodeScript = (episodeId: string, replaceUnlocked = true) => apiPost<DramaEpisodeDetail>(`/api/drama/episodes/${encodeURIComponent(episodeId)}/parse-script`, { replaceUnlocked }, undefined, { timeout: 540_000 });
export const runDramaEpisodePipeline = (episodeId: string, payload?: { reparseScript?: boolean; skipInspect?: boolean; inspectOnly?: boolean }) => apiPost<DramaEpisode>(`/api/drama/episodes/${encodeURIComponent(episodeId)}/run`, payload ?? {});
export const cancelDramaEpisodePipeline = (episodeId: string) => apiPost<DramaEpisode>(`/api/drama/episodes/${encodeURIComponent(episodeId)}/cancel`, {});
export const composeDramaEpisode = (episodeId: string) => apiPost<DramaEpisode>(`/api/drama/episodes/${encodeURIComponent(episodeId)}/compose`, {}, undefined, { timeout: 600_000 });
export const generateDramaPublishKit = (episodeId: string) => apiPost<DramaPublishKit>(`/api/drama/episodes/${encodeURIComponent(episodeId)}/publish-kit`, {}, undefined, { timeout: 180_000 });

export const createDramaShot = (episodeId: string, payload: SaveDramaShotPayload) => apiPost<DramaShot>(`/api/drama/episodes/${encodeURIComponent(episodeId)}/shots`, payload);
export const updateDramaShot = (shotId: string, payload: SaveDramaShotPayload) => apiPost<DramaShot>(`/api/drama/shots/${encodeURIComponent(shotId)}`, payload);
export const deleteDramaShot = (shotId: string) => apiDelete<{ ok: boolean }>(`/api/drama/shots/${encodeURIComponent(shotId)}`);
export const reorderDramaShots = (episodeId: string, shotIds: string[]) => apiPost<DramaShot[]>(`/api/drama/episodes/${encodeURIComponent(episodeId)}/shots/reorder`, { shotIds });
export const selectDramaShotTake = (shotId: string, takeId: string) => apiPost<DramaShot>(`/api/drama/shots/${encodeURIComponent(shotId)}/select-take`, { takeId });
export const generateDramaShotKeyframe = (shotId: string) => apiPost<DramaShot>(`/api/drama/shots/${encodeURIComponent(shotId)}/generate-keyframe`, {}, undefined, { timeout: 600_000 });
export const generateDramaShotVideo = (shotId: string) => apiPost<DramaShot>(`/api/drama/shots/${encodeURIComponent(shotId)}/generate-video`, {}, undefined, { timeout: 1_800_000 });
export const generateDramaShotAudio = (shotId: string) => apiPost<DramaShot>(`/api/drama/shots/${encodeURIComponent(shotId)}/generate-audio`, {}, undefined, { timeout: 180_000 });
export const inspectDramaShot = (shotId: string) => apiPost<{ shot: DramaShot }>(`/api/drama/shots/${encodeURIComponent(shotId)}/inspect`, {}, undefined, { timeout: 300_000 });
export const sendDramaShotToCanvas = (shotId: string) => apiPost<{ canvasProjectId: string }>(`/api/drama/shots/${encodeURIComponent(shotId)}/send-to-canvas`, {});
export const syncDramaShotFromCanvas = (shotId: string, storageKey?: string) => apiPost<DramaShot>(`/api/drama/shots/${encodeURIComponent(shotId)}/sync-from-canvas`, storageKey ? { storageKey } : {});

export async function previewDramaBookImport(params: { file?: File; sourceUrl?: string; projectId?: string; chaptersPerVolume?: number }): Promise<DramaBookImportPlan> {
    const formData = new FormData();
    if (params.file) formData.append("file", params.file);
    if (params.sourceUrl) formData.append("sourceUrl", params.sourceUrl);
    if (params.projectId) formData.append("projectId", params.projectId);
    if (params.chaptersPerVolume) formData.append("chaptersPerVolume", String(params.chaptersPerVolume));

    const res = await axios.post<{ code: number; data: DramaBookImportPlan; msg: string }>("/api/drama/import/preview", formData, {
        headers: organizationHeaders(),
        timeout: 180_000,
        validateStatus: () => true,
    });
    const payload = res.data;
    if (!payload || typeof payload !== "object") {
        throw new Error("解析接口返回异常，请稍后重试");
    }
    if (res.status < 200 || res.status >= 300 || payload.code !== 0) {
        throw new Error(payload.msg || "解析失败");
    }
    return payload.data;
}

export const commitDramaBookImport = (payload: CommitDramaBookImportPayload) => apiPost<DramaProjectDetail>("/api/drama/import/commit", payload, undefined, { timeout: 120_000 });
export const fetchDramaVolumeChapters = (volumeId: string) => apiGet<DramaSourceChapter[]>(`/api/drama/volumes/${encodeURIComponent(volumeId)}/chapters`);
export const adaptDramaVolume = (volumeId: string, payload: { paceMode?: "fast" | "standard"; replaceUnstarted?: boolean }) => apiPost<DramaVolume>(`/api/drama/volumes/${encodeURIComponent(volumeId)}/adapt`, payload);
export const generatePendingDramaAssets = (projectId: string) => apiPost<{ started: number }>(`/api/drama/projects/${encodeURIComponent(projectId)}/assets/generate-pending`, {});
export const enqueueDramaProjectQueue = (projectId: string, episodeIds: string[]) => apiPost<{ queued: number }>(`/api/drama/projects/${encodeURIComponent(projectId)}/queue/enqueue`, { episodeIds });
export const pauseDramaProjectQueue = (projectId: string) => apiPost<{ ok: boolean }>(`/api/drama/projects/${encodeURIComponent(projectId)}/queue/pause`, {});
export const resumeDramaProjectQueue = (projectId: string) => apiPost<{ ok: boolean }>(`/api/drama/projects/${encodeURIComponent(projectId)}/queue/resume`, {});
export const clearDramaProjectQueue = (projectId: string) => apiPost<{ ok: boolean }>(`/api/drama/projects/${encodeURIComponent(projectId)}/queue/clear`, {});
