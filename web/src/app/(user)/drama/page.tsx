"use client";

import { useCallback, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { App, Button, Empty, Popconfirm, Spin, Tag } from "antd";
import { BookOpen, Clapperboard, Film, Layers, Plus, Settings2, Sparkles, Trash2 } from "lucide-react";

import { DramaBookImportModal } from "./components/drama-book-import-modal";
import { DramaProjectModal } from "./components/drama-project-modal";
import { createDramaProject, deleteDramaProject, fetchDramaPresets, fetchDramaProjects, updateDramaProject, type DramaProject, type DramaStylePreset, type SaveDramaProjectPayload } from "@/services/api/drama";
import { workspaceFileUrl } from "@/services/api/workspace";
import { useUserStore } from "@/stores/use-user-store";

export default function DramaProjectsPage() {
    const router = useRouter();
    const { message } = App.useApp();
    const userId = useUserStore((s) => s.user?.id || "");
    const organizationId = useUserStore((s) => s.user?.organizationId || "");

    const [projects, setProjects] = useState<DramaProject[]>([]);
    const [presets, setPresets] = useState<DramaStylePreset[]>([]);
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

    const presetName = (key: string) => presets.find((p) => p.key === key)?.name || "自定义画风";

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
                    <div className="flex flex-col gap-1.5">
                        <div className="flex items-center gap-2.5">
                            <div className="flex size-9 items-center justify-center rounded-xl bg-primary/12 text-primary">
                                <Clapperboard className="size-5" />
                            </div>
                            <h1 className="m-0 text-xl font-bold tracking-tight text-foreground">漫剧工坊</h1>
                            <Tag color="purple">全 AI 动态短剧</Tag>
                        </div>
                        <p className="m-0 text-sm text-muted-foreground">
                            粘贴剧本一键后台拍完全集：自动拆镜、跨集锁脸锁声、同场景尾帧接力与质检对时；右侧支持 0 等待无缝连播与浏览器本地硬件加速合成导出 MP4（零服务器内存开销），单镜可随时送入无限画布精修。
                        </p>
                    </div>
                    <div className="flex items-center gap-2">
                        <Button size="large" icon={<BookOpen className="size-4" />} onClick={() => setImportModalOpen(true)}>
                            导入小说 / 表格
                        </Button>
                        <Button
                            type="primary"
                            size="large"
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
                    <div className="flex flex-col items-center justify-center gap-4 rounded-2xl border border-dashed border-border bg-card/50 py-20">
                        <Empty description="还没有短剧项目，创建第一部开始全自动出片" />
                        <Button
                            type="primary"
                            icon={<Sparkles className="size-4" />}
                            onClick={() => {
                                setEditingProject(null);
                                setModalOpen(true);
                            }}
                        >
                            创建我的第一部短剧
                        </Button>
                    </div>
                ) : (
                    <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
                        {projects.map((project) => (
                            <div
                                key={project.id}
                                onClick={() => router.push(`/drama/${encodeURIComponent(project.id)}`)}
                                className="group flex cursor-pointer flex-col overflow-hidden rounded-2xl border border-border bg-card transition hover:border-primary/50 hover:shadow-md"
                            >
                                <div className="relative h-44 w-full overflow-hidden bg-muted/50">
                                    {project.coverStorageKey ? (
                                        <img src={workspaceFileUrl(project.coverStorageKey, userId, organizationId, "cover")} alt={project.title} className="h-full w-full object-cover transition duration-300 group-hover:scale-105" />
                                    ) : (
                                        <div className="flex h-full w-full flex-col items-center justify-center gap-2 bg-gradient-to-br from-primary/15 via-muted to-background text-muted-foreground">
                                            <Clapperboard className="size-9 opacity-45" />
                                            <span className="text-xs opacity-70">{presetName(project.styleKey)}</span>
                                        </div>
                                    )}
                                    <div className="absolute left-3 top-3 flex items-center gap-1.5">
                                        <span className="rounded-full bg-black/65 px-2.5 py-0.5 text-[11px] font-medium text-white backdrop-blur-sm">
                                            {project.aspectRatio || "9:16"} · {project.resolution || "720p"}
                                        </span>
                                    </div>
                                </div>
                                <div className="flex flex-1 flex-col gap-2.5 p-4">
                                    <div className="flex items-start justify-between gap-2">
                                        <h2 className="m-0 line-clamp-1 text-base font-semibold text-foreground">{project.title}</h2>
                                        <Tag className="!mr-0 shrink-0">{presetName(project.styleKey)}</Tag>
                                    </div>
                                    <p className="m-0 line-clamp-2 min-h-[36px] text-xs leading-relaxed text-muted-foreground">{project.description || project.stylePrompt || "全 AI 动态短剧工作台"}</p>
                                    <div className="mt-auto flex items-center justify-between border-t border-border/60 pt-3 text-xs text-muted-foreground">
                                        <div className="flex items-center gap-3">
                                            <span className="inline-flex items-center gap-1">
                                                <Film className="size-3.5" />
                                                {project.episodeCount} 集
                                            </span>
                                            <span className="inline-flex items-center gap-1">
                                                <Layers className="size-3.5" />
                                                {project.assetCount} 设定
                                            </span>
                                        </div>
                                        <div className="flex items-center gap-1" onClick={(e) => e.stopPropagation()}>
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
                        ))}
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
