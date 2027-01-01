"use client";

import { useMutation } from "@tanstack/react-query";
import { App, Button, Form, Input, Modal, Select, Tag } from "antd";
import { PencilLine, Plus, Trash2 } from "lucide-react";
import { useRouter } from "next/navigation";
import { useState } from "react";

import { ModelPicker } from "@/components/model-picker";
import { UserProviderEditorModal } from "@/components/user-provider-editor-modal";
import { audioFormatOptions, audioVoiceOptions, normalizeAudioSpeedValue } from "@/lib/audio-generation";
import { normalizeImageCount } from "@/lib/image-utils";
import { deleteUserTextProvider, formatUserTextModelId, normalizeUserProviderModality, userProviderModalityLabel, type UserProviderModality, type UserTextProvider } from "@/services/api/user-text-providers";
import { audioModelsForKind, useConfigStore, useEffectiveConfig, type ModelCapability } from "@/stores/use-config-store";
import { useUserStore } from "@/stores/use-user-store";

type ModelGroup = {
    capability: ModelCapability;
    modelKey: "imageModel" | "videoModel" | "textModel" | "audioModel";
    defaultLabel: string;
};

const modelGroups: ModelGroup[] = [
    { capability: "image", modelKey: "imageModel", defaultLabel: "默认生图模型" },
    { capability: "video", modelKey: "videoModel", defaultLabel: "默认视频模型" },
    { capability: "text", modelKey: "textModel", defaultLabel: "默认文本模型" },
    { capability: "audio", modelKey: "audioModel", defaultLabel: "默认音频模型" },
];

const reasoningEffortOptions = [
    { label: "模型默认", value: "" },
    { label: "关闭 (none)", value: "none" },
    { label: "低 (low)", value: "low" },
    { label: "中 (medium)", value: "medium" },
    { label: "高 (high)", value: "high" },
    { label: "极高 (xhigh)", value: "xhigh" },
];

const contextWindowOptions = [
    { label: "32K", value: "32768" },
    { label: "64K", value: "65536" },
    { label: "128K（推荐）", value: "131072" },
    { label: "256K", value: "262144" },
    { label: "512K", value: "524288" },
    { label: "1M", value: "1048576" },
];

const maxOutputTokenOptions = [
    { label: "4K (4,096)", value: "4096" },
    { label: "8K (8,192)", value: "8192" },
    { label: "16K（推荐）", value: "16384" },
    { label: "32K (32,768)", value: "32768" },
    { label: "64K (65,536)", value: "65536" },
    { label: "128K (131,072)", value: "131072" },
];

function normalizeTemperatureInput(raw: string) {
    const trimmed = raw.trim();
    if (!trimmed) return "";
    const parsed = Number(trimmed);
    if (!Number.isFinite(parsed)) return "";
    return String(Math.round(Math.min(2, Math.max(0, parsed)) * 100) / 100);
}

export function AppConfigModal() {
    const router = useRouter();
    const { message, modal } = App.useApp();
    const token = useUserStore((state) => state.token);
    const userId = useUserStore((state) => state.user?.id || "");
    const config = useConfigStore((state) => state.config);
    const userTextProviders = useConfigStore((state) => state.userTextProviders);
    const setUserTextProviders = useConfigStore((state) => state.setUserTextProviders);
    const updateConfig = useConfigStore((state) => state.updateConfig);
    const isConfigOpen = useConfigStore((state) => state.isConfigOpen);
    const shouldPromptContinue = useConfigStore((state) => state.shouldPromptContinue);
    const setConfigDialogOpen = useConfigStore((state) => state.setConfigDialogOpen);
    const clearPromptContinue = useConfigStore((state) => state.clearPromptContinue);
    const modelConfig = useEffectiveConfig();
    const [providerModalOpen, setProviderModalOpen] = useState(false);
    const [providerDefaultModality, setProviderDefaultModality] = useState<UserProviderModality>("text");
    const [editingProvider, setEditingProvider] = useState<UserTextProvider | null>(null);

    const deleteProviderMutation = useMutation({
        mutationFn: (id: string) => deleteUserTextProvider(token, id),
        onSuccess: (_, id) => {
            setUserTextProviders(useConfigStore.getState().userTextProviders.filter((item) => item.id !== id));
            message.success("自定义接口已删除");
        },
        onError: (error) => message.error(error instanceof Error ? error.message : "删除失败"),
    });

    const openCreateProvider = (modality: UserProviderModality) => {
        if (!userId) {
            message.warning("请先登录账号后再配置自定义 API");
            return;
        }
        setEditingProvider(null);
        setProviderDefaultModality(modality);
        setProviderModalOpen(true);
    };

    const openEditProvider = (provider: UserTextProvider) => {
        setEditingProvider(provider);
        setProviderDefaultModality(normalizeUserProviderModality(provider.modality));
        setProviderModalOpen(true);
    };

    const handleProviderSaved = (saved: UserTextProvider, isCreate: boolean) => {
        if (!saved.enabled || !saved.models?.length) return;
        const firstModelId = formatUserTextModelId(saved.id, saved.models[0]);
        const modality = normalizeUserProviderModality(saved.modality);
        if (modality !== "text") {
            if (isCreate || !config.audioModel.trim() || !modelConfig.audioModels.includes(config.audioModel)) {
                updateConfig("audioModel", firstModelId);
            }
            if (isCreate) updateConfig("audioKind", modality === "audio" ? "speech" : modality === "music" ? "music" : "sfx");
        } else if (isCreate || !config.textModel.trim() || !modelConfig.textModels.includes(config.textModel)) {
            updateConfig("textModel", firstModelId);
            updateConfig("model", firstModelId);
        }
    };

    const finishConfig = () => {
        if (modelConfig.audioModel && modelConfig.audioModel !== config.audioModel) {
            updateConfig("audioModel", modelConfig.audioModel);
        }
        if (modelConfig.audioKind && modelConfig.audioKind !== config.audioKind) {
            updateConfig("audioKind", modelConfig.audioKind);
        }
        setConfigDialogOpen(false);
        if (!modelConfig.imageModel.trim() || !modelConfig.videoModel.trim() || !modelConfig.textModel.trim()) return;
        message.success(shouldPromptContinue ? "配置已保存，请继续刚才的请求" : "配置已保存");
        clearPromptContinue();
    };

    return (
        <>
            <Modal
                title={
                    <div>
                        <div className="text-base font-bold tracking-[-0.02em]">配置与用户偏好</div>
                        <div className="mt-0.5 text-xs font-normal text-muted-foreground">模型和创作默认行为</div>
                    </div>
                }
                open={isConfigOpen}
                width={960}
                centered
                onCancel={() => setConfigDialogOpen(false)}
                styles={{ body: { maxHeight: "72vh", overflowY: "auto", paddingRight: 18 } }}
                footer={
                    <Button type="primary" onClick={finishConfig}>
                        完成
                    </Button>
                }
            >
                <div className="pt-1">
                    <Form layout="vertical" requiredMark={false}>
                        <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
                            {modelGroups.map((group) => {
                                const supportsBYOK = group.capability === "text" || group.capability === "audio";
                                const audioProviderModality: UserProviderModality = config.audioKind === "music" ? "music" : config.audioKind === "sfx" ? "sfx" : "audio";
                                return (
                                    <Form.Item
                                        key={group.modelKey}
                                        label={
                                            supportsBYOK ? (
                                                <span className="inline-flex w-full items-center justify-between gap-2">
                                                    <span>{group.defaultLabel}</span>
                                                    <button
                                                        type="button"
                                                        className="cursor-pointer border-0 bg-transparent p-0 text-primary hover:underline"
                                                        onClick={() => openCreateProvider(group.capability === "audio" ? audioProviderModality : "text")}
                                                    >
                                                        <span className="text-xs leading-4">+ 自定义 API</span>
                                                    </button>
                                                </span>
                                            ) : (
                                                group.defaultLabel
                                            )
                                        }
                                        className="mb-4"
                                    >
                                        <ModelPicker config={modelConfig} value={modelConfig[group.modelKey]} onChange={(model) => updateConfig(group.modelKey, model)} capability={group.capability} fullWidth />
                                    </Form.Item>
                                );
                            })}
                        </div>

                        {userId ? (
                            <div className="mb-5 rounded-xl border border-border/80 bg-muted/30 px-3.5 py-3">
                                <div className="flex flex-wrap items-center justify-between gap-2">
                                    <div className="flex flex-wrap items-center gap-2">
                                        <span className="text-xs font-semibold text-foreground">自定义文本 / 配音 / 音乐 / 音效 API</span>
                                        <span className="text-xs text-muted-foreground">服务端加密保存，调用不消耗平台算力</span>
                                    </div>
                                    <div className="flex flex-wrap items-center gap-2">
                                        <Button size="small" icon={<Plus className="size-3.5" />} onClick={() => openCreateProvider("text")}>
                                            文本
                                        </Button>
                                        <Button size="small" icon={<Plus className="size-3.5" />} onClick={() => openCreateProvider("audio")}>
                                            配音
                                        </Button>
                                        <Button size="small" icon={<Plus className="size-3.5" />} onClick={() => openCreateProvider("music")}>
                                            音乐
                                        </Button>
                                        <Button size="small" icon={<Plus className="size-3.5" />} onClick={() => openCreateProvider("sfx")}>
                                            音效
                                        </Button>
                                        <button
                                            type="button"
                                            className="cursor-pointer border-0 bg-transparent p-0 text-muted-foreground hover:text-primary hover:underline"
                                            onClick={() => {
                                                setConfigDialogOpen(false);
                                                router.push("/account?tab=extensions");
                                            }}
                                        >
                                            <span className="text-xs leading-4">完整管理</span>
                                        </button>
                                    </div>
                                </div>
                                {userTextProviders.length > 0 ? (
                                    <div className="mt-2.5 flex flex-wrap gap-2">
                                        {userTextProviders.map((provider) => {
                                            const modality = normalizeUserProviderModality(provider.modality);
                                            return (
                                                <div key={provider.id} className="inline-flex max-w-full items-center gap-1.5 rounded-lg border border-border bg-card px-2.5 py-1 text-xs">
                                                    <Tag className="m-0" color={modality === "text" ? "purple" : modality === "audio" ? "cyan" : modality === "music" ? "geekblue" : "orange"}>
                                                        {userProviderModalityLabel(modality)}
                                                    </Tag>
                                                    <span className="max-w-[140px] truncate font-medium">{provider.name}</span>
                                                    <span className="text-[11px] text-muted-foreground">{provider.models?.length || 0} 个模型</span>
                                                    {!provider.enabled ? <Tag className="m-0">停用</Tag> : null}
                                                    <button type="button" className="ml-0.5 cursor-pointer border-0 bg-transparent p-0.5 text-muted-foreground hover:text-foreground" onClick={() => openEditProvider(provider)} aria-label="编辑">
                                                        <PencilLine className="size-3.5" />
                                                    </button>
                                                    <button
                                                        type="button"
                                                        className="cursor-pointer border-0 bg-transparent p-0.5 text-muted-foreground hover:text-destructive"
                                                        onClick={() =>
                                                            modal.confirm({
                                                                title: `删除接口「${provider.name}」？`,
                                                                content: "删除后，使用该接口下模型的节点需重新选择其他模型。",
                                                                okText: "确认删除",
                                                                cancelText: "取消",
                                                                okButtonProps: { danger: true },
                                                                onOk: () => deleteProviderMutation.mutateAsync(provider.id),
                                                            })
                                                        }
                                                        aria-label="删除"
                                                    >
                                                        <Trash2 className="size-3.5" />
                                                    </button>
                                                </div>
                                            );
                                        })}
                                    </div>
                                ) : null}
                            </div>
                        ) : null}

                        <div className="grid gap-4 md:grid-cols-4">
                            <Form.Item label="文本思考强度" extra="控制推理模型思考深度；不支持该参数的模型会自动忽略。" className="mb-4">
                                <Select value={config.textReasoningEffort} options={reasoningEffortOptions} onChange={(value) => updateConfig("textReasoningEffort", value)} />
                            </Form.Item>
                            <Form.Item label="文本上下文窗口" extra="控制画布 Agent 历史记忆轮数、画布文本读取与工具步骤保留上限。" className="mb-4">
                                <Select value={config.textContextWindow || "131072"} options={contextWindowOptions} onChange={(value) => updateConfig("textContextWindow", value)} />
                            </Form.Item>
                            <Form.Item label="最大输出 Token" extra="含思考过程与工具参数；若超出上游限制会自动降级适配。" className="mb-4">
                                <Select value={config.textMaxOutputTokens || "16384"} options={maxOutputTokenOptions} onChange={(value) => updateConfig("textMaxOutputTokens", value)} />
                            </Form.Item>
                            <Form.Item label="文本采样温度" extra="0–2，留空使用模型默认值。" className="mb-4">
                                <Input
                                    type="number"
                                    min={0}
                                    max={2}
                                    step={0.1}
                                    placeholder="模型默认"
                                    value={config.textTemperature}
                                    onChange={(event) => updateConfig("textTemperature", event.target.value)}
                                    onBlur={(event) => updateConfig("textTemperature", normalizeTemperatureInput(event.target.value))}
                                />
                            </Form.Item>
                        </div>

                        <div className="grid gap-4 md:grid-cols-4">
                            <Form.Item label="画布默认生图张数" extra="新建画布生图和配置节点默认使用，单个节点仍可单独覆盖。" className="mb-4">
                                <Input type="number" min={1} max={15} value={config.canvasImageCount} onChange={(event) => updateConfig("canvasImageCount", String(normalizeImageCount(event.target.value, 15, 3)))} />
                            </Form.Item>
                            <Form.Item label="默认音频类型" className="mb-4">
                                <Select
                                    value={config.audioKind || "speech"}
                                    options={[
                                        { label: "配音 TTS", value: "speech" },
                                        { label: "音乐生成", value: "music" },
                                        { label: "音效生成", value: "sfx" },
                                    ]}
                                    onChange={(value) => {
                                        const nextKind = value as "speech" | "music" | "sfx";
                                        updateConfig("audioKind", nextKind);
                                        const compatible = audioModelsForKind(modelConfig.audioModels, userTextProviders, nextKind);
                                        if (compatible.length && !compatible.includes(config.audioModel)) updateConfig("audioModel", compatible[0]);
                                    }}
                                />
                            </Form.Item>
                            <Form.Item label="默认音频声音" className="mb-4">
                                <Select value={config.audioVoice} options={audioVoiceOptions} onChange={(value) => updateConfig("audioVoice", value)} />
                            </Form.Item>
                            <Form.Item label="默认音频格式" className="mb-4">
                                <Select value={config.audioFormat} options={audioFormatOptions} onChange={(value) => updateConfig("audioFormat", value)} />
                            </Form.Item>
                            <Form.Item label="默认音频语速" className="mb-4">
                                <Input
                                    type="number"
                                    min={0.25}
                                    max={4}
                                    step={0.05}
                                    value={config.audioSpeed}
                                    onChange={(event) => updateConfig("audioSpeed", event.target.value)}
                                    onBlur={(event) => updateConfig("audioSpeed", normalizeAudioSpeedValue(event.target.value))}
                                />
                            </Form.Item>
                        </div>
                        <Form.Item label="默认音频指令" className="mb-4">
                            <Input.TextArea rows={2} value={config.audioInstructions} placeholder="例如：自然、温暖、适合旁白。" onChange={(event) => updateConfig("audioInstructions", event.target.value)} />
                        </Form.Item>
                    </Form>
                </div>
            </Modal>

            <UserProviderEditorModal
                open={providerModalOpen}
                defaultModality={providerDefaultModality}
                editing={editingProvider}
                onClose={() => {
                    setProviderModalOpen(false);
                    setEditingProvider(null);
                }}
                onSaved={handleProviderSaved}
            />
        </>
    );
}
