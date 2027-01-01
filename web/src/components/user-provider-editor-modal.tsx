"use client";

import { useMutation } from "@tanstack/react-query";
import { Alert, App, Button, Form, Input, Modal, Segmented, Select, Switch } from "antd";
import { AudioLines, MessageSquare, Mic2, Music2, PlugZap } from "lucide-react";
import { useEffect, useState } from "react";

import { normalizeUserProviderModality, saveUserTextProvider, testUserTextProvider, type SaveUserTextProviderPayload, type TestUserTextProviderResult, type UserProviderModality, type UserTextProvider } from "@/services/api/user-text-providers";
import { useConfigStore } from "@/stores/use-config-store";
import { useUserStore } from "@/stores/use-user-store";

type ProviderFormValues = {
    modality: UserProviderModality;
    name: string;
    baseUrl: string;
    apiKey?: string;
    models: string[];
    enabled: boolean;
};

type ProviderPreset = {
    label: string;
    name: string;
    baseUrl: string;
    exampleModel: string;
};

const TEXT_PRESETS: ProviderPreset[] = [
    { label: "OpenAI", name: "OpenAI", baseUrl: "https://api.openai.com/v1", exampleModel: "gpt-4.1" },
    { label: "DeepSeek", name: "DeepSeek", baseUrl: "https://api.deepseek.com/v1", exampleModel: "deepseek-chat" },
    { label: "OpenRouter", name: "OpenRouter", baseUrl: "https://openrouter.ai/api/v1", exampleModel: "anthropic/claude-sonnet-4" },
    { label: "硅基流动", name: "硅基流动", baseUrl: "https://api.siliconflow.cn/v1", exampleModel: "deepseek-ai/DeepSeek-V3" },
    { label: "通义千问", name: "通义千问", baseUrl: "https://dashscope.aliyuncs.com/compatible-mode/v1", exampleModel: "qwen-plus" },
    { label: "火山方舟", name: "火山方舟", baseUrl: "https://ark.cn-beijing.volces.com/api/v3", exampleModel: "" },
    { label: "智谱 GLM", name: "智谱 GLM", baseUrl: "https://open.bigmodel.cn/api/paas/v4", exampleModel: "glm-4.5" },
];

const AUDIO_PRESETS: ProviderPreset[] = [
    { label: "OpenAI TTS", name: "OpenAI TTS", baseUrl: "https://api.openai.com/v1", exampleModel: "gpt-4o-mini-tts" },
    { label: "OpenAI tts-1", name: "OpenAI tts-1", baseUrl: "https://api.openai.com/v1", exampleModel: "tts-1" },
    { label: "硅基流动 CosyVoice", name: "硅基流动语音", baseUrl: "https://api.siliconflow.cn/v1", exampleModel: "FunAudioLLM/CosyVoice2-0.5B" },
];

export function UserProviderEditorModal({
    open,
    defaultModality = "text",
    editing = null,
    onClose,
    onSaved,
}: {
    open: boolean;
    defaultModality?: UserProviderModality;
    editing?: UserTextProvider | null;
    onClose: () => void;
    onSaved?: (saved: UserTextProvider, isCreate: boolean) => void;
}) {
    const { message } = App.useApp();
    const token = useUserStore((state) => state.token);
    const setUserTextProviders = useConfigStore((state) => state.setUserTextProviders);
    const [form] = Form.useForm<ProviderFormValues>();
    const [modality, setModality] = useState<UserProviderModality>(defaultModality);
    const [discoveredModels, setDiscoveredModels] = useState<string[]>([]);
    const [testResult, setTestResult] = useState<{ type: "success" | "error"; text: string } | null>(null);

    useEffect(() => {
        if (!open) return;
        const nextModality = editing ? normalizeUserProviderModality(editing.modality) : defaultModality;
        setModality(nextModality);
        setDiscoveredModels(editing?.models || []);
        setTestResult(null);
        form.setFieldsValue({
            modality: nextModality,
            name: editing?.name || "",
            baseUrl: editing?.baseUrl || "",
            apiKey: "",
            models: editing?.models || [],
            enabled: editing ? editing.enabled : true,
        });
    }, [defaultModality, editing, form, open]);

    const saveMutation = useMutation({
        mutationFn: (payload: SaveUserTextProviderPayload) => saveUserTextProvider(token, payload),
        onSuccess: (saved) => {
            const current = useConfigStore.getState().userTextProviders;
            const isCreate = !editing;
            const next = current.some((item) => item.id === saved.id) ? current.map((item) => (item.id === saved.id ? saved : item)) : [...current, saved];
            setUserTextProviders(next);
            onSaved?.(saved, isCreate);
            onClose();
            message.success(editing ? "自定义模型配置已更新" : "自定义模型配置已保存");
        },
        onError: (error) => message.error(error instanceof Error ? error.message : "保存失败"),
    });

    const testMutation = useMutation({
        mutationFn: (payload: { id?: string; modality?: UserProviderModality; baseUrl?: string; apiKey?: string; model?: string }) => testUserTextProvider(token, payload),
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

    const presets = modality === "audio" ? AUDIO_PRESETS : modality === "text" ? TEXT_PRESETS : [];
    const modalityTitle = modality === "audio" ? "配音模型（OpenAI TTS 兼容）" : modality === "music" ? "音乐模型（/audio/music 兼容）" : modality === "sfx" ? "音效模型（/audio/sfx 兼容）" : "文本模型（OpenAI 兼容）";
    const modalityHint =
        modality === "audio"
            ? "上游使用标准 POST /audio/speech 协议并直接返回音频二进制；Base URL 只需填写公共前缀（如 https://api.openai.com/v1）。"
            : modality === "music"
              ? "上游需提供 POST /audio/music：请求 JSON 包含 model、prompt、response_format，直接返回音频二进制；Base URL 填公共前缀。"
              : modality === "sfx"
                ? "上游需提供 POST /audio/sfx：请求 JSON 包含 model、prompt、response_format，直接返回音频二进制；Base URL 填公共前缀。"
                : "支持带 /v1、/api/v3、/api/paas/v4 等路径前缀；仅允许公网 http/https 地址。";

    const applyPreset = (preset: ProviderPreset) => {
        const currentModels = form.getFieldValue("models") || [];
        form.setFieldsValue({
            name: preset.name,
            baseUrl: preset.baseUrl,
            ...(preset.exampleModel && currentModels.length === 0 ? { models: [preset.exampleModel] } : {}),
        });
        setTestResult(null);
    };

    const handleTest = () => {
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
            modality,
            baseUrl,
            apiKey: apiKey || undefined,
            model: firstModel || undefined,
        });
    };

    const handleSubmit = (values: ProviderFormValues) => {
        const cleanedModels = Array.from(new Set((values.models || []).map((item) => item.trim()).filter(Boolean)));
        if (!cleanedModels.length) {
            message.warning("请至少添加一个模型 ID");
            return;
        }
        saveMutation.mutate({
            id: editing?.id,
            modality,
            name: values.name.trim(),
            baseUrl: values.baseUrl.trim(),
            apiKey: values.apiKey?.trim() || undefined,
            models: cleanedModels,
            enabled: values.enabled !== false,
        });
    };

    return (
        <Modal
            title={editing ? `编辑自定义接口 · ${editing.name}` : `接入自有${modalityTitle}`}
            open={open}
            width={640}
            centered
            destroyOnHidden
            zIndex={1050}
            onCancel={onClose}
            footer={[
                <Button key="test" icon={<PlugZap className="size-4" />} loading={testMutation.isPending} onClick={handleTest}>
                    {modality === "text" ? "测试连接 / 拉取模型" : modality === "audio" ? "测试连接（试生成配音）" : "测试连接（试生成）"}
                </Button>,
                <Button key="cancel" onClick={onClose}>
                    取消
                </Button>,
                <Button key="save" type="primary" loading={saveMutation.isPending} onClick={() => form.submit()}>
                    保存配置
                </Button>,
            ]}
        >
            <div className="mb-4 flex flex-col gap-3">
                <div className="flex flex-col gap-2">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                        <span className="text-xs text-muted-foreground">接口类型：</span>
                        <Segmented
                            value={modality}
                            block
                            onChange={(value) => {
                                const next = value as UserProviderModality;
                                setModality(next);
                                form.setFieldValue("modality", next);
                                setDiscoveredModels([]);
                                setTestResult(null);
                            }}
                            options={[
                                {
                                    value: "text",
                                    label: (
                                        <span className="inline-flex items-center gap-1.5">
                                            <MessageSquare className="size-3.5" />
                                            文本
                                        </span>
                                    ),
                                },
                                {
                                    value: "audio",
                                    label: (
                                        <span className="inline-flex items-center gap-1.5">
                                            <Mic2 className="size-3.5" />
                                            配音 TTS
                                        </span>
                                    ),
                                },
                                {
                                    value: "music",
                                    label: (
                                        <span className="inline-flex items-center gap-1.5">
                                            <Music2 className="size-3.5" />
                                            音乐
                                        </span>
                                    ),
                                },
                                {
                                    value: "sfx",
                                    label: (
                                        <span className="inline-flex items-center gap-1.5">
                                            <AudioLines className="size-3.5" />
                                            音效
                                        </span>
                                    ),
                                },
                            ]}
                        />
                    </div>
                    <div className="text-xs leading-5 text-muted-foreground">{modalityHint}</div>
                </div>

                {!editing && presets.length > 0 ? (
                    <div>
                        <div className="mb-1.5 text-xs text-muted-foreground">常用服务商快速填入：</div>
                        <div className="flex flex-wrap gap-1.5">
                            {presets.map((preset) => (
                                <Button key={preset.label} size="small" onClick={() => applyPreset(preset)}>
                                    {preset.label}
                                </Button>
                            ))}
                        </div>
                    </div>
                ) : null}
            </div>

            <Form form={form} layout="vertical" requiredMark={false} onFinish={handleSubmit}>
                <Form.Item label="接口名称" name="name" rules={[{ required: true, message: "请填写接口名称" }]} className="mb-3">
                    <Input placeholder={modality === "audio" ? "例如：OpenAI TTS / 硅基流动语音" : modality === "music" ? "例如：我的音乐生成接口" : modality === "sfx" ? "例如：我的音效生成接口" : "例如：DeepSeek 官方 / 我的中转站"} maxLength={50} />
                </Form.Item>
                <Form.Item label="Base URL" name="baseUrl" rules={[{ required: true, message: "请填写接口地址" }]} extra={modalityHint} className="mb-3">
                    <Input placeholder="https://api.openai.com/v1" maxLength={512} />
                </Form.Item>
                <Form.Item
                    label="API Key"
                    name="apiKey"
                    rules={editing ? [] : [{ required: true, message: "请填写 API Key" }]}
                    extra={editing ? `当前已加密保存（${editing.apiKeyHint}），留空表示不修改。` : "仅在服务端 AES-256-GCM 加密存储，不写入浏览器本地存储，保存后不会再回显明文。"}
                    className="mb-3"
                >
                    <Input.Password placeholder={editing ? "留空则保持原 API Key 不变" : "sk-..."} autoComplete="new-password" maxLength={512} />
                </Form.Item>
                <Form.Item
                    label="可用模型 ID"
                    name="models"
                    rules={[{ required: true, message: "请至少填写或选择一个模型 ID" }]}
                    extra={modality === "text" ? "可手动输入模型 ID 后回车，或点击下方「测试连接 / 拉取模型」自动获取上游模型列表后勾选。" : "可手动输入模型 ID 后回车。音频接口一般不提供模型列表；点击测试连接会发起一次真实试生成，可能产生服务商费用。"}
                    className="mb-3"
                >
                    <Select
                        mode="tags"
                        tokenSeparators={[",", "，", "\n"]}
                        placeholder={modality === "audio" ? "例如：gpt-4o-mini-tts、tts-1" : modality === "music" ? "例如：my-music-v1" : modality === "sfx" ? "例如：my-sfx-v1" : "例如：deepseek-chat、gpt-4.1、claude-sonnet-4"}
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
    );
}
