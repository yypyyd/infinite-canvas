"use client";

import { Tooltip } from "antd";
import { Home, Menu } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useState } from "react";

import { navigationTools, type NavigationToolSlug } from "@/constant/navigation-tools";
import { AppConfigModal } from "@/components/layout/app-config-modal";
import { MobileNavDrawer } from "@/components/layout/mobile-nav-drawer";
import { OrganizationSwitcher } from "@/components/layout/organization-switcher";
import { UserStatusActions } from "@/components/layout/user-status-actions";
import { cn } from "@/lib/utils";

const railShortLabels: Record<NavigationToolSlug, string> = {
    commerce: "企业",
    canvas: "画布",
    image: "生图",
    video: "视频",
    prompts: "灵感",
    assets: "素材",
    "api-docs": "模型",
    newapi: "中转站",
};

const railOrder: NavigationToolSlug[] = ["image", "video", "canvas", "prompts", "assets", "api-docs", "commerce", "newapi"];

export function AppTopNav() {
    const pathname = usePathname();
    const [mobileNavOpen, setMobileNavOpen] = useState(false);
    const hideNav = pathname === "/login" || /^\/canvas\/[^/]+/.test(pathname);
    const slug = pathname.split("/").filter(Boolean)[0];
    const activeToolSlug = navigationTools.some((tool) => tool.slug === slug) ? (slug as NavigationToolSlug) : undefined;
    const isHome = pathname === "/";
    const orderedTools = railOrder.map((key) => navigationTools.find((tool) => tool.slug === key)).filter((tool): tool is (typeof navigationTools)[number] => Boolean(tool));

    return (
        <>
            {!hideNav ? (
                <>
                    {/* 桌面端：左侧极简工坊导航栏 */}
                    <aside className="z-30 hidden h-full w-[76px] shrink-0 flex-col items-center border-r border-border bg-sidebar py-3.5 md:flex">
                        <Tooltip title="幻图 · 首页" placement="right">
                            <Link
                                href="/"
                                prefetch={false}
                                className="group relative flex size-11 shrink-0 items-center justify-center rounded-2xl border border-border bg-card shadow-sm transition hover:border-primary/40 hover:shadow-[0_0_24px_-6px_var(--primary)]"
                            >
                                <img src="/brand-mark.png" alt="幻图" className="size-7 rounded-xl object-cover transition duration-300 group-hover:scale-105" />
                            </Link>
                        </Tooltip>

                        <OrganizationSwitcher variant="rail" />

                        <nav className="hide-scrollbar mt-4 flex min-h-0 w-full flex-1 flex-col items-center gap-1 overflow-y-auto px-2">
                            <Tooltip title="首页展墙" placement="right">
                                <Link
                                    href="/"
                                    prefetch={false}
                                    className={cn(
                                        "group relative flex w-full flex-col items-center justify-center gap-1 rounded-2xl py-2.5 transition",
                                        isHome ? "bg-primary/14 text-primary shadow-[inset_0_0_0_1px_color-mix(in_srgb,var(--primary)_30%,transparent)]" : "text-muted-foreground hover:bg-muted/80 hover:text-foreground",
                                    )}
                                >
                                    {isHome ? <span className="absolute -left-2 top-1/2 h-5 w-1 -translate-y-1/2 rounded-r-full bg-primary" /> : null}
                                    <Home className="size-[18px]" />
                                    <span className="text-[10px] font-medium leading-none">发现</span>
                                </Link>
                            </Tooltip>

                            {orderedTools.map((tool) => {
                                const Icon = tool.icon;
                                const active = tool.slug === activeToolSlug;
                                const shortLabel = railShortLabels[tool.slug] || tool.label;
                                const itemClass = cn(
                                    "group relative flex w-full flex-col items-center justify-center gap-1 rounded-2xl py-2.5 transition",
                                    active ? "bg-primary/14 text-primary shadow-[inset_0_0_0_1px_color-mix(in_srgb,var(--primary)_30%,transparent)]" : "text-muted-foreground hover:bg-muted/80 hover:text-foreground",
                                );

                                if ("href" in tool && typeof tool.href === "string") {
                                    return (
                                        <Tooltip key={tool.slug} title={tool.label} placement="right">
                                            <a href={tool.href} target="_blank" rel="noreferrer" className={itemClass}>
                                                <Icon className="size-[18px]" />
                                                <span className="text-[10px] font-medium leading-none">{shortLabel}</span>
                                            </a>
                                        </Tooltip>
                                    );
                                }

                                return (
                                    <Tooltip key={tool.slug} title={tool.label} placement="right">
                                        <Link href={`/${tool.slug}`} prefetch={false} className={itemClass}>
                                            {active ? <span className="absolute -left-2 top-1/2 h-5 w-1 -translate-y-1/2 rounded-r-full bg-primary" /> : null}
                                            <Icon className="size-[18px]" />
                                            <span className="text-[10px] font-medium leading-none">{shortLabel}</span>
                                        </Link>
                                    </Tooltip>
                                );
                            })}
                        </nav>

                        <div className="mt-2 flex w-full shrink-0 flex-col items-center border-t border-border pt-3">
                            <UserStatusActions variant="rail" />
                        </div>
                    </aside>

                    {/* 移动端：紧凑顶部栏 */}
                    <header className="sticky top-0 z-30 flex h-13 shrink-0 items-center justify-between border-b border-border bg-sidebar/90 px-4 backdrop-blur-xl md:hidden">
                        <div className="flex min-w-0 items-center gap-2.5">
                            <button
                                type="button"
                                className="inline-flex size-8 shrink-0 items-center justify-center rounded-xl text-muted-foreground transition hover:bg-muted hover:text-foreground"
                                onClick={() => setMobileNavOpen(true)}
                                aria-label="打开导航菜单"
                                title="导航菜单"
                            >
                                <Menu className="size-4.5" />
                            </button>
                            <Link href="/" prefetch={false} className="flex items-center gap-2 text-foreground">
                                <img src="/brand-mark.png" alt="" className="size-6 shrink-0 rounded-full object-cover ring-1 ring-border" />
                                <span className="text-[15px] font-semibold tracking-[-0.02em]">幻图</span>
                            </Link>
                        </div>
                        <div className="flex items-center gap-1">
                            <UserStatusActions />
                        </div>
                    </header>
                </>
            ) : null}

            <MobileNavDrawer open={mobileNavOpen} activeToolSlug={activeToolSlug} onClose={() => setMobileNavOpen(false)} />
            <AppConfigModal />
        </>
    );
}
