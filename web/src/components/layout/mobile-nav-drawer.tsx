"use client";

import { Drawer } from "antd";
import Link from "next/link";

import { navigationTools, type NavigationToolSlug } from "@/constant/navigation-tools";
import { cn } from "@/lib/utils";

type MobileNavDrawerProps = {
    open: boolean;
    activeToolSlug?: NavigationToolSlug;
    onClose: () => void;
};

export function MobileNavDrawer({ open, activeToolSlug, onClose }: MobileNavDrawerProps) {
    return (
        <Drawer title={<span className="text-base font-bold tracking-[-0.02em]">幻图 · 导航</span>} placement="left" size={280} open={open} onClose={onClose} className="md:hidden">
            <div className="flex flex-col gap-1">
                {navigationTools.map((tool) => {
                    const Icon = tool.icon;
                    const active = tool.slug === activeToolSlug;
                    const className = cn("flex items-center gap-3 rounded-xl px-3.5 py-3 text-[15px] transition", active ? "bg-accent font-medium text-accent-foreground" : "text-muted-foreground hover:bg-muted hover:text-foreground");

                    if ("href" in tool && typeof tool.href === "string") {
                        return (
                            <a key={tool.slug} href={tool.href} target="_blank" rel="noreferrer" onClick={onClose} className={className}>
                                <Icon className="size-4.5" />
                                <span>{tool.label}</span>
                            </a>
                        );
                    }

                    return (
                        <Link key={tool.slug} href={`/${tool.slug}`} prefetch={false} onClick={onClose} className={className}>
                            <Icon className={cn("size-4.5", active && "text-primary")} />
                            <span>{tool.label}</span>
                        </Link>
                    );
                })}
            </div>
        </Drawer>
    );
}
