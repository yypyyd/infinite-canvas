"use client";

import { useMutation } from "@tanstack/react-query";
import { Alert, App, Button, Form, Input, Modal, Select, Switch, Tag } from "antd";
import { PlugZap, ShieldCheck } from "lucide-react";
import { useEffect, useState } from "react";

import { normalizeMcpAuthType, saveUserMCPServer, testUserMCPServer, type McpAuthType, type SaveUserMCPServerPayload, type TestUserMCPServerPayload, type TestUserMCPServerResult, type UserMCPServer } from "@/services/api/user-mcp-servers";
import { useUserStore } from "@/stores/use-user-store";

type MCPServerFormValues = {
    name: string;
    endpoint: string;
    authType: McpAuthType;
    authHeader?: string;
    credential?: string;
    enabled: boolean;
};

const MCP_PRESETS = [
    { label: "JSON2Video", name: "JSON2Video", endpoint: "https://mcp.json2video.com/mcp", authType: "bearer" as const, authHeader: "" },
    { label: "Shotstack", name: "Shotstack", endpoint: "https://mcp.shotstack.io/", authType: "header" as const, authHeader: "X-API-Key" },
];

const normalizeEndpoint = (value?: string) => (value || "").trim().replace(/\/+$/, "");

const authOptions = [
    { value: "none", label: "无需鉴权" },
    { value: "bearer", label: "API Key（Bearer）" },
    { value: "header", label: "自定义请求头" },
];

export function UserMCPServerEditorModal({ open, editing = null, onClose, onSaved }: { open: boolean; editing?: UserMCPServer | null; onClose: () => void; onSaved?: (saved: UserMCPServer, isCreate: boolean) => void }) {
    const { message } = App.useApp();
    const token = useUserStore((state) => state.token);
    const [form] = Form.useForm<MCPServerFormValues>();
    const authType = normalizeMcpAuthType(Form.useWatch("authType", form));
    const endpointValue = Form.useWatch("endpoint", form);
    const endpointChanged = Boolean(editing && normalizeEndpoint(endpointValue) !== normalizeEndpoint(editing.endpoint));
    const [testResult, setTestResult] = useState<TestUserMCPServerResult | null>(null);

    useEffect(() => {
        if (!open) return;
        setTestResult(null);
        form.setFieldsValue({
            name: editing?.name || "",
            endpoint: editing?.endpoint || "",
            authType: normalizeMcpAuthType(editing?.authType),
            authHeader: editing?.authHeader || "",
            credential: "",
            enabled: editing ? editing.enabled : true,
        });
    }, [editing, form, open]);

    const saveMutation = useMutation({
        mutationFn: (payload: SaveUserMCPServerPayload) => saveUserMCPServer(token, payload),
        onSuccess: (saved) => {
            onSaved?.(saved, !editing);
            onClose();
            message.success(editing ? "MCP 服务配置已更新" : "MCP 服务已接入，工具默认未启用");
        },
        onError: (error) => message.error(error instanceof Error ? error.message : "保存失败"),
    });

    const testMutation = useMutation({
        mutationFn: (payload: TestUserMCPServerPayload) => testUserMCPServer(token, payload),
        onSuccess: (result) => setTestResult(result),
        onError: (error) => {
            setTestResult(null);
            message.error(error instanceof Error ? error.message : "MCP 连接测试失败");
        },
    });

    const handleTest = () => {
        const values = form.getFieldsValue();
        const endpoint = (values.endpoint || "").trim();
        if (!endpoint) {
            message.warning("请先填写 MCP 服务地址");
            return;
        }
        const currentAuthType = normalizeMcpAuthType(values.authType);
        const credential = (values.credential || "").trim();
        const authHeaderChanged = currentAuthType === "header" && Boolean(editing) && (values.authHeader || "").trim().toLowerCase() !== (editing?.authHeader || "").trim().toLowerCase();
        const nextEndpointChanged = Boolean(editing && normalizeEndpoint(values.endpoint) !== normalizeEndpoint(editing.endpoint));
        if (currentAuthType !== "none" && !credential && (!editing || nextEndpointChanged || authHeaderChanged || normalizeMcpAuthType(editing.authType) !== currentAuthType)) {
            message.warning(nextEndpointChanged ? "修改服务地址后请重新填写鉴权凭据" : "请先填写鉴权凭据");
            return;
        }
        if (currentAuthType === "header" && !(values.authHeader || "").trim()) {
            message.warning("请填写自定义请求头名称");
            return;
        }
        setTestResult(null);
        testMutation.mutate({
            id: editing?.id,
            endpoint,
            authType: currentAuthType,
            authHeader: currentAuthType === "header" ? values.authHeader?.trim() : undefined,
            credential: credential || undefined,
        });
    };

    const handleSubmit = (values: MCPServerFormValues) => {
        const currentAuthType = normalizeMcpAuthType(values.authType);
        const credential = (values.credential || "").trim();
        const authHeaderChanged = currentAuthType === "header" && Boolean(editing) && (values.authHeader || "").trim().toLowerCase() !== (editing?.authHeader || "").trim().toLowerCase();
        const nextEndpointChanged = Boolean(editing && normalizeEndpoint(values.endpoint) !== normalizeEndpoint(editing.endpoint));
        if (currentAuthType !== "none" && !credential && (!editing || nextEndpointChanged || authHeaderChanged || normalizeMcpAuthType(editing.authType) !== currentAuthType)) {
            message.warning(nextEndpointChanged ? "修改服务地址后请重新填写鉴权凭据" : "请先填写鉴权凭据");
            return;
        }
        saveMutation.mutate({
            id: editing?.id,
            name: values.name.trim(),
            endpoint: values.endpoint.trim(),
            authType: currentAuthType,
            authHeader: currentAuthType === "header" ? values.authHeader?.trim() : undefined,
            credential: credential || undefined,
            enabled: values.enabled !== false,
        });
    };

    const applyPreset = (preset: (typeof MCP_PRESETS)[number]) => {
        form.setFieldsValue({ name: preset.name, endpoint: preset.endpoint, authType: preset.authType, authHeader: preset.authHeader });
        setTestResult(null);
    };

    return (
        <Modal
            title={editing ? `编辑 MCP 服务 · ${editing.name}` : "接入远程 MCP 服务"}
            open={open}
            width={680}
            centered
            destroyOnHidden
            zIndex={1050}
            onCancel={onClose}
            footer={[
                <Button key="test" icon={<PlugZap className="size-4" />} loading={testMutation.isPending} onClick={handleTest}>
                    测试连接 / 发现工具
                </Button>,
                <Button key="cancel" onClick={onClose}>
                    取消
                </Button>,
                <Button key="save" type="primary" loading={saveMutation.isPending} onClick={() => form.submit()}>
                    {editing ? "保存修改" : "保存并连接"}
                </Button>,
            ]}
        >
            {!editing ? (
                <div className="mb-4">
                    <div className="mb-1.5 text-xs text-muted-foreground">常用服务快速填入（已按官方文档预填鉴权方式，填入 API Key 即可）：</div>
                    <div className="flex flex-wrap gap-1.5">
                        {MCP_PRESETS.map((preset) => (
                            <Button key={preset.label} size="small" onClick={() => applyPreset(preset)}>
                                {preset.label}
                            </Button>
                        ))}
                    </div>
                </div>
            ) : null}

            <Form form={form} layout="vertical" requiredMark={false} onFinish={handleSubmit}>
                <Form.Item label="服务名称" name="name" rules={[{ required: true, message: "请填写服务名称" }]} className="mb-3">
                    <Input placeholder="例如：Shotstack 云端剪辑" maxLength={50} />
                </Form.Item>
                <Form.Item label="MCP 服务地址" name="endpoint" rules={[{ required: true, message: "请填写 MCP 服务地址" }]} extra="仅支持 HTTPS 公网地址，并需支持 Streamable HTTP 协议；修改服务地址后需重新填写鉴权凭据。" className="mb-3">
                    <Input placeholder="https://example.com/mcp" maxLength={1024} />
                </Form.Item>
                <Form.Item label="鉴权方式" name="authType" className="mb-3">
                    <Select options={authOptions} />
                </Form.Item>
                {authType === "header" ? (
                    <Form.Item label="自定义请求头名称" name="authHeader" rules={[{ required: true, message: "请填写自定义请求头名称" }]} extra="例如 Shotstack 可填写 x-api-key；系统保留请求头不允许使用。" className="mb-3">
                        <Input placeholder="X-API-Key" maxLength={64} />
                    </Form.Item>
                ) : null}
                {authType !== "none" ? (
                    <Form.Item
                        label={authType === "bearer" ? "API Key" : "请求头值"}
                        name="credential"
                        rules={editing && normalizeMcpAuthType(editing.authType) === authType && !endpointChanged ? [] : [{ required: true, message: "请填写鉴权凭据" }]}
                        extra={
                            editing?.credentialHint
                                ? `当前已加密保存（${editing.credentialHint}）；修改服务地址、鉴权方式或请求头后需重新填写${endpointChanged ? "" : "，留空表示保持不变"}。`
                                : "仅在服务端 AES-256-GCM 加密保存，不写入浏览器本地存储，保存后不再回显明文。"
                        }
                        className="mb-3"
                    >
                        <Input.Password placeholder={editing?.credentialHint && !endpointChanged ? "留空则保持原凭据不变" : "填写你的 API Key 或 Token"} autoComplete="new-password" maxLength={2048} />
                    </Form.Item>
                ) : null}
                <Form.Item label="启用状态" name="enabled" valuePropName="checked" className="mb-2">
                    <Switch checkedChildren="启用" unCheckedChildren="停用" />
                </Form.Item>
            </Form>

            <div className="mt-3 flex items-start gap-2 rounded-xl border border-border bg-muted/40 px-3.5 py-3 text-xs leading-5 text-muted-foreground">
                <ShieldCheck className="mt-0.5 size-4 shrink-0 text-primary" />
                <span>发现的工具默认全部关闭，保存后在服务列表中逐项开启。当前仅支持无需鉴权、Bearer 或自定义请求头等静态凭据，OAuth 登录型服务暂不支持。图片、视频生成类工具会被强制禁止，扩展中心不会绕过平台内置生成渠道。</span>
            </div>

            {testMutation.isPending ? <div className="mt-3 text-xs text-muted-foreground">正在连接远程 MCP 服务并读取工具列表…</div> : null}
            {testResult ? (
                <div className="mt-3 rounded-xl border border-border bg-muted/30 p-3">
                    <Alert
                        type="success"
                        showIcon
                        title={`${testResult.message}（${testResult.latencyMs}ms）`}
                        description={testResult.serverName ? `服务：${testResult.serverName}${testResult.serverVersion ? ` v${testResult.serverVersion}` : ""}` : undefined}
                    />
                    {testResult.tools.length ? (
                        <div className="thin-scrollbar mt-3 max-h-56 space-y-2 overflow-y-auto pr-1">
                            {testResult.tools.map((tool) => (
                                <div key={tool.name} className="rounded-lg border border-border bg-card px-3 py-2">
                                    <div className="flex flex-wrap items-center gap-1.5">
                                        <span className="break-all font-mono text-xs font-medium">{tool.name}</span>
                                        {tool.blocked ? (
                                            <Tag className="m-0" color="red">
                                                禁止启用
                                            </Tag>
                                        ) : tool.readOnly ? (
                                            <Tag className="m-0" color="blue">
                                                只读
                                            </Tag>
                                        ) : null}
                                    </div>
                                    {(tool.title || tool.description) && <div className="mt-1 text-xs leading-5 text-muted-foreground">{tool.title || tool.description}</div>}
                                    {tool.blocked && tool.blockedReason ? <div className="mt-1 text-xs text-red-500">{tool.blockedReason}</div> : null}
                                </div>
                            ))}
                        </div>
                    ) : (
                        <div className="mt-3 text-xs text-muted-foreground">服务连接成功，但没有发现可用工具。</div>
                    )}
                </div>
            ) : null}
        </Modal>
    );
}
