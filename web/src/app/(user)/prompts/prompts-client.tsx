"use client";

import { FolderPlus, RotateCcw, Search, Sparkles, X } from "lucide-react";
import { type UIEvent, useEffect, useState } from "react";
import { App, Spin, Tooltip } from "antd";

import { PromptCard } from "@/components/prompts/prompt-card";
import { PromptDetailDialog } from "@/components/prompts/prompt-detail-dialog";
import { usePromptList } from "@/components/prompts/use-prompt-list";
import { useCopyText } from "@/hooks/use-copy-text";
import { cn } from "@/lib/utils";
import { useAssetStore } from "@/stores/use-asset-store";
import { ALL_PROMPTS_OPTION, type Prompt, type PromptListResponse } from "@/services/api/prompts";

export function PromptsClient({ initialData }: { initialData?: PromptListResponse | null }) {
    const { message } = App.useApp();
    const [titleKeyword, setTitleKeyword] = useState("");
    const [selectedTags, setSelectedTags] = useState<string[]>([]);
    const [selectedCategory, setSelectedCategory] = useState(ALL_PROMPTS_OPTION);
    const [selectedPrompt, setSelectedPrompt] = useState<Prompt | null>(null);
    const addAsset = useAssetStore((state) => state.addAsset);
    const copyText = useCopyText();
    const { query, items: promptItems, tags: promptTags, categories: promptCategoryOptions, total: totalPrompts } = usePromptList({ keyword: titleKeyword, tags: selectedTags, category: selectedCategory, initialData });

    const hasActiveFilters = Boolean(titleKeyword.trim() || selectedCategory !== ALL_PROMPTS_OPTION || selectedTags.length > 0);

    useEffect(() => {
        if (query.isError) {
            message.error(query.error instanceof Error ? query.error.message : "获取提示词失败");
        }
    }, [message, query.error, query.isError]);

    const toggleTag = (tag: string) => {
        if (tag === ALL_PROMPTS_OPTION) return setSelectedTags([]);
        setSelectedTags((items) => (items.includes(tag) ? items.filter((item) => item !== tag) : [...items, tag]));
    };

    const clearFilters = () => {
        setTitleKeyword("");
        setSelectedCategory(ALL_PROMPTS_OPTION);
        setSelectedTags([]);
    };

    const savePromptAsset = (item: Prompt) => {
        addAsset({ kind: "text", title: item.title, coverUrl: item.coverUrl, tags: item.tags, source: item.category, data: { content: item.prompt }, metadata: { source: "prompt-library", promptId: item.id, githubUrl: item.githubUrl } });
        message.success("已加入我的素材");
    };

    const handleListScroll = (event: UIEvent<HTMLDivElement>) => {
        const target = event.currentTarget;
        if (query.hasNextPage && !query.isFetchingNextPage && target.scrollTop + target.clientHeight >= target.scrollHeight - 200) {
            void query.fetchNextPage();
        }
    };

    return (
        <main className="thin-scrollbar relative h-full overflow-y-auto bg-background text-foreground" onScroll={handleListScroll}>
            <div className="pointer-events-none absolute inset-x-0 top-0 h-72 bg-[radial-gradient(ellipse_60%_50%_at_30%_-10%,rgba(139,92,246,0.12),transparent_70%)] dark:bg-[radial-gradient(ellipse_60%_50%_at_30%_-10%,rgba(192,132,252,0.11),transparent_70%)]" />

            {/* 顶部画廊抬眉（自然随滚动离开视口，不抢占作品展墙高度） */}
            <div className="relative mx-auto w-full max-w-[1680px] px-5 pt-7 sm:px-8">
                <header className="flex flex-col gap-5 pb-5 lg:flex-row lg:items-end lg:justify-between">
                    <div>
                        <div className="inline-flex items-center gap-2 font-mono text-[11px] uppercase tracking-[0.16em] text-primary">
                            <Sparkles className="size-3.5" />
                            <span>CURATED PROMPTS</span>
                            {totalPrompts > 0 ? (
                                <>
                                    <span className="text-border-strong">·</span>
                                    <span className="tabular-nums text-muted-foreground">{totalPrompts} 条精选</span>
                                </>
                            ) : null}
                        </div>
                        <h1 className="mt-2.5 text-2xl font-bold tracking-[-0.035em] text-foreground sm:text-[32px] sm:leading-none">灵感模板</h1>
                        <p className="mt-2 max-w-xl text-[13.5px] leading-6 text-muted-foreground">高质感镜头语言与视觉风格配方库，悬停速览提示词，点击卡片查看详情、预览视频或一键同款生图与视频。</p>
                    </div>

                    <div className="flex w-full items-center gap-2 sm:w-auto">
                        <div className="relative flex h-10 w-full items-center rounded-full border border-border/85 bg-card/90 px-4 transition focus-within:border-primary/55 sm:w-80">
                            <Search className="size-4 shrink-0 text-muted-foreground" />
                            <input
                                type="text"
                                value={titleKeyword}
                                onChange={(event) => setTitleKeyword(event.target.value)}
                                placeholder="搜索标题、镜头风格或主题..."
                                className="min-w-0 flex-1 bg-transparent px-2.5 text-[13px] text-foreground outline-none placeholder:text-muted-foreground"
                            />
                            {titleKeyword ? (
                                <button type="button" onClick={() => setTitleKeyword("")} className="inline-flex size-5 cursor-pointer items-center justify-center rounded-full text-muted-foreground transition hover:text-foreground" aria-label="清除搜索">
                                    <X className="size-3.5" />
                                </button>
                            ) : null}
                        </div>
                    </div>
                </header>
            </div>

            {/* 极简吸顶筛选条：分类下划线 Tab + 轻盈单行标签胶囊 */}
            {!query.isLoading && (promptCategoryOptions.length > 1 || promptTags.length > 1) ? (
                <div className="sticky top-0 z-20 border-y border-border/60 bg-background/88 backdrop-blur-xl">
                    <div className="mx-auto flex w-full max-w-[1680px] flex-col gap-2 px-5 py-2.5 sm:px-8">
                        <div className="flex items-center justify-between gap-3">
                            <div className="hide-scrollbar flex min-w-0 flex-1 items-center gap-1.5 overflow-x-auto">
                                {promptCategoryOptions.map((category) => {
                                    const active = selectedCategory === category;
                                    return (
                                        <button
                                            key={category}
                                            type="button"
                                            onClick={() => setSelectedCategory(category)}
                                            className={cn("group inline-flex h-8 shrink-0 cursor-pointer items-center rounded-full px-3.5 transition", active ? "bg-foreground" : "hover:bg-surface-2")}
                                        >
                                            <span className={cn("text-xs font-semibold leading-none transition", active ? "text-background" : "text-muted-foreground group-hover:text-foreground")}>{category}</span>
                                        </button>
                                    );
                                })}
                            </div>
                            {hasActiveFilters ? (
                                <button type="button" onClick={clearFilters} className="group inline-flex h-7 shrink-0 cursor-pointer items-center gap-1 rounded-full px-2.5 transition hover:bg-surface-2">
                                    <RotateCcw className="size-3 text-muted-foreground transition group-hover:text-foreground" />
                                    <span className="text-[11px] font-medium leading-none text-muted-foreground transition group-hover:text-foreground">重置</span>
                                </button>
                            ) : null}
                        </div>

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
                                                "group inline-flex h-6.5 shrink-0 cursor-pointer items-center rounded-full border px-2.5 transition",
                                                active ? "border-primary/50 bg-accent-soft" : "border-border/70 bg-transparent hover:border-border-strong",
                                            )}
                                        >
                                            <span className={cn("text-[11.5px] font-medium leading-none transition", active ? "text-primary" : "text-muted-foreground group-hover:text-foreground")}>
                                                {tag === ALL_PROMPTS_OPTION ? "全部标签" : `# ${tag}`}
                                            </span>
                                        </button>
                                    );
                                })}
                            </div>
                        ) : null}
                    </div>
                </div>
            ) : null}

            {/* 作品优先展墙 */}
            <div className="relative mx-auto w-full max-w-[1680px] px-5 py-6 sm:px-8">
                {query.isLoading ? (
                    <div className="grid grid-cols-2 gap-3.5 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5 2xl:grid-cols-6">
                        {Array.from({ length: 12 }, (_, index) => (
                            <div key={index} className="aspect-[4/5] animate-pulse rounded-[20px] bg-surface-2/80" />
                        ))}
                    </div>
                ) : promptItems.length ? (
                    <>
                        <div className="grid grid-cols-2 gap-3.5 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5 2xl:grid-cols-6">
                            {promptItems.map((item) => (
                                <PromptCard
                                    key={item.id}
                                    item={item}
                                    onOpen={() => setSelectedPrompt(item)}
                                    onCopy={() => copyText(item.prompt, "提示词已复制")}
                                    extraAction={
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
                                    }
                                />
                            ))}
                        </div>
                        <div className="mt-10 flex items-center justify-center gap-2 font-mono text-xs text-muted-foreground">
                            {query.isFetchingNextPage ? (
                                <>
                                    <Spin size="small" />
                                    <span>正在加载更多灵感...</span>
                                </>
                            ) : query.hasNextPage ? (
                                <span>继续向下滚动探索更多</span>
                            ) : (
                                <span>已展示全部 {promptItems.length} 条灵感</span>
                            )}
                        </div>
                    </>
                ) : (
                    <section className="flex min-h-[340px] flex-col items-center justify-center rounded-[24px] border border-dashed border-border-strong bg-card/50 p-8 text-center">
                        <span className="flex size-12 items-center justify-center rounded-2xl border border-primary/25 bg-accent-soft text-primary">
                            <Sparkles className="size-5" />
                        </span>
                        <p className="mt-4 text-sm font-semibold text-foreground">没有找到匹配的灵感模板</p>
                        <p className="mt-1 text-xs text-muted-foreground">试试切换分类、减少标签或更换搜索关键词</p>
                        {hasActiveFilters ? (
                            <button type="button" onClick={clearFilters} className="mt-5 inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-full border border-border-strong bg-card px-4 text-foreground transition hover:border-primary/45">
                                <RotateCcw className="size-3.5" />
                                <span className="text-xs font-medium leading-none">清除筛选</span>
                            </button>
                        ) : null}
                    </section>
                )}
            </div>

            <PromptDetailDialog prompt={selectedPrompt} onClose={() => setSelectedPrompt(null)} onCopy={(prompt) => copyText(prompt, "提示词已复制")} onSaveAsset={savePromptAsset} />
        </main>
    );
}
