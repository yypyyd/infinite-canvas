"use client";

import { ClipboardList, FileStack, Images, LayoutDashboard, Package, Video } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import type { ReactNode } from "react";

const links = [
    ["/commerce", "工作台", LayoutDashboard],
    ["/commerce/products", "商品中心", Package],
    ["/commerce/production/images", "图片生产", Images],
    ["/commerce/templates", "模板中心", FileStack],
    ["/commerce/tasks", "任务中心", ClipboardList],
    ["/commerce/video-projects", "视频工程", Video],
] as const;

export default function CommerceLayout({ children }: { children: ReactNode }) {
    const pathname = usePathname();
    return (
        <div className="flex h-full min-h-0 flex-col bg-background xl:flex-row">
            <aside className="thin-scrollbar hidden h-full w-52 shrink-0 overflow-y-auto border-r border-border/80 bg-sidebar/80 p-3.5 xl:block">
                <div className="mb-3 px-2.5 font-mono text-[10px] uppercase tracking-[0.2em] text-muted-foreground">COMMERCE · 企业生产</div>
                <nav className="flex flex-col gap-1">
                    {links.map(([href, label, Icon]) => {
                        const active = href === "/commerce" ? pathname === href : pathname.startsWith(href);
                        return (
                            <Link
                                key={href}
                                href={href}
                                className={`flex min-h-9 items-center gap-2.5 rounded-xl border px-3 text-sm transition ${
                                    active ? "border-primary/25 bg-accent-soft font-semibold text-primary" : "border-transparent text-muted-foreground hover:bg-muted hover:text-foreground"
                                }`}
                            >
                                <Icon className={active ? "size-4 text-primary" : "size-4 opacity-75"} />
                                <span>{label}</span>
                            </Link>
                        );
                    })}
                </nav>
                <div className="mt-5 rounded-xl border border-border/80 bg-card/70 p-3 text-xs leading-5 text-muted-foreground">图片生产已接入企业任务队列；视频工程支持预检与冻结版本，审核通过后即可下载。</div>
            </aside>
            <div className="hide-scrollbar flex shrink-0 items-center gap-1.5 overflow-x-auto border-b border-border/80 bg-card/85 px-4 py-2.5 backdrop-blur-md xl:hidden">
                {links.map(([href, label, Icon]) => {
                    const active = href === "/commerce" ? pathname === href : pathname.startsWith(href);
                    return (
                        <Link
                            key={href}
                            href={href}
                            className={`inline-flex h-8 shrink-0 items-center gap-1.5 rounded-full border px-3 text-xs font-medium transition ${
                                active ? "border-primary/35 bg-accent-soft text-primary" : "border-border bg-background text-muted-foreground hover:text-foreground"
                            }`}
                        >
                            <Icon className="size-3.5" />
                            <span>{label}</span>
                        </Link>
                    );
                })}
            </div>
            <main className="thin-scrollbar min-h-0 min-w-0 flex-1 overflow-y-auto p-5 md:p-7">{children}</main>
        </div>
    );
}
