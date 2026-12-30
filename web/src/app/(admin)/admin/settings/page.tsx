"use client";

import { CheckCircleOutlined, DeleteOutlined, FormatPainterOutlined, PlusOutlined, ReloadOutlined, SaveOutlined } from "@ant-design/icons";
import { json } from "@codemirror/lang-json";
import { App, Button, Card, Col, Flex, Form, Input, InputNumber, Row, Segmented, Select, Space, Switch, Table, Tag, Typography } from "antd";
import dynamic from "next/dynamic";
import { Activity, Boxes, HandCoins, HardDrive, Mail, Megaphone, RefreshCw, ShieldAlert, ShieldCheck, WalletCards } from "lucide-react";
import ContentSafetyPanel from "../account-pool/banned-words/banned-words-panel";
import { useEffect, useState } from "react";
import { EditorView } from "@uiw/react-codemirror";

import { fetchAdminSettings, saveAdminSettings, type AdminChannelModel, type AdminManagedModel, type AdminModelChannel, type AdminPricingRule, type AdminSettings } from "@/services/api/admin";
import { useUserStore } from "@/stores/use-user-store";
import { AccessAndRegistrationSettingsEditor, OperationsAlertSettingsEditor, OperationSettingsEditor } from "./components/operation-settings-editor";
import { EmailSettingsEditor } from "./components/email-settings-editor";
import { PaymentSettingsEditor } from "./components/payment-settings-editor";
import { ReferralSettingsEditor } from "./components/referral-settings-editor";
import { StorageSettingsEditor } from "./components/storage-settings-editor";
import { inferModelModality, inferModelOperations, normalizeModelOperations } from "../model-capabilities";

const CodeMirror = dynamic(() => import("@uiw/react-codemirror"), { ssr: false });
const jsonEditorTheme = EditorView.theme({
    "&": { backgroundColor: "var(--ant-color-bg-container)", color: "var(--ant-color-text)" },
    ".cm-content": { caretColor: "var(--ant-color-text)", padding: "12px 0" },
    ".cm-line": { padding: "0 18px" },
    ".cm-gutters": { backgroundColor: "var(--ant-color-fill-quaternary)", borderRight: "1px solid var(--ant-color-border)", color: "var(--ant-color-text-tertiary)" },
    ".cm-activeLine": { backgroundColor: "var(--ant-color-fill-quaternary)" },
    ".cm-activeLineGutter": { backgroundColor: "var(--ant-color-fill-quaternary)", color: "var(--ant-color-text)" },
    ".cm-cursor": { borderLeftColor: "var(--ant-color-text)" },
    ".cm-selectionBackground, &.cm-focused .cm-selectionBackground": { backgroundColor: "var(--ant-control-item-bg-active)" },
    ".cm-foldPlaceholder": { backgroundColor: "var(--ant-color-fill-quaternary)", border: "1px solid var(--ant-color-border)", color: "var(--ant-color-text-tertiary)" },
    "&.cm-focused": { outline: "none" },
});

const emptySettings: AdminSettings = {
    public: {
        modelChannel: {
            availableModels: [],
            models: [],
            pricingRules: [],
            groupRatios: { default: 1 },
            modelAspectRatios: {},
            defaultModel: "",
            defaultImageModel: "",
            defaultVideoModel: "",
            defaultTextModel: "",
            systemPrompt: "",
        },
        auth: { allowRegister: true, emailVerification: true, emailDomainRestriction: false, emailDomains: [], newUserReward: false, newUserRewardCredits: 0 },
        access: { blockChina: false },
        announcements: { enabled: false, items: [] },
        checkIn: { enabled: false, reward: false, rewardCredits: 0 },
        api: {
            keyConcurrency: 3,
            webConcurrency: 5,
            apiKeyEnabled: true,
            webBillingRatio: 1,
            webVideoBillingRatio: null,
            apiKeyBillingRatio: 1,
        },
    },
    private: {
        channels: [],
        protocolTemplates: [],
        storage: { driver: "local", retentionDays: 0, maxAgeDays: 0, localPath: "data/user-files", qiniuAccessKey: "", qiniuSecretKey: "", qiniuBucket: "", qiniuRegion: "as0", qiniuDownloadDomain: "", qiniuSecretKeyConfigured: false },
        promptSync: { enabled: true, cron: "*/5 * * * *" },
        email: { smtpHost: "", smtpPort: 587, smtpUsername: "", smtpPassword: "", smtpFromEmail: "", smtpFromName: "幻图", smtpSecurity: "starttls", passwordConfigured: false },
        payment: {
            enabled: false,
            provider: "epay",
            gatewayUrl: "https://www.ezfpy.cn",
            channelId: "",
            merchantId: "",
            merchantKey: "",
            merchantKeyConfigured: false,
            siteName: "幻图",
            productName: "余额充值",
            methods: ["alipay", "wxpay"],
            packages: [],
            creditsPerYuan: 0,
        },
        referral: { enabled: false, commissionRate: 0, registerRewardCredits: 20 },
        operationsAlerts: {
            enabled: true,
            batchQueuedThreshold: 100,
            batchExpiredLeasesThreshold: 1,
            emailPendingThreshold: 50,
            emailFailedThreshold: 1,
            emailExpiredLeasesThreshold: 1,
            objectDeletionPendingThreshold: 100,
            objectDeletionFailedThreshold: 1,
            objectDeletionExpiredLeasesThreshold: 1,
        },
    },
};
type SettingsTabKey = "public" | "private";
type SettingsSectionKey = "models" | "access" | "content-safety" | "operations" | "payment" | "referral" | "storage" | "monitoring" | "email" | "sync";
type EditorMode = "visual" | "json";

const modelAspectRatioOptions = ["1:1", "3:2", "2:3", "4:3", "3:4", "16:9", "9:16", "21:9"];
const settingsSections = [
    {
        key: "models",
        label: (
            <span className="inline-flex items-center gap-2">
                <Boxes className="size-4" />
                模型默认设置
            </span>
        ),
    },
    {
        key: "access",
        label: (
            <span className="inline-flex items-center gap-2">
                <ShieldCheck className="size-4" />
                访问与注册
            </span>
        ),
    },
    {
        key: "content-safety",
        label: (
            <span className="inline-flex items-center gap-2">
                <ShieldAlert className="size-4" />
                内容安全
            </span>
        ),
    },
    {
        key: "operations",
        label: (
            <span className="inline-flex items-center gap-2">
                <Megaphone className="size-4" />
                运营设置
            </span>
        ),
    },
    {
        key: "payment",
        label: (
            <span className="inline-flex items-center gap-2">
                <WalletCards className="size-4" />
                支付充值
            </span>
        ),
    },
    {
        key: "referral",
        label: (
            <span className="inline-flex items-center gap-2">
                <HandCoins className="size-4" />
                邀请返佣
            </span>
        ),
    },
    {
        key: "storage",
        label: (
            <span className="inline-flex items-center gap-2">
                <HardDrive className="size-4" />
                文件存储
            </span>
        ),
    },
    {
        key: "monitoring",
        label: (
            <span className="inline-flex items-center gap-2">
                <Activity className="size-4" />
                运维告警
            </span>
        ),
    },
    {
        key: "email",
        label: (
            <span className="inline-flex items-center gap-2">
                <Mail className="size-4" />
                邮件服务
            </span>
        ),
    },
    {
        key: "sync",
        label: (
            <span className="inline-flex items-center gap-2">
                <RefreshCw className="size-4" />
                提示词同步
            </span>
        ),
    },
];

export default function AdminSettingsPage() {
    const token = useUserStore((state) => state.token);
    const { message } = App.useApp();
    const [form] = Form.useForm<AdminSettings>();
    const [activeSection, setActiveSection] = useState<SettingsSectionKey>("models");
    useEffect(() => {
        const params = new URLSearchParams(window.location.search);
        const section = params.get("section");
        if (section && ["models", "access", "content-safety", "operations", "payment", "referral", "storage", "monitoring", "email", "sync"].includes(section)) {
            setActiveSection(section as SettingsSectionKey);
        }
    }, []);
    const [editorMode, setEditorMode] = useState<Record<SettingsTabKey, EditorMode>>({ public: "visual", private: "visual" });
    const [jsonText, setJsonText] = useState<Record<SettingsTabKey, string>>({ public: "", private: "" });
    const [isLoading, setIsLoading] = useState(false);
    const [isSaving, setIsSaving] = useState(false);
    const rawPublicModels = Form.useWatch(["public", "modelChannel", "availableModels"], { form, preserve: true }) || [];
    const managedModels = Form.useWatch(["public", "modelChannel", "models"], { form, preserve: true }) || [];
    const managedIds = enabledManagedModelIds(managedModels);
    const availableSet = new Set(rawPublicModels);
    // Defaults / pickers only list models that are both catalog-enabled and in
    // public availableModels (channel-backed); disabled routes like firefly-video drop out.
    const publicModels = managedIds.length ? managedIds.filter((id) => availableSet.size === 0 || availableSet.has(id)) : rawPublicModels;
    const activeTab: SettingsTabKey = activeSection === "payment" || activeSection === "referral" || activeSection === "storage" || activeSection === "monitoring" || activeSection === "email" || activeSection === "sync" ? "private" : "public";
    const activeMode = editorMode[activeTab];
    const activeJsonText = jsonText[activeTab];
    const jsonError = activeMode === "json" ? getJsonError(activeJsonText) : "";

    const loadSettings = async () => {
        if (!token) return;
        setIsLoading(true);
        try {
            const data = normalizeSettings(await fetchAdminSettings(token));
            form.setFieldsValue(data);
            setJsonText({
                public: JSON.stringify(data.public, null, 2),
                private: JSON.stringify(data.private, null, 2),
            });
        } catch (error) {
            message.error(error instanceof Error ? error.message : "读取设置失败");
        } finally {
            setIsLoading(false);
        }
    };

    useEffect(() => {
        void loadSettings();
    }, [token]);

    const saveSettings = async () => {
        if (!token) return;
        try {
            await form.validateFields();
        } catch {
            message.error("请先修正表单中的配置错误");
            return;
        }
        const values = await collectSettings(form, editorMode, jsonText, message);
        if (!values) {
            return;
        }
        setIsSaving(true);
        try {
            const latest = await fetchAdminSettings(token);
            values.private.channels = latest.private.channels;
            values.private.protocolTemplates = latest.private.protocolTemplates;
            values.private.poolModelAliases = latest.private.poolModelAliases;
            values.public.modelChannel = {
                ...values.public.modelChannel,
                models: latest.public.modelChannel.models,
                pricingRules: latest.public.modelChannel.pricingRules,
                availableModels: latest.public.modelChannel.availableModels,
                modelAspectRatios: latest.public.modelChannel.modelAspectRatios,
            };
            const saved = normalizeSettings(await saveAdminSettings(token, values));
            const merged = mergeChannelApiKeys(values.private.channels, saved);
            form.setFieldsValue(merged);
            setJsonText({
                public: JSON.stringify(merged.public, null, 2),
                private: JSON.stringify(merged.private, null, 2),
            });
            message.success("已保存");
        } catch (error) {
            message.error(error instanceof Error ? error.message : "保存失败");
        } finally {
            setIsSaving(false);
        }
    };

    const toggleMode = (tab: SettingsTabKey, nextMode: EditorMode) => {
        if (nextMode === "json") {
            setJsonText((current) => ({
                ...current,
                [tab]: JSON.stringify(tab === "public" ? normalizePublicSetting(form.getFieldValue(["public"]) as Partial<AdminSettings["public"]>) : normalizePrivateSetting(form.getFieldValue(["private"]) as Partial<AdminSettings["private"]>), null, 2),
            }));
            setEditorMode((current) => ({ ...current, [tab]: nextMode }));
            return;
        }
        const parsed = parseTabJson(tab, jsonText[tab]);
        if (!parsed) {
            message.error("JSON 格式不正确");
            return;
        }
        form.setFieldsValue({ [tab]: parsed } as Partial<AdminSettings>);
        setEditorMode((current) => ({ ...current, [tab]: nextMode }));
    };

    const formatJson = (tab: SettingsTabKey) => {
        const parsed = parseTabJson(tab, jsonText[tab]);
        if (!parsed) {
            message.error("JSON 格式不正确");
            return;
        }
        setJsonText((current) => ({
            ...current,
            [tab]: JSON.stringify(parsed, null, 2),
        }));
    };

    return (
        <main className="p-6">
            <div className="mx-auto grid max-w-[1440px] items-start gap-5 lg:grid-cols-[224px_minmax(0,1fr)]">
                <aside className="rounded-2xl border border-border bg-card p-2.5 lg:sticky lg:top-6">
                    <div className="px-3 pb-2 pt-1 font-mono text-[10px] uppercase tracking-[0.18em] text-muted-foreground">设置分组</div>
                    <div className="hide-scrollbar flex gap-1 overflow-x-auto lg:flex-col">
                        {settingsSections.map((section) => {
                            const active = activeSection === section.key;
                            return (
                                <button
                                    key={section.key}
                                    type="button"
                                    aria-pressed={active}
                                    className={`flex shrink-0 items-center rounded-xl px-3 py-2.5 text-left transition lg:w-full ${active ? "bg-accent font-medium text-accent-foreground" : "text-muted-foreground hover:bg-muted hover:text-foreground"}`}
                                    onClick={() => {
                                        setActiveSection(section.key as SettingsSectionKey);
                                        const url = new URL(window.location.href);
                                        url.searchParams.set("section", section.key);
                                        window.history.replaceState(null, "", url);
                                    }}
                                >
                                    <span className="text-[13px] leading-none">{section.label}</span>
                                </button>
                            );
                        })}
                    </div>
                </aside>

                <Card variant="borderless">
                    {activeSection === "content-safety" ? (
                        <div>
                            <Typography.Paragraph type="secondary">违禁词与触发记录（号池网关内容安全）。</Typography.Paragraph>
                            <ContentSafetyPanel />
                        </div>
                    ) : null}
                    <div hidden={activeSection === "content-safety"}>
                        <Flex justify="space-between" align="center" gap={16} wrap style={{ marginBottom: 18 }}>
                            <Space wrap>
                                <Segmented
                                    value={activeMode}
                                    onChange={(value) => toggleMode(activeTab, value as EditorMode)}
                                    options={[
                                        { label: "可视化编辑", value: "visual" },
                                        { label: "手动编辑 JSON", value: "json" },
                                    ]}
                                />
                                {activeMode === "json" ? (
                                    <>
                                        {jsonError ? (
                                            <Tag color="error">{jsonError}</Tag>
                                        ) : (
                                            <Tag color="success" icon={<CheckCircleOutlined />}>
                                                JSON 格式正确
                                            </Tag>
                                        )}
                                        <Button icon={<FormatPainterOutlined />} onClick={() => formatJson(activeTab)}>
                                            格式化
                                        </Button>
                                    </>
                                ) : (
                                    <Typography.Text type="secondary" className="text-xs">
                                        {activeTab === "public" ? "这些配置会暴露给前端读取" : "这些配置只会在后台保存"}
                                    </Typography.Text>
                                )}
                            </Space>
                            <Space>
                                <Button icon={<ReloadOutlined />} loading={isLoading} onClick={() => void loadSettings()}>
                                    刷新
                                </Button>
                                <Button type="primary" icon={<SaveOutlined />} loading={isSaving} onClick={() => void saveSettings()}>
                                    保存设置
                                </Button>
                            </Space>
                        </Flex>

                        {activeMode === "json" ? (
                            <div>
                                <Typography.Paragraph type="secondary">模型目录、价格与供应源请在「供应源」保存；这里保存其他系统配置。</Typography.Paragraph>
                                <div style={{ overflow: "hidden", border: "1px solid var(--ant-color-border)", borderRadius: 6 }}>
                                    <CodeMirror
                                        value={activeJsonText}
                                        height="520px"
                                        extensions={[json(), jsonEditorTheme]}
                                        basicSetup={{ foldGutter: true, lineNumbers: true, highlightActiveLine: true, highlightActiveLineGutter: true }}
                                        theme="none"
                                        onChange={(value) => setJsonText((current) => ({ ...current, [activeTab]: value }))}
                                        style={{ fontSize: 13 }}
                                    />
                                </div>
                            </div>
                        ) : (
                            <Form form={form} layout="vertical" initialValues={emptySettings} requiredMark={false}>
                                {activeSection === "models" ? (
                                    <Row gutter={16}>
                                        <Col span={24} className="mb-4">
                                            <Button href="/admin/models">管理供应源、模型与计费 →</Button>
                                        </Col>
                                        <Col span={24}>
                                            <Form.Item name={["public", "modelChannel", "groupRatios"]} label="用户分组倍率" extra="最终扣费会乘以用户所属分组倍率；未命中的分组会使用 default。">
                                                <GroupRatioEditor />
                                            </Form.Item>
                                        </Col>
                                        <Col xs={24} md={6}>
                                            <Form.Item name={["public", "modelChannel", "defaultModel"]} label="默认模型">
                                                <Select showSearch allowClear options={publicModels.map((item) => ({ label: item, value: item }))} />
                                            </Form.Item>
                                        </Col>
                                        <Col xs={24} md={6}>
                                            <Form.Item name={["public", "modelChannel", "defaultImageModel"]} label="默认图片模型">
                                                <Select showSearch allowClear options={publicModels.map((item) => ({ label: item, value: item }))} />
                                            </Form.Item>
                                        </Col>
                                        <Col xs={24} md={6}>
                                            <Form.Item name={["public", "modelChannel", "defaultVideoModel"]} label="默认视频模型">
                                                <Select showSearch allowClear options={publicModels.map((item) => ({ label: item, value: item }))} />
                                            </Form.Item>
                                        </Col>
                                        <Col xs={24} md={6}>
                                            <Form.Item name={["public", "modelChannel", "defaultTextModel"]} label="默认文本模型">
                                                <Select showSearch allowClear options={publicModels.map((item) => ({ label: item, value: item }))} />
                                            </Form.Item>
                                        </Col>
                                        <Col span={24}>
                                            <Form.Item name={["public", "modelChannel", "systemPrompt"]} label="系统提示词">
                                                <Input.TextArea rows={4} />
                                            </Form.Item>
                                        </Col>
                                    </Row>
                                ) : activeSection === "access" ? (
                                    <AccessAndRegistrationSettingsEditor />
                                ) : activeSection === "operations" ? (
                                    <OperationSettingsEditor />
                                ) : activeSection === "payment" ? (
                                    <PaymentSettingsEditor />
                                ) : activeSection === "referral" ? (
                                    <ReferralSettingsEditor />
                                ) : activeSection === "storage" ? (
                                    <StorageSettingsEditor />
                                ) : activeSection === "monitoring" ? (
                                    <OperationsAlertSettingsEditor />
                                ) : activeSection === "email" ? (
                                    <EmailSettingsEditor />
                                ) : (
                                    <Card size="small" title="提示词定时同步">
                                        <Row gutter={16} align="middle">
                                            <Col xs={24} md={8}>
                                                <Form.Item name={["private", "promptSync", "enabled"]} label="开启定时同步" valuePropName="checked">
                                                    <Switch />
                                                </Form.Item>
                                            </Col>
                                            <Col xs={24} md={16}>
                                                <Form.Item name={["private", "promptSync", "cron"]} label="Cron 表达式" extra="默认每 5 分钟同步内置 GitHub 远程提示词源">
                                                    <Input placeholder="*/5 * * * *" />
                                                </Form.Item>
                                            </Col>
                                        </Row>
                                    </Card>
                                )}
                            </Form>
                        )}
                    </div>
                </Card>
            </div>
        </main>
    );
}

function GroupRatioEditor({ value, onChange }: { value?: Record<string, number>; onChange?: (value: Record<string, number>) => void }) {
    const normalized = normalizeGroupRatios(value || {});
    const rows = Object.entries(normalized).map(([group, ratio]) => ({ group, ratio }));
    type GroupRatioRow = { group: string; ratio: number; _index: number };
    const tableRows: GroupRatioRow[] = rows.map((item, index) => ({ ...item, _index: index }));
    const updateRows = (nextRows: { group: string; ratio: number }[]) => {
        const next: Record<string, number> = {};
        for (const item of nextRows) {
            if (item.group.trim()) next[item.group.trim()] = Number(item.ratio) || 1;
        }
        onChange?.(normalizeGroupRatios(next));
    };
    return (
        <Flex vertical gap={10}>
            <Button size="small" icon={<PlusOutlined />} onClick={() => updateRows([...rows, { group: "vip", ratio: 1 }])}>
                添加分组
            </Button>
            <Table<GroupRatioRow>
                rowKey="group"
                size="small"
                pagination={false}
                dataSource={tableRows}
                columns={[
                    {
                        title: "分组",
                        dataIndex: "group",
                        render: (_: unknown, item: { group: string; ratio: number; _index: number }) => (
                            <Input value={item.group} disabled={item.group === "default"} onChange={(event) => updateRows(rows.map((row, index) => (index === item._index ? { ...row, group: normalizePricingToken(event.target.value) } : row)))} />
                        ),
                    },
                    {
                        title: "倍率",
                        dataIndex: "ratio",
                        width: 180,
                        render: (_: unknown, item: { group: string; ratio: number; _index: number }) => (
                            <InputNumber min={0.0001} step={0.1} className="!w-full" value={item.ratio} onChange={(next) => updateRows(rows.map((row, index) => (index === item._index ? { ...row, ratio: Number(next) || 1 } : row)))} />
                        ),
                    },
                    {
                        title: "操作",
                        width: 80,
                        render: (_: unknown, item: { group: string; _index: number }) => (
                            <Button danger size="small" disabled={item.group === "default"} icon={<DeleteOutlined />} onClick={() => updateRows(rows.filter((_, index) => index !== item._index))} />
                        ),
                    },
                ]}
            />
        </Flex>
    );
}

function normalizeSettings(settings: Partial<AdminSettings> = {}): AdminSettings {
    const privateSetting = normalizePrivateSetting(settings.private);
    return {
        public: {
            ...normalizePublicSetting(settings.public),
        },
        private: privateSetting,
    };
}

function normalizePublicSetting(setting: Partial<AdminSettings["public"]> = {}): AdminSettings["public"] {
    return {
        ...emptySettings.public,
        modelChannel: {
            ...emptySettings.public.modelChannel,
            ...(setting.modelChannel || {}),
            availableModels: setting.modelChannel?.availableModels || [],
            models: normalizeManagedModels(setting.modelChannel?.models || [], setting.modelChannel?.availableModels || [], setting.modelChannel?.modelAspectRatios || {}),
            pricingRules: normalizePricingRules(setting.modelChannel?.pricingRules || []),
            groupRatios: normalizeGroupRatios(setting.modelChannel?.groupRatios || {}),
            modelAspectRatios: normalizeModelAspectRatios(setting.modelChannel?.modelAspectRatios || {}),
        },
        auth: {
            allowRegister: setting.auth?.allowRegister !== false,
            emailVerification: true,
            emailDomainRestriction: setting.auth?.emailDomainRestriction === true,
            emailDomains: Array.from(new Set((setting.auth?.emailDomains || []).map(normalizeEmailDomain).filter(Boolean))),
            newUserReward: setting.auth?.newUserReward === true,
            newUserRewardCredits: Math.max(0, Number(setting.auth?.newUserRewardCredits) || 0),
        },
        access: {
            blockChina: setting.access?.blockChina === true,
        },
        announcements: {
            enabled: setting.announcements?.enabled === true,
            items: (setting.announcements?.items || []).map((item, index) => ({
                id: Number(item.id) || index + 1,
                title: item.title?.trim() || "",
                content: item.content?.trim() || "",
                type: (["success", "warning", "error"].includes(item.type) ? item.type : "info") as "info" | "success" | "warning" | "error",
                publishAt: item.publishAt || "",
                enabled: item.enabled !== false,
            })),
        },
        checkIn: {
            enabled: setting.checkIn?.enabled === true,
            reward: setting.checkIn?.reward === true,
            rewardCredits: Math.max(0, Number(setting.checkIn?.rewardCredits) || 0),
        },
        api: {
            keyConcurrency: Math.max(1, Math.min(1000, Math.floor(Number(setting.api?.keyConcurrency)) || 3)),
            webConcurrency: normalizeNonNegativeInt(setting.api?.webConcurrency, 5, 1000),
            apiKeyEnabled: setting.api?.apiKeyEnabled !== false,
            webBillingRatio: normalizeNonNegativeRatio(setting.api?.webBillingRatio, 1),
            webVideoBillingRatio: normalizeNullableRatio(setting.api?.webVideoBillingRatio),
            apiKeyBillingRatio: normalizeNonNegativeRatio(setting.api?.apiKeyBillingRatio, 1),
        },
    };
}

function normalizeNonNegativeInt(value: unknown, fallback: number, max: number) {
    if (value === null || value === undefined || value === "") return fallback;
    const parsed = Math.floor(Number(value));
    if (!Number.isFinite(parsed) || parsed < 0) return fallback;
    return Math.min(max, parsed);
}

function normalizeNonNegativeRatio(value: unknown, fallback: number) {
    if (value === null || value === undefined || value === "") return fallback;
    const parsed = Number(value);
    if (!Number.isFinite(parsed) || parsed < 0) return fallback;
    return Math.round(Math.min(10, parsed) * 10000) / 10000;
}

function normalizeNullableRatio(value: unknown) {
    if (value === null || value === undefined || value === "") return null;
    const parsed = Number(value);
    if (!Number.isFinite(parsed) || parsed < 0) return null;
    return Math.round(Math.min(10, parsed) * 10000) / 10000;
}

function normalizeModelAspectRatios(items: Record<string, string[]>): Record<string, string[]> {
    const result: Record<string, string[]> = {};
    for (const [rawModel, rawRatios] of Object.entries(items)) {
        const model = rawModel.trim();
        const ratios = Array.from(new Set((rawRatios || []).map(normalizePricingToken).filter(Boolean)));
        if (model && ratios.length) result[model] = ratios;
    }
    return result;
}

function normalizeManagedModels(items: Partial<AdminManagedModel>[], availableModels: string[] = [], aspectRatios: Record<string, string[]> = {}): AdminManagedModel[] {
    const seedModels = items.length
        ? items
        : availableModels.map((model, index) => {
              const modality = inferModelModality(model);
              return {
                  id: model,
                  name: model,
                  modality,
                  operations: inferModelOperations(model, modality),
                  enabled: true,
                  sort: index,
                  aspectRatios: aspectRatios[model] || inferModelAspectRatios(model),
                  resolutionTiers: defaultResolutionTiers(modality),
                  durations: [],
                  maxReferenceImages: 0,
                  maxReferenceVideos: 0,
                  maxReferenceAudios: 0,
                  maxReferenceMedia: 0,
                  supportsAudioOutput: false,
                  referenceMode: "none" as const,
                  remark: "",
              };
          });
    const seen = new Set<string>();
    return seedModels
        .map((item, index) => {
            const id = (item.id || "").trim();
            if (!id || seen.has(id)) return null;
            seen.add(id);
            const modality = normalizePricingToken(item.modality || inferModelModality(id));
            const supportsResolution = modality === "image" || modality === "video";
            return {
                id,
                name: item.name?.trim() || id,
                modality,
                operations: normalizeModelOperations(item.operations || [], id, modality),
                enabled: item.enabled !== false,
                sort: Number(item.sort ?? index) || 0,
                aspectRatios: supportsResolution ? Array.from(new Set((item.aspectRatios || []).map(normalizePricingToken).filter(Boolean))) : [],
                resolutionTiers: supportsResolution ? Array.from(new Set((item.resolutionTiers || []).map(normalizeResolutionTier).filter(Boolean))) : [],
                durations: modality === "video" ? normalizeDurations(item.durations) : [],
                maxReferenceImages: supportsResolution ? Math.max(0, Math.floor(Number(item.maxReferenceImages) || 0)) : 0,
                maxReferenceVideos: modality === "video" ? Math.max(0, Math.floor(Number(item.maxReferenceVideos) || 0)) : 0,
                maxReferenceAudios: modality === "video" ? Math.max(0, Math.floor(Number(item.maxReferenceAudios) || 0)) : 0,
                maxReferenceMedia: modality === "video" ? Math.max(0, Math.floor(Number(item.maxReferenceMedia) || 0)) : 0,
                supportsAudioOutput: modality === "video" && item.supportsAudioOutput === true,
                referenceMode: supportsResolution ? normalizeReferenceMode(item.referenceMode) : "none",
                remark: item.remark || "",
                ...(typeof (item as Partial<AdminManagedModel>).supportsTools === "boolean" ? { supportsTools: (item as Partial<AdminManagedModel>).supportsTools } : {}),
            } as AdminManagedModel;
        })
        .filter(Boolean)
        .sort((a, b) => (a!.sort === b!.sort ? a!.id.localeCompare(b!.id) : a!.sort - b!.sort)) as AdminManagedModel[];
}

function normalizeGroupRatios(items: Record<string, number>): Record<string, number> {
    const result: Record<string, number> = { default: 1 };
    for (const [rawGroup, rawRatio] of Object.entries(items || {})) {
        const group = normalizePricingToken(rawGroup);
        const ratio = Number(rawRatio);
        if (group && ratio > 0) result[group] = ratio;
    }
    return result;
}

function enabledManagedModelIds(items: Partial<AdminManagedModel>[] = []) {
    return items
        .filter((item) => item.enabled !== false && item.id)
        .sort((a, b) => (Number(a.sort) || 0) - (Number(b.sort) || 0))
        .map((item) => item.id || "");
}

function inferModelAspectRatios(modelName: string) {
    const model = modelName.toLowerCase();
    if (!model) return [];
    if (model.includes("gpt-image-2") || model.includes("seedream")) return modelAspectRatioOptions;
    if (model.includes("gpt-image") || model.includes("dall-e")) return ["1:1", "3:2", "2:3"];
    return [];
}

function normalizePricingRules(items: Partial<AdminSettings["public"]["modelChannel"]["pricingRules"][number]>[]): AdminPricingRule[] {
    return items
        .filter((item) => item.model)
        .map<AdminPricingRule>((item) => {
            const rawCredits = item.credits as unknown;
            const importedCredits = rawCredits == null || rawCredits === "" ? null : Math.max(0, Number(rawCredits) || 0);
            const billingMode = item.billingMode === "ratio" ? "ratio" : "fixed";
            const hasConfiguredPrice = billingMode === "ratio" || (importedCredits != null && !(item.enabled === false && importedCredits === 0));
            return {
                model: item.model || "",
                modality: normalizePricingToken(item.modality || "image"),
                operation: normalizePricingToken(item.operation || "generation"),
                unit: normalizePricingToken(item.unit || (item.modality === "video" ? "second" : "image")),
                resolutionTier: normalizePricingToken(item.resolutionTier || ""),
                billingMode,
                credits: hasConfiguredPrice ? importedCredits : null,
                minCredits: Math.max(0, Number(item.minCredits) || 0),
                modelRatio: Math.max(0, Number(item.modelRatio) || 1),
                completionRatio: Math.max(0, Number(item.completionRatio) || 1),
                enabled: hasConfiguredPrice && item.enabled !== false && !item.draft,
                draft: item.draft ? true : undefined,
                remark: item.remark || "",
            };
        })
        .filter((item) => (item.modality === "image" || item.modality === "video" ? Boolean(item.resolutionTier) : !item.resolutionTier));
}

function normalizePrivateSetting(setting: Partial<AdminSettings["private"]> = {}): AdminSettings["private"] {
    return {
        channels: (setting.channels || []).map(normalizeChannel),
        protocolTemplates: setting.protocolTemplates || [],
        storage: {
            driver: setting.storage?.driver === "local" ? "local" : "qiniu",
            retentionDays: Math.min(36500, Math.max(0, Math.floor(Number(setting.storage?.retentionDays) || 0))),
            maxAgeDays: Math.min(36500, Math.max(0, Math.floor(Number(setting.storage?.maxAgeDays) || 0))),
            localPath: setting.storage?.localPath?.trim() || "data/user-files",
            qiniuAccessKey: setting.storage?.qiniuAccessKey?.trim() || "",
            qiniuSecretKey: setting.storage?.qiniuSecretKey || "",
            qiniuBucket: setting.storage?.qiniuBucket?.trim() || "",
            qiniuRegion: setting.storage?.qiniuRegion?.trim() || "as0",
            qiniuDownloadDomain: setting.storage?.qiniuDownloadDomain?.trim().replace(/\/+$/, "") || "",
            qiniuSecretKeyConfigured: setting.storage?.qiniuSecretKeyConfigured === true,
        },
        promptSync: {
            enabled: setting.promptSync?.enabled !== false,
            cron: setting.promptSync?.cron || "*/5 * * * *",
        },
        email: {
            smtpHost: setting.email?.smtpHost?.trim() || "",
            smtpPort: Math.min(65535, Math.max(1, Number(setting.email?.smtpPort) || 587)),
            smtpUsername: setting.email?.smtpUsername?.trim() || "",
            smtpPassword: setting.email?.smtpPassword || "",
            smtpFromEmail: setting.email?.smtpFromEmail?.trim().toLowerCase() || "",
            smtpFromName: setting.email?.smtpFromName?.trim() || "幻图",
            smtpSecurity: setting.email?.smtpSecurity === "ssl" || setting.email?.smtpSecurity === "none" ? setting.email.smtpSecurity : "starttls",
            passwordConfigured: setting.email?.passwordConfigured === true,
        },
        payment: {
            enabled: setting.payment?.enabled === true,
            provider: setting.payment?.provider === "zpay" ? "zpay" : "epay",
            gatewayUrl: setting.payment?.gatewayUrl?.trim() || (setting.payment?.provider === "zpay" ? "https://zpayz.cn" : "https://www.ezfpy.cn"),
            channelId: setting.payment?.channelId?.trim() || "",
            merchantId: setting.payment?.merchantId?.trim() || "",
            merchantKey: setting.payment?.merchantKey || "",
            merchantKeyConfigured: setting.payment?.merchantKeyConfigured === true,
            siteName: setting.payment?.siteName?.trim() || "幻图",
            productName: setting.payment?.productName?.trim() || "余额充值",
            methods: (setting.payment?.methods || []).filter((item) => item === "alipay" || item === "wxpay" || (setting.payment?.provider !== "zpay" && item === "qqpay")),
            packages: (setting.payment?.packages || [])
                .map((item) => ({ id: item.id?.trim() || "", name: item.name?.trim() || "", amountCents: Math.max(0, Math.floor(Number(item.amountCents) || 0)), balanceCents: Math.max(0, Math.floor(Number(item.balanceCents) || 0)) }))
                .filter((item) => item.id && item.name),
            creditsPerYuan: Math.max(0, Math.floor(Number(setting.payment?.creditsPerYuan) || 0)),
        },
        referral: {
            enabled: setting.referral?.enabled === true,
            commissionRate: Math.min(100, Math.max(0, Math.floor(Number(setting.referral?.commissionRate) || 0))),
            registerRewardCredits: normalizeAlertThreshold(setting.referral?.registerRewardCredits, 20),
        },
        operationsAlerts: {
            enabled: setting.operationsAlerts?.enabled !== false,
            batchQueuedThreshold: normalizeAlertThreshold(setting.operationsAlerts?.batchQueuedThreshold, 100),
            batchExpiredLeasesThreshold: normalizeAlertThreshold(setting.operationsAlerts?.batchExpiredLeasesThreshold, 1),
            emailPendingThreshold: normalizeAlertThreshold(setting.operationsAlerts?.emailPendingThreshold, 50),
            emailFailedThreshold: normalizeAlertThreshold(setting.operationsAlerts?.emailFailedThreshold, 1),
            emailExpiredLeasesThreshold: normalizeAlertThreshold(setting.operationsAlerts?.emailExpiredLeasesThreshold, 1),
            objectDeletionPendingThreshold: normalizeAlertThreshold(setting.operationsAlerts?.objectDeletionPendingThreshold, 100),
            objectDeletionFailedThreshold: normalizeAlertThreshold(setting.operationsAlerts?.objectDeletionFailedThreshold, 1),
            objectDeletionExpiredLeasesThreshold: normalizeAlertThreshold(setting.operationsAlerts?.objectDeletionExpiredLeasesThreshold, 1),
        },
    };
}

function normalizeAlertThreshold(value: number | undefined, fallback: number) {
    return value === undefined || value === null ? fallback : Math.max(0, Math.floor(Number(value) || 0));
}

function normalizeChannel(item: Partial<AdminModelChannel> = {}): AdminModelChannel {
    return {
        id: item.id,
        templateId: item.templateId,
        protocol: item.protocol === "autodl_comfyui" || item.protocol === "custom_http" ? item.protocol : "openai",
        name: item.name || "",
        baseUrl: item.baseUrl || "",
        apiKey: item.apiKey || "",
        models: normalizeChannelModels(item.models || []),
        weight: Math.max(1, Number(item.weight) || 1),
        enabled: item.enabled !== false,
        remark: item.remark || "",
    };
}

function normalizeChannelModels(items: Partial<AdminChannelModel>[] = []): AdminChannelModel[] {
    const seen = new Set<string>();
    return items.flatMap((item) => {
        const model = item.model?.trim() || "";
        if (!model || seen.has(model)) return [];
        seen.add(model);
        return [
            {
                model,
                upstreamModel: item.upstreamModel?.trim() || model,
                modality: normalizePricingToken(item.modality || inferModelModality(model)),
                operations: Array.from(new Set((item.operations || []).map(normalizePricingToken).filter(Boolean))),
                aspectRatios: Array.from(new Set((item.aspectRatios || []).map(normalizePricingToken).filter(Boolean))),
                resolutionTiers: Array.from(new Set((item.resolutionTiers || []).map(normalizeResolutionTier).filter(Boolean))),
                durations: normalizeDurations(item.durations),
                maxReferenceImages: Math.max(0, Math.floor(Number(item.maxReferenceImages) || 0)),
                maxReferenceVideos: Math.max(0, Math.floor(Number(item.maxReferenceVideos) || 0)),
                maxReferenceAudios: Math.max(0, Math.floor(Number(item.maxReferenceAudios) || 0)),
                maxReferenceMedia: Math.max(0, Math.floor(Number(item.maxReferenceMedia) || 0)),
                supportsAudioOutput: item.supportsAudioOutput === true,
                referenceMode: normalizeReferenceMode(item.referenceMode),
                workflow: item.workflow
                    ? {
                          workflowId: item.workflow.workflowId?.trim() || "",
                          requestTemplate: item.workflow.requestTemplate?.trim() || "",
                          valueMaps: item.workflow.valueMaps?.trim() || "{}",
                      }
                    : undefined,
            },
        ];
    });
}

function defaultResolutionTiers(modality: string) {
    if (modality === "image") return ["1k"];
    if (modality === "video") return ["720p"];
    return [];
}

function normalizePricingToken(value: string) {
    return value.trim().toLowerCase();
}

function normalizeEmailDomain(value: string) {
    return value.trim().toLowerCase().replace(/^@/, "");
}

function normalizeResolutionTier(value: string) {
    const normalized = normalizePricingToken(value);
    if (normalized === "low") return "1k";
    if (normalized === "medium") return "2k";
    if (normalized === "high" || normalized === "2160") return "4k";
    if (normalized === "720") return "720p";
    if (normalized === "1080") return "1080p";
    if (normalized.includes("4k")) return "4k";
    return normalized;
}

function normalizeReferenceMode(value?: string): "frame" | "asset" | "mixed" | "none" {
    return value === "frame" || value === "asset" || value === "mixed" ? value : "none";
}

function mergeChannelApiKeys(currentChannels: AdminModelChannel[], saved: AdminSettings): AdminSettings {
    const channels = saved.private.channels.map((item, index) => ({
        ...item,
        apiKey: currentChannels[index]?.apiKey || item.apiKey,
    }));
    return {
        public: saved.public,
        private: { ...saved.private, channels },
    };
}

function parseTabJson(tab: "public", value: string): AdminSettings["public"] | null;
function parseTabJson(tab: "private", value: string): AdminSettings["private"] | null;
function parseTabJson(tab: SettingsTabKey, value: string): AdminSettings[SettingsTabKey] | null;
function parseTabJson(tab: SettingsTabKey, value: string): AdminSettings[SettingsTabKey] | null {
    try {
        return tab === "public" ? normalizePublicSetting(JSON.parse(value) as Partial<AdminSettings["public"]>) : normalizePrivateSetting(JSON.parse(value) as Partial<AdminSettings["private"]>);
    } catch {
        return null;
    }
}

async function collectSettings(form: any, editorMode: Record<SettingsTabKey, EditorMode>, jsonText: Record<SettingsTabKey, string>, message: { error: (value: string) => void }) {
    const values = normalizeSettings(form.getFieldsValue(true) as AdminSettings);
    if (editorMode.public === "json") {
        const publicSetting = parseTabJson("public", jsonText.public);
        if (!publicSetting) {
            message.error("公开配置 JSON 格式不正确");
            return null;
        }
        values.public = publicSetting;
    }
    if (editorMode.private === "json") {
        const privateSetting = parseTabJson("private", jsonText.private);
        if (!privateSetting) {
            message.error("私有配置 JSON 格式不正确");
            return null;
        }
        values.private = privateSetting;
    }
    return normalizeSettings(values);
}

function normalizeDurations(items: number[] = []) {
    return Array.from(new Set(items.map((item) => Math.floor(Number(item))).filter((item) => item > 0))).sort((a, b) => a - b);
}

function getJsonError(value: string) {
    try {
        JSON.parse(value);
        return "";
    } catch (error) {
        return error instanceof Error ? error.message : "JSON 格式不正确";
    }
}
