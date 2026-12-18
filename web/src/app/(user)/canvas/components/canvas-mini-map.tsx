"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import { canvasThemes } from "@/lib/canvas-theme";
import { useThemeStore } from "@/stores/use-theme-store";
import { useCanvasViewportStore } from "../stores/use-canvas-viewport-store";
import { CanvasNodeType, type CanvasConnection, type CanvasNodeData, type ViewportTransform } from "../types";

export function Minimap({
    nodes,
    connections = [],
    selectedNodeIds,
    viewportSize,
    onViewportChange,
}: {
    nodes: CanvasNodeData[];
    connections?: CanvasConnection[];
    selectedNodeIds?: Set<string>;
    viewportSize: { width: number; height: number };
    onViewportChange: (viewport: ViewportTransform) => void;
}) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const viewport = useCanvasViewportStore((state) => state.viewport);
    const containerRef = useRef<HTMLDivElement>(null);
    const [isDragging, setIsDragging] = useState(false);
    const frameRef = useRef<number | null>(null);
    const nextViewportRef = useRef<ViewportTransform | null>(null);

    useEffect(
        () => () => {
            if (frameRef.current) cancelAnimationFrame(frameRef.current);
        },
        [],
    );
    const width = 240;
    const height = 160;

    const { worldBounds, scale, offset } = useMemo(() => {
        if (!nodes.length) {
            return { worldBounds: { x: -500, y: -500, w: 1000, h: 1000 }, scale: 0.16, offset: { x: 40, y: 0 } };
        }

        let minX = Infinity;
        let minY = Infinity;
        let maxX = -Infinity;
        let maxY = -Infinity;

        nodes.forEach((node) => {
            minX = Math.min(minX, node.position.x);
            minY = Math.min(minY, node.position.y);
            maxX = Math.max(maxX, node.position.x + node.width);
            maxY = Math.max(maxY, node.position.y + node.height);
        });

        minX -= 500;
        minY -= 500;
        maxX += 500;
        maxY += 500;

        const boundsWidth = maxX - minX;
        const boundsHeight = maxY - minY;
        const nextScale = Math.min(width / boundsWidth, height / boundsHeight);
        const mapContentW = boundsWidth * nextScale;
        const mapContentH = boundsHeight * nextScale;

        return {
            worldBounds: { x: minX, y: minY, w: boundsWidth, h: boundsHeight },
            scale: nextScale,
            offset: { x: (width - mapContentW) / 2, y: (height - mapContentH) / 2 },
        };
    }, [nodes]);

    const toMinimap = useCallback(
        (worldX: number, worldY: number) => {
            return {
                x: (worldX - worldBounds.x) * scale + offset.x,
                y: (worldY - worldBounds.y) * scale + offset.y,
            };
        },
        [offset.x, offset.y, scale, worldBounds.x, worldBounds.y],
    );

    const toWorld = useCallback(
        (minimapX: number, minimapY: number) => {
            return {
                x: (minimapX - offset.x) / scale + worldBounds.x,
                y: (minimapY - offset.y) / scale + worldBounds.y,
            };
        },
        [offset.x, offset.y, scale, worldBounds.x, worldBounds.y],
    );

    const viewportRect = useMemo(() => {
        const vx = -viewport.x / viewport.k;
        const vy = -viewport.y / viewport.k;
        const vw = viewportSize.width / viewport.k;
        const vh = viewportSize.height / viewport.k;
        const p1 = toMinimap(vx, vy);
        const p2 = toMinimap(vx + vw, vy + vh);

        return {
            x: p1.x,
            y: p1.y,
            w: Math.max(p2.x - p1.x, 4),
            h: Math.max(p2.y - p1.y, 4),
        };
    }, [toMinimap, viewport.k, viewport.x, viewport.y, viewportSize.height, viewportSize.width]);

    // 节点缩略块与连线轮廓只随节点/连线/选中态变化，平移/缩放画布时不重新生成
    const connectionLines = useMemo(() => {
        if (!connections.length) return null;
        const byId = new Map(nodes.map((node) => [node.id, node]));
        return (
            <svg className="pointer-events-none absolute inset-0" width={width} height={height}>
                {connections.map((conn) => {
                    const from = byId.get(conn.fromNodeId);
                    const to = byId.get(conn.toNodeId);
                    if (!from || !to) return null;
                    const p1 = toMinimap(from.position.x + from.width, from.position.y + from.height / 2);
                    const p2 = toMinimap(to.position.x, to.position.y + to.height / 2);
                    return <line key={conn.id} x1={p1.x} y1={p1.y} x2={p2.x} y2={p2.y} stroke={theme.node.muted} strokeOpacity="0.35" strokeWidth="1" />;
                })}
            </svg>
        );
    }, [connections, nodes, theme.node.muted, toMinimap]);

    const nodeRects = useMemo(
        () =>
            nodes.map((node) => {
                const pos = toMinimap(node.position.x, node.position.y);
                const selected = selectedNodeIds?.has(node.id);
                const isGroup = node.type === CanvasNodeType.Group;
                const color = node.type === CanvasNodeType.Image ? "#34d399" : node.type === CanvasNodeType.Video ? "#f97316" : node.type === CanvasNodeType.Audio ? "#c084fc" : node.type === CanvasNodeType.Config ? "#60a5fa" : theme.node.muted;
                return (
                    <div
                        key={node.id}
                        className="absolute rounded-[1px]"
                        style={{
                            left: pos.x,
                            top: pos.y,
                            width: Math.max(node.width * scale, 2),
                            height: Math.max(node.height * scale, 2),
                            backgroundColor: isGroup ? "transparent" : selected ? theme.node.activeStroke : color,
                            border: isGroup ? `1px dashed ${color}` : selected ? `1px solid ${theme.node.activeStroke}` : undefined,
                            opacity: isGroup ? 0.55 : selected ? 1 : 0.8,
                        }}
                    />
                );
            }),
        [nodes, selectedNodeIds, toMinimap, scale, theme.node.activeStroke, theme.node.muted],
    );

    const updateViewportFromEvent = (event: React.PointerEvent) => {
        const rect = containerRef.current?.getBoundingClientRect();
        if (!rect) return;

        const world = toWorld(event.clientX - rect.left, event.clientY - rect.top);
        nextViewportRef.current = {
            x: viewportSize.width / 2 - world.x * viewport.k,
            y: viewportSize.height / 2 - world.y * viewport.k,
            k: viewport.k,
        };
        if (frameRef.current) return;
        frameRef.current = requestAnimationFrame(() => {
            frameRef.current = null;
            if (nextViewportRef.current) onViewportChange(nextViewportRef.current);
        });
    };

    return (
        <div
            className="absolute bottom-40 left-2 z-50 overflow-hidden rounded-2xl border shadow-[var(--shadow-gallery)] backdrop-blur-xl sm:bottom-24 sm:left-5"
            style={{ width, height, background: theme.toolbar.panel, borderColor: theme.toolbar.border }}
        >
            <div
                ref={containerRef}
                className="relative h-full w-full cursor-crosshair"
                onPointerDown={(event) => {
                    event.preventDefault();
                    event.currentTarget.setPointerCapture(event.pointerId);
                    setIsDragging(true);
                    updateViewportFromEvent(event);
                }}
                onPointerMove={(event) => {
                    if (isDragging) updateViewportFromEvent(event);
                }}
                onPointerUp={() => setIsDragging(false)}
                onPointerLeave={() => setIsDragging(false)}
            >
                {connectionLines}
                {nodeRects}
                <div className="pointer-events-none absolute border" style={{ left: viewportRect.x, top: viewportRect.y, width: viewportRect.w, height: viewportRect.h, borderColor: theme.node.activeStroke, background: `${theme.node.activeStroke}18` }} />
            </div>
            <div className="pointer-events-none absolute bottom-1.5 left-2 right-2 flex items-center justify-between text-[10px]" style={{ color: theme.node.muted }}>
                <div className="flex items-center gap-2 opacity-85">
                    <span className="inline-flex items-center gap-1">
                        <span className="size-1.5 rounded-full" style={{ background: "#34d399" }} />图
                    </span>
                    <span className="inline-flex items-center gap-1">
                        <span className="size-1.5 rounded-full" style={{ background: "#f97316" }} />视
                    </span>
                    <span className="inline-flex items-center gap-1">
                        <span className="size-1.5 rounded-full" style={{ background: "#c084fc" }} />音
                    </span>
                    <span className="inline-flex items-center gap-1">
                        <span className="size-1.5 rounded-full" style={{ background: "#60a5fa" }} />配
                    </span>
                </div>
                <span className="font-mono tabular-nums opacity-70">{nodes.length}</span>
            </div>
        </div>
    );
}
