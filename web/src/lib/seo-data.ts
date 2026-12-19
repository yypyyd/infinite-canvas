import { SITE_URL } from "@/constant/env";
import type { AdminPublicModelChannelSettings } from "@/services/api/admin";
import type { PromptListResponse } from "@/services/api/prompts";

const apiBaseUrl = () => (process.env.API_BASE_URL || "http://127.0.0.1:8080").replace(/\/+$/, "");

async function fetchPublicJson<T>(path: string, timeoutMs = 2000): Promise<T | null> {
    try {
        const response = await fetch(`${apiBaseUrl()}${path}`, {
            cache: "no-store",
            headers: { accept: "application/json" },
            signal: AbortSignal.timeout(timeoutMs),
        });
        if (!response.ok) return null;
        const payload = (await response.json()) as { code?: number; data?: T };
        return payload?.code === 0 && payload.data ? payload.data : null;
    } catch {
        return null;
    }
}

export async function fetchServerPublicModelChannel(): Promise<AdminPublicModelChannelSettings | null> {
    const data = await fetchPublicJson<{ modelChannel?: AdminPublicModelChannelSettings }>("/api/settings");
    return data?.modelChannel || null;
}

export async function fetchServerPrompts(page = 1, pageSize = 20): Promise<PromptListResponse | null> {
    return fetchPublicJson<PromptListResponse>(`/api/prompts?page=${page}&pageSize=${pageSize}`);
}

export function activePublicModels(modelChannel: AdminPublicModelChannelSettings | null) {
    if (!modelChannel) return [];
    const available = new Set(modelChannel.availableModels || []);
    return (modelChannel.models || [])
        .filter((model) => model.enabled !== false && available.has(model.id) && (model.modality === "image" || model.modality === "video" || model.modality === "audio"))
        .slice()
        .sort((left, right) => (left.sort || 0) - (right.sort || 0) || left.id.localeCompare(right.id));
}

export async function buildLlmsTxt() {
    const [modelChannel, prompts] = await Promise.all([fetchServerPublicModelChannel(), fetchServerPrompts(1, 10)]);
    const models = activePublicModels(modelChannel);
    const lines = [
        "# 幻图 (Huantu)",
        "",
        "> 免费在线 AI 生图、AI 视频生成与无限画布创作平台，提供兼容 OpenAI SDK 的统一 API 接入服务。",
        "",
        "## 公开页面",
        `- [首页](${SITE_URL}/): 幻图产品介绍与快速创作入口`,
        `- [灵感模板](${SITE_URL}/prompts): ${prompts?.total ? `收录 ${prompts.total} 条` : "精选"} AI 生图与视频提示词模板库`,
        `- [模型广场](${SITE_URL}/api-docs): ${models.length ? `当前开放 ${models.length} 个模型` : "开放模型"}、实时状态与算力定价`,
        `- [API 对接文档](${SITE_URL}/api-docs/integration): OpenAI SDK 兼容接口参考（图片 / 视频 / 音频）`,
        `- [图片 API 文档](${SITE_URL}/api-docs/integration/image): POST /api/v1/images/generations 与 /images/edits`,
        `- [视频 API 文档](${SITE_URL}/api-docs/integration/video): POST /api/v1/videos 异步视频生成与查询`,
        `- [音频 API 文档](${SITE_URL}/api-docs/integration/audio): POST /api/v1/audio/speech 文本转语音`,
        `- [完整索引](${SITE_URL}/llms-full.txt): 包含全部开放模型规格、API 端点说明与精选提示词样例`,
        "",
    ];
    if (models.length) {
        lines.push("## 当前开放模型");
        for (const model of models) {
            const modality = model.modality === "image" ? "图片" : model.modality === "video" ? "视频" : "音频";
            lines.push(`- \`${model.id}\` (${model.name || model.id}) — ${modality}`);
        }
        lines.push("");
    }
    lines.push("## API 接入", `- Base URL: \`${SITE_URL}/api/v1\``, "- 鉴权方式: `Authorization: Bearer <API Key>`", "- 兼容协议: OpenAI SDK（`/models`、`/images/generations`、`/images/edits`、`/videos`、`/audio/speech`）", "");
    return lines.join("\n");
}

export async function buildLlmsFullTxt() {
    const [modelChannel, prompts] = await Promise.all([fetchServerPublicModelChannel(), fetchServerPrompts(1, 20)]);
    const models = activePublicModels(modelChannel);
    const rules = (modelChannel?.pricingRules || []).filter((rule) => rule.enabled !== false);
    const lines = [
        "# 幻图 (Huantu) — 完整参考索引",
        "",
        "> 幻图提供在线 AI 生图、视频生成、无限画布排版与一键成片 Agent，同时开放兼容 OpenAI SDK 的统一 HTTP API。",
        "",
        `站点地址: ${SITE_URL}`,
        `API Base URL: ${SITE_URL}/api/v1`,
        `Sitemap: ${SITE_URL}/sitemap.xml`,
        "",
        "## 开放模型规格",
    ];
    if (models.length) {
        for (const model of models) {
            const modality = model.modality === "image" ? "图片" : model.modality === "video" ? "视频" : "音频";
            const parts = [`类型: ${modality}`];
            if (model.operations?.length) parts.push(`能力: ${model.operations.join(", ")}`);
            if (model.resolutionTiers?.length) parts.push(`分辨率: ${model.resolutionTiers.join(", ")}`);
            if (model.aspectRatios?.length) parts.push(`比例: ${model.aspectRatios.join(", ")}`);
            if (model.durations?.length) parts.push(`时长: ${model.durations.join("s, ")}s`);
            const modelRules = rules.filter((rule) => rule.model === model.id && !rule.draft && rule.credits != null).map((rule) => `${rule.operation}${rule.resolutionTier ? `/${rule.resolutionTier}` : ""}: ${rule.credits} 算力/${rule.unit}`);
            if (modelRules.length) parts.push(`参考定价: ${modelRules.join("；")}`);
            lines.push(`### ${model.name || model.id} (\`${model.id}\`)`, parts.join(" | "), "");
        }
    } else {
        lines.push("当前暂无可读取的公开模型列表，请访问模型广场查看最新状态。", "");
    }
    lines.push(
        "## API 端点参考",
        "- `GET /api/v1/models` — 获取当前账号可用的模型列表与能力描述",
        "- `POST /api/v1/images/generations` — 文生图",
        "- `POST /api/v1/images/edits` — 参考图编辑/图生图（multipart `image`）",
        "- `POST /api/v1/videos` — 创建异步视频生成任务",
        "- `GET /api/v1/videos/{id}?model=...` — 查询异步视频任务状态",
        "- `GET /api/v1/videos/{id}/content` — 下载已完成视频 MP4",
        "- `POST /api/v1/audio/speech` — 文本转语音合成（直接返回音频二进制）",
        "",
    );
    if (prompts?.items?.length) {
        lines.push(`## 灵感模板样例（共 ${prompts.total} 条）`);
        for (const item of prompts.items) {
            const tags = item.tags?.length ? ` [${item.tags.slice(0, 4).join(" / ")}]` : "";
            lines.push(`- **${item.title}**${tags}: ${item.prompt.replace(/\s+/g, " ").slice(0, 140)}`);
        }
        lines.push("");
    }
    return lines.join("\n");
}
