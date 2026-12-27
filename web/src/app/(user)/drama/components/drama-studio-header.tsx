"use client";

import { memo, useMemo } from "react";
import { Button, Dropdown, Popover, Tag, Tooltip } from "antd";
import type { MenuProps } from "antd";
import { ArrowLeft, BookOpen, CheckCircle2, ChevronDown, Clapperboard, Loader2, MoreHorizontal, PanelLeft, PanelRight, Play, Settings2, Square } from "lucide-react";

import { cn } from "@/lib/utils";
import type { DramaEpisode, DramaProject } from "@/services/api/drama";
import { PIPELINE_STEPS } from "./drama-layout-utils";

type PipelineStepsPopoverContentProps = {
    curStageIdx: number;
    isRunning: boolean;
};

function PipelineStepsPopoverContent({ curStageIdx, isRunning }: PipelineStepsPopoverContentProps) {
    return (
        <div className="flex w-52 flex-col gap-1.5 py-0.5">
            <span className="text-[11px] font-semibold text-muted-foreground">全自动出片 6 阶段进度</span>
            <div className="flex flex-col gap-1">
                {PIPELINE_STEPS.map((step, idx) => {
                    const done = curStageIdx > idx;
                    const active = isRunning && curStageIdx === idx;
                    const waitingReview = !isRunning && curStageIdx === idx && curStageIdx < PIPELINE_STEPS.length;
                    return (
                        <div key={step.key} className="flex items-center justify-between gap-2 rounded-lg px-2 py-1 text-xs">
                            <span className={cn("inline-flex items-center gap-1.5 font-medium", active ? "text-primary" : done ? "text-emerald-600 dark:text-emerald-400" : "text-muted-foreground")}>
                                {active ? (
                                    <Loader2 className="size-3.5 animate-spin" />
                                ) : done ? (
                                    <CheckCircle2 className="size-3.5" />
                                ) : (
                                    <span className="inline-block size-1.5 rounded-full bg-current opacity-50" />
                                )}
                                <span>{step.label}</span>
                            </span>
                            <span className="text-[11px] text-muted-foreground">
                                {active ? "执行中" : done ? "已完成" : waitingReview ? "待处理" : "未开始"}
                            </span>
                        </div>
                    );
                })}
            </div>
        </div>
    );
}

type DramaStudioHeaderProps = {
    project: DramaProject;
    episode: DramaEpisode | null;
    shotCount: number;
    curStageIdx: number;
    isRunning: boolean;
    busyKey: string | null;
    leftOpen: boolean;
    rightOpen: boolean;
    onBack: () => void;
    onToggleLeft: () => void;
    onToggleRight: () => void;
    onOpenImport: () => void;
    onOpenSettings: () => void;
    onRunPipeline: () => void;
    onCancelPipeline: () => void;
};

export const DramaStudioHeader = memo(function DramaStudioHeader({
    project,
    episode,
    shotCount,
    curStageIdx,
    isRunning,
    busyKey,
    leftOpen,
    rightOpen,
    onBack,
    onToggleLeft,
    onToggleRight,
    onOpenImport,
    onOpenSettings,
    onRunPipeline,
    onCancelPipeline,
}: DramaStudioHeaderProps) {
    const moreMenuItems = useMemo<MenuProps["items"]>(
        () => [
            {
                key: "import",
                label: "导入原著",
                icon: <BookOpen className="size-3.5" />,
                onClick: onOpenImport,
            },
            {
                key: "settings",
                label: "剧目设置",
                icon: <Settings2 className="size-3.5" />,
                onClick: onOpenSettings,
            },
        ],
        [onOpenImport, onOpenSettings],
    );

    const completedCount = Math.max(0, Math.min(PIPELINE_STEPS.length, curStageIdx));
    const currentStep = curStageIdx >= 0 && curStageIdx < PIPELINE_STEPS.length ? PIPELINE_STEPS[curStageIdx] : null;
    const stageSummaryText = curStageIdx >= PIPELINE_STEPS.length ? "已完成" : currentStep ? currentStep.shortLabel : "待开始";
    const stageStepNumber = curStageIdx >= PIPELINE_STEPS.length ? PIPELINE_STEPS.length : Math.max(0, curStageIdx + (isRunning ? 1 : 0));
    const compactCounter = `${isRunning ? stageStepNumber : completedCount}/${PIPELINE_STEPS.length}`;

    const ctaLabel =
        episode?.status === "failed" || episode?.status === "cancelled"
            ? "继续 / 重试"
            : shotCount > 0
              ? "一键补全"
              : "一键生成";
    const ctaFullTooltip =
        episode?.status === "failed" || episode?.status === "cancelled"
            ? "继续 / 重试未完成步骤"
            : shotCount > 0
              ? "一键补全当前分集未完成分镜"
              : "一键全自动生成全集";

    const popoverContent = episode ? <PipelineStepsPopoverContent curStageIdx={curStageIdx} isRunning={isRunning} /> : null;

    return (
        <header className="flex h-11 shrink-0 items-center justify-between gap-2 border-b border-border bg-card px-2.5 sm:px-3">
            {/* Left: Sidebar toggle + Back + Title + Aspect Ratio */}
            <div className="flex min-w-0 items-center gap-1.5">
                <Tooltip title={leftOpen ? "收起左侧栏" : "展开分集与设定"}>
                    <Button size="small" type={leftOpen ? "default" : "text"} icon={<PanelLeft className="size-4" />} onClick={onToggleLeft} />
                </Tooltip>
                <Tooltip title="返回剧目大厅">
                    <Button size="small" type="text" icon={<ArrowLeft className="size-4" />} onClick={onBack} />
                </Tooltip>
                <Clapperboard className="hidden size-4 shrink-0 text-primary sm:block" />
                <span className="max-w-[160px] truncate text-sm font-bold text-foreground sm:max-w-[200px]" title={project.title}>
                    {project.title}
                </span>
                <Tag className="!mr-0 shrink-0">{project.aspectRatio || "9:16"}</Tag>
            </div>

            {/* Middle: 6-Stage Stepper (visible at every breakpoint) */}
            {episode ? (
                <div className="flex shrink-0 items-center">
                    {/* >= 1280px: compact inline 6-stage nodes with thin connector lines */}
                    <div className="hidden items-center gap-1 xl:flex">
                        {PIPELINE_STEPS.map((step, idx) => {
                            const done = curStageIdx > idx;
                            const active = isRunning && curStageIdx === idx;
                            return (
                                <div key={step.key} className="flex items-center gap-1">
                                    <span
                                        className={cn(
                                            "inline-flex items-center gap-1 whitespace-nowrap rounded-full px-2 py-0.5 text-[11px] font-medium transition",
                                            active
                                                ? "bg-primary text-primary-foreground"
                                                : done
                                                  ? "bg-emerald-500/15 text-emerald-600 dark:text-emerald-400"
                                                  : "bg-muted text-muted-foreground",
                                        )}
                                    >
                                        {active ? <Loader2 className="size-3 animate-spin" /> : done ? <CheckCircle2 className="size-3" /> : null}
                                        <span>{step.label}</span>
                                    </span>
                                    {idx < PIPELINE_STEPS.length - 1 ? <span className="h-px w-2 bg-border" /> : null}
                                </div>
                            );
                        })}
                    </div>

                    {/* 768px - 1279px: compact capsule with Popover */}
                    <div className="hidden items-center md:flex xl:hidden">
                        <Popover content={popoverContent} trigger={["hover", "click"]} placement="bottom">
                            <button
                                type="button"
                                className={cn(
                                    "inline-flex cursor-pointer items-center gap-1.5 rounded-full border px-2.5 py-1 transition",
                                    isRunning
                                        ? "border-primary/40 bg-primary/10 text-primary"
                                        : curStageIdx >= PIPELINE_STEPS.length
                                          ? "border-emerald-500/30 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400"
                                          : "border-border bg-muted/60 text-foreground hover:border-primary/40",
                                )}
                            >
                                {isRunning ? <Loader2 className="size-3 animate-spin" /> : curStageIdx >= PIPELINE_STEPS.length ? <CheckCircle2 className="size-3" /> : null}
                                <span className="whitespace-nowrap text-[11px] font-medium leading-none">
                                    {stageSummaryText} · {compactCounter}
                                </span>
                                <ChevronDown className="size-3 opacity-70" />
                            </button>
                        </Popover>
                    </div>

                    {/* < 768px: minimal [N/6] capsule with Popover */}
                    <div className="flex items-center md:hidden">
                        <Popover content={popoverContent} trigger={["hover", "click"]} placement="bottom">
                            <button
                                type="button"
                                className={cn(
                                    "inline-flex cursor-pointer items-center gap-1 rounded-full border px-2 py-1 transition",
                                    isRunning
                                        ? "border-primary/40 bg-primary/10 text-primary"
                                        : curStageIdx >= PIPELINE_STEPS.length
                                          ? "border-emerald-500/30 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400"
                                          : "border-border bg-muted/60 text-foreground",
                                )}
                            >
                                {isRunning ? <Loader2 className="size-3 animate-spin" /> : null}
                                <span className="whitespace-nowrap text-[11px] font-medium leading-none">{compactCounter}</span>
                            </button>
                        </Popover>
                    </div>
                </div>
            ) : null}

            {/* Right: More Dropdown + Right panel toggle + Primary CTA */}
            <div className="flex shrink-0 items-center gap-1.5">
                <Dropdown menu={{ items: moreMenuItems }} trigger={["click"]} placement="bottomRight">
                    <Button size="small" type="text" icon={<MoreHorizontal className="size-4" />}>
                        <span className="hidden sm:inline">更多</span>
                    </Button>
                </Dropdown>

                {episode ? (
                    <Tooltip title={rightOpen ? "收起右侧栏" : "展开连播与精调"}>
                        <Button size="small" type={rightOpen ? "default" : "text"} icon={<PanelRight className="size-4" />} onClick={onToggleRight} />
                    </Tooltip>
                ) : null}

                {episode ? (
                    isRunning ? (
                        <Button size="small" danger icon={<Square className="size-3.5" />} loading={busyKey === "pipeline:cancel"} onClick={onCancelPipeline}>
                            停止生成
                        </Button>
                    ) : (
                        <Tooltip title={ctaFullTooltip}>
                            <Button
                                size="small"
                                type="primary"
                                icon={<Play className="size-3.5" />}
                                loading={busyKey === "pipeline:run"}
                                disabled={busyKey === "pipeline:parse"}
                                onClick={onRunPipeline}
                            >
                                {ctaLabel}
                            </Button>
                        </Tooltip>
                    )
                ) : null}
            </div>
        </header>
    );
});
