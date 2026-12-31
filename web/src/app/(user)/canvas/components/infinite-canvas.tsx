"use client";

import React, { useEffect, useRef, useState } from "react";

import { canvasThemes, type CanvasBackgroundMode } from "@/lib/canvas-theme";
import { useThemeStore } from "@/stores/use-theme-store";
import { useCanvasViewportStore } from "../stores/use-canvas-viewport-store";
import type { CanvasTool, ViewportTransform } from "../types";

const CANVAS_WHEEL_EXCLUSION_SELECTOR = "[data-canvas-no-zoom],.ant-modal,.ant-popover,.ant-dropdown,.ant-select-dropdown,.ant-picker-dropdown";

type InfiniteCanvasProps = {
    containerRef: React.RefObject<HTMLDivElement | null>;
    backgroundMode?: CanvasBackgroundMode;
    tool?: CanvasTool;
    onViewportChange: (viewport: ViewportTransform) => void;
    onCanvasMouseDown?: (event: React.PointerEvent<HTMLDivElement>) => void;
    onCanvasDoubleClick?: (event: React.MouseEvent<HTMLDivElement>) => void;
    onCanvasDeselect?: () => void;
    onContextMenu?: (event: React.MouseEvent) => void;
    onDrop?: (event: React.DragEvent<HTMLDivElement>) => void;
    children: React.ReactNode;
};

export function InfiniteCanvas({ containerRef, backgroundMode = "lines", tool = "pan", onViewportChange, onCanvasMouseDown, onCanvasDoubleClick, onCanvasDeselect, onContextMenu, onDrop, children }: InfiniteCanvasProps) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const viewport = useCanvasViewportStore((state) => state.viewport);
    const panState = useRef({
        isPanning: false,
        pointerId: -1,
        startX: 0,
        startY: 0,
        initialX: 0,
        initialY: 0,
        hasMoved: false,
    });
    const touchPoints = useRef(new Map<number, { x: number; y: number }>());
    const pinchState = useRef<{ distance: number; startScale: number; worldX: number; worldY: number } | null>(null);
    const scaleRef = useRef(viewport.k);
    const frameRef = useRef<number | null>(null);
    const nextViewportRef = useRef<ViewportTransform | null>(null);
    const [isSpacePressed, setIsSpacePressed] = useState(false);

    useEffect(() => {
        scaleRef.current = viewport.k;
    }, [viewport.k]);

    useEffect(
        () => () => {
            if (frameRef.current) cancelAnimationFrame(frameRef.current);
        },
        [],
    );

    useEffect(() => {
        const handleKeyDown = (event: KeyboardEvent) => {
            if (event.code !== "Space") return;
            if (event.target instanceof HTMLInputElement || event.target instanceof HTMLTextAreaElement || (event.target instanceof HTMLElement && event.target.isContentEditable)) return;
            setIsSpacePressed(true);
        };

        const handleKeyUp = (event: KeyboardEvent) => {
            if (event.code === "Space") setIsSpacePressed(false);
        };
        const handleBlur = () => setIsSpacePressed(false);

        window.addEventListener("keydown", handleKeyDown);
        window.addEventListener("keyup", handleKeyUp);
        window.addEventListener("blur", handleBlur);
        return () => {
            window.removeEventListener("keydown", handleKeyDown);
            window.removeEventListener("keyup", handleKeyUp);
            window.removeEventListener("blur", handleBlur);
        };
    }, []);

    const handleWheel = (event: React.WheelEvent<HTMLDivElement>) => {
        const target = event.target instanceof Element ? event.target : null;
        if (target?.closest(CANVAS_WHEEL_EXCLUSION_SELECTOR)) return;

        const base = frameRef.current && nextViewportRef.current ? nextViewportRef.current : viewport;
        const delta = -event.deltaY;
        const factor = Math.pow(1.1, delta / 100);
        const newScale = Math.min(Math.max(base.k * factor, 0.05), 5);
        const rect = containerRef.current?.getBoundingClientRect();
        if (!rect) return;

        const mouseX = event.clientX - rect.left;
        const mouseY = event.clientY - rect.top;
        const worldX = (mouseX - base.x) / base.k;
        const worldY = (mouseY - base.y) / base.k;

        nextViewportRef.current = { x: mouseX - worldX * newScale, y: mouseY - worldY * newScale, k: newScale };
        if (frameRef.current) return;
        frameRef.current = requestAnimationFrame(() => {
            frameRef.current = null;
            if (nextViewportRef.current) onViewportChange(nextViewportRef.current);
        });
    };

    const handlePointerDown = (event: React.PointerEvent<HTMLDivElement>) => {
        const target = event.target instanceof Element ? event.target : null;
        if (target?.closest("[data-canvas-no-zoom]")) return;
        if (target?.closest("[data-connection-create-menu]")) return;
        const isBackgroundClick = !target?.closest("[data-node-id],[data-connection-id]");
        const temporaryToggle = isSpacePressed || event.ctrlKey || event.metaKey;
        const effectiveTool = temporaryToggle ? (tool === "pan" ? "select" : "pan") : tool;

        if (event.pointerType === "touch") {
            event.currentTarget.setPointerCapture(event.pointerId);
            touchPoints.current.set(event.pointerId, { x: event.clientX, y: event.clientY });
            if (touchPoints.current.size >= 2) {
                const [first, second] = Array.from(touchPoints.current.values());
                const rect = containerRef.current?.getBoundingClientRect();
                if (!rect) return;
                const centerX = (first.x + second.x) / 2 - rect.left;
                const centerY = (first.y + second.y) / 2 - rect.top;
                pinchState.current = {
                    distance: Math.hypot(second.x - first.x, second.y - first.y),
                    startScale: viewport.k,
                    worldX: (centerX - viewport.x) / viewport.k,
                    worldY: (centerY - viewport.y) / viewport.k,
                };
                panState.current.isPanning = false;
                document.body.style.cursor = "default";
                event.preventDefault();
                return;
            }
        }

        if (event.button === 0 && effectiveTool === "select" && isBackgroundClick) {
            event.preventDefault();
            event.currentTarget.setPointerCapture(event.pointerId);
            onCanvasMouseDown?.(event);
            return;
        }

        if (event.button === 1 || (event.button === 0 && effectiveTool === "pan" && isBackgroundClick)) {
            event.preventDefault();
            event.currentTarget.setPointerCapture(event.pointerId);
            panState.current = {
                isPanning: true,
                pointerId: event.pointerId,
                startX: event.clientX,
                startY: event.clientY,
                initialX: viewport.x,
                initialY: viewport.y,
                hasMoved: false,
            };
            document.body.style.cursor = "grabbing";
            return;
        }

        if (event.button === 0 && isBackgroundClick) event.preventDefault();
    };

    const handleDoubleClick = (event: React.MouseEvent<HTMLDivElement>) => {
        const target = event.target instanceof Element ? event.target : null;
        if (target?.closest("[data-canvas-no-zoom],[data-node-id],[data-connection-id],[data-connection-create-menu]")) return;
        onCanvasDoubleClick?.(event);
    };

    useEffect(() => {
        const handlePointerMove = (event: PointerEvent) => {
            if (event.pointerType === "touch" && touchPoints.current.has(event.pointerId)) {
                touchPoints.current.set(event.pointerId, { x: event.clientX, y: event.clientY });
                const pinch = pinchState.current;
                if (pinch && touchPoints.current.size >= 2) {
                    const [first, second] = Array.from(touchPoints.current.values());
                    const rect = containerRef.current?.getBoundingClientRect();
                    if (!rect || pinch.distance <= 0) return;
                    const centerX = (first.x + second.x) / 2 - rect.left;
                    const centerY = (first.y + second.y) / 2 - rect.top;
                    const distance = Math.hypot(second.x - first.x, second.y - first.y);
                    const scale = Math.min(Math.max(pinch.startScale * (distance / pinch.distance), 0.05), 5);
                    nextViewportRef.current = { x: centerX - pinch.worldX * scale, y: centerY - pinch.worldY * scale, k: scale };
                    if (!frameRef.current) {
                        frameRef.current = requestAnimationFrame(() => {
                            frameRef.current = null;
                            if (nextViewportRef.current) onViewportChange(nextViewportRef.current);
                        });
                    }
                    return;
                }
            }
            if (!panState.current.isPanning) return;
            if (event.pointerId !== panState.current.pointerId) return;

            const dx = event.clientX - panState.current.startX;
            const dy = event.clientY - panState.current.startY;
            if (Math.abs(dx) > 3 || Math.abs(dy) > 3) {
                panState.current.hasMoved = true;
            }

            nextViewportRef.current = {
                x: panState.current.initialX + dx,
                y: panState.current.initialY + dy,
                k: scaleRef.current,
            };
            if (frameRef.current) return;
            frameRef.current = requestAnimationFrame(() => {
                frameRef.current = null;
                if (nextViewportRef.current) onViewportChange(nextViewportRef.current);
            });
        };

        const handlePointerUp = (event: PointerEvent) => {
            if (event.pointerType === "touch") {
                touchPoints.current.delete(event.pointerId);
                if (pinchState.current) {
                    pinchState.current = null;
                    panState.current.isPanning = false;
                    return;
                }
            }
            if (!panState.current.isPanning) return;
            if (event.pointerId !== panState.current.pointerId) return;

            if (!panState.current.hasMoved) {
                onCanvasDeselect?.();
            }
            panState.current.isPanning = false;
            document.body.style.cursor = "default";
        };

        window.addEventListener("pointermove", handlePointerMove);
        window.addEventListener("pointerup", handlePointerUp);
        window.addEventListener("pointercancel", handlePointerUp);
        return () => {
            window.removeEventListener("pointermove", handlePointerMove);
            window.removeEventListener("pointerup", handlePointerUp);
            window.removeEventListener("pointercancel", handlePointerUp);
        };
    }, [onCanvasDeselect, onViewportChange]);

    useEffect(() => {
        const container = containerRef.current;
        if (!container) return;

        const preventWheelScroll = (event: WheelEvent) => {
            const target = event.target instanceof Element ? event.target : null;
            if (target?.closest(CANVAS_WHEEL_EXCLUSION_SELECTOR)) return;
            event.preventDefault();
        };
        container.addEventListener("wheel", preventWheelScroll, { passive: false });
        return () => container.removeEventListener("wheel", preventWheelScroll);
    }, [containerRef]);

    return (
        <div
            ref={containerRef}
            className="relative h-full w-full cursor-grab select-none overflow-hidden"
            style={{ background: theme.canvas.background, touchAction: "none" }}
            onPointerDown={handlePointerDown}
            onDoubleClick={handleDoubleClick}
            onWheel={handleWheel}
            onContextMenu={onContextMenu}
            onDragOver={(event) => event.preventDefault()}
            onDrop={onDrop}
        >
            <CanvasGrid viewport={viewport} mode={backgroundMode} />
            <div
                className="absolute origin-top-left"
                style={
                    {
                        transform: `translate(${viewport.x}px, ${viewport.y}px) scale(${viewport.k})`,
                        "--canvas-inverse-scale": `${1.5 / Math.max(viewport.k, 0.05)}`,
                        "--canvas-menu-inverse-scale": `${1 / Math.max(viewport.k, 0.05)}`,
                    } as React.CSSProperties
                }
            >
                {children}
            </div>
        </div>
    );
}

function CanvasGrid({ viewport, mode }: { viewport: ViewportTransform; mode: CanvasBackgroundMode }) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    if (mode === "blank") return null;

    const gridSize = 48 * viewport.k;
    const x = viewport.x % gridSize;
    const y = viewport.y % gridSize;
    const dotSize = viewport.k < 0.12 ? 0.8 : 1.15;
    const backgroundImage =
        mode === "dots" ? `radial-gradient(circle, ${theme.canvas.dot} ${dotSize}px, transparent ${dotSize + 0.2}px)` : `linear-gradient(${theme.canvas.line} 1px, transparent 1px), linear-gradient(90deg, ${theme.canvas.line} 1px, transparent 1px)`;

    return (
        <div
            className="pointer-events-none absolute inset-0 opacity-40"
            style={{
                backgroundImage,
                backgroundSize: `${gridSize}px ${gridSize}px`,
                backgroundPosition: `${x}px ${y}px`,
            }}
        />
    );
}
