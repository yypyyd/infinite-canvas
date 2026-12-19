"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Alert, App, Button, Card, Empty, Form, Input, Modal, Select, Skeleton, Switch, Tag } from "antd";
import { Check, Cpu, PencilLine, PlugZap, Plus, ShieldCheck, Sparkles, Trash2 } from "lucide-react";
import { useState } from "react";

import {
    deleteUserTextProvider,
    fetchUserTextProviders,
    formatUserTextModelId,
    saveUserTextProvider,
    testUserTextProvider,
    type SaveUserTextProviderPayload,
    type TestUserTextProviderResult,
    type UserTextProvider,
} from "@/services/api/user-text-providers";
import { useConfigStore, useEffectiveConfig } from "@/stores/use-config-store";
import { useUserStore } from "@/stores/use-user-store";

type ProviderFormValues = {
    name: string;
    baseUrl: string;
    apiKey?: string;
    models: string[];
    enabled: boolean;
};

const PROVIDER_PRESETS = [
    { label: "OpenAI", name: "OpenAI", baseUrl: "https://api.openai.com/v1", exampleModel: "gpt-4.1" },
    { label: "DeepSeek", name: "DeepSeek", baseUrl: "https://api.deepseek.com/v1", exampleModel: "deepseek-chat" },
    { label: "OpenRouter", name: "OpenRouter", baseUrl: "https://openrouter.ai/api/v1", exampleModel: "anthropic/claude-sonnet-4" },
    { label: "硅基流动", name: "硅基流动", baseUrl: "https://api.siliconflow.cn/v1", exampleModel: "deepseek-ai/DeepSeek-V3" },
    { label: "通义千问", name: "通义千问", baseUrl: "https://dashscope.aliyuncs.com/compatible-mode/v1", exampleModel: "qwen-plus" },
    { label: "火山方舟", name: "火山方舟", baseUrl: "https://ark.cn-beijing.volces.com/api/v3", exampleModel: "" },
    { label: "智谱 GLM", name: "智谱 GLM", baseUrl: "https://open.bigmodel.cn/api/paas/v4", exampleModel: "glm-4.5" },
];

export function TextProviderSection() {
    const { message, modal } = App.useApp();
    const queryClient = useQueryClient();
    const token = useUserStore((state) => state.token);
    const userId = useUserStore((state) => state.user?.id || "");
    const effectiveConfig = useEffectiveConfig();
    const updateConfig = useConfigStore((state) => state.updateConfig);
    const setUserTextProviders = useConfigStore((state) => state.setUserTextProviders);

    const [form] = Form.useForm<ProviderFormValues>();
    const [editorOpen, setEditorOpen] = useState(false);
    const [editing, setEditing] = useState<UserTextProvider | null>(null);
    const [discoveredModels, setDiscoveredModels] = useState<string[]>([]);
    const [testResult, setTestResult] = useState<{ type: "success" | "error"; text: string } | null>(null);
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

    const saveMutation = useMutation({
        mutationFn: (payload: SaveUserTextProviderPayload) => saveUserTextProvider(token, payload),
        onSuccess: (saved) => {
            syncProviders((items) => {
                const exists = items.some((item) => item.id === saved.id);
                return exists ? items.map((item) => (item.id === saved.id ? saved : item)) : [...items, saved];
            });
            setEditorOpen(false);
            setEditing(null);
            setDiscoveredModels([]);
            setTestResult(null);
            form.resetFields();
            message.success(editing ? "自有文本模型配置已更新" : "自有文本模型配置已保存");
        },
        onError: (error) => message.error(error instanceof Error ? error.message : "保存失败"),
    });

    const toggleMutation = useMutation({
        mutationFn: (item: UserTextProvider) => {
            setTogglingRowId(item.id);
            return saveUserTextProvider(token, {
                id: item.id,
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
            message.success("自定义文本模型接口已删除");
        },
        onError: (error) => message.error(error instanceof Error ? error.message : "删除失败"),
    });

    const testMutation = useMutation({
        mutationFn: (payload: { id?: string; baseUrl?: string; apiKey?: string; model?: string }) => testUserTextProvider(token, payload),
        onSuccess: (result: TestUserTextProviderResult) => {
            if (result.models?.length) {
                setDiscoveredModels((prev) => Array.from(new Set([...result.models, ...prev])));
            }
            setTestResult({ type: "success", text: `${result.message}（${result.latencyMs}ms）` });
        },
        onError: (error) => {
            setTestResult({ type: "error", text: error instanceof Error ? error.message : "连接测试失败" });
        },
    });

    const openCreateModal = () => {
        setEditing(null);
        setDiscoveredModels([]);
        setTestResult(null);
        form.setFieldsValue({ name: "", baseUrl: "", apiKey: "", models: [], enabled: true });
        setEditorOpen(true);
    };

    const openEditModal = (item: UserTextProvider) => {
        setEditing(item);
        setDiscoveredModels(item.models || []);
        setTestResult(null);
        form.setFieldsValue({
            name: item.name,
            baseUrl: item.baseUrl,
            apiKey: "",
            models: item.models || [],
            enabled: item.enabled,
        });
        setEditorOpen(true);
    };

    const applyPreset = (preset: (typeof PROVIDER_PRESETS)[number]) => {
        const currentModels = form.getFieldValue("models") || [];
        form.setFieldsValue({
            name: preset.name,
            baseUrl: preset.baseUrl,
            ...(preset.exampleModel && currentModels.length === 0 ? { models: [preset.exampleModel] } : {}),
        });
        setTestResult(null);
    };

    const handleTestInModal = () => {
        const values = form.getFieldsValue();
        const baseUrl = (values.baseUrl || "").trim();
        const apiKey = (values.apiKey || "").trim();
        if (!baseUrl) {
            message.warning("请先填写 Base URL");
            return;
        }
        if (!editing && !apiKey) {
            message.warning("请先填写 API Key");
            return;
        }
        const firstModel = (values.models || []).map((item) => item.trim()).find(Boolean) || "";
        setTestResult(null);
        testMutation.mutate({
            id: editing?.id,
            baseUrl,
            apiKey: apiKey || undefined,
            model: firstModel || undefined,
        });
    };

    const handleQuickTestRow = async (item: UserTextProvider) => {
        setTestingRowId(item.id);
        try {
            const firstModel = item.models?.[0] || "";
            const result = await testUserTextProvider(token, { id: item.id, model: firstModel || undefined });
            message.success(`${item.name}：${result.message}（${result.latencyMs}ms）`);
        } catch (error) {
            message.error(error instanceof Error ? error.message : `${item.name} 连接失败`);
        } finally {
            setTestingRowId(null);
        }
    };

    const handleSubmit = (values: ProviderFormValues) => {
        const cleanedModels = Array.from(new Set((values.models || []).map((item) => item.trim()).filter(Boolean)));
        if (!cleanedModels.length) {
            message.warning("请至少添加一个模型 ID");
            return;
        }
        saveMutation.mutate({
            id: editing?.id,
            name: values.name.trim(),
            baseUrl: values.baseUrl.trim(),
            apiKey: values.apiKey?.trim() || undefined,
            models: cleanedModels,
            enabled: values.enabled !== false,
        });
    };

    const handleSetDefaultModel = (provider: UserTextProvider, modelName: string) => {
        if (!provider.enabled) {
            message.warning("请先启用该接口后再设为默认文本模型");
            return;
        }
        const fullId = formatUserTextModelId(provider.id, modelName);
        updateConfig("textModel", fullId);
        updateConfig("model", fullId);
        message.success(`已将「${modelName}」设为默认文本模型`);
    };

    const items = providersQuery.data || [];
    const activeTextModel = effectiveConfig.textModel;

    return (
        <>
            <Card>
                <div className="flex flex-col gap-3 border-b border-border pb-4 sm:flex-row sm:items-center sm:justify-between">
                    <div>
                        <h2 className="text-lg font-semibold">自有文本模型 (BYOK)</h2>
                        <p className="mt-1 text-sm text-muted-foreground">接入你自己的 OpenAI 兼容文本模型接口，可用于画布 Agent 与文本节点，调用不消耗平台算力。</p>
                    </div>
                    <Button type="primary" className="shrink-0" icon={<Plus className="size-4" />} disabled={items.length >= 10} onClick={openCreateModal}>
                        添加接口
                    </Button>
                </div>

                <div className="mt-4 flex items-start gap-2.5 rounded-xl border border-border bg-muted/40 px-4 py-3 text-xs leading-5 text-muted-foreground">
                    <ShieldCheck className="mt-0.5 size-4 shrink-0 text-primary" />
                    <div>你的 API Key 仅在服务端使用 AES-256-GCM 加密保存，不写入浏览器本地存储，保存后不再回显明文。自有模型仅限当前账号用于文本对话与画布 Agent（支持工具调用的模型可完整驱动画布自动化）。</div>
                </div>

                <div className="mt-5">
                    {providersQuery.isLoading ? (
                        <Skeleton active />
                    ) : providersQuery.isError ? (
                        <Empty className="py-10" image={Empty.PRESENTED_IMAGE_SIMPLE} description="自有文本模型配置读取失败" />
                    ) : items.length === 0 ? (
                        <Empty className="py-10" image={Empty.PRESENTED_IMAGE_SIMPLE} description="还没有配置自有文本模型接口">
                            <Button type="primary" icon={<Plus className="size-4" />} onClick={openCreateModal}>
                                立即接入第一个接口
                            </Button>
                        </Empty>
                    ) : (
                        <div className="flex flex-col gap-3">
                            {items.map((item) => (
                                <div key={item.id} className="rounded-xl border border-border p-4 transition-colors hover:border-primary/35">
                                    <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
                                        <div className="min-w-0 flex-1">
                                            <div className="flex flex-wrap items-center gap-2">
                                                <span className="inline-flex items-center gap-1.5 text-base font-semibold">
                                                    <Cpu className="size-4 text-primary" />
                                                    {item.name}
                                                </span>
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
                                            <Button size="small" icon={<PlugZap className="size-3.5" />} loading={testingRowId === item.id} onClick={() => void handleQuickTestRow(item)}>
                                                测试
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
                                                        content: "删除后，使用该接口下模型的画布节点需重新选择其他文本模型。",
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
                                            const isDefault = activeTextModel === fullId;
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
                            ))}
                        </div>
                    )}
                </div>
            </Card>

            <Modal
                title={editing ? `编辑自有文本模型 · ${editing.name}` : "接入自有文本模型 (OpenAI 兼容)"}
                open={editorOpen}
                width={640}
                centered
                destroyOnHidden
                onCancel={() => {
                    setEditorOpen(false);
                    setEditing(null);
                    setTestResult(null);
                }}
                footer={[
                    <Button key="test" icon={<PlugZap className="size-4" />} loading={testMutation.isPending} onClick={handleTestInModal}>
                        测试连接 / 拉取模型
                    </Button>,
                    <Button key="cancel" onClick={() => setEditorOpen(false)}>
                        取消
                    </Button>,
                    <Button key="save" type="primary" loading={saveMutation.isPending} onClick={() => form.submit()}>
                        保存配置
                    </Button>,
                ]}
            >
                {!editing ? (
                    <div className="mb-4">
                        <div className="mb-2 text-xs text-muted-foreground">常用服务商快速填入：</div>
                        <div className="flex flex-wrap gap-1.5">
                            {PROVIDER_PRESETS.map((preset) => (
                                <Button key={preset.label} size="small" onClick={() => applyPreset(preset)}>
                                    {preset.label}
                                </Button>
                            ))}
                        </div>
                    </div>
                ) : null}

                <Form form={form} layout="vertical" requiredMark={false} onFinish={handleSubmit}>
                    <Form.Item label="接口名称" name="name" rules={[{ required: true, message: "请填写接口名称" }]} className="mb-3">
                        <Input placeholder="例如：DeepSeek 官方 / 我的中转站" maxLength={50} />
                    </Form.Item>
                    <Form.Item label="Base URL" name="baseUrl" rules={[{ required: true, message: "请填写 OpenAI 兼容接口地址" }]} extra="支持带 /v1、/api/v3、/api/paas/v4 等路径前缀；仅允许公网 http/https 地址。" className="mb-3">
                        <Input placeholder="https://api.openai.com/v1" maxLength={512} />
                    </Form.Item>
                    <Form.Item
                        label="API Key"
                        name="apiKey"
                        rules={editing ? [] : [{ required: true, message: "请填写 API Key" }]}
                        extra={editing ? `当前已加密保存（${editing.apiKeyHint}），留空表示不修改。` : "仅在服务端加密存储，保存后不会再回显明文。"}
                        className="mb-3"
                    >
                        <Input.Password placeholder={editing ? "留空则保持原 API Key 不变" : "sk-..."} autoComplete="new-password" maxLength={512} />
                    </Form.Item>
                    <Form.Item label="可用模型 ID" name="models" rules={[{ required: true, message: "请至少填写或选择一个模型 ID" }]} extra="可手动输入模型 ID 后回车，或点击下方「测试连接 / 拉取模型」自动获取上游模型列表后勾选。" className="mb-3">
                        <Select
                            mode="tags"
                            tokenSeparators={[",", "，", "\n"]}
                            placeholder="例如：deepseek-chat、gpt-4.1、claude-sonnet-4"
                            options={discoveredModels.map((item) => ({ label: item, value: item }))}
                            showSearch
                            allowClear
                            maxTagCount="responsive"
                        />
                    </Form.Item>
                    <Form.Item label="启用状态" name="enabled" valuePropName="checked" className="mb-2">
                        <Switch checkedChildren="启用" unCheckedChildren="停用" />
                    </Form.Item>
                </Form>

                {testResult ? <Alert className="mt-3" type={testResult.type} showIcon title={testResult.text} /> : null}
            </Modal>
        </>
    );
}
