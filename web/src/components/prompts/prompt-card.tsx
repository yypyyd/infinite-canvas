"use client";

import { Copy } from "lucide-react";
import type { ReactNode } from "react";

import { formatPromptDate, type Prompt } from "@/services/api/prompts";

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
    return (
        <article
            onClick={onOpen}
            className="group relative aspect-[4/4.6] cursor-pointer overflow-hidden rounded-2xl border border-border/75 bg-surface-2 transition duration-300 hover:-translate-y-0.5 hover:border-primary/45 hover:shadow-[var(--shadow-gallery)]"
        >
            <img src={item.coverUrl} alt={item.title} loading="lazy" decoding="async" className="size-full object-cover transition duration-500 group-hover:scale-[1.04]" />

            <div className="pointer-events-none absolute inset-x-0 top-0 flex items-center justify-between gap-2 bg-gradient-to-b from-black/55 to-transparent px-3 pt-3 pb-6">
                <span className="truncate rounded-full bg-black/45 px-2.5 py-1 font-mono text-[10px] font-medium text-white/90 backdrop-blur-md">{formatPromptDate(item.updatedAt)}</span>
                {item.tags[0] ? <span className="max-w-[110px] truncate rounded-full bg-white/15 px-2.5 py-1 text-[10px] font-medium text-white backdrop-blur-md">{item.tags[0]}</span> : null}
            </div>

            <div className="absolute inset-x-0 bottom-0 bg-gradient-to-t from-black/92 via-black/68 to-transparent px-3.5 pb-3.5 pt-14 text-white">
                <h2 className="line-clamp-1 text-sm font-semibold tracking-[-0.01em] text-white">{item.title}</h2>
                <p className="mt-1 line-clamp-2 text-xs leading-5 text-white/75">{item.prompt}</p>

                <div className="mt-3 flex items-center gap-2" onClick={(event) => event.stopPropagation()}>
                    <button
                        type="button"
                        onClick={onCopy}
                        className={`inline-flex h-8 flex-1 cursor-pointer items-center justify-center gap-1.5 rounded-full px-3 transition ${actionType === "primary" ? "studio-gradient-btn" : "bg-white/15 text-white backdrop-blur-md hover:bg-primary"}`}
                    >
                        {actionIcon}
                        <span className="text-xs font-medium leading-none">{actionLabel}</span>
                    </button>
                    {extraAction}
                </div>
            </div>
        </article>
    );
}
