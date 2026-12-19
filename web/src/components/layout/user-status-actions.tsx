"use client";

import type { CSSProperties, RefObject } from "react";
import { useEffect, useState } from "react";
import { App, Avatar, Dropdown, Form, Input, Modal, Tooltip } from "antd";
import { ChevronsUpDown, CircleUserRound, Code2, Cpu, Gift, HandCoins, History, Keyboard, ListChecks, LogIn, LogOut, ReceiptText, Settings2, Shield, ShoppingCart } from "lucide-react";
import type { ItemType } from "antd/es/menu/interface";
import Link from "next/link";

import { AnimatedThemeToggler } from "@/components/ui/animated-theme-toggler";
import { UserOperationActions } from "@/components/layout/user-operation-actions";
import { flushActiveWorkspaceChanges } from "@/components/layout/workspace-provider";
import { CreditSymbol } from "@/constant/credits";
import { canvasThemes } from "@/lib/canvas-theme";
import { redeemCode } from "@/services/api/auth";
import { useConfigStore } from "@/stores/use-config-store";
import { useThemeStore } from "@/stores/use-theme-store";
import { useUserStore } from "@/stores/use-user-store";

type UserStatusActionsProps = {
    showConfig?: boolean;
    variant?: "default" | "canvas" | "rail" | "sidebar";
    onOpenShortcuts?: () => void;
    accountOpen?: boolean;
    onAccountOpenChange?: (open: boolean) => void;
    accountRef?: RefObject<HTMLDivElement | null>;
    getPopupContainer?: (node: HTMLElement) => HTMLElement;
};

function compactCredits(value: number) {
    if (value >= 100000) return `${(value / 10000).toFixed(1)}w`;
    if (value >= 10000) return `${(value / 1000).toFixed(1)}k`;
    return value.toLocaleString();
}

export function UserStatusActions({ showConfig = true, variant = "default", onOpenShortcuts, accountOpen, onAccountOpenChange, accountRef, getPopupContainer }: UserStatusActionsProps) {
    const { message } = App.useApp();
    const [redeemForm] = Form.useForm<{ code: string }>();
    const [redeemOpen, setRedeemOpen] = useState(false);
    const [redeeming, setRedeeming] = useState(false);
    const theme = useThemeStore((state) => state.theme);
    const setTheme = useThemeStore((state) => state.setTheme);
    const token = useUserStore((state) => state.token);
    const user = useUserStore((state) => state.user);
    const setSession = useUserStore((state) => state.setSession);
    const refreshUser = useUserStore((state) => state.refreshUser);
    const logout = useUserStore((state) => state.clearSession);
    const openConfigDialog = useConfigStore((state) => state.openConfigDialog);
    const canvasTheme = canvasThemes[theme];
    const userName = user?.displayName || user?.username || "";
    const credits = user?.effectiveCredits ?? user?.credits ?? 0;
    const creditLabel = user?.creditMode === "shared" ? "企业共享算力余额" : "个人算力余额";
    const avatarUrl = user?.avatarUrl?.trim();
    const avatarText = (userName.trim()[0] || "U").toUpperCase();
    const isCanvas = variant === "canvas";
    const isRail = variant === "rail";
    const isSidebar = variant === "sidebar";
    const tipPlacement = isRail ? "right" : isSidebar ? "top" : "bottom";
    const naturalIconClass = isCanvas
        ? "inline-flex size-8 shrink-0 items-center justify-center rounded-full opacity-75 transition hover:opacity-100 [&_svg]:size-4"
        : isRail
          ? "inline-flex size-9 shrink-0 cursor-pointer items-center justify-center rounded-xl text-muted-foreground transition hover:bg-muted hover:text-foreground [&_svg]:size-[17px]"
          : isSidebar
            ? "inline-flex size-8 shrink-0 cursor-pointer items-center justify-center rounded-lg text-muted-foreground transition hover:bg-muted hover:text-foreground [&_svg]:size-4"
            : "inline-flex size-8 shrink-0 items-center justify-center rounded-full text-muted-foreground transition hover:bg-muted hover:text-foreground [&_svg]:size-4";
    const iconStyle: CSSProperties | undefined = isCanvas ? { color: canvasTheme.node.text } : undefined;
    const creditStyle = iconStyle;
    const creditClass = isCanvas
        ? "flex h-8 shrink-0 items-center gap-1.5 px-1.5 font-mono text-xs font-medium tabular-nums opacity-75 transition hover:opacity-100"
        : "flex h-8 shrink-0 items-center gap-1.5 rounded-full border border-border bg-card px-2.5 font-mono text-xs font-medium tabular-nums text-foreground transition hover:border-primary/40";
    const purchaseClass = isCanvas
        ? "hidden h-8 shrink-0 items-center gap-1 px-1.5 text-xs font-medium opacity-75 transition hover:opacity-100 sm:inline-flex"
        : "hidden h-8 shrink-0 items-center gap-1 rounded-full px-2.5 text-xs font-medium !text-muted-foreground transition hover:bg-muted hover:!text-foreground sm:inline-flex";
    const avatarStyle: CSSProperties | undefined = isCanvas ? { borderColor: canvasTheme.toolbar.border, color: canvasTheme.node.text, background: "transparent" } : undefined;

    useEffect(() => {
        if (!token || !user) return;

        const refreshWhenVisible = () => {
            if (document.visibilityState === "visible") void refreshUser();
        };
        const timer = window.setInterval(refreshWhenVisible, 60000);

        window.addEventListener("focus", refreshWhenVisible);
        document.addEventListener("visibilitychange", refreshWhenVisible);

        return () => {
            window.clearInterval(timer);
            window.removeEventListener("focus", refreshWhenVisible);
            document.removeEventListener("visibilitychange", refreshWhenVisible);
        };
    }, [refreshUser, token, user?.id]);

    const submitRedeemCode = async () => {
        if (!token) return;
        const value = await redeemForm.validateFields();
        setRedeeming(true);
        try {
            const nextUser = await redeemCode(token, value.code);
            setSession(token, nextUser);
            setRedeemOpen(false);
            redeemForm.resetFields();
            message.success(`兑换成功，个人算力 ${nextUser.credits.toLocaleString()} 点`);
        } catch (error) {
            message.error(error instanceof Error ? error.message : "兑换失败");
        } finally {
            setRedeeming(false);
        }
    };

    const submitLogout = async () => {
        try {
            await flushActiveWorkspaceChanges();
            await logout();
        } catch (error) {
            message.error(error instanceof Error ? error.message : "当前数据尚未保存，无法退出登录");
        }
    };

    const menuItems: ItemType[] = [
        {
            key: "user",
            disabled: true,
            label: (
                <div className="min-w-0 py-0.5">
                    <div className="truncate font-medium text-current">{userName}</div>
                    <div className="mt-0.5 truncate text-xs text-muted-foreground">
                        @{user?.username} · {user?.group || "default"}
                    </div>
                </div>
            ),
        },
        { type: "divider" },
        { key: "account", icon: <CircleUserRound className="size-4" />, label: <Link href="/account">个人中心</Link> },
        { key: "tasks", icon: <ListChecks className="size-4" />, label: <Link href="/account?tab=tasks">任务中心</Link> },
        { key: "history", icon: <History className="size-4" />, label: <Link href="/account?tab=history">生成记录</Link> },
        { key: "credits", icon: <ReceiptText className="size-4" />, label: <Link href="/account?tab=credits">算力明细</Link> },
        { key: "referrals", icon: <HandCoins className="size-4" />, label: <Link href="/account?tab=referrals">邀请返佣</Link> },
        { key: "text-models", icon: <Cpu className="size-4" />, label: <Link href="/account?tab=text-models">自有文本模型</Link> },
        { key: "api", icon: <Code2 className="size-4" />, label: <Link href="/account?tab=api">API 接入</Link> },
        ...(user?.role === "admin" ? [{ key: "admin", icon: <Shield className="size-4" />, label: <Link href="/admin">管理后台</Link> }] : []),
        ...(user
            ? [
                  {
                      key: "purchase",
                      icon: <ShoppingCart className="size-4" />,
                      label: <Link href="/account?tab=balance">充值余额</Link>,
                  },
              ]
            : []),
        { key: "redeem", icon: <Gift className="size-4" />, label: "兑换码", onClick: () => setRedeemOpen(true) },
        ...(onOpenShortcuts ? [{ key: "shortcuts", icon: <Keyboard className="size-4" />, label: "快捷键", onClick: onOpenShortcuts }] : []),
        { type: "divider" },
        { key: "logout", icon: <LogOut className="size-4" />, label: "退出登录", onClick: () => void submitLogout() },
    ];

    if (isSidebar) {
        return (
            <>
                <div className="flex w-full flex-col gap-2">
                    {user ? (
                        <Link href="/account?tab=balance" title={`${creditLabel}：${credits.toLocaleString()} 点`} className="flex items-center justify-between gap-2 rounded-xl bg-surface-2/70 px-3 py-2 transition hover:bg-surface-2">
                            <span className="flex min-w-0 items-center gap-1.5 font-mono text-xs font-semibold tabular-nums text-foreground">
                                <CreditSymbol className="text-sm leading-none text-primary" />
                                <span className="truncate">{credits.toLocaleString()}</span>
                            </span>
                            <span className="shrink-0 text-[11px] font-medium text-primary">充值</span>
                        </Link>
                    ) : null}

                    <div className="flex items-center justify-between gap-1 px-0.5">
                        <div className="flex items-center gap-0.5">
                            <UserOperationActions variant="sidebar" />
                            {showConfig ? (
                                <Tooltip title="模型与偏好配置" placement="top">
                                    <button type="button" className={naturalIconClass} onClick={() => openConfigDialog(false)} aria-label="配置">
                                        <Settings2 className="size-4" />
                                    </button>
                                </Tooltip>
                            ) : null}
                        </div>
                        <Tooltip title={theme === "dark" ? "切换到浅色主题" : "切换到深色主题"} placement="top">
                            <span>
                                <AnimatedThemeToggler theme={theme} onThemeChange={setTheme} className={naturalIconClass} aria-label={theme === "dark" ? "切换到浅色主题" : "切换到深色主题"} />
                            </span>
                        </Tooltip>
                    </div>

                    {user ? (
                        <div ref={accountRef}>
                            <Dropdown open={accountOpen} onOpenChange={onAccountOpenChange} trigger={["click"]} placement="topLeft" getPopupContainer={getPopupContainer} styles={{ root: { minWidth: 224 } }} menu={{ items: menuItems }}>
                                <button type="button" className="flex h-10 w-full cursor-pointer items-center justify-between gap-2.5 rounded-xl px-2 text-left transition hover:bg-muted/80" aria-label="账户菜单">
                                    <span className="flex min-w-0 items-center gap-2.5">
                                        <Avatar
                                            size={28}
                                            src={avatarUrl ? <img src={avatarUrl} alt={userName} referrerPolicy="no-referrer" /> : undefined}
                                            alt={userName}
                                            className="shrink-0 !bg-gradient-to-br !from-[#8b5cf6] !to-[#6366f1] !text-xs !font-semibold !text-white"
                                        >
                                            {avatarText}
                                        </Avatar>
                                        <span className="min-w-0">
                                            <span className="block truncate text-[13px] font-medium leading-tight text-foreground">{userName}</span>
                                            <span className="block truncate text-[11px] leading-tight text-muted-foreground">@{user.username}</span>
                                        </span>
                                    </span>
                                    <ChevronsUpDown className="size-3.5 shrink-0 text-muted-foreground" />
                                </button>
                            </Dropdown>
                        </div>
                    ) : (
                        <Link href="/login" prefetch={false} className="studio-gradient-btn flex h-9 w-full items-center justify-center gap-1.5 rounded-xl text-xs font-semibold transition">
                            <LogIn className="size-3.5" />
                            <span>登录 / 注册</span>
                        </Link>
                    )}
                </div>

                <Modal title="兑换码" open={redeemOpen} onCancel={() => setRedeemOpen(false)} onOk={() => void submitRedeemCode()} okText="兑换" cancelText="取消" confirmLoading={redeeming} destroyOnHidden>
                    <Form form={redeemForm} layout="vertical" requiredMark={false}>
                        <Form.Item name="code" label="兑换码" extra="兑换码会增加个人算力；企业共享模式可在企业中心继续转入共享池。" rules={[{ required: true, message: "请输入兑换码" }]}>
                            <Input autoFocus placeholder="请输入购买后获得的兑换码" onPressEnter={() => void submitRedeemCode()} />
                        </Form.Item>
                    </Form>
                </Modal>
            </>
        );
    }

    return (
        <>
            <div className={isRail ? "flex flex-col items-center gap-1.5" : "inline-flex shrink-0 items-center gap-1"}>
                {user ? (
                    isRail ? (
                        <Tooltip title={`${creditLabel}：${credits.toLocaleString()} 点（点击充值）`} placement="right">
                            <Link href="/account?tab=balance" className="flex size-9 items-center justify-center rounded-xl bg-surface-2/80 font-mono text-[10px] font-semibold tabular-nums text-primary transition hover:bg-surface-2">
                                <span className="truncate px-0.5">{compactCredits(credits)}</span>
                            </Link>
                        </Tooltip>
                    ) : (
                        <Tooltip title={creditLabel} placement="bottom">
                            <div className={creditClass} style={creditStyle}>
                                <CreditSymbol className="text-sm leading-none text-primary" />
                                <span>{credits.toLocaleString()}</span>
                            </div>
                        </Tooltip>
                    )
                ) : null}
                {user && !isRail ? (
                    <Tooltip title="充值余额" placement="bottom">
                        <Link href="/account?tab=balance" className={purchaseClass} style={creditStyle}>
                            <ShoppingCart className="size-3.5" />
                            <span>充值</span>
                        </Link>
                    </Tooltip>
                ) : null}
                <UserOperationActions variant={variant} />
                {showConfig ? (
                    <Tooltip title="模型与偏好配置" placement={tipPlacement}>
                        <button type="button" className={naturalIconClass} style={iconStyle} onClick={() => openConfigDialog(false)} aria-label="配置">
                            <Settings2 className="size-4" />
                        </button>
                    </Tooltip>
                ) : null}
                <Tooltip title={theme === "dark" ? "切换到浅色主题" : "切换到深色主题"} placement={tipPlacement}>
                    <span>
                        <AnimatedThemeToggler theme={theme} onThemeChange={setTheme} className={naturalIconClass} style={iconStyle} aria-label={theme === "dark" ? "切换到浅色主题" : "切换到深色主题"} />
                    </span>
                </Tooltip>
                {!user && onOpenShortcuts ? (
                    <button type="button" className={naturalIconClass} style={iconStyle} onClick={onOpenShortcuts} aria-label="快捷键" title="快捷键">
                        <Keyboard className="size-4" />
                    </button>
                ) : null}
                {!user ? (
                    isRail ? (
                        <Tooltip title="登录 / 注册" placement="right">
                            <Link href="/login" prefetch={false} className="studio-gradient-btn mt-1 flex size-9 items-center justify-center rounded-xl transition" aria-label="登录">
                                <LogIn className="size-4" />
                            </Link>
                        </Tooltip>
                    ) : (
                        <Link
                            href="/login"
                            prefetch={false}
                            className={isCanvas ? "px-2 text-xs font-medium opacity-80 transition hover:opacity-100" : "studio-gradient-btn ml-1 inline-flex h-8 items-center rounded-full px-4 text-xs font-medium transition"}
                            style={iconStyle}
                        >
                            <span>登录</span>
                        </Link>
                    )
                ) : null}
                {user ? (
                    <div ref={accountRef} className={isRail ? "mt-1" : "ml-0.5"}>
                        <Dropdown
                            open={accountOpen}
                            onOpenChange={onAccountOpenChange}
                            trigger={["click"]}
                            placement={isRail ? "topRight" : "bottomRight"}
                            getPopupContainer={getPopupContainer}
                            styles={{ root: { minWidth: 224 } }}
                            menu={{ items: menuItems }}
                        >
                            <button type="button" className="flex size-9 shrink-0 items-center justify-center rounded-full bg-transparent p-0 text-[0] leading-[0] transition" aria-label="账户菜单">
                                <Avatar
                                    size={isRail ? 30 : 26}
                                    src={avatarUrl ? <img src={avatarUrl} alt={userName} referrerPolicy="no-referrer" /> : undefined}
                                    alt={userName}
                                    className="!flex !items-center !justify-center !bg-gradient-to-br !from-[#8b5cf6] !to-[#6366f1] !text-xs !font-semibold !text-white"
                                    style={avatarStyle}
                                >
                                    {avatarText}
                                </Avatar>
                            </button>
                        </Dropdown>
                    </div>
                ) : null}
            </div>
            <Modal title="兑换码" open={redeemOpen} onCancel={() => setRedeemOpen(false)} onOk={() => void submitRedeemCode()} okText="兑换" cancelText="取消" confirmLoading={redeeming} destroyOnHidden>
                <Form form={redeemForm} layout="vertical" requiredMark={false}>
                    <Form.Item name="code" label="兑换码" extra="兑换码会增加个人算力；企业共享模式可在企业中心继续转入共享池。" rules={[{ required: true, message: "请输入兑换码" }]}>
                        <Input autoFocus placeholder="请输入购买后获得的兑换码" onPressEnter={() => void submitRedeemCode()} />
                    </Form.Item>
                </Form>
            </Modal>
        </>
    );
}
