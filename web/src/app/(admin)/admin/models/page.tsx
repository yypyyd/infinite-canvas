"use client";

import { LoadingOutlined, PlusOutlined, ReloadOutlined } from "@ant-design/icons";
import { Alert, App, Button, Card, Checkbox, Col, Drawer, Flex, Form, Input, InputNumber, Modal, Row, Select, Space, Spin, Switch, Table, Tabs, Tag, Typography } from "antd";
import { useEffect, useMemo, useRef, useState } from "react";

import {
    fetchAdminModelOverview,
    fetchAdminSettings,
    fetchChannelModels,
    saveAdminSettings,
    testChannelModel,
    type AdminChannelModel,
    type AdminDiscoveredModel,
    type AdminManagedModel,
    type AdminModelOverview,
    type AdminModelChannel,
    type AdminBuiltinProviderSource,
    type AdminPoolModelAlias,
    type AdminPricingRule,
    type AdminSettings,
    patchAdminModelSource,
} from "@/services/api/admin";
import { gatewayApi } from "@/services/api/gateway";
import { useUserStore } from "@/stores/use-user-store";
import { inferModelModality, inferModelOperations } from "../model-capabilities";
import { ModelCatalogEditor, NEW_MODEL_REQUEST, capabilitySummary, hasPricing } from "./components/model-catalog-editor";
import { ModelListTable, PricingTable, specKey, type PricingSpec } from "./components/catalog-tables";
import { ChannelHealthBadge, ModelTags, PoolChannelDrawer, PoolModelTags, usePoolChannels, type PoolChannelRow } from "./components/pool-channels";
import { ChannelModelCapabilitiesEditor } from "./components/channel-model-capabilities-editor";
import { ProtocolTemplatesEditor } from "./components/protocol-templates-editor";
import { AccountsPanel } from "./components/accounts-panel";
import PoolLogsPanel from "../account-pool/logs/logs-panel";
import PoolSettingsPanel from "../account-pool/settings/settings-panel";

const emptyChannel: AdminModelChannel = { id: "", templateId: "", protocol: "openai", name: "", baseUrl: "", apiKey: "", models: [], weight: 1, priority: 0, enabled: true, remark: "" };
const modalityLabels: Record<string, string> = { image: "图片", video: "视频", text: "文本", audio: "音频" };
type ExternalChannelRow = AdminModelChannel & { _index: number; _rowKey: string };
type ModelSelectTabKey = "new" | "current";

function formatTrafficBytes(bytes?: number) {
    const n = Number(bytes || 0);
    if (n <= 0) return "0 B";
    if (n < 1024) return `${n} B`;
    if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
    if (n < 1024 * 1024 * 1024) return `${(n / (1024 * 1024)).toFixed(2)} MB`;
    return `${(n / (1024 * 1024 * 1024)).toFixed(2)} GB`;
}

const trafficStageLabels: Record<string, string> = {
    asset: "成图下载",
    poll: "轮询对话",
    bootstrap: "首页缓存",
    api: "控制接口",
    upload: "参考图上传",
    http: "HTTP 请求",
};

export default function AdminModelsPage() {
    const token = useUserStore((state) => state.token);
    const { message, modal } = App.useApp();
    const savingRef = useRef(false);
    const [activeTab, setActiveTab] = useState("pool");
    const [poolTab, setPoolTab] = useState("platforms");
    const [accountProvider, setAccountProvider] = useState("");
    const [requestedModel, setRequestedModel] = useState<string | null>(null);
    const [viewChannelIndex, setViewChannelIndex] = useState<number | null>(null);
    const [channelEditorTab, setChannelEditorTab] = useState("connection");
    const [detailKeyword, setDetailKeyword] = useState("");
    useEffect(() => {
        const params = new URLSearchParams(window.location.search);
        const tab = params.get("tab");
        const nextPoolTab = params.get("poolTab");
        // Legacy tab=channels opens 号池平台; protocols still open the protocol drawer.
        if (tab === "channels") setActiveTab("pool");
        else if (tab && ["pool", "external", "models", "pricing"].includes(tab)) setActiveTab(tab);
        if (tab === "protocols") {
            setActiveTab("external");
            setProtocolDrawerOpen(true);
        }
        if (nextPoolTab && ["platforms", "accounts", "logs", "settings"].includes(nextPoolTab)) setPoolTab(nextPoolTab);
        setAccountProvider((params.get("provider") || "").trim());
    }, []);
    const changeTab = (tab: string) => {
        setActiveTab(tab);
        const url = new URL(window.location.href);
        url.searchParams.set("tab", tab);
        url.searchParams.delete("source");
        if (tab === "pool") {
            url.searchParams.set("poolTab", poolTab);
            if (poolTab === "accounts" && accountProvider) url.searchParams.set("provider", accountProvider);
            else url.searchParams.delete("provider");
        } else {
            url.searchParams.delete("poolTab");
            url.searchParams.delete("provider");
        }
        window.history.replaceState(null, "", url);
    };
    const changePoolTab = (tab: string, provider = accountProvider) => {
        setPoolTab(tab);
        setAccountProvider(provider);
        const url = new URL(window.location.href);
        url.searchParams.set("tab", "pool");
        url.searchParams.set("poolTab", tab);
        if (tab === "accounts" && provider) url.searchParams.set("provider", provider);
        else url.searchParams.delete("provider");
        window.history.replaceState(null, "", url);
    };
    const [overview, setOverview] = useState<AdminModelOverview | null>(null);
    const [overviewLoading, setOverviewLoading] = useState(false);
    const [poolRow, setPoolRow] = useState<PoolChannelRow | null>(null);
    const [protocolDrawerOpen, setProtocolDrawerOpen] = useState(false);
    const [routingDrawerOpen, setRoutingDrawerOpen] = useState(false);
    const poolChannels = usePoolChannels();

    const loadOverview = async () => {
        if (!token) return;
        setOverviewLoading(true);
        try {
            setOverview(await fetchAdminModelOverview(token));
        } catch (error) {
            message.error(error instanceof Error ? error.message : "读取模型概览失败");
        } finally {
            setOverviewLoading(false);
        }
    };
    const [settings, setSettings] = useState<AdminSettings | null>(null);
    const [channels, setChannels] = useState<AdminModelChannel[]>([]);
    const [knownModels, setKnownModels] = useState<string[]>([]);
    const [discoveredModels, setDiscoveredModels] = useState<Record<string, AdminDiscoveredModel>>({});
    const [channelForm] = Form.useForm<AdminModelChannel>();
    const [editingChannelIndex, setEditingChannelIndex] = useState<number | null>(null);
    const [isChannelDrawerOpen, setIsChannelDrawerOpen] = useState(false);
    const [isLoading, setIsLoading] = useState(false);
    const [isSaving, setIsSaving] = useState(false);
    const [isFetchingChannelModels, setIsFetchingChannelModels] = useState(false);
    const [isModelSelectorOpen, setIsModelSelectorOpen] = useState(false);
    const [modelSelectSource, setModelSelectSource] = useState<string[]>([]);
    const [modelSelectExisting, setModelSelectExisting] = useState<string[]>([]);
    const [modelSelectSelected, setModelSelectSelected] = useState<string[]>([]);
    const [modelSelectKeyword, setModelSelectKeyword] = useState("");
    const [modelSelectNewModel, setModelSelectNewModel] = useState("");
    const [modelSelectTab, setModelSelectTab] = useState<ModelSelectTabKey>("new");
    const [testChannelIndex, setTestChannelIndex] = useState<number | null>(null);
    const [testKeyword, setTestKeyword] = useState("");
    const [selectedTestModels, setSelectedTestModels] = useState<string[]>([]);
    const [testingModels, setTestingModels] = useState<string[]>([]);
    const [testDurations, setTestDurations] = useState<Record<string | number, { ok: boolean; text: string }>>({});
    const [testResults, setTestResults] = useState<Record<string, { status: "success" | "error"; duration?: string; message: string }>>({});
    const managedModels = settings?.public.modelChannel.models || [];
    const channelFormModels = Form.useWatch("models", channelForm) || [];
    const channelProtocol = Form.useWatch("protocol", channelForm) || "openai";
    const channelTemplateId = Form.useWatch("templateId", channelForm);
    const protocolTemplates = settings?.private.protocolTemplates || [];
    const selectedTemplate = protocolTemplates.find((item) => item.id === channelTemplateId);
    const channelTableData = useMemo(() => channels.map((channel, index) => ({ ...channel, _index: index, _rowKey: String(index) + "-" + channel.name + "-" + channel.baseUrl })), [channels]);
    const modelSelectGroups = useMemo(() => buildModelSelectGroups(modelSelectSource, modelSelectExisting), [modelSelectSource, modelSelectExisting]);
    const activeModelSelectModels = useMemo(() => {
        const keyword = modelSelectKeyword.trim().toLowerCase();
        return modelSelectGroups[modelSelectTab].filter((model) => model.toLowerCase().includes(keyword));
    }, [modelSelectGroups, modelSelectKeyword, modelSelectTab]);
    const activeSelectedCount = activeModelSelectModels.filter((model) => modelSelectSelected.includes(model)).length;
    const testChannel = testChannelIndex === null ? null : normalizeChannel(channels[testChannelIndex]);
    const testModels = (testChannel?.models || []).filter((item) => `${item.model} ${item.upstreamModel}`.toLowerCase().includes(testKeyword.trim().toLowerCase()));

    const loadChannels = async () => {
        if (!token) return;
        setIsLoading(true);
        try {
            const data = await fetchAdminSettings(token);
            setSettings(data);
            setChannels(data.private.channels);
            setKnownModels(collectKnownModels(data));
            void loadOverview();
        } catch (error) {
            message.error(error instanceof Error ? error.message : "读取渠道失败");
        } finally {
            setIsLoading(false);
        }
    };

    useEffect(() => {
        void loadChannels();
    }, [token]);

    const openChannelDrawer = (index: number | null) => {
        setChannelEditorTab("connection");
        setEditingChannelIndex(index);
        setIsChannelDrawerOpen(true);
        setDiscoveredModels({});
        const channel = index === null ? emptyChannel : normalizeChannel(channels[index]);
        channelForm.setFieldsValue(channel);
        rememberModels(channelModelNames(channel.models));
    };

    const closeChannelDrawer = () => {
        if (savingRef.current) return;
        setIsChannelDrawerOpen(false);
        setEditingChannelIndex(null);
        setDiscoveredModels({});
        channelForm.resetFields();
    };

    const saveChannel = async () => {
        let channel: AdminModelChannel;
        try {
            channel = normalizeChannel(await channelForm.validateFields());
        } catch (error) {
            const fields = (error as { errorFields?: { name: (string | number)[] }[] }).errorFields;
            setChannelEditorTab(fields?.[0]?.name[0] === "models" ? "models" : "connection");
            message.warning("请先修正表单中的配置错误");
            return;
        }
        if (editingChannelIndex !== null) {
            const previous = channels[editingChannelIndex]?.models || [];
            channel = { ...channel, models: channel.models.map((model) => ({ ...sourceOverrides(previous.find((item) => item.model === model.model) || {}), ...model })) };
        }
        const nextChannels = [...channels];
        if (editingChannelIndex === null) nextChannels.push(channel);
        else nextChannels[editingChannelIndex] = channel;
        if (await persistChannels(nextChannels)) closeChannelDrawer();
    };

    const persistSettings = async (update: (latest: AdminSettings) => AdminSettings) => {
        if (!token || !settings || savingRef.current) return false;
        savingRef.current = true;
        setIsSaving(true);
        try {
            const latest = await fetchAdminSettings(token);
            const saved = await saveAdminSettings(token, update(latest));
            setSettings(saved);
            setChannels(saved.private.channels);
            setKnownModels(collectKnownModels(saved));
            void loadOverview();
            message.success("已保存并生效");
            return true;
        } catch (error) {
            message.error(error instanceof Error ? error.message : "保存失败");
            return false;
        } finally {
            savingRef.current = false;
            setIsSaving(false);
        }
    };
    const persistChannels = (nextChannels: AdminModelChannel[]) => persistSettings((latest) => ({ ...latest, private: { ...latest.private, channels: nextChannels } }));

    const upsertBuiltinProvider = (providers: AdminBuiltinProviderSource[] | undefined, provider: string, patch: Partial<AdminBuiltinProviderSource>): AdminBuiltinProviderSource[] => {
        const list = [...(providers || [])];
        const idx = list.findIndex((item) => item.provider === provider);
        if (idx >= 0) list[idx] = { ...list[idx], ...patch, provider };
        else list.push({ provider, enabled: true, ...patch });
        return list;
    };
    const saveProviderMappings = async (provider: string, mappings: AdminPoolModelAlias[]) =>
        persistSettings((latest) => ({
            ...latest,
            private: {
                ...latest.private,
                builtinProviders: upsertBuiltinProvider(latest.private.builtinProviders, provider, { modelMappings: mappings }),
            },
        }));
    const migrateLegacyAliases = async (provider: string) => {
        const aliases = settings?.private.poolModelAliases || [];
        if (!aliases.length) return false;
        return persistSettings((latest) => ({
            ...latest,
            private: {
                ...latest.private,
                builtinProviders: upsertBuiltinProvider(latest.private.builtinProviders, provider, { modelMappings: aliases }),
                // Stop writing global aliases from this UI; leave stored list untouched (omit = keep).
            },
        }));
    };
    const persistModels = (models: AdminManagedModel[], pricingRules: AdminPricingRule[]) =>
        persistSettings((latest) => {
            // Keep channel capability lists in sync with catalog tiers so saving 480P
            // on the model catalog remains routable on linked channels (e.g. LecAPI).
            const byId = new Map(models.map((model) => [model.id, model]));
            const channels = (latest.private.channels || []).map((channel) => ({
                ...channel,
                models: (channel.models || []).map((item) => {
                    const managed = byId.get(item.model);
                    if (!managed?.resolutionTiers?.length) return item;
                    const resolutionTiers = Array.from(new Set([...(item.resolutionTiers || []), ...managed.resolutionTiers].map(normalizeResolutionTier).filter(Boolean)));
                    return resolutionTiers.join("\0") === (item.resolutionTiers || []).map(normalizeResolutionTier).filter(Boolean).join("\0") ? item : { ...item, resolutionTiers };
                }),
            }));
            return {
                ...latest,
                public: {
                    ...latest.public,
                    modelChannel: {
                        ...latest.public.modelChannel,
                        models,
                        pricingRules,
                        availableModels: models.filter((model) => model.enabled).map((model) => model.id),
                        modelAspectRatios: Object.fromEntries(models.map((model) => [model.id, model.aspectRatios])),
                    },
                },
                private: { ...latest.private, channels },
            };
        });
    const showModel = (id: string) => {
        setViewChannelIndex(null);
        setRequestedModel(id);
    };
    const updateModel = (id: string, patch: Partial<AdminManagedModel>) => {
        void (async () => {
            // Keep gateway LogicalModel.Enabled aligned with the Models-tab 开放 switch
            // so RouteDetails never reports 网关模型已停用 while the site model is open.
            if (patch.enabled === true && token) {
                try {
                    await gatewayApi.setModelEnabled(token, id, true);
                } catch {
                    // Non-canonical / non-pool ids have no logical model; ignore.
                }
            }
            await persistModels(
                managedModels.map((model) => (model.id === id ? { ...model, ...patch } : model)),
                settings?.public.modelChannel.pricingRules || [],
            );
            await loadOverview();
        })();
    };
    const setPrice = (spec: PricingSpec, credits: number) => {
        const rules = settings?.public.modelChannel.pricingRules || [];
        const key = specKey(spec);
        const exists = rules.some((rule) => rule.model === spec.model && specKey(rule) === key);
        const next: AdminPricingRule[] = exists
            ? rules.map((rule) => (rule.model === spec.model && specKey(rule) === key ? { ...rule, billingMode: "fixed", credits, draft: false, enabled: true } : rule))
            : [
                  ...rules,
                  {
                      model: spec.model,
                      modality: spec.modality,
                      operation: spec.operation,
                      unit: spec.unit,
                      resolutionTier: spec.resolutionTier,
                      billingMode: "fixed",
                      credits,
                      minCredits: 0,
                      modelRatio: 1,
                      completionRatio: 1,
                      enabled: true,
                      remark: "",
                  },
              ];
        void persistModels(managedModels, next);
    };
    const removePrice = (spec: PricingSpec) => {
        const rules = settings?.public.modelChannel.pricingRules || [];
        const key = specKey(spec);
        const next = rules.filter((rule) => !(rule.model === spec.model && specKey(rule) === key));
        if (next.length === rules.length) {
            message.info("没有可删除的定价规则");
            return;
        }
        void persistModels(managedModels, next);
    };
    const channelModelIds = useMemo(() => {
        const ids = new Set(channels.flatMap((channel) => channelModelNames(channel.models || [])));
        for (const row of poolChannels.rows) {
            for (const model of row.models) ids.add(model.id);
        }
        return ids;
    }, [channels, poolChannels.rows]);
    const deleteManagedModel = (id: string) => {
        if (channelModelIds.has(id)) {
            message.info("该模型仍由渠道提供，可停用；如需彻底移除，请先从渠道中删除");
            return;
        }
        void persistModels(
            managedModels.filter((model) => model.id !== id),
            (settings?.public.modelChannel.pricingRules || []).filter((rule) => rule.model !== id),
        );
    };
    const deleteManagedModels = async (ids: string[]) => {
        const removable = ids.filter((id) => !channelModelIds.has(id));
        const blocked = ids.length - removable.length;
        if (!removable.length) {
            message.info("选中模型仍由渠道提供，可停用；如需彻底移除，请先从渠道中删除");
            return;
        }
        if (blocked) {
            message.warning(`${blocked} 个仍由渠道提供的模型已跳过`);
        }
        const removed = new Set(removable);
        await persistModels(
            managedModels.filter((model) => !removed.has(model.id)),
            (settings?.public.modelChannel.pricingRules || []).filter((rule) => !removed.has(rule.model)),
        );
    };
    const copyChannel = (index: number) => {
        openChannelDrawer(null);
        const source = normalizeChannel(channels[index]);
        channelForm.setFieldsValue({ ...source, id: "", name: `${source.name} 副本`, apiKey: "" });
        rememberModels(channelModelNames(source.models));
    };
    const togglePoolProvider = async (provider: string, enabled: boolean) => {
        if (!token) return;
        try {
            // Primary: site BuiltinProviders (unified route table). Server also syncs gateway providers_enabled.
            await patchAdminModelSource(token, { kind: "provider", provider, enabled });
            message.success("已保存并生效");
        } catch (error) {
            message.error(error instanceof Error ? error.message : "保存失败");
        }
        await Promise.all([poolChannels.reload(), loadOverview()]);
    };
    const openMappingEditor = () => {
        const models = normalizeChannelModels(channelForm.getFieldValue("models") || []);
        let text = JSON.stringify(Object.fromEntries(models.map((item) => [item.model, item.upstreamModel])), null, 2);
        modal.confirm({
            title: "模型映射（对外名称 → 上游模型）",
            width: 560,
            icon: null,
            content: (
                <Input.TextArea
                    defaultValue={text}
                    rows={12}
                    className="font-mono"
                    onChange={(event) => {
                        text = event.target.value;
                    }}
                />
            ),
            okText: "应用",
            cancelText: "取消",
            onOk: () => {
                let mapping: Record<string, string>;
                try {
                    mapping = parseMapping(text);
                } catch (error) {
                    message.error(error instanceof Error ? error.message : "模型映射格式错误");
                    return Promise.reject(error);
                }
                const next = Object.entries(mapping).map(([name, upstream]) => {
                    const current = models.find((item) => item.model === name) || models.find((item) => item.upstreamModel === upstream && !mapping[item.model]);
                    return current ? { ...current, model: name, upstreamModel: upstream } : { ...createChannelModel(name, managedModels, discoveredModels[upstream]), upstreamModel: upstream };
                });
                channelForm.setFieldValue("models", next);
                rememberModels(Object.keys(mapping));
            },
        });
    };
    const reloadAll = () => void Promise.all([loadChannels(), poolChannels.reload()]);
    const showChannelModels = (index: number) => {
        setDetailKeyword("");
        setViewChannelIndex(index);
    };

    const fetchChannelModelList = async () => {
        if (!token) return;
        const channel = channelForm.getFieldsValue();
        if (!channel?.baseUrl) {
            message.warning("请先填写接口地址");
            return;
        }
        if (editingChannelIndex === null && !channel?.apiKey) {
            message.warning("请先填写 API Key");
            return;
        }
        setIsFetchingChannelModels(true);
        try {
            const models = await fetchChannelModels(token, { index: editingChannelIndex ?? undefined, channel: normalizeChannel(channel) });
            const modelNames = models.map((item) => item.id);
            const mappings = normalizeChannelModels(channelForm.getFieldValue("models") || []);
            const mappedUpstreamModels = new Set(mappings.map((item) => item.upstreamModel || item.model));
            const current = isModelSelectorOpen ? uniqueModels(modelSelectSelected) : channelModelNames(channelForm.getFieldValue("models") || []);
            setDiscoveredModels(Object.fromEntries(models.map((item) => [item.id, item])));
            rememberModels(modelNames);
            if (!models.length) {
                message.warning("上游未返回模型列表，请手动输入模型名称");
                return;
            }
            setModelSelectExisting(current);
            setModelSelectSource(uniqueModels([...current, ...modelNames.filter((id) => !mappedUpstreamModels.has(id))]));
            setModelSelectSelected(current);
            setModelSelectKeyword("");
            setModelSelectNewModel("");
            setModelSelectTab("new");
            setIsModelSelectorOpen(true);
            message.success("已获取 " + models.length + " 个模型，请选择后确认");
        } catch (error) {
            message.error(error instanceof Error ? error.message : "读取模型失败");
        } finally {
            setIsFetchingChannelModels(false);
        }
    };

    const openChannelModelSelector = (sourceModels?: string[]) => {
        const current = channelModelNames(channelForm.getFieldValue("models") || []);
        const source = uniqueModels(sourceModels !== undefined ? sourceModels : [...knownModels, ...current]);
        setModelSelectExisting(current);
        setModelSelectSource(source);
        setModelSelectSelected(current);
        setModelSelectKeyword("");
        setModelSelectNewModel("");
        setModelSelectTab(sourceModels ? "new" : "current");
        setIsModelSelectorOpen(true);
    };

    const closeChannelModelSelector = () => {
        setIsModelSelectorOpen(false);
        setModelSelectKeyword("");
        setModelSelectNewModel("");
    };

    const confirmChannelModelSelector = () => {
        const currentModels = normalizeChannelModels(channelForm.getFieldValue("models") || []);
        const currentModelMap = new Map(currentModels.map((item) => [item.model, item]));
        const models = uniqueModels(modelSelectSelected).map((model) => {
            const current = currentModelMap.get(model);
            const discovered = discoveredModels[current?.upstreamModel || model];
            const configured = !current
                ? createChannelModel(model, managedModels, discovered)
                : !discovered
                  ? current
                  : normalizeChannelModels([
                        {
                            ...current,
                            modality: discovered.modality || current.modality,
                            aspectRatios: discovered.supportedRatios?.length ? discovered.supportedRatios : current.aspectRatios,
                            resolutionTiers: discovered.supportedResolutions?.length ? discovered.supportedResolutions : current.resolutionTiers,
                            durations: discovered.supportedDurations?.length ? discovered.supportedDurations : current.durations,
                            maxReferenceImages: discovered.referenceCapabilityProvided ? discovered.maxReferenceImages : current.maxReferenceImages,
                            maxReferenceVideos: discovered.referenceVideosProvided ? discovered.maxReferenceVideos : current.maxReferenceVideos,
                            maxReferenceAudios: discovered.referenceAudiosProvided ? discovered.maxReferenceAudios : current.maxReferenceAudios,
                            maxReferenceMedia: discovered.referenceMediaProvided ? discovered.maxReferenceMedia : current.maxReferenceMedia,
                            supportsAudioOutput: discovered.audioOutputProvided ? discovered.supportsAudioOutput : current.supportsAudioOutput,
                            referenceMode: discovered.referenceCapabilityProvided ? discovered.referenceMode : current.referenceMode,
                        },
                    ])[0];
            return channelProtocol === "autodl_comfyui" && !configured.workflow ? { ...configured, workflow: defaultComfyUIWorkflow() } : configured;
        });
        channelForm.setFieldValue("models", models);
        rememberModels(channelModelNames(models));
        closeChannelModelSelector();
    };

    const addModelInSelector = () => {
        const model = modelSelectNewModel.trim();
        if (!model) return;
        setModelSelectExisting((current) => uniqueModels([...current, model]));
        setModelSelectSelected((current) => uniqueModels([...current, model]));
        setModelSelectNewModel("");
        setModelSelectTab("current");
    };

    const openTestDialog = (index: number) => {
        const channel = normalizeChannel(channels[index]);
        if (!channel.baseUrl || channel.models.length === 0) {
            message.warning("请先填写接口地址和至少一个模型");
            return;
        }
        setTestChannelIndex(index);
        setTestKeyword("");
        setSelectedTestModels([]);
        setTestingModels([]);
        setTestResults({});
    };

    const closeTestDialog = () => {
        setTestChannelIndex(null);
        setTestKeyword("");
        setSelectedTestModels([]);
        setTestingModels([]);
        setTestResults({});
    };

    const testModelOnline = async (model: string) => {
        if (!token || testChannelIndex === null) return;
        const channel = normalizeChannel(channels[testChannelIndex]);
        setTestingModels((current) => [...current, model]);
        try {
            const startedAt = performance.now();
            const result = await testChannelModel(token, { index: testChannelIndex, channel, model });
            const duration = ((performance.now() - startedAt) / 1000).toFixed(2) + "s";
            setTestResults((current) => ({ ...current, [model]: { status: "success", duration, message: result } }));
            setTestDurations((current) => ({ ...current, [channel.id || testChannelIndex]: { ok: true, text: duration } }));
        } catch (error) {
            setTestResults((current) => ({ ...current, [model]: { status: "error", message: error instanceof Error ? error.message : "检查失败" } }));
            setTestDurations((current) => ({ ...current, [channel.id || testChannelIndex]: { ok: false, text: "失败" } }));
        } finally {
            setTestingModels((current) => current.filter((item) => item !== model));
        }
    };

    const batchTestModels = async () => {
        for (const model of selectedTestModels) await testModelOnline(model);
    };

    function rememberModels(models: string[]) {
        setKnownModels((current) => uniqueModels([...current, ...models]));
    }

    return (
        <main className="p-6">
            <Card variant="borderless">
                <Flex justify="space-between" align="center" gap={16} wrap className="mb-3">
                    <Typography.Text type="secondary">管理号池平台与外部渠道，配置模型和定价。各平台账号统一在「账号」页签中管理、导入和测试。</Typography.Text>
                    <Button icon={<ReloadOutlined />} loading={isLoading} disabled={isSaving} onClick={reloadAll}>
                        刷新
                    </Button>
                </Flex>
                <Tabs
                    activeKey={activeTab}
                    onChange={changeTab}
                    items={[
                        { key: "pool", label: "号池平台", disabled: isSaving },
                        { key: "external", label: "外部渠道", disabled: isSaving },
                        { key: "models", label: "模型", disabled: isSaving },
                        { key: "pricing", label: "定价", disabled: isSaving },
                    ]}
                />
                <Spin spinning={isLoading && !settings}>
                    {settings ? (
                        <ModelCatalogEditor
                            value={managedModels}
                            pricingRules={settings.public.modelChannel.pricingRules}
                            channels={channels}
                            isSaving={isSaving}
                            onSave={persistModels}
                            onOpenChannel={(index) => {
                                changeTab("external");
                                openChannelDrawer(index);
                            }}
                            requestedModel={requestedModel}
                            onModelOpened={() => setRequestedModel(null)}
                            drawerOnly
                        />
                    ) : null}
                    {activeTab === "models" ? (
                        <ModelListTable
                            models={overview?.models || []}
                            loading={overviewLoading}
                            isSaving={isSaving}
                            channelModelIds={channelModelIds}
                            onEdit={showModel}
                            onCreate={() => showModel(NEW_MODEL_REQUEST)}
                            onUpdate={updateModel}
                            onDelete={deleteManagedModel}
                            onBatchDelete={deleteManagedModels}
                        />
                    ) : null}
                    {activeTab === "pricing" ? <PricingTable models={overview?.models || []} loading={overviewLoading} isSaving={isSaving} onEdit={showModel} onSetPrice={setPrice} onRemovePrice={removePrice} /> : null}
                    <div hidden={activeTab !== "pool"}>
                        <Tabs
                            activeKey={poolTab}
                            onChange={changePoolTab}
                            className="!mb-3"
                            items={[
                                { key: "platforms", label: "平台", disabled: isSaving },
                                { key: "accounts", label: "账号", disabled: isSaving },
                                { key: "logs", label: "账号池日志", disabled: isSaving },
                                { key: "settings", label: "号池设置", disabled: isSaving },
                            ]}
                        />
                        <div hidden={poolTab !== "platforms"}>
                            <Flex justify="space-between" align="center" gap={16} wrap style={{ marginBottom: 16 }}>
                                <Typography.Text type="secondary">{poolChannels.rows.length} 个内置号池平台（chatgpt / adobe / byteplus / grok / muse）· 启用、优先级、权重、代理提取 API、健康与账号</Typography.Text>
                                <Space>
                                    <Button disabled={isSaving} onClick={() => setRoutingDrawerOpen(true)}>
                                        路由说明
                                    </Button>
                                </Space>
                            </Flex>
                            {poolChannels.error ? <Alert type="warning" showIcon className="!mb-3" message="无法读取内置账号池，号池平台暂不显示" /> : null}
                            {poolChannels.proxyTraffic ? (
                                <Alert
                                    type="info"
                                    className="!mb-3"
                                    message={
                                        <Flex justify="space-between" align="center" gap={12} wrap>
                                            <Flex align="center" gap={12} wrap>
                                                <span>
                                                    本进程代理流量：<strong>{formatTrafficBytes(poolChannels.proxyTraffic.proxy_bytes)}</strong>（{poolChannels.proxyTraffic.proxy_requests} 次代理请求）
                                                </span>
                                                <Typography.Text type="secondary">
                                                    直连 / 缓存省下 <strong>{formatTrafficBytes(poolChannels.proxyTraffic.direct_saved_bytes)}</strong>（{poolChannels.proxyTraffic.direct_requests} 次）
                                                </Typography.Text>
                                                {(poolChannels.proxyTraffic.providers || []).map((item) => (
                                                    <Tag key={item.provider} className="!m-0">
                                                        {item.provider}: 代理 {formatTrafficBytes(item.proxy_bytes)}
                                                        {item.direct_bytes > 0 ? ` · 省 ${formatTrafficBytes(item.direct_bytes)}` : ""}
                                                    </Tag>
                                                ))}
                                            </Flex>
                                            <Typography.Text type="secondary" className="text-xs">
                                                统计始于 {poolChannels.proxyTraffic.started_at?.replace("T", " ").replace("Z", " UTC")}
                                            </Typography.Text>
                                        </Flex>
                                    }
                                    description={
                                        poolChannels.proxyTraffic.providers?.some((p) => p.stages && Object.keys(p.stages).length > 0) ? (
                                            <Flex gap={12} wrap className="mt-1 text-xs">
                                                {poolChannels.proxyTraffic.providers.flatMap((p) =>
                                                    Object.entries(p.stages || {}).map(([stage, stat]) => (
                                                        <span key={`${p.provider}-${stage}`}>
                                                            {p.provider}/{trafficStageLabels[stage] || stage}: 代理 {formatTrafficBytes(stat.proxy_bytes)}
                                                            {stat.direct_bytes > 0 ? ` / 直连省 ${formatTrafficBytes(stat.direct_bytes)}` : ""}
                                                        </span>
                                                    )),
                                                )}
                                            </Flex>
                                        ) : undefined
                                    }
                                />
                            ) : null}
                            <Table<PoolChannelRow>
                                rowKey="provider"
                                loading={isSaving || poolChannels.loading}
                                scroll={{ x: 1200 }}
                                pagination={false}
                                dataSource={poolChannels.rows}
                                columns={[
                                    {
                                        title: "平台",
                                        width: 140,
                                        render: (_, row) => (
                                            <Typography.Link strong onClick={() => setPoolRow(row)}>
                                                {row.label}
                                            </Typography.Link>
                                        ),
                                    },
                                    {
                                        title: "启用",
                                        width: 80,
                                        render: (_, row) => {
                                            const supply = overview?.supplies?.find((item) => item.provider === row.provider || item.id === `builtin-provider-${row.provider}`);
                                            const on = supply ? supply.enabled : row.enabled && overview?.pool.enabled !== false;
                                            return <Switch size="small" checked={on} disabled={isSaving} onChange={(enabled) => void togglePoolProvider(row.provider, enabled)} />;
                                        },
                                    },
                                    {
                                        title: "健康",
                                        width: 100,
                                        render: (_, row) => {
                                            const supply = overview?.supplies?.find((item) => item.provider === row.provider || item.id === `builtin-provider-${row.provider}`);
                                            const on = supply ? supply.enabled : row.enabled && overview?.pool.enabled !== false;
                                            return <ChannelHealthBadge health={row.health} enabled={on} />;
                                        },
                                    },
                                    {
                                        title: "账号",
                                        width: 110,
                                        render: (_, row) => (
                                            <Typography.Link
                                                onClick={() => changePoolTab("accounts", row.provider)}
                                                title={`可用 ${row.activeAccounts} · 额度耗尽 ${row.health?.quota || 0} · 停用 ${row.health?.disabled || 0} · 失效 ${row.health?.dead || 0} · 待验证 ${row.health?.pending || 0}`}
                                            >
                                                {row.activeAccounts}/{row.accounts} 可用
                                            </Typography.Link>
                                        ),
                                    },
                                    {
                                        title: "优先级",
                                        width: 100,
                                        render: (_, row) => (
                                            <Flex vertical>
                                                <span>
                                                    {settings?.private.builtinProviders?.find((item) => item.provider === row.provider)?.priority ??
                                                        ({ chatgpt: 200, grok: 200, byteplus: 190, adobe: 180, muse: 170 } as Record<string, number>)[row.provider] ??
                                                        200}
                                                </span>
                                                <Typography.Text type="secondary" className="text-xs">
                                                    池内 {row.poolPriority}
                                                </Typography.Text>
                                            </Flex>
                                        ),
                                    },
                                    {
                                        title: "权重",
                                        width: 80,
                                        render: (_, row) => (
                                            <Flex vertical>
                                                <span>{settings?.private.builtinProviders?.find((item) => item.provider === row.provider)?.weight ?? 1}</span>
                                                <Typography.Text type="secondary" className="text-xs">
                                                    池内 {row.poolWeight}
                                                </Typography.Text>
                                            </Flex>
                                        ),
                                    },
                                    {
                                        title: "代理 / 提取 API",
                                        width: 240,
                                        render: (_, row) => (
                                            <Flex vertical gap={2}>
                                                <Typography.Text className="text-xs" ellipsis={{ tooltip: row.proxy || "默认代理" }}>
                                                    {row.proxy || "默认代理"}
                                                </Typography.Text>
                                                <Typography.Text type="secondary" className="text-xs" ellipsis={{ tooltip: row.extractApi || "默认提取 API" }}>
                                                    {row.extractApi || "默认提取 API"}
                                                </Typography.Text>
                                                {row.traffic ? (
                                                    <Typography.Text type="secondary" className="text-xs">
                                                        代理 {formatTrafficBytes(row.traffic.proxy_bytes)}
                                                        {row.traffic.direct_bytes > 0 ? ` · 省 ${formatTrafficBytes(row.traffic.direct_bytes)}` : ""}
                                                    </Typography.Text>
                                                ) : null}
                                            </Flex>
                                        ),
                                    },
                                    {
                                        title: "模型",
                                        width: 240,
                                        render: (_, row) => <PoolModelTags row={row} />,
                                    },
                                    {
                                        title: "操作",
                                        key: "actions",
                                        width: 88,
                                        fixed: "right",
                                        render: (_, row) => (
                                            <Button type="text" size="small" disabled={isSaving} onClick={() => setPoolRow(row)}>
                                                编辑
                                            </Button>
                                        ),
                                    },
                                ]}
                            />
                        </div>
                        {activeTab === "pool" && poolTab === "accounts" ? <AccountsPanel provider={accountProvider} onProviderChange={(provider) => changePoolTab("accounts", provider)} /> : null}
                        <div hidden={poolTab !== "logs"}>
                            <PoolLogsPanel />
                        </div>
                        <div hidden={poolTab !== "settings"}>
                            <PoolSettingsPanel />
                        </div>
                    </div>
                    <div hidden={activeTab !== "external"}>
                        <Flex justify="space-between" align="center" gap={16} wrap style={{ marginBottom: 16 }}>
                            <Typography.Text type="secondary">{channels.length} 个外部渠道（LecAPI 等）· baseUrl / Key / 读模型 / 启用 / 优先级，与号池分表单维护</Typography.Text>
                            <Space>
                                <Button disabled={isSaving} onClick={() => setRoutingDrawerOpen(true)}>
                                    路由说明
                                </Button>
                                <Button disabled={!settings || isSaving} onClick={() => setProtocolDrawerOpen(true)}>
                                    协议模板
                                </Button>
                                <Button type="primary" icon={<PlusOutlined />} disabled={!settings || isSaving} onClick={() => openChannelDrawer(null)}>
                                    添加外部渠道
                                </Button>
                            </Space>
                        </Flex>
                        <Table<ExternalChannelRow>
                            rowKey="_rowKey"
                            loading={isSaving}
                            scroll={{ x: 1100 }}
                            pagination={false}
                            dataSource={channelTableData}
                            columns={[
                                {
                                    title: "#",
                                    width: 56,
                                    render: (_, row) => <Typography.Text type="secondary">{row._index + 1}</Typography.Text>,
                                },
                                {
                                    title: "渠道",
                                    width: 180,
                                    render: (_, row) => (
                                        <Flex vertical>
                                            <Typography.Link strong onClick={() => openChannelDrawer(row._index)}>
                                                {row.name || "未命名渠道"}
                                            </Typography.Link>
                                            <Typography.Text type="secondary" className="text-xs">
                                                {row.protocol || "openai"}
                                            </Typography.Text>
                                        </Flex>
                                    ),
                                },
                                {
                                    title: "Base URL",
                                    width: 240,
                                    render: (_, row) => (
                                        <Typography.Text className="text-xs" ellipsis={{ tooltip: row.baseUrl }}>
                                            {row.baseUrl || "—"}
                                        </Typography.Text>
                                    ),
                                },
                                {
                                    title: "启用",
                                    width: 80,
                                    render: (_, row) => (
                                        <Switch size="small" checked={row.enabled} disabled={isSaving} onChange={(enabled) => void persistChannels(channels.map((channel, index) => (index === row._index ? { ...channel, enabled } : channel)))} />
                                    ),
                                },
                                {
                                    title: "健康",
                                    width: 100,
                                    render: (_, row) =>
                                        testDurations[row.id || row._index] ? (
                                            <Tag color={testDurations[row.id || row._index].ok ? "green" : "red"}>{testDurations[row.id || row._index].text}</Tag>
                                        ) : (
                                            <Typography.Text type="secondary">未测试</Typography.Text>
                                        ),
                                },
                                {
                                    title: "优先级",
                                    width: 80,
                                    render: (_, row) => row.priority || 0,
                                },
                                {
                                    title: "权重",
                                    width: 80,
                                    render: (_, row) => row.weight,
                                },
                                {
                                    title: "模型",
                                    width: 240,
                                    render: (_, row) => <ModelTags names={row.models.map((model) => ({ name: model.model, off: model.disabled }))} />,
                                },
                                {
                                    title: "操作",
                                    key: "actions",
                                    width: 220,
                                    fixed: "right",
                                    render: (_, row) => (
                                        <Space size={4}>
                                            <Button type="text" size="small" disabled={isSaving} onClick={() => openChannelDrawer(row._index)}>
                                                编辑
                                            </Button>
                                            <Button type="text" size="small" disabled={isSaving} onClick={() => setViewChannelIndex(row._index)}>
                                                读模型
                                            </Button>
                                            <Button type="text" size="small" disabled={isSaving} onClick={() => copyChannel(row._index)}>
                                                复制
                                            </Button>
                                            <Button
                                                type="text"
                                                size="small"
                                                danger
                                                disabled={isSaving}
                                                onClick={() =>
                                                    modal.confirm({
                                                        title: `删除渠道 ${row.name}？`,
                                                        content: "仅移除此渠道及其模型映射，保留对外模型与统一价格。没有其他渠道承接的模型将无法生成。",
                                                        okText: "删除",
                                                        cancelText: "取消",
                                                        okButtonProps: { danger: true },
                                                        onOk: async () => {
                                                            if (!(await persistChannels(channels.filter((_, index) => index !== row._index)))) throw new Error("删除失败");
                                                        },
                                                    })
                                                }
                                            >
                                                删除
                                            </Button>
                                        </Space>
                                    ),
                                },
                            ]}
                        />
                    </div>
                </Spin>
            </Card>
            {token ? (
                <PoolChannelDrawer
                    token={token}
                    row={poolRow}
                    pool={overview?.pool || null}
                    builtinProvider={poolRow ? settings?.private.builtinProviders?.find((item) => item.provider === poolRow.provider) || null : null}
                    legacyAliases={settings?.private.poolModelAliases || []}
                    isSaving={isSaving}
                    onClose={() => setPoolRow(null)}
                    onSaveProviderMappings={saveProviderMappings}
                    onMigrateLegacyAliases={migrateLegacyAliases}
                    onChanged={() => void Promise.all([poolChannels.reload(), loadOverview(), loadChannels()])}
                />
            ) : null}

            <Drawer title="调度路由说明" width="min(720px, calc(100vw - 32px))" open={routingDrawerOpen} onClose={() => setRoutingDrawerOpen(false)} destroyOnHidden>
                <Typography.Title level={5}>总览</Typography.Title>
                <Typography.Paragraph>
                    一次请求会先按<strong>逻辑模型</strong>找出所有匹配路由（能力 / 分辨率 / 时长等），再去掉管理员关闭的平台，最后按优先级与权重排序后做故障转移。站点侧若选定了某个内置平台渠道，会通过{" "}
                    <Typography.Text code>X-Preferred-Provider</Typography.Text> 把调度钉在该平台上。
                </Typography.Paragraph>
                <Typography.Title level={5}>1. preferred_provider（钉选平台）</Typography.Title>
                <Typography.Paragraph>
                    <Typography.Text code>WithPreferredProvider</Typography.Text> 把首选平台写入上下文；
                    <Typography.Text code>filterPreferredProviderRoutes</Typography.Text> 只保留该平台的路由。空值表示不钉选，仍参与跨平台调度。
                </Typography.Paragraph>
                <Typography.Title level={5}>2. matchingRoutes → orderRoutes（筛选与排序）</Typography.Title>
                <Typography.Paragraph>
                    <Typography.Text code>matchingRoutes</Typography.Text>：能力匹配 → 过滤关闭平台 → 应用 preferred_provider → <Typography.Text code>orderRoutes</Typography.Text>。
                    排序规则：有效优先级高者优先（路由覆盖优先于平台默认）；同优先级按权重加权随机；同组内可 fast-failover 换账号 / 换路由。
                </Typography.Paragraph>
                <Typography.Title level={5}>3. 站点优先级 vs 池内优先级</Typography.Title>
                <Typography.Paragraph>渠道列表里的「站点优先级 / 权重」与兼容 API 渠道比较；「池内优先级 / 权重」只影响同平台账号之间的调度。路由上的优先级 / 权重覆盖为空时继承平台值（见 effective_priority / effective_weight）。</Typography.Paragraph>
                <Typography.Title level={5}>4. route_details（运营可见）</Typography.Title>
                <Typography.Paragraph>
                    管理端概览用 <Typography.Text code>RouteDetails</Typography.Text> 列出每条逻辑模型路由的有效优先级 / 权重、平台是否启用，以及绑定 / 可用 / 冷却账号数，与真实调度字段一致，便于对照本页渠道健康徽章。
                </Typography.Paragraph>
                <Typography.Title level={5}>5. 故障转移</Typography.Title>
                <Typography.Paragraph type="secondary" className="!mb-0">
                    文本路由在未写出响应体前可换路由；图片 / 视频按账号池与 fastFailover 策略跳过饱和或失败账号。额度不足、凭据失效的账号不会进入可用集合。
                </Typography.Paragraph>
            </Drawer>

            <Drawer title="协议模板" width="min(1120px, calc(100vw - 32px))" open={protocolDrawerOpen} onClose={() => setProtocolDrawerOpen(false)} destroyOnHidden>
                {settings ? (
                    <ProtocolTemplatesEditor templates={protocolTemplates} channels={channels} isSaving={isSaving} onSave={(templates) => persistSettings((latest) => ({ ...latest, private: { ...latest.private, protocolTemplates: templates } }))} />
                ) : null}
            </Drawer>
            <Drawer title={`${viewChannelIndex === null ? "渠道" : channels[viewChannelIndex]?.name} · 接入模型`} width="min(800px, 100vw)" open={viewChannelIndex !== null} onClose={() => setViewChannelIndex(null)}>
                <Input.Search allowClear placeholder="搜索模型名称或 ID" value={detailKeyword} onChange={(event) => setDetailKeyword(event.target.value)} className="mb-4" />
                <Table
                    rowKey="model"
                    size="small"
                    pagination={{ pageSize: 10 }}
                    scroll={{ x: 640 }}
                    dataSource={(viewChannelIndex === null ? [] : channels[viewChannelIndex]?.models || []).filter((model) =>
                        `${model.model} ${model.upstreamModel} ${managedModels.find((item) => item.id === model.model)?.name || ""}`.toLowerCase().includes(detailKeyword.toLowerCase()),
                    )}
                    columns={[
                        {
                            title: "对外模型 / 上游映射",
                            render: (_, model: AdminChannelModel) => (
                                <Flex vertical>
                                    <Typography.Link onClick={() => showModel(model.model)}>{managedModels.find((item) => item.id === model.model)?.name || model.model}</Typography.Link>
                                    <Typography.Text type="secondary" className="text-xs">
                                        {model.model} → {model.upstreamModel}
                                    </Typography.Text>
                                </Flex>
                            ),
                        },
                        { title: "本渠道能力", render: (_, model: AdminChannelModel) => <Typography.Text className="text-xs">{capabilitySummary(model)}</Typography.Text> },
                        {
                            title: "模型配置",
                            render: (_, model: AdminChannelModel) => {
                                const managed = managedModels.find((item) => item.id === model.model);
                                return (
                                    <Space direction="vertical" size={2}>
                                        <Typography.Text type={managed?.enabled ? "success" : "secondary"}>{!managed ? "未加入目录" : managed.enabled ? "已开放" : "未开放"}</Typography.Text>
                                        {managed && !hasPricing(managed, settings?.public.modelChannel.pricingRules.filter((rule) => rule.model === model.model) || []) ? <Typography.Text type="warning">待定价</Typography.Text> : null}
                                        <Typography.Link onClick={() => showModel(model.model)}>{managed ? "模型配置 →" : "添加到目录 →"}</Typography.Link>
                                    </Space>
                                );
                            },
                        },
                    ]}
                />
            </Drawer>

            <Drawer
                title={editingChannelIndex === null ? "添加外部渠道" : "编辑外部渠道"}
                open={isChannelDrawerOpen}
                width="min(1120px, calc(100vw - 32px))"
                onClose={closeChannelDrawer}
                extra={
                    <Space>
                        <Button disabled={isSaving} onClick={closeChannelDrawer}>
                            取消
                        </Button>
                        <Button type="primary" loading={isSaving} onClick={() => void saveChannel()}>
                            保存
                        </Button>
                    </Space>
                }
                destroyOnHidden
            >
                <Form form={channelForm} disabled={isSaving} layout="vertical" requiredMark={false} initialValues={emptyChannel}>
                    <Form.Item name="id" hidden>
                        <Input />
                    </Form.Item>
                    <Tabs
                        activeKey={channelEditorTab}
                        onChange={setChannelEditorTab}
                        items={[
                            { key: "connection", label: "基础配置" },
                            { key: "models", label: "模型映射" },
                        ]}
                    />
                    <div hidden={channelEditorTab !== "connection"}>
                        {editingChannelIndex === null ? (
                            <Alert
                                type="info"
                                showIcon
                                className="!mb-4"
                                message="添加外部渠道（LecAPI 等）"
                                description={
                                    <span>
                                        协议模板已从主 Tab 移入此处高级能力。需要自定义 HTTP 模板时，可先
                                        <Typography.Link className="!mx-1" onClick={() => setProtocolDrawerOpen(true)}>
                                            管理协议模板
                                        </Typography.Link>
                                        再选择协议。
                                    </span>
                                }
                            />
                        ) : null}
                        <Row gutter={16}>
                            <Col xs={24} md={9}>
                                <Form.Item name="name" label="渠道名称" rules={[{ required: true, message: "请输入渠道名称" }]}>
                                    <Input />
                                </Form.Item>
                            </Col>
                            <Col xs={12} md={5}>
                                <Form.Item name="protocol" label="协议">
                                    <Select
                                        options={[
                                            { label: "OpenAI 兼容", value: "openai" },
                                            { label: "AutoDL ComfyUI", value: "autodl_comfyui" },
                                            { label: "自定义 HTTP", value: "custom_http" },
                                        ]}
                                        onChange={(value) => {
                                            if (value === "autodl_comfyui" && !channelForm.getFieldValue("baseUrl")) channelForm.setFieldValue("baseUrl", "https://autodl.art");
                                        }}
                                    />
                                </Form.Item>
                            </Col>
                            {channelProtocol === "custom_http" ? (
                                <Col span={24}>
                                    <Form.Item name="templateId" label="协议模板" rules={[{ required: true, message: "请选择协议模板" }]} extra="模板决定上传、生成和任务查询方式；修改协议会保留当前模型与已保存密钥。">
                                        <Select
                                            options={protocolTemplates.map((item) => ({ value: item.id, label: `${item.name} · v${item.revision}` }))}
                                            onChange={(id) => {
                                                const item = protocolTemplates.find((template) => template.id === id);
                                                if (item?.defaultBaseUrl) channelForm.setFieldValue("baseUrl", item.defaultBaseUrl);
                                            }}
                                        />
                                    </Form.Item>
                                    {selectedTemplate ? (
                                        <Alert
                                            type="info"
                                            showIcon
                                            className="mb-4"
                                            title={selectedTemplate.id === "vividai" ? "VividAI 使用根地址 https://vividai.run，单次生成 1 张图片。视频比例不传给上游，参考素材由服务端上传。" : "请确认模型能力与模板支持的操作一致。"}
                                            description="模型列表仅用于发现模型名称，分辨率、参考素材数量、音轨能力及价格需要按渠道实际支持填写。"
                                        />
                                    ) : null}
                                </Col>
                            ) : null}
                            <Col xs={12} md={5}>
                                <Form.Item name="weight" label="默认权重" tooltip="同优先级的来源按权重分流；可在模型的来源列表中按模型覆盖">
                                    <InputNumber min={1} max={1000} step={1} className="!w-full" />
                                </Form.Item>
                            </Col>
                            <Col xs={12} md={5}>
                                <Form.Item name="priority" label="默认优先级" tooltip="数值越大越先使用。兼容 API 默认 0；内置平台默认 ChatGPT/Grok 200、BytePlus 190、Adobe 180">
                                    <InputNumber min={0} max={1000} step={1} className="!w-full" />
                                </Form.Item>
                            </Col>
                            <Col xs={12} md={5}>
                                <Form.Item name="enabled" label="启用" valuePropName="checked">
                                    <Switch />
                                </Form.Item>
                            </Col>
                            <Col xs={24} md={12}>
                                <Form.Item name="baseUrl" label="接口地址" rules={[{ required: true, message: "请输入接口地址" }]}>
                                    <Input />
                                </Form.Item>
                            </Col>
                            <Col xs={24} md={12}>
                                <Form.Item
                                    name="apiKey"
                                    label={channelProtocol === "autodl_comfyui" ? "AutoDL ComfyUI Token" : "API Key"}
                                    rules={editingChannelIndex === null ? [{ required: true, message: channelProtocol === "autodl_comfyui" ? "请输入 AutoDL Token" : "请输入 API Key" }] : []}
                                >
                                    <Input.Password placeholder={editingChannelIndex === null ? "" : `留空则沿用已保存的${channelProtocol === "autodl_comfyui" ? " Token" : " API Key"}`} />
                                </Form.Item>
                            </Col>
                            <Col span={24}>
                                <Form.Item name="remark" label="备注">
                                    <Input.TextArea rows={3} />
                                </Form.Item>
                            </Col>
                        </Row>
                    </div>
                    <div hidden={channelEditorTab !== "models"}>
                        <Row gutter={16}>
                            <Col span={24}>
                                <Form.Item label="渠道可用模型" extra="先选择模型，再为每个模型声明当前渠道实际支持的操作和分辨率。">
                                    <Flex align="center" gap={12} wrap>
                                        <Button onClick={() => openChannelModelSelector()}>选择模型</Button>
                                        {editingChannelIndex !== null ? (
                                            <Button
                                                onClick={() => {
                                                    closeChannelDrawer();
                                                    openTestDialog(editingChannelIndex);
                                                }}
                                            >
                                                模型测试
                                            </Button>
                                        ) : null}
                                        {channelProtocol === "openai" ? (
                                            <Button icon={<ReloadOutlined />} loading={isFetchingChannelModels} onClick={() => void fetchChannelModelList()}>
                                                拉取模型
                                            </Button>
                                        ) : null}
                                        <Button onClick={openMappingEditor}>模型映射</Button>
                                        <Typography.Text type="secondary">{channelModelNames(channelFormModels).length} 个模型</Typography.Text>
                                    </Flex>
                                </Form.Item>
                            </Col>
                            <Col span={24}>
                                <ChannelModelCapabilitiesEditor managedModels={managedModels} />
                            </Col>
                        </Row>
                    </div>
                </Form>
            </Drawer>

            <Modal
                title={
                    <Space size={12}>
                        选择渠道模型
                        <Typography.Text type="secondary">
                            已选择 {modelSelectSelected.length} / {uniqueModels([...modelSelectSource, ...modelSelectExisting]).length}
                        </Typography.Text>
                    </Space>
                }
                open={isModelSelectorOpen}
                width={960}
                onCancel={closeChannelModelSelector}
                footer={
                    <Space>
                        <Button onClick={closeChannelModelSelector}>取消</Button>
                        <Button type="primary" onClick={confirmChannelModelSelector}>
                            确定
                        </Button>
                    </Space>
                }
                destroyOnHidden
            >
                <Flex vertical gap={14}>
                    <Flex gap={12} wrap>
                        <Input.Search placeholder="搜索模型" allowClear value={modelSelectKeyword} onChange={(event) => setModelSelectKeyword(event.target.value)} style={{ flex: "1 1 260px" }} />
                        <Space.Compact style={{ flex: "1 1 320px" }}>
                            <Input value={modelSelectNewModel} placeholder="输入模型名称" onChange={(event) => setModelSelectNewModel(event.target.value)} onPressEnter={addModelInSelector} />
                            <Button onClick={addModelInSelector}>增加模型</Button>
                            {channelProtocol === "openai" ? (
                                <Button icon={<ReloadOutlined />} loading={isFetchingChannelModels} onClick={() => void fetchChannelModelList()}>
                                    拉取模型列表
                                </Button>
                            ) : null}
                        </Space.Compact>
                    </Flex>
                    <Typography.Text type="secondary">
                        新获取的模型默认不选中；确认后更新所选模型能力，已有对外模型的价格不变。
                        {channelProtocol === "openai" ? "系统通过 OpenAI /models?extended=true 拉取模型及能力；上游不支持时可手动增加。" : "AutoDL 不在线拉取模型；请手动增加对外模型，并在模型配置中填写工作流。"}
                    </Typography.Text>
                    <Tabs
                        activeKey={modelSelectTab}
                        onChange={(key) => setModelSelectTab(key as ModelSelectTabKey)}
                        items={[
                            { key: "new", label: "新获取的模型 (" + modelSelectGroups.new.length + ")" },
                            { key: "current", label: "已有的模型 (" + modelSelectGroups.current.length + ")" },
                        ]}
                    />
                    <Flex justify="space-between" align="center" gap={12} wrap>
                        <Typography.Text type="secondary">
                            当前列表已选择 {activeSelectedCount} / {activeModelSelectModels.length}
                        </Typography.Text>
                        <Space size={8}>
                            <Button
                                size="small"
                                disabled={!activeModelSelectModels.length || activeSelectedCount === activeModelSelectModels.length}
                                onClick={() => setModelSelectSelected((current) => uniqueModels([...current, ...activeModelSelectModels]))}
                            >
                                全选当前列表
                            </Button>
                            <Button
                                size="small"
                                disabled={!activeSelectedCount}
                                onClick={() => {
                                    const active = new Set(activeModelSelectModels);
                                    setModelSelectSelected((current) => current.filter((model) => !active.has(model)));
                                }}
                            >
                                取消当前列表
                            </Button>
                        </Space>
                    </Flex>
                    <div style={{ maxHeight: 420, overflowY: "auto", borderTop: "1px solid var(--ant-color-border-secondary)", paddingTop: 8 }}>
                        {activeModelSelectModels.length ? (
                            <div style={{ display: "grid", gridTemplateColumns: "repeat(2, minmax(0, 1fr))", columnGap: 24, rowGap: 2 }}>
                                {activeModelSelectModels.map((model) => {
                                    const checked = modelSelectSelected.includes(model);
                                    const summary = discoveredSummary(discoveredModels[model]);
                                    const toggle = () => setModelSelectSelected((current) => (checked ? current.filter((item) => item !== model) : uniqueModels([...current, model])));
                                    return (
                                        <div
                                            key={model}
                                            role="checkbox"
                                            aria-checked={checked}
                                            tabIndex={0}
                                            className="flex min-w-0 cursor-pointer items-center gap-2 rounded-md px-2 py-1.5 hover:bg-muted/60"
                                            onClick={toggle}
                                            onKeyDown={(event) => (event.key === " " || event.key === "Enter" ? (event.preventDefault(), toggle()) : undefined)}
                                        >
                                            <Checkbox checked={checked} onClick={(event) => event.stopPropagation()} onChange={toggle} />
                                            <Typography.Text strong ellipsis={{ tooltip: model }} style={{ flex: 1, minWidth: 0 }}>
                                                {model}
                                            </Typography.Text>
                                            {summary.length ? (
                                                <Typography.Text type="secondary" ellipsis={{ tooltip: summary.join(" · ") }} style={{ flexShrink: 0, maxWidth: "55%", fontSize: 12 }}>
                                                    {summary.join(" · ")}
                                                </Typography.Text>
                                            ) : null}
                                        </div>
                                    );
                                })}
                            </div>
                        ) : (
                            <div style={{ padding: "48px 0", textAlign: "center" }}>
                                <Typography.Text type="secondary">没有匹配的模型</Typography.Text>
                            </div>
                        )}
                    </div>
                </Flex>
            </Modal>

            <Modal
                title={
                    <Space>
                        {testChannel?.name || "渠道"} 接入检查<Typography.Text type="secondary">共 {testChannel?.models.length || 0} 个模型</Typography.Text>
                    </Space>
                }
                open={testChannelIndex !== null}
                width={920}
                onCancel={closeTestDialog}
                footer={
                    <Space>
                        <Button onClick={closeTestDialog}>取消</Button>
                        <Button type="primary" disabled={!selectedTestModels.length || testingModels.length > 0} onClick={() => void batchTestModels()}>
                            批量检查 {selectedTestModels.length} 个模型
                        </Button>
                    </Space>
                }
                destroyOnHidden
            >
                <Flex vertical gap={12}>
                    <Typography.Text type="secondary">
                        {testChannel?.protocol === "autodl_comfyui" ? "AutoDL 接入检查会校验工作流、JSON 模板及 Token 的 ComfyUI API 权限，不会提交付费生成任务。" : "接入检查只校验上游模型列表，不提交生成任务；检查通过不代表实际生成一定成功。"}
                    </Typography.Text>
                    <Input.Search placeholder="搜索模型..." allowClear value={testKeyword} onChange={(event) => setTestKeyword(event.target.value)} />
                    <Table
                        rowKey="model"
                        pagination={false}
                        scroll={{ y: 420 }}
                        dataSource={testModels}
                        rowSelection={{ selectedRowKeys: selectedTestModels, onChange: (keys) => setSelectedTestModels(keys.map(String)) }}
                        columns={[
                            { title: "对外模型", dataIndex: "model", render: (value) => <Typography.Text strong>{value}</Typography.Text> },
                            { title: "上游模型", dataIndex: "upstreamModel", render: (value) => <Typography.Text type="secondary">{value}</Typography.Text> },
                            {
                                title: "状态",
                                dataIndex: "model",
                                width: 260,
                                render: (value) => {
                                    if (testingModels.includes(value)) return <Tag icon={<LoadingOutlined className="animate-spin" />}>检查中</Tag>;
                                    const result = testResults[value];
                                    if (!result) return <Tag>未开始</Tag>;
                                    return result.status === "success" ? (
                                        <Space size={6} wrap>
                                            <Tag color="success">校验通过</Tag>
                                            <Typography.Text type="secondary">检查耗时: {result.duration}</Typography.Text>
                                        </Space>
                                    ) : (
                                        <Typography.Text type="danger">{result.message}</Typography.Text>
                                    );
                                },
                            },
                            {
                                title: "操作",
                                key: "actions",
                                width: 120,
                                align: "right",
                                render: (_, item) => (
                                    <Button size="small" loading={testingModels.includes(item.model)} onClick={() => void testModelOnline(item.model)}>
                                        检查接入
                                    </Button>
                                ),
                            },
                        ]}
                    />
                </Flex>
            </Modal>
        </main>
    );
}

function normalizeChannel(item: Partial<AdminModelChannel> = {}): AdminModelChannel {
    return {
        id: item.id,
        templateId: item.templateId,
        protocol: item.protocol === "autodl_comfyui" || item.protocol === "custom_http" ? item.protocol : "openai",
        name: item.name?.trim() || "",
        baseUrl: item.baseUrl?.trim() || "",
        apiKey: item.apiKey || "",
        models: normalizeChannelModels(item.models || []),
        weight: Math.min(1000, Math.max(1, Number(item.weight) || 1)),
        priority: Math.min(1000, Math.max(0, Math.floor(Number(item.priority) || 0))),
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
                modality: normalizeToken(item.modality || inferModelModality(model)),
                operations: Array.from(new Set((item.operations || []).map(normalizeToken).filter(Boolean))),
                aspectRatios: Array.from(new Set((item.aspectRatios || []).map(normalizeToken).filter(Boolean))),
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
                ...sourceOverrides(item),
            },
        ];
    });
}

// sourceOverrides keeps the per-model source settings edited on the models tab.
function sourceOverrides(item: Partial<AdminChannelModel>): Pick<AdminChannelModel, "disabled" | "priority" | "weight"> {
    const out: Pick<AdminChannelModel, "disabled" | "priority" | "weight"> = {};
    if (item.disabled) out.disabled = true;
    if (typeof item.priority === "number" && Number.isFinite(item.priority)) out.priority = Math.min(1000, Math.max(0, Math.floor(item.priority)));
    if (typeof item.weight === "number" && Number.isFinite(item.weight)) out.weight = Math.min(1000, Math.max(1, Math.floor(item.weight)));
    return out;
}

function defaultComfyUIWorkflow() {
    return { workflowId: "", requestTemplate: '{\n  "prompt": "${prompt}"\n}', valueMaps: "{}" };
}

function createChannelModel(model: string, managedModels: AdminManagedModel[], discovered?: AdminDiscoveredModel): AdminChannelModel {
    const managedModel = managedModels.find((item) => item.id === model);
    const modality = discovered?.modality || managedModel?.modality || inferModelModality(model);
    return normalizeChannelModels([
        {
            model,
            upstreamModel: model,
            modality,
            operations: managedModel?.operations?.length ? managedModel.operations : inferModelOperations(model, modality),
            aspectRatios: discovered?.supportedRatios?.length ? discovered.supportedRatios : managedModel?.aspectRatios || [],
            resolutionTiers: discovered?.supportedResolutions?.length ? discovered.supportedResolutions : managedModel?.resolutionTiers?.length ? managedModel.resolutionTiers : modality === "image" ? ["1k"] : modality === "video" ? ["480p", "720p"] : [],
            durations: discovered?.supportedDurations?.length ? discovered.supportedDurations : managedModel?.durations || [],
            maxReferenceImages: discovered?.referenceCapabilityProvided ? discovered.maxReferenceImages : managedModel?.maxReferenceImages || 0,
            maxReferenceVideos: discovered?.referenceVideosProvided ? discovered.maxReferenceVideos : managedModel?.maxReferenceVideos || 0,
            maxReferenceAudios: discovered?.referenceAudiosProvided ? discovered.maxReferenceAudios : managedModel?.maxReferenceAudios || 0,
            maxReferenceMedia: discovered?.referenceMediaProvided ? discovered.maxReferenceMedia : managedModel?.maxReferenceMedia || 0,
            supportsAudioOutput: discovered?.audioOutputProvided ? discovered.supportsAudioOutput : managedModel?.supportsAudioOutput === true,
            referenceMode: discovered?.referenceCapabilityProvided ? discovered.referenceMode : managedModel?.referenceMode || "none",
        },
    ])[0];
}

function normalizeDurations(items: number[] = []) {
    return Array.from(new Set(items.map((item) => Math.floor(Number(item))).filter((item) => item > 0))).sort((a, b) => a - b);
}

function normalizeReferenceMode(value?: string): "frame" | "asset" | "mixed" | "none" {
    return value === "frame" || value === "asset" || value === "mixed" ? value : "none";
}

function collectKnownModels(settings: AdminSettings) {
    return uniqueModels([
        ...(settings.public.modelChannel.availableModels || []),
        ...(settings.public.modelChannel.models || []).map((item) => item.id),
        ...(settings.public.modelChannel.pricingRules || []).map((item) => item.model),
        ...Object.keys(settings.public.modelChannel.modelAspectRatios || {}),
        ...settings.private.channels.flatMap((channel) => channelModelNames(channel.models || [])),
        ...(settings.private.poolModelAliases || []).map((item) => item.name),
    ]);
}

function buildModelSelectGroups(sourceModels: string[], existingModels: string[]): Record<ModelSelectTabKey, string[]> {
    const source = uniqueModels(sourceModels);
    const existing = uniqueModels(existingModels);
    const existingSet = new Set(existing);
    return { new: source.filter((model) => !existingSet.has(model)), current: existing };
}

function channelModelNames(items: AdminChannelModel[]) {
    return uniqueModels(items.map((item) => item.model));
}

function uniqueModels(models: string[]) {
    return Array.from(new Set(models.filter(Boolean)));
}

function discoveredSummary(item?: AdminDiscoveredModel) {
    if (!item) return [];
    const parts: string[] = [];
    if (item.modality) parts.push(item.modality);
    if (item.supportedRatios?.length) parts.push("比例 " + item.supportedRatios.length);
    if (item.supportedResolutions?.length) parts.push(item.supportedResolutions.map((value) => value.toUpperCase()).join("/"));
    if (item.supportedDurations?.length) {
        const min = Math.min(...item.supportedDurations);
        const max = Math.max(...item.supportedDurations);
        parts.push(min === max ? `${min} 秒` : `${min}-${max} 秒`);
    }
    if (item.referenceCapabilityProvided && item.maxReferenceImages) parts.push("参考图 " + item.maxReferenceImages);
    if (item.referenceVideosProvided && item.maxReferenceVideos) parts.push("参考视频 " + item.maxReferenceVideos);
    if (item.referenceAudiosProvided && item.maxReferenceAudios) parts.push("参考音频 " + item.maxReferenceAudios);
    if (item.referenceMediaProvided && item.maxReferenceMedia) parts.push("合计 " + item.maxReferenceMedia);
    if (item.audioOutputProvided && item.supportsAudioOutput) parts.push("音频输出");
    return parts;
}

function normalizeToken(value: string) {
    return value.trim().toLowerCase();
}

function normalizeResolutionTier(value: string) {
    const normalized = normalizeToken(value);
    if (normalized === "low") return "1k";
    if (normalized === "medium") return "2k";
    if (normalized === "high" || normalized === "2160") return "4k";
    if (normalized === "480") return "480p";
    if (normalized === "720") return "720p";
    if (normalized === "1080") return "1080p";
    if (normalized.includes("4k")) return "4k";
    return normalized;
}

function parseMapping(text: string): Record<string, string> {
    let parsed: unknown;
    try {
        parsed = JSON.parse(text.trim() || "{}");
    } catch {
        throw new Error("模型映射需为 JSON 对象");
    }
    if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) throw new Error("模型映射需为 JSON 对象");
    const result: Record<string, string> = {};
    for (const [name, upstream] of Object.entries(parsed as Record<string, unknown>)) {
        if (!name.trim() || typeof upstream !== "string" || !upstream.trim()) throw new Error(`映射 ${name} 的上游模型需为非空字符串`);
        result[name.trim()] = upstream.trim();
    }
    return result;
}
