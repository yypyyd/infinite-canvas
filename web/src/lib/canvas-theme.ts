export type CanvasColorTheme = "light" | "dark";
export type CanvasBackgroundMode = "dots" | "lines" | "blank";

export const canvasThemes = {
    light: {
        canvas: {
            background: "#f3efe7",
            dot: "rgba(68, 60, 52, 0.24)",
            line: "rgba(68, 60, 52, 0.09)",
            selectionStroke: "#c24b28",
            selectionFill: "rgba(194, 75, 40, 0.10)",
        },
        node: {
            label: "#5c554d",
            fill: "#eae4da",
            panel: "#fcfbf8",
            stroke: "#dcd4c8",
            activeStroke: "#c24b28",
            placeholder: "#948b80",
            text: "#1c1917",
            muted: "#6e675f",
            faint: "#a29a90",
        },
        toolbar: {
            panel: "rgba(252, 251, 248, 0.94)",
            border: "#dfd8cc",
            item: "#57514a",
            itemHover: "#efeae1",
            activeBg: "#f7e9e3",
            activeText: "#a83d1e",
        },
    },
    dark: {
        canvas: {
            background: "#11100e",
            dot: "rgba(244, 239, 232, 0.18)",
            line: "rgba(244, 239, 232, 0.065)",
            selectionStroke: "#e37854",
            selectionFill: "rgba(227, 120, 84, 0.18)",
        },
        node: {
            label: "#c8c0b6",
            fill: "#24201b",
            panel: "#191714",
            stroke: "#342f29",
            activeStroke: "#e37854",
            placeholder: "#8e867c",
            text: "#f4efe8",
            muted: "#aca49a",
            faint: "#6f675e",
        },
        toolbar: {
            panel: "rgba(25, 23, 20, 0.94)",
            border: "rgba(244, 239, 232, 0.11)",
            item: "#c4bcb2",
            itemHover: "#26221d",
            activeBg: "#2e2019",
            activeText: "#f3a68b",
        },
    },
} as const;

export type CanvasTheme = (typeof canvasThemes)[CanvasColorTheme];
