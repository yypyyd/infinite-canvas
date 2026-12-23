"use client";

import { DeleteOutlined, EditOutlined, PercentageOutlined, PlusOutlined, ReloadOutlined, SearchOutlined } from "@ant-design/icons";
import { ProTable, type ProColumns } from "@ant-design/pro-components";
import { Avatar, Button, Card, Col, Divider, Flex, Form, Input, InputNumber, Modal, Row, Select, Space, Tag, Tooltip, Typography } from "antd";
import dayjs from "dayjs";
import { useEffect, useState } from "react";

import type { AdminUser } from "@/services/api/admin";
import { useConfigStore } from "@/stores/use-config-store";
import { UserSpecPricingDrawer } from "./components/user-spec-pricing-drawer";
import { useAdminUsers } from "./use-admin-users";

type ApiKeyAccessMode = "inherit" | "allow" | "deny";
type UserFormValues = Partial<AdminUser> & { password?: string; apiKeyAccessMode?: ApiKeyAccessMode };

const apiKeyAccessOptions: { label: string; value: ApiKeyAccessMode }[] = [
    { label: "跟随全站默认", value: "inherit" },
    { label: "允许使用 API Key", value: "allow" },
    { label: "禁止使用 API Key", value: "deny" },
];

const roleOptions = [
    { label: "普通用户", value: "user" },
    { label: "管理员", value: "admin" },
];

const statusOptions = [
    { label: "正常", value: "active" },
    { label: "禁用", value: "ban" },
];

const groupOptions = [
    { label: "default", value: "default" },
    { label: "vip", value: "vip" },
    { label: "svip", value: "svip" },
];

export default function AdminUsersPage() {
    const { users, keyword, page, pageSize, total, isLoading, searchUsers, changePage, changePageSize, resetFilters, refreshUsers, saveUser: saveAdminUser, adjustCredits, deleteUser } = useAdminUsers();
    const groupRatios = useConfigStore((state) => state.publicSettings?.modelChannel.groupRatios);
    const [form] = Form.useForm<UserFormValues>();
    const [keywordText, setKeywordText] = useState(keyword);
    const [editingUser, setEditingUser] = useState<Partial<AdminUser> | null>(null);
    const [deletingUser, setDeletingUser] = useState<AdminUser | null>(null);
    const [pricingUser, setPricingUser] = useState<AdminUser | null>(null);

    useEffect(() => setKeywordText(keyword), [keyword]);

    useEffect(() => {
        if (!editingUser) return;
        const apiKeyAccessMode: ApiKeyAccessMode = editingUser.apiKeyEnabled === true ? "allow" : editingUser.apiKeyEnabled === false ? "deny" : "inherit";
        form.setFieldsValue({
            role: "user",
            group: "default",
            status: "active",
            ...editingUser,
            webBillingRatio: editingUser.webBillingRatio ?? null,
            apiKeyBillingRatio: editingUser.apiKeyBillingRatio ?? null,
            webConcurrency: editingUser.webConcurrency ?? null,
            apiKeyConcurrency: editingUser.apiKeyConcurrency ?? null,
            apiKeyAccessMode,
            password: "",
        });
    }, [editingUser, form]);

    const userGroupOptions = mergeGroupOptions(groupOptions, Object.keys(groupRatios || {}), editingUser?.group);

    const saveUser = async () => {
        const value = await form.validateFields();
        const { apiKeyAccessMode, ...rest } = value;
        delete rest.credits;
        const apiKeyEnabled = apiKeyAccessMode === "allow" ? true : apiKeyAccessMode === "deny" ? false : null;
        await saveAdminUser({
            ...editingUser,
            ...rest,
            apiKeyEnabled,
            webBillingRatio: normalizeNullableNumber(value.webBillingRatio),
            apiKeyBillingRatio: normalizeNullableNumber(value.apiKeyBillingRatio),
            webConcurrency: normalizeNullableInt(value.webConcurrency),
            apiKeyConcurrency: normalizeNullableInt(value.apiKeyConcurrency),
            password: value.password || undefined,
        });
        setEditingUser(null);
    };

    const saveCredits = async () => {
        if (!editingUser?.id) return;
        await adjustCredits(editingUser.id, form.getFieldValue("credits") || 0);
    };

    const columns: ProColumns<AdminUser>[] = [
        {
            title: "用户",
            dataIndex: "username",
            width: 260,
            render: (_, item) => (
                <Flex align="center" gap={10} style={{ minWidth: 0 }}>
                    <Avatar src={item.avatarUrl || undefined}>{(item.displayName || item.username || "U").slice(0, 1).toUpperCase()}</Avatar>
                    <Flex vertical style={{ minWidth: 0 }}>
                        <Typography.Text strong ellipsis>
                            {item.displayName || item.username}
                        </Typography.Text>
                        <Typography.Text type="secondary" ellipsis>
                            {item.username}
                        </Typography.Text>
                    </Flex>
                </Flex>
            ),
        },
        {
            title: "用户 ID",
            dataIndex: "publicId",
            width: 130,
            render: (_, item) => (
                <Typography.Text type="secondary" copyable={{ text: String(item.publicId) }} ellipsis>
                    {item.publicId}
                </Typography.Text>
            ),
        },
        {
            title: "角色",
            dataIndex: "role",
            width: 100,
            render: (_, item) => <Tag color={item.role === "admin" ? "primary" : "default"}>{item.role === "admin" ? "管理员" : "用户"}</Tag>,
        },
        {
            title: "分组",
            dataIndex: "group",
            width: 100,
            render: (_, item) => <Tag>{item.group || "default"}</Tag>,
        },
        {
            title: "状态",
            dataIndex: "status",
            width: 90,
            render: (_, item) => <Tag color={item.status === "ban" ? "red" : "green"}>{item.status === "ban" ? "禁用" : "正常"}</Tag>,
        },
        {
            title: "账户余额",
            dataIndex: "balanceCents",
            width: 110,
            render: (_, item) => <Typography.Text>¥{(item.balanceCents / 100).toFixed(2)}</Typography.Text>,
        },
        {
            title: "算力点",
            dataIndex: "credits",
            width: 100,
            render: (_, item) => <Typography.Text>{item.credits}</Typography.Text>,
        },
        {
            title: "通道 / 并发",
            key: "channelPolicy",
            width: 190,
            render: (_, item) => renderUserChannelTags(item),
        },
        {
            title: "最近登录",
            dataIndex: "lastLoginAt",
            width: 180,
            render: (_, item) => <Typography.Text type="secondary">{item.lastLoginAt ? dayjs(item.lastLoginAt).format("YYYY-MM-DD HH:mm:ss") : "-"}</Typography.Text>,
        },
        {
            title: "操作",
            key: "actions",
            width: 190,
            align: "right",
            render: (_, item) => (
                <Space size={4}>
                    <Button type="text" size="small" icon={<PercentageOutlined />} onClick={() => setPricingUser(item)}>
                        规格优惠
                    </Button>
                    <Tooltip title="编辑">
                        <Button type="text" size="small" icon={<EditOutlined />} onClick={() => setEditingUser(item)} />
                    </Tooltip>
                    <Tooltip title="删除">
                        <Button danger type="text" size="small" icon={<DeleteOutlined />} onClick={() => setDeletingUser(item)} />
                    </Tooltip>
                </Space>
            ),
        },
    ];

    return (
        <main style={{ padding: 24 }}>
            <Flex vertical gap={16}>
                <Card variant="borderless">
                    <Form layout="vertical">
                        <Row gutter={16} align="bottom">
                            <Col flex="360px">
                                <Form.Item label="关键词">
                                    <Input.Search
                                        value={keywordText}
                                        placeholder="搜索用户 ID、用户名、昵称或邮箱"
                                        allowClear
                                        enterButton={<SearchOutlined />}
                                        onSearch={() => searchUsers(keywordText)}
                                        onChange={(event) => setKeywordText(event.target.value)}
                                    />
                                </Form.Item>
                            </Col>
                            <Col flex="none">
                                <Form.Item>
                                    <Space>
                                        <Button
                                            onClick={() => {
                                                setKeywordText("");
                                                resetFilters();
                                            }}
                                        >
                                            重置
                                        </Button>
                                        <Button type="primary" icon={<ReloadOutlined />} onClick={() => searchUsers(keywordText)}>
                                            查询
                                        </Button>
                                    </Space>
                                </Form.Item>
                            </Col>
                        </Row>
                    </Form>
                </Card>
                <ProTable<AdminUser>
                    rowKey="id"
                    columns={columns}
                    dataSource={users}
                    loading={isLoading}
                    search={false}
                    defaultSize="middle"
                    tableLayout="fixed"
                    cardProps={{ variant: "borderless" }}
                    headerTitle={
                        <Space>
                            <Typography.Text strong>用户列表</Typography.Text>
                            <Tag>{total} 人</Tag>
                        </Space>
                    }
                    options={{ density: true, setting: true, reload: () => void refreshUsers() }}
                    toolBarRender={() => [
                        <Button key="add" type="primary" icon={<PlusOutlined />} onClick={() => setEditingUser({ role: "user", group: "default", status: "active" })}>
                            新增
                        </Button>,
                    ]}
                    pagination={{
                        current: page,
                        pageSize,
                        total,
                        showSizeChanger: true,
                        pageSizeOptions: [10, 20, 50, 100],
                        showTotal: (value) => `共 ${value} 人`,
                        onChange: (nextPage, nextPageSize) => (nextPageSize !== pageSize ? changePageSize(nextPageSize) : changePage(nextPage)),
                    }}
                />
            </Flex>

            <Modal title={editingUser?.id ? "编辑用户" : "新增用户"} open={Boolean(editingUser)} width={680} onCancel={() => setEditingUser(null)} onOk={() => void saveUser()} okText="保存" cancelText="取消" destroyOnHidden>
                <Form form={form} layout="vertical" requiredMark={false}>
                    <Typography.Text strong>基础信息</Typography.Text>
                    <Row gutter={14}>
                        <Col span={12}>
                            <Form.Item name="username" label="用户名" rules={[{ required: true, message: "请输入用户名" }]}>
                                <Input />
                            </Form.Item>
                        </Col>
                        <Col span={12}>
                            <Form.Item name="password" label={editingUser?.id ? "新密码" : "密码"} rules={editingUser?.id ? [] : [{ required: true, message: "请输入密码" }]}>
                                <Input.Password autoComplete="new-password" />
                            </Form.Item>
                        </Col>
                        <Col span={12}>
                            <Form.Item name="displayName" label="昵称">
                                <Input />
                            </Form.Item>
                        </Col>
                        <Col span={12}>
                            <Form.Item name="email" label="邮箱">
                                <Input />
                            </Form.Item>
                        </Col>
                        <Col span={12}>
                            <Form.Item name="role" label="角色" rules={[{ required: true, message: "请选择角色" }]}>
                                <Select options={roleOptions} />
                            </Form.Item>
                        </Col>
                        <Col span={12}>
                            <Form.Item name="group" label="用户分组" rules={[{ required: true, message: "请选择用户分组" }]}>
                                <Select showSearch options={userGroupOptions} />
                            </Form.Item>
                        </Col>
                        <Col span={12}>
                            <Form.Item name="status" label="状态" rules={[{ required: true, message: "请选择状态" }]}>
                                <Select options={statusOptions} />
                            </Form.Item>
                        </Col>
                    </Row>
                    <Divider style={{ margin: "4px 0 16px" }} />
                    <Flex align="center" justify="space-between" style={{ marginBottom: 12 }}>
                        <Typography.Text strong>通道计费与并发覆盖</Typography.Text>
                        <Typography.Text type="secondary">留空或选跟随全站则使用系统设置默认值</Typography.Text>
                    </Flex>
                    <Row gutter={14}>
                        <Col span={12}>
                            <Form.Item
                                name="webBillingRatio"
                                label="网页端计费倍率"
                                extra={
                                    <Flex gap={6} wrap="wrap" className="mt-1">
                                        <Button size="small" onClick={() => form.setFieldValue("webBillingRatio", null)}>
                                            跟随
                                        </Button>
                                        <Button size="small" onClick={() => form.setFieldValue("webBillingRatio", 0)}>
                                            免费 (0)
                                        </Button>
                                        <Button size="small" onClick={() => form.setFieldValue("webBillingRatio", 0.5)}>
                                            半价 (0.5)
                                        </Button>
                                        <Button size="small" onClick={() => form.setFieldValue("webBillingRatio", 1)}>
                                            原价 (1)
                                        </Button>
                                    </Flex>
                                }
                            >
                                <InputNumber min={0} max={10} step={0.1} precision={4} style={{ width: "100%" }} placeholder="留空跟随全站" addonAfter="倍" />
                            </Form.Item>
                        </Col>
                        <Col span={12}>
                            <Form.Item
                                name="apiKeyBillingRatio"
                                label="API Key 计费倍率"
                                extra={
                                    <Flex gap={6} wrap="wrap" className="mt-1">
                                        <Button size="small" onClick={() => form.setFieldValue("apiKeyBillingRatio", null)}>
                                            跟随
                                        </Button>
                                        <Button size="small" onClick={() => form.setFieldValue("apiKeyBillingRatio", 0)}>
                                            免费 (0)
                                        </Button>
                                        <Button size="small" onClick={() => form.setFieldValue("apiKeyBillingRatio", 0.5)}>
                                            半价 (0.5)
                                        </Button>
                                        <Button size="small" onClick={() => form.setFieldValue("apiKeyBillingRatio", 1)}>
                                            原价 (1)
                                        </Button>
                                    </Flex>
                                }
                            >
                                <InputNumber min={0} max={10} step={0.1} precision={4} style={{ width: "100%" }} placeholder="留空跟随全站" addonAfter="倍" />
                            </Form.Item>
                        </Col>
                        <Col span={8}>
                            <Form.Item name="apiKeyAccessMode" label="API Key 权限">
                                <Select options={apiKeyAccessOptions} />
                            </Form.Item>
                        </Col>
                        <Col span={8}>
                            <Form.Item name="webConcurrency" label="网页并发上限" extra="0 为不限">
                                <InputNumber min={0} max={1000} precision={0} style={{ width: "100%" }} placeholder="跟随全站" addonAfter="个" />
                            </Form.Item>
                        </Col>
                        <Col span={8}>
                            <Form.Item name="apiKeyConcurrency" label="API Key 并发上限" extra="0 为不限">
                                <InputNumber min={0} max={1000} precision={0} style={{ width: "100%" }} placeholder="跟随全站" addonAfter="个" />
                            </Form.Item>
                        </Col>
                    </Row>
                    {editingUser?.id ? (
                        <>
                            <Divider style={{ margin: "4px 0 16px" }} />
                            <Typography.Text strong>算力点调整</Typography.Text>
                            <Row gutter={14}>
                                <Col span={12}>
                                    <Form.Item label="算力点">
                                        <Space.Compact style={{ width: "100%" }}>
                                            <Form.Item name="credits" noStyle>
                                                <InputNumber min={0} precision={0} style={{ width: "100%" }} />
                                            </Form.Item>
                                            <Button onClick={() => void saveCredits()}>调整</Button>
                                        </Space.Compact>
                                    </Form.Item>
                                </Col>
                            </Row>
                        </>
                    ) : null}
                </Form>
            </Modal>

            <Modal
                title="删除用户"
                open={Boolean(deletingUser)}
                onCancel={() => setDeletingUser(null)}
                onOk={async () => {
                    if (!deletingUser) return;
                    await deleteUser(deletingUser.id);
                    setDeletingUser(null);
                }}
                okText="删除"
                okButtonProps={{ danger: true }}
                cancelText="取消"
            >
                确定删除「{deletingUser?.displayName || deletingUser?.username}」吗？删除后该账号将无法继续登录。
            </Modal>

            <UserSpecPricingDrawer user={pricingUser} open={Boolean(pricingUser)} onClose={() => setPricingUser(null)} />
        </main>
    );
}

function mergeGroupOptions(baseOptions: { label: string; value: string }[], configuredGroups: string[], currentGroup?: string) {
    const groups = new Set(baseOptions.map((item) => item.value));
    if (currentGroup) groups.add(currentGroup);
    for (const group of configuredGroups) {
        if (group.trim()) groups.add(group.trim());
    }
    return Array.from(groups).map((group) => ({ label: group, value: group }));
}

function normalizeNullableNumber(value: unknown): number | null {
    if (value === null || value === undefined || value === "") return null;
    const parsed = Number(value);
    return Number.isFinite(parsed) ? parsed : null;
}

function normalizeNullableInt(value: unknown): number | null {
    if (value === null || value === undefined || value === "") return null;
    const parsed = Math.floor(Number(value));
    return Number.isFinite(parsed) ? parsed : null;
}

function renderUserChannelTags(item: AdminUser) {
    const tags: { key: string; label: string; color?: string }[] = [];
    if (item.webBillingRatio !== null && item.webBillingRatio !== undefined) {
        tags.push({ key: "web-r", label: item.webBillingRatio === 0 ? "网页免费" : `网页 ${item.webBillingRatio}x`, color: item.webBillingRatio === 0 ? "green" : "blue" });
    }
    if (item.apiKeyEnabled === false) {
        tags.push({ key: "api-off", label: "禁 API", color: "red" });
    } else if (item.apiKeyEnabled === true) {
        tags.push({ key: "api-on", label: "允 API", color: "cyan" });
    }
    if (item.apiKeyBillingRatio !== null && item.apiKeyBillingRatio !== undefined) {
        tags.push({ key: "api-r", label: item.apiKeyBillingRatio === 0 ? "API免费" : `API ${item.apiKeyBillingRatio}x`, color: item.apiKeyBillingRatio === 0 ? "green" : "purple" });
    }
    if (item.webConcurrency !== null && item.webConcurrency !== undefined) {
        tags.push({ key: "web-c", label: item.webConcurrency === 0 ? "网并发∞" : `网并发 ${item.webConcurrency}` });
    }
    if (item.apiKeyConcurrency !== null && item.apiKeyConcurrency !== undefined) {
        tags.push({ key: "api-c", label: item.apiKeyConcurrency === 0 ? "API并发∞" : `API并发 ${item.apiKeyConcurrency}` });
    }
    if (!tags.length) return <Typography.Text type="secondary">跟随全站</Typography.Text>;
    return (
        <Flex gap={4} wrap="wrap">
            {tags.map((tag) => (
                <Tag key={tag.key} color={tag.color} style={{ marginInlineEnd: 0 }}>
                    {tag.label}
                </Tag>
            ))}
        </Flex>
    );
}
