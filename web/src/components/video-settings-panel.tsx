"use client";

import { type ReactNode, useEffect } from "react";
import { Slider } from "antd";

import { ImageSettingsTheme } from "@/components/image-settings-panel";
import { type CanvasTheme } from "@/lib/canvas-theme";
import { normalizeVideoRatio, normalizeVideoResolution, resolveVideoPricingSettings, videoOutputSize, videoRatioLabel } from "@/lib/video-format";
import { useConfigStore, type AiConfig } from "@/stores/use-config-store";

type VideoSettingsPanelProps = {
    config: AiConfig;
    onConfigChange: (key: "vquality" | "size" | "videoSeconds" | "videoGenerateAudio" | "videoWatermark", value: string) => void;
    theme: CanvasTheme;
    showTitle?: boolean;
    className?: string;
};

export function VideoSettingsPanel({ config, onConfigChange, theme, showTitle = true, className = "w-[320px] space-y-4 rounded-2xl px-1 py-0.5" }: VideoSettingsPanelProps) {
    const model = config.videoModels.includes(config.model) ? config.model : config.videoModel || config.model;
    const definition = useConfigStore((state) => state.publicSettings?.modelChannel.models?.find((item) => item.id === model));
    const pricingRules = useConfigStore((state) => state.publicSettings?.modelChannel.pricingRules);
    const { ratios, resolutions, durations, ratio, resolution, seconds } = resolveVideoPricingSettings(config, definition, model, pricingRules);

    // Sync clamped video options when model catalog capabilities change (union → active model).
    useEffect(() => {
        if (ratio !== config.size) onConfigChange("size", ratio);
        if (resolution !== config.vquality) onConfigChange("vquality", resolution);
        if (String(seconds) !== String(config.videoSeconds)) onConfigChange("videoSeconds", String(seconds));
    }, [ratio, resolution, seconds, config.size, config.vquality, config.videoSeconds, onConfigChange]);

    return (
        <ImageSettingsTheme theme={theme}>
            <div data-canvas-no-zoom className={className} style={{ color: theme.node.text }} onMouseDown={(event) => event.stopPropagation()}>
                {showTitle ? <div className="text-base font-semibold tracking-[-0.01em]">视频设置</div> : null}
                <SettingGroup title="分辨率" color={theme.node.muted}>
                    <div className="grid grid-cols-3 gap-2">
                        {resolutions.map((item) => (
                            <OptionPill key={item} selected={resolution === item} theme={theme} onClick={() => onConfigChange("vquality", item)}>
                                {item.toUpperCase()}
                            </OptionPill>
                        ))}
                    </div>
                </SettingGroup>
                <SettingGroup title="比例" color={theme.node.muted}>
                    <div className="grid grid-cols-3 gap-2">
                        {ratios.map((item) => {
                            const selected = ratio === item;
                            return (
                                <button
                                    key={item}
                                    type="button"
                                    className="flex h-[68px] cursor-pointer flex-col items-center justify-center gap-1 rounded-xl border px-1 transition hover:opacity-90"
                                    style={{
                                        borderColor: selected ? theme.node.activeStroke : theme.node.stroke,
                                        background: selected ? theme.toolbar.activeBg : "transparent",
                                        color: selected ? theme.toolbar.activeText : theme.node.text,
                                    }}
                                    onMouseDown={(event) => event.stopPropagation()}
                                    onClick={() => onConfigChange("size", item)}
                                >
                                    <SizePreview ratio={item} color={selected ? theme.toolbar.activeText : theme.node.text} />
                                    <span className="font-mono text-xs font-medium">{videoRatioLabel(item)}</span>
                                    <span className="font-mono text-[10px] leading-none opacity-60">{item === "auto" ? "自动适配" : videoOutputSize(resolution, item)}</span>
                                </button>
                            );
                        })}
                    </div>
                </SettingGroup>
                <SettingGroup
                    title="时长"
                    color={theme.node.muted}
                    extra={
                        durations.length > 6 ? (
                            <span className="font-mono text-xs font-semibold" style={{ color: theme.node.text }}>
                                {seconds}s
                            </span>
                        ) : undefined
                    }
                >
                    {durations.length > 6 ? (
                        <div className="flex flex-col gap-2">
                            <div className="px-1" onPointerDown={(event) => event.stopPropagation()} onMouseDown={(event) => event.stopPropagation()}>
                                <Slider
                                    min={durations[0]}
                                    max={durations[durations.length - 1]}
                                    step={1}
                                    value={seconds}
                                    tooltip={{ formatter: (value) => `${value}s` }}
                                    onChange={(value) => onConfigChange("videoSeconds", String(nearestDuration(durations, value)))}
                                />
                            </div>
                            <div className="flex gap-1.5">
                                {quickDurations(durations).map((value) => (
                                    <OptionPill key={value} selected={seconds === value} theme={theme} className="flex-1" onClick={() => onConfigChange("videoSeconds", String(value))}>
                                        {value}s
                                    </OptionPill>
                                ))}
                            </div>
                        </div>
                    ) : (
                        <div className="grid grid-cols-3 gap-2">
                            {durations.map((value) => (
                                <OptionPill key={value} selected={seconds === value} theme={theme} onClick={() => onConfigChange("videoSeconds", String(value))}>
                                    {value}s
                                </OptionPill>
                            ))}
                        </div>
                    )}
                </SettingGroup>
            </div>
        </ImageSettingsTheme>
    );
}

export function videoResolutionLabel(value: string) {
    return normalizeVideoResolution(value);
}

export function videoSizeLabel(value: string) {
    return videoRatioLabel(value);
}

export function videoSecondsLabel(value: string) {
    if (String(value).trim() === "-1") return "智能";
    return `${value || "6"}s`;
}

export function normalizeVideoResolutionValue(value: string) {
    return normalizeVideoResolution(value).replace(/p$/i, "");
}

function OptionPill({ selected, disabled = false, theme, className = "", onClick, children }: { selected: boolean; disabled?: boolean; theme: CanvasTheme; className?: string; onClick: () => void; children: ReactNode }) {
    return (
        <button
            type="button"
            disabled={disabled}
            className={`h-9 cursor-pointer rounded-full border px-2 transition hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-35 ${className}`}
            style={{
                background: selected ? theme.toolbar.activeBg : "transparent",
                borderColor: selected ? theme.node.activeStroke : theme.node.stroke,
                color: selected ? theme.toolbar.activeText : theme.node.text,
            }}
            onMouseDown={(event) => event.stopPropagation()}
            onClick={onClick}
        >
            <span className={selected ? "text-xs font-semibold" : "text-xs font-medium"}>{children}</span>
        </button>
    );
}

function SettingGroup({ title, color, extra, children }: { title: string; color: string; extra?: ReactNode; children: ReactNode }) {
    return (
        <div className="flex flex-col gap-2.5">
            <div className="flex items-center justify-between gap-2">
                <div className="text-xs font-medium" style={{ color }}>
                    {title}
                </div>
                {extra}
            </div>
            {children}
        </div>
    );
}

function nearestDuration(durations: number[], target: number) {
    let best = durations[0];
    for (const candidate of durations) {
        if (Math.abs(candidate - target) < Math.abs(best - target)) best = candidate;
    }
    return best;
}

function quickDurations(durations: number[]) {
    const first = durations[0];
    const last = durations[durations.length - 1];
    return Array.from(new Set([first, 10, 15, 20, last].filter((value) => durations.includes(value))));
}

function SizePreview({ ratio, color }: { ratio: string; color: string }) {
    if (normalizeVideoRatio(ratio) === "auto")
        return (
            <span className="text-xs" style={{ color }}>
                Auto
            </span>
        );
    const [width, height] = normalizeVideoRatio(ratio).split(":").map(Number);
    const longSide = Math.max(width, height);
    const previewWidth = Math.max(10, Math.round((width / longSide) * 26));
    const previewHeight = Math.max(10, Math.round((height / longSide) * 26));
    return <span className="rounded-[3px] border-2" style={{ width: previewWidth, height: previewHeight, borderColor: color }} />;
}
