"use client";

import { Tooltip } from "antd";
import { ArrowUpRight, Compass, Menu, PanelLeftClose, PanelLeftOpen } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useState } from "react";

import { navigationTools, type NavigationToolSlug } from "@/constant/navigation-tools";
import { AppConfigModal } from "@/components/layout/app-config-modal";
import { MobileNavDrawer } from "@/components/layout/mobile-nav-drawer";
import { OrganizationSwitcher } from "@/components/layout/organization-switcher";
import { UserStatusActions } from "@/components/layout/user-status-actions";
import { cn } from "@/lib/utils";

const sidebarGroups: Array<{ label: string; slugs: NavigationToolSlug[] }> = [
    { label: "创作", slugs: ["image", "video", "canvas"] },
    { label: "资产", slugs: ["prompts", "assets"] },
    { label: "开放平台", slugs: ["api-docs", "commerce", "newapi"] },
];

export function AppTopNav() {
    const pathname = usePathname();
    const [mobileNavOpen, setMobileNavOpen] = useState(false);
    const [collapsed, setCollapsed] = useState(false);
    const hideNav = pathname === "/login" || /^\/canvas\/[^/]+/.test(pathname);
    const slug = pathname.split("/").filter(Boolean)[0];
    const activeToolSlug = navigationTools.some((tool) => tool.slug === slug) ? (slug as NavigationToolSlug) : undefined;
    const isHome = pathname === "/";

    const findTool = (toolSlug: NavigationToolSlug) => navigationTools.find((tool) => tool.slug === toolSlug);

    return (
        <>
            {!hideNav ? (
                <>
                    {/* 桌面端：清爽分组工坊侧栏（支持一键折叠为 64px 纯图标栏） */}
                    <aside className={cn("z-30 hidden h-full shrink-0 flex-col border-r border-border/80 bg-sidebar/95 transition-[width] duration-200 md:flex", collapsed ? "w-[64px]" : "w-[216px]")}>
                        <div className={cn("flex h-14 shrink-0 items-center", collapsed ? "justify-center px-2" : "justify-between px-4")}>
                            <Link href="/" prefetch={false} className="group flex min-w-0 items-center gap-2.5">
                                <img src="/brand-mark.png" alt="幻图" className="size-8 shrink-0 rounded-xl object-cover transition duration-300 group-hover:scale-105" />
                                {!collapsed ? (
                                    <span className="flex items-baseline gap-1.5 truncate">
                                        <span className="text-[16px] font-bold tracking-[-0.03em] text-foreground">幻图</span>
                                        <span className="font-mono text-[10px] font-medium uppercase tracking-[0.14em] text-muted-foreground/80">STUDIO</span>
                                    </span>
                                ) : null}
                            </Link>
                            {!collapsed ? (
                                <Tooltip title="收起侧栏" placement="right">
                                    <button
                                        type="button"
                                        onClick={() => setCollapsed(true)}
                                        className="inline-flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-lg text-muted-foreground transition hover:bg-muted hover:text-foreground"
                                        aria-label="收起侧栏"
                                    >
                                        <PanelLeftClose className="size-4" />
                                    </button>
                                </Tooltip>
                            ) : null}
                        </div>

                        {collapsed ? (
                            <div className="mb-1 flex justify-center">
                                <Tooltip title="展开侧栏" placement="right">
                                    <button
                                        type="button"
                                        onClick={() => setCollapsed(false)}
                                        className="inline-flex size-9 cursor-pointer items-center justify-center rounded-xl text-muted-foreground transition hover:bg-muted hover:text-foreground"
                                        aria-label="展开侧栏"
                                    >
                                        <PanelLeftOpen className="size-4" />
                                    </button>
                                </Tooltip>
                            </div>
                        ) : null}

                        <OrganizationSwitcher variant={collapsed ? "rail" : "sidebar"} />

                        <nav className={cn("thin-scrollbar flex min-h-0 flex-1 flex-col overflow-y-auto py-2", collapsed ? "items-center gap-1 px-2" : "gap-5 px-3")}>
                            {/* 探索首页 */}
                            <div className={cn("flex flex-col gap-0.5", collapsed && "w-full items-center")}>
                                {!collapsed ? <div className="mb-1 px-3 font-mono text-[10px] font-medium uppercase tracking-[0.14em] text-muted-foreground/75">创作</div> : null}
                                {(() => {
                                    const link = (
                                        <Link
                                            href="/"
                                            prefetch={false}
                                            className={cn(
                                                "group relative flex items-center rounded-xl transition",
                                                collapsed ? "size-10 justify-center" : "h-9 gap-3 px-3",
                                                isHome ? "bg-primary/14 font-semibold text-foreground" : "text-muted-foreground hover:bg-muted/75 hover:text-foreground",
                                            )}
                                        >
                                            {isHome ? <span className={cn("absolute top-1/2 h-4 w-[3px] -translate-y-1/2 rounded-r-full bg-primary", collapsed ? "-left-2" : "-left-3")} /> : null}
                                            <Compass className={cn("size-[17px] shrink-0", isHome ? "text-primary" : "opacity-80 group-hover:opacity-100")} />
                                            {!collapsed ? <span className="truncate text-[13.5px]">探索发现</span> : null}
                                        </Link>
                                    );
                                    return collapsed ? (
                                        <Tooltip title="探索发现" placement="right">
                                            {link}
                                        </Tooltip>
                                    ) : (
                                        link
                                    );
                                })()}

                                {sidebarGroups[0].slugs.map((toolSlug) => {
                                    const tool = findTool(toolSlug);
                                    if (!tool) return null;
                                    const Icon = tool.icon;
                                    const active = tool.slug === activeToolSlug;
                                    const link = (
                                        <Link
                                            key={tool.slug}
                                            href={`/${tool.slug}`}
                                            prefetch={false}
                                            className={cn(
                                                "group relative flex items-center rounded-xl transition",
                                                collapsed ? "size-10 justify-center" : "h-9 gap-3 px-3",
                                                active ? "bg-primary/14 font-semibold text-foreground" : "text-muted-foreground hover:bg-muted/75 hover:text-foreground",
                                            )}
                                        >
                                            {active ? <span className={cn("absolute top-1/2 h-4 w-[3px] -translate-y-1/2 rounded-r-full bg-primary", collapsed ? "-left-2" : "-left-3")} /> : null}
                                            <Icon className={cn("size-[17px] shrink-0", active ? "text-primary" : "opacity-80 group-hover:opacity-100")} />
                                            {!collapsed ? <span className="truncate text-[13.5px]">{tool.label}</span> : null}
                                        </Link>
                                    );
                                    return collapsed ? (
                                        <Tooltip key={tool.slug} title={tool.label} placement="right">
                                            {link}
                                        </Tooltip>
                                    ) : (
                                        link
                                    );
                                })}
                            </div>

                            {sidebarGroups.slice(1).map((group) => (
                                <div key={group.label} className={cn("flex flex-col gap-0.5", collapsed && "w-full items-center border-t border-border/60 pt-2")}>
                                    {!collapsed ? <div className="mb-1 px-3 font-mono text-[10px] font-medium uppercase tracking-[0.14em] text-muted-foreground/75">{group.label}</div> : null}
                                    {group.slugs.map((toolSlug) => {
                                        const tool = findTool(toolSlug);
                                        if (!tool) return null;
                                        const Icon = tool.icon;
                                        const active = tool.slug === activeToolSlug;
                                        const isExternal = "href" in tool && typeof tool.href === "string";
                                        const itemClass = cn(
                                            "group relative flex items-center rounded-xl transition",
                                            collapsed ? "size-10 justify-center" : "h-9 gap-3 px-3",
                                            active ? "bg-primary/14 font-semibold text-foreground" : "text-muted-foreground hover:bg-muted/75 hover:text-foreground",
                                        );

                                        const node = isExternal ? (
                                            <a key={tool.slug} href={tool.href} target="_blank" rel="noreferrer" className={itemClass}>
                                                <Icon className="size-[17px] shrink-0 opacity-80 group-hover:opacity-100" />
                                                {!collapsed ? (
                                                    <>
                                                        <span className="min-w-0 flex-1 truncate text-[13.5px]">{tool.label}</span>
                                                        <ArrowUpRight className="size-3.5 shrink-0 opacity-45 transition group-hover:translate-x-0.5 group-hover:-translate-y-0.5 group-hover:opacity-90" />
                                                    </>
                                                ) : null}
                                            </a>
                                        ) : (
                                            <Link key={tool.slug} href={`/${tool.slug}`} prefetch={false} className={itemClass}>
                                                {active ? <span className={cn("absolute top-1/2 h-4 w-[3px] -translate-y-1/2 rounded-r-full bg-primary", collapsed ? "-left-2" : "-left-3")} /> : null}
                                                <Icon className={cn("size-[17px] shrink-0", active ? "text-primary" : "opacity-80 group-hover:opacity-100")} />
                                                {!collapsed ? <span className="truncate text-[13.5px]">{tool.label}</span> : null}
                                            </Link>
                                        );

                                        return collapsed ? (
                                            <Tooltip key={tool.slug} title={tool.label} placement="right">
                                                {node}
                                            </Tooltip>
                                        ) : (
                                            node
                                        );
                                    })}
                                </div>
                            ))}
                        </nav>

                        <div className={cn("mt-auto shrink-0 border-t border-border/70", collapsed ? "flex flex-col items-center px-2 py-3" : "p-3")}>
                            <UserStatusActions variant={collapsed ? "rail" : "sidebar"} />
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
                                <img src="/brand-mark.png" alt="" className="size-6 shrink-0 rounded-lg object-cover" />
                                <span className="text-[15px] font-bold tracking-[-0.02em]">幻图</span>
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
