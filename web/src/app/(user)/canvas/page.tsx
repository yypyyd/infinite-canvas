"use client";

import { useRef } from "react";
import { useRouter } from "next/navigation";
import { App, Button } from "antd";
import { Download, FileUp, Layers, Plus } from "lucide-react";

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

    const enterProject = (id: string) => {
        router.push(`/canvas/${id}`);
    };
    const createAndEnter = (title = `商品项目 ${projects.length + 1}`) => enterProject(createProject(title));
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
        <main className="thin-scrollbar relative h-full overflow-auto bg-background text-foreground">
            <div className="pointer-events-none absolute inset-x-0 top-0 h-56 bg-[radial-gradient(ellipse_65%_55%_at_50%_-20%,rgba(139,92,246,0.14),transparent_72%)] dark:bg-[radial-gradient(ellipse_65%_55%_at_50%_-20%,rgba(192,132,252,0.14),transparent_72%)]" />

            <header className="sticky top-0 z-20 border-b border-border/70 bg-background/85 px-5 py-4 backdrop-blur-xl sm:px-8">
                <div className="mx-auto flex max-w-[1680px] flex-wrap items-center justify-between gap-4">
                    <div className="flex min-w-0 items-center gap-3">
                        <h1 className="text-xl font-bold tracking-[-0.03em] sm:text-2xl">无限画布</h1>
                        <span className="rounded-full border border-border bg-card px-2.5 py-0.5 font-mono text-xs tabular-nums text-muted-foreground">{projects.length} 个项目</span>
                        <span className="hidden text-xs text-muted-foreground lg:inline">节点式编排参考图、提示词、生图与视频流程</span>
                    </div>
                    <div className="flex flex-wrap items-center gap-2">
                        {selectedIds.length ? (
                            <>
                                <Button
                                    size="small"
                                    disabled={!hydrated}
                                    icon={<Download className="size-3.5" />}
                                    onClick={() =>
                                        void exportCanvasProjects(
                                            projects.filter((project) => selectedIds.includes(project.id)),
                                            `我的画布-${selectedIds.length}个项目`,
                                        )
                                    }
                                >
                                    导出选中 ({selectedIds.length})
                                </Button>
                                <Button size="small" danger disabled={!hydrated} onClick={() => setDeleteIds(selectedIds)}>
                                    删除选中
                                </Button>
                            </>
                        ) : null}
                        {projects.length ? (
                            <Button size="small" disabled={!hydrated} type="text" className="text-muted-foreground" onClick={() => setDeleteIds(projects.map((project) => project.id))}>
                                删除全部
                            </Button>
                        ) : null}
                        <Button size="small" disabled={!hydrated} icon={<FileUp className="size-3.5" />} onClick={() => inputRef.current?.click()}>
                            导入画布
                        </Button>
                        <button
                            type="button"
                            disabled={!hydrated}
                            onClick={() => createAndEnter()}
                            className="studio-gradient-btn inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-full px-4 transition disabled:cursor-not-allowed disabled:opacity-45"
                        >
                            <Plus className="size-3.5" />
                            <span className="text-xs font-semibold leading-none">新建画布</span>
                        </button>
                    </div>
                </div>
            </header>

            <div className="relative mx-auto w-full max-w-[1680px] px-5 py-6 sm:px-8">
                {!hydrated ? (
                    <section className="flex min-h-[360px] items-center justify-center text-sm text-muted-foreground">正在加载画布...</section>
                ) : projects.length ? (
                    <div className="grid items-start gap-4 sm:grid-cols-2 lg:grid-cols-3 2xl:grid-cols-4">
                        {projects.map((project, index) => (
                            <CanvasProjectCard key={project.id} project={project} featured={index === 0 && projects.length > 2} />
                        ))}
                    </div>
                ) : (
                    <section className="flex min-h-[420px] flex-col items-center justify-center rounded-3xl border border-dashed border-border-strong bg-card/60 p-8 text-center">
                        <span className="mb-4 flex size-14 items-center justify-center rounded-2xl border border-primary/25 bg-accent-soft text-primary">
                            <Layers className="size-6" />
                        </span>
                        <h2 className="text-xl font-bold tracking-[-0.02em]">还没有画布项目</h2>
                        <p className="mt-2 max-w-sm text-sm leading-6 text-muted-foreground">为每个创作项目建一张无限画布，参考图、提示词、生成过程和作品一站式编排。</p>
                        <button type="button" onClick={() => createAndEnter()} className="studio-gradient-btn mt-6 inline-flex h-10 cursor-pointer items-center gap-2 rounded-full px-6">
                            <Plus className="size-4" />
                            <span className="text-sm font-semibold leading-none">新建第一个画布</span>
                        </button>
                    </section>
                )}
            </div>

            <input ref={inputRef} type="file" accept="application/zip,.zip" className="hidden" onChange={(event) => void importCanvas(event.target.files?.[0])} />
            <CanvasDeleteProjectsDialog />
        </main>
    );
}
