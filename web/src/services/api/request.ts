import axios from "axios";

export type ApiParams = Record<string, string | string[] | number | number[] | undefined>;
export const COOKIE_SESSION_TOKEN = "cookie-session";
let activeOrganizationId = "";

export function setActiveOrganizationId(organizationId: string) {
    activeOrganizationId = organizationId.trim();
}

export function getActiveOrganizationId() {
    return activeOrganizationId;
}

export function organizationHeaders(organizationId = activeOrganizationId): Record<string, string> {
    const value = organizationId.trim();
    return value ? { "X-Organization-ID": value } : {};
}

type ApiResponse<T> = {
    code: number;
    data: T;
    msg: string;
};

export function compactApiParams(params: ApiParams) {
    return Object.fromEntries(Object.entries(params).filter(([, value]) => value !== "" && value !== undefined && (!Array.isArray(value) || value.length > 0))) as ApiParams;
}

export function serializeApiParams(params?: ApiParams) {
    const queryParams = new URLSearchParams();
    for (const [key, value] of Object.entries(params || {})) {
        if (value === undefined) continue;
        if (Array.isArray(value)) value.forEach((item) => queryParams.append(key, String(item)));
        else queryParams.set(key, String(value));
    }
    return queryParams;
}

export async function apiGet<T>(url: string, params?: ApiParams, token?: string, options?: { signal?: AbortSignal }) {
    return apiRequest<T>({
        url,
        method: "GET",
        params: params || undefined,
        headers: authorizationHeaders(token),
        signal: options?.signal,
    });
}

export async function apiPost<T>(url: string, body?: unknown, token?: string, options?: { signal?: AbortSignal; timeout?: number; organizationId?: string }) {
    return apiRequest<T>({
        url,
        method: "POST",
        data: body ?? {},
        headers: {
            "Content-Type": "application/json",
            ...authorizationHeaders(token),
        },
        signal: options?.signal,
        timeout: options?.timeout,
        organizationId: options?.organizationId,
    });
}

export async function apiPatch<T>(url: string, body?: unknown, token?: string) {
    return apiRequest<T>({
        url,
        method: "PATCH",
        data: body ?? {},
        headers: {
            "Content-Type": "application/json",
            ...authorizationHeaders(token),
        },
    });
}

export async function apiDelete<T>(url: string, token?: string) {
    return apiRequest<T>({
        url,
        method: "DELETE",
        headers: authorizationHeaders(token),
    });
}

export function authorizationHeaders(token?: string): Record<string, string> {
    return token && token !== COOKIE_SESSION_TOKEN ? { Authorization: `Bearer ${token}` } : {};
}

async function apiRequest<T>(config: { url: string; method: "GET" | "POST" | "PATCH" | "DELETE"; params?: ApiParams; data?: unknown; headers?: Record<string, string>; signal?: AbortSignal; timeout?: number; organizationId?: string }) {
    let response;
    try {
        const organizationId = config.organizationId === undefined ? activeOrganizationId : config.organizationId.trim();
        response = await axios.request<ApiResponse<T>>({
            url: config.url,
            method: config.method,
            params: config.params,
            paramsSerializer: { serialize: (params) => serializeApiParams(params as ApiParams).toString() },
            data: config.data,
            headers: { ...config.headers, ...organizationHeaders(organizationId) },
            signal: config.signal,
            timeout: config.timeout,
            validateStatus: () => true,
        });
    } catch (err) {
        if (axios.isCancel(err) || (axios.isAxiosError(err) && err.code === "ERR_CANCELED")) {
            throw new Error("请求已取消");
        }
        if (
            axios.isAxiosError(err) &&
            (err.code === "ECONNABORTED" ||
                err.code === "ETIMEDOUT" ||
                String(err.message || "")
                    .toLowerCase()
                    .includes("timeout"))
        ) {
            throw new Error("请求等待超时：服务端任务可能仍在后台执行并落库，请稍后刷新页面查看结果，避免立即重复提交");
        }
        throw new Error("接口连接失败，请确认后端服务已启动");
    }

    const result = response.data;
    if (!result || typeof result !== "object") {
        throw new Error(response.status === 404 ? "接口不存在，请确认后端服务已启动" : "接口返回异常，请稍后重试");
    }

    const payload = result as ApiResponse<T>;
    if (response.status < 200 || response.status >= 300 || payload.code !== 0) {
        throw new Error(payload.msg || "请求失败");
    }

    return payload.data;
}
