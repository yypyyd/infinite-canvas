import { apiDelete, apiGet, apiPost } from "@/services/api/request";

export type McpAuthType = "none" | "bearer" | "header";

export type UserMCPTool = {
    name: string;
    title?: string;
    description?: string;
    enabled: boolean;
    blocked: boolean;
    blockedReason?: string;
    readOnly?: boolean;
    destructive?: boolean;
};

export type UserMCPServer = {
    id: string;
    userId: string;
    name: string;
    endpoint: string;
    authType: McpAuthType;
    authHeader: string;
    credentialHint: string;
    tools: UserMCPTool[];
    enabled: boolean;
    serverName: string;
    serverVersion: string;
    protocolVersion: string;
    lastStatus: "connected" | "error" | string;
    lastError: string;
    lastTestedAt: string;
    createdAt: string;
    updatedAt: string;
};

export type SaveUserMCPServerPayload = {
    id?: string;
    name: string;
    endpoint: string;
    authType: McpAuthType;
    authHeader?: string;
    credential?: string;
    enabled: boolean;
};

export type TestUserMCPServerPayload = {
    id?: string;
    endpoint: string;
    authType: McpAuthType;
    authHeader?: string;
    credential?: string;
};

export type TestUserMCPServerResult = {
    ok: boolean;
    latencyMs: number;
    serverName: string;
    serverVersion: string;
    protocolVersion: string;
    tools: UserMCPTool[];
    message: string;
};

export type UserMCPToolToggle = {
    name: string;
    enabled: boolean;
};

export function normalizeMcpAuthType(raw?: string | null): McpAuthType {
    const value = raw?.trim().toLowerCase();
    if (value === "bearer" || value === "header") return value;
    return "none";
}

export function fetchUserMCPServers(token?: string) {
    return apiGet<UserMCPServer[]>("/api/user/mcp-servers", undefined, token);
}

export function saveUserMCPServer(token: string, payload: SaveUserMCPServerPayload) {
    return apiPost<UserMCPServer>("/api/user/mcp-servers", payload, token, { timeout: 30000 });
}

export function testUserMCPServer(token: string, payload: TestUserMCPServerPayload) {
    return apiPost<TestUserMCPServerResult>("/api/user/mcp-servers/test", payload, token, { timeout: 30000 });
}

export function deleteUserMCPServer(token: string, id: string) {
    return apiDelete<boolean>(`/api/user/mcp-servers/${encodeURIComponent(id)}`, token);
}

export function refreshUserMCPServer(token: string, id: string) {
    return apiPost<UserMCPServer>(`/api/user/mcp-servers/${encodeURIComponent(id)}/refresh`, {}, token, { timeout: 30000 });
}

export function updateUserMCPTools(token: string, id: string, tools: UserMCPToolToggle[]) {
    return apiPost<UserMCPServer>(`/api/user/mcp-servers/${encodeURIComponent(id)}/tools`, { tools }, token);
}
