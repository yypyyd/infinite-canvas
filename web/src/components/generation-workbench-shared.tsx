"use client";

import type { ReactNode } from "react";
import { ArrowLeft, ArrowRight, CheckSquare, Plus, Trash2 } from "lucide-react";
import { Button, Typography } from "antd";

export function FailedGenerationCard({ error, onRetry, aspectClass = "aspect-square p-5" }: { error: string; onRetry: () => void; aspectClass?: string }) {
    return (
        <div className="overflow-hidden rounded-2xl border border-destructive/30 bg-destructive/5">
            <div className={`flex ${aspectClass} flex-col items-center justify-center gap-3 text-center`}>
                <div className="text-sm font-semibold text-destructive">生成失败</div>
                <Typography.Paragraph ellipsis={{ rows: 4 }} className="!mb-0 !text-xs !text-destructive/80">
                    {error}
                </Typography.Paragraph>
            </div>
            <div className="flex justify-end border-t border-destructive/20 p-3">
                <Button size="small" danger onClick={onRetry}>
                    重试
                </Button>
            </div>
        </div>
    );
}

export function WorkbenchLogPanel<T extends { id: string }>({
    logs,
    selectedLogIds,
    activeLogId,
    onSelectedLogIdsChange,
    onCreateSession,
    onDeleteSelected,
    onPreviewLog,
    renderCard,
}: {
    logs: T[];
    selectedLogIds: string[];
    activeLogId?: string;
    onSelectedLogIdsChange: (ids: string[]) => void;
    onCreateSession: () => void;
    onDeleteSelected: () => void;
    onPreviewLog: (log: T) => void;
    renderCard: (props: { log: T; selected: boolean; active: boolean; onSelectedChange: (checked: boolean) => void; onClick: () => void }) => ReactNode;
}) {
    const allSelected = Boolean(logs.length) && selectedLogIds.length === logs.length;
    const toggleAll = () => onSelectedLogIdsChange(allSelected ? [] : logs.map((log) => log.id));

    return (
        <>
            <div className="mb-3 flex items-center justify-between gap-3">
                <div className="flex flex-wrap gap-2">
                    <Button size="small" icon={<Plus className="size-3.5" />} onClick={onCreateSession}>
                        新建
                    </Button>
                    <Button size="small" icon={<CheckSquare className="size-3.5" />} disabled={!logs.length} onClick={toggleAll}>
                        {allSelected ? "取消" : "全选"}
                    </Button>
                    <Button size="small" danger icon={<Trash2 className="size-3.5" />} disabled={!selectedLogIds.length} onClick={onDeleteSelected}>
                        删除
                    </Button>
                </div>
                <span className="font-mono text-xs tabular-nums text-muted-foreground">{logs.length} 条</span>
            </div>
            <div className="flex flex-col gap-1.5">
                {logs.map((log) =>
                    renderCard({
                        log,
                        selected: selectedLogIds.includes(log.id),
                        active: activeLogId === log.id,
                        onSelectedChange: (checked) => onSelectedLogIdsChange(checked ? [...selectedLogIds, log.id] : selectedLogIds.filter((id) => id !== log.id)),
                        onClick: () => onPreviewLog(log),
                    }),
                )}
                {!logs.length ? <div className="flex min-h-48 items-center justify-center rounded-xl border border-dashed border-border-strong text-center text-sm text-muted-foreground">暂无生成记录</div> : null}
            </div>
        </>
    );
}

export function moveListItem<T>(items: T[], index: number, offset: number) {
    const targetIndex = index + offset;
    if (targetIndex < 0 || targetIndex >= items.length) return items;
    const next = [...items];
    [next[index], next[targetIndex]] = [next[targetIndex], next[index]];
    return next;
}

export function ReferenceOrderButtons({ index, total, onMove }: { index: number; total: number; onMove: (offset: number) => void }) {
    if (total <= 1) return null;
    return (
        <div className="absolute inset-x-0.5 bottom-0.5 hidden justify-between group-hover:flex">
            <Button size="small" className="!h-5 !w-5 !min-w-5 !rounded-full !bg-white/90 !p-0 !shadow-sm" icon={<ArrowLeft className="size-2.5" />} disabled={index <= 0} onClick={() => onMove(-1)} />
            <Button size="small" className="!h-5 !w-5 !min-w-5 !rounded-full !bg-white/90 !p-0 !shadow-sm" icon={<ArrowRight className="size-2.5" />} disabled={index >= total - 1} onClick={() => onMove(1)} />
        </div>
    );
}
