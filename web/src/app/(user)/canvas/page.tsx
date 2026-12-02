"use client";

import { useRef } from "react";
import { useRouter } from "next/navigation";
import { App, Button } from "antd";
import { Download, FileUp, Plus } from "lucide-react";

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
        <main className="thin-scrollbar h-full overflow-auto bg-background text-foreground">
            <div className="mx-auto flex w-full max-w-[1440px] flex-col gap-10 px-5 py-9 sm:px-8 lg:px-10 lg:py-12">
                <header className="flex flex-col justify-between gap-6 border-b border-border pb-7 md:flex-row md:items-end">
                    <div>
                        <p className="flex items-center gap-2 font-mono text-[11px] uppercase tracking-[0.22em] text-primary">
                            <span className="size-1.5 rounded-full bg-primary" />
                            <span>INFINITE CANVAS · 创作空间</span>
                        </p>
                        <h1 className="mt-3 font-serif text-3xl font-medium tracking-[-0.025em] sm:text-[42px] sm:leading-[1.14]">每个想法，都有自己的画布。</h1>
                        <p className="mt-3 max-w-xl text-sm leading-6 text-muted-foreground">按项目整理参考图、提示词、生成过程与最终成片。</p>
                    </div>
                    <div className="flex flex-wrap items-center gap-2">
                        {selectedIds.length ? (
                            <>
                                <Button
                                    disabled={!hydrated}
                                    icon={<Download className="size-4" />}
                                    onClick={() =>
                                        void exportCanvasProjects(
                                            projects.filter((project) => selectedIds.includes(project.id)),
                                            `我的画布-${selectedIds.length}个项目`,
                                        )
                                    }
                                >
                                    导出选中
                                </Button>
                                <Button disabled={!hydrated} onClick={() => setDeleteIds(selectedIds)}>
                                    删除选中
                                </Button>
                            </>
                        ) : null}
                        {projects.length ? (
                            <Button disabled={!hydrated} type="text" className="text-muted-foreground" onClick={() => setDeleteIds(projects.map((project) => project.id))}>
                                删除全部
                            </Button>
                        ) : null}
                        <Button disabled={!hydrated} type="text" icon={<FileUp className="size-4" />} onClick={() => inputRef.current?.click()}>
                            导入画布
                        </Button>
                        <Button disabled={!hydrated} type="primary" icon={<Plus className="size-4" />} onClick={() => createAndEnter()}>
                            新建画布
                        </Button>
                    </div>
                </header>

                {!hydrated ? (
                    <section className="flex min-h-[360px] items-center justify-center border-y border-border text-sm text-muted-foreground">正在加载画布...</section>
                ) : projects.length ? (
                    <section>
                        <div className="mb-5 flex items-baseline justify-between gap-3">
                            <h2 className="font-serif text-2xl font-medium tracking-[-0.02em]">我的项目</h2>
                            <span className="font-mono text-xs tabular-nums text-muted-foreground">{projects.length} 个画布</span>
                        </div>
                        <div className="grid items-start gap-5 sm:grid-cols-2 xl:grid-cols-3">
                            {projects.map((project, index) => (
                                <CanvasProjectCard key={project.id} project={project} featured={index === 0} />
                            ))}
                        </div>
                    </section>
                ) : (
                    <section className="flex min-h-[360px] flex-col items-center justify-center rounded-xl border border-dashed border-border bg-card p-8 text-center">
                        <h2 className="text-xl font-medium">还没有画布</h2>
                        <p className="mt-3 text-sm text-muted-foreground">为每个创作项目建一张画布，参考图、生成过程和作品都放在一起。</p>
                        <Button type="primary" className="mt-6" icon={<Plus className="size-4" />} onClick={() => createAndEnter()}>
                            新建画布
                        </Button>
                    </section>
                )}
            </div>

            <input ref={inputRef} type="file" accept="application/zip,.zip" className="hidden" onChange={(event) => void importCanvas(event.target.files?.[0])} />
            <CanvasDeleteProjectsDialog />
        </main>
    );
}
