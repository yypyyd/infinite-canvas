import type { CSSProperties } from "react";
import type { ThemeConfig } from "antd";
import { theme as antdTheme } from "antd";

// 画廊高定 · 暖调极简：宣纸暖白 / 暗房炭黑 + 窑变陶红主色
const palette = {
    light: {
        primary: "#c24b28",
        primaryHover: "#a83d1e",
        primaryText: "#fcfbf8",
        success: "#2f7a57",
        warning: "#b87a1e",
        error: "#bd3b32",
        menuBg: "#f7e9e3",
        menuHoverBg: "#f2ece2",
        menuText: "#9d3518",
        selectActiveBg: "#f8efea",
        selectSelectedBg: "#f4e2da",
        selectText: "#9d3518",
        tableSelectedBg: "rgba(194, 75, 40, 0.06)",
        tableSelectedHoverBg: "rgba(194, 75, 40, 0.10)",
        segmentedTrack: "#ece6dc",
        segmentedSelected: "#fcfbf8",
    },
    dark: {
        primary: "#e37854",
        primaryHover: "#ec8e6e",
        primaryText: "#17120f",
        success: "#52a67c",
        warning: "#d99b3c",
        error: "#e0645c",
        menuBg: "#2d1f19",
        menuHoverBg: "#221f1b",
        menuText: "#f3a68b",
        selectActiveBg: "#271c17",
        selectSelectedBg: "#34231b",
        selectText: "#f3a68b",
        tableSelectedBg: "rgba(227, 120, 84, 0.13)",
        tableSelectedHoverBg: "rgba(227, 120, 84, 0.19)",
        segmentedTrack: "#24201b",
        segmentedSelected: "#191714",
    },
};

export const adminLayoutStyle = {
    siderWidth: 236,
    headerHeight: 60,
    brandHeight: 64,
    menu: { borderInlineEnd: 0, padding: "16px 12px", fontSize: 14, background: "transparent" } satisfies CSSProperties,
    menuItem: { height: 42, lineHeight: "42px", marginBlock: 3, borderRadius: 10 } satisfies CSSProperties,
};

export function getAntThemeConfig(dark: boolean): ThemeConfig {
    const color = dark ? palette.dark : palette.light;

    return {
        algorithm: dark ? antdTheme.darkAlgorithm : antdTheme.defaultAlgorithm,
        cssVar: { key: dark ? "infinite-canvas-dark" : "infinite-canvas-light" },
        token: {
            colorPrimary: color.primary,
            colorInfo: color.primary,
            colorSuccess: color.success,
            colorWarning: color.warning,
            colorError: color.error,
            colorLink: color.primary,
            colorLinkHover: color.primaryHover,
            colorLinkActive: color.primary,
            borderRadius: 10,
            borderRadiusLG: 14,
            controlHeight: 40,
            controlHeightLG: 46,
            fontFamily: '"PingFang SC","Hiragino Sans GB","HarmonyOS Sans SC","SF Pro Text","Microsoft YaHei","Helvetica Neue",sans-serif',
            boxShadowSecondary: dark ? "0 20px 50px rgba(0, 0, 0, 0.52)" : "0 16px 40px rgba(42, 31, 22, 0.10)",
            ...(dark
                ? {
                      colorBgLayout: "#11100e",
                      colorBgContainer: "#191714",
                      colorBgElevated: "#221f1b",
                      colorBorder: "rgba(244, 239, 232, 0.11)",
                      colorBorderSecondary: "rgba(244, 239, 232, 0.07)",
                      colorText: "#f4efe8",
                      colorTextSecondary: "#a8a095",
                      colorTextTertiary: "#787066",
                      colorFillAlter: "#201d19",
                      colorFillQuaternary: "#24201b",
                  }
                : {
                      colorBgLayout: "#f5f1ea",
                      colorBgContainer: "#fcfbf8",
                      colorBgElevated: "#fcfbf8",
                      colorBorder: "#ddd5c8",
                      colorBorderSecondary: "#e8e1d6",
                      colorText: "#1c1917",
                      colorTextSecondary: "#665f57",
                      colorTextTertiary: "#91897f",
                      colorFillAlter: "#f2ece2",
                      colorFillQuaternary: "#ece6dc",
                  }),
        },
        components: {
            Button: {
                borderRadius: 10,
                primaryColor: color.primaryText,
                primaryShadow: "none",
                defaultShadow: "none",
                dangerShadow: "none",
            },
            Card: {
                borderRadiusLG: 14,
                boxShadowTertiary: "none",
                headerBg: "transparent",
            },
            Input: {
                borderRadius: 10,
                activeShadow: dark ? "0 0 0 2px rgba(227, 120, 84, 0.18)" : "0 0 0 2px rgba(194, 75, 40, 0.12)",
            },
            InputNumber: {
                borderRadius: 10,
                activeShadow: dark ? "0 0 0 2px rgba(227, 120, 84, 0.18)" : "0 0 0 2px rgba(194, 75, 40, 0.12)",
            },
            Modal: {
                borderRadiusLG: 16,
            },
            Drawer: {
                colorBgElevated: dark ? "#191714" : "#fcfbf8",
            },
            Menu: {
                itemBg: "transparent",
                itemActiveBg: color.menuBg,
                itemHoverBg: color.menuHoverBg,
                itemSelectedBg: color.menuBg,
                itemSelectedColor: color.menuText,
                darkItemBg: "transparent",
                darkItemHoverBg: palette.dark.menuHoverBg,
                darkItemSelectedBg: palette.dark.menuBg,
                darkItemSelectedColor: palette.dark.menuText,
            },
            Segmented: {
                trackBg: color.segmentedTrack,
                itemSelectedBg: color.segmentedSelected,
                borderRadius: 10,
                borderRadiusSM: 8,
            },
            Select: {
                borderRadius: 10,
                optionActiveBg: color.selectActiveBg,
                optionSelectedBg: color.selectSelectedBg,
                optionSelectedColor: color.selectText,
            },
            Table: {
                headerBg: dark ? "#1f1c18" : "#f3ede4",
                rowSelectedBg: color.tableSelectedBg,
                rowSelectedHoverBg: color.tableSelectedHoverBg,
                borderColor: dark ? "rgba(244, 239, 232, 0.07)" : "#e8e1d6",
            },
            Tabs: {
                inkBarColor: color.primary,
                itemSelectedColor: color.primary,
                itemHoverColor: color.primary,
            },
            Tag: {
                borderRadiusSM: 6,
            },
        },
    };
}
