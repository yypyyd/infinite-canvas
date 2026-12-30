import { afterEach, expect, mock, test } from "bun:test";
import axios from "axios";

import { requestVideoGeneration, resumeVideoGeneration } from "../src/services/api/video";
import { useConfigStore } from "../src/stores/use-config-store";
import { useUserStore } from "../src/stores/use-user-store";

const originalGet = axios.get;
const originalPost = axios.post;
const originalRequest = axios.request;

afterEach(() => {
    axios.get = originalGet;
    axios.post = originalPost;
    axios.request = originalRequest;
});

function axiosStatusError(status: number, url: string) {
    return Object.assign(new Error(`Request failed with status code ${status}`), {
        isAxiosError: true,
        config: { url },
        response: { status, statusText: "Origin Time-out", data: "<html>524</html>", headers: {}, config: { url } },
    });
}

test("视频轮询遇到 524 且服务端任务已完成时应恢复交付而不是报失败", async () => {
    useUserStore.setState({ token: "test-token", hydrateUser: mock(async () => {}) } as never);
    let pollCount = 0;

    axios.get = (async (url: string) => {
        if (url.startsWith("/api/v1/videos/evt-524")) {
            pollCount += 1;
            if (pollCount === 1) throw axiosStatusError(524, url);
            return { data: { id: "evt-524", status: "completed", storage_key: "video:generated-524-1", bytes: 4096, mime_type: "video/mp4" }, headers: {} };
        }
        throw new Error(`unexpected GET ${url}`);
    }) as typeof axios.get;

    axios.request = (async (config: { url?: string }) => {
        if (config.url === "/api/generation-tasks/recovery") {
            return {
                status: 200,
                data: {
                    code: 0,
                    msg: "ok",
                    data: {
                        requestId: "req-524",
                        model: "muse-video",
                        modality: "video",
                        path: "/videos",
                        status: "success",
                        upstreamTaskId: "evt-524",
                        storageKeys: ["video:generated-524-1"],
                        createdAt: new Date().toISOString(),
                        updatedAt: new Date().toISOString(),
                    },
                },
            };
        }
        throw new Error(`unexpected request ${config.url}`);
    }) as typeof axios.request;

    const result = await resumeVideoGeneration("muse-video", "req-524", "evt-524");
    expect(result.storageKey).toBe("video:generated-524-1");
});

test("视频提交 POST 遇到 524 但服务端已建单时应通过恢复接口续接完成", async () => {
    useUserStore.setState({ token: "test-token", hydrateUser: mock(async () => {}) } as never);
    useConfigStore.setState({
        publicSettings: {
            modelChannel: {
                models: [
                    {
                        id: "muse-video",
                        name: "Muse Video",
                        modality: "video",
                        operations: ["generation"],
                        aspectRatios: ["16:9"],
                        resolutionTiers: ["720p"],
                        durations: [30],
                    },
                ],
            },
        },
    } as never);

    axios.post = (async (url: string) => {
        if (url === "/api/v1/videos") throw axiosStatusError(524, url);
        throw new Error(`unexpected POST ${url}`);
    }) as typeof axios.post;

    axios.get = (async (url: string) => {
        if (url === "/api/v1/videos/evt-post-524") {
            return { data: { id: "evt-post-524", status: "completed", storage_key: "video:generated-post-524-1", bytes: 8192, mime_type: "video/mp4" }, headers: {} };
        }
        throw new Error(`unexpected GET ${url}`);
    }) as typeof axios.get;

    axios.request = (async (config: { url?: string }) => {
        if (config.url === "/api/generation-tasks/recovery") {
            return {
                status: 200,
                data: {
                    code: 0,
                    msg: "ok",
                    data: {
                        requestId: "req-post-524",
                        model: "muse-video",
                        modality: "video",
                        path: "/videos",
                        status: "running",
                        upstreamTaskId: "evt-post-524",
                        storageKeys: [],
                        createdAt: new Date().toISOString(),
                        updatedAt: new Date().toISOString(),
                    },
                },
            };
        }
        throw new Error(`unexpected request ${config.url}`);
    }) as typeof axios.request;

    const result = await requestVideoGeneration(
        {
            model: "muse-video",
            videoModel: "muse-video",
            size: "16:9",
            vquality: "720p",
            videoSeconds: "30",
            videoGenerateAudio: "true",
        } as never,
        "a cinematic 30s shot",
        [],
        [],
        [],
        { idempotencyKey: "req-post-524" },
    );
    expect(result.storageKey).toBe("video:generated-post-524-1");
});

test("视频轮询遇到 524 且服务端仍在运行中时应继续重试直至完成", async () => {
    useUserStore.setState({ token: "test-token", hydrateUser: mock(async () => {}) } as never);
    let pollCount = 0;

    axios.get = (async (url: string) => {
        if (url.startsWith("/api/v1/videos/evt-retry-524")) {
            pollCount += 1;
            if (pollCount === 1) throw axiosStatusError(524, url);
            return { data: { id: "evt-retry-524", status: "completed", storage_key: "video:generated-retry-524-1", bytes: 2048, mime_type: "video/mp4" }, headers: {} };
        }
        throw new Error(`unexpected GET ${url}`);
    }) as typeof axios.get;

    axios.request = (async (config: { url?: string }) => {
        if (config.url === "/api/generation-tasks/recovery") {
            return {
                status: 200,
                data: {
                    code: 0,
                    msg: "ok",
                    data: {
                        requestId: "req-retry-524",
                        model: "muse-video",
                        modality: "video",
                        path: "/videos",
                        status: "running",
                        upstreamTaskId: "evt-retry-524",
                        storageKeys: [],
                        createdAt: new Date().toISOString(),
                        updatedAt: new Date().toISOString(),
                    },
                },
            };
        }
        throw new Error(`unexpected request ${config.url}`);
    }) as typeof axios.request;

    const result = await resumeVideoGeneration("muse-video", "req-retry-524", "evt-retry-524");
    expect(pollCount).toBe(2);
    expect(result.storageKey).toBe("video:generated-retry-524-1");
});

test("视频轮询遇到 524 且服务端已判定失败时应返回真实失败原因", async () => {
    useUserStore.setState({ token: "test-token", hydrateUser: mock(async () => {}) } as never);

    axios.get = (async (url: string) => {
        throw axiosStatusError(524, url);
    }) as typeof axios.get;

    axios.request = (async (config: { url?: string }) => {
        if (config.url === "/api/generation-tasks/recovery") {
            return {
                status: 200,
                data: {
                    code: 0,
                    msg: "ok",
                    data: {
                        requestId: "req-fail-524",
                        model: "muse-video",
                        modality: "video",
                        path: "/videos",
                        status: "failed",
                        upstreamTaskId: "evt-fail-524",
                        errorMessage: "内容安全审核未通过",
                        createdAt: new Date().toISOString(),
                        updatedAt: new Date().toISOString(),
                    },
                },
            };
        }
        throw new Error(`unexpected request ${config.url}`);
    }) as typeof axios.request;

    await expect(resumeVideoGeneration("muse-video", "req-fail-524", "evt-fail-524")).rejects.toThrow("内容安全审核未通过");
});

test("视频 /content 下载遇到 503/524 时应通过任务恢复拿到归档视频", async () => {
    useUserStore.setState({ token: "test-token", hydrateUser: mock(async () => {}) } as never);

    axios.get = (async (url: string) => {
        if (url === "/api/v1/videos/evt-content-503") {
            return { data: { id: "evt-content-503", status: "completed" }, headers: {} };
        }
        if (url === "/api/v1/videos/evt-content-503/content") {
            throw axiosStatusError(503, url);
        }
        throw new Error(`unexpected GET ${url}`);
    }) as typeof axios.get;

    axios.request = (async (config: { url?: string }) => {
        if (config.url === "/api/generation-tasks/recovery") {
            return {
                status: 200,
                data: {
                    code: 0,
                    msg: "ok",
                    data: {
                        requestId: "req-content-503",
                        model: "muse-video",
                        modality: "video",
                        path: "/videos",
                        status: "success",
                        upstreamTaskId: "evt-content-503",
                        storageKeys: ["video:generated-content-503-1"],
                        createdAt: new Date().toISOString(),
                        updatedAt: new Date().toISOString(),
                    },
                },
            };
        }
        throw new Error(`unexpected request ${config.url}`);
    }) as typeof axios.request;

    const result = await resumeVideoGeneration("muse-video", "req-content-503", "evt-content-503");
    expect(result.storageKey).toBe("video:generated-content-503-1");
});
