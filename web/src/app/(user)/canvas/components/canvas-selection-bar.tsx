"use client";

import { Tooltip } from "antd";
import {
    AlignCenterHorizontal,
    AlignCenterVertical,
    AlignEndHorizontal,
    AlignEndVertical,
    AlignHorizontalDistributeCenter,
    AlignStartHorizontal,
    AlignStartVertical,
    AlignVerticalDistributeCenter,
    FolderPlus,
    LayoutGrid,
    Trash2,
    Ungroup,
} from "lucide-react";
import type { ReactNode } from "react";

import { canvasThemes } from "@/lib/canvas-theme";
import { useThemeStore } from "@/stores/use-theme-store";
import type { AlignMode, DistributeMode } from "../utils/canvas-align";

export function CanvasSelectionBar({
    count,
    hasGroupSelected,
    onAlign,
    onDistribute,
    onTidySelected,
    onGroup,
    onUngroup,
    onDelete,
}: {
    count: number;
    hasGroupSelected: boolean;
    onAlign: (mode: AlignMode) => void;
    onDistribute: (mode: DistributeMode) => void;
    onTidySelected: () => void;
    onGroup: () => void;
    onUngroup: () => void;
    onDelete: () => void;
}) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    if (count < 2) return null;

    const btn = (title: string, icon: ReactNode, onClick: () => void, opts?: { danger?: boolean; disabled?: boolean; label?: string }) => (
        <Tooltip key={title} title={title} placement="bottom" mouseEnterDelay={0.2}>
            <button
                type="button"
                disabled={opts?.disabled}
                onClick={onClick}
                aria-label={title}
                className="flex h-8 cursor-pointer items-center gap-1 rounded-full px-2 transition hover:opacity-80 disabled:cursor-not-allowed disabled:opacity-30"
                style={{ color: opts?.danger ? "var(--destructive)" : theme.node.text }}
            >
                {icon}
                {opts?.label ? <span className="text-xs font-medium">{opts.label}</span> : null}
            </button>
        </Tooltip>
    );

    const divider = <span className="mx-0.5 h-4 w-px" style={{ background: theme.toolbar.border }} />;

    return (
        <div
            data-canvas-no-zoom
            className="absolute left-1/2 top-20 z-[60] flex -translate-x-1/2 items-center gap-0.5 rounded-full border px-2 py-1 shadow-[var(--shadow-gallery)] backdrop-blur-xl"
            style={{ background: theme.toolbar.panel, borderColor: theme.toolbar.border, color: theme.node.text }}
            onPointerDown={(event) => event.stopPropagation()}
            onMouseDown={(event) => event.stopPropagation()}
        >
            <span className="px-2 font-mono text-[11px] font-semibold tabular-nums" style={{ color: theme.node.muted }}>
                已选 {count}
            </span>
            {divider}
            {btn("左对齐", <AlignStartVertical className="size-3.5" />, () => onAlign("left"))}
            {btn("水平居中", <AlignCenterVertical className="size-3.5" />, () => onAlign("centerX"))}
            {btn("右对齐", <AlignEndVertical className="size-3.5" />, () => onAlign("right"))}
            {btn("顶对齐", <AlignStartHorizontal className="size-3.5" />, () => onAlign("top"))}
            {btn("垂直居中", <AlignCenterHorizontal className="size-3.5" />, () => onAlign("centerY"))}
            {btn("底对齐", <AlignEndHorizontal className="size-3.5" />, () => onAlign("bottom"))}
            {divider}
            {btn("水平等距分布", <AlignHorizontalDistributeCenter className="size-3.5" />, () => onDistribute("horizontal"), { disabled: count < 3 })}
            {btn("垂直等距分布", <AlignVerticalDistributeCenter className="size-3.5" />, () => onDistribute("vertical"), { disabled: count < 3 })}
            {btn("局部整齐排列", <LayoutGrid className="size-3.5" />, onTidySelected)}
            {divider}
            {btn("编组", <FolderPlus className="size-3.5" />, onGroup, { label: "编组" })}
            {hasGroupSelected ? btn("解组", <Ungroup className="size-3.5" />, onUngroup, { label: "解组" }) : null}
            {divider}
            {btn("删除选中", <Trash2 className="size-3.5" />, onDelete, { danger: true })}
        </div>
    );
}
