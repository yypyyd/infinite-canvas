import type { CanvasComposeSpec } from "@/services/api/agent";

export const CANVAS_AGENT_RUN_REVERTED_EVENT = "canvas-agent-run-reverted";

export type Position = {
    x: number;
    y: number;
};

export type ViewportTransform = {
    x: number;
    y: number;
    k: number;
};

export enum CanvasNodeType {
    Image = "image",
    Text = "text",
    Config = "config",
    Video = "video",
    Audio = "audio",
    Group = "group",
}

export type CanvasNodeStatus = "idle" | "success" | "loading" | "error";
export type CanvasGenerationMode = "text" | "image" | "video" | "audio";
export type CanvasImageGenerationType = "generation" | "edit";
export type CanvasTool = "select" | "pan";

export type CanvasNodeMetadata = {
    content?: string;
    composerContent?: string;
    prompt?: string;
    promptDraft?: string;
    status?: CanvasNodeStatus;
    errorDetails?: string;
    fontSize?: number;
    generationMode?: CanvasGenerationMode;
    generationType?: CanvasImageGenerationType;
    model?: string;
    size?: string;
    quality?: string;
    background?: string;
    imageFormat?: string;
    count?: number;
    seconds?: string;
    vquality?: string;
    generateAudio?: string;
    videoKeyframeIds?: string[];
    watermark?: string;
    audioKind?: "speech" | "music" | "sfx";
    audioVoice?: string;
    audioFormat?: string;
    audioSpeed?: string;
    audioInstructions?: string;
    references?: string[];
    naturalWidth?: number;
    naturalHeight?: number;
    freeResize?: boolean;
    isBatchRoot?: boolean;
    batchRootId?: string;
    batchChildIds?: string[];
    batchUsesReferenceImages?: boolean;
    primaryImageId?: string;
    imageBatchExpanded?: boolean;
    storageKey?: string;
    mimeType?: string;
    bytes?: number;
    durationMs?: number;
    generationRecordId?: string;
    agentRunId?: string;
    agentToolCallId?: string;
    agentGenerationIndex?: number;
    sourceNodeIds?: string[];
    splitFromNodeId?: string;
    splitRow?: number;
    splitColumn?: number;
    splitRows?: number;
    splitColumns?: number;
    sourceNaturalWidth?: number;
    sourceNaturalHeight?: number;
    composeSpec?: CanvasComposeSpec;
    composeJobId?: string;
    groupId?: string;
    groupColor?: string;
    posterUrl?: string;
    resourceLabel?: string;
};

export type CanvasNodeData = {
    id: string;
    type: CanvasNodeType;
    title: string;
    position: Position;
    width: number;
    height: number;
    metadata?: CanvasNodeMetadata;
};

export type CanvasConnection = {
    id: string;
    fromNodeId: string;
    toNodeId: string;
};

export type CanvasAssistantReference = {
    id: string;
    type: CanvasNodeType;
    title: string;
    dataUrl?: string;
    storageKey?: string;
    text?: string;
};

export type CanvasAssistantImage = {
    id: string;
    dataUrl: string;
    storageKey?: string;
    prompt: string;
    nodeId?: string;
    model?: string;
    agentRunId?: string;
    agentToolCallId?: string;
    sourceNodeIds?: string[];
};

export type CanvasAssistantVideo = {
    url: string;
    storageKey: string;
    prompt: string;
    nodeId?: string;
    durationMs?: number;
    composeSpec?: CanvasComposeSpec;
    agentRunId: string;
    agentToolCallId: string;
    sourceNodeIds?: string[];
};

export type CanvasAssistantAudio = {
    url: string;
    storageKey: string;
    prompt: string;
    nodeId?: string;
    durationMs?: number;
    agentRunId: string;
    agentToolCallId: string;
    sourceNodeIds?: string[];
};

export type CanvasAssistantGenerationPlaceholder = {
    runId: string;
    callId: string;
    type: "image" | "video" | "audio";
    count: number;
    prompt: string;
    sourceNodeIds: string[];
    model?: string;
    size?: string;
    resolution?: string;
    generationRecordId?: string;
    composeSpec?: CanvasComposeSpec;
    /** 服务端为本次生成预先分配的节点编号，占位节点按顺序使用。 */
    nodeIds?: string[];
};

export type CanvasAssistantConfirmation = {
    runId: string;
    callId: string;
    name: "canvas.delete" | "canvas.update_text" | "agent.remember" | "agent.forget";
    arguments: { nodeIds: string[] } | { nodeId: string; text: string } | { kind: string; key: string; content: string; scope: "project" | "user"; confidence: number; expiresInDays: number } | { key: string; scope: "project" | "user" };
    status: "pending" | "approving" | "rejected" | "approved" | "failed";
    agentRunId?: string;
};

export type CanvasAssistantAskUser = {
    runId: string;
    callId: string;
    header?: string;
    question: string;
    options: { label: string; description?: string }[];
    answer?: string;
    status: "pending" | "answering" | "answered" | "skipped" | "failed" | "cancelled";
};

export type CanvasAssistantPlan = {
    explanation?: string;
    steps: { step: string; status: "pending" | "in_progress" | "completed" }[];
};

export type AgentCanvasPlacement = "center" | "right_of_selection" | "below_selection" | "viewport";

export type CanvasAssistantStageKind =
    | "note"
    | "reasoning"
    | "skill"
    | "plan"
    | "ask"
    | "observe"
    | "inspect"
    | "image"
    | "image_edit"
    | "split_grid"
    | "video"
    | "extract_frame"
    | "audio"
    | "compose"
    | "arrange"
    | "text"
    | "config"
    | "connect"
    | "delete"
    | "update_text"
    | "remember"
    | "forget";

export type CanvasAgentOverlayPrompt =
    | {
          kind: "confirm";
          title: string;
          detail: string;
          danger?: boolean;
          status: "pending" | "approving" | "failed";
          nodeIds: string[];
      }
    | {
          kind: "ask";
          question: string;
          options: string[];
          status: "pending" | "answering" | "failed";
          nodeIds?: string[];
      };

export type CanvasAgentOverlayState = {
    prompt: CanvasAgentOverlayPrompt;
    onApprove: (answer?: string) => void;
    onReject: () => void;
} | null;

export type CanvasAssistantStage = {
    callId?: string;
    kind: CanvasAssistantStageKind;
    label: string;
    status: "pending" | "done" | "failed";
    // note / reasoning 阶段承载模型的中间说明与推理摘要。
    text?: string;
    ask?: CanvasAssistantAskUser;
    inspection?: { status: "passed" | "needs_revision" | "unavailable"; verdict?: "keep" | "trim" | "fix_reference" | "regenerate"; summary: string; issues: string[]; trimStartSec?: number; trimEndSec?: number };
    inspectionMedia?: "image" | "video";
    imageCount?: number;
    videoNodeIds?: string[];
    nodeIds?: string[];
    nodeId?: string;
    memoryKey?: string;
};

export type CanvasAssistantMessage = {
    id: string;
    role: "user" | "assistant";
    mode: "ask" | "image";
    text: string;
    isLoading?: boolean;
    references?: CanvasAssistantReference[];
    authorizedNodeIds?: string[];
    images?: CanvasAssistantImage[];
    videos?: (CanvasAssistantVideo & { nodeId?: string })[];
    audios?: CanvasAssistantAudio[];
    runId?: string;
    lastEventSequence?: number;
    confirmation?: CanvasAssistantConfirmation;
    stages?: CanvasAssistantStage[];
    plan?: CanvasAssistantPlan;
    // 模型正在输出的推理摘要，落库后转为 reasoning 阶段。
    reasoning?: string;
    // 本轮运行的结局，决定工作轨迹的标题。
    outcome?: "completed" | "failed" | "cancelled";
    startedAt?: number;
    finishedAt?: number;
    feedback?: "accepted" | "unhelpful";
};

export type CanvasAssistantSession = {
    id: string;
    agentSessionId?: string;
    title: string;
    messages: CanvasAssistantMessage[];
    // 服务端会话尚未拉取时间线时为 false。
    loaded?: boolean;
    createdAt: string;
    updatedAt: string;
};

export type ConnectionHandle = {
    nodeId: string;
    handleType: "source" | "target";
};

export type SelectionBox = {
    startWorldX: number;
    startWorldY: number;
    currentWorldX: number;
    currentWorldY: number;
    additive: boolean;
    initialSelectedNodeIds: string[];
};

export type ContextMenuState =
    | {
          type: "node";
          x: number;
          y: number;
          nodeId: string;
      }
    | {
          type: "connection";
          x: number;
          y: number;
          connectionId: string;
      };
