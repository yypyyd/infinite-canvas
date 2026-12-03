"use client";

import { Copy, Download, FileText, PencilLine, Plus, Search, Trash2, Upload, VideoIcon } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";
import { App, Button, Drawer, Empty, Form, Image, Input, Modal, Pagination, Select, Space, Tag, Tooltip, Typography } from "antd";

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

const kindOptions = [
    { label: "全部", value: "all" },
    { label: "文本", value: "text" },
    { label: "图片", value: "image" },
    { label: "视频", value: "video" },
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
    const [pageSize, setPageSize] = useState(12);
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
        <div className="flex h-full flex-col overflow-hidden bg-background text-foreground">
            <main className="thin-scrollbar relative min-h-0 flex-1 overflow-y-auto">
                <div className="pointer-events-none absolute inset-x-0 top-0 h-48 bg-[radial-gradient(ellipse_65%_55%_at_50%_-20%,rgba(139,92,246,0.14),transparent_72%)] dark:bg-[radial-gradient(ellipse_65%_55%_at_50%_-20%,rgba(192,132,252,0.14),transparent_72%)]" />

                <header className="sticky top-0 z-20 border-b border-border/70 bg-background/85 px-5 py-4 backdrop-blur-xl sm:px-8">
                    <div className="mx-auto flex max-w-[1680px] flex-col gap-3">
                        <div className="flex flex-wrap items-center justify-between gap-3">
                            <div className="flex min-w-0 items-center gap-3">
                                <h1 className="text-xl font-bold tracking-[-0.03em] sm:text-2xl">我的素材</h1>
                                <span className="rounded-full border border-border bg-card px-2.5 py-0.5 font-mono text-xs tabular-nums text-muted-foreground">{filteredAssets.length} 项</span>
                                {fileMaxAgeDays ? <span className="hidden text-xs text-muted-foreground lg:inline">图片和视频保留 {fileMaxAgeDays} 天，请及时下载</span> : null}
                            </div>
                            <div className="flex flex-wrap items-center gap-2">
                                <Button size="small" onClick={() => void exportAllAssets()}>
                                    导出素材
                                </Button>
                                <Button size="small" onClick={() => assetInputRef.current?.click()}>
                                    导入素材
                                </Button>
                                <button type="button" onClick={openCreate} className="studio-gradient-btn inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-full px-4">
                                    <Plus className="size-3.5" />
                                    <span className="text-xs font-semibold leading-none">新增素材</span>
                                </button>
                            </div>
                        </div>

                        <div className="flex flex-wrap items-center justify-between gap-3">
                            <div className="flex flex-wrap items-center gap-1.5">
                                {kindOptions.map((option) => (
                                    <Tag.CheckableTag
                                        key={option.value}
                                        checked={kindFilter === option.value}
                                        className={cn("prompt-filter-tag", kindFilter === option.value && "is-active")}
                                        onChange={() => {
                                            setPage(1);
                                            setKindFilter(option.value as AssetKind | "all");
                                        }}
                                    >
                                        {option.label}
                                    </Tag.CheckableTag>
                                ))}
                            </div>
                            <div className="w-full sm:w-80">
                                <Input
                                    allowClear
                                    prefix={<Search className="size-4 text-muted-foreground" />}
                                    value={keyword}
                                    placeholder="搜索标题、内容、标签或来源"
                                    onChange={(event) => {
                                        setPage(1);
                                        setKeyword(event.target.value);
                                    }}
                                    className="!rounded-full"
                                />
                            </div>
                        </div>
                    </div>
                </header>

                <div className="mx-auto flex max-w-[1680px] flex-col gap-6 px-5 py-6 sm:px-8">
                    <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 2xl:grid-cols-5">
                        {visibleAssets.map((asset) => (
                            <AssetCard key={asset.id} asset={asset} onOpen={() => setPreviewAsset(asset)} onEdit={() => openEdit(asset)} onCopy={copyAssetText} onDownload={downloadImage} onDelete={() => setDeletingAsset(asset)} />
                        ))}
                    </div>

                    {!visibleAssets.length ? <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="没有找到素材" className="py-20" /> : null}

                    {filteredAssets.length > 0 ? (
                        <div className="flex justify-center pb-4">
                            <Pagination
                                current={page}
                                pageSize={pageSize}
                                total={filteredAssets.length}
                                showSizeChanger
                                pageSizeOptions={[12, 24, 48, 96]}
                                onChange={(nextPage, nextPageSize) => {
                                    setPage(nextPage);
                                    setPageSize(nextPageSize);
                                }}
                            />
                        </div>
                    ) : null}
                </div>
            </main>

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
                    <div className="rounded-xl border border-border bg-surface-2/60 p-4">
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
        </div>
    );
}

function AssetCard({ asset, onOpen, onEdit, onCopy, onDownload, onDelete }: { asset: Asset; onOpen: () => void; onEdit: () => void; onCopy: (asset: Asset) => void; onDownload: (asset: Asset) => void; onDelete: () => void }) {
    const cover = asset.coverUrl || (asset.kind === "image" ? asset.data.dataUrl : "");
    const kindLabel = asset.kind === "image" ? "图片" : asset.kind === "video" ? "视频" : "文本";

    if (cover) {
        return (
            <article
                onClick={onOpen}
                className="group relative aspect-[4/4.3] cursor-pointer overflow-hidden rounded-2xl border border-border/80 bg-surface-2 transition duration-300 hover:-translate-y-0.5 hover:border-primary/45 hover:shadow-[var(--shadow-gallery)]"
            >
                <img src={cover} alt={asset.title} loading="lazy" decoding="async" className="size-full object-cover transition duration-500 group-hover:scale-[1.04]" />

                <div className="absolute inset-x-0 top-0 flex items-center justify-between gap-2 bg-gradient-to-b from-black/55 to-transparent p-3">
                    <span className="rounded-full bg-black/50 px-2.5 py-1 text-[10px] font-medium text-white backdrop-blur-md">{kindLabel}</span>
                    <div className="flex items-center gap-1 opacity-0 transition group-hover:opacity-100" onClick={(event) => event.stopPropagation()}>
                        {asset.kind !== "video" ? (
                            <Tooltip title="编辑">
                                <button type="button" onClick={onEdit} className="flex size-7 cursor-pointer items-center justify-center rounded-full bg-black/60 text-white backdrop-blur-md transition hover:bg-primary" aria-label="编辑">
                                    <PencilLine className="size-3.5" />
                                </button>
                            </Tooltip>
                        ) : null}
                        {asset.kind === "text" ? (
                            <Tooltip title="复制文本">
                                <button type="button" onClick={() => void onCopy(asset)} className="flex size-7 cursor-pointer items-center justify-center rounded-full bg-black/60 text-white backdrop-blur-md transition hover:bg-primary" aria-label="复制">
                                    <Copy className="size-3.5" />
                                </button>
                            </Tooltip>
                        ) : (
                            <Tooltip title="下载">
                                <button type="button" onClick={() => onDownload(asset)} className="flex size-7 cursor-pointer items-center justify-center rounded-full bg-black/60 text-white backdrop-blur-md transition hover:bg-primary" aria-label="下载">
                                    <Download className="size-3.5" />
                                </button>
                            </Tooltip>
                        )}
                        <Tooltip title="删除">
                            <button type="button" onClick={onDelete} className="flex size-7 cursor-pointer items-center justify-center rounded-full bg-black/60 text-white backdrop-blur-md transition hover:bg-destructive" aria-label="删除">
                                <Trash2 className="size-3.5" />
                            </button>
                        </Tooltip>
                    </div>
                </div>

                <div className="pointer-events-none absolute inset-x-0 bottom-0 bg-gradient-to-t from-black/90 via-black/55 to-transparent px-3.5 pb-3.5 pt-12 text-white">
                    <h2 className="line-clamp-1 text-sm font-semibold text-white">{asset.title}</h2>
                    <p className="mt-0.5 truncate font-mono text-[11px] text-white/70">{asset.source || assetSummary(asset)}</p>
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
                        {asset.kind === "video" ? <VideoIcon className="size-3" /> : <FileText className="size-3" />}
                        <span>{kindLabel}</span>
                    </span>
                    <span className="truncate text-[11px] text-muted-foreground">{asset.source || "未标注来源"}</span>
                </div>
                <h2 className="mt-3 line-clamp-1 text-sm font-semibold text-foreground">{asset.title}</h2>
                <p className="mt-2 line-clamp-5 text-xs leading-5 text-muted-foreground">{assetSummary(asset)}</p>
            </div>

            <div className="mt-3 flex items-center justify-between gap-2 border-t border-border/60 pt-3" onClick={(event) => event.stopPropagation()}>
                <div className="flex min-w-0 gap-1 overflow-hidden">
                    {(asset.tags || []).slice(0, 2).map((tag) => (
                        <span key={tag} className="truncate rounded-full border border-border bg-background/70 px-2 py-0.5 text-[10px] text-muted-foreground">
                            {tag}
                        </span>
                    ))}
                </div>
                <div className="flex shrink-0 items-center gap-1">
                    {asset.kind !== "video" ? (
                        <Tooltip title="编辑">
                            <button
                                type="button"
                                onClick={onEdit}
                                className="flex size-7 cursor-pointer items-center justify-center rounded-full border border-border bg-surface-2/80 text-muted-foreground transition hover:border-primary/45 hover:text-primary"
                                aria-label="编辑"
                            >
                                <PencilLine className="size-3.5" />
                            </button>
                        </Tooltip>
                    ) : null}
                    {asset.kind === "text" ? (
                        <Tooltip title="复制文本">
                            <button
                                type="button"
                                onClick={() => void onCopy(asset)}
                                className="flex size-7 cursor-pointer items-center justify-center rounded-full border border-border bg-surface-2/80 text-muted-foreground transition hover:border-primary/45 hover:text-primary"
                                aria-label="复制"
                            >
                                <Copy className="size-3.5" />
                            </button>
                        </Tooltip>
                    ) : (
                        <Tooltip title="下载">
                            <button
                                type="button"
                                onClick={() => onDownload(asset)}
                                className="flex size-7 cursor-pointer items-center justify-center rounded-full border border-border bg-surface-2/80 text-muted-foreground transition hover:border-primary/45 hover:text-primary"
                                aria-label="下载"
                            >
                                <Download className="size-3.5" />
                            </button>
                        </Tooltip>
                    )}
                    <Tooltip title="删除">
                        <button
                            type="button"
                            onClick={onDelete}
                            className="flex size-7 cursor-pointer items-center justify-center rounded-full border border-border bg-surface-2/80 text-muted-foreground transition hover:border-destructive/50 hover:text-destructive"
                            aria-label="删除"
                        >
                            <Trash2 className="size-3.5" />
                        </button>
                    </Tooltip>
                </div>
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
                        <Image src={cover} alt={asset.title} className="rounded-xl" />
                    ) : (
                        <div className="rounded-xl border border-border bg-surface-2/70 p-5 text-sm leading-6 text-muted-foreground">{asset.kind === "text" ? asset.data.content : "暂无封面"}</div>
                    )}
                    <div>
                        <Typography.Title level={4} className="!mb-2">
                            {asset.title}
                        </Typography.Title>
                        <Space size={[4, 4]} wrap>
                            <Tag>{asset.kind === "image" ? "图片" : asset.kind === "video" ? "视频" : "文本"}</Tag>
                            {(asset.tags || []).map((tag) => (
                                <Tag key={tag}>{tag}</Tag>
                            ))}
                        </Space>
                    </div>
                    <div className="rounded-xl border border-border bg-card p-4">
                        <Typography.Text type="secondary" className="block text-xs">
                            内容
                        </Typography.Text>
                        {asset.kind === "text" ? (
                            <Typography.Paragraph className="mt-2 whitespace-pre-wrap">{asset.data.content}</Typography.Paragraph>
                        ) : asset.kind === "video" ? (
                            <video src={asset.data.url} controls className="mt-2 aspect-video w-full rounded-lg bg-black" />
                        ) : (
                            <Typography.Text className="mt-2 block">
                                {asset.data.width}x{asset.data.height} · {formatBytes(asset.data.bytes)} · {asset.data.mimeType}
                            </Typography.Text>
                        )}
                    </div>
                    {asset.note ? (
                        <div>
                            <Typography.Text type="secondary">备注</Typography.Text>
                            <Typography.Paragraph className="mt-1">{asset.note}</Typography.Paragraph>
                        </div>
                    ) : null}
                    <Space>
                        {asset.kind === "text" ? (
                            <Button type="primary" icon={<Copy className="size-4" />} onClick={() => onCopy(asset)}>
                                复制文本
                            </Button>
                        ) : null}
                        {asset.kind === "image" || asset.kind === "video" ? (
                            <Button type="primary" icon={<Download className="size-4" />} onClick={() => onDownload(asset)}>
                                {asset.kind === "video" ? "下载视频" : "下载图片"}
                            </Button>
                        ) : null}
                    </Space>
                </div>
            ) : null}
        </Drawer>
    );
}

function assetSummary(asset: Asset) {
    if (asset.kind === "text") return asset.data.content;
    return `${asset.data.width}x${asset.data.height} · ${formatBytes(asset.data.bytes)} · ${asset.data.mimeType}`;
}

function assetSearchText(asset: Asset) {
    return [asset.title, asset.source || "", asset.note || "", (asset.tags || []).join(" "), asset.kind === "text" ? asset.data.content : asset.data.mimeType].join(" ").toLowerCase();
}
