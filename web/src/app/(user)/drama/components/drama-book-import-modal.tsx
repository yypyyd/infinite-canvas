"use client";

import { useEffect, useRef, useState } from "react";
import { App, Button, Input, InputNumber, Modal, Segmented, Switch, Tag } from "antd";
import { BookOpen, CheckCircle2, FileSpreadsheet, FileText, Link2, Sparkles, Upload } from "lucide-react";

import { commitDramaBookImport, previewDramaBookImport, type DramaBookImportPlan, type DramaProjectDetail, type DramaStylePreset } from "@/services/api/drama";
import { useEffectiveConfig } from "@/stores/use-config-store";

type DramaBookImportModalProps = {
    open: boolean;
    presets: DramaStylePreset[];
    projectId?: string;
    hasExistingVolumes?: boolean;
    onCancel: () => void;
    onImported: (detail: DramaProjectDetail) => void;
};

function formatWordCount(n: number): string {
    if (n >= 10000) return `${(n / 10000).toFixed(1)} 万字`;
    return `${n.toLocaleString()} 字`;
}

function sourceTypeLabel(t: string): string {
    switch (t) {
        case "google_sheet":
            return "Google 表格";
        case "xlsx":
            return "Excel 工作簿";
        case "csv":
            return "CSV 表格";
        case "epub":
            return "EPUB 电子书";
        case "docx":
            return "Word 文档";
        case "md":
            return "Markdown";
        default:
            return "TXT 小说";
    }
}

export function DramaBookImportModal({ open, presets, projectId, hasExistingVolumes, onCancel, onImported }: DramaBookImportModalProps) {
    const { message } = App.useApp();
    const config = useEffectiveConfig();
    const fileInputRef = useRef<HTMLInputElement>(null);

    const [sourceMode, setSourceMode] = useState<"file" | "google_sheet">("file");
    const [selectedFile, setSelectedFile] = useState<File | null>(null);
    const [sourceUrl, setSourceUrl] = useState("");
    const [chaptersPerVol, setChaptersPerVol] = useState(10);
    const [parsing, setParsing] = useState(false);
    const [committing, setCommitting] = useState(false);

    const [plan, setPlan] = useState<DramaBookImportPlan | null>(null);
    const [bookTitle, setBookTitle] = useState("");
    const [worldSummary, setWorldSummary] = useState("");
    const [aspectRatio, setAspectRatio] = useState("9:16");
    const [styleKey, setStyleKey] = useState("guoman");
    const [importAssets, setImportAssets] = useState(true);
    const [replaceExisting, setReplaceExisting] = useState(false);

    useEffect(() => {
        if (!open) {
            setPlan(null);
            setSelectedFile(null);
            setSourceUrl("");
            setParsing(false);
            setCommitting(false);
        } else if (presets[0]) {
            setStyleKey((prev) => prev || presets[0].key);
        }
    }, [open, presets]);

    const handlePreview = async () => {
        if (sourceMode === "file" && !selectedFile) {
            message.warning("请先选择电子书或表格文件");
            return;
        }
        if (sourceMode === "google_sheet" && !sourceUrl.trim()) {
            message.warning("请粘贴公开的 Google 表格链接");
            return;
        }
        setParsing(true);
        try {
            const res = await previewDramaBookImport({
                file: sourceMode === "file" ? selectedFile || undefined : undefined,
                sourceUrl: sourceMode === "google_sheet" ? sourceUrl.trim() : undefined,
                projectId,
                chaptersPerVolume: chaptersPerVol,
            });
            setPlan(res);
            setBookTitle(res.title || "导入小说");
            setWorldSummary(res.worldSummary || "");
            setImportAssets(res.assets.length > 0);
            setReplaceExisting(false);
            message.success(`解析完成：共识别 ${res.volumes.length} 卷、${res.totalChapters} 章`);
        } catch (error) {
            message.error(error instanceof Error ? error.message : "文件解析失败");
        } finally {
            setParsing(false);
        }
    };

    const handleCommit = async () => {
        if (!plan) return;
        setCommitting(true);
        try {
            const selectedPreset = presets.find((p) => p.key === styleKey);
            const detail = await commitDramaBookImport({
                previewId: plan.previewId,
                projectId,
                title: bookTitle.trim() || plan.title,
                aspectRatio,
                resolution: "720p",
                styleKey,
                stylePrompt: selectedPreset?.stylePrompt,
                voiceMode: "native",
                textModel: config.textModel || "",
                imageModel: config.imageModel || config.model || "",
                videoModel: config.videoModel || "",
                audioModel: config.audioModel || "",
                worldSummary: worldSummary.trim(),
                replaceExisting,
                importAssets,
            });
            message.success(`原著已导入（${detail.volumes.length} 卷），现在可以选中第 1 卷启动 AI 短剧分集！`);
            onImported(detail);
        } catch (error) {
            message.error(error instanceof Error ? error.message : "确认导入失败");
        } finally {
            setCommitting(false);
        }
    };

    return (
        <Modal
            open={open}
            onCancel={onCancel}
            width={780}
            centered
            footer={
                plan ? (
                    <div className="flex items-center justify-between gap-2">
                        <Button onClick={() => setPlan(null)} disabled={committing}>
                            返回重新选择
                        </Button>
                        <div className="flex items-center gap-2">
                            <Button onClick={onCancel} disabled={committing}>
                                取消
                            </Button>
                            <Button type="primary" icon={<CheckCircle2 className="size-3.5" />} loading={committing} onClick={() => void handleCommit()}>
                                {projectId ? "确认导入本剧目" : "确认导入并创建短剧"}
                            </Button>
                        </div>
                    </div>
                ) : (
                    <div className="flex justify-end gap-2">
                        <Button onClick={onCancel} disabled={parsing}>
                            取消
                        </Button>
                        <Button type="primary" icon={<Sparkles className="size-3.5" />} loading={parsing} onClick={() => void handlePreview()}>
                            开始解析并体检预览
                        </Button>
                    </div>
                )
            }
            title={
                <div className="flex items-center gap-2">
                    <BookOpen className="size-4 text-primary" />
                    <span>{projectId ? "导入小说原著 / 策划工作簿" : "从小说电子书 / 表格创建连载漫剧"}</span>
                </div>
            }
        >
            {!plan ? (
                <div className="flex flex-col gap-4 pt-2">
                    <Segmented
                        block
                        value={sourceMode}
                        onChange={(v) => setSourceMode(v as "file" | "google_sheet")}
                        options={[
                            {
                                label: (
                                    <span className="inline-flex items-center gap-1.5">
                                        <FileText className="size-3.5" />
                                        <span>上传电子书 / 表格文件</span>
                                    </span>
                                ),
                                value: "file",
                            },
                            {
                                label: (
                                    <span className="inline-flex items-center gap-1.5">
                                        <Link2 className="size-3.5" />
                                        <span>公开 Google 表格链接</span>
                                    </span>
                                ),
                                value: "google_sheet",
                            },
                        ]}
                    />

                    {sourceMode === "file" ? (
                        <div className="flex flex-col gap-2">
                            <input
                                ref={fileInputRef}
                                type="file"
                                accept=".txt,.md,.markdown,.epub,.docx,.xlsx,.csv"
                                className="hidden"
                                onChange={(e) => {
                                    const f = e.target.files?.[0];
                                    if (f) setSelectedFile(f);
                                    e.target.value = "";
                                }}
                            />
                            <div
                                onClick={() => fileInputRef.current?.click()}
                                onDragOver={(e) => e.preventDefault()}
                                onDrop={(e) => {
                                    e.preventDefault();
                                    const f = e.dataTransfer.files?.[0];
                                    if (f) setSelectedFile(f);
                                }}
                                className="flex cursor-pointer flex-col items-center justify-center gap-2 rounded-2xl border border-dashed border-border bg-muted/20 px-6 py-9 text-center transition hover:border-primary/60 hover:bg-primary/5"
                            >
                                <div className="flex size-11 items-center justify-center rounded-xl bg-primary/12 text-primary">
                                    {selectedFile?.name.endsWith(".xlsx") || selectedFile?.name.endsWith(".csv") ? <FileSpreadsheet className="size-5" /> : <Upload className="size-5" />}
                                </div>
                                {selectedFile ? (
                                    <>
                                        <span className="text-sm font-semibold text-foreground">{selectedFile.name}</span>
                                        <span className="text-xs text-muted-foreground">{(selectedFile.size / 1024).toFixed(1)} KB · 点击或拖拽更换文件</span>
                                    </>
                                ) : (
                                    <>
                                        <span className="text-sm font-medium text-foreground">点击选择或拖拽电子书 / 策划表格到此处</span>
                                        <span className="text-xs text-muted-foreground">支持 TXT（自动识别 UTF-8 / GBK）、EPUB、DOCX、Markdown、Excel (.xlsx) 与 CSV（最大 20 MB）</span>
                                    </>
                                )}
                            </div>
                        </div>
                    ) : (
                        <div className="flex flex-col gap-2">
                            <span className="text-xs font-medium text-muted-foreground">Google 表格链接（支持整本多 Sheet 自动识别世界观、分卷、人物设定、名场面与正文章节）</span>
                            <Input size="large" value={sourceUrl} onChange={(e) => setSourceUrl(e.target.value)} placeholder="https://docs.google.com/spreadsheets/d/..." />
                            <span className="text-[11px] leading-relaxed text-muted-foreground">提示：请在 Google 表格右上角点「共享」设为「知道链接的任何人均可查看」；如果是私密表格，可在表格点「文件 → 下载 → .xlsx」后切到左侧上传。</span>
                        </div>
                    )}

                    <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-border bg-muted/20 px-3.5 py-2.5">
                        <div className="flex flex-col gap-0.5">
                            <span className="text-xs font-medium text-foreground">无卷标题时自动分卷粒度</span>
                            <span className="text-[11px] text-muted-foreground">原书自带卷纲/卷标时优先保留原分卷，无卷标时按此章数自动归卷</span>
                        </div>
                        <div className="flex items-center gap-2">
                            <InputNumber size="small" min={3} max={30} value={chaptersPerVol} onChange={(v) => setChaptersPerVol(Number(v) || 10)} className="!w-20" />
                            <span className="text-xs text-muted-foreground">章 / 卷</span>
                        </div>
                    </div>
                </div>
            ) : (
                <div className="thin-scrollbar flex max-h-[68vh] flex-col gap-4 overflow-y-auto pr-1 pt-2">
                    {/* Summary Metrics Strip */}
                    <div className="flex flex-wrap items-center gap-2 rounded-xl border border-primary/25 bg-primary/5 px-3.5 py-2.5">
                        <Tag color="blue" className="!mr-0">
                            {sourceTypeLabel(plan.sourceType)}
                        </Tag>
                        <Tag color="purple" className="!mr-0">
                            {plan.volumes.length} 卷
                        </Tag>
                        <Tag color="cyan" className="!mr-0">
                            {plan.totalChapters} 章正文
                        </Tag>
                        <Tag color="green" className="!mr-0">
                            共 {formatWordCount(plan.totalWords)}
                        </Tag>
                        {plan.assets.length > 0 ? (
                            <Tag color="gold" className="!mr-0">
                                识别 {plan.assets.length} 个设定
                            </Tag>
                        ) : null}
                        {plan.worldSummary ? (
                            <Tag color="geekblue" className="!mr-0">
                                已提取世界观
                            </Tag>
                        ) : null}
                    </div>

                    {/* New Project Quick Settings */}
                    {!projectId ? (
                        <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
                            <div className="flex flex-col gap-1 sm:col-span-2">
                                <span className="text-xs font-medium text-muted-foreground">剧目名称</span>
                                <Input value={bookTitle} onChange={(e) => setBookTitle(e.target.value)} maxLength={80} />
                            </div>
                            <div className="flex flex-col gap-1">
                                <span className="text-xs font-medium text-muted-foreground">成片画幅</span>
                                <Segmented
                                    block
                                    value={aspectRatio}
                                    onChange={(v) => setAspectRatio(String(v))}
                                    options={[
                                        { label: "9:16 竖屏", value: "9:16" },
                                        { label: "16:9 横屏", value: "16:9" },
                                    ]}
                                />
                            </div>
                            <div className="flex flex-col gap-1.5 sm:col-span-3">
                                <span className="text-xs font-medium text-muted-foreground">全剧画风预设</span>
                                <div className="flex flex-wrap gap-1.5">
                                    {presets.map((p) => {
                                        const active = p.key === styleKey;
                                        return (
                                            <button
                                                key={p.key}
                                                type="button"
                                                onClick={() => setStyleKey(p.key)}
                                                className={`cursor-pointer rounded-lg border px-2.5 py-1 transition ${active ? "border-primary bg-primary/15 text-primary" : "border-border bg-card text-muted-foreground hover:text-foreground"}`}
                                            >
                                                <span className="text-xs font-medium leading-none">{p.name}</span>
                                            </button>
                                        );
                                    })}
                                </div>
                            </div>
                        </div>
                    ) : null}

                    {/* Toggle Options */}
                    <div className="flex flex-wrap items-center gap-5 rounded-xl border border-border bg-muted/20 px-3.5 py-2.5">
                        {plan.assets.length > 0 ? (
                            <div className="flex items-center gap-2">
                                <Switch size="small" checked={importAssets} onChange={setImportAssets} />
                                <span className="text-xs text-foreground">导入识别出的 {plan.assets.length} 个核心设定（已自动去重）</span>
                            </div>
                        ) : null}
                        {projectId && hasExistingVolumes ? (
                            <div className="flex items-center gap-2">
                                <Switch size="small" checked={replaceExisting} onChange={setReplaceExisting} />
                                <span className="text-xs text-foreground">替换当前剧目已有原著分卷（不删已拍好的分集）</span>
                            </div>
                        ) : null}
                    </div>

                    {/* Auto-cleanup / Dedup Warnings */}
                    {plan.warnings && plan.warnings.length > 0 ? (
                        <div className="flex flex-col gap-1 rounded-xl border border-amber-500/40 bg-amber-500/10 px-3.5 py-2 text-xs text-foreground">
                            {plan.warnings.map((w, idx) => (
                                <span key={idx}>• {w}</span>
                            ))}
                        </div>
                    ) : null}

                    {/* Extracted Assets Preview */}
                    {plan.assets.length > 0 && importAssets ? (
                        <div className="flex flex-col gap-1.5">
                            <span className="text-xs font-medium text-muted-foreground">识别到的核心设定（导入后可一键批量定妆）</span>
                            <div className="flex flex-wrap gap-1.5">
                                {plan.assets.map((a, idx) => (
                                    <Tag key={`${a.name}-${idx}`} color={a.kind === "scene" ? "cyan" : a.kind === "prop" ? "orange" : "purple"} className="!mr-0">
                                        {a.name}
                                    </Tag>
                                ))}
                            </div>
                        </div>
                    ) : null}

                    {/* World Summary Preview */}
                    {worldSummary ? (
                        <div className="flex flex-col gap-1">
                            <span className="text-xs font-medium text-muted-foreground">识别到的全剧世界观与势力设定（可微调）</span>
                            <Input.TextArea rows={3} value={worldSummary} onChange={(e) => setWorldSummary(e.target.value)} />
                        </div>
                    ) : null}

                    {/* Volumes & Chapters Preview */}
                    <div className="flex flex-col gap-2">
                        <span className="text-xs font-medium text-muted-foreground">识别出的分卷目录（导入后逐卷点「AI 短剧分集」按爽剧节奏重新合并/切分）</span>
                        <div className="flex flex-col gap-2">
                            {plan.volumes.map((v) => (
                                <div key={v.volumeNo} className="flex flex-col gap-1.5 rounded-xl border border-border bg-card p-3">
                                    <div className="flex flex-wrap items-center justify-between gap-2">
                                        <span className="text-xs font-semibold text-foreground">{v.title}</span>
                                        <div className="flex items-center gap-1.5">
                                            <Tag className="!mr-0">{v.chapters.length} 章</Tag>
                                            <Tag className="!mr-0">{formatWordCount(v.wordCount)}</Tag>
                                            {v.highlights ? (
                                                <Tag color="gold" className="!mr-0">
                                                    含名场面参考
                                                </Tag>
                                            ) : null}
                                        </div>
                                    </div>
                                    {v.outline ? <p className="m-0 line-clamp-2 text-[11px] leading-relaxed text-muted-foreground">{v.outline}</p> : null}
                                    {v.chapters.length > 0 ? (
                                        <div className="flex flex-wrap gap-1 pt-0.5">
                                            {v.chapters.slice(0, 8).map((ch) => (
                                                <span key={ch.chapterNo} className="rounded bg-muted/60 px-1.5 py-0.5 text-[11px] text-muted-foreground">
                                                    {ch.title}（{ch.wordCount}字）
                                                </span>
                                            ))}
                                            {v.chapters.length > 8 ? <span className="rounded bg-muted/40 px-1.5 py-0.5 text-[11px] text-muted-foreground">…等 {v.chapters.length} 章</span> : null}
                                        </div>
                                    ) : (
                                        <span className="text-[11px] text-muted-foreground">本卷暂未录入正文章节（仅保留卷纲，后续补章后可再次导入）</span>
                                    )}
                                </div>
                            ))}
                        </div>
                    </div>
                </div>
            )}
        </Modal>
    );
}
