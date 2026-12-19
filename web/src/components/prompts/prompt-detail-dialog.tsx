"use client";

import { Copy, ExternalLink, Film, FolderPlus, Wand2 } from "lucide-react";
import Link from "next/link";
import { type ReactNode, useState } from "react";
import { Modal } from "antd";

import { formatPromptDate, isVideoPrompt, type Prompt } from "@/services/api/prompts";

function PromptMediaPreview({ prompt }: { prompt: Prompt }) {
    const [videoFailed, setVideoFailed] = useState(false);

    if (prompt.videoUrl && !videoFailed) {
        return <video src={prompt.videoUrl} poster={prompt.coverUrl} controls playsInline preload="metadata" onError={() => setVideoFailed(true)} className="aspect-[4/5] w-full bg-black object-contain" />;
    }
    return <img src={prompt.coverUrl} alt={prompt.title} className="aspect-[4/5] w-full object-cover" />;
}

type PromptDetailAction = {
    label: string;
    icon: ReactNode;
    onClick: (prompt: Prompt) => void;
};

export function PromptDetailDialog({
    prompt,
    onClose,
    onCopy,
    onSaveAsset,
    primaryAction,
    secondaryAction,
}: {
    prompt: Prompt | null;
    onClose: () => void;
    onCopy: (prompt: string) => void;
    onSaveAsset?: (prompt: Prompt) => void;
    primaryAction?: PromptDetailAction;
    secondaryAction?: PromptDetailAction;
}) {
    const videoPrompt = prompt ? isVideoPrompt(prompt) : false;

    return (
        <Modal title={null} open={Boolean(prompt)} onCancel={onClose} footer={null} width={900} centered>
            {prompt ? (
                <div data-canvas-no-zoom onWheelCapture={(event) => event.stopPropagation()} className="grid gap-6 pt-1 md:grid-cols-[340px_minmax(0,1fr)]">
                    <div className="flex flex-col gap-3">
                        <div className="overflow-hidden rounded-2xl border border-border/80 bg-surface-2">
                            <PromptMediaPreview key={prompt.id} prompt={prompt} />
                        </div>
                        {prompt.preview ? <pre className="thin-scrollbar max-h-48 overflow-auto whitespace-pre-wrap rounded-xl border border-border/75 bg-surface-2/60 p-3 text-xs leading-5 text-muted-foreground">{prompt.preview}</pre> : null}
                    </div>

                    <div className="flex min-w-0 flex-col justify-between gap-5 pr-2">
                        <div className="min-w-0">
                            <div className="flex flex-wrap items-center gap-1.5">
                                {prompt.category ? <span className="rounded-full border border-primary/30 bg-accent-soft px-2.5 py-0.5 text-[11px] font-medium text-primary">{prompt.category}</span> : null}
                                {prompt.tags.map((tag) => (
                                    <span key={tag} className="rounded-full border border-border bg-surface-2/80 px-2.5 py-0.5 text-[11px] text-muted-foreground">
                                        {tag}
                                    </span>
                                ))}
                            </div>

                            <h2 className="mt-3 text-xl font-bold tracking-[-0.025em] text-foreground">{prompt.title}</h2>

                            <div className="mt-4 overflow-hidden rounded-2xl border border-border/80 bg-surface-2/55">
                                <div className="flex items-center justify-between border-b border-border/60 px-4 py-2.5">
                                    <span className="font-mono text-[11px] font-medium uppercase tracking-[0.12em] text-muted-foreground">PROMPT</span>
                                    <button type="button" onClick={() => onCopy(prompt.prompt)} className="inline-flex cursor-pointer items-center gap-1 rounded-full px-2.5 py-1 text-muted-foreground transition hover:bg-card hover:text-foreground">
                                        <Copy className="size-3" />
                                        <span className="text-[11px] font-medium leading-none">复制</span>
                                    </button>
                                </div>
                                <p className="thin-scrollbar max-h-72 overflow-y-auto whitespace-pre-wrap px-4 py-3.5 text-[13.5px] leading-6 text-foreground/90">{prompt.prompt}</p>
                            </div>

                            <div className="mt-3.5 flex flex-wrap items-center gap-x-3 gap-y-1 font-mono text-[11px] text-muted-foreground">
                                <span>
                                    创建 {formatPromptDate(prompt.createdAt)} · 更新 {formatPromptDate(prompt.updatedAt)}
                                </span>
                                {prompt.githubUrl ? (
                                    <a href={prompt.githubUrl} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1 !text-primary transition hover:underline">
                                        <span>GitHub 来源</span>
                                        <ExternalLink className="size-3" />
                                    </a>
                                ) : null}
                            </div>
                        </div>

                        <div className="flex flex-wrap items-center gap-2.5 border-t border-border/60 pt-4">
                            {primaryAction ? (
                                <button type="button" onClick={() => primaryAction.onClick(prompt)} className="studio-gradient-btn inline-flex h-9 cursor-pointer items-center gap-1.5 rounded-full px-5 !text-white transition">
                                    {primaryAction.icon}
                                    <span className="text-xs font-semibold leading-none text-white">{primaryAction.label}</span>
                                </button>
                            ) : (
                                <Link
                                    href={`${videoPrompt ? "/video" : "/image"}?prompt=${encodeURIComponent(prompt.prompt)}`}
                                    prefetch={false}
                                    onClick={onClose}
                                    className="studio-gradient-btn inline-flex h-9 items-center gap-1.5 rounded-full px-5 !text-white transition"
                                >
                                    {videoPrompt ? <Film className="size-3.5 text-white" /> : <Wand2 className="size-3.5 text-white" />}
                                    <span className="text-xs font-semibold leading-none text-white">{videoPrompt ? "去 AI 视频" : "去 AI 生图"}</span>
                                </Link>
                            )}
                            {secondaryAction ? (
                                <button
                                    type="button"
                                    onClick={() => secondaryAction.onClick(prompt)}
                                    className="inline-flex h-9 cursor-pointer items-center gap-1.5 rounded-full border border-border-strong bg-card px-4 text-foreground transition hover:border-primary/45"
                                >
                                    {secondaryAction.icon}
                                    <span className="text-xs font-medium leading-none">{secondaryAction.label}</span>
                                </button>
                            ) : null}
                            <button
                                type="button"
                                onClick={() => onCopy(prompt.prompt)}
                                className="inline-flex h-9 cursor-pointer items-center gap-1.5 rounded-full border border-border-strong bg-card px-4 text-foreground transition hover:border-primary/45"
                            >
                                <Copy className="size-3.5 text-muted-foreground" />
                                <span className="text-xs font-medium leading-none">复制提示词</span>
                            </button>
                            {onSaveAsset ? (
                                <button
                                    type="button"
                                    onClick={() => onSaveAsset(prompt)}
                                    className="inline-flex h-9 cursor-pointer items-center gap-1.5 rounded-full border border-border-strong bg-card px-4 text-foreground transition hover:border-primary/45"
                                >
                                    <FolderPlus className="size-3.5 text-muted-foreground" />
                                    <span className="text-xs font-medium leading-none">加入我的素材</span>
                                </button>
                            ) : null}
                        </div>
                    </div>
                </div>
            ) : null}
        </Modal>
    );
}
