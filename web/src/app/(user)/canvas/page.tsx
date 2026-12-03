"use client";

import { useMemo, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { App } from "antd";
import { Download, FileUp, Plus, Search, Trash2, Workflow, X } from "lucide-react";

import { readZip } from "@/lib/zip";
import { setMediaBlob } from "@/services/file-storage";
import { setImageBlob } from "@/services/image-storage";
import { CanvasDeleteProjectsDialog } from "./components/canvas-delete-projects-dialog";
import { CanvasProjectCard } from "./components/canvas-project-card";
import type { CanvasExportFile } from "./export-types";
import { useCanvasStore } from "./stores/use-canvas-store";
import { useCanvasUiStore } from "./stores/use-canvas-ui-store";
import { exportCanvasProjects } from "./utils/canvas-export";

export default function CanvasPage() {
    const { message } = App.useApp();
    const router = useRouter();
    const inputRef = useRef<HTMLInputElement>(null);
    const hydrated = useCanvasStore((state) => state.hydrated);
    const projects = useCanvasStore((state) => state.projects);
    const createProject = useCanvasStore((state) => state.createProject);
    const importProject = useCanvasStore((state) => state.importProject);
    const selectedIds = useCanvasUiStore((state) => state.selectedProjectIds);
    const setDeleteIds = useCanvasUiStore((state) => state.setDeleteProjectIds);
    const removeSelectedIds = useCanvasUiStore((state) => state.removeSelectedProjectIds);
    const [keyword, setKeyword] = useState("");

    const totalNodes = useMemo(() => projects.reduce((sum, project) => sum + project.nodes.length, 0), [projects]);
    const filteredProjects = useMemo(() => {
        const query = keyword.trim().toLowerCase();
        if (!query) return projects;
        return projects.filter((project) => project.title.toLowerCase().includes(query));
    }, [keyword, projects]);

    const enterProject = (id: string) => {
        router.push(`/canvas/${id}`);
    };
    const createAndEnter = (title = `画布项目 ${projects.length + 1}`) => enterProject(createProject(title));
    const importCanvas = async (file?: File) => {
        if (!file) return;
        try {
            const zip = await readZip(file);
            const projectFile = zip.get("projects.json");
            if (!projectFile) throw new Error("missing projects.json");
            const data = JSON.parse(await projectFile.text()) as CanvasExportFile;
            await Promise.all(
                data.projects.flatMap((project) =>
                    project.files.map(async (item) => {
                        const blob = zip.get(item.path);
                        if (!blob) return;
                        const typedBlob = blob.type ? blob : blob.slice(0, blob.size, item.mimeType);
                        await (item.storageKey.startsWith("image:") ? setImageBlob(item.storageKey, typedBlob) : setMediaBlob(item.storageKey, typedBlob));
                    }),
                ),
            );
            data.projects.forEach((item) => importProject(item.project));
            message.success(`已导入 ${data.projects.length} 个画布`);
        } catch {
            message.error("导入失败，请选择有效的画布压缩包");
        } finally {
            if (inputRef.current) inputRef.current.value = "";
        }
    };

    return (
        <main className="thin-scrollbar relative h-full overflow-y-auto bg-background text-foreground">
            <div className="pointer-events-none absolute inset-x-0 top-0 h-72 bg-[radial-gradient(ellipse_60%_50%_at_25%_-10%,rgba(139,92,246,0.12),transparent_70%)] dark:bg-[radial-gradient(ellipse_60%_50%_at_25%_-10%,rgba(192,132,252,0.11),transparent_70%)]" />

            <div className="relative mx-auto w-full max-w-[1680px] px-5 pb-24 pt-7 sm:px-8">
                {/* 顶部工作室抬眉与操作栏 */}
                <header className="flex flex-col gap-5 pb-6 lg:flex-row lg:items-end lg:justify-between">
                    <div className="min-w-0">
                        <div className="inline-flex items-center gap-2 font-mono text-[11px] uppercase tracking-[0.16em] text-primary">
                            <Workflow className="size-3.5" />
                            <span>SPATIAL WORKSPACE</span>
                            <span className="text-border-strong">·</span>
                            <span className="tabular-nums text-muted-foreground">
                                {projects.length} 项目 / {totalNodes} 节点
                            </span>
                        </div>
                        <h1 className="mt-2.5 text-2xl font-bold tracking-[-0.035em] text-foreground sm:text-[32px] sm:leading-none">无限画布</h1>
                        <p className="mt-2 max-w-xl text-[13.5px] leading-6 text-muted-foreground">节点式串联参考图、提示词、AI 生图与视频流程，在自由画布里探索多维视觉方案。</p>
                    </div>

                    <div className="flex flex-wrap items-center gap-2.5">
                        {projects.length > 0 ? (
                            <div className="relative flex h-9 w-full items-center rounded-full border border-border/80 bg-card/85 px-3.5 transition focus-within:border-primary/50 sm:w-60">
                                <Search className="size-3.5 shrink-0 text-muted-foreground" />
                                <input
                                    type="text"
                                    value={keyword}
                                    onChange={(event) => setKeyword(event.target.value)}
                                    placeholder="搜索画布名称..."
                                    className="min-w-0 flex-1 bg-transparent px-2 text-xs text-foreground outline-none placeholder:text-muted-foreground"
                                />
                                {keyword ? (
                                    <button type="button" onClick={() => setKeyword("")} className="inline-flex size-4 cursor-pointer items-center justify-center rounded-full text-muted-foreground transition hover:text-foreground" aria-label="清除搜索">
                                        <X className="size-3" />
                                    </button>
                                ) : null}
                            </div>
                        ) : null}

                        <button
                            type="button"
                            disabled={!hydrated}
                            onClick={() => inputRef.current?.click()}
                            className="inline-flex h-9 cursor-pointer items-center gap-1.5 rounded-full border border-border/85 bg-card/85 px-4 text-foreground transition hover:border-primary/45 hover:bg-surface-2/80 disabled:cursor-not-allowed disabled:opacity-45"
                        >
                            <FileUp className="size-3.5 text-muted-foreground" />
                            <span className="text-xs font-medium leading-none">导入画布</span>
                        </button>

                        {projects.length > 0 ? (
                            <button
                                type="button"
                                disabled={!hydrated}
                                onClick={() => setDeleteIds(projects.map((project) => project.id))}
                                className="inline-flex h-9 cursor-pointer items-center gap-1.5 rounded-full border border-border/70 bg-transparent px-3.5 text-muted-foreground transition hover:border-destructive/40 hover:text-destructive disabled:cursor-not-allowed disabled:opacity-45"
                                title="删除全部画布"
                            >
                                <Trash2 className="size-3.5" />
                                <span className="text-xs font-medium leading-none">清空</span>
                            </button>
                        ) : null}

                        <button
                            type="button"
                            disabled={!hydrated}
                            onClick={() => createAndEnter()}
                            className="studio-gradient-btn inline-flex h-9 cursor-pointer items-center gap-1.5 rounded-full px-5 transition disabled:cursor-not-allowed disabled:opacity-45"
                        >
                            <Plus className="size-4 text-white" />
                            <span className="text-xs font-semibold leading-none text-white">新建画布</span>
                        </button>
                    </div>
                </header>

                {!hydrated ? (
                    <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3 2xl:grid-cols-4">
                        {Array.from({ length: 4 }, (_, index) => (
                            <div key={index} className="overflow-hidden rounded-[22px] border border-border/70 bg-card/60">
                                <div className="aspect-[16/10] animate-pulse bg-surface-2/70" />
                                <div className="space-y-2 p-4">
                                    <div className="h-4 w-1/2 animate-pulse rounded bg-surface-2" />
                                    <div className="h-3 w-1/3 animate-pulse rounded bg-surface-2/70" />
                                </div>
                            </div>
                        ))}
                    </div>
                ) : projects.length ? (
                    filteredProjects.length ? (
                        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3 2xl:grid-cols-4">
                            {!keyword.trim() ? (
                                <button
                                    type="button"
                                    onClick={() => createAndEnter()}
                                    className="group relative flex min-h-[250px] cursor-pointer flex-col items-center justify-center overflow-hidden rounded-[22px] border border-dashed border-border-strong/90 bg-card/55 p-6 text-center transition duration-300 hover:-translate-y-0.5 hover:border-primary/60 hover:bg-card/90 hover:shadow-[var(--shadow-gallery)]"
                                >
                                    <div
                                        aria-hidden
                                        className="pointer-events-none absolute inset-0 opacity-45 transition duration-500 group-hover:opacity-75"
                                        style={{
                                            backgroundImage: "radial-gradient(circle, currentColor 1px, transparent 1px)",
                                            backgroundSize: "18px 18px",
                                            color: "var(--border-strong)",
                                        }}
                                    />
                                    <span className="relative flex size-12 items-center justify-center rounded-2xl border border-primary/30 bg-accent-soft text-primary shadow-[0_0_28px_rgba(139,92,246,0.22)] transition duration-300 group-hover:scale-110 group-hover:bg-primary group-hover:text-white">
                                        <Plus className="size-5" />
                                    </span>
                                    <span className="relative mt-4 text-sm font-semibold tracking-[-0.01em] text-foreground">新建空白画布</span>
                                    <span className="relative mt-1 text-xs text-muted-foreground">自由拖拽节点，编排图生图与视频链路</span>
                                </button>
                            ) : null}

                            {filteredProjects.map((project, index) => (
                                <CanvasProjectCard key={project.id} project={project} eager={index < 4} />
                            ))}
                        </div>
                    ) : (
                        <section className="flex min-h-[320px] flex-col items-center justify-center rounded-[24px] border border-dashed border-border-strong bg-card/50 p-8 text-center">
                            <p className="text-sm font-medium text-foreground">没有找到包含「{keyword}」的画布项目</p>
                            <button type="button" onClick={() => setKeyword("")} className="mt-4 inline-flex h-8 cursor-pointer items-center rounded-full border border-border bg-card px-4 text-foreground transition hover:border-primary/45">
                                <span className="text-xs font-medium leading-none">清除搜索</span>
                            </button>
                        </section>
                    )
                ) : (
                    <section className="relative flex min-h-[440px] flex-col items-center justify-center overflow-hidden rounded-[26px] border border-border/80 bg-card/65 p-8 text-center">
                        <div
                            aria-hidden
                            className="pointer-events-none absolute inset-0 opacity-45"
                            style={{
                                backgroundImage: "radial-gradient(circle, currentColor 1px, transparent 1px)",
                                backgroundSize: "20px 20px",
                                color: "var(--border-strong)",
                            }}
                        />
                        <div className="pointer-events-none relative mb-6 h-24 w-64">
                            <svg viewBox="0 0 260 96" className="size-full overflow-visible" fill="none">
                                <path d="M72 48 C 118 48, 122 22, 174 22" stroke="#8b5cf6" strokeWidth="1.75" strokeOpacity="0.85" />
                                <path d="M72 48 C 118 48, 122 74, 174 74" stroke="#a78bfa" strokeWidth="1.75" strokeOpacity="0.7" />
                                <rect x="16" y="24" width="56" height="48" rx="12" className="fill-card stroke-primary/60" strokeWidth="1.5" />
                                <rect x="174" y="6" width="64" height="32" rx="10" className="fill-card stroke-border-strong" strokeWidth="1.25" />
                                <rect x="174" y="58" width="64" height="32" rx="10" className="fill-card stroke-border-strong" strokeWidth="1.25" />
                                <circle cx="72" cy="48" r="3.5" fill="#c084fc" />
                                <circle cx="174" cy="22" r="3" fill="#8b5cf6" />
                                <circle cx="174" cy="74" r="3" fill="#a78bfa" />
                            </svg>
                        </div>
                        <h2 className="relative text-xl font-bold tracking-[-0.025em] text-foreground">开启你的第一张无限画布</h2>
                        <p className="relative mt-2 max-w-md text-sm leading-6 text-muted-foreground">把参考图、分镜提示词、AI 生图与视频节点放在同一空间自由连线，创作过程一目了然。</p>
                        <div className="relative mt-6 flex flex-wrap items-center justify-center gap-3">
                            <button type="button" onClick={() => createAndEnter()} className="studio-gradient-btn inline-flex h-10 cursor-pointer items-center gap-2 rounded-full px-6 transition">
                                <Plus className="size-4 text-white" />
                                <span className="text-sm font-semibold leading-none text-white">新建第一个画布</span>
                            </button>
                            <button
                                type="button"
                                onClick={() => inputRef.current?.click()}
                                className="inline-flex h-10 cursor-pointer items-center gap-2 rounded-full border border-border-strong bg-card/90 px-5 text-foreground transition hover:border-primary/45"
                            >
                                <FileUp className="size-4 text-muted-foreground" />
                                <span className="text-sm font-medium leading-none">导入本地画布</span>
                            </button>
                        </div>
                    </section>
                )}
            </div>

            {/* 底部悬浮批量操作舱 */}
            {selectedIds.length > 0 ? (
                <div className="studio-glass fixed bottom-6 left-1/2 z-30 flex -translate-x-1/2 items-center gap-2 rounded-full border border-border-strong/70 px-3 py-2">
                    <span className="px-2.5 font-mono text-xs font-medium tabular-nums text-foreground">已选 {selectedIds.length} 项</span>
                    <span className="h-4 w-px bg-border" />
                    <button
                        type="button"
                        disabled={!hydrated}
                        onClick={() =>
                            void exportCanvasProjects(
                                projects.filter((project) => selectedIds.includes(project.id)),
                                `我的画布-${selectedIds.length}个项目`,
                            )
                        }
                        className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-full bg-surface-2 px-3.5 text-foreground transition hover:bg-primary hover:text-white"
                    >
                        <Download className="size-3.5" />
                        <span className="text-xs font-medium leading-none">导出</span>
                    </button>
                    <button
                        type="button"
                        disabled={!hydrated}
                        onClick={() => setDeleteIds(selectedIds)}
                        className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-full bg-destructive/12 px-3.5 text-destructive transition hover:bg-destructive hover:text-white"
                    >
                        <Trash2 className="size-3.5" />
                        <span className="text-xs font-medium leading-none">删除</span>
                    </button>
                    <button
                        type="button"
                        onClick={() => removeSelectedIds(selectedIds)}
                        className="inline-flex size-8 cursor-pointer items-center justify-center rounded-full text-muted-foreground transition hover:bg-muted hover:text-foreground"
                        aria-label="取消选择"
                        title="取消选择"
                    >
                        <X className="size-3.5" />
                    </button>
                </div>
            ) : null}

            <input ref={inputRef} type="file" accept="application/zip,.zip" className="hidden" onChange={(event) => void importCanvas(event.target.files?.[0])} />
            <CanvasDeleteProjectsDialog />
        </main>
    );
}
