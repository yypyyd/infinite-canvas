"use client";

import { memo } from "react";
import { Button, Input, Tag } from "antd";
import { ChevronDown, ChevronUp, Play, Sparkles, Wand2 } from "lucide-react";

import type { DramaEpisode } from "@/services/api/drama";

type DramaScriptPanelProps = {
    episode: DramaEpisode;
    scriptDraft: string;
    expanded: boolean;
    shotCount: number;
    isRunning: boolean;
    busyKey: string | null;
    onToggleExpanded: () => void;
    onScriptChange: (value: string) => void;
    onScriptBlur: () => void;
    onParseScript: () => void;
    onRunPipeline: () => void;
};

export const DramaScriptPanel = memo(function DramaScriptPanel({
    episode,
    scriptDraft,
    expanded,
    shotCount,
    isRunning,
    busyKey,
    onToggleExpanded,
    onScriptChange,
    onScriptBlur,
    onParseScript,
    onRunPipeline,
}: DramaScriptPanelProps) {
    const charCount = scriptDraft.trim().length;

    return (
        <div className="flex flex-col rounded-2xl border border-border bg-card">
            {/* 44px Single-line Summary Header */}
            <div className="flex h-11 items-center justify-between gap-2 px-3">
                <button type="button" onClick={onToggleExpanded} className="flex min-w-0 flex-1 cursor-pointer items-center gap-2 text-left">
                    <Wand2 className="size-4 shrink-0 text-primary" />
                    <span className="truncate text-sm font-semibold leading-none text-foreground">{episode.title}</span>
                    <span className="shrink-0 rounded-md bg-muted px-1.5 py-0.5 text-[11px] leading-none text-muted-foreground">{charCount} 字</span>
                    {episode.sourceChapterRange ? (
                        <Tag color="blue" className="!mr-0 hidden shrink-0 sm:inline-flex">
                            {episode.sourceChapterRange}
                        </Tag>
                    ) : null}
                    {expanded ? <ChevronUp className="size-4 shrink-0 text-muted-foreground" /> : <ChevronDown className="size-4 shrink-0 text-muted-foreground" />}
                </button>

                <div className="flex shrink-0 items-center gap-1.5">
                    <Button
                        size="small"
                        icon={<Sparkles className="size-3.5" />}
                        loading={busyKey === "pipeline:parse"}
                        disabled={isRunning || busyKey === "pipeline:run"}
                        onClick={onParseScript}
                    >
                        AI 拆镜
                    </Button>
                    <Button
                        size="small"
                        type="primary"
                        icon={<Play className="size-3.5" />}
                        loading={busyKey === "pipeline:run"}
                        disabled={isRunning || busyKey === "pipeline:parse"}
                        onClick={onRunPipeline}
                    >
                        {shotCount === 0 ? "一键出片" : "补全出片"}
                    </Button>
                </div>
            </div>

            {expanded ? (
                <div className="flex flex-col gap-2 border-t border-border/60 px-3 pb-3 pt-2.5">
                    {episode.sourceChapterRange || episode.hookNote ? (
                        <div className="flex flex-wrap items-center gap-2 rounded-lg bg-muted/40 px-2.5 py-1.5 text-[11px] text-muted-foreground">
                            {episode.sourceChapterRange ? (
                                <Tag color="blue" className="!mr-0 sm:hidden">
                                    {episode.sourceChapterRange}
                                </Tag>
                            ) : null}
                            {episode.hookNote ? <span className="line-clamp-2">{episode.hookNote}</span> : null}
                        </div>
                    ) : null}
                    <Input.TextArea
                        rows={4}
                        value={scriptDraft}
                        onChange={(e) => onScriptChange(e.target.value)}
                        onBlur={onScriptBlur}
                        className="thin-scrollbar !max-h-[180px] overflow-y-auto"
                        placeholder="粘贴一集小说片段、故事大纲或对白剧本（建议 200–1500 字），支持先「AI 拆镜」审稿或直接「一键出片」。"
                    />
                </div>
            ) : null}
        </div>
    );
});
