"use client";

import { Copy, Play } from "lucide-react";
import type { ReactNode } from "react";
import { Tooltip } from "antd";

import { isVideoPrompt, type Prompt } from "@/services/api/prompts";

export function PromptCard({
    item,
    onOpen,
    onCopy,
    actionLabel = "复制提示词",
    actionIcon = <Copy className="size-3.5" />,
    actionType = "text",
    extraAction,
}: {
    item: Prompt;
    onOpen: () => void;
    onCopy: () => void;
    actionLabel?: string;
    actionIcon?: ReactNode;
    actionType?: "text" | "primary";
    extraAction?: ReactNode;
}) {
    const primaryTag = item.tags[0] || item.category;
    const videoPrompt = isVideoPrompt(item);

    return (
        <article
            onClick={onOpen}
            className="group relative aspect-[4/5] cursor-pointer overflow-hidden rounded-[20px] border border-border/60 bg-surface-2 transition duration-300 hover:-translate-y-0.5 hover:border-primary/50 hover:shadow-[var(--shadow-gallery)]"
        >
            <img src={item.coverUrl} alt={item.title} loading="lazy" decoding="async" className="size-full object-cover transition duration-700 group-hover:scale-[1.06]" />

            {/* 顶部微标签与悬停快捷操作 */}
            <div className="pointer-events-none absolute inset-x-0 top-0 flex items-start justify-between gap-2 bg-gradient-to-b from-black/45 via-black/10 to-transparent p-3">
                {primaryTag ? (
                    <span className="inline-flex max-w-[65%] items-center gap-1 truncate rounded-full border border-white/15 bg-black/45 px-2.5 py-1 text-[10.5px] font-medium text-white/90 backdrop-blur-md">
                        {videoPrompt ? <Play className="size-2.5 shrink-0 fill-current" /> : null}
                        <span className="truncate">{primaryTag}</span>
                    </span>
                ) : (
                    <span />
                )}

                <div className="pointer-events-auto flex items-center gap-1.5 opacity-0 transition duration-200 group-hover:opacity-100" onClick={(event) => event.stopPropagation()}>
                    {actionType !== "primary" ? (
                        <Tooltip title={actionLabel}>
                            <button
                                type="button"
                                onClick={onCopy}
                                className="flex size-8 cursor-pointer items-center justify-center rounded-full border border-white/15 bg-black/55 text-white backdrop-blur-md transition hover:border-primary hover:bg-primary"
                                aria-label={actionLabel}
                            >
                                {actionIcon}
                            </button>
                        </Tooltip>
                    ) : null}
                    {extraAction}
                </div>
            </div>

            {/* 底部静默画廊标题 + 悬停柔和展开提示词预览 */}
            <div className="pointer-events-none absolute inset-x-0 bottom-0 bg-gradient-to-t from-black/90 via-black/55 to-transparent px-3.5 pb-3.5 pt-16 text-white transition duration-300">
                <h2 className="line-clamp-1 text-[13.5px] font-semibold tracking-[-0.01em] text-white">{item.title}</h2>
                <p className="mt-1 line-clamp-2 max-h-0 overflow-hidden text-[11.5px] leading-4.5 text-white/75 opacity-0 transition-all duration-300 group-hover:max-h-10 group-hover:opacity-100">{item.prompt}</p>

                {actionType === "primary" ? (
                    <div className="pointer-events-auto mt-2.5 opacity-0 transition duration-200 group-hover:opacity-100" onClick={(event) => event.stopPropagation()}>
                        <button type="button" onClick={onCopy} className="studio-gradient-btn inline-flex h-8 w-full cursor-pointer items-center justify-center gap-1.5 rounded-full px-3">
                            {actionIcon}
                            <span className="text-xs font-semibold leading-none text-white">{actionLabel}</span>
                        </button>
                    </div>
                ) : null}
            </div>
        </article>
    );
}
