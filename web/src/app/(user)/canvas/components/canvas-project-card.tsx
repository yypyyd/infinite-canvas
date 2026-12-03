"use client";

import { useMemo, useState } from "react";
import { ArrowUpRight, Check, Download, Pencil, Trash2, X } from "lucide-react";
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
function ProjectCoverImage({ url, eager, className }: { url: string; eager: boolean; className?: string }) {
    const [src, setSrc] = useState(url);
    const [failed, setFailed] = useState(false);
    if (failed) return <div className={cn("size-full bg-surface-2", className)} aria-hidden />;
    return (
        <div className={cn("relative size-full overflow-hidden bg-surface-2", className)}>
            <img
                src={src}
                alt=""
                loading={eager ? "eager" : "lazy"}
                decoding="async"
                className="size-full object-cover transition duration-500 group-hover:scale-[1.04]"
                onError={() => {
                    const original = src.replace(/([?&])variant=[^&]*(&|$)/, "$1").replace(/[?&]$/, "");
                    if (original !== src) setSrc(original);
                    else setFailed(true);
                }}
            />
        </div>
    );
}

export function CanvasProjectCard({ project, eager = false }: { project: CanvasProject; eager?: boolean }) {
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
                "group relative flex flex-col overflow-hidden rounded-[22px] border bg-card/95 transition duration-300 hover:-translate-y-0.5 hover:shadow-[var(--shadow-gallery)]",
                selected ? "border-primary ring-2 ring-primary/30" : "border-border/80 hover:border-primary/45",
                !editing && "cursor-pointer",
            )}
            onClick={() => !editing && open()}
        >
            {/* 16:10 画布封面舞台 */}
            <div className="relative aspect-[16/10] overflow-hidden bg-surface-2">
                {covers.length === 1 ? (
                    <ProjectCoverImage url={covers[0]} eager={eager} />
                ) : covers.length === 2 ? (
                    <div className="grid size-full grid-cols-2 gap-[2px] bg-background/80">
                        {covers.map((url) => (
                            <ProjectCoverImage key={url} url={url} eager={eager} />
                        ))}
                    </div>
                ) : covers.length === 3 ? (
                    <div className="grid size-full grid-cols-[1.35fr_1fr] grid-rows-2 gap-[2px] bg-background/80">
                        <ProjectCoverImage url={covers[0]} eager={eager} className="row-span-2" />
                        <ProjectCoverImage url={covers[1]} eager={eager} />
                        <ProjectCoverImage url={covers[2]} eager={eager} />
                    </div>
                ) : covers.length >= 4 ? (
                    <div className="grid size-full grid-cols-2 grid-rows-2 gap-[2px] bg-background/80">
                        {covers.slice(0, 4).map((url) => (
                            <ProjectCoverImage key={url} url={url} eager={eager} />
                        ))}
                    </div>
                ) : (
                    <div className="relative flex size-full items-center justify-center overflow-hidden bg-card">
                        <div
                            aria-hidden
                            className="pointer-events-none absolute inset-0 opacity-50"
                            style={{
                                backgroundImage: "radial-gradient(circle, currentColor 1px, transparent 1px)",
                                backgroundSize: "16px 16px",
                                color: "var(--border-strong)",
                            }}
                        />
                        <div aria-hidden className="pointer-events-none absolute inset-0 bg-[radial-gradient(circle_at_50%_45%,rgba(139,92,246,0.14),transparent_68%)]" />
                        <svg viewBox="0 0 220 110" className="relative h-24 w-48 overflow-visible opacity-90 transition duration-500 group-hover:scale-105" fill="none">
                            <path d="M68 55 C 102 55, 108 30, 146 30" stroke="#8b5cf6" strokeWidth="1.6" strokeOpacity="0.8" />
                            <path d="M68 55 C 102 55, 108 80, 146 80" stroke="#a78bfa" strokeWidth="1.6" strokeOpacity="0.65" />
                            <rect x="20" y="34" width="48" height="42" rx="10" className="fill-surface-2 stroke-primary/55" strokeWidth="1.25" />
                            <rect x="146" y="16" width="54" height="28" rx="8" className="fill-surface-2 stroke-border-strong" strokeWidth="1.2" />
                            <rect x="146" y="66" width="54" height="28" rx="8" className="fill-surface-2 stroke-border-strong" strokeWidth="1.2" />
                            <circle cx="68" cy="55" r="3" fill="#c084fc" />
                            <circle cx="146" cy="30" r="2.5" fill="#8b5cf6" />
                            <circle cx="146" cy="80" r="2.5" fill="#a78bfa" />
                        </svg>
                    </div>
                )}

                <div className="pointer-events-none absolute inset-0 bg-gradient-to-t from-black/55 via-transparent to-black/20 opacity-80 transition duration-300 group-hover:opacity-100" />

                {/* 左上：定制圆形选择钮 */}
                <button
                    type="button"
                    onClick={(event) => {
                        event.stopPropagation();
                        toggleSelected(project.id, !selected);
                    }}
                    className={cn(
                        "absolute left-3 top-3 z-10 flex size-7 cursor-pointer items-center justify-center rounded-full border backdrop-blur-md transition",
                        selected ? "border-primary bg-primary text-white opacity-100 shadow-[0_0_16px_rgba(139,92,246,0.55)]" : "border-white/25 bg-black/45 text-white/70 opacity-0 hover:border-white/60 hover:text-white group-hover:opacity-100",
                    )}
                    aria-label={selected ? `取消选择 ${project.title}` : `选择 ${project.title}`}
                    aria-pressed={selected}
                >
                    <Check className={cn("size-3.5 transition", selected ? "scale-100 opacity-100" : "scale-75 opacity-60")} />
                </button>

                {/* 右上：悬浮磨砂操作胶囊 */}
                {!editing ? (
                    <div
                        className="absolute right-3 top-3 z-10 flex items-center gap-0.5 rounded-full border border-white/12 bg-black/55 p-1 opacity-0 backdrop-blur-md transition duration-200 group-hover:opacity-100"
                        onClick={(event) => event.stopPropagation()}
                    >
                        <Tooltip title="导出画布">
                            <button
                                type="button"
                                onClick={() => void exportCanvasProjects([project], project.title || "幻图")}
                                className="flex size-7 cursor-pointer items-center justify-center rounded-full text-white/85 transition hover:bg-primary hover:text-white"
                                aria-label="导出"
                            >
                                <Download className="size-3.5" />
                            </button>
                        </Tooltip>
                        <Tooltip title="重命名">
                            <button
                                type="button"
                                onClick={() => startEditing(project.id, project.title)}
                                className="flex size-7 cursor-pointer items-center justify-center rounded-full text-white/85 transition hover:bg-primary hover:text-white"
                                aria-label="重命名"
                            >
                                <Pencil className="size-3.5" />
                            </button>
                        </Tooltip>
                        <Tooltip title="删除">
                            <button type="button" onClick={() => setDeleteIds([project.id])} className="flex size-7 cursor-pointer items-center justify-center rounded-full text-white/85 transition hover:bg-destructive hover:text-white" aria-label="删除">
                                <Trash2 className="size-3.5" />
                            </button>
                        </Tooltip>
                    </div>
                ) : null}

                {/* 左下：节点与连线统计徽标 */}
                <span className="pointer-events-none absolute bottom-3 left-3 inline-flex items-center gap-1.5 rounded-full border border-white/12 bg-black/50 px-2.5 py-1 font-mono text-[10.5px] tabular-nums text-white/90 backdrop-blur-md">
                    <span>{project.nodes.length} 节点</span>
                    <span className="opacity-45">·</span>
                    <span>{project.connections.length} 连线</span>
                </span>
            </div>

            {/* 底部极简信息栏 */}
            <div className="flex items-center justify-between gap-3 px-4 py-3.5">
                {editing ? (
                    <div className="flex min-w-0 flex-1 items-center gap-1.5" onClick={(event) => event.stopPropagation()}>
                        <Input size="small" className="min-w-0" value={editingTitle} onChange={(event) => setEditingTitle(event.target.value)} onKeyDown={(event) => event.key === "Enter" && saveTitle()} autoFocus />
                        <button type="button" onClick={saveTitle} className="flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-full bg-primary text-white" aria-label="保存名称">
                            <Check className="size-3.5" />
                        </button>
                        <button type="button" onClick={stopEditing} className="flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-full border border-border text-muted-foreground hover:text-foreground" aria-label="取消重命名">
                            <X className="size-3.5" />
                        </button>
                    </div>
                ) : (
                    <>
                        <div className="min-w-0 flex-1">
                            <h2 className="truncate text-[14.5px] font-semibold tracking-[-0.015em] text-foreground">{project.title}</h2>
                            <p className="mt-0.5 font-mono text-[11px] tabular-nums text-muted-foreground">更新于 {new Date(project.updatedAt).toLocaleString("zh-CN", { month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit" })}</p>
                        </div>
                        <span className="flex size-7 shrink-0 items-center justify-center rounded-full text-muted-foreground/60 transition duration-300 group-hover:bg-accent-soft group-hover:text-primary">
                            <ArrowUpRight className="size-4 transition duration-300 group-hover:translate-x-0.5 group-hover:-translate-y-0.5" />
                        </span>
                    </>
                )}
            </div>
        </article>
    );
}
