"use client";

import { FolderPlus, Search } from "lucide-react";
import { type UIEvent, useEffect, useState } from "react";
import { App, Empty, Input, Spin, Tag, Tooltip } from "antd";

import { PromptCard } from "@/components/prompts/prompt-card";
import { PromptDetailDialog } from "@/components/prompts/prompt-detail-dialog";
import { usePromptList } from "@/components/prompts/use-prompt-list";
import { useCopyText } from "@/hooks/use-copy-text";
import { cn } from "@/lib/utils";
import { useAssetStore } from "@/stores/use-asset-store";
import { ALL_PROMPTS_OPTION, type Prompt } from "@/services/api/prompts";

export default function PromptsPage() {
    const { message } = App.useApp();
    const [titleKeyword, setTitleKeyword] = useState("");
    const [selectedTags, setSelectedTags] = useState<string[]>([]);
    const [selectedCategory, setSelectedCategory] = useState(ALL_PROMPTS_OPTION);
    const [selectedPrompt, setSelectedPrompt] = useState<Prompt | null>(null);
    const addAsset = useAssetStore((state) => state.addAsset);
    const copyText = useCopyText();
    const { query, items: promptItems, tags: promptTags, categories: promptCategoryOptions, total: totalPrompts } = usePromptList({ keyword: titleKeyword, tags: selectedTags, category: selectedCategory });

    useEffect(() => {
        if (query.isError) {
            message.error(query.error instanceof Error ? query.error.message : "获取提示词失败");
        }
    }, [message, query.error, query.isError]);

    const toggleTag = (tag: string) => {
        if (tag === ALL_PROMPTS_OPTION) return setSelectedTags([]);
        setSelectedTags((items) => (items.includes(tag) ? items.filter((item) => item !== tag) : [...items, tag]));
    };

    const savePromptAsset = (item: Prompt) => {
        addAsset({ kind: "text", title: item.title, coverUrl: item.coverUrl, tags: item.tags, source: item.category, data: { content: item.prompt }, metadata: { source: "prompt-library", promptId: item.id, githubUrl: item.githubUrl } });
        message.success("已加入我的素材");
    };

    const handleListScroll = (event: UIEvent<HTMLDivElement>) => {
        const target = event.currentTarget;
        if (query.hasNextPage && !query.isFetchingNextPage && target.scrollTop + target.clientHeight >= target.scrollHeight - 160) {
            void query.fetchNextPage();
        }
    };

    return (
        <div className="flex h-full flex-col overflow-hidden bg-background text-foreground">
            <main className="thin-scrollbar relative min-h-0 flex-1 overflow-y-auto" onScroll={handleListScroll}>
                <div className="pointer-events-none absolute inset-x-0 top-0 h-48 bg-[radial-gradient(ellipse_65%_55%_at_50%_-20%,rgba(139,92,246,0.14),transparent_72%)] dark:bg-[radial-gradient(ellipse_65%_55%_at_50%_-20%,rgba(192,132,252,0.14),transparent_72%)]" />

                <header className="sticky top-0 z-20 border-b border-border/70 bg-background/85 px-5 py-4 backdrop-blur-xl sm:px-8">
                    <div className="mx-auto flex max-w-[1680px] flex-col gap-3">
                        <div className="flex flex-wrap items-center justify-between gap-3">
                            <div className="flex items-center gap-3">
                                <h1 className="text-xl font-bold tracking-[-0.03em] sm:text-2xl">灵感库</h1>
                                <span className="rounded-full border border-border bg-card px-2.5 py-0.5 font-mono text-xs tabular-nums text-muted-foreground">{totalPrompts} 条模板</span>
                            </div>
                            <div className="w-full sm:w-80">
                                <Input
                                    allowClear
                                    prefix={<Search className="size-4 text-muted-foreground" />}
                                    value={titleKeyword}
                                    placeholder="搜索标题、品类或视觉风格"
                                    onChange={(event) => setTitleKeyword(event.target.value)}
                                    className="!rounded-full"
                                />
                            </div>
                        </div>

                        {!query.isLoading ? (
                            <div className="flex flex-col gap-2">
                                <div className="thin-scrollbar flex items-center gap-1.5 overflow-x-auto pb-0.5">
                                    <span className="mr-1 shrink-0 font-mono text-[11px] uppercase tracking-wider text-muted-foreground">分类</span>
                                    {promptCategoryOptions.map((category) => (
                                        <Tag.CheckableTag key={category} checked={selectedCategory === category} className={cn("prompt-filter-tag shrink-0", selectedCategory === category && "is-active")} onChange={() => setSelectedCategory(category)}>
                                            {category}
                                        </Tag.CheckableTag>
                                    ))}
                                </div>
                                <div className="thin-scrollbar flex items-center gap-1.5 overflow-x-auto pb-0.5">
                                    <span className="mr-1 shrink-0 font-mono text-[11px] uppercase tracking-wider text-muted-foreground">标签</span>
                                    {promptTags.map((tag) => {
                                        const active = tag === ALL_PROMPTS_OPTION ? selectedTags.length === 0 : selectedTags.includes(tag);
                                        return (
                                            <Tag.CheckableTag key={tag} checked={active} className={cn("prompt-filter-tag shrink-0", active && "is-active")} onChange={() => toggleTag(tag)}>
                                                {tag}
                                            </Tag.CheckableTag>
                                        );
                                    })}
                                </div>
                            </div>
                        ) : null}
                    </div>
                </header>

                <div className="mx-auto max-w-[1680px] px-5 py-6 sm:px-8">
                    {query.isLoading ? (
                        <div className="flex h-60 items-center justify-center">
                            <Spin />
                        </div>
                    ) : (
                        <>
                            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 2xl:grid-cols-5">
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
                                                    className="flex size-8 shrink-0 cursor-pointer items-center justify-center rounded-full bg-white/15 text-white backdrop-blur-md transition hover:bg-primary"
                                                    aria-label="加入我的素材"
                                                >
                                                    <FolderPlus className="size-3.5" />
                                                </button>
                                            </Tooltip>
                                        }
                                    />
                                ))}
                            </div>
                            {promptItems.length === 0 ? <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="没有找到匹配的提示词" className="py-16" /> : null}
                            <div className="mt-8 text-center font-mono text-xs text-muted-foreground">{query.isFetchingNextPage ? "加载中..." : query.hasNextPage ? "继续向下滚动加载更多" : promptItems.length > 0 ? "已展示全部灵感" : null}</div>
                        </>
                    )}
                </div>
            </main>

            <PromptDetailDialog prompt={selectedPrompt} onClose={() => setSelectedPrompt(null)} onCopy={(prompt) => copyText(prompt, "提示词已复制")} onSaveAsset={savePromptAsset} />
        </div>
    );
}
