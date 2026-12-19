"use client";

import { Check, FolderPlus, Plus, RotateCcw, Search, Sparkles, Type, X } from "lucide-react";
import { type UIEvent, useEffect, useState } from "react";
import { App, Modal, Spin, Tooltip } from "antd";

import { useCopyText } from "@/hooks/use-copy-text";
import { cn } from "@/lib/utils";
import { ALL_PROMPTS_OPTION, isVideoPrompt, type Prompt } from "@/services/api/prompts";
import { useAssetStore } from "@/stores/use-asset-store";
import { PromptCard } from "./prompt-card";
import { PromptDetailDialog } from "./prompt-detail-dialog";
import { usePromptList } from "./use-prompt-list";

export function PromptSelectDialog({
    open,
    onOpenChange,
    onSelect,
    onInsertConfig,
    onInsertText,
    title = "灵感模板",
}: {
    open: boolean;
    onOpenChange: (open: boolean) => void;
    onSelect?: (prompt: string) => void;
    onInsertConfig?: (item: Prompt) => void;
    onInsertText?: (item: Prompt) => void;
    title?: string;
}) {
    const { message } = App.useApp();
    const copyText = useCopyText();
    const addAsset = useAssetStore((state) => state.addAsset);
    const [keyword, setKeyword] = useState("");
    const [selectedTags, setSelectedTags] = useState<string[]>([]);
    const [selectedCategory, setSelectedCategory] = useState(ALL_PROMPTS_OPTION);
    const [detailPrompt, setDetailPrompt] = useState<Prompt | null>(null);
    const { query, items, tags: promptTags, categories: promptCategories, total } = usePromptList({ keyword, tags: selectedTags, category: selectedCategory, enabled: open });
    const hasActiveFilters = Boolean(keyword.trim() || selectedCategory !== ALL_PROMPTS_OPTION || selectedTags.length > 0);
    const isCanvasInsertMode = Boolean(onInsertConfig || onInsertText);

    const toggleTag = (tag: string) => {
        if (tag === ALL_PROMPTS_OPTION) return setSelectedTags([]);
        setSelectedTags((current) => (current.includes(tag) ? current.filter((item) => item !== tag) : [...current, tag]));
    };

    const clearFilters = () => {
        setKeyword("");
        setSelectedCategory(ALL_PROMPTS_OPTION);
        setSelectedTags([]);
    };

    const selectPrompt = (prompt: string) => {
        onSelect?.(prompt);
        setDetailPrompt(null);
        onOpenChange(false);
    };

    const insertConfig = (item: Prompt) => {
        onInsertConfig?.(item);
        setDetailPrompt(null);
        onOpenChange(false);
    };

    const insertText = (item: Prompt) => {
        onInsertText?.(item);
        setDetailPrompt(null);
        onOpenChange(false);
    };

    const savePromptAsset = (item: Prompt) => {
        addAsset({ kind: "text", title: item.title, coverUrl: item.coverUrl, tags: item.tags, source: item.category, data: { content: item.prompt }, metadata: { source: "prompt-library", promptId: item.id, githubUrl: item.githubUrl } });
        message.success("已加入我的素材");
    };

    useEffect(() => {
        if (query.isError) message.error(query.error instanceof Error ? query.error.message : "获取提示词失败");
    }, [message, query.error, query.isError]);

    useEffect(() => {
        if (!open) setDetailPrompt(null);
    }, [open]);

    const handleListScroll = (event: UIEvent<HTMLDivElement>) => {
        const target = event.currentTarget;
        if (query.hasNextPage && !query.isFetchingNextPage && target.scrollTop + target.clientHeight >= target.scrollHeight - 160) void query.fetchNextPage();
    };

    const detailPrimaryAction = onInsertConfig
        ? { label: detailPrompt && isVideoPrompt(detailPrompt) ? "插入视频配置节点" : "插入图片配置节点", icon: <Plus className="size-3.5 text-white" />, onClick: insertConfig }
        : onInsertText
          ? { label: "插入文本节点", icon: <Type className="size-3.5 text-white" />, onClick: insertText }
          : onSelect
            ? { label: "使用此提示词", icon: <Check className="size-3.5 text-white" />, onClick: (item: Prompt) => selectPrompt(item.prompt) }
            : undefined;

    const detailSecondaryAction = onInsertConfig && onInsertText ? { label: "插入文本节点", icon: <Type className="size-3.5 text-muted-foreground" />, onClick: insertText } : undefined;

    return (
        <>
            <Modal
                title={
                    <div className="flex items-center gap-2 pr-6">
                        <Sparkles className="size-4 text-primary" />
                        <span className="text-base font-bold tracking-[-0.02em]">{title}</span>
                        {total > 0 ? <span className="font-mono text-[11px] font-normal text-muted-foreground">{total} 条</span> : null}
                    </div>
                }
                open={open}
                onCancel={() => onOpenChange(false)}
                footer={null}
                width={1120}
                centered
                styles={{ body: { paddingTop: 12 } }}
            >
                <div data-canvas-no-zoom onWheelCapture={(event) => event.stopPropagation()} className="flex flex-col gap-3">
                    <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
                        <div className="relative flex h-9 w-full items-center rounded-full border border-border/85 bg-card/90 px-3.5 transition focus-within:border-primary/55 sm:max-w-sm">
                            <Search className="size-4 shrink-0 text-muted-foreground" />
                            <input
                                type="text"
                                value={keyword}
                                onChange={(event) => setKeyword(event.target.value)}
                                placeholder="搜索标题、镜头风格或主题..."
                                className="min-w-0 flex-1 bg-transparent px-2 text-[13px] text-foreground outline-none placeholder:text-muted-foreground"
                            />
                            {keyword ? (
                                <button type="button" onClick={() => setKeyword("")} className="inline-flex size-5 cursor-pointer items-center justify-center rounded-full text-muted-foreground transition hover:text-foreground" aria-label="清除搜索">
                                    <X className="size-3.5" />
                                </button>
                            ) : null}
                        </div>
                        {hasActiveFilters ? (
                            <button type="button" onClick={clearFilters} className="group inline-flex h-8 shrink-0 cursor-pointer items-center gap-1 self-start rounded-full px-3 transition hover:bg-surface-2 sm:self-auto">
                                <RotateCcw className="size-3 text-muted-foreground transition group-hover:text-foreground" />
                                <span className="text-xs font-medium leading-none text-muted-foreground transition group-hover:text-foreground">重置筛选</span>
                            </button>
                        ) : (
                            <span className="text-xs text-muted-foreground">{isCanvasInsertMode ? "点击卡片查看详情与视频预览，可直接插入画布" : "点击卡片预览视频或详情，悬停一键选用"}</span>
                        )}
                    </div>

                    {promptCategories.length > 1 || promptTags.length > 1 ? (
                        <div className="flex flex-col gap-2 border-b border-border/60 pb-3">
                            {promptCategories.length > 1 ? (
                                <div className="hide-scrollbar flex items-center gap-1.5 overflow-x-auto">
                                    {promptCategories.map((category) => {
                                        const active = selectedCategory === category;
                                        return (
                                            <button
                                                key={category}
                                                type="button"
                                                onClick={() => setSelectedCategory(category)}
                                                className={cn("group inline-flex h-7.5 shrink-0 cursor-pointer items-center rounded-full px-3 transition", active ? "bg-foreground" : "hover:bg-surface-2")}
                                            >
                                                <span className={cn("text-xs font-semibold leading-none transition", active ? "text-background" : "text-muted-foreground group-hover:text-foreground")}>{category}</span>
                                            </button>
                                        );
                                    })}
                                </div>
                            ) : null}
                            {promptTags.length > 1 ? (
                                <div className="hide-scrollbar flex items-center gap-1.5 overflow-x-auto">
                                    {promptTags.map((tag) => {
                                        const active = tag === ALL_PROMPTS_OPTION ? selectedTags.length === 0 : selectedTags.includes(tag);
                                        return (
                                            <button
                                                key={tag}
                                                type="button"
                                                onClick={() => toggleTag(tag)}
                                                className={cn(
                                                    "group inline-flex h-6 shrink-0 cursor-pointer items-center rounded-full border px-2.5 transition",
                                                    active ? "border-primary/50 bg-accent-soft" : "border-border/70 bg-transparent hover:border-border-strong",
                                                )}
                                            >
                                                <span className={cn("text-[11px] font-medium leading-none transition", active ? "text-primary" : "text-muted-foreground group-hover:text-foreground")}>
                                                    {tag === ALL_PROMPTS_OPTION ? "全部标签" : `# ${tag}`}
                                                </span>
                                            </button>
                                        );
                                    })}
                                </div>
                            ) : null}
                        </div>
                    ) : null}

                    <div className="thin-scrollbar h-[58vh] min-h-[360px] max-h-[600px] overflow-y-auto pr-1.5" data-canvas-no-zoom onScroll={handleListScroll} onWheelCapture={(event) => event.stopPropagation()}>
                        {query.isLoading ? (
                            <div className="grid grid-cols-2 gap-3.5 sm:grid-cols-3 lg:grid-cols-4">
                                {Array.from({ length: 8 }, (_, index) => (
                                    <div key={index} className="aspect-[4/5] animate-pulse rounded-[20px] bg-surface-2/80" />
                                ))}
                            </div>
                        ) : items.length ? (
                            <>
                                <div className="grid grid-cols-2 gap-3.5 sm:grid-cols-3 lg:grid-cols-4">
                                    {items.map((item) => (
                                        <PromptCard
                                            key={item.id}
                                            item={item}
                                            onOpen={() => setDetailPrompt(item)}
                                            onCopy={() => (onInsertConfig ? insertConfig(item) : onInsertText ? insertText(item) : selectPrompt(item.prompt))}
                                            actionLabel={onInsertConfig ? (isVideoPrompt(item) ? "插入视频节点" : "插入生图节点") : onInsertText ? "插入文本节点" : "使用此提示词"}
                                            actionIcon={onInsertConfig ? <Plus className="size-3.5" /> : onInsertText ? <Type className="size-3.5" /> : <Check className="size-3.5" />}
                                            actionType="primary"
                                            extraAction={
                                                isCanvasInsertMode ? (
                                                    <Tooltip title="加入我的素材">
                                                        <button
                                                            type="button"
                                                            onClick={(event) => {
                                                                event.stopPropagation();
                                                                savePromptAsset(item);
                                                            }}
                                                            className="flex size-8 shrink-0 cursor-pointer items-center justify-center rounded-full border border-white/15 bg-black/55 text-white backdrop-blur-md transition hover:border-primary hover:bg-primary"
                                                            aria-label="加入我的素材"
                                                        >
                                                            <FolderPlus className="size-3.5" />
                                                        </button>
                                                    </Tooltip>
                                                ) : undefined
                                            }
                                        />
                                    ))}
                                </div>
                                <div className="mt-6 flex items-center justify-center gap-2 pb-2 font-mono text-xs text-muted-foreground">
                                    {query.isFetchingNextPage ? (
                                        <>
                                            <Spin size="small" />
                                            <span>正在加载更多灵感...</span>
                                        </>
                                    ) : query.hasNextPage ? (
                                        <span>继续向下滚动探索更多</span>
                                    ) : (
                                        <span>已展示全部 {items.length} 条灵感</span>
                                    )}
                                </div>
                            </>
                        ) : (
                            <section className="flex min-h-[280px] flex-col items-center justify-center rounded-[20px] border border-dashed border-border-strong bg-card/50 p-8 text-center">
                                <span className="flex size-11 items-center justify-center rounded-2xl border border-primary/25 bg-accent-soft text-primary">
                                    <Sparkles className="size-5" />
                                </span>
                                <p className="mt-3 text-sm font-semibold text-foreground">没有找到匹配的灵感模板</p>
                                <p className="mt-1 text-xs text-muted-foreground">试试切换分类、减少标签或更换搜索关键词</p>
                                {hasActiveFilters ? (
                                    <button type="button" onClick={clearFilters} className="mt-4 inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-full border border-border-strong bg-card px-4 text-foreground transition hover:border-primary/45">
                                        <RotateCcw className="size-3.5" />
                                        <span className="text-xs font-medium leading-none">清除筛选</span>
                                    </button>
                                ) : null}
                            </section>
                        )}
                    </div>
                </div>
            </Modal>

            <PromptDetailDialog
                prompt={detailPrompt}
                onClose={() => setDetailPrompt(null)}
                onCopy={(prompt) => copyText(prompt, "提示词已复制")}
                onSaveAsset={isCanvasInsertMode ? savePromptAsset : undefined}
                primaryAction={detailPrimaryAction}
                secondaryAction={detailSecondaryAction}
            />
        </>
    );
}
