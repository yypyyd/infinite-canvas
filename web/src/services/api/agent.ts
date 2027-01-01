import { apiGet, apiPost, organizationHeaders } from "./request";

export type AgentSession = {
    id: string;
    projectId: string;
    profile: string;
    title: string;
    status: "active" | "archived";
    createdAt: string;
    updatedAt: string;
};

export type AgentMemory = { id: string; projectId: string; key: string; content: string; kind: string; expiresAt?: string; status: "active" | "forgotten" };
export function listAgentMemories(projectId: string, page = 1) {
    return apiGet<{ items: AgentMemory[]; total: number }>(`/api/v1/agent/memories?projectId=${encodeURIComponent(projectId)}&page=${page}`);
}
export function updateAgentMemory(id: string, request: { content?: string; forget?: boolean }) {
    return apiPost<AgentMemory>(`/api/v1/agent/memories/${encodeURIComponent(id)}`, request);
}

export type AgentMessage = {
    id: string;
    sessionId: string;
    role: "user" | "assistant";
    content: string;
    sequence: number;
    createdAt: string;
};

export type AgentRun = {
    id: string;
    sessionId: string;
    model: string;
    status: "running" | "waiting_tool" | "waiting_confirmation" | "completed" | "failed" | "cancelled";
    error?: string;
    startedAt: string;
    completedAt?: string;
    maxToolCalls: number;
    maxMediaCalls: number;
    maxDurationSec: number;
    maxCredits: number;
    budgetReason?: "tool_calls" | "media_calls" | "duration" | "credits";
    streamReconnects: number;
    toolLeaseTakeovers: number;
};

export type AgentRunBudget = { maxToolCalls: number; maxMediaCalls: number; maxDurationSec: number; maxCredits: number };

export type AgentMediaOptions = { model?: string; size?: string; quality?: string; resolution?: string; generateAudio?: boolean; configNodeId?: string; mode?: "image" | "video"; count?: number; duration?: number };

export type AgentCanvasNode = {
    id: string;
    type: string;
    title: string;
    x: number;
    y: number;
    width: number;
    height: number;
    content?: string;
    prompt?: string;
    references?: string[];
    storageKey?: string;
    settings?: Omit<AgentMediaOptions, "mode"> & { mode?: string };
    keyframeIds?: string[];
    status?: string;
};

export type AgentCanvasConnection = {
    from: string;
    to: string;
};

export type AgentCanvasViewport = { x: number; y: number; width: number; height: number; zoom?: number };

export type AgentCanvasContext = {
    autonomy: "cautious" | "standard" | "autonomous";
    viewport?: AgentCanvasViewport;
    selectedNodeIds: string[];
    focusNodeIds: string[];
    visibleNodeIds?: string[];
    nodes: AgentCanvasNode[];
    connections: AgentCanvasConnection[];
    defaults?: Record<string, string>;
};

export type AgentCanvasPlacement = "center" | "right_of_selection" | "below_selection" | "viewport";

export type AgentCanvasOp =
    | { op: "add_text"; ref: string; text: string; x: number; y: number; width?: number; height?: number; sourceNodeIds?: string[] }
    | (Omit<AgentMediaOptions, "configNodeId"> & { op: "add_config"; ref: string; x: number; y: number; width?: number; height?: number; prompt?: string; sourceNodeIds?: string[] })
    | { op: "connect"; from: string; to: string }
    | { op: "move"; nodeId: string; x: number; y: number }
    | { op: "resize"; nodeId: string; width: number; height: number };

export type AgentCanvasOpResult = { op: AgentCanvasOp["op"]; ref?: string; nodeId?: string; fromNodeId?: string; toNodeId?: string; x?: number; y?: number; adjusted?: boolean };

export type AgentPlanStep = { step: string; status: "pending" | "in_progress" | "completed" };

export type AgentAskOption = { label: string; description?: string };

export type CanvasComposeSubtitle = {
    text: string;
    startSec: number;
    endSec: number;
};

export type CanvasComposeClip = {
    nodeId: string;
    storageKey?: string;
    kind?: "video" | "image";
    trimStartSec?: number;
    trimEndSec?: number;
    durationSec?: number;
    motion?: "none" | "zoom_in" | "zoom_out" | "pan_left" | "pan_right";
    muteOriginal?: boolean;
    voiceNodeId?: string;
    voiceStorageKey?: string;
    subtitle?: string;
    subtitleStartSec?: number;
    subtitleEndSec?: number;
    subtitles?: CanvasComposeSubtitle[];
};

export type CanvasComposeSpec = {
    title?: string;
    replaceNodeId?: string;
    clips: CanvasComposeClip[];
    aspectRatio?: "9:16" | "16:9" | "1:1" | "3:4" | "4:3";
    resolution?: "720p" | "1080p";
    bgmNodeId?: string;
    bgmStorageKey?: string;
    bgmVolume?: number;
    transition?: "cut" | "fade";
    cloudServerId?: string;
};

export type AgentToolArguments =
    | { query?: string; nodeIds?: string[]; offset?: number }
    | { explanation?: string; steps: AgentPlanStep[] }
    | { skillId: string }
    | (AgentMediaOptions & { prompt: string; count: number; referenceNodeIds?: string[] })
    | (AgentMediaOptions & { nodeId: string; prompt: string; count: number })
    | { nodeId: string; rows: number; columns: number; insetRatio?: number }
    | { nodeIds: string[]; criteria: string }
    | (AgentMediaOptions & { prompt: string; duration: number; imageNodeId?: string; imageNodeIds?: string[]; videoNodeIds?: string[]; audioNodeIds?: string[] })
    | { nodeId: string; position?: "last" | "first" | "seconds"; seconds?: number }
    | { text: string; kind?: "speech" | "music" | "sfx"; model?: string; voice?: string; speed?: string; format?: string; instructions?: string; sourceNodeIds?: string[] }
    | CanvasComposeSpec
    | { nodeId: string; criteria: string }
    | { nodeIds: string[]; mode: "horizontal" | "vertical" | "grid" | "flow"; gap: number }
    | { text: string; placement: AgentCanvasPlacement; sourceNodeIds?: string[] }
    | (AgentMediaOptions & { placement: AgentCanvasPlacement; sourceNodeIds?: string[]; prompt?: string })
    | { fromNodeId: string; toNodeId: string }
    | { nodeIds: string[] }
    | { nodeId: string; text: string }
    | { header?: string; question: string; options: AgentAskOption[] }
    | { kind: "preference" | "fact" | "constraint" | "experience"; key: string; content: string; scope: "project" | "user"; confidence: number; expiresInDays: number }
    | { key: string; scope: "project" | "user" }
    | { ops: AgentCanvasOp[] };

export type AgentToolName =
    | "canvas.read"
    | "canvas.plan"
    | "skill.read"
    | "image.generate"
    | "image.edit"
    | "image.split_grid"
    | "image.inspect"
    | "video.generate"
    | "video.extract_frame"
    | "video.compose"
    | "video.inspect"
    | "audio.generate"
    | "canvas.arrange"
    | "canvas.add_text"
    | "canvas.add_config"
    | "canvas.connect"
    | "canvas.apply_ops"
    | "canvas.delete"
    | "canvas.update_text"
    | "agent.ask_user"
    | "agent.remember"
    | "agent.forget";

export type AgentToolInspection = {
    status: "passed" | "needs_revision" | "unavailable";
    verdict?: "keep" | "trim" | "fix_reference" | "regenerate";
    summary: string;
    issues: string[];
    revisedPrompt?: string;
    trimStartSec?: number;
    trimEndSec?: number;
};

/** 服务端执行生成时随 tool.call 下发的规格：页面据此放占位节点、写生成记录，并在完成后把结果落到画布。 */
export type AgentMediaPresentation = {
    type: "image" | "video" | "audio";
    nodeIds: string[];
    prompt: string;
    sourceNodeIds: string[];
    model: string;
    size?: string;
    quality?: string;
    resolution?: string;
    seconds?: number;
    composeSpec?: CanvasComposeSpec;
};

export type AgentEvent = {
    id: string;
    runId: string;
    sequence: number;
    type:
        | "run.started"
        | "plan.updated"
        | "message.delta"
        | "message.stream"
        | "message.commentary"
        | "reasoning.stream"
        | "tool.preview"
        | "tool.confirmation_required"
        | "tool.call"
        | "tool.completed"
        | "tool.reverted"
        | "run.completed"
        | "run.failed"
        | "run.cancelled";
    data: {
        content?: string;
        reasoning?: string;
        streaming?: boolean;
        index?: number;
        error?: string;
        status?: "success" | "failed" | "approved" | "rejected";
        reason?: "tool_reverted";
        callId?: string;
        name?: AgentToolName;
        arguments?: AgentToolArguments;
        explanation?: string;
        steps?: AgentPlanStep[];
        output?: {
            answer?: string;
            error?: string;
            inspection?: AgentToolInspection;
            memory?: { id?: string; key: string; status: "active" | "forgotten"; scope: "project" | "user" };
            skill?: { id: string; title: string };
            images?: { nodeId: string; storageKey: string }[];
            video?: { nodeId: string; storageKey: string; durationMs?: number; composeSpec?: CanvasComposeSpec };
            audio?: { nodeId: string; storageKey: string; durationMs?: number };
        };
        meta?: { needsClaim?: boolean; retryOf?: string; executor?: "server"; media?: AgentMediaPresentation };
    };
    createdAt: string;
};

export type AgentSessionTimeline = {
    session: AgentSession;
    messages: AgentMessage[];
    runs: { run: AgentRun; messageId: string; referenceNodeIds: string[]; events: AgentEvent[] | null; pendingPresentations: string[] }[];
};

export function listAgentSessions(projectId: string) {
    return apiGet<AgentSession[]>(`/api/v1/agent/sessions?projectId=${encodeURIComponent(projectId)}`);
}

export function getAgentSessionTimeline(sessionId: string) {
    return apiGet<AgentSessionTimeline>(`/api/v1/agent/sessions/${encodeURIComponent(sessionId)}/timeline`);
}

export function archiveAgentSession(sessionId: string) {
    return apiPost<{ status: "archived" }>(`/api/v1/agent/sessions/${encodeURIComponent(sessionId)}/archive`);
}

export function createAgentSession(projectId: string, title = "新对话", sessionId?: string) {
    return apiPost<AgentSession>("/api/v1/agent/sessions", { sessionId, projectId, title, profile: {} });
}

export function submitAgentMessage(sessionId: string, runId: string, content: string, model: string, canvasContext: AgentCanvasContext, canvasSnapshot: unknown, budget: AgentRunBudget) {
    return apiPost<{ message: AgentMessage; run: AgentRun }>(`/api/v1/agent/sessions/${sessionId}/messages`, { runId, content, model, canvasContext, canvasSnapshot, budget });
}

export type AgentToolResult =
    | {
          callId: string;
          status: "success";
          observation: AgentCanvasContext;
          plan?: never;
          inspection?: never;
          images?: never;
          video?: never;
          audio?: never;
          nodeIds?: never;
          positions?: never;
          nodeId?: never;
          fromNodeId?: never;
          toNodeId?: never;
          text?: never;
          placement?: never;
          memory?: never;
          error?: never;
      }
    | {
          callId: string;
          status: "success";
          images: { nodeId: string; storageKey: string }[];
          plan?: never;
          inspection?: never;
          video?: never;
          audio?: never;
          nodeIds?: never;
          positions?: never;
          nodeId?: never;
          fromNodeId?: never;
          toNodeId?: never;
          text?: never;
          placement?: never;
          memory?: never;
          error?: never;
      }
    | {
          callId: string;
          status: "success";
          inspection: AgentToolInspection;
          plan?: never;
          images?: never;
          video?: never;
          audio?: never;
          nodeIds?: never;
          positions?: never;
          nodeId?: never;
          fromNodeId?: never;
          toNodeId?: never;
          text?: never;
          placement?: never;
          memory?: never;
          error?: never;
      }
    | {
          callId: string;
          status: "success";
          video: { nodeId: string; storageKey: string; durationMs?: number; composeSpec?: CanvasComposeSpec };
          plan?: never;
          inspection?: never;
          images?: never;
          audio?: never;
          nodeIds?: never;
          positions?: never;
          nodeId?: never;
          fromNodeId?: never;
          toNodeId?: never;
          text?: never;
          placement?: never;
          memory?: never;
          error?: never;
      }
    | {
          callId: string;
          status: "success";
          audio: { nodeId: string; storageKey: string; durationMs?: number };
          plan?: never;
          inspection?: never;
          images?: never;
          video?: never;
          nodeIds?: never;
          positions?: never;
          nodeId?: never;
          fromNodeId?: never;
          toNodeId?: never;
          text?: never;
          placement?: never;
          memory?: never;
          error?: never;
      }
    | {
          callId: string;
          status: "success";
          nodeIds: string[];
          positions: { nodeId: string; x: number; y: number }[];
          plan?: never;
          inspection?: never;
          images?: never;
          video?: never;
          audio?: never;
          nodeId?: never;
          fromNodeId?: never;
          toNodeId?: never;
          text?: never;
          placement?: never;
          memory?: never;
          error?: never;
      }
    | {
          callId: string;
          status: "success";
          nodeId: string;
          placement: AgentCanvasPlacement;
          plan?: never;
          inspection?: never;
          images?: never;
          video?: never;
          audio?: never;
          nodeIds?: never;
          positions?: never;
          fromNodeId?: never;
          toNodeId?: never;
          text?: never;
          memory?: never;
          error?: never;
      }
    | {
          callId: string;
          status: "success";
          fromNodeId: string;
          toNodeId: string;
          plan?: never;
          inspection?: never;
          images?: never;
          video?: never;
          audio?: never;
          nodeIds?: never;
          positions?: never;
          nodeId?: never;
          text?: never;
          placement?: never;
          memory?: never;
          error?: never;
      }
    | {
          callId: string;
          status: "success";
          nodeIds: string[];
          plan?: never;
          inspection?: never;
          images?: never;
          video?: never;
          audio?: never;
          positions?: never;
          nodeId?: never;
          fromNodeId?: never;
          toNodeId?: never;
          text?: never;
          placement?: never;
          memory?: never;
          error?: never;
      }
    | {
          callId: string;
          status: "success";
          nodeId: string;
          text: string;
          plan?: never;
          inspection?: never;
          images?: never;
          video?: never;
          audio?: never;
          nodeIds?: never;
          positions?: never;
          fromNodeId?: never;
          toNodeId?: never;
          placement?: never;
          memory?: never;
          error?: never;
      }
    | {
          callId: string;
          status: "success";
          memory: { id?: string; key: string; status: "active" | "forgotten"; scope: "project" | "user" };
          plan?: never;
          inspection?: never;
          images?: never;
          video?: never;
          audio?: never;
          nodeIds?: never;
          positions?: never;
          nodeId?: never;
          fromNodeId?: never;
          toNodeId?: never;
          text?: never;
          placement?: never;
          error?: never;
      }
    | {
          callId: string;
          status: "success";
          nodeIds: string[];
          ops: AgentCanvasOpResult[];
          positions?: never;
          plan?: never;
          inspection?: never;
          images?: never;
          video?: never;
          audio?: never;
          nodeId?: never;
          fromNodeId?: never;
          toNodeId?: never;
          text?: never;
          placement?: never;
          memory?: never;
          error?: never;
      }
    | {
          callId: string;
          status: "failed";
          error: string;
          plan?: never;
          inspection?: never;
          images?: never;
          video?: never;
          audio?: never;
          nodeIds?: never;
          positions?: never;
          nodeId?: never;
          fromNodeId?: never;
          toNodeId?: never;
          text?: never;
          placement?: never;
          memory?: never;
      };

export function submitAgentToolResult(runId: string, executionToken: string, result: AgentToolResult, canvasContext?: AgentCanvasContext) {
    return apiPost<AgentRun>(`/api/v1/agent/runs/${runId}/tool-results`, { ...result, executionToken, canvasContext });
}

export function claimAgentToolExecution(runId: string, callId: string, token: string) {
    return apiPost<{ status: "claimed" }>(`/api/v1/agent/runs/${runId}/tool-claims`, { callId, token });
}

/** 认领、续期或完成（done）把服务端生成结果落到画布的工作；busy 表示另一个页面正在处理，done 表示已经落地。 */
export function claimAgentToolPresentation(runId: string, callId: string, token: string, done = false, canvasContext?: AgentCanvasContext) {
    return apiPost<{ status: "claimed" | "busy" | "done" }>(`/api/v1/agent/runs/${runId}/tool-presentations`, { callId, token, done, canvasContext });
}

/** 页面离开时让出落地租约，重新打开的页面可以立刻接手；keepalive 保证页面卸载过程中也能发出。 */
export function releaseAgentToolPresentation(runId: string, callId: string, token: string) {
    void fetch(`/api/v1/agent/runs/${runId}/tool-presentations`, {
        method: "POST",
        keepalive: true,
        credentials: "include",
        headers: { "Content-Type": "application/json", ...organizationHeaders() },
        body: JSON.stringify({ callId, token, release: true }),
    }).catch(() => {});
}

export function getAgentRun(runId: string) {
    return apiGet<AgentRun>(`/api/v1/agent/runs/${runId}`);
}

export function listRecoverableAgentRuns(projectId: string) {
    return apiGet<{ run: AgentRun; content: string; referenceNodeIds: string[]; authorizedNodeIds: string[] }[]>(`/api/v1/agent/runs?projectId=${encodeURIComponent(projectId)}`);
}

export type AgentStepDiagnostic = {
    callId?: string;
    type: "completion" | "tool";
    toolName?: AgentToolName;
    status: "running" | "completed" | "failed" | "cancelled";
    confirmation?: "approved" | "rejected";
    error?: string;
    startedAt: string;
    completedAt?: string;
    durationMs: number;
    retryable: boolean;
    revertible: boolean;
    reverted: boolean;
};

export type AgentRunDiagnostics = Pick<AgentRun, "id" | "status" | "model" | "error" | "startedAt" | "completedAt"> & {
    durationMs: number;
    canRevert: boolean;
    budget: AgentRunBudget;
    usage: { toolCalls: number; mediaCalls: number; durationSec: number; streamReconnects: number; credits: number; toolLeaseTakeovers: number };
    budgetReason?: "tool_calls" | "media_calls" | "duration" | "credits";
    plan: { id: string; revision: number; position: number; title: string; status: "pending" | "running" | "completed" | "failed" | "skipped"; reason?: string }[];
    steps: AgentStepDiagnostic[];
};

export function getAgentRunDiagnostics(runId: string) {
    return apiGet<AgentRunDiagnostics>(`/api/v1/agent/runs/${runId}/diagnostics`);
}

export function retryAgentStep(runId: string, callId: string) {
    return apiPost<{ run: AgentRun; callId: string; sourceCallId: string }>(`/api/v1/agent/runs/${runId}/steps/${encodeURIComponent(callId)}/retry`);
}

export function cancelAgentRun(runId: string) {
    return apiPost<AgentRun>(`/api/v1/agent/runs/${runId}/cancel`);
}

export function revertAgentTool(runId: string, callId: string) {
    return apiPost<AgentRun>(`/api/v1/agent/runs/${runId}/tool-reverts`, { callId });
}

export function revertAgentRun(runId: string, callIds: string[]) {
    return apiPost<{ run: AgentRun; callIds: string[]; snapshot: { nodes: unknown[]; connections: unknown[] }; snapshotChecksum: string }>(`/api/v1/agent/runs/${runId}/revert`, { callIds });
}

export type AgentFeedbackSignal = "accepted" | "helpful" | "unhelpful" | "deleted" | "corrected";

export function submitAgentFeedback(runId: string, signal: AgentFeedbackSignal, note?: string) {
    return apiPost<{ feedback: { id: string; runId: string; signal: AgentFeedbackSignal; note?: string }; adjustedMemories: number }>(`/api/v1/agent/runs/${runId}/feedback`, { signal, note });
}

export function getAgentToolResultReceipt(runId: string, callId: string) {
    return apiGet<{ status: "pending" | "completed" | "rejected" | "failed" | "cancelled"; result?: AgentToolResult }>(`/api/v1/agent/runs/${runId}/tool-results/${encodeURIComponent(callId)}`);
}

export function confirmAgentTool(runId: string, callId: string, decision: "approved" | "rejected", answer?: string, canvasContext?: AgentCanvasContext) {
    return apiPost<AgentRun>(`/api/v1/agent/runs/${runId}/confirmation`, { callId, decision, answer, canvasContext });
}

export async function streamAgentRun(runId: string, onEvent: (event: AgentEvent) => void | Promise<void>, signal?: AbortSignal, after = 0, onProcessed?: (sequence: number) => void) {
    const response = await fetch(`/api/v1/agent/runs/${runId}/events${after > 0 ? `?after=${after}` : ""}`, {
        credentials: "include",
        headers: organizationHeaders(),
        signal,
    });
    if (!response.ok || !response.body) throw new Error("助手事件流连接失败");

    const reader = response.body.getReader();
    const decoder = new TextDecoder();
    let buffer = "";
    while (true) {
        const { done, value } = await reader.read();
        if (done) break;
        buffer += decoder.decode(value, { stream: true });
        const blocks = buffer.split("\n\n");
        buffer = blocks.pop() || "";
        for (const block of blocks) {
            const data = block
                .split("\n")
                .find((line) => line.startsWith("data: "))
                ?.slice(6);
            if (data) {
                const event = JSON.parse(data) as AgentEvent;
                await onEvent(event);
                // 流式正文等临时事件没有序号，不能推进重连游标。
                if (event.sequence > 0) onProcessed?.(event.sequence);
            }
        }
    }
}
