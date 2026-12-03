"use client";

import { Tooltip } from "antd";
import { ArrowUpRight, Compass, Menu } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useState } from "react";

import { navigationTools, type NavigationToolSlug } from "@/constant/navigation-tools";
import { AppConfigModal } from "@/components/layout/app-config-modal";
import { MobileNavDrawer } from "@/components/layout/mobile-nav-drawer";
import { OrganizationSwitcher } from "@/components/layout/organization-switcher";
import { UserStatusActions } from "@/components/layout/user-status-actions";
import { cn } from "@/lib/utils";

const navOrder: NavigationToolSlug[] = ["image", "video", "canvas", "prompts", "assets", "api-docs", "commerce", "newapi"];

export function AppTopNav() {
    const pathname = usePathname();
    const [mobileNavOpen, setMobileNavOpen] = useState(false);
    const hideNav = pathname === "/login" || /^\/canvas\/[^/]+/.test(pathname);
    const isWorkbench = pathname === "/image" || pathname === "/video";
    const slug = pathname.split("/").filter(Boolean)[0];
    const activeToolSlug = navigationTools.some((tool) => tool.slug === slug) ? (slug as NavigationToolSlug) : undefined;
    const isHome = pathname === "/";
    const orderedTools = navOrder.map((key) => navigationTools.find((tool) => tool.slug === key)).filter((tool): tool is (typeof navigationTools)[number] => Boolean(tool));

    return (
        <>
            {!hideNav ? (
                isWorkbench ? (
                    <>
                        {/* 方案 D：工作台桌面端 60px 暗房纯图标左栏 */}
                        <aside className="z-30 hidden h-full w-[60px] shrink-0 flex-col items-center border-r border-border/60 bg-sidebar/95 py-4 md:flex">
                            <Tooltip title="幻图 · 首页" placement="right">
                                <Link href="/" prefetch={false} className="group flex size-9 shrink-0 items-center justify-center rounded-xl transition hover:scale-105">
                                    <img src="/brand-mark.png" alt="幻图" className="size-8 rounded-xl object-cover" />
                                </Link>
                            </Tooltip>

                            <nav className="hide-scrollbar mt-7 flex min-h-0 flex-1 flex-col items-center gap-2 overflow-y-auto px-2">
                                <Tooltip title="探索发现" placement="right">
                                    <Link href="/" prefetch={false} className="flex size-10 items-center justify-center rounded-xl text-muted-foreground transition hover:bg-muted/75 hover:text-foreground">
                                        <Compass className="size-[18px]" />
                                    </Link>
                                </Tooltip>

                                {orderedTools.map((tool) => {
                                    const Icon = tool.icon;
                                    const active = tool.slug === activeToolSlug;
                                    const itemClass = cn(
                                        "flex size-10 shrink-0 items-center justify-center rounded-xl transition",
                                        active ? "bg-gradient-to-br from-[#8b5cf6] to-[#6366f1] text-white shadow-[0_0_24px_rgba(139,92,246,0.55)]" : "text-muted-foreground hover:bg-muted/75 hover:text-foreground",
                                    );

                                    if ("href" in tool && typeof tool.href === "string") {
                                        return (
                                            <Tooltip key={tool.slug} title={tool.label} placement="right">
                                                <a href={tool.href} target="_blank" rel="noreferrer" className={itemClass}>
                                                    <Icon className="size-[18px]" />
                                                </a>
                                            </Tooltip>
                                        );
                                    }

                                    return (
                                        <Tooltip key={tool.slug} title={tool.label} placement="right">
                                            <Link href={`/${tool.slug}`} prefetch={false} className={itemClass}>
                                                <Icon className="size-[18px]" />
                                            </Link>
                                        </Tooltip>
                                    );
                                })}
                            </nav>

                            <div className="mt-2 flex w-full shrink-0 flex-col items-center border-t border-border/60 pt-3">
                                <UserStatusActions variant="rail" />
                            </div>
                        </aside>

                        {/* 工作台移动端紧凑顶栏 */}
                        <header className="sticky top-0 z-30 flex h-13 shrink-0 items-center justify-between border-b border-border/60 bg-background/90 px-4 backdrop-blur-xl md:hidden">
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
                                    <img src="/brand-mark.png" alt="" className="size-6 shrink-0 rounded-lg object-cover" />
                                    <span className="text-[15px] font-bold tracking-[-0.02em]">幻图</span>
                                </Link>
                            </div>
                            <div className="flex items-center gap-1">
                                <UserStatusActions />
                            </div>
                        </header>
                    </>
                ) : (
                    /* 方案 C：首页与全站 56px 极简悬浮顶栏 */
                    <header className="sticky top-0 z-30 flex h-14 shrink-0 items-center justify-between gap-4 border-b border-border/50 bg-background/85 px-4 backdrop-blur-xl sm:px-6 lg:px-8">
                        <div className="flex min-w-0 shrink-0 items-center gap-2.5">
                            <button
                                type="button"
                                className="inline-flex size-8 shrink-0 items-center justify-center rounded-xl text-muted-foreground transition hover:bg-muted hover:text-foreground md:hidden"
                                onClick={() => setMobileNavOpen(true)}
                                aria-label="打开导航菜单"
                                title="导航菜单"
                            >
                                <Menu className="size-4.5" />
                            </button>
                            <Link href="/" prefetch={false} className="group flex items-center gap-2.5 text-foreground">
                                <img src="/brand-mark.png" alt="幻图" className="size-7 shrink-0 rounded-lg object-cover transition duration-300 group-hover:scale-105" />
                                <span className="text-[16px] font-bold tracking-[-0.03em]">幻图</span>
                            </Link>
                            <OrganizationSwitcher />
                        </div>

                        <nav className="hide-scrollbar hidden min-w-0 items-center gap-5 overflow-x-auto md:flex lg:gap-7">
                            <Link href="/" prefetch={false} className={cn("relative shrink-0 py-1 text-[13.5px] transition", isHome ? "font-semibold text-foreground" : "font-medium text-muted-foreground hover:text-foreground")}>
                                <span>探索</span>
                                {isHome ? <span className="absolute inset-x-0 -bottom-[17px] h-[2px] rounded-full bg-primary" /> : null}
                            </Link>
                            {orderedTools.map((tool) => {
                                const active = tool.slug === activeToolSlug;
                                const linkClass = cn("relative inline-flex shrink-0 items-center gap-1 py-1 text-[13.5px] transition", active ? "font-semibold text-foreground" : "font-medium text-muted-foreground hover:text-foreground");

                                if ("href" in tool && typeof tool.href === "string") {
                                    return (
                                        <a key={tool.slug} href={tool.href} target="_blank" rel="noreferrer" className={linkClass}>
                                            <span>{tool.label}</span>
                                            <ArrowUpRight className="size-3 opacity-50" />
                                        </a>
                                    );
                                }

                                return (
                                    <Link key={tool.slug} href={`/${tool.slug}`} prefetch={false} className={linkClass}>
                                        <span>{tool.label}</span>
                                        {active ? <span className="absolute inset-x-0 -bottom-[17px] h-[2px] rounded-full bg-primary" /> : null}
                                    </Link>
                                );
                            })}
                        </nav>

                        <div className="flex shrink-0 items-center gap-1">
                            <UserStatusActions />
                        </div>
                    </header>
                )
            ) : null}

            <MobileNavDrawer open={mobileNavOpen} activeToolSlug={activeToolSlug} onClose={() => setMobileNavOpen(false)} />
            <AppConfigModal />
        </>
    );
}
