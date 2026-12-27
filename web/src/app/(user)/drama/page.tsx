"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { useRouter } from "next/navigation";
import { App, Button, Empty, Input, Popconfirm, Spin, Tag } from "antd";
import { BookOpen, Clapperboard, Film, Layers, Plus, Search, Settings2, Sparkles, Trash2 } from "lucide-react";

import { cn } from "@/lib/utils";
import { createDramaProject, deleteDramaProject, fetchDramaPresets, fetchDramaProjects, updateDramaProject, type DramaProject, type DramaStylePreset, type SaveDramaProjectPayload } from "@/services/api/drama";
import { workspaceFileUrl } from "@/services/api/workspace";
import { useUserStore } from "@/stores/use-user-store";
import { DramaBookImportModal } from "./components/drama-book-import-modal";
import { isLandscapeAspectRatio } from "./components/drama-layout-utils";
import { DramaProjectModal } from "./components/drama-project-modal";

export default function DramaProjectsPage() {
    const router = useRouter();
    const { message } = App.useApp();
    const userId = useUserStore((s) => s.user?.id || "");
    const organizationId = useUserStore((s) => s.user?.organizationId || "");

    const [projects, setProjects] = useState<DramaProject[]>([]);
    const [presets, setPresets] = useState<DramaStylePreset[]>([]);
    const [keyword, setKeyword] = useState("");
    const [loading, setLoading] = useState(true);
    const [modalOpen, setModalOpen] = useState(false);
    const [importModalOpen, setImportModalOpen] = useState(false);
    const [editingProject, setEditingProject] = useState<DramaProject | null>(null);
    const [submitting, setSubmitting] = useState(false);

    const loadData = useCallback(async () => {
        setLoading(true);
        try {
            const [list, presetList] = await Promise.all([fetchDramaProjects(), fetchDramaPresets()]);
            setProjects(list || []);
            setPresets(presetList || []);
        } catch (error) {
            message.error(error instanceof Error ? error.message : "加载短剧列表失败");
        } finally {
            setLoading(false);
        }
    }, [message]);

    useEffect(() => {
        if (organizationId) void loadData();
    }, [loadData, organizationId]);

    const presetNameByKey = useMemo(() => new Map(presets.map((p) => [p.key, p.name])), [presets]);
    const getPresetName = useCallback((key: string) => presetNameByKey.get(key) || "自定义画风", [presetNameByKey]);

    const filteredProjects = useMemo(() => {
        const q = keyword.trim().toLowerCase();
        if (!q) return projects;
        return projects.filter((p) => {
            const styleName = getPresetName(p.styleKey).toLowerCase();
            return (
                p.title.toLowerCase().includes(q) ||
                styleName.includes(q) ||
                (p.description || "").toLowerCase().includes(q) ||
                (p.stylePrompt || "").toLowerCase().includes(q)
            );
        });
    }, [getPresetName, keyword, projects]);

    const handleSubmitProject = async (payload: SaveDramaProjectPayload) => {
        setSubmitting(true);
        try {
            if (editingProject) {
                const updated = await updateDramaProject(editingProject.id, payload);
                setProjects((prev) => prev.map((item) => (item.id === updated.id ? { ...item, ...updated } : item)));
                message.success("剧目设置已保存");
                setModalOpen(false);
                setEditingProject(null);
            } else {
                const created = await createDramaProject(payload);
                message.success("短剧已创建");
                setModalOpen(false);
                router.push(`/drama/${encodeURIComponent(created.project.id)}`);
            }
        } catch (error) {
            message.error(error instanceof Error ? error.message : "保存剧目失败");
        } finally {
            setSubmitting(false);
        }
    };

    const handleDeleteProject = async (projectId: string) => {
        try {
            await deleteDramaProject(projectId);
            setProjects((prev) => prev.filter((item) => item.id !== projectId));
            message.success("剧目已删除");
        } catch (error) {
            message.error(error instanceof Error ? error.message : "删除失败");
        }
    };

    return (
        <main className="thin-scrollbar h-full overflow-y-auto bg-background text-foreground">
            <div className="mx-auto flex w-full max-w-[1440px] flex-col gap-6 px-4 py-6 sm:px-6 lg:px-8">
                <div className="flex flex-wrap items-center justify-between gap-4 border-b border-border pb-5">
                    <div className="flex min-w-0 flex-col gap-1.5">
                        <div className="flex items-center gap-2.5">
                            <div className="flex size-9 shrink-0 items-center justify-center rounded-xl bg-primary/12 text-primary">
                                <Clapperboard className="size-5" />
                            </div>
                            <h1 className="m-0 text-xl font-bold tracking-tight text-foreground">漫剧工坊</h1>
                            <Tag color="purple" className="!mr-0">
                                全 AI 动态短剧
                            </Tag>
                        </div>
                        <p className="m-0 max-w-2xl text-sm text-muted-foreground">
                            粘贴剧本或导入小说，一站式完成拆镜、定妆、分镜出片、无缝连播与本地导出 MP4。
                        </p>
                    </div>
                    <div className="flex flex-wrap items-center gap-2">
                        {projects.length > 0 ? (
                            <Input
                                allowClear
                                value={keyword}
                                onChange={(e) => setKeyword(e.target.value)}
                                prefix={<Search className="size-3.5 text-muted-foreground" />}
                                placeholder="搜索剧名、画风或简介"
                                className="!w-52 sm:!w-60"
                            />
                        ) : null}
                        <Button icon={<BookOpen className="size-4" />} onClick={() => setImportModalOpen(true)}>
                            导入小说 / 表格
                        </Button>
                        <Button
                            type="primary"
                            icon={<Plus className="size-4" />}
                            onClick={() => {
                                setEditingProject(null);
                                setModalOpen(true);
                            }}
                        >
                            新建短剧
                        </Button>
                    </div>
                </div>

                {loading ? (
                    <div className="flex h-64 items-center justify-center">
                        <Spin size="large" />
                    </div>
                ) : projects.length === 0 ? (
                    <div className="flex flex-col items-center justify-center gap-4 rounded-2xl border border-dashed border-border bg-card/50 py-20 text-center">
                        <Empty description="还没有短剧项目，新建剧目或导入原著即可开始全自动出片" />
                        <div className="flex flex-wrap items-center justify-center gap-2.5">
                            <Button
                                type="primary"
                                icon={<Sparkles className="size-4" />}
                                onClick={() => {
                                    setEditingProject(null);
                                    setModalOpen(true);
                                }}
                            >
                                新建短剧
                            </Button>
                            <Button icon={<BookOpen className="size-4" />} onClick={() => setImportModalOpen(true)}>
                                导入小说 / 表格
                            </Button>
                        </div>
                    </div>
                ) : filteredProjects.length === 0 ? (
                    <div className="flex flex-col items-center justify-center gap-3 rounded-2xl border border-dashed border-border bg-card/50 py-16 text-center">
                        <Empty description={`未找到与「${keyword}」匹配的剧目`} />
                        <Button size="small" onClick={() => setKeyword("")}>
                            清空搜索
                        </Button>
                    </div>
                ) : (
                    <div className="grid grid-cols-2 gap-4 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5">
                        {filteredProjects.map((project) => {
                            const isLandscape = isLandscapeAspectRatio(project.aspectRatio);
                            return (
                                <div
                                    key={project.id}
                                    onClick={() => router.push(`/drama/${encodeURIComponent(project.id)}`)}
                                    className="group flex cursor-pointer flex-col overflow-hidden rounded-2xl border border-border bg-card transition hover:border-primary/50 hover:shadow-md"
                                >
                                    <div
                                        className={cn(
                                            "relative aspect-[3/4] w-full overflow-hidden",
                                            project.coverStorageKey && isLandscape ? "bg-black/90" : "bg-muted/50",
                                        )}
                                    >
                                        {project.coverStorageKey ? (
                                            <img
                                                src={workspaceFileUrl(project.coverStorageKey, userId, organizationId, "cover")}
                                                alt={project.title}
                                                className={cn(
                                                    "h-full w-full transition duration-300",
                                                    isLandscape ? "object-contain" : "object-cover group-hover:scale-105",
                                                )}
                                            />
                                        ) : (
                                            <div className="flex h-full w-full flex-col items-center justify-center gap-2 bg-gradient-to-br from-primary/15 via-muted to-background px-3 text-center text-muted-foreground">
                                                <Clapperboard className="size-9 opacity-45" />
                                                <span className="text-xs opacity-70">{getPresetName(project.styleKey)}</span>
                                            </div>
                                        )}
                                        <div className="absolute left-2.5 top-2.5 flex items-center gap-1.5">
                                            <span className="rounded-full bg-black/65 px-2 py-0.5 text-[11px] font-medium text-white backdrop-blur-sm">
                                                {project.aspectRatio || "9:16"} · {project.resolution || "720p"}
                                            </span>
                                        </div>
                                    </div>

                                    <div className="flex flex-1 flex-col gap-2 p-3">
                                        <h2 className="m-0 truncate text-sm font-semibold text-foreground" title={project.title}>
                                            {project.title}
                                        </h2>

                                        <div className="flex flex-wrap items-center justify-between gap-1.5 text-xs text-muted-foreground">
                                            <Tag className="!mr-0 max-w-full truncate">{getPresetName(project.styleKey)}</Tag>
                                            <div className="flex shrink-0 items-center gap-2 text-[11px]">
                                                <span className="inline-flex items-center gap-1">
                                                    <Film className="size-3" />
                                                    {project.episodeCount} 集
                                                </span>
                                                <span className="inline-flex items-center gap-1">
                                                    <Layers className="size-3" />
                                                    {project.assetCount} 设定
                                                </span>
                                            </div>
                                        </div>

                                        <div className="mt-auto flex items-center justify-between gap-2 border-t border-border/60 pt-2">
                                            <p className="m-0 min-w-0 flex-1 truncate text-[11px] text-muted-foreground">
                                                {project.description || project.stylePrompt || "全 AI 动态短剧工作台"}
                                            </p>
                                            <div className="flex shrink-0 items-center gap-0.5" onClick={(e) => e.stopPropagation()}>
                                                <Button
                                                    size="small"
                                                    type="text"
                                                    icon={<Settings2 className="size-3.5" />}
                                                    onClick={() => {
                                                        setEditingProject(project);
                                                        setModalOpen(true);
                                                    }}
                                                />
                                                <Popconfirm title={`删除剧目「${project.title}」及全部分集？`} onConfirm={() => void handleDeleteProject(project.id)}>
                                                    <Button size="small" type="text" danger icon={<Trash2 className="size-3.5" />} />
                                                </Popconfirm>
                                            </div>
                                        </div>
                                    </div>
                                </div>
                            );
                        })}
                    </div>
                )}
            </div>

            <DramaProjectModal
                open={modalOpen}
                presets={presets}
                initial={editingProject}
                submitting={submitting}
                onCancel={() => {
                    setModalOpen(false);
                    setEditingProject(null);
                }}
                onSubmit={handleSubmitProject}
            />

            <DramaBookImportModal
                open={importModalOpen}
                presets={presets}
                onCancel={() => setImportModalOpen(false)}
                onImported={(detail) => {
                    setImportModalOpen(false);
                    router.push(`/drama/${encodeURIComponent(detail.project.id)}`);
                }}
            />
        </main>
    );
}
