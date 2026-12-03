"use client";

import { Copy, Download, FileText, FileUp, FolderOpen, ImageIcon, PencilLine, Plus, RotateCcw, Search, Trash2, Upload, VideoIcon, X } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";
import { App, Button, Drawer, Form, Image, Input, Modal, Pagination, Select, Space, Tag, Tooltip, Typography } from "antd";

import { useCopyText } from "@/hooks/use-copy-text";
import { useOpenMedia } from "@/hooks/use-open-media";
import { formatBytes, readFileAsDataUrl } from "@/lib/image-utils";
import { uploadImage } from "@/services/image-storage";
import { cn } from "@/lib/utils";
import { useAssetStore, type Asset, type AssetKind, type ImageAsset } from "@/stores/use-asset-store";
import { useConfigStore } from "@/stores/use-config-store";
import { exportAssets, readAssetPackage } from "./asset-transfer";

type AssetFormValues = {
    kind: AssetKind;
    title: string;
    coverUrl: string;
    tags: string[];
    source?: string;
    note?: string;
    content?: string;
};

type ImageDraft = ImageAsset["data"] | null;

const kindOptions: Array<{ label: string; value: AssetKind | "all" }> = [
    { label: "全部", value: "all" },
    { label: "图片", value: "image" },
    { label: "视频", value: "video" },
    { label: "文本", value: "text" },
];

export default function AssetsPage() {
    const { message } = App.useApp();
    const copyText = useCopyText();
    const openMedia = useOpenMedia();
    const fileMaxAgeDays = useConfigStore((state) => state.publicSettings?.fileMaxAgeDays || 0);
    const [form] = Form.useForm<AssetFormValues>();
    const coverInputRef = useRef<HTMLInputElement>(null);
    const imageInputRef = useRef<HTMLInputElement>(null);
    const assetInputRef = useRef<HTMLInputElement>(null);
    const assets = useAssetStore((state) => state.assets);
    const addAsset = useAssetStore((state) => state.addAsset);
    const updateAsset = useAssetStore((state) => state.updateAsset);
    const removeAsset = useAssetStore((state) => state.removeAsset);
    const [keyword, setKeyword] = useState("");
    const [kindFilter, setKindFilter] = useState<AssetKind | "all">("all");
    const [page, setPage] = useState(1);
    const [pageSize, setPageSize] = useState(18);
    const [editingAsset, setEditingAsset] = useState<Asset | null>(null);
    const [isAssetOpen, setIsAssetOpen] = useState(false);
    const [previewAsset, setPreviewAsset] = useState<Asset | null>(null);
    const [deletingAsset, setDeletingAsset] = useState<Asset | null>(null);
    const [formKind, setFormKind] = useState<AssetKind>("text");
    const [imageDraft, setImageDraft] = useState<ImageDraft>(null);
    const coverUrl = Form.useWatch("coverUrl", form) || "";
    const title = Form.useWatch("title", form) || "";
    const tags = Form.useWatch("tags", form) || [];
    const content = Form.useWatch("content", form) || "";
    const validAssets = useMemo(() => assets.filter((asset) => asset.kind === "text" || asset.kind === "image" || asset.kind === "video"), [assets]);

    const kindCounts = useMemo(
        () => ({
            all: validAssets.length,
            image: validAssets.filter((item) => item.kind === "image").length,
            video: validAssets.filter((item) => item.kind === "video").length,
            text: validAssets.filter((item) => item.kind === "text").length,
        }),
        [validAssets],
    );

    const filteredAssets = useMemo(() => {
        const query = keyword.trim().toLowerCase();
        return validAssets.filter((asset) => {
            if (kindFilter !== "all" && asset.kind !== kindFilter) return false;
            if (!query) return true;
            return assetSearchText(asset).includes(query);
        });
    }, [validAssets, keyword, kindFilter]);

    const visibleAssets = useMemo(() => {
        const start = (page - 1) * pageSize;
        return filteredAssets.slice(start, start + pageSize);
    }, [filteredAssets, page, pageSize]);

    const hasFilters = Boolean(keyword.trim() || kindFilter !== "all");

    useEffect(() => {
        const maxPage = Math.max(1, Math.ceil(filteredAssets.length / pageSize));
        setPage((value) => Math.min(value, maxPage));
    }, [filteredAssets.length, pageSize]);

    const openCreate = () => {
        setEditingAsset(null);
        setImageDraft(null);
        setFormKind("text");
        form.setFieldsValue({ kind: "text", title: "", coverUrl: "", tags: [], source: "手动添加", note: "", content: "" });
        setIsAssetOpen(true);
    };

    const openEdit = (asset: Asset) => {
        setEditingAsset(asset);
        setFormKind(asset.kind);
        setImageDraft(asset.kind === "image" ? asset.data : null);
        form.setFieldsValue({
            kind: asset.kind,
            title: asset.title,
            coverUrl: asset.coverUrl,
            tags: asset.tags || [],
            source: asset.source,
            note: asset.note,
            content: asset.kind === "text" ? asset.data.content : "",
        });
        setIsAssetOpen(true);
    };

    const saveAsset = async () => {
        const values = await form.validateFields();
        const base = {
            title: values.title.trim(),
            coverUrl: values.coverUrl?.trim() || (values.kind === "image" && imageDraft ? imageDraft.dataUrl : ""),
            tags: values.tags || [],
            source: values.source?.trim(),
            note: values.note?.trim(),
            metadata: editingAsset?.metadata || { source: "manual" },
        };

        if (values.kind === "text") {
            const asset = { ...base, kind: "text" as const, data: { content: (values.content || "").trim() } };
            editingAsset ? updateAsset(editingAsset.id, asset) : addAsset(asset);
        } else {
            if (!imageDraft) {
                message.error("请选择图片文件");
                return;
            }
            const asset = { ...base, kind: "image" as const, data: imageDraft };
            editingAsset ? updateAsset(editingAsset.id, asset) : addAsset(asset);
        }

        message.success(editingAsset ? "素材已更新" : "素材已保存");
        setIsAssetOpen(false);
    };

    const readCoverFile = async (file?: File) => {
        if (!file) return;
        const dataUrl = await readFileAsDataUrl(file);
        form.setFieldValue("coverUrl", dataUrl);
    };

    const readImageFile = async (file?: File) => {
        if (!file || !file.type.startsWith("image/")) return;
        const image = await uploadImage(file);
        const draft = { dataUrl: image.url, storageKey: image.storageKey, width: image.width, height: image.height, bytes: image.bytes, mimeType: image.mimeType };
        setImageDraft(draft);
        if (!form.getFieldValue("coverUrl")) form.setFieldValue("coverUrl", draft.dataUrl);
        if (!form.getFieldValue("title")) form.setFieldValue("title", file.name);
    };

    const copyAssetText = async (asset: Asset) => {
        if (asset.kind !== "text") return;
        copyText(asset.data.content, "文本已复制");
    };

    const downloadImage = (asset: Asset) => {
        if (asset.kind !== "image" && asset.kind !== "video") return;
        openMedia(asset.kind === "video" ? asset.data.url : asset.data.dataUrl);
    };

    const exportAllAssets = async () => {
        if (!validAssets.length) {
            message.warning("暂无素材可导出");
            return;
        }
        await exportAssets(validAssets);
    };

    const importAssetZip = async (file?: File) => {
        if (!file) return;
        try {
            const importedAssets = await readAssetPackage(file);
            importedAssets.forEach((asset) => {
                const payload = { ...asset } as Record<string, unknown>;
                delete payload.id;
                delete payload.createdAt;
                delete payload.updatedAt;
                addAsset(payload as Parameters<typeof addAsset>[0]);
            });
            message.success(`已导入 ${importedAssets.length} 个素材`);
        } catch {
            message.error("导入失败，请选择有效的素材压缩包");
        } finally {
            if (assetInputRef.current) assetInputRef.current.value = "";
        }
    };

    const confirmDelete = () => {
        if (!deletingAsset) return;
        removeAsset(deletingAsset.id);
        message.success("素材已删除");
        setDeletingAsset(null);
    };

    return (
        <main className="thin-scrollbar relative h-full overflow-y-auto bg-background text-foreground">
            <div className="pointer-events-none absolute inset-x-0 top-0 h-72 bg-[radial-gradient(ellipse_60%_50%_at_25%_-10%,rgba(139,92,246,0.12),transparent_70%)] dark:bg-[radial-gradient(ellipse_60%_50%_at_25%_-10%,rgba(192,132,252,0.11),transparent_70%)]" />

            {/* 顶部素材库抬眉 */}
            <div className="relative mx-auto w-full max-w-[1680px] px-5 pt-7 sm:px-8">
                <header className="flex flex-col gap-5 pb-5 lg:flex-row lg:items-end lg:justify-between">
                    <div className="min-w-0">
                        <div className="flex flex-wrap items-center gap-2 font-mono text-[11px] uppercase tracking-[0.16em] text-primary">
                            <FolderOpen className="size-3.5" />
                            <span>CREATIVE VAULT</span>
                            <span className="text-border-strong">·</span>
                            <span className="tabular-nums text-muted-foreground">{validAssets.length} 项收藏</span>
                            {fileMaxAgeDays ? (
                                <>
                                    <span className="text-border-strong">·</span>
                                    <span className="font-sans tracking-normal text-muted-foreground">媒体文件保留 {fileMaxAgeDays} 天</span>
                                </>
                            ) : null}
                        </div>
                        <h1 className="mt-2.5 text-2xl font-bold tracking-[-0.035em] text-foreground sm:text-[32px] sm:leading-none">我的素材</h1>
                        <p className="mt-2 max-w-xl text-[13.5px] leading-6 text-muted-foreground">沉淀常用参考图、成品视频与高复用提示词，随时在 AI 生图与无限画布中一键调用。</p>
                    </div>

                    <div className="flex flex-wrap items-center gap-2.5">
                        <button
                            type="button"
                            onClick={() => assetInputRef.current?.click()}
                            className="inline-flex h-9 cursor-pointer items-center gap-1.5 rounded-full border border-border/85 bg-card/85 px-4 text-foreground transition hover:border-primary/45 hover:bg-surface-2/80"
                        >
                            <FileUp className="size-3.5 text-muted-foreground" />
                            <span className="text-xs font-medium leading-none">导入</span>
                        </button>
                        <button
                            type="button"
                            onClick={() => void exportAllAssets()}
                            className="inline-flex h-9 cursor-pointer items-center gap-1.5 rounded-full border border-border/85 bg-card/85 px-4 text-foreground transition hover:border-primary/45 hover:bg-surface-2/80"
                        >
                            <Download className="size-3.5 text-muted-foreground" />
                            <span className="text-xs font-medium leading-none">导出</span>
                        </button>
                        <button type="button" onClick={openCreate} className="studio-gradient-btn inline-flex h-9 cursor-pointer items-center gap-1.5 rounded-full px-5 transition">
                            <Plus className="size-4 text-white" />
                            <span className="text-xs font-semibold leading-none text-white">新增素材</span>
                        </button>
                    </div>
                </header>
            </div>

            {/* 极简单行吸顶筛选栏 */}
            <div className="sticky top-0 z-20 border-y border-border/60 bg-background/88 backdrop-blur-xl">
                <div className="mx-auto flex w-full max-w-[1680px] flex-wrap items-center justify-between gap-3 px-5 py-2.5 sm:px-8">
                    <div className="inline-flex items-center gap-1 rounded-full border border-border/75 bg-surface-2/75 p-1">
                        {kindOptions.map((option) => {
                            const active = kindFilter === option.value;
                            const count = kindCounts[option.value];
                            return (
                                <button
                                    key={option.value}
                                    type="button"
                                    onClick={() => {
                                        setPage(1);
                                        setKindFilter(option.value);
                                    }}
                                    className={cn("inline-flex h-7 cursor-pointer items-center gap-1.5 rounded-full px-3 transition", active ? "bg-card text-foreground shadow-sm" : "text-muted-foreground hover:text-foreground")}
                                >
                                    <span className="text-xs font-medium leading-none">{option.label}</span>
                                    <span className={cn("font-mono text-[10.5px] leading-none tabular-nums", active ? "text-primary" : "text-muted-foreground/75")}>{count}</span>
                                </button>
                            );
                        })}
                    </div>

                    <div className="flex w-full items-center gap-2 sm:w-auto">
                        <div className="relative flex h-9 w-full items-center rounded-full border border-border/80 bg-card/85 px-3.5 transition focus-within:border-primary/50 sm:w-72">
                            <Search className="size-3.5 shrink-0 text-muted-foreground" />
                            <input
                                type="text"
                                value={keyword}
                                onChange={(event) => {
                                    setPage(1);
                                    setKeyword(event.target.value);
                                }}
                                placeholder="搜索标题、内容、标签或来源..."
                                className="min-w-0 flex-1 bg-transparent px-2 text-xs text-foreground outline-none placeholder:text-muted-foreground"
                            />
                            {keyword ? (
                                <button
                                    type="button"
                                    onClick={() => {
                                        setPage(1);
                                        setKeyword("");
                                    }}
                                    className="inline-flex size-4 cursor-pointer items-center justify-center rounded-full text-muted-foreground transition hover:text-foreground"
                                    aria-label="清除搜索"
                                >
                                    <X className="size-3" />
                                </button>
                            ) : null}
                        </div>
                        {hasFilters ? (
                            <button
                                type="button"
                                onClick={() => {
                                    setPage(1);
                                    setKeyword("");
                                    setKindFilter("all");
                                }}
                                className="inline-flex h-9 shrink-0 cursor-pointer items-center gap-1 rounded-full px-3 text-muted-foreground transition hover:bg-surface-2 hover:text-foreground"
                            >
                                <RotateCcw className="size-3.5" />
                                <span className="text-xs font-medium leading-none">重置</span>
                            </button>
                        ) : null}
                    </div>
                </div>
            </div>

            {/* 素材展墙 */}
            <div className="relative mx-auto flex w-full max-w-[1680px] flex-col gap-6 px-5 py-6 sm:px-8">
                {visibleAssets.length ? (
                    <>
                        <div className="grid grid-cols-2 gap-3.5 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5 2xl:grid-cols-6">
                            {visibleAssets.map((asset) => (
                                <AssetCard key={asset.id} asset={asset} onOpen={() => setPreviewAsset(asset)} onEdit={() => openEdit(asset)} onCopy={copyAssetText} onDownload={downloadImage} onDelete={() => setDeletingAsset(asset)} />
                            ))}
                        </div>

                        {filteredAssets.length > pageSize ? (
                            <div className="flex justify-center pt-2 pb-4">
                                <Pagination
                                    current={page}
                                    pageSize={pageSize}
                                    total={filteredAssets.length}
                                    showSizeChanger
                                    pageSizeOptions={[18, 36, 72]}
                                    onChange={(nextPage, nextPageSize) => {
                                        setPage(nextPage);
                                        setPageSize(nextPageSize);
                                    }}
                                />
                            </div>
                        ) : null}
                    </>
                ) : (
                    <section className="flex min-h-[380px] flex-col items-center justify-center rounded-[24px] border border-dashed border-border-strong bg-card/55 p-8 text-center">
                        <span className="flex size-13 items-center justify-center rounded-2xl border border-primary/25 bg-accent-soft text-primary">
                            <FolderOpen className="size-6" />
                        </span>
                        <h2 className="mt-4 text-lg font-bold tracking-[-0.02em] text-foreground">{hasFilters ? "没有匹配的素材" : "素材库还是空的"}</h2>
                        <p className="mt-1.5 max-w-md text-xs leading-5 text-muted-foreground">{hasFilters ? "试试切换素材类型或更换搜索关键词。" : "上传常用参考图、保存灵感提示词，或在生图/画布中一键收藏作品到这里。"}</p>
                        <div className="mt-6 flex flex-wrap items-center justify-center gap-2.5">
                            {hasFilters ? (
                                <button
                                    type="button"
                                    onClick={() => {
                                        setPage(1);
                                        setKeyword("");
                                        setKindFilter("all");
                                    }}
                                    className="inline-flex h-9 cursor-pointer items-center gap-1.5 rounded-full border border-border-strong bg-card px-4 text-foreground transition hover:border-primary/45"
                                >
                                    <RotateCcw className="size-3.5" />
                                    <span className="text-xs font-medium leading-none">重置筛选</span>
                                </button>
                            ) : (
                                <>
                                    <button type="button" onClick={openCreate} className="studio-gradient-btn inline-flex h-9 cursor-pointer items-center gap-1.5 rounded-full px-5 transition">
                                        <Plus className="size-4 text-white" />
                                        <span className="text-xs font-semibold leading-none text-white">新增第一个素材</span>
                                    </button>
                                    <button
                                        type="button"
                                        onClick={() => assetInputRef.current?.click()}
                                        className="inline-flex h-9 cursor-pointer items-center gap-1.5 rounded-full border border-border-strong bg-card px-4 text-foreground transition hover:border-primary/45"
                                    >
                                        <FileUp className="size-3.5 text-muted-foreground" />
                                        <span className="text-xs font-medium leading-none">导入素材包</span>
                                    </button>
                                </>
                            )}
                        </div>
                    </section>
                )}
            </div>

            <Modal title={editingAsset ? "编辑素材" : "新增素材"} open={isAssetOpen} width={980} onCancel={() => setIsAssetOpen(false)} onOk={() => void saveAsset()} okText="保存" cancelText="取消" destroyOnHidden>
                <div className="grid gap-6 pt-1 lg:grid-cols-[minmax(0,1fr)_320px]">
                    <Form form={form} layout="vertical" requiredMark={false} initialValues={{ kind: "text", tags: [] }}>
                        <Form.Item name="kind" label="类型">
                            <Select
                                options={[
                                    { label: "文本", value: "text" },
                                    { label: "图片", value: "image" },
                                ]}
                                onChange={(value) => setFormKind(value)}
                            />
                        </Form.Item>
                        <Form.Item name="title" label="标题" rules={[{ required: true, message: "请输入标题" }]}>
                            <Input size="large" placeholder="给素材起一个容易检索的名字" />
                        </Form.Item>
                        <Form.Item name="coverUrl" label="封面 URL">
                            <Space.Compact className="w-full">
                                <Input placeholder="可粘贴图片 URL，也可以上传本地封面" />
                                <Button icon={<Upload className="size-3.5" />} onClick={() => coverInputRef.current?.click()}>
                                    上传
                                </Button>
                            </Space.Compact>
                        </Form.Item>
                        <Form.Item name="tags" label="标签">
                            <Select mode="tags" tokenSeparators={[",", "，"]} placeholder="输入标签后回车" />
                        </Form.Item>
                        <div className="grid gap-4 sm:grid-cols-2">
                            <Form.Item name="source" label="来源">
                                <Input placeholder="手动添加 / 画布 / 提示词库" />
                            </Form.Item>
                            <Form.Item name="note" label="备注">
                                <Input placeholder="可选" />
                            </Form.Item>
                        </div>
                        {formKind === "text" ? (
                            <Form.Item name="content" label="文本内容" rules={[{ required: true, message: "请输入文本内容" }]}>
                                <Input.TextArea rows={8} placeholder="保存提示词、说明文案、参考描述等文本素材" />
                            </Form.Item>
                        ) : (
                            <Form.Item label="图片内容" required>
                                <div className="rounded-xl border border-dashed border-border-strong bg-background/60 p-4">
                                    <Button icon={<Upload className="size-4" />} onClick={() => imageInputRef.current?.click()}>
                                        选择图片文件
                                    </Button>
                                    {imageDraft ? (
                                        <Typography.Text type="secondary" className="ml-3 font-mono text-xs">
                                            {imageDraft.width}×{imageDraft.height} · {formatBytes(imageDraft.bytes)}
                                        </Typography.Text>
                                    ) : (
                                        <Typography.Text type="secondary" className="ml-3 text-xs">
                                            未选择图片
                                        </Typography.Text>
                                    )}
                                </div>
                            </Form.Item>
                        )}
                    </Form>
                    <div className="rounded-2xl border border-border bg-surface-2/60 p-4">
                        <Typography.Text strong>预览</Typography.Text>
                        <div className="mt-3 overflow-hidden rounded-xl border border-border bg-card">
                            {coverUrl || imageDraft?.dataUrl ? (
                                <img src={coverUrl || imageDraft?.dataUrl} alt="" className="aspect-[4/3] w-full object-cover" />
                            ) : (
                                <div className="flex aspect-[4/3] items-center justify-center bg-surface-2 p-5 text-center text-sm text-muted-foreground">{content || "暂无封面"}</div>
                            )}
                            <div className="p-4">
                                <Typography.Text strong ellipsis className="block">
                                    {title || "未命名素材"}
                                </Typography.Text>
                                <div className="mt-2 flex flex-wrap gap-1.5">
                                    {tags.length ? (
                                        tags.map((tag) => (
                                            <Tag key={tag} className="m-0">
                                                {tag}
                                            </Tag>
                                        ))
                                    ) : (
                                        <Tag className="m-0">未打标签</Tag>
                                    )}
                                </div>
                            </div>
                        </div>
                    </div>
                </div>
                <input
                    ref={coverInputRef}
                    type="file"
                    accept="image/*"
                    className="hidden"
                    onChange={(event) => {
                        void readCoverFile(event.target.files?.[0]);
                        event.target.value = "";
                    }}
                />
                <input
                    ref={imageInputRef}
                    type="file"
                    accept="image/*"
                    className="hidden"
                    onChange={(event) => {
                        void readImageFile(event.target.files?.[0]);
                        event.target.value = "";
                    }}
                />
            </Modal>

            <AssetDrawer asset={previewAsset} onClose={() => setPreviewAsset(null)} onCopy={copyAssetText} onDownload={downloadImage} />

            <input ref={assetInputRef} type="file" accept="application/zip,.zip" className="hidden" onChange={(event) => void importAssetZip(event.target.files?.[0])} />

            <Modal title="删除素材" open={Boolean(deletingAsset)} onCancel={() => setDeletingAsset(null)} onOk={confirmDelete} okText="删除" okButtonProps={{ danger: true }} cancelText="取消">
                确定删除「{deletingAsset?.title}」吗？删除后会从我的素材中移除。
            </Modal>
        </main>
    );
}

function AssetCard({ asset, onOpen, onEdit, onCopy, onDownload, onDelete }: { asset: Asset; onOpen: () => void; onEdit: () => void; onCopy: (asset: Asset) => void; onDownload: (asset: Asset) => void; onDelete: () => void }) {
    const cover = asset.coverUrl || (asset.kind === "image" ? asset.data.dataUrl : "");
    const kindLabel = asset.kind === "image" ? "图片" : asset.kind === "video" ? "视频" : "文本";
    const KindIcon = asset.kind === "image" ? ImageIcon : asset.kind === "video" ? VideoIcon : FileText;

    if (cover) {
        return (
            <article
                onClick={onOpen}
                className="group relative aspect-[4/4.5] cursor-pointer overflow-hidden rounded-[20px] border border-border/65 bg-surface-2 transition duration-300 hover:-translate-y-0.5 hover:border-primary/50 hover:shadow-[var(--shadow-gallery)]"
            >
                <img src={cover} alt={asset.title} loading="lazy" decoding="async" className="size-full object-cover transition duration-700 group-hover:scale-[1.05]" />

                <div className="pointer-events-none absolute inset-x-0 top-0 flex items-start justify-between gap-2 bg-gradient-to-b from-black/50 via-black/15 to-transparent p-3">
                    <span className="inline-flex items-center gap-1 rounded-full border border-white/15 bg-black/45 px-2.5 py-1 text-[10.5px] font-medium text-white/90 backdrop-blur-md">
                        <KindIcon className="size-3" />
                        <span>{kindLabel}</span>
                    </span>
                    <div
                        className="pointer-events-auto flex items-center gap-0.5 rounded-full border border-white/15 bg-black/55 p-0.5 opacity-0 backdrop-blur-md transition duration-200 group-hover:opacity-100"
                        onClick={(event) => event.stopPropagation()}
                    >
                        {asset.kind !== "video" ? (
                            <Tooltip title="编辑">
                                <button type="button" onClick={onEdit} className="flex size-7 cursor-pointer items-center justify-center rounded-full text-white/90 transition hover:bg-primary hover:text-white" aria-label="编辑">
                                    <PencilLine className="size-3.5" />
                                </button>
                            </Tooltip>
                        ) : null}
                        {asset.kind === "text" ? (
                            <Tooltip title="复制文本">
                                <button type="button" onClick={() => void onCopy(asset)} className="flex size-7 cursor-pointer items-center justify-center rounded-full text-white/90 transition hover:bg-primary hover:text-white" aria-label="复制">
                                    <Copy className="size-3.5" />
                                </button>
                            </Tooltip>
                        ) : (
                            <Tooltip title="下载">
                                <button type="button" onClick={() => onDownload(asset)} className="flex size-7 cursor-pointer items-center justify-center rounded-full text-white/90 transition hover:bg-primary hover:text-white" aria-label="下载">
                                    <Download className="size-3.5" />
                                </button>
                            </Tooltip>
                        )}
                        <Tooltip title="删除">
                            <button type="button" onClick={onDelete} className="flex size-7 cursor-pointer items-center justify-center rounded-full text-white/90 transition hover:bg-destructive hover:text-white" aria-label="删除">
                                <Trash2 className="size-3.5" />
                            </button>
                        </Tooltip>
                    </div>
                </div>

                <div className="pointer-events-none absolute inset-x-0 bottom-0 bg-gradient-to-t from-black/90 via-black/50 to-transparent px-3.5 pb-3.5 pt-14 text-white">
                    <h2 className="line-clamp-1 text-[13.5px] font-semibold text-white">{asset.title}</h2>
                    <p className="mt-0.5 truncate font-mono text-[10.5px] text-white/70">{asset.source || assetSummary(asset)}</p>
                </div>
            </article>
        );
    }

    return (
        <article
            onClick={onOpen}
            className="group relative flex aspect-[4/4.5] cursor-pointer flex-col overflow-hidden rounded-[20px] border border-border/80 bg-card/95 p-4 transition duration-300 hover:-translate-y-0.5 hover:border-primary/50 hover:shadow-[var(--shadow-gallery)]"
        >
            <div className="flex items-center justify-between gap-2">
                <span className="inline-flex items-center gap-1.5 rounded-full border border-primary/25 bg-accent-soft px-2.5 py-0.5 text-[10.5px] font-medium text-primary">
                    <KindIcon className="size-3" />
                    <span>{kindLabel}</span>
                </span>
                <div className="flex items-center gap-0.5 opacity-0 transition duration-200 group-hover:opacity-100" onClick={(event) => event.stopPropagation()}>
                    {asset.kind !== "video" ? (
                        <Tooltip title="编辑">
                            <button type="button" onClick={onEdit} className="flex size-7 cursor-pointer items-center justify-center rounded-full text-muted-foreground transition hover:bg-surface-2 hover:text-foreground" aria-label="编辑">
                                <PencilLine className="size-3.5" />
                            </button>
                        </Tooltip>
                    ) : null}
                    {asset.kind === "text" ? (
                        <Tooltip title="复制文本">
                            <button type="button" onClick={() => void onCopy(asset)} className="flex size-7 cursor-pointer items-center justify-center rounded-full text-muted-foreground transition hover:bg-surface-2 hover:text-primary" aria-label="复制">
                                <Copy className="size-3.5" />
                            </button>
                        </Tooltip>
                    ) : (
                        <Tooltip title="下载">
                            <button type="button" onClick={() => onDownload(asset)} className="flex size-7 cursor-pointer items-center justify-center rounded-full text-muted-foreground transition hover:bg-surface-2 hover:text-primary" aria-label="下载">
                                <Download className="size-3.5" />
                            </button>
                        </Tooltip>
                    )}
                    <Tooltip title="删除">
                        <button type="button" onClick={onDelete} className="flex size-7 cursor-pointer items-center justify-center rounded-full text-muted-foreground transition hover:bg-destructive/12 hover:text-destructive" aria-label="删除">
                            <Trash2 className="size-3.5" />
                        </button>
                    </Tooltip>
                </div>
            </div>

            <h2 className="mt-3 line-clamp-1 text-[14px] font-semibold tracking-[-0.015em] text-foreground">{asset.title}</h2>

            <div className="mt-2.5 min-h-0 flex-1 overflow-hidden rounded-xl border border-border/60 bg-surface-2/55 p-3">
                <p className="line-clamp-6 text-xs leading-5 text-muted-foreground">{assetSummary(asset)}</p>
            </div>

            <div className="mt-3 flex items-center justify-between gap-2">
                <div className="flex min-w-0 gap-1 overflow-hidden">
                    {(asset.tags || []).slice(0, 2).map((tag) => (
                        <span key={tag} className="truncate rounded-full border border-border/80 bg-surface-2/60 px-2 py-0.5 text-[10px] text-muted-foreground">
                            {tag}
                        </span>
                    ))}
                </div>
                <span className="shrink-0 truncate font-mono text-[10px] text-muted-foreground/80">{asset.source || "手动添加"}</span>
            </div>
        </article>
    );
}

function AssetDrawer({ asset, onClose, onCopy, onDownload }: { asset: Asset | null; onClose: () => void; onCopy: (asset: Asset) => void; onDownload: (asset: Asset) => void }) {
    const cover = asset ? asset.coverUrl || (asset.kind === "image" ? asset.data.dataUrl : "") : "";
    return (
        <Drawer title="素材详情" open={Boolean(asset)} size="large" onClose={onClose}>
            {asset ? (
                <div className="space-y-5">
                    {cover ? (
                        <div className="overflow-hidden rounded-2xl border border-border/80 bg-surface-2/50">
                            <Image src={cover} alt={asset.title} className="w-full" />
                        </div>
                    ) : (
                        <div className="rounded-2xl border border-border bg-surface-2/60 p-5 text-sm leading-6 text-muted-foreground">{asset.kind === "text" ? asset.data.content : "暂无封面"}</div>
                    )}
                    <div>
                        <h3 className="text-lg font-bold tracking-[-0.02em] text-foreground">{asset.title}</h3>
                        <div className="mt-2 flex flex-wrap gap-1.5">
                            <span className="rounded-full border border-primary/25 bg-accent-soft px-2.5 py-0.5 text-xs font-medium text-primary">{asset.kind === "image" ? "图片" : asset.kind === "video" ? "视频" : "文本"}</span>
                            {(asset.tags || []).map((tag) => (
                                <span key={tag} className="rounded-full border border-border bg-surface-2 px-2.5 py-0.5 text-xs text-muted-foreground">
                                    {tag}
                                </span>
                            ))}
                        </div>
                    </div>
                    <div className="rounded-2xl border border-border/80 bg-surface-2/45 p-4">
                        <div className="font-mono text-[11px] uppercase tracking-[0.12em] text-muted-foreground">CONTENT</div>
                        {asset.kind === "text" ? (
                            <p className="mt-2.5 whitespace-pre-wrap text-sm leading-6 text-foreground/90">{asset.data.content}</p>
                        ) : asset.kind === "video" ? (
                            <video src={asset.data.url} controls className="mt-2.5 aspect-video w-full rounded-xl bg-black" />
                        ) : (
                            <div className="mt-2.5 font-mono text-xs text-foreground/85">
                                {asset.data.width}×{asset.data.height} · {formatBytes(asset.data.bytes)} · {asset.data.mimeType}
                            </div>
                        )}
                    </div>
                    {asset.note ? (
                        <div>
                            <div className="text-xs font-medium text-muted-foreground">备注</div>
                            <p className="mt-1 text-sm text-foreground/85">{asset.note}</p>
                        </div>
                    ) : null}
                    <div className="flex flex-wrap items-center gap-2.5 pt-2">
                        {asset.kind === "text" ? (
                            <button type="button" onClick={() => onCopy(asset)} className="studio-gradient-btn inline-flex h-9 cursor-pointer items-center gap-1.5 rounded-full px-5">
                                <Copy className="size-3.5 text-white" />
                                <span className="text-xs font-semibold leading-none text-white">复制文本</span>
                            </button>
                        ) : null}
                        {asset.kind === "image" || asset.kind === "video" ? (
                            <button type="button" onClick={() => onDownload(asset)} className="studio-gradient-btn inline-flex h-9 cursor-pointer items-center gap-1.5 rounded-full px-5">
                                <Download className="size-3.5 text-white" />
                                <span className="text-xs font-semibold leading-none text-white">{asset.kind === "video" ? "下载视频" : "下载图片"}</span>
                            </button>
                        ) : null}
                    </div>
                </div>
            ) : null}
        </Drawer>
    );
}

function assetSummary(asset: Asset) {
    if (asset.kind === "text") return asset.data.content;
    return `${asset.data.width}×${asset.data.height} · ${formatBytes(asset.data.bytes)}`;
}

function assetSearchText(asset: Asset) {
    return [asset.title, asset.source || "", asset.note || "", (asset.tags || []).join(" "), asset.kind === "text" ? asset.data.content : asset.data.mimeType].join(" ").toLowerCase();
}
