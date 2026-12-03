"use client";

import { useMemo, useState } from "react";
import { Check, Download, Images, Pencil, Trash2, X } from "lucide-react";
import { useRouter } from "next/navigation";
import { Input, Tooltip } from "antd";

import { workspaceImageUrl } from "@/services/api/workspace";
import { cn } from "@/lib/utils";
import { CanvasNodeType } from "../types";
import { useCanvasStore, type CanvasProject } from "../stores/use-canvas-store";
import { useCanvasUiStore } from "../stores/use-canvas-ui-store";
import { exportCanvasProjects } from "../utils/canvas-export";

function useProjectCovers(project: CanvasProject) {
    return useMemo(
        () =>
            project.nodes
                .filter((node) => node.type === CanvasNodeType.Image && node.metadata?.storageKey)
                .slice(0, 4)
                .map((node) => workspaceImageUrl(node.metadata!.storageKey!, "cover")),
        [project.nodes],
    );
}

// 缩略图变体失败时回退原图一次；原图也失败（文件已过期或被清理）时显示占位底色，避免整格破图图标
function ProjectCoverImage({ url, eager }: { url: string; eager: boolean }) {
    const [src, setSrc] = useState(url);
    const [failed, setFailed] = useState(false);
    if (failed) return <div className="size-full bg-surface-2" aria-hidden />;
    return (
        <img
            src={src}
            alt=""
            loading={eager ? "eager" : "lazy"}
            decoding="async"
            className="size-full object-cover transition duration-500 group-hover:scale-[1.03]"
            onError={() => {
                const original = src.replace(/([?&])variant=[^&]*(&|$)/, "$1").replace(/[?&]$/, "");
                if (original !== src) setSrc(original);
                else setFailed(true);
            }}
        />
    );
}

export function CanvasProjectCard({ project, featured = false }: { project: CanvasProject; featured?: boolean }) {
    const router = useRouter();
    const renameProject = useCanvasStore((state) => state.renameProject);
    const selectedIds = useCanvasUiStore((state) => state.selectedProjectIds);
    const editingId = useCanvasUiStore((state) => state.editingProjectId);
    const editingTitle = useCanvasUiStore((state) => state.editingProjectTitle);
    const startEditing = useCanvasUiStore((state) => state.startEditingProject);
    const setEditingTitle = useCanvasUiStore((state) => state.setEditingProjectTitle);
    const stopEditing = useCanvasUiStore((state) => state.stopEditingProject);
    const toggleSelected = useCanvasUiStore((state) => state.toggleSelectedProjectId);
    const setDeleteIds = useCanvasUiStore((state) => state.setDeleteProjectIds);
    const editing = editingId === project.id;
    const selected = selectedIds.includes(project.id);
    const covers = useProjectCovers(project);
    const open = () => router.push(`/canvas/${project.id}`);
    const saveTitle = () => {
        renameProject(project.id, editingTitle);
        stopEditing();
    };

    return (
        <article
            className={cn(
                "group relative self-start cursor-pointer overflow-hidden rounded-2xl border bg-card transition duration-300 hover:-translate-y-0.5 hover:shadow-[var(--shadow-gallery)]",
                selected ? "border-primary ring-2 ring-primary/30" : "border-border/80 hover:border-primary/45",
                featured && "sm:col-span-2",
            )}
            onClick={() => !editing && open()}
        >
            <div className={cn("relative overflow-hidden bg-surface-2", featured ? "aspect-[16/9] sm:aspect-[16/7.6]" : "aspect-[4/3]")}>
                {covers.length ? (
                    <div className={cn("grid h-full gap-0.5 bg-background/40", covers.length > 1 && "grid-cols-2", covers.length > 2 && "grid-rows-2")}>
                        {covers.map((url) => (
                            <ProjectCoverImage key={url} url={url} eager={featured} />
                        ))}
                    </div>
                ) : (
                    <div className="flex h-full flex-col items-center justify-center gap-2 bg-[radial-gradient(circle_at_50%_40%,rgba(139,92,246,0.12),transparent_68%)] text-muted-foreground">
                        <Images className="size-6 opacity-75" />
                        <span className="text-xs">生成图片后自动成为封面</span>
                    </div>
                )}

                <input
                    type="checkbox"
                    checked={selected}
                    onClick={(event) => event.stopPropagation()}
                    onChange={(event) => toggleSelected(project.id, event.target.checked)}
                    className={cn("absolute left-3 top-3 z-10 size-5 cursor-pointer accent-primary transition", selected ? "opacity-100" : "opacity-0 group-hover:opacity-100")}
                    aria-label={`选择 ${project.title}`}
                />

                {!editing ? (
                    <div className="absolute right-3 top-3 z-10 flex items-center gap-1 opacity-0 transition group-hover:opacity-100" onClick={(event) => event.stopPropagation()}>
                        <Tooltip title="导出画布">
                            <button
                                type="button"
                                onClick={() => void exportCanvasProjects([project], project.title || "幻图")}
                                className="flex size-8 cursor-pointer items-center justify-center rounded-full bg-black/60 text-white backdrop-blur-md transition hover:bg-primary"
                                aria-label="导出"
                            >
                                <Download className="size-3.5" />
                            </button>
                        </Tooltip>
                        <Tooltip title="重命名">
                            <button
                                type="button"
                                onClick={() => startEditing(project.id, project.title)}
                                className="flex size-8 cursor-pointer items-center justify-center rounded-full bg-black/60 text-white backdrop-blur-md transition hover:bg-primary"
                                aria-label="重命名"
                            >
                                <Pencil className="size-3.5" />
                            </button>
                        </Tooltip>
                        <Tooltip title="删除">
                            <button
                                type="button"
                                onClick={() => setDeleteIds([project.id])}
                                className="flex size-8 cursor-pointer items-center justify-center rounded-full bg-black/60 text-white backdrop-blur-md transition hover:bg-destructive"
                                aria-label="删除"
                            >
                                <Trash2 className="size-3.5" />
                            </button>
                        </Tooltip>
                    </div>
                ) : null}
            </div>

            <div className="flex items-center justify-between gap-3 px-4 py-3">
                {editing ? (
                    <div className="flex min-w-0 flex-1 items-center gap-1.5" onClick={(event) => event.stopPropagation()}>
                        <Input size="small" className="min-w-0" value={editingTitle} onChange={(event) => setEditingTitle(event.target.value)} onKeyDown={(event) => event.key === "Enter" && saveTitle()} autoFocus />
                        <button type="button" onClick={saveTitle} className="flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-full bg-primary text-primary-foreground" aria-label="保存名称">
                            <Check className="size-3.5" />
                        </button>
                        <button type="button" onClick={stopEditing} className="flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-full border border-border text-muted-foreground hover:text-foreground" aria-label="取消重命名">
                            <X className="size-3.5" />
                        </button>
                    </div>
                ) : (
                    <button
                        type="button"
                        className="min-w-0 flex-1 cursor-pointer text-left"
                        onClick={(event) => {
                            event.stopPropagation();
                            open();
                        }}
                    >
                        <h2 className="truncate text-sm font-semibold tracking-[-0.01em] text-foreground">{project.title}</h2>
                        <p className="mt-0.5 font-mono text-[11px] text-muted-foreground">
                            {project.nodes.length} 节点 · {project.connections.length} 连线 · {new Date(project.updatedAt).toLocaleString("zh-CN", { month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit" })}
                        </p>
                    </button>
                )}
            </div>
        </article>
    );
}
