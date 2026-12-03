export type CanvasColorTheme = "light" | "dark";
export type CanvasBackgroundMode = "dots" | "lines" | "blank";

export const canvasThemes = {
    light: {
        canvas: {
            background: "#f4f4f8",
            dot: "rgba(38, 34, 66, 0.22)",
            line: "rgba(38, 34, 66, 0.08)",
            selectionStroke: "#8b5cf6",
            selectionFill: "rgba(139, 92, 246, 0.12)",
        },
        node: {
            label: "#524e66",
            fill: "#eceaf4",
            panel: "#ffffff",
            stroke: "#dcd8e8",
            activeStroke: "#8b5cf6",
            placeholder: "#8d88a3",
            text: "#12101c",
            muted: "#625d76",
            faint: "#9d98b3",
        },
        toolbar: {
            panel: "rgba(255, 255, 255, 0.88)",
            border: "rgba(20, 16, 40, 0.10)",
            item: "#524e66",
            itemHover: "#f0edf9",
            activeBg: "#efe8ff",
            activeText: "#6d28d9",
        },
    },
    dark: {
        canvas: {
            background: "#050507",
            dot: "rgba(255, 255, 255, 0.20)",
            line: "rgba(255, 255, 255, 0.07)",
            selectionStroke: "#c084fc",
            selectionFill: "rgba(192, 132, 252, 0.22)",
        },
        node: {
            label: "#d4d0e5",
            fill: "#16161f",
            panel: "#0e0e14",
            stroke: "rgba(255, 255, 255, 0.11)",
            activeStroke: "#c084fc",
            placeholder: "#8d88a3",
            text: "#f8f7fc",
            muted: "#a9a4bd",
            faint: "#6e6a82",
        },
        toolbar: {
            panel: "rgba(15, 15, 22, 0.86)",
            border: "rgba(255, 255, 255, 0.11)",
            item: "#c8c4da",
            itemHover: "#1e1e2b",
            activeBg: "#2a1c42",
            activeText: "#e9d5ff",
        },
    },
} as const;

export type CanvasTheme = (typeof canvasThemes)[CanvasColorTheme];
