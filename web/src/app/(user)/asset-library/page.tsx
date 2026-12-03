"use client";

import { Copy, FileText, FolderPlus, Search } from "lucide-react";
import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { App, Button, Drawer, Empty, Image, Input, Pagination, Spin, Tag, Typography } from "antd";
import axios from "axios";

import { useCopyText } from "@/hooks/use-copy-text";
import { cn } from "@/lib/utils";
import { useAssetStore } from "@/stores/use-asset-store";
import { fetchAssetLibrary, type AssetLibraryItem } from "@/services/api/assets";
import { uploadMediaFile } from "@/services/file-storage";
import { uploadImage } from "@/services/image-storage";

const PAGE_SIZE = 15;
const assetTypeLabels: Record<string, string> = { text: "文本", image: "图片", video: "视频", audio: "音频" };

export default function AssetLibraryPage() {
    const { message } = App.useApp();
    const copyText = useCopyText();
    const [keyword, setKeyword] = useState("");
    const [selectedType, setSelectedType] = useState("");
    const [selectedTags, setSelectedTags] = useState<string[]>([]);
    const [page, setPage] = useState(1);
    const [selectedAsset, setSelectedAsset] = useState<AssetLibraryItem | null>(null);
    const addAsset = useAssetStore((state) => state.addAsset);

    const query = useQuery({
        queryKey: ["asset-library", keyword, selectedType, selectedTags, page],
        queryFn: () => fetchAssetLibrary({ keyword, type: selectedType, tag: selectedTags, page, pageSize: PAGE_SIZE }),
        retry: false,
    });

    useEffect(() => {
        if (query.isError) {
            message.error(query.error instanceof Error ? query.error.message : "获取素材库失败");
        }
    }, [message, query.error, query.isError]);

    const isReady = query.isFetched || query.isError;
    const items = query.data?.items || [];
    const availableTags = query.data?.tags || [];
    const total = query.data?.total || 0;

    const toggleTag = (tag: string) => {
        setSelectedTags((items) => (items.includes(tag) ? items.filter((item) => item !== tag) : [...items, tag]));
    };

    const saveToMyAssets = async (asset: AssetLibraryItem) => {
        try {
            if (asset.type === "image") {
                const dataUrl = await remoteImageToDataUrl(asset.url);
                const image = await uploadImage(dataUrl);
                addAsset({
                    kind: "image",
                    title: asset.title,
                    coverUrl: asset.coverUrl,
                    tags: asset.tags,
                    source: asset.category,
                    note: asset.description,
                    data: { dataUrl: image.url, storageKey: image.storageKey, width: image.width, height: image.height, bytes: image.bytes, mimeType: image.mimeType },
                    metadata: { source: "asset-library", assetId: asset.id },
                });
            } else if (asset.type === "video") {
                const video = await uploadMediaFile(asset.url, "video");
                addAsset({
                    kind: "video",
                    title: asset.title,
                    coverUrl: asset.coverUrl,
                    tags: asset.tags,
                    source: asset.category,
                    note: asset.description,
                    data: { url: video.url, storageKey: video.storageKey, width: video.width || 1280, height: video.height || 720, bytes: video.bytes, mimeType: video.mimeType },
                    metadata: { source: "asset-library", assetId: asset.id },
                });
            } else if (asset.type === "text") {
                addAsset({
                    kind: "text",
                    title: asset.title,
                    coverUrl: asset.coverUrl,
                    tags: asset.tags,
                    source: asset.category,
                    note: asset.description,
                    data: { content: asset.content },
                    metadata: { source: "asset-library", assetId: asset.id },
                });
            } else {
                message.warning("音频素材暂只支持复制链接");
                return;
            }
            message.success("已加入我的素材");
        } catch {
            message.error("加入失败");
        }
    };

    if (!isReady) {
        return (
            <div className="flex h-full items-center justify-center">
                <Spin />
            </div>
        );
    }

    return (
        <div className="flex h-full flex-col overflow-hidden bg-background text-foreground">
            <main className="thin-scrollbar relative min-h-0 flex-1 overflow-y-auto">
                <div className="pointer-events-none absolute inset-x-0 top-0 h-48 bg-[radial-gradient(ellipse_65%_55%_at_50%_-20%,rgba(139,92,246,0.14),transparent_72%)] dark:bg-[radial-gradient(ellipse_65%_55%_at_50%_-20%,rgba(192,132,252,0.14),transparent_72%)]" />

                <header className="sticky top-0 z-20 border-b border-border/70 bg-background/85 px-5 py-4 backdrop-blur-xl sm:px-8">
                    <div className="mx-auto flex max-w-[1680px] flex-col gap-3">
                        <div className="flex flex-wrap items-center justify-between gap-3">
                            <div className="flex items-center gap-3">
                                <h1 className="text-xl font-bold tracking-[-0.03em] sm:text-2xl">精选素材库</h1>
                                <span className="rounded-full border border-border bg-card px-2.5 py-0.5 font-mono text-xs tabular-nums text-muted-foreground">{total} 项</span>
                            </div>
                            <div className="w-full sm:w-80">
                                <Input
                                    allowClear
                                    prefix={<Search className="size-4 text-muted-foreground" />}
                                    value={keyword}
                                    placeholder="按标题搜索素材"
                                    onChange={(event) => {
                                        setPage(1);
                                        setKeyword(event.target.value);
                                    }}
                                    className="!rounded-full"
                                />
                            </div>
                        </div>

                        <div className="flex flex-col gap-2">
                            <div className="thin-scrollbar flex items-center gap-1.5 overflow-x-auto pb-0.5">
                                <span className="mr-1 shrink-0 font-mono text-[11px] uppercase tracking-wider text-muted-foreground">类型</span>
                                {[
                                    { label: "全部", value: "" },
                                    { label: "文本", value: "text" },
                                    { label: "图片", value: "image" },
                                    { label: "视频", value: "video" },
                                    { label: "音频", value: "audio" },
                                ].map((item) => (
                                    <Tag.CheckableTag
                                        key={item.value || "all"}
                                        checked={selectedType === item.value}
                                        className={cn("prompt-filter-tag shrink-0", selectedType === item.value && "is-active")}
                                        onChange={() => {
                                            setPage(1);
                                            setSelectedType(item.value);
                                        }}
                                    >
                                        {item.label}
                                    </Tag.CheckableTag>
                                ))}
                            </div>
                            <div className="thin-scrollbar flex items-center gap-1.5 overflow-x-auto pb-0.5">
                                <span className="mr-1 shrink-0 font-mono text-[11px] uppercase tracking-wider text-muted-foreground">标签</span>
                                <Tag.CheckableTag
                                    checked={selectedTags.length === 0}
                                    className={cn("prompt-filter-tag shrink-0", selectedTags.length === 0 && "is-active")}
                                    onChange={() => {
                                        setPage(1);
                                        setSelectedTags([]);
                                    }}
                                >
                                    全部
                                </Tag.CheckableTag>
                                {availableTags.map((tag) => (
                                    <Tag.CheckableTag
                                        key={tag}
                                        checked={selectedTags.includes(tag)}
                                        className={cn("prompt-filter-tag shrink-0", selectedTags.includes(tag) && "is-active")}
                                        onChange={() => {
                                            setPage(1);
                                            toggleTag(tag);
                                        }}
                                    >
                                        {tag}
                                    </Tag.CheckableTag>
                                ))}
                            </div>
                        </div>
                    </div>
                </header>

                <div className="mx-auto flex max-w-[1680px] flex-col gap-6 px-5 py-6 sm:px-8">
                    <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4 2xl:grid-cols-5">
                        {items.map((asset) => (
                            <LibraryCard key={asset.id} asset={asset} onOpen={() => setSelectedAsset(asset)} onAdd={() => void saveToMyAssets(asset)} />
                        ))}
                    </div>

                    {!items.length ? <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="没有找到素材" className="py-20" /> : null}

                    {total > 0 ? (
                        <div className="flex justify-center pb-4">
                            <Pagination current={page} pageSize={PAGE_SIZE} total={total} showSizeChanger={false} onChange={(nextPage) => setPage(nextPage)} />
                        </div>
                    ) : null}
                </div>
            </main>

            <Drawer title="素材详情" open={Boolean(selectedAsset)} size="large" onClose={() => setSelectedAsset(null)}>
                {selectedAsset ? (
                    <div className="space-y-5">
                        {selectedAsset.coverUrl ? (
                            <Image src={selectedAsset.coverUrl} alt={selectedAsset.title} className="rounded-xl" />
                        ) : (
                            <div className="rounded-xl border border-border bg-surface-2/70 p-5 text-sm leading-6 text-muted-foreground">{selectedAsset.content || "暂无封面"}</div>
                        )}
                        <div>
                            <Typography.Title level={4} className="!mb-2">
                                {selectedAsset.title}
                            </Typography.Title>
                            <div className="flex flex-wrap gap-1.5">
                                <Tag>{typeLabel(selectedAsset.type)}</Tag>
                                {selectedAsset.tags.map((tag) => (
                                    <Tag key={tag}>{tag}</Tag>
                                ))}
                            </div>
                        </div>
                        <div className="rounded-xl border border-border bg-card p-4">
                            <Typography.Text type="secondary" className="block text-xs">
                                内容
                            </Typography.Text>
                            {selectedAsset.type === "text" ? <Typography.Paragraph className="mt-2 whitespace-pre-wrap">{selectedAsset.content}</Typography.Paragraph> : <Typography.Text className="mt-2 block">{selectedAsset.url}</Typography.Text>}
                        </div>
                        {selectedAsset.description ? <Typography.Paragraph type="secondary">{selectedAsset.description}</Typography.Paragraph> : null}
                        <div className="flex flex-wrap gap-2">
                            {selectedAsset.type === "text" ? (
                                <Button type="primary" icon={<Copy className="size-4" />} onClick={() => copyText(selectedAsset.content)}>
                                    复制文本
                                </Button>
                            ) : null}
                            {selectedAsset.type !== "text" ? (
                                <Button type="primary" icon={<Copy className="size-4" />} onClick={() => copyText(selectedAsset.url)}>
                                    复制链接
                                </Button>
                            ) : null}
                            <Button icon={<FolderPlus className="size-4" />} disabled={selectedAsset.type === "audio"} onClick={() => void saveToMyAssets(selectedAsset)}>
                                加入我的素材
                            </Button>
                        </div>
                    </div>
                ) : null}
            </Drawer>
        </div>
    );
}

function LibraryCard({ asset, onOpen, onAdd }: { asset: AssetLibraryItem; onOpen: () => void; onAdd: () => void }) {
    const cover = asset.coverUrl;
    if (cover) {
        return (
            <article
                onClick={onOpen}
                className="group relative aspect-[4/4.3] cursor-pointer overflow-hidden rounded-2xl border border-border/80 bg-surface-2 transition duration-300 hover:-translate-y-0.5 hover:border-primary/45 hover:shadow-[var(--shadow-gallery)]"
            >
                <img src={cover} alt={asset.title} loading="lazy" decoding="async" className="size-full object-cover transition duration-500 group-hover:scale-[1.04]" />

                <div className="absolute inset-x-0 top-0 flex items-center justify-between gap-2 bg-gradient-to-b from-black/55 to-transparent p-3">
                    <span className="rounded-full bg-black/50 px-2.5 py-1 text-[10px] font-medium text-white backdrop-blur-md">{typeLabel(asset.type)}</span>
                    {asset.tags[0] ? <span className="max-w-[100px] truncate rounded-full bg-white/15 px-2.5 py-1 text-[10px] font-medium text-white backdrop-blur-md">{asset.tags[0]}</span> : null}
                </div>

                <div className="absolute inset-x-0 bottom-0 bg-gradient-to-t from-black/92 via-black/62 to-transparent px-3.5 pb-3.5 pt-12 text-white">
                    <h2 className="line-clamp-1 text-sm font-semibold text-white">{asset.title}</h2>
                    <div className="mt-2.5 flex items-center gap-2" onClick={(event) => event.stopPropagation()}>
                        <button
                            type="button"
                            disabled={asset.type === "audio"}
                            onClick={onAdd}
                            className="inline-flex h-8 flex-1 cursor-pointer items-center justify-center gap-1.5 rounded-full bg-white/15 px-3 text-white backdrop-blur-md transition hover:bg-primary disabled:cursor-not-allowed disabled:opacity-45"
                        >
                            <FolderPlus className="size-3.5" />
                            <span className="text-xs font-medium leading-none">加入我的素材</span>
                        </button>
                    </div>
                </div>
            </article>
        );
    }

    return (
        <article
            onClick={onOpen}
            className="group relative flex aspect-[4/4.3] cursor-pointer flex-col justify-between overflow-hidden rounded-2xl border border-border/80 bg-gradient-to-br from-card via-card to-accent-soft/50 p-4 transition duration-300 hover:-translate-y-0.5 hover:border-primary/45 hover:shadow-[var(--shadow-gallery)]"
        >
            <div className="min-h-0 flex-1 overflow-hidden">
                <div className="flex items-center justify-between gap-2">
                    <span className="inline-flex items-center gap-1.5 rounded-full bg-accent-soft px-2.5 py-1 text-[11px] font-medium text-primary">
                        <FileText className="size-3" />
                        <span>{typeLabel(asset.type)}</span>
                    </span>
                </div>
                <h2 className="mt-3 line-clamp-1 text-sm font-semibold text-foreground">{asset.title}</h2>
                <p className="mt-2 line-clamp-4 text-xs leading-5 text-muted-foreground">{asset.type === "text" ? asset.content : asset.url}</p>
            </div>
            <div className="mt-3 flex items-center gap-2 border-t border-border/60 pt-3" onClick={(event) => event.stopPropagation()}>
                <button
                    type="button"
                    disabled={asset.type === "audio"}
                    onClick={onAdd}
                    className="inline-flex h-8 flex-1 cursor-pointer items-center justify-center gap-1.5 rounded-full border border-border bg-surface-2/80 px-3 text-foreground transition hover:border-primary/45 hover:text-primary disabled:cursor-not-allowed disabled:opacity-45"
                >
                    <FolderPlus className="size-3.5" />
                    <span className="text-xs font-medium leading-none">加入我的素材</span>
                </button>
            </div>
        </article>
    );
}

function typeLabel(type: string) {
    return assetTypeLabels[type] || "素材";
}

async function remoteImageToDataUrl(url: string) {
    const response = await axios.get(url, { responseType: "blob" });
    const blob = response.data as Blob;
    return await blobToDataUrl(blob);
}

function blobToDataUrl(blob: Blob) {
    return new Promise<string>((resolve, reject) => {
        const reader = new FileReader();
        reader.onload = () => resolve(String(reader.result || ""));
        reader.onerror = () => reject(new Error("读取图片失败"));
        reader.readAsDataURL(blob);
    });
}
