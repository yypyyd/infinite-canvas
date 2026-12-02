"use client";

import { theme } from "antd";
import { useRef, useState, type MouseEvent } from "react";

export type TrendPoint = { label: string; success: number; failed: number; tasks: number; credits: number };
export type Slice = { name: string; value: number; color: string };

function formatDayLabel(label: string) {
    if (label.includes(":")) return `今日 ${label}`;
    const [month, day] = label.split("-");
    if (!month || !day) return label;
    return `${Number(month)}月${Number(day)}日`;
}

function axisLabel(label: string) {
    if (label.includes(":")) return label.slice(0, 2);
    const [month, day] = label.split("-");
    if (!month || !day) return label;
    return `${Number(month)}/${Number(day)}`;
}

export function withAlpha(color: string, alpha: number) {
    if (color.startsWith("#") && (color.length === 7 || color.length === 4)) {
        const hex = color.length === 4 ? [...color.slice(1)].map((item) => item + item).join("") : color.slice(1);
        const value = Number.parseInt(hex, 16);
        return `rgba(${(value >> 16) & 255}, ${(value >> 8) & 255}, ${value & 255}, ${alpha})`;
    }
    return `color-mix(in srgb, ${color} ${Math.round(alpha * 100)}%, transparent)`;
}

function useChartToken() {
    const { token } = theme.useToken();
    return {
        text: token.colorTextSecondary,
        muted: token.colorTextTertiary,
        grid: token.colorBorderSecondary,
        track: token.colorBorder,
        primary: token.colorPrimary,
        success: token.colorSuccess,
        failed: token.colorError,
        warning: token.colorWarning,
        fill: token.colorFillSecondary,
        elevated: token.colorBgElevated,
        container: token.colorBgContainer,
        fg: token.colorText,
    };
}

function linePath(values: number[], width: number, height: number, padX: number, padY: number, maxValue: number) {
    const innerW = width - padX * 2;
    const innerH = height - padY * 2;
    return values
        .map((value, index) => {
            const x = padX + (values.length === 1 ? innerW / 2 : (index / (values.length - 1)) * innerW);
            const y = padY + innerH - (maxValue ? (value / maxValue) * innerH : 0);
            return `${index === 0 ? "M" : "L"}${x.toFixed(1)},${y.toFixed(1)}`;
        })
        .join(" ");
}

export function Sparkline({ values, color }: { values: number[]; color: string }) {
    const { token } = theme.useToken();
    const width = 84;
    const height = 30;
    const maxValue = Math.max(1, ...values);
    const path = linePath(values, width, height, 2, 4, maxValue);
    return (
        <svg viewBox={`0 0 ${width} ${height}`} className="h-7 w-[84px]" aria-hidden>
            <path d={`${path} L${width - 2},${height - 4} L2,${height - 4} Z`} fill={withAlpha(color, 0.14)} />
            <path d={path} fill="none" stroke={color || token.colorPrimary} strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" />
        </svg>
    );
}

export function TrendArea({ points }: { points: TrendPoint[] }) {
    const colors = useChartToken();
    const wrapRef = useRef<HTMLDivElement>(null);
    const [hover, setHover] = useState<number | null>(null);
    const width = 960;
    const height = 260;
    const padX = 44;
    const padY = 20;
    const maxValue = Math.max(1, ...points.map((item) => item.tasks));
    const hasData = points.some((item) => item.tasks > 0);
    const successPath = linePath(
        points.map((item) => item.success),
        width,
        height,
        padX,
        padY,
        maxValue,
    );
    const totalPath = linePath(
        points.map((item) => item.tasks),
        width,
        height,
        padX,
        padY,
        maxValue,
    );
    const ticks = [0, 0.25, 0.5, 0.75, 1];
    const innerW = width - padX * 2;
    const pointX = (index: number) => padX + (index / Math.max(1, points.length - 1)) * innerW;
    const active = hover === null ? null : points[hover];

    const onMove = (event: MouseEvent<HTMLDivElement>) => {
        const box = wrapRef.current?.getBoundingClientRect();
        if (!box || points.length < 2) return;
        const viewX = ((event.clientX - box.left) / box.width) * width;
        const ratio = (viewX - padX) / innerW;
        const index = Math.min(points.length - 1, Math.max(0, Math.round(ratio * (points.length - 1))));
        setHover(index);
    };

    return (
        <div ref={wrapRef} className="relative h-full w-full" onMouseMove={onMove} onMouseLeave={() => setHover(null)}>
            <svg viewBox={`0 0 ${width} ${height}`} className="h-full w-full" preserveAspectRatio="none">
                <defs>
                    <linearGradient id="dash-area-editorial" x1="0" x2="0" y1="0" y2="1">
                        <stop offset="0%" stopColor={colors.primary} stopOpacity="0.22" />
                        <stop offset="100%" stopColor={colors.primary} stopOpacity="0.01" />
                    </linearGradient>
                </defs>
                {ticks.map((tick) => {
                    const y = padY + (height - padY * 2) * (1 - tick);
                    return (
                        <g key={tick}>
                            <line x1={padX} x2={width - 12} y1={y} y2={y} stroke={colors.grid} strokeDasharray="3 5" />
                            <text x={padX - 8} y={y + 3} textAnchor="end" fill={colors.muted} fontSize="10">
                                {Math.round(maxValue * tick)}
                            </text>
                        </g>
                    );
                })}
                {hasData ? (
                    <>
                        <path d={`${totalPath} L${width - padX},${height - padY} L${padX},${height - padY} Z`} fill="url(#dash-area-editorial)" />
                        <path d={successPath} fill="none" stroke={colors.success} strokeWidth="1.4" opacity="0.85" strokeLinecap="round" strokeLinejoin="round" />
                        <path d={totalPath} fill="none" stroke={colors.primary} strokeWidth="2.1" strokeLinecap="round" strokeLinejoin="round" />
                    </>
                ) : null}
                {points.map((item, index) => {
                    const hourAxis = item.label.includes(":");
                    if (hourAxis) {
                        if (index % 4 !== 0 && index !== points.length - 1) return null;
                    } else if (index % 5 !== 0 && index !== points.length - 1 && item.tasks === 0) {
                        return null;
                    } else if (item.tasks > 0 && index % 5 !== 0 && index !== points.length - 1 && (index % 5 === 1 || index % 5 === 4)) {
                        return null;
                    }
                    return (
                        <text key={item.label} x={pointX(index)} y={height - 4} textAnchor="middle" fill={item.tasks ? colors.fg : colors.muted} fontSize="11">
                            {axisLabel(item.label)}
                        </text>
                    );
                })}
                {points.map((item, index) =>
                    item.tasks > 0 ? (
                        <circle key={`dot-${item.label}`} cx={pointX(index)} cy={padY + (height - padY * 2) * (1 - item.tasks / maxValue)} r={hover === index ? 4.5 : 3} fill={colors.primary} stroke={colors.container} strokeWidth="1.5" />
                    ) : null,
                )}
                {hover !== null && points[hover] ? <line x1={pointX(hover)} x2={pointX(hover)} y1={padY} y2={height - padY} stroke={colors.primary} strokeOpacity="0.45" strokeDasharray="3 4" /> : null}
            </svg>
            {active ? (
                <div
                    className="pointer-events-none absolute top-2 rounded-xl px-3.5 py-2 text-xs tabular-nums shadow-[var(--shadow-gallery)]"
                    style={{
                        left: `${Math.min(72, Math.max(8, (pointX(hover ?? 0) / width) * 100 - 8))}%`,
                        background: colors.elevated,
                        color: colors.fg,
                        border: `1px solid ${colors.grid}`,
                    }}
                >
                    <div className="font-medium">{formatDayLabel(active.label)}</div>
                    <div className="mt-0.5 font-mono text-[11px]" style={{ color: colors.text }}>
                        {active.tasks} 次 · 成功 {active.success} · 失败 {active.failed} · {active.credits} 点
                    </div>
                </div>
            ) : null}
        </div>
    );
}

function polar(cx: number, cy: number, radius: number, deg: number) {
    const rad = (deg * Math.PI) / 180;
    return { x: cx + radius * Math.cos(rad), y: cy + radius * Math.sin(rad) };
}

function arcPath(cx: number, cy: number, radius: number, startDeg: number, endDeg: number) {
    const start = polar(cx, cy, radius, startDeg);
    const end = polar(cx, cy, radius, endDeg);
    const sweep = (((endDeg - startDeg) % 360) + 360) % 360;
    return `M ${start.x.toFixed(2)} ${start.y.toFixed(2)} A ${radius} ${radius} 0 ${sweep > 180 ? 1 : 0} 1 ${end.x.toFixed(2)} ${end.y.toFixed(2)}`;
}

const GAUGE_START = 180;
const GAUGE_SWEEP = 180;

export function FailureGauge({ percent, label }: { percent: number; label: string }) {
    const colors = useChartToken();
    const clamped = Math.min(100, Math.max(0, percent));
    const color = colors.success;
    const cx = 100;
    const cy = 104;
    const radius = 70;
    const endDeg = GAUGE_START + (GAUGE_SWEEP * clamped) / 100;
    const end = polar(cx, cy, radius, endDeg);
    const track = arcPath(cx, cy, radius, GAUGE_START, GAUGE_START + GAUGE_SWEEP);
    const fill = clamped > 0 ? arcPath(cx, cy, radius, GAUGE_START, endDeg) : "";
    return (
        <div className="relative mx-auto h-[160px] w-[200px]">
            <svg viewBox="0 0 200 150" className="h-full w-full">
                <path d={track} fill="none" stroke={withAlpha(colors.track, 0.55)} strokeWidth="12" strokeLinecap="round" />
                {fill ? <path d={fill} fill="none" stroke={color} strokeWidth="12" strokeLinecap="round" /> : null}
                {clamped > 0 ? <circle cx={end.x} cy={end.y} r="5.5" fill={color} stroke={colors.container} strokeWidth="2" /> : null}
            </svg>
            <div className="absolute inset-x-0 top-[64px] text-center">
                <div className="font-mono text-4xl font-semibold tabular-nums" style={{ color: colors.fg }}>
                    {clamped}%
                </div>
                <div className="mt-1 text-xs" style={{ color: colors.muted }}>
                    {label}
                </div>
            </div>
        </div>
    );
}

export function RankBars({ items, color, empty }: { items: { name: string; value: number }[]; color: string; empty: string }) {
    const colors = useChartToken();
    const maxValue = Math.max(1, ...items.map((item) => item.value));
    if (!items.length) {
        return (
            <div className="flex h-full min-h-[160px] items-center justify-center text-sm" style={{ color: colors.muted }}>
                {empty}
            </div>
        );
    }
    return (
        <div className="thin-scrollbar flex h-[200px] min-h-0 flex-col justify-start gap-2.5 overflow-auto pr-0.5">
            {items.map((item, index) => (
                <div key={item.name} className="grid grid-cols-[22px_minmax(0,1fr)_auto] items-center gap-2">
                    <span className="font-mono text-[11px] tabular-nums" style={{ color: colors.muted }}>
                        {String(index + 1).padStart(2, "0")}
                    </span>
                    <div className="min-w-0">
                        <div className="truncate text-xs font-medium" style={{ color: colors.fg }}>
                            {item.name}
                        </div>
                        <div className="mt-1 h-1.5 overflow-hidden rounded-full" style={{ background: withAlpha(colors.track, 0.45) }}>
                            <div className="h-full rounded-full" style={{ width: `${(item.value / maxValue) * 100}%`, background: color }} />
                        </div>
                    </div>
                    <span className="text-right font-mono text-xs tabular-nums" style={{ color: colors.text }}>
                        {item.value.toLocaleString()}
                    </span>
                </div>
            ))}
        </div>
    );
}

export function StackedMix({ slices }: { slices: Slice[] }) {
    const colors = useChartToken();
    const total = slices.reduce((sum, item) => sum + item.value, 0);
    if (!total) {
        return (
            <div className="flex h-full min-h-[160px] items-center justify-center text-sm" style={{ color: colors.muted }}>
                今日暂无类型数据
            </div>
        );
    }
    return (
        <div className="flex h-full min-h-[160px] flex-col justify-center gap-4">
            <div className="flex h-2.5 gap-0.5 overflow-hidden rounded-full">
                {slices.map((slice) => (
                    <span key={slice.name} className="first:rounded-l-full last:rounded-r-full" style={{ width: `${(slice.value / total) * 100}%`, background: slice.color }} />
                ))}
            </div>
            <div className="grid grid-cols-2 gap-2.5 text-xs">
                {slices.map((slice) => (
                    <div key={slice.name} className="flex items-center justify-between gap-2">
                        <span className="inline-flex items-center gap-1.5" style={{ color: colors.text }}>
                            <i className="size-2 rounded-full" style={{ background: slice.color }} />
                            {slice.name}
                        </span>
                        <span className="font-mono tabular-nums" style={{ color: colors.fg }}>
                            {slice.value} · {Math.round((slice.value / total) * 100)}%
                        </span>
                    </div>
                ))}
            </div>
        </div>
    );
}
