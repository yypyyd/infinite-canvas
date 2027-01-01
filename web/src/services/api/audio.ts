import axios from "axios";

import { audioMimeType, normalizeAudioFormatValue, normalizeAudioSpeedValue, normalizeAudioVoiceValue } from "@/lib/audio-generation";
import { authorizationHeaders, organizationHeaders } from "@/services/api/request";
import { uploadMediaFile, type UploadedFile } from "@/services/file-storage";
import type { AiConfig } from "@/stores/use-config-store";
import { useUserStore } from "@/stores/use-user-store";

type RequestOptions = { signal?: AbortSignal };

function aiApiUrl(_config: AiConfig, path: string) {
    return `/api/v1${path}`;
}

function aiHeaders(_config: AiConfig) {
    const token = useUserStore.getState().token;
    return { ...authorizationHeaders(token), ...organizationHeaders(), "Content-Type": "application/json", "Idempotency-Key": crypto.randomUUID() };
}

function refreshRemoteUser(_config: AiConfig) {
    void useUserStore.getState().hydrateUser();
}

export async function requestAudioGeneration(config: AiConfig, prompt: string, options?: RequestOptions): Promise<Blob> {
    const model = (config.model || config.audioModel).trim();
    assertAudioConfig(config, model);
    const format = normalizeAudioFormatValue(config.audioFormat);
    const instructions = config.audioInstructions.trim();
    const kind = config.audioKind === "music" || config.audioKind === "sfx" ? config.audioKind : "speech";
    const path = kind === "music" ? "/audio/music" : kind === "sfx" ? "/audio/sfx" : "/audio/speech";
    const payload =
        kind === "speech"
            ? {
                  model,
                  input: prompt,
                  voice: normalizeAudioVoiceValue(config.audioVoice),
                  response_format: format,
                  speed: Number(normalizeAudioSpeedValue(config.audioSpeed)),
                  ...(instructions ? { instructions } : {}),
              }
            : {
                  model,
                  prompt,
                  response_format: format,
                  ...(instructions ? { instructions } : {}),
              };

    try {
        const response = await axios.post<Blob>(aiApiUrl(config, path), payload, { headers: aiHeaders(config), responseType: "blob", signal: options?.signal });
        await assertAudioBlob(response.data);
        refreshRemoteUser(config);
        return response.data.type.startsWith("audio/") ? response.data : new Blob([response.data], { type: audioMimeType(format) });
    } catch (error) {
        throw new Error(await readAxiosError(error, "音频生成失败"));
    }
}

export async function storeGeneratedAudio(blob: Blob, format = "mp3"): Promise<UploadedFile> {
    const audio = blob.type.startsWith("audio/") ? blob : new Blob([blob], { type: audioMimeType(format) });
    return uploadMediaFile(audio, "audio");
}

function assertAudioConfig(_config: AiConfig, model: string) {
    if (!model) throw new Error("请先配置音频模型");
}

async function assertAudioBlob(blob: Blob) {
    if (!blob.type.includes("json")) return;
    let payload: { code?: number; msg?: string; error?: { message?: string } };
    try {
        payload = JSON.parse(await blob.text()) as { code?: number; msg?: string; error?: { message?: string } };
    } catch {
        return;
    }
    if (typeof payload.code === "number" && payload.code !== 0) throw new Error(payload.msg || "音频生成失败");
    if (payload.error?.message) throw new Error(payload.error.message);
}

async function readAxiosError(error: unknown, fallback: string) {
    if (axios.isCancel(error)) return "请求已取消";
    if (axios.isAxiosError<{ error?: { message?: string }; msg?: string; code?: number } | Blob>(error)) {
        const responseData = error.response?.data;
        if (responseData instanceof Blob) {
            try {
                const parsed = JSON.parse(await responseData.text()) as { error?: { message?: string }; msg?: string };
                if (parsed.msg || parsed.error?.message) return parsed.msg || parsed.error?.message || fallback;
            } catch {
                // ignore non-json blob
            }
            return statusMessage(error.response?.status, fallback);
        }
        return responseData?.msg || responseData?.error?.message || statusMessage(error.response?.status, fallback);
    }
    if (error instanceof DOMException && error.name === "AbortError") return "请求已取消";
    return error instanceof Error ? error.message : fallback;
}

function statusMessage(status: number | undefined, fallback: string) {
    if (status === 401 || status === 403) return "鉴权失败，请联系管理员检查模型权限";
    if (status === 429) return "请求被限流或额度不足，请稍后重试";
    return status ? `${fallback}（${status}）` : fallback;
}
