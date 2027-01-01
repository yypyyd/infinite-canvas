"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { App, Button, Card, Checkbox, Empty, Skeleton, Switch, Tag } from "antd";
import { PencilLine, PlugZap, Plus, RefreshCw, ShieldCheck, Trash2 } from "lucide-react";
import { useState } from "react";

import { UserMCPServerEditorModal } from "@/components/user-mcp-server-editor-modal";
import { deleteUserMCPServer, fetchUserMCPServers, normalizeMcpAuthType, refreshUserMCPServer, saveUserMCPServer, updateUserMCPTools, type McpAuthType, type UserMCPServer } from "@/services/api/user-mcp-servers";
import { useUserStore } from "@/stores/use-user-store";

const authLabels: Record<McpAuthType, string> = { none: "无需鉴权", bearer: "Bearer API Key", header: "自定义请求头" };

export function McpServerSection() {
    const { message, modal } = App.useApp();
    const queryClient = useQueryClient();
    const token = useUserStore((state) => state.token);
    const userId = useUserStore((state) => state.user?.id || "");

    const [editorOpen, setEditorOpen] = useState(false);
    const [editing, setEditing] = useState<UserMCPServer | null>(null);
    const [togglingServerId, setTogglingServerId] = useState<string | null>(null);
    const [refreshingId, setRefreshingId] = useState<string | null>(null);
    const [toolPendingKey, setToolPendingKey] = useState<string | null>(null);

    const queryKey = ["user-mcp-servers", userId];
    const serversQuery = useQuery({
        queryKey,
        queryFn: () => fetchUserMCPServers(token),
        enabled: Boolean(token && userId),
    });

    const syncServers = (updater: (items: UserMCPServer[]) => UserMCPServer[]) => {
        queryClient.setQueryData(queryKey, (current: UserMCPServer[] | undefined) => updater(current || []));
    };

    const saveServerInCache = (saved: UserMCPServer) => {
        syncServers((items) => (items.some((item) => item.id === saved.id) ? items.map((item) => (item.id === saved.id ? saved : item)) : [...items, saved]));
    };

    const toggleMutation = useMutation({
        mutationFn: (item: UserMCPServer) => {
            setTogglingServerId(item.id);
            return saveUserMCPServer(token, {
                id: item.id,
                name: item.name,
                endpoint: item.endpoint,
                authType: normalizeMcpAuthType(item.authType),
                authHeader: item.authHeader,
                enabled: !item.enabled,
            });
        },
        onSuccess: (saved) => {
            saveServerInCache(saved);
            message.success(saved.enabled ? `已启用「${saved.name}」` : `已停用「${saved.name}」`);
        },
        onError: (error) => message.error(error instanceof Error ? error.message : "状态更新失败"),
        onSettled: () => setTogglingServerId(null),
    });

    const deleteMutation = useMutation({
        mutationFn: (id: string) => deleteUserMCPServer(token, id),
        onSuccess: (_, id) => {
            syncServers((items) => items.filter((item) => item.id !== id));
            message.success("MCP 服务已删除");
        },
        onError: (error) => message.error(error instanceof Error ? error.message : "删除失败"),
    });

    const refreshMutation = useMutation({
        mutationFn: (id: string) => {
            setRefreshingId(id);
            return refreshUserMCPServer(token, id);
        },
        onSuccess: (saved) => {
            saveServerInCache(saved);
            message.success(`工具列表已刷新，共发现 ${saved.tools?.length || 0} 个工具`);
        },
        onError: (error) => {
            message.error(error instanceof Error ? error.message : "刷新工具失败");
            void queryClient.invalidateQueries({ queryKey });
        },
        onSettled: () => setRefreshingId(null),
    });

    const toolMutation = useMutation({
        mutationFn: (payload: { serverId: string; toolName: string; enabled: boolean }) => {
            setToolPendingKey(`${payload.serverId}:${payload.toolName}`);
            return updateUserMCPTools(token, payload.serverId, [{ name: payload.toolName, enabled: payload.enabled }]);
        },
        onSuccess: (saved, variables) => {
            saveServerInCache(saved);
            message.success(variables.enabled ? `已授权工具「${variables.toolName}」` : `已关闭工具「${variables.toolName}」`);
        },
        onError: (error) => message.error(error instanceof Error ? error.message : "工具权限更新失败"),
        onSettled: () => setToolPendingKey(null),
    });

    const openCreateModal = () => {
        setEditing(null);
        setEditorOpen(true);
    };

    const openEditModal = (item: UserMCPServer) => {
        setEditing(item);
        setEditorOpen(true);
    };

    const items = serversQuery.data || [];

    return (
        <>
            <Card>
                <div className="flex flex-col gap-3 border-b border-border pb-4 sm:flex-row sm:items-start sm:justify-between">
                    <div>
                        <h2 className="text-lg font-semibold">远程 MCP 服务</h2>
                        <p className="mt-1 text-sm text-muted-foreground">
                            接入你自己的远程 MCP 服务，自动发现工具并按项授权。已开启的工具可由画布助手在对话中调用；接入 JSON2Video 或 Shotstack 并开启渲染与状态查询工具后，也可直接在画布「合成成片」中使用云端合片。
                        </p>
                    </div>
                    <Button type="primary" icon={<Plus className="size-4" />} disabled={items.length >= 10} onClick={openCreateModal}>
                        添加 MCP 服务
                    </Button>
                </div>

                <div className="mt-4 flex items-start gap-2.5 rounded-xl border border-border bg-muted/40 px-4 py-3 text-xs leading-5 text-muted-foreground">
                    <ShieldCheck className="mt-0.5 size-4 shrink-0 text-primary" />
                    <div>仅支持 HTTPS 公网地址并拒绝内网、回环及重定向访问；鉴权凭据只在服务端加密保存。单个服务最多读取 200 个工具，图片与视频生成类工具强制禁止启用，避免绕过平台内置模型渠道。</div>
                </div>

                <div className="mt-5">
                    {serversQuery.isLoading ? (
                        <Skeleton active />
                    ) : serversQuery.isError ? (
                        <Empty className="py-10" image={Empty.PRESENTED_IMAGE_SIMPLE} description="MCP 服务配置读取失败" />
                    ) : items.length === 0 ? (
                        <Empty className="py-10" image={Empty.PRESENTED_IMAGE_SIMPLE} description="还没有接入远程 MCP 服务">
                            <Button type="primary" icon={<Plus className="size-4" />} onClick={openCreateModal}>
                                接入第一个 MCP 服务
                            </Button>
                        </Empty>
                    ) : (
                        <div className="flex flex-col gap-3">
                            {items.map((item) => {
                                const authType = normalizeMcpAuthType(item.authType);
                                const tools = item.tools || [];
                                const enabledCount = tools.filter((tool) => tool.enabled && !tool.blocked).length;
                                const connected = item.lastStatus === "connected";
                                return (
                                    <div key={item.id} className="rounded-xl border border-border p-4 transition-colors hover:border-primary/35">
                                        <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
                                            <div className="min-w-0 flex-1">
                                                <div className="flex flex-wrap items-center gap-2">
                                                    <span className="inline-flex items-center gap-1.5 text-base font-semibold">
                                                        <PlugZap className="size-4 text-primary" />
                                                        {item.name}
                                                    </span>
                                                    <Tag className="m-0" color={item.enabled ? (connected ? "green" : item.lastStatus === "error" ? "red" : "default") : "default"}>
                                                        {!item.enabled ? "已停用" : connected ? "已连接" : item.lastStatus === "error" ? "连接异常" : "未连接"}
                                                    </Tag>
                                                    <Tag className="m-0">{authLabels[authType]}</Tag>
                                                    {item.credentialHint ? <span className="rounded bg-muted px-2 py-0.5 font-mono text-xs text-muted-foreground">{item.credentialHint}</span> : null}
                                                </div>
                                                <div className="mt-1.5 break-all font-mono text-xs text-muted-foreground">{item.endpoint}</div>
                                                <div className="mt-1 text-xs text-muted-foreground">
                                                    {item.serverName ? `${item.serverName}${item.serverVersion ? ` v${item.serverVersion}` : ""}${item.protocolVersion ? ` · MCP ${item.protocolVersion}` : ""}` : "尚未获取服务信息"}
                                                    {" · "}
                                                    已授权 {enabledCount}/{tools.length} 个工具
                                                </div>
                                                {item.lastStatus === "error" && item.lastError ? <div className="mt-2 text-xs text-red-500">{item.lastError}</div> : null}
                                            </div>
                                            <div className="flex shrink-0 flex-wrap items-center gap-2">
                                                <Switch size="small" checked={item.enabled} loading={togglingServerId === item.id} onChange={() => toggleMutation.mutate(item)} />
                                                <Button size="small" icon={<RefreshCw className="size-3.5" />} loading={refreshingId === item.id} onClick={() => refreshMutation.mutate(item.id)}>
                                                    刷新工具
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
                                                            title: `删除 MCP 服务「${item.name}」？`,
                                                            content: "删除后，该服务的连接配置、凭据和工具授权会一并移除。",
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

                                        <div className="mt-3 border-t border-border/70 pt-3">
                                            <div className="mb-2 text-xs text-muted-foreground">工具权限（仅开启的工具可被画布助手调用；云端合片还需开启 render_video 及对应状态查询工具；刷新后新增工具默认关闭）</div>
                                            {tools.length ? (
                                                <div className="thin-scrollbar grid max-h-72 gap-2 overflow-y-auto pr-1 md:grid-cols-2">
                                                    {tools.map((tool) => {
                                                        const pending = toolPendingKey === `${item.id}:${tool.name}`;
                                                        const displayTitle = tool.title || tool.name;
                                                        return (
                                                            <div key={tool.name} className={`flex items-start gap-2.5 rounded-lg border border-border px-3 py-2 ${tool.blocked ? "bg-muted/30" : "bg-card"}`}>
                                                                <Checkbox
                                                                    className="mt-0.5"
                                                                    checked={tool.enabled && !tool.blocked}
                                                                    disabled={tool.blocked || Boolean(toolPendingKey) || !item.enabled}
                                                                    onChange={(event) => toolMutation.mutate({ serverId: item.id, toolName: tool.name, enabled: event.target.checked })}
                                                                />
                                                                <div className="min-w-0 flex-1">
                                                                    <div className="flex flex-wrap items-center gap-1.5">
                                                                        <span className="break-all text-xs font-medium">{displayTitle}</span>
                                                                        {tool.blocked ? (
                                                                            <Tag className="m-0" color="red">
                                                                                禁止启用
                                                                            </Tag>
                                                                        ) : tool.readOnly ? (
                                                                            <Tag className="m-0" color="blue">
                                                                                只读
                                                                            </Tag>
                                                                        ) : tool.destructive ? (
                                                                            <Tag className="m-0" color="orange">
                                                                                可能修改数据
                                                                            </Tag>
                                                                        ) : null}
                                                                    </div>
                                                                    {tool.title && tool.name !== tool.title ? <div className="mt-0.5 break-all font-mono text-[11px] text-muted-foreground">{tool.name}</div> : null}
                                                                    {tool.description ? (
                                                                        <div className="mt-1 line-clamp-2 text-xs leading-5 text-muted-foreground" title={tool.description}>
                                                                            {tool.description}
                                                                        </div>
                                                                    ) : null}
                                                                    {tool.blocked && tool.blockedReason ? <div className="mt-1 text-xs text-red-500">{tool.blockedReason}</div> : null}
                                                                </div>
                                                            </div>
                                                        );
                                                    })}
                                                </div>
                                            ) : (
                                                <div className="rounded-lg border border-dashed border-border px-3 py-4 text-center text-xs text-muted-foreground">暂无工具，点击「刷新工具」重新读取。</div>
                                            )}
                                        </div>
                                    </div>
                                );
                            })}
                        </div>
                    )}
                </div>
            </Card>

            <UserMCPServerEditorModal
                open={editorOpen}
                editing={editing}
                onClose={() => {
                    setEditorOpen(false);
                    setEditing(null);
                }}
                onSaved={(saved) => saveServerInCache(saved)}
            />
        </>
    );
}
