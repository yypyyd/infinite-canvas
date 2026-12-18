"use client";

import { useEffect } from "react";
import type { ReactNode } from "react";
import { Crosshair, FolderPlus, ListChecks, Plus, Scissors, Trash2, Ungroup } from "lucide-react";

import { canvasThemes } from "@/lib/canvas-theme";
import { useThemeStore } from "@/stores/use-theme-store";
import type { ContextMenuState } from "../types";

export function CanvasNodeContextMenu({
    menu,
    isSelected,
    isGroupNode = false,
    canGroup = false,
    canExtractTailFrame = false,
    onClose,
    onToggleSelection,
    onFocus,
    onGroup,
    onUngroup,
    onExtractTailFrame,
    onDuplicate,
    onDelete,
}: {
    menu: ContextMenuState;
    isSelected: boolean;
    isGroupNode?: boolean;
    canGroup?: boolean;
    canExtractTailFrame?: boolean;
    onClose: () => void;
    onToggleSelection: () => void;
    onFocus?: () => void;
    onGroup?: () => void;
    onUngroup?: () => void;
    onExtractTailFrame?: () => void;
    onDuplicate: () => void;
    onDelete: () => void;
}) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];

    useEffect(() => {
        const close = (event: PointerEvent) => {
            const target = event.target;
            if (target instanceof Element && target.closest(".ant-popover")) return;
            onClose();
        };
        window.addEventListener("pointerdown", close);
        return () => window.removeEventListener("pointerdown", close);
    }, [onClose]);

    return (
        <div
            className="fixed z-[80] min-w-44 overflow-hidden rounded-xl border py-1 shadow-[var(--shadow-gallery)] backdrop-blur-xl"
            style={{ left: menu.x, top: menu.y, background: theme.toolbar.panel, borderColor: theme.toolbar.border, color: theme.node.text }}
            onPointerDown={(event) => event.stopPropagation()}
        >
            {menu.type === "node" ? <MenuButton icon={<ListChecks className="size-4" />} label={isSelected ? "移出多选" : "加入多选"} onClick={onToggleSelection} /> : null}
            {menu.type === "node" && onFocus ? <MenuButton icon={<Crosshair className="size-4" />} label="聚焦到此节点" onClick={onFocus} /> : null}
            {menu.type === "node" && canExtractTailFrame && onExtractTailFrame ? <MenuButton icon={<Scissors className="size-4" />} label="抽尾帧续拍" onClick={onExtractTailFrame} /> : null}
            {menu.type === "node" && canGroup && onGroup ? <MenuButton icon={<FolderPlus className="size-4" />} label="编组" onClick={onGroup} /> : null}
            {menu.type === "node" && isGroupNode && onUngroup ? <MenuButton icon={<Ungroup className="size-4" />} label="解组" onClick={onUngroup} /> : null}
            {menu.type === "node" ? <MenuButton icon={<Plus className="size-4" />} label="复制节点" onClick={onDuplicate} /> : null}
            <MenuButton icon={<Trash2 className="size-4" />} label="删除" onClick={onDelete} danger />
        </div>
    );
}

function MenuButton({ icon, label, onClick, danger = false }: { icon: ReactNode; label: string; onClick?: () => void; danger?: boolean }) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];

    return (
        <button type="button" className="flex w-full items-center gap-2 px-3 py-2 text-left text-xs transition-colors hover:opacity-80" style={{ color: danger ? "var(--destructive)" : theme.node.text }} onClick={onClick}>
            {icon}
            <span>{label}</span>
        </button>
    );
}
