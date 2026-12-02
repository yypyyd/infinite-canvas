"use client";

import { ProConfigProvider } from "@ant-design/pro-components";
import { App, Button, Flex, Layout, Menu, Spin, Typography, theme } from "antd";
import { BarChart3, Cpu, ExternalLink, FileText, Images, KeyRound, Layers, LogOut, SlidersHorizontal, Users } from "lucide-react";
import { usePathname, useRouter } from "next/navigation";
import type { ReactNode } from "react";
import { useEffect } from "react";

import { UserStatusActions } from "@/components/layout/user-status-actions";
import { flushActiveWorkspaceChanges } from "@/components/layout/workspace-provider";
import { adminLayoutStyle } from "@/lib/app-theme";
import { useThemeStore } from "@/stores/use-theme-store";
import { useUserStore } from "@/stores/use-user-store";

type AdminMenuItem = {
    key: string;
    icon: ReactNode;
    label: string;
    exact?: boolean;
};

const adminMenus: AdminMenuItem[] = [
    { key: "/admin", icon: <BarChart3 className="size-4" />, label: "运营看板", exact: true },
    { key: "/admin/generation-tasks", icon: <Cpu className="size-4" />, label: "生成任务" },
    { key: "/admin/users", icon: <Users className="size-4" />, label: "用户管理" },
    { key: "/admin/redeem-codes", icon: <KeyRound className="size-4" />, label: "兑换码" },
    { key: "/admin/prompts", icon: <FileText className="size-4" />, label: "提示词管理" },
    { key: "/admin/assets", icon: <Images className="size-4" />, label: "素材库" },
    { key: "/admin/models", icon: <Layers className="size-4" />, label: "供应源" },
    { key: "/admin/settings", icon: <SlidersHorizontal className="size-4" />, label: "系统设置" },
];

const pageTitles: Record<string, string> = {
    "/admin": "运营看板",
    "/admin/generation-tasks": "生成任务",
    "/admin/users": "用户管理",
    "/admin/redeem-codes": "兑换码",
    "/admin/prompts": "提示词管理",
    "/admin/assets": "素材库管理",
    "/admin/models": "供应源",
    "/admin/settings": "系统设置",
    "/admin/account-pool/logs": "供应源 · 号池日志",
    "/admin/account-pool/banned-words": "内容安全",
    "/admin/account-pool/settings": "供应源 · 号池设置",
};

function currentAdminKey(pathname: string) {
    if (pathname.startsWith("/admin/account-pool/banned-words")) return "/admin/settings";
    if (pathname.startsWith("/admin/account-pool")) return "/admin/models";
    if (pathname.startsWith("/admin/channels")) return "/admin/models";
    const exact = adminMenus.find((item) => item.exact && item.key === pathname);
    if (exact) return exact.key;
    return (
        adminMenus
            .filter((item) => !item.exact)
            .sort((left, right) => right.key.length - left.key.length)
            .find((item) => pathname === item.key || pathname.startsWith(`${item.key}/`))?.key || "/admin"
    );
}

export function AdminLayoutClient({ children }: { children: ReactNode }) {
    const { message } = App.useApp();
    const { token: antToken } = theme.useToken();
    const router = useRouter();
    const pathname = usePathname();
    const token = useUserStore((state) => state.token);
    const user = useUserStore((state) => state.user);
    const isReady = useUserStore((state) => state.isReady);
    const logout = useUserStore((state) => state.clearSession);
    const hydrateUser = useUserStore((state) => state.hydrateUser);
    const dark = useThemeStore((state) => state.theme === "dark");
    const activeKey = currentAdminKey(pathname);
    const pageTitle = pageTitles[activeKey] || pageTitles[pathname] || "用户管理";
    const submitLogout = async () => {
        try {
            await flushActiveWorkspaceChanges();
            await logout();
        } catch (error) {
            message.error(error instanceof Error ? error.message : "当前数据尚未保存，无法退出登录");
        }
    };

    useEffect(() => {
        if (!isReady) {
            void hydrateUser();
            return;
        }
        if (!token) {
            router.replace(`/login?redirect=${encodeURIComponent(pathname || "/admin/users")}`);
            return;
        }
        if (user?.role !== "admin") {
            router.replace("/");
        }
    }, [hydrateUser, isReady, pathname, router, token, user?.role]);

    if (!isReady || !token || user?.role !== "admin") {
        const loginHref = `/login?redirect=${encodeURIComponent(pathname || "/admin/users")}`;
        return (
            <div style={{ display: "flex", minHeight: "100vh", alignItems: "center", justifyContent: "center", background: antToken.colorBgLayout, color: antToken.colorText }}>
                <Flex vertical align="center" gap={16}>
                    <Spin />
                    <Typography.Text type="secondary">{isReady ? "正在跳转登录…" : "正在加载管理后台…"}</Typography.Text>
                    {isReady && !token ? (
                        <Button type="primary" href={loginHref}>
                            前往登录
                        </Button>
                    ) : null}
                </Flex>
            </div>
        );
    }

    return (
        <ProConfigProvider dark={dark}>
            <Layout hasSider style={{ height: "100vh", overflow: "hidden", background: antToken.colorBgLayout }}>
                <Layout.Sider
                    width={adminLayoutStyle.siderWidth}
                    style={{
                        height: "100vh",
                        overflow: "hidden",
                        background: antToken.colorBgContainer,
                        borderRight: `1px solid ${antToken.colorBorderSecondary}`,
                    }}
                >
                    <div className="flex h-full flex-col">
                        <div className="flex shrink-0 items-center justify-between px-5" style={{ height: adminLayoutStyle.brandHeight, borderBottom: `1px solid ${antToken.colorBorderSecondary}` }}>
                            <div className="flex items-center gap-2.5">
                                <img src="/brand-mark.png" alt="" className="size-7 rounded-full object-cover ring-1 ring-border" />
                                <span className="font-serif text-[18px] font-semibold tracking-[-0.02em] text-foreground">幻图</span>
                            </div>
                            <span className="rounded-full border border-border bg-surface-2 px-2 py-0.5 font-mono text-[10px] uppercase tracking-[0.14em] text-muted-foreground">ADMIN</span>
                        </div>
                        <div className="thin-scrollbar min-h-0 flex-1 overflow-y-auto">
                            <Menu
                                mode="inline"
                                selectedKeys={[activeKey]}
                                style={adminLayoutStyle.menu}
                                onClick={({ key }) => router.push(String(key))}
                                items={adminMenus.map((menu) => ({
                                    key: menu.key,
                                    icon: menu.icon,
                                    label: menu.label,
                                    style: adminLayoutStyle.menuItem,
                                }))}
                            />
                        </div>
                        <Flex vertical gap={8} style={{ padding: 12, borderTop: `1px solid ${antToken.colorBorderSecondary}` }}>
                            <Button block icon={<ExternalLink className="size-3.5" />} href="/canvas" target="_blank" rel="noreferrer">
                                前往画布
                            </Button>
                            <Button block type="text" icon={<LogOut className="size-3.5" />} onClick={() => void submitLogout()}>
                                退出登录
                            </Button>
                        </Flex>
                    </div>
                </Layout.Sider>
                <Layout style={{ background: antToken.colorBgLayout, minWidth: 0 }}>
                    <Layout.Header
                        style={{
                            display: "flex",
                            alignItems: "center",
                            justifyContent: "space-between",
                            height: adminLayoutStyle.headerHeight,
                            padding: "0 28px",
                            background: antToken.colorBgContainer,
                            borderBottom: `1px solid ${antToken.colorBorderSecondary}`,
                        }}
                    >
                        <div className="flex items-baseline gap-3">
                            <h1 className="m-0 font-serif text-[18px] font-medium leading-none tracking-[-0.015em] text-foreground">{pageTitle}</h1>
                            <span className="hidden font-mono text-[10px] uppercase tracking-[0.18em] text-muted-foreground sm:inline">CONSOLE</span>
                        </div>
                        <Flex align="center" gap={4}>
                            <UserStatusActions showConfig={false} />
                        </Flex>
                    </Layout.Header>
                    <Layout.Content className="thin-scrollbar" style={{ minHeight: 0, overflow: "auto" }}>
                        {children}
                    </Layout.Content>
                </Layout>
            </Layout>
        </ProConfigProvider>
    );
}
