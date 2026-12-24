"use client";

import { DeleteOutlined, ExperimentOutlined, ImportOutlined, InboxOutlined, ReloadOutlined, SyncOutlined } from "@ant-design/icons";
import { Alert, Button, Input, InputNumber, Modal, Popconfirm, Select, Space, Switch, Table, Tag, Tooltip, Typography, Upload } from "antd";
import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useMemo, useState } from "react";

import { parseCredentialFile, parseCredentialImports, uniqueCredentialImports } from "@/lib/gateway/credential";
import { ACCOUNT_PROVIDERS } from "@/lib/gateway/models";
import { gatewayApi, type GatewayAccount } from "@/services/api/gateway";
import { formatTime, providerLabels, useGatewayAction, useGatewayQuery, useGatewayToken } from "../../account-pool/use-gateway";
import { AccountTestModal } from "../../account-pool/accounts/account-test-modal";

type ImportItem = { provider: string; credential: unknown; label?: string; source?: string };

const healthColors: Record<string, string> = { healthy: "green", degraded: "orange", unhealthy: "red", active: "green", quota: "orange", pending: "blue", disabled: "default", dead: "red", busy: "gold" };
const healthLabels: Record<string, string> = { healthy: "健康", degraded: "受限", unhealthy: "异常", active: "可用", quota: "额度耗尽", pending: "待验证", disabled: "已停用", dead: "凭据失效", busy: "忙碌" };
const quotaStateLabels: Record<string, string> = { available: "有额度", empty: "额度耗尽", unknown: "未探测" };
const quotaBucketLabels: Record<string, string> = { "chatgpt.image": "图片", "chatgpt.text": "对话", "byteplus.computing_points": "通用", "grok.media": "媒体", "grok.text": "对话", "muse.image": "图片", "muse.video": "视频" };
const quotaUnitLabels: Record<string, string> = { generations: "次", credits: "积分", points: "积分" };

function formatQuota(remaining: number | null, total: number | null, unit = "") {
    return remaining == null ? "待查询" : `${remaining}${total == null ? "" : `/${total}`}${unit ? ` ${quotaUnitLabels[unit] || unit}` : ""}`;
}

function formatMuseRemaining(expiresAt?: string) {
    if (!expiresAt) return "待保活";
    const ms = Date.parse(expiresAt) - Date.now();
    if (!Number.isFinite(ms)) return "待保活";
    if (ms <= 0) return "已过期";
    const hours = ms / 3_600_000;
    if (hours >= 48) return `剩 ${Math.floor(hours / 24)} 天`;
    if (hours >= 1) return `剩 ${Math.floor(hours)} 小时`;
    return `剩 ${Math.max(1, Math.floor(ms / 60_000))} 分钟`;
}

const statusFilterOptions = [
    { value: "", label: "全部状态" },
    { value: "active", label: "可用" },
    { value: "disabled", label: "已停用" },
    { value: "quota", label: "额度耗尽" },
    { value: "pending", label: "待验证" },
    { value: "dead", label: "凭据失效" },
    { value: "busy", label: "忙碌" },
];

/** Account CRUD against the gateway API — not mixed into settings JSON saves. */
export function AccountsPanel({ provider, onProviderChange }: { provider: string; onProviderChange: (provider: string) => void }) {
    const token = useGatewayToken();
    const run = useGatewayAction();
    const [page, setPage] = useState(1);
    const [limit, setLimit] = useState(20);
    const [status, setStatus] = useState("");
    const [keyword, setKeyword] = useState("");
    const [importOpen, setImportOpen] = useState(false);
    const [importText, setImportText] = useState("");
    const [fileItems, setFileItems] = useState<ImportItem[]>([]);
    const [uploadedFiles, setUploadedFiles] = useState<{ name: string; count: number }[]>([]);
    const [importWeight, setImportWeight] = useState(0);
    const [importing, setImporting] = useState(false);
    const [importProgress, setImportProgress] = useState("");
    const [importResult, setImportResult] = useState("");
    const [testing, setTesting] = useState<GatewayAccount | null>(null);
    const [selectedIds, setSelectedIds] = useState<string[]>([]);
    const [batching, setBatching] = useState(false);
    const [busyIds, setBusyIds] = useState<Record<string, boolean>>({});
    const queryClient = useQueryClient();

    useEffect(() => {
        setSelectedIds([]);
    }, [page, limit, provider, status, keyword]);

    const accounts = useGatewayQuery(["accounts", page, limit, provider, status, keyword], (t) => gatewayApi.accounts(t, { page, limit, provider, status, q: keyword }), { refetchInterval: 15000 });
    const models = useGatewayQuery(["models"], gatewayApi.models);
    const importItems = useMemo(() => uniqueCredentialImports([...parseCredentialImports(importText), ...fileItems]) as ImportItem[], [fileItems, importText]);
    const deadCount = Object.values(accounts.data?.provider_health || {}).reduce((sum, counts) => sum + Number(counts?.dead || 0), 0);

    const submitImport = async () => {
        if (!importItems.length) return setImportResult("未识别到可导入的账号凭据");
        setImporting(true);
        setImportResult("");
        const failures: string[] = [];
        let succeeded = 0;
        for (let index = 0; index < importItems.length; index++) {
            const item = importItems[index];
            setImportProgress(`正在导入 ${index + 1} / ${importItems.length}…`);
            try {
                const created = await gatewayApi.importAccount(token, {
                    provider: item.provider,
                    credential: item.credential,
                    ...(item.label ? { label: item.label } : {}),
                });
                succeeded++;
                if (importWeight && created.data?.id) await gatewayApi.updateAccount(token, created.data.id, { weight: importWeight });
            } catch (error) {
                const name = item.label || item.source || item.provider;
                failures.push(`${name}: ${error instanceof Error ? error.message : "导入失败"}`);
            }
        }
        setImporting(false);
        setImportProgress("");
        await accounts.refetch();
        if (!failures.length) {
            setImportOpen(false);
            setImportText("");
            setFileItems([]);
            setUploadedFiles([]);
            setImportResult("");
        } else setImportResult(`成功 ${succeeded} · 失败 ${failures.length} · ${failures.slice(0, 3).join("；")}`);
    };

    const batchSetStatus = async (next: "active" | "disabled") => {
        if (!selectedIds.length) return;
        const label = next === "active" ? "启用" : "停用";
        const ids = [...selectedIds];
        setBatching(true);
        try {
            const result = await run(async (t) => {
                const out = await gatewayApi.batchUpdateAccounts(t, ids, next);
                if (out.failed) {
                    throw new Error(`${label}成功 ${out.updated}，失败 ${out.failed}${out.error ? `：${out.error}` : ""}`);
                }
                return out;
            }, `已批量${label} ${ids.length} 个账号`);
            if (result) setSelectedIds([]);
        } finally {
            setBatching(false);
        }
    };

    const markBusy = (id: string, busy: boolean) => setBusyIds((prev) => ({ ...prev, [id]: busy }));

    const accountsQueryKey = ["admin", "gateway", "accounts", page, limit, provider, status, keyword, token] as const;

    const patchAccountLocal = (accountId: string, patch: (item: GatewayAccount) => GatewayAccount) => {
        queryClient.setQueryData(accountsQueryKey, (previous: { data?: GatewayAccount[] } | undefined) => {
            if (!previous?.data) return previous;
            return { ...previous, data: previous.data.map((item) => (item.id === accountId ? patch(item) : item)) };
        });
    };

    const runOnAccount = async <T,>(accountId: string, fn: (t: string) => Promise<T>, success?: string, optimistic?: (item: GatewayAccount) => GatewayAccount) => {
        if (optimistic) patchAccountLocal(accountId, optimistic);
        markBusy(accountId, true);
        try {
            return await run(fn, success);
        } finally {
            markBusy(accountId, false);
        }
    };

    const batchDelete = async () => {
        if (!selectedIds.length) return;
        const ids = [...selectedIds];
        setBatching(true);
        try {
            const result = await run(async (t) => {
                let updated = 0;
                let failed = 0;
                let error = "";
                for (const id of ids) {
                    try {
                        await gatewayApi.deleteAccount(t, id);
                        updated++;
                    } catch (err) {
                        failed++;
                        if (!error) error = err instanceof Error ? err.message : "删除失败";
                    }
                }
                if (failed) throw new Error(`删除成功 ${updated}，失败 ${failed}${error ? `：${error}` : ""}`);
                return updated;
            }, `已删除 ${ids.length} 个账号`);
            if (result !== undefined) setSelectedIds([]);
        } finally {
            setBatching(false);
        }
    };

    return (
        <>
            <Space style={{ width: "100%", justifyContent: "space-between", marginBottom: 16 }} wrap>
                <Space wrap>
                    <Select
                        aria-label="筛选平台"
                        value={provider}
                        onChange={(value) => (onProviderChange(value), setPage(1))}
                        style={{ width: 180 }}
                        options={[
                            { value: "", label: "全部平台" },
                            ...ACCOUNT_PROVIDERS.map((value: string) => ({ value, label: `${providerLabels[value] || value}${accounts.data?.provider_counts?.[value] != null ? ` (${accounts.data.provider_counts[value]})` : ""}` })),
                        ]}
                    />
                    <Select value={status} onChange={(value) => (setStatus(value), setPage(1))} style={{ width: 140 }} options={statusFilterOptions} />
                    <Input.Search allowClear placeholder="搜索账号 / 邮箱 / ID" onSearch={(value) => (setKeyword(value), setPage(1))} style={{ width: 260 }} />
                </Space>
                <Space wrap>
                    <Button icon={<ReloadOutlined />} onClick={() => void accounts.refetch()} loading={accounts.isFetching}>
                        刷新
                    </Button>
                    <Popconfirm
                        title={`删除全部 ${deadCount} 个凭据失效账号？`}
                        description="手动停用但凭据有效的账号不会删除。此操作不可恢复。"
                        okText="删除"
                        okButtonProps={{ danger: true }}
                        cancelText="取消"
                        disabled={!deadCount || batching}
                        onConfirm={() => void run((t) => gatewayApi.deleteDeadAccounts(t), "已删除失效账号")}
                    >
                        <Button danger icon={<DeleteOutlined />} disabled={!deadCount}>
                            删除失效账号{deadCount ? ` ${deadCount}` : ""}
                        </Button>
                    </Popconfirm>
                    <Button type="primary" icon={<ImportOutlined />} onClick={() => setImportOpen(true)}>
                        导入账号
                    </Button>
                </Space>
            </Space>
            {selectedIds.length ? (
                <Space style={{ marginBottom: 12 }} wrap>
                    <Typography.Text type="secondary">已选 {selectedIds.length} 个</Typography.Text>
                    <Button size="small" loading={batching} onClick={() => void batchSetStatus("active")}>
                        批量启用
                    </Button>
                    <Button size="small" loading={batching} onClick={() => void batchSetStatus("disabled")}>
                        批量停用
                    </Button>
                    <Popconfirm
                        title={`删除选中的 ${selectedIds.length} 个账号？`}
                        description="将从号池移除，绑定的路由与额度桶会一并清理。"
                        okText="删除"
                        okButtonProps={{ danger: true }}
                        cancelText="取消"
                        disabled={batching}
                        onConfirm={() => void batchDelete()}
                    >
                        <Button size="small" danger loading={batching} icon={<DeleteOutlined />}>
                            批量删除
                        </Button>
                    </Popconfirm>
                    <Button size="small" type="text" disabled={batching} onClick={() => setSelectedIds([])}>
                        取消选择
                    </Button>
                </Space>
            ) : null}
            <Table<GatewayAccount>
                rowKey="id"
                loading={accounts.isLoading}
                dataSource={accounts.data?.data || []}
                scroll={{ x: 1680 }}
                size="small"
                column={{ className: "whitespace-nowrap" }}
                rowSelection={{
                    selectedRowKeys: selectedIds,
                    onChange: (keys) => setSelectedIds(keys.map(String)),
                    getCheckboxProps: (item) => ({ disabled: !["active", "disabled"].includes(item.status) }),
                }}
                pagination={{
                    current: page,
                    pageSize: limit,
                    total: accounts.data?.total || 0,
                    showSizeChanger: true,
                    pageSizeOptions: [10, 20, 50, 100, 200],
                    onChange: (next, size) => (size !== limit ? (setLimit(size), setPage(1)) : setPage(next)),
                }}
                columns={[
                    { title: "平台", dataIndex: "provider", width: 128, fixed: "left", render: (value: string) => providerLabels[value] || value },
                    { title: "账号", width: 240, render: (_: unknown, item: GatewayAccount) => <Typography.Text ellipsis={{ tooltip: item.id }}>{item.label || item.email || item.id}</Typography.Text> },
                    {
                        title: "健康",
                        dataIndex: "health",
                        width: 108,
                        render: (value: string, item: GatewayAccount) => (
                            <Tooltip title={item.readiness_detail}>
                                <Tag color={healthColors[value] || "default"}>{healthLabels[value] || value}</Tag>
                            </Tooltip>
                        ),
                    },
                    {
                        title: "剩余额度",
                        dataIndex: "quota_state",
                        width: 280,
                        ellipsis: { showTitle: false },
                        render: (value: string, item: GatewayAccount) => {
                            if (item.provider === "muse") {
                                const session = item.muse_session;
                                const limitTags = [item.video_limited ? "视频限额" : "", item.image_limited ? "图片限额" : ""].filter(Boolean);
                                const summary = [...limitTags, `会话${formatMuseRemaining(item.session_expires_at)}`, session?.one_tap_ready ? "免密续期✓" : "仅48h保活"].join(" · ");
                                const lines = [
                                    item.video_limited ? "视频额度：已达上限（自动跳过，不影响生图）" : "",
                                    item.image_limited ? "图片额度：已达上限（自动跳过，不影响视频）" : "",
                                    (item.video_limited || item.image_limited) && item.quota_recover_at ? `预计自动恢复：${formatTime(item.quota_recover_at)}` : "",
                                    `工作区租约 (hatch_vml)：${formatTime(session?.vml_expires_at)}`,
                                    `主会话 (hatch_sess)：${formatTime(session?.sess_expires_at)}`,
                                    `免密凭据 (__Host-hatch_one_tap)：${session?.one_tap_ready ? (session?.onetap_expires_at ? formatTime(session.onetap_expires_at) : "已就绪") : "未包含"}`,
                                    `上次保活：${formatTime(session?.last_keepalive_at)}`,
                                    session?.last_one_tap_at ? `上次免密续签：${formatTime(session.last_one_tap_at)}` : "",
                                    session?.renew_note ? `状态：${session.renew_note}` : "",
                                    session?.renew_error ? `最近异常：${session.renew_error}` : "",
                                ].filter(Boolean);
                                return (
                                    <Tooltip
                                        title={
                                            <div>
                                                {lines.map((line, index) => (
                                                    <div key={index}>{line}</div>
                                                ))}
                                            </div>
                                        }
                                    >
                                        <span className="block truncate tabular-nums">{summary}</span>
                                    </Tooltip>
                                );
                            }
                            const quotas =
                                item.provider === "adobe"
                                    ? (["image", "video"] as const).map((kind) => {
                                          const quota = item.adobe_model_quotas?.[kind];
                                          const limited = kind === "image" ? item.image_limited : item.video_limited;
                                          return {
                                              label: `${kind === "image" ? "图片" : "视频"} ${limited ? "已用完" : quota ? formatQuota(quota.remaining, quota.total, "generations") : "待查询"}`,
                                              detail: `查询时间：${formatTime(quota?.checked_at)}`,
                                          };
                                      })
                                    : (item.quota_buckets || []).map((bucket) => ({
                                          label: `${quotaBucketLabels[bucket.name] || bucket.name} ${formatQuota(bucket.remaining, bucket.total, bucket.unit)}`,
                                          detail: `预占 ${bucket.reserved} · 重置：${formatTime(bucket.reset_at)} · 刷新：${formatTime(bucket.refreshed_at)}`,
                                      }));
                            return (
                                <Tooltip
                                    title={
                                        quotas.length
                                            ? quotas.map((quota, index) => (
                                                  <div key={index}>
                                                      {quota.label}
                                                      <br />
                                                      {quota.detail}
                                                  </div>
                                              ))
                                            : undefined
                                    }
                                >
                                    <span className="block truncate tabular-nums">{quotas.map((quota) => quota.label).join(" · ") || quotaStateLabels[value] || "—"}</span>
                                </Tooltip>
                            );
                        },
                    },
                    {
                        title: "权重",
                        width: 100,
                        render: (_: unknown, item: GatewayAccount) => (
                            <InputNumber
                                key={`w-${item.id}-${item.weight}`}
                                size="small"
                                min={-1000}
                                max={1000}
                                defaultValue={item.weight}
                                disabled={Boolean(busyIds[item.id]) || batching}
                                onBlur={(event) => {
                                    const value = Number(event.target.value);
                                    if (value !== item.weight) void runOnAccount(item.id, (t) => gatewayApi.updateAccount(t, item.id, { weight: value }), "权重已更新");
                                }}
                            />
                        ),
                    },
                    {
                        title: "并发上限",
                        width: 120,
                        render: (_: unknown, item: GatewayAccount) => (
                            <Tooltip title={item.provider === "chatgpt" ? "新导入的 ChatGPT 账号默认为 1" : "0 表示不限"}>
                                <InputNumber
                                    key={`c-${item.id}-${item.max_concurrency}`}
                                    size="small"
                                    min={0}
                                    max={1000}
                                    defaultValue={item.max_concurrency}
                                    disabled={Boolean(busyIds[item.id]) || batching}
                                    onBlur={(event) => {
                                        const value = Number(event.target.value);
                                        if (value !== item.max_concurrency) void runOnAccount(item.id, (t) => gatewayApi.updateAccount(t, item.id, { max_concurrency: value }), "并发已更新");
                                    }}
                                />
                            </Tooltip>
                        ),
                    },
                    { title: "进行中", dataIndex: "active_jobs", width: 88 },
                    { title: "成功 / 失败", width: 120, render: (_: unknown, item: GatewayAccount) => `${item.success_total} / ${item.fail_total}` },
                    { title: "最近使用", width: 168, render: (_: unknown, item: GatewayAccount) => formatTime(item.last_used_at) },
                    {
                        title: "启用",
                        width: 80,
                        render: (_: unknown, item: GatewayAccount) => (
                            <Switch
                                size="small"
                                checked={item.status === "active"}
                                disabled={!(["active", "disabled"].includes(item.status) || (item.provider === "muse" && item.status === "quota")) || Boolean(busyIds[item.id]) || batching}
                                onChange={(checked) =>
                                    void runOnAccount(
                                        item.id,
                                        (t) => gatewayApi.updateAccount(t, item.id, { status: checked ? "active" : "disabled" }),
                                        "状态已更新",
                                        (current) => ({ ...current, status: checked ? "active" : "disabled", health: checked ? (current.health === "disabled" ? "active" : current.health) : "disabled" }),
                                    )
                                }
                            />
                        ),
                    },
                    {
                        title: "操作",
                        width: 200,
                        fixed: "right",
                        render: (_: unknown, item: GatewayAccount) => (
                            <Space size={4}>
                                <Button type="text" size="small" icon={<ExperimentOutlined />} disabled={Boolean(busyIds[item.id])} onClick={() => setTesting(item)}>
                                    测试
                                </Button>
                                <Tooltip title={item.provider === "muse" ? "续期并检测会话" : "刷新额度"}>
                                    <Button
                                        type="text"
                                        size="small"
                                        icon={<SyncOutlined />}
                                        loading={Boolean(busyIds[item.id])}
                                        disabled={batching}
                                        onClick={() => void runOnAccount(item.id, (t) => gatewayApi.refreshQuota(t, item.id), item.provider === "muse" ? "会话已续期" : "额度已刷新")}
                                    />
                                </Tooltip>
                                <Popconfirm
                                    title="删除该账号？"
                                    description="将从号池移除，路由与额度桶会一并清理。"
                                    okText="删除"
                                    okButtonProps={{ danger: true }}
                                    cancelText="取消"
                                    disabled={Boolean(busyIds[item.id]) || batching}
                                    onConfirm={() => void runOnAccount(item.id, (t) => gatewayApi.deleteAccount(t, item.id), "已删除")}
                                >
                                    <Button type="text" size="small" danger icon={<DeleteOutlined />} disabled={Boolean(busyIds[item.id]) || batching}>
                                        删除
                                    </Button>
                                </Popconfirm>
                            </Space>
                        ),
                    },
                ]}
            />

            <Modal
                open={importOpen}
                title="导入账号凭据"
                okText={`导入${importItems.length ? ` ${importItems.length} 个` : ""}`}
                cancelText="取消"
                confirmLoading={importing}
                onOk={() => void submitImport()}
                onCancel={() => setImportOpen(false)}
                width={680}
                destroyOnHidden
            >
                <Space direction="vertical" style={{ width: "100%" }}>
                    <Typography.Text type="secondary">
                        粘贴 Access Token / Cookie / SSO / 完整多账号 JSON（数组、每行 JSON/NDJSON、或 accounts 数组包裹）；平台会自动识别。也可上传 .json / .txt / .ndjson / .jsonl / .zip（ZIP 内嵌套文本文件会递归识别多个 Adobe 等账号）。Adobe
                        按当前格式入库：cookie 必填，arp_session_token 可选（兼容 x-arp-session-id 等别名）；email / ims_sid / 顶层 sherlockToken 忽略。Muse 支持原始 Cookie 或含 cookies / cookies_exp 的 JSON，包含 __Host-hatch_one_tap 时自动开启 One-Tap
                        免密续期。
                    </Typography.Text>
                    <Input.TextArea rows={8} value={importText} onChange={(event) => setImportText(event.target.value)} placeholder="每行一条凭据" />
                    <Upload.Dragger
                        multiple
                        accept=".json,.txt,.ndjson,.jsonl,.zip,application/json,application/zip,text/plain"
                        showUploadList={false}
                        disabled={importing}
                        beforeUpload={async (file) => {
                            try {
                                const items = (await parseCredentialFile(file)) as ImportItem[];
                                setFileItems((previous) => [...previous, ...items]);
                                setUploadedFiles((previous) => [...previous, { name: file.name, count: items.length }]);
                                setImportResult("");
                            } catch (error) {
                                setImportResult(`${file.name}: ${error instanceof Error ? error.message : "文件解析失败"}`);
                            }
                            return false;
                        }}
                    >
                        <p className="ant-upload-drag-icon">
                            <InboxOutlined />
                        </p>
                        <p className="ant-upload-text">点击或拖拽上传 .zip 压缩包 / .json / .txt / .ndjson</p>
                        <p className="ant-upload-hint">支持直接上传含多个账号 JSON 文件的 ZIP 压缩包（自动递归解压并过滤无关文件）</p>
                    </Upload.Dragger>
                    {uploadedFiles.length ? (
                        <Space wrap align="center">
                            {uploadedFiles.map((file, index) => (
                                <Tag key={`${file.name}-${index}`} color="green">
                                    {file.name}（识别 {file.count} 个）
                                </Tag>
                            ))}
                            <Button
                                size="small"
                                type="link"
                                disabled={importing}
                                onClick={() => {
                                    setFileItems([]);
                                    setUploadedFiles([]);
                                    setImportResult("");
                                }}
                            >
                                清空已选文件
                            </Button>
                        </Space>
                    ) : null}
                    <Space>
                        <Typography.Text>导入后权重</Typography.Text>
                        <InputNumber min={-1000} max={1000} value={importWeight} onChange={(value) => setImportWeight(Number(value) || 0)} />
                        {importProgress ? <Typography.Text type="secondary">{importProgress}</Typography.Text> : null}
                    </Space>
                    <Space wrap>
                        {Object.entries(importItems.reduce<Record<string, number>>((counts, item) => ({ ...counts, [item.provider]: (counts[item.provider] || 0) + 1 }), {})).map(([name, count]) => (
                            <Tag key={name} color="blue">
                                {providerLabels[name] || name} × {count}
                            </Tag>
                        ))}
                    </Space>
                    {importResult ? <Alert type="warning" showIcon message={importResult} /> : null}
                </Space>
            </Modal>
            {testing ? <AccountTestModal account={testing} models={models.data?.data || []} onClose={() => setTesting(null)} /> : null}
        </>
    );
}
