"use client";

import { Dropdown } from "antd";
import type { ItemType } from "antd/es/menu/interface";
import { ArrowUpRight, ChevronDown, Menu } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useState } from "react";

import { navigationTools, type NavigationToolSlug } from "@/constant/navigation-tools";
import { AppConfigModal } from "@/components/layout/app-config-modal";
import { MobileNavDrawer } from "@/components/layout/mobile-nav-drawer";
import { OrganizationSwitcher } from "@/components/layout/organization-switcher";
import { UserStatusActions } from "@/components/layout/user-status-actions";
import { cn } from "@/lib/utils";

const primarySlugs: NavigationToolSlug[] = ["image", "video", "canvas", "prompts"];
const moreSlugs: NavigationToolSlug[] = ["assets", "api-docs", "commerce"];

const moreDescriptions: Partial<Record<NavigationToolSlug, string>> = {
    assets: "管理图片、视频与提示词资产",
    "api-docs": "开放模型目录、状态与接口示例",
    commerce: "团队空间、成员与协作设置",
};

export function AppTopNav() {
    const pathname = usePathname();
    const [mobileNavOpen, setMobileNavOpen] = useState(false);
    const hideNav = pathname === "/login" || /^\/canvas\/[^/]+/.test(pathname);
    const slug = pathname.split("/").filter(Boolean)[0];
    const activeToolSlug = navigationTools.some((tool) => tool.slug === slug) ? (slug as NavigationToolSlug) : undefined;
    const isHome = pathname === "/";

    const primaryTools = primarySlugs.map((key) => navigationTools.find((tool) => tool.slug === key)).filter((tool): tool is (typeof navigationTools)[number] => Boolean(tool));
    const moreTools = moreSlugs.map((key) => navigationTools.find((tool) => tool.slug === key)).filter((tool): tool is (typeof navigationTools)[number] => Boolean(tool));
    const externalTool = navigationTools.find((tool) => tool.slug === "newapi");
    const activeMoreTool = moreTools.find((tool) => tool.slug === activeToolSlug);

    const moreMenuItems: ItemType[] = moreTools.map((tool) => {
        const Icon = tool.icon;
        const active = tool.slug === activeToolSlug;
        return {
            key: tool.slug,
            label: (
                <Link href={`/${tool.slug}`} prefetch={false} className="flex items-start gap-3 py-1 !text-foreground">
                    <span className={cn("mt-0.5 flex size-7 shrink-0 items-center justify-center rounded-lg border", active ? "border-primary/40 bg-accent-soft text-primary" : "border-border bg-surface-2/80 text-muted-foreground")}>
                        <Icon className="size-3.5" />
                    </span>
                    <span className="min-w-0">
                        <span className={cn("block text-[13px] leading-snug", active ? "font-semibold text-primary" : "font-medium text-foreground")}>{tool.label}</span>
                        {moreDescriptions[tool.slug] ? <span className="mt-0.5 block text-[11px] leading-tight text-muted-foreground">{moreDescriptions[tool.slug]}</span> : null}
                    </span>
                </Link>
            ),
        };
    });

    return (
        <>
            {!hideNav ? (
                <header className="sticky top-0 z-30 flex h-14 shrink-0 items-center justify-between gap-4 border-b border-border/60 bg-background/88 px-4 backdrop-blur-xl sm:px-6 lg:px-8">
                    <div className="flex min-w-0 shrink-0 items-center gap-2.5">
                        <button
                            type="button"
                            className="inline-flex size-8 shrink-0 cursor-pointer items-center justify-center rounded-xl text-muted-foreground transition hover:bg-muted hover:text-foreground md:hidden"
                            onClick={() => setMobileNavOpen(true)}
                            aria-label="打开导航菜单"
                            title="导航菜单"
                        >
                            <Menu className="size-4.5" />
                        </button>
                        <Link href="/" prefetch={false} className="group flex items-center gap-2.5 !text-foreground">
                            <img src="/brand-mark.png" alt="幻图" className="size-7 shrink-0 rounded-lg object-cover transition duration-300 group-hover:scale-105" />
                            <span className="text-[16px] font-bold tracking-[-0.03em] text-foreground">幻图</span>
                        </Link>
                        <OrganizationSwitcher />
                    </div>

                    <nav className="hidden h-full min-w-0 items-center gap-6 md:flex lg:gap-8">
                        <Link href="/" prefetch={false} className={cn("relative inline-flex h-full shrink-0 items-center text-[13.5px] transition", isHome ? "font-semibold !text-foreground" : "font-medium !text-muted-foreground hover:!text-foreground")}>
                            <span>探索</span>
                            {isHome ? <span className="absolute inset-x-0 bottom-0 h-[2px] rounded-full bg-primary" /> : null}
                        </Link>

                        {primaryTools.map((tool) => {
                            const active = tool.slug === activeToolSlug;
                            return (
                                <Link
                                    key={tool.slug}
                                    href={`/${tool.slug}`}
                                    prefetch={false}
                                    className={cn("relative inline-flex h-full shrink-0 items-center text-[13.5px] transition", active ? "font-semibold !text-foreground" : "font-medium !text-muted-foreground hover:!text-foreground")}
                                >
                                    <span>{tool.label}</span>
                                    {active ? <span className="absolute inset-x-0 bottom-0 h-[2px] rounded-full bg-primary" /> : null}
                                </Link>
                            );
                        })}

                        <Dropdown menu={{ items: moreMenuItems }} placement="bottom" trigger={["hover", "click"]} styles={{ root: { minWidth: 236 } }}>
                            <button type="button" className={cn("relative inline-flex h-full shrink-0 cursor-pointer items-center gap-1 bg-transparent transition", activeMoreTool ? "text-foreground" : "text-muted-foreground hover:text-foreground")}>
                                <span className={cn("text-[13.5px] leading-none", activeMoreTool ? "font-semibold" : "font-medium")}>{activeMoreTool ? activeMoreTool.label : "更多"}</span>
                                <ChevronDown className="size-3.5 opacity-60" />
                                {activeMoreTool ? <span className="absolute inset-x-0 bottom-0 h-[2px] rounded-full bg-primary" /> : null}
                            </button>
                        </Dropdown>

                        {externalTool && "href" in externalTool && typeof externalTool.href === "string" ? (
                            <>
                                <span className="h-3.5 w-px shrink-0 bg-border/80" aria-hidden />
                                <a href={externalTool.href} target="_blank" rel="noreferrer" className="relative inline-flex h-full shrink-0 items-center gap-1 text-[13.5px] font-medium !text-muted-foreground transition hover:!text-foreground">
                                    <span>{externalTool.label}</span>
                                    <ArrowUpRight className="size-3 opacity-55" />
                                </a>
                            </>
                        ) : null}
                    </nav>

                    <div className="flex shrink-0 items-center gap-1">
                        <UserStatusActions />
                    </div>
                </header>
            ) : null}

            <MobileNavDrawer open={mobileNavOpen} activeToolSlug={activeToolSlug} onClose={() => setMobileNavOpen(false)} />
            <AppConfigModal />
        </>
    );
}
