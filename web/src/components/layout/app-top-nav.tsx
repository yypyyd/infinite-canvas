"use client";

import { ArrowUpRight, Menu } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useState } from "react";

import { navigationTools, type NavigationToolSlug } from "@/constant/navigation-tools";
import { AppConfigModal } from "@/components/layout/app-config-modal";
import { MobileNavDrawer } from "@/components/layout/mobile-nav-drawer";
import { OrganizationSwitcher } from "@/components/layout/organization-switcher";
import { UserStatusActions } from "@/components/layout/user-status-actions";
import { cn } from "@/lib/utils";

const navOrder: NavigationToolSlug[] = ["image", "video", "drama", "canvas", "prompts", "assets", "api-docs", "commerce", "newapi"];

export function AppTopNav() {
    const pathname = usePathname();
    const [mobileNavOpen, setMobileNavOpen] = useState(false);
    const hideNav = pathname === "/login" || /^\/canvas\/[^/]+/.test(pathname);
    const slug = pathname.split("/").filter(Boolean)[0];
    const activeToolSlug = navigationTools.some((tool) => tool.slug === slug) ? (slug as NavigationToolSlug) : undefined;
    const isHome = pathname === "/";
    const orderedTools = navOrder.map((key) => navigationTools.find((tool) => tool.slug === key)).filter((tool): tool is (typeof navigationTools)[number] => Boolean(tool));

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

                    <nav className="hide-scrollbar hidden h-full min-w-0 items-center gap-5 overflow-x-auto md:flex lg:gap-7">
                        <Link href="/" prefetch={false} className={cn("relative inline-flex h-full shrink-0 items-center text-[13.5px] transition", isHome ? "font-semibold !text-foreground" : "font-medium !text-muted-foreground hover:!text-foreground")}>
                            <span>探索</span>
                            {isHome ? <span className="absolute inset-x-0 bottom-0 h-[2px] rounded-full bg-primary" /> : null}
                        </Link>
                        {orderedTools.map((tool) => {
                            const active = tool.slug === activeToolSlug;
                            const linkClass = cn("relative inline-flex h-full shrink-0 items-center gap-1 text-[13.5px] transition", active ? "font-semibold !text-foreground" : "font-medium !text-muted-foreground hover:!text-foreground");

                            if ("href" in tool && typeof tool.href === "string") {
                                return (
                                    <span key={tool.slug} className="inline-flex h-full shrink-0 items-center gap-5 lg:gap-7">
                                        <span className="h-3.5 w-px shrink-0 bg-border/80" aria-hidden />
                                        <a href={tool.href} target="_blank" rel="noreferrer" className={linkClass}>
                                            <span>{tool.label}</span>
                                            <ArrowUpRight className="size-3 opacity-55" />
                                        </a>
                                    </span>
                                );
                            }

                            return (
                                <Link key={tool.slug} href={`/${tool.slug}`} prefetch={false} className={linkClass}>
                                    <span>{tool.label}</span>
                                    {active ? <span className="absolute inset-x-0 bottom-0 h-[2px] rounded-full bg-primary" /> : null}
                                </Link>
                            );
                        })}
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
