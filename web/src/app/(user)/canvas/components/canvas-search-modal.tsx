"use client";

import { Input, Modal } from "antd";
import { Box, FileText, Image as ImageIcon, Music2, Search, Settings2, Video } from "lucide-react";
import { useEffect, useMemo, useState } from "react";

import { canvasThemes } from "@/lib/canvas-theme";
import { useThemeStore } from "@/stores/use-theme-store";
import { CanvasNodeType, type CanvasNodeData } from "../types";

const TYPE_LABELS: Record<CanvasNodeType, string> = {
    [CanvasNodeType.Image]: "图片",
    [CanvasNodeType.Video]: "视频",
    [CanvasNodeType.Audio]: "音频",
    [CanvasNodeType.Text]: "文本",
    [CanvasNodeType.Config]: "配置",
    [CanvasNodeType.Group]: "分组",
};

function NodeTypeIcon({ type }: { type: CanvasNodeType }) {
    if (type === CanvasNodeType.Image) return <ImageIcon className="size-4 shrink-0" />;
    if (type === CanvasNodeType.Video) return <Video className="size-4 shrink-0" />;
    if (type === CanvasNodeType.Audio) return <Music2 className="size-4 shrink-0" />;
    if (type === CanvasNodeType.Text) return <FileText className="size-4 shrink-0" />;
    if (type === CanvasNodeType.Config) return <Settings2 className="size-4 shrink-0" />;
    return <Box className="size-4 shrink-0" />;
}

export function CanvasSearchModal({ open, nodes, onClose, onSelect }: { open: boolean; nodes: CanvasNodeData[]; onClose: () => void; onSelect: (nodeId: string) => void }) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const [keyword, setKeyword] = useState("");
    const [activeIndex, setActiveIndex] = useState(0);

    useEffect(() => {
        if (open) {
            setKeyword("");
            setActiveIndex(0);
        }
    }, [open]);

    const matches = useMemo(() => {
        const q = keyword.trim().toLowerCase();
        const filtered = q
            ? nodes.filter((node) => `${node.title} ${TYPE_LABELS[node.type]} ${node.metadata?.prompt || ""} ${node.type === CanvasNodeType.Text ? node.metadata?.content || "" : ""} ${node.metadata?.model || ""}`.toLowerCase().includes(q))
            : nodes;
        return filtered.slice(0, 60);
    }, [keyword, nodes]);

    useEffect(() => {
        setActiveIndex(0);
    }, [keyword]);

    const pick = (nodeId: string) => {
        onSelect(nodeId);
        onClose();
    };

    return (
        <Modal title={null} open={open} onCancel={onClose} footer={null} width={520} centered destroyOnHidden>
            <div data-canvas-no-zoom className="flex flex-col gap-3 pt-1">
                <Input
                    autoFocus
                    size="large"
                    prefix={<Search className="size-4 opacity-50" />}
                    placeholder="搜索节点标题、类型、文本或提示词…"
                    value={keyword}
                    onChange={(event) => setKeyword(event.target.value)}
                    onKeyDown={(event) => {
                        if (event.key === "ArrowDown") {
                            event.preventDefault();
                            setActiveIndex((i) => Math.min(Math.max(0, matches.length - 1), i + 1));
                        } else if (event.key === "ArrowUp") {
                            event.preventDefault();
                            setActiveIndex((i) => Math.max(0, i - 1));
                        } else if (event.key === "Enter" && matches[activeIndex]) {
                            event.preventDefault();
                            pick(matches[activeIndex].id);
                        }
                    }}
                />
                <div className="thin-scrollbar flex max-h-[360px] flex-col gap-1 overflow-y-auto pr-1">
                    {matches.length ? (
                        matches.map((node, index) => {
                            const active = index === activeIndex;
                            const preview = node.metadata?.prompt || (node.type === CanvasNodeType.Text ? node.metadata?.content : "") || "";
                            return (
                                <button
                                    key={node.id}
                                    type="button"
                                    onMouseEnter={() => setActiveIndex(index)}
                                    onClick={() => pick(node.id)}
                                    className="flex w-full cursor-pointer items-center gap-3 rounded-xl border px-3 py-2 text-left transition"
                                    style={{
                                        borderColor: active ? theme.node.activeStroke : "transparent",
                                        background: active ? theme.toolbar.activeBg : "transparent",
                                        color: theme.node.text,
                                    }}
                                >
                                    <span style={{ color: active ? theme.node.activeStroke : theme.node.muted }}>
                                        <NodeTypeIcon type={node.type} />
                                    </span>
                                    <div className="min-w-0 flex-1">
                                        <div className="flex items-center gap-2">
                                            <span className="truncate text-xs font-semibold">{node.title || TYPE_LABELS[node.type]}</span>
                                            <span className="shrink-0 rounded px-1.5 py-0.5 text-[10px]" style={{ background: theme.node.fill, color: theme.node.muted }}>
                                                {TYPE_LABELS[node.type]}
                                            </span>
                                        </div>
                                        {preview ? (
                                            <p className="mt-0.5 line-clamp-1 text-[11px]" style={{ color: theme.node.muted }}>
                                                {preview}
                                            </p>
                                        ) : null}
                                    </div>
                                </button>
                            );
                        })
                    ) : (
                        <div className="py-10 text-center text-xs" style={{ color: theme.node.muted }}>
                            没有找到匹配的节点
                        </div>
                    )}
                </div>
            </div>
        </Modal>
    );
}
