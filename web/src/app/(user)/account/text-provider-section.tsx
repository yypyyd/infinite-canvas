"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { App, Button, Card, Empty, Skeleton, Switch, Tag } from "antd";
import { Check, Cpu, PencilLine, PlugZap, Plus, ShieldCheck, Sparkles, Trash2 } from "lucide-react";
import { useState } from "react";

import { UserProviderEditorModal } from "@/components/user-provider-editor-modal";
import {
    deleteUserTextProvider,
    fetchUserTextProviders,
    formatUserTextModelId,
    normalizeUserProviderModality,
    saveUserTextProvider,
    testUserTextProvider,
    userProviderModalityLabel,
    type UserProviderModality,
    type UserTextProvider,
} from "@/services/api/user-text-providers";
import { useConfigStore, useEffectiveConfig } from "@/stores/use-config-store";
import { useUserStore } from "@/stores/use-user-store";

export function TextProviderSection() {
    const { message, modal } = App.useApp();
    const queryClient = useQueryClient();
    const token = useUserStore((state) => state.token);
    const userId = useUserStore((state) => state.user?.id || "");
    const effectiveConfig = useEffectiveConfig();
    const updateConfig = useConfigStore((state) => state.updateConfig);
    const setUserTextProviders = useConfigStore((state) => state.setUserTextProviders);

    const [editorOpen, setEditorOpen] = useState(false);
    const [defaultModality, setDefaultModality] = useState<UserProviderModality>("text");
    const [editing, setEditing] = useState<UserTextProvider | null>(null);
    const [testingRowId, setTestingRowId] = useState<string | null>(null);
    const [togglingRowId, setTogglingRowId] = useState<string | null>(null);

    const queryKey = ["user-text-providers", userId];
    const providersQuery = useQuery({
        queryKey,
        queryFn: async () => {
            const items = await fetchUserTextProviders(token);
            setUserTextProviders(items);
            return items;
        },
        enabled: Boolean(token && userId),
    });

    const syncProviders = (updater: (items: UserTextProvider[]) => UserTextProvider[]) => {
        const next = updater(providersQuery.data || []);
        queryClient.setQueryData(queryKey, next);
        setUserTextProviders(next);
    };

    const toggleMutation = useMutation({
        mutationFn: (item: UserTextProvider) => {
            setTogglingRowId(item.id);
            return saveUserTextProvider(token, {
                id: item.id,
                modality: normalizeUserProviderModality(item.modality),
                name: item.name,
                baseUrl: item.baseUrl,
                models: item.models,
                enabled: !item.enabled,
            });
        },
        onSuccess: (saved) => {
            syncProviders((items) => items.map((item) => (item.id === saved.id ? saved : item)));
            message.success(saved.enabled ? `已启用「${saved.name}」` : `已停用「${saved.name}」`);
        },
        onError: (error) => message.error(error instanceof Error ? error.message : "状态更新失败"),
        onSettled: () => setTogglingRowId(null),
    });

    const deleteMutation = useMutation({
        mutationFn: (id: string) => deleteUserTextProvider(token, id),
        onSuccess: (_, id) => {
            syncProviders((items) => items.filter((item) => item.id !== id));
            message.success("自定义模型接口已删除");
        },
        onError: (error) => message.error(error instanceof Error ? error.message : "删除失败"),
    });

    const openCreateModal = (modality: UserProviderModality) => {
        setEditing(null);
        setDefaultModality(modality);
        setEditorOpen(true);
    };

    const openEditModal = (item: UserTextProvider) => {
        setEditing(item);
        setDefaultModality(normalizeUserProviderModality(item.modality));
        setEditorOpen(true);
    };

    const handleQuickTestRow = async (item: UserTextProvider) => {
        setTestingRowId(item.id);
        try {
            const firstModel = item.models?.[0] || "";
            const result = await testUserTextProvider(token, {
                id: item.id,
                modality: normalizeUserProviderModality(item.modality),
                model: firstModel || undefined,
            });
            message.success(`${item.name}：${result.message}（${result.latencyMs}ms）`);
        } catch (error) {
            message.error(error instanceof Error ? error.message : `${item.name} 连接失败`);
        } finally {
            setTestingRowId(null);
        }
    };

    const handleSetDefaultModel = (provider: UserTextProvider, modelName: string) => {
        if (!provider.enabled) {
            message.warning("请先启用该接口后再设为默认模型");
            return;
        }
        const fullId = formatUserTextModelId(provider.id, modelName);
        const modality = normalizeUserProviderModality(provider.modality);
        if (modality !== "text") {
            updateConfig("audioModel", fullId);
            updateConfig("audioKind", modality === "audio" ? "speech" : modality === "music" ? "music" : "sfx");
            message.success(`已将「${modelName}」设为默认${userProviderModalityLabel(modality)}模型`);
        } else {
            updateConfig("textModel", fullId);
            updateConfig("model", fullId);
            message.success(`已将「${modelName}」设为默认文本模型`);
        }
    };

    const items = providersQuery.data || [];

    return (
        <>
            <Card>
                <div className="flex flex-col gap-3 border-b border-border pb-4 sm:flex-row sm:items-center sm:justify-between">
                    <div>
                        <h2 className="text-lg font-semibold">自有模型接口（文本 / 配音 / 音乐 / 音效）</h2>
                        <p className="mt-1 text-sm text-muted-foreground">接入你自己的文本、配音 TTS、音乐或音效模型接口，可用于画布 Agent、文本节点与音频节点，调用不消耗平台算力。图片和视频生成仅支持平台内置渠道。</p>
                    </div>
                    <div className="flex shrink-0 flex-wrap items-center gap-2">
                        <Button type="primary" icon={<Plus className="size-4" />} disabled={items.length >= 20} onClick={() => openCreateModal("text")}>
                            添加文本
                        </Button>
                        <Button icon={<Plus className="size-4" />} disabled={items.length >= 20} onClick={() => openCreateModal("audio")}>
                            添加配音
                        </Button>
                        <Button icon={<Plus className="size-4" />} disabled={items.length >= 20} onClick={() => openCreateModal("music")}>
                            添加音乐
                        </Button>
                        <Button icon={<Plus className="size-4" />} disabled={items.length >= 20} onClick={() => openCreateModal("sfx")}>
                            添加音效
                        </Button>
                    </div>
                </div>

                <div className="mt-4 flex items-start gap-2.5 rounded-xl border border-border bg-muted/40 px-4 py-3 text-xs leading-5 text-muted-foreground">
                    <ShieldCheck className="mt-0.5 size-4 shrink-0 text-primary" />
                    <div>
                        <div>你的 API Key 仅在服务端使用 AES-256-GCM 加密保存，不写入浏览器本地存储，保存后不再回显明文。</div>
                        <div className="mt-1">自有模型开放文本、配音（/audio/speech）、音乐（/audio/music）和音效（/audio/sfx）；图片和视频生成固定使用平台内置渠道。</div>
                    </div>
                </div>

                <div className="mt-5">
                    {providersQuery.isLoading ? (
                        <Skeleton active />
                    ) : providersQuery.isError ? (
                        <Empty className="py-10" image={Empty.PRESENTED_IMAGE_SIMPLE} description="自有模型配置读取失败" />
                    ) : items.length === 0 ? (
                        <Empty className="py-10" image={Empty.PRESENTED_IMAGE_SIMPLE} description="还没有配置自有文本、配音、音乐或音效模型接口">
                            <div className="flex flex-wrap justify-center gap-2">
                                <Button type="primary" icon={<Plus className="size-4" />} onClick={() => openCreateModal("text")}>
                                    接入文本
                                </Button>
                                <Button icon={<Plus className="size-4" />} onClick={() => openCreateModal("audio")}>
                                    接入配音
                                </Button>
                                <Button icon={<Plus className="size-4" />} onClick={() => openCreateModal("music")}>
                                    接入音乐
                                </Button>
                                <Button icon={<Plus className="size-4" />} onClick={() => openCreateModal("sfx")}>
                                    接入音效
                                </Button>
                            </div>
                        </Empty>
                    ) : (
                        <div className="flex flex-col gap-3">
                            {items.map((item) => {
                                const modality = normalizeUserProviderModality(item.modality);
                                const activeDefault = modality !== "text" ? effectiveConfig.audioModel : effectiveConfig.textModel;
                                const tagColor = modality === "text" ? "purple" : modality === "audio" ? "cyan" : modality === "music" ? "geekblue" : "orange";
                                return (
                                    <div key={item.id} className="rounded-xl border border-border p-4 transition-colors hover:border-primary/35">
                                        <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
                                            <div className="min-w-0 flex-1">
                                                <div className="flex flex-wrap items-center gap-2">
                                                    <span className="inline-flex items-center gap-1.5 text-base font-semibold">
                                                        <Cpu className="size-4 text-primary" />
                                                        {item.name}
                                                    </span>
                                                    <Tag className="m-0" color={tagColor}>
                                                        {userProviderModalityLabel(modality)}
                                                    </Tag>
                                                    <Tag className="m-0" color={item.enabled ? "green" : "default"}>
                                                        {item.enabled ? "已启用" : "已停用"}
                                                    </Tag>
                                                    <span className="rounded bg-muted px-2 py-0.5 font-mono text-xs text-muted-foreground">{item.apiKeyHint}</span>
                                                </div>
                                                <div className="mt-1.5 truncate font-mono text-xs text-muted-foreground" title={item.baseUrl}>
                                                    {item.baseUrl}
                                                </div>
                                            </div>
                                            <div className="flex shrink-0 flex-wrap items-center gap-2">
                                                <Switch size="small" checked={item.enabled} loading={togglingRowId === item.id} onChange={() => toggleMutation.mutate(item)} />
                                                <Button
                                                    size="small"
                                                    icon={<PlugZap className="size-3.5" />}
                                                    loading={testingRowId === item.id}
                                                    title={modality === "text" ? "测试连接并拉取模型列表" : "发起一次真实试生成，可能产生服务商费用"}
                                                    onClick={() => void handleQuickTestRow(item)}
                                                >
                                                    {modality === "text" ? "测试" : "试生成"}
                                                </Button>
                                                <Button size="small" icon={<PencilLine className="size-3.5" />} onClick={() => openEditModal(item)}>
                                                    编辑
                                                </Button>
                                                <Button
                                                    size="small"
                                                    danger
                                                    icon={<Trash2 className="size-3.5" />}
                                                    loading={deleteMutation.isPending && deleteMutation.variables === item.id}
                                                    onClick={() =>
                                                        modal.confirm({
                                                            title: `删除接口「${item.name}」？`,
                                                            content: "删除后，使用该接口下模型的画布节点需重新选择其他模型。",
                                                            okText: "确认删除",
                                                            cancelText: "取消",
                                                            okButtonProps: { danger: true },
                                                            onOk: () => deleteMutation.mutateAsync(item.id),
                                                        })
                                                    }
                                                >
                                                    删除
                                                </Button>
                                            </div>
                                        </div>

                                        <div className="mt-3 flex flex-wrap items-center gap-2 border-t border-border/70 pt-3">
                                            <span className="text-xs text-muted-foreground">已接入模型：</span>
                                            {(item.models || []).map((modelName) => {
                                                const fullId = formatUserTextModelId(item.id, modelName);
                                                const isDefault = activeDefault === fullId;
                                                return (
                                                    <div key={modelName} className="inline-flex items-center gap-1.5 rounded-lg border border-border bg-muted/40 px-2.5 py-1 text-xs">
                                                        <span className="font-mono">{modelName}</span>
                                                        {isDefault ? (
                                                            <span className="inline-flex items-center gap-0.5 rounded bg-primary/15 px-1.5 py-0.5 text-[10px] font-medium text-primary">
                                                                <Check className="size-3" />
                                                                默认
                                                            </span>
                                                        ) : (
                                                            <button
                                                                type="button"
                                                                className="cursor-pointer border-0 bg-transparent p-0 text-primary hover:underline disabled:cursor-not-allowed disabled:opacity-40"
                                                                disabled={!item.enabled}
                                                                onClick={() => handleSetDefaultModel(item, modelName)}
                                                            >
                                                                <span className="inline-flex items-center gap-0.5 text-[11px] leading-4">
                                                                    <Sparkles className="size-3" />
                                                                    设为默认
                                                                </span>
                                                            </button>
                                                        )}
                                                    </div>
                                                );
                                            })}
                                        </div>
                                    </div>
                                );
                            })}
                        </div>
                    )}
                </div>
            </Card>

            <UserProviderEditorModal
                open={editorOpen}
                defaultModality={defaultModality}
                editing={editing}
                onClose={() => {
                    setEditorOpen(false);
                    setEditing(null);
                }}
                onSaved={(saved, isCreate) => {
                    syncProviders((current) => (current.some((item) => item.id === saved.id) ? current.map((item) => (item.id === saved.id ? saved : item)) : [...current, saved]));
                    if (saved.enabled && saved.models?.length && normalizeUserProviderModality(saved.modality) !== "text") {
                        const savedModality = normalizeUserProviderModality(saved.modality);
                        const cur = useConfigStore.getState().config.audioModel.trim();
                        if (isCreate || !cur || !effectiveConfig.audioModels.includes(cur)) {
                            updateConfig("audioModel", formatUserTextModelId(saved.id, saved.models[0]));
                            if (isCreate) updateConfig("audioKind", savedModality === "audio" ? "speech" : savedModality === "music" ? "music" : "sfx");
                        }
                    }
                }}
            />
        </>
    );
}
