"use client";

import { Button, Input, InputNumber, Modal, Select, Slider, Switch } from "antd";
import { ArrowDown, ArrowUp, Clapperboard, Plus, Trash2 } from "lucide-react";
import { useEffect, useState } from "react";

import type { CanvasComposeClip, CanvasComposeSpec } from "@/services/api/agent";
import { fetchUserMCPServers, type UserMCPServer } from "@/services/api/user-mcp-servers";
import { CanvasNodeType, type CanvasNodeData } from "../types";

const MOTION_OPTIONS = [
    { label: "无运镜", value: "none" },
    { label: "缓推放大", value: "zoom_in" },
    { label: "缓拉缩小", value: "zoom_out" },
    { label: "向左横移", value: "pan_left" },
    { label: "向右横移", value: "pan_right" },
];

export function supportsCloudComposeServer(server: UserMCPServer) {
    if (!server.enabled) return false;
    try {
        const host = new URL(server.endpoint).hostname.toLowerCase();
        const isJSON2Video = host === "mcp.json2video.com" || host.endsWith(".json2video.com");
        const isShotstack = host === "mcp.shotstack.io" || host.endsWith(".shotstack.io");
        if (!isJSON2Video && !isShotstack) return false;
        const statusTool = isJSON2Video ? "check_status" : "get_render_status";
        const available = (name: string) => server.tools.some((tool) => tool.name === name && tool.enabled && !tool.blocked);
        return available("render_video") && available(statusTool);
    } catch {
        return false;
    }
}

const emptyComposeDraft = (): CanvasComposeSpec => ({ clips: [], aspectRatio: "9:16", resolution: "720p", transition: "cut", bgmVolume: 0.18 });

export function CanvasComposeModal({ open, targetNode, nodes, onClose, onConfirm }: { open: boolean; targetNode: CanvasNodeData | null; nodes: CanvasNodeData[]; onClose: () => void; onConfirm: (spec: CanvasComposeSpec) => void }) {
    const [draft, setDraft] = useState<CanvasComposeSpec>(emptyComposeDraft);
    const [addNodeId, setAddNodeId] = useState<string | undefined>();
    const [cloudServers, setCloudServers] = useState<UserMCPServer[]>([]);
    const [cloudServersLoaded, setCloudServersLoaded] = useState(false);

    useEffect(() => {
        if (!open) return;
        let cancelled = false;
        setCloudServersLoaded(false);
        fetchUserMCPServers()
            .then((items) => {
                if (cancelled) return;
                setCloudServers(items.filter(supportsCloudComposeServer));
                setCloudServersLoaded(true);
            })
            .catch(() => {
                if (cancelled) return;
                setCloudServers([]);
                setCloudServersLoaded(true);
            });
        return () => {
            cancelled = true;
        };
    }, [open]);

    useEffect(() => {
        if (!open) return;
        setAddNodeId(undefined);
        const spec = targetNode?.metadata?.composeSpec;
        if (!spec) {
            setDraft(emptyComposeDraft());
            return;
        }
        setDraft({
            ...spec,
            aspectRatio: spec.aspectRatio || "9:16",
            resolution: spec.resolution || "720p",
            transition: spec.transition || "cut",
            bgmVolume: spec.bgmVolume ?? 0.18,
            clips: spec.clips.map((clip) => ({ ...clip })),
        });
    }, [open, targetNode]);

    const mediaNodes = nodes.filter((node) => node.id !== targetNode?.id && (node.type === CanvasNodeType.Video || node.type === CanvasNodeType.Image) && node.metadata?.storageKey);
    const audioNodes = nodes.filter((node) => node.type === CanvasNodeType.Audio && node.metadata?.storageKey);
    const byId = new Map(nodes.map((node) => [node.id, node]));
    const cloudServerAvailable = !draft.cloudServerId || cloudServers.some((server) => server.id === draft.cloudServerId);
    const footerHint = draft.cloudServerId
        ? cloudServersLoaded && !cloudServerAvailable
            ? "已保存的云端服务当前不可用，请到扩展中心启用服务、render_video 与状态查询工具，或改回平台内置渲染"
            : "使用已启用的远程 MCP 服务云端合成 · 费用由对应服务商结算"
        : `共 ${draft.clips.length} 段 · 零额外上游费用，仅重新渲染合成 MP4`;

    const updateClip = (index: number, patch: Partial<CanvasComposeClip>) => {
        setDraft((prev) => ({
            ...prev,
            clips: prev.clips.map((clip, i) => (i === index ? { ...clip, ...patch } : clip)),
        }));
    };

    const moveClip = (index: number, delta: number) => {
        setDraft((prev) => {
            const next = [...prev.clips];
            const target = index + delta;
            if (target < 0 || target >= next.length) return prev;
            [next[index], next[target]] = [next[target], next[index]];
            return { ...prev, clips: next };
        });
    };

    const addClip = () => {
        if (!addNodeId) return;
        const node = byId.get(addNodeId);
        if (!node?.metadata?.storageKey) return;
        const kind: "video" | "image" = node.type === CanvasNodeType.Image ? "image" : "video";
        setDraft((prev) => ({
            ...prev,
            clips: [...prev.clips, { nodeId: node.id, storageKey: node.metadata?.storageKey, kind, ...(kind === "image" ? { durationSec: 3, motion: "zoom_in" } : {}) }],
        }));
        setAddNodeId(undefined);
    };

    return (
        <Modal
            title={
                <span className="inline-flex items-center gap-2 text-base font-bold">
                    <Clapperboard className="size-4" />
                    编辑成片合片
                </span>
            }
            open={open && Boolean(targetNode)}
            onCancel={onClose}
            width={780}
            centered
            destroyOnHidden
            footer={
                <div className="flex items-center justify-between gap-2">
                    <span className="text-xs opacity-60">{footerHint}</span>
                    <div className="flex items-center gap-2">
                        <Button onClick={onClose}>取消</Button>
                        <Button type="primary" disabled={!draft.clips.length || (Boolean(draft.cloudServerId) && (!cloudServersLoaded || !cloudServerAvailable))} onClick={() => onConfirm(draft)}>
                            重新合成成片
                        </Button>
                    </div>
                </div>
            }
        >
            <div data-canvas-no-zoom className="flex flex-col gap-4 pt-2">
                <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
                    <label className="flex flex-col gap-1 text-xs">
                        <span className="opacity-65">成片标题</span>
                        <Input value={draft.title || ""} placeholder="合成成片" onChange={(e) => setDraft((p) => ({ ...p, title: e.target.value }))} />
                    </label>
                    <label className="flex flex-col gap-1 text-xs">
                        <span className="opacity-65">画幅比例</span>
                        <Select value={draft.aspectRatio} onChange={(v) => setDraft((p) => ({ ...p, aspectRatio: v }))} options={["9:16", "16:9", "1:1", "3:4", "4:3"].map((v) => ({ label: v, value: v }))} />
                    </label>
                    <label className="flex flex-col gap-1 text-xs">
                        <span className="opacity-65">分辨率</span>
                        <Select
                            value={draft.resolution}
                            onChange={(v) => setDraft((p) => ({ ...p, resolution: v }))}
                            options={[
                                { label: "720p", value: "720p" },
                                { label: "1080p", value: "1080p" },
                            ]}
                        />
                    </label>
                    <label className="flex flex-col gap-1 text-xs">
                        <span className="opacity-65">转场</span>
                        <Select
                            value={draft.transition}
                            onChange={(v) => setDraft((p) => ({ ...p, transition: v }))}
                            options={[
                                { label: "硬切 (cut)", value: "cut" },
                                { label: "淡入淡出 (fade)", value: "fade" },
                            ]}
                        />
                    </label>
                </div>

                <div className="grid items-end gap-3 sm:grid-cols-[minmax(0,1fr)_220px]">
                    <label className="flex flex-col gap-1 text-xs">
                        <span className="opacity-65">合片引擎</span>
                        <Select
                            value={draft.cloudServerId || ""}
                            onChange={(value) => setDraft((p) => ({ ...p, cloudServerId: value || undefined }))}
                            options={[
                                { label: "平台内置渲染（服务器 FFmpeg，不额外收费）", value: "" },
                                ...cloudServers.map((server) => {
                                    const host = new URL(server.endpoint).hostname.toLowerCase();
                                    const provider = host.endsWith("json2video.com") ? "JSON2Video" : "Shotstack";
                                    return { label: `${provider} 云端 · ${server.name}`, value: server.id };
                                }),
                                ...(cloudServersLoaded && draft.cloudServerId && !cloudServers.some((server) => server.id === draft.cloudServerId)
                                    ? [{ label: "已保存的云端服务当前不可用（请到扩展中心启用服务、render_video 与状态查询工具）", value: draft.cloudServerId }]
                                    : []),
                            ]}
                        />
                    </label>
                    <div className="text-[11px] leading-5 opacity-60">
                        {!cloudServersLoaded
                            ? "正在读取扩展中心已启用的云端合片服务…"
                            : cloudServers.length
                              ? "云端合片通过「扩展中心」已启用且已授权工具的 JSON2Video / Shotstack 远程 MCP 服务出片，成片会自动下载并归档回当前画布节点；渲染费用由对应服务商结算。"
                              : "尚未启用可用的云端合片服务。可在 个人中心 → 扩展中心 接入 JSON2Video / Shotstack，并在服务工具中开启 render_video 与状态查询工具。"}
                    </div>
                </div>

                <div className="grid items-end gap-3 sm:grid-cols-[minmax(0,1fr)_220px]">
                    <label className="flex flex-col gap-1 text-xs">
                        <span className="opacity-65">背景音乐 (BGM)</span>
                        <Select
                            allowClear
                            placeholder="不使用 BGM"
                            value={draft.bgmNodeId || undefined}
                            onChange={(value) => {
                                const audio = value ? byId.get(value) : undefined;
                                setDraft((p) => ({ ...p, bgmNodeId: value || undefined, bgmStorageKey: audio?.metadata?.storageKey || undefined }));
                            }}
                            options={audioNodes.map((node) => ({ label: node.title || node.id, value: node.id }))}
                        />
                    </label>
                    <div className="flex flex-col gap-1 text-xs">
                        <span className="flex justify-between opacity-65">
                            <span>BGM 音量</span>
                            <span className="font-mono">{Math.round((draft.bgmVolume ?? 0.18) * 100)}%</span>
                        </span>
                        <Slider min={0.01} max={1} step={0.01} value={draft.bgmVolume ?? 0.18} onChange={(v) => setDraft((p) => ({ ...p, bgmVolume: v }))} />
                    </div>
                </div>

                <div className="thin-scrollbar flex max-h-[340px] flex-col gap-2 overflow-y-auto pr-1">
                    {draft.clips.map((clip, index) => {
                        const node = byId.get(clip.nodeId);
                        const isImage = node?.type === CanvasNodeType.Image || clip.kind === "image";
                        return (
                            <div key={`${clip.nodeId}-${index}`} className="flex flex-col gap-2 rounded-xl border p-3" style={{ borderColor: "var(--border)" }}>
                                <div className="flex items-center justify-between gap-2">
                                    <div className="flex min-w-0 items-center gap-2 text-xs font-semibold">
                                        <span className="rounded px-1.5 py-0.5 font-mono text-[11px] opacity-70" style={{ background: "var(--surface-2)" }}>
                                            #{index + 1}
                                        </span>
                                        <span className="truncate">{node?.title || clip.nodeId}</span>
                                        <span className="shrink-0 opacity-50">{isImage ? "图片" : "视频"}</span>
                                    </div>
                                    <div className="flex items-center gap-1">
                                        <Button size="small" type="text" aria-label="上移片段" title="上移片段" disabled={index === 0} icon={<ArrowUp className="size-3.5" />} onClick={() => moveClip(index, -1)} />
                                        <Button size="small" type="text" aria-label="下移片段" title="下移片段" disabled={index === draft.clips.length - 1} icon={<ArrowDown className="size-3.5" />} onClick={() => moveClip(index, 1)} />
                                        <Button size="small" type="text" danger aria-label="移除片段" title="移除片段" icon={<Trash2 className="size-3.5" />} onClick={() => setDraft((p) => ({ ...p, clips: p.clips.filter((_, i) => i !== index) }))} />
                                    </div>
                                </div>
                                <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-4">
                                    {isImage ? (
                                        <>
                                            <label className="flex flex-col gap-1 text-[11px]">
                                                <span className="opacity-65">停留秒数</span>
                                                <InputNumber size="small" min={0.3} max={30} step={0.5} className="!w-full" value={clip.durationSec ?? 3} onChange={(v) => updateClip(index, { durationSec: v ?? 3 })} />
                                            </label>
                                            <label className="flex flex-col gap-1 text-[11px]">
                                                <span className="opacity-65">运镜</span>
                                                <Select size="small" value={clip.motion || "zoom_in"} options={MOTION_OPTIONS} onChange={(v) => updateClip(index, { motion: v })} />
                                            </label>
                                        </>
                                    ) : (
                                        <>
                                            <label className="flex flex-col gap-1 text-[11px]">
                                                <span className="opacity-65">入点秒数</span>
                                                <InputNumber size="small" min={0} step={0.1} className="!w-full" placeholder="0" value={clip.trimStartSec ?? undefined} onChange={(v) => updateClip(index, { trimStartSec: v ?? undefined })} />
                                            </label>
                                            <label className="flex flex-col gap-1 text-[11px]">
                                                <span className="opacity-65">出点秒数</span>
                                                <InputNumber size="small" min={0.3} step={0.1} className="!w-full" placeholder="默认结尾" value={clip.trimEndSec ?? undefined} onChange={(v) => updateClip(index, { trimEndSec: v ?? undefined })} />
                                            </label>
                                        </>
                                    )}
                                    <label className="flex flex-col gap-1 text-[11px]">
                                        <span className="opacity-65">口播音轨</span>
                                        <Select
                                            size="small"
                                            allowClear
                                            placeholder="无口播"
                                            value={clip.voiceNodeId || undefined}
                                            onChange={(value) => {
                                                const audio = value ? byId.get(value) : undefined;
                                                updateClip(index, { voiceNodeId: value || undefined, voiceStorageKey: audio?.metadata?.storageKey || undefined });
                                            }}
                                            options={audioNodes.map((audio) => ({ label: audio.title || audio.id, value: audio.id }))}
                                        />
                                    </label>
                                    {!isImage ? (
                                        <label className="flex items-center justify-between gap-2 pt-4 text-[11px]">
                                            <span className="opacity-65">静音原声</span>
                                            <Switch size="small" checked={Boolean(clip.muteOriginal)} onChange={(checked) => updateClip(index, { muteOriginal: checked })} />
                                        </label>
                                    ) : null}
                                </div>
                                {clip.subtitles?.length ? <div className="text-[11px] leading-4 opacity-60">该片段含 {clip.subtitles.length} 条分时字幕；在下方修改文案会替换为单条字幕。</div> : null}
                                <Input
                                    size="small"
                                    placeholder={clip.subtitles?.length ? `原分时字幕：${clip.subtitles.map((cue) => cue.text).join(" / ")}` : "字幕文案（留空不烧录字幕）"}
                                    value={clip.subtitle || ""}
                                    maxLength={200}
                                    onChange={(e) => updateClip(index, { subtitle: e.target.value, subtitles: undefined })}
                                />
                            </div>
                        );
                    })}
                </div>

                <div className="flex items-center gap-2">
                    <Select
                        className="min-w-0 flex-1"
                        placeholder="添加画布上的视频或图片片段…"
                        value={addNodeId}
                        onChange={setAddNodeId}
                        options={mediaNodes.map((node) => ({ label: `[${node.type === CanvasNodeType.Image ? "图" : "视"}] ${node.title || node.id}`, value: node.id }))}
                    />
                    <Button icon={<Plus className="size-4" />} disabled={!addNodeId} onClick={addClip}>
                        添加片段
                    </Button>
                </div>
            </div>
        </Modal>
    );
}
