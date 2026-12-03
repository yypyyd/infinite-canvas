import type { CSSProperties } from "react";
import type { ThemeConfig } from "antd";
import { theme as antdTheme } from "antd";

// 紫靛蓝高定双主题：浅色洁净白 + 深色极黑底，主色 #8b5cf6 / #c084fc
const palette = {
    light: {
        primary: "#8b5cf6",
        primaryHover: "#7c3aed",
        primaryText: "#ffffff",
        success: "#10b981",
        warning: "#f59e0b",
        error: "#e11d48",
        menuBg: "#efe8ff",
        menuHoverBg: "#f5f2fc",
        menuText: "#6d28d9",
        selectActiveBg: "#f5f0fe",
        selectSelectedBg: "#ede4fd",
        selectText: "#6d28d9",
        tableSelectedBg: "rgba(139, 92, 246, 0.07)",
        tableSelectedHoverBg: "rgba(139, 92, 246, 0.11)",
        segmentedTrack: "#efedf6",
        segmentedSelected: "#ffffff",
    },
    dark: {
        primary: "#c084fc",
        primaryHover: "#d8b4fe",
        primaryText: "#18092b",
        success: "#34d399",
        warning: "#fbbf24",
        error: "#f43f5e",
        menuBg: "#241938",
        menuHoverBg: "#171722",
        menuText: "#e9d5ff",
        selectActiveBg: "#211834",
        selectSelectedBg: "#2d1f47",
        selectText: "#e9d5ff",
        tableSelectedBg: "rgba(192, 132, 252, 0.14)",
        tableSelectedHoverBg: "rgba(192, 132, 252, 0.20)",
        segmentedTrack: "#16161f",
        segmentedSelected: "#0e0e14",
    },
};

export const adminLayoutStyle = {
    siderWidth: 232,
    headerHeight: 58,
    brandHeight: 62,
    menu: { borderInlineEnd: 0, padding: "14px 10px", fontSize: 14, background: "transparent" } satisfies CSSProperties,
    menuItem: { height: 42, lineHeight: "42px", marginBlock: 3, borderRadius: 12 } satisfies CSSProperties,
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
            borderRadius: 12,
            borderRadiusLG: 16,
            controlHeight: 40,
            controlHeightLG: 46,
            fontFamily: '"SF Pro Display","SF Pro Text","PingFang SC","HarmonyOS Sans SC","Microsoft YaHei","Helvetica Neue",sans-serif',
            boxShadowSecondary: dark ? "0 24px 64px rgba(0, 0, 0, 0.65)" : "0 18px 46px rgba(24, 16, 62, 0.12)",
            ...(dark
                ? {
                      colorBgLayout: "#050507",
                      colorBgContainer: "#0e0e14",
                      colorBgElevated: "#15151e",
                      colorBorder: "rgba(255, 255, 255, 0.10)",
                      colorBorderSecondary: "rgba(255, 255, 255, 0.065)",
                      colorText: "#f8f7fc",
                      colorTextSecondary: "#9894ad",
                      colorTextTertiary: "#6e6a82",
                      colorFillAlter: "#14141d",
                      colorFillQuaternary: "#181824",
                  }
                : {
                      colorBgLayout: "#f6f6fa",
                      colorBgContainer: "#ffffff",
                      colorBgElevated: "#ffffff",
                      colorBorder: "rgba(20, 16, 40, 0.11)",
                      colorBorderSecondary: "rgba(20, 16, 40, 0.06)",
                      colorText: "#12101c",
                      colorTextSecondary: "#5c5870",
                      colorTextTertiary: "#85809c",
                      colorFillAlter: "#f2f0f8",
                      colorFillQuaternary: "#efedf6",
                  }),
        },
        components: {
            Button: {
                borderRadius: 12,
                primaryColor: color.primaryText,
                primaryShadow: "none",
                defaultShadow: "none",
                dangerShadow: "none",
            },
            Card: {
                borderRadiusLG: 16,
                boxShadowTertiary: "none",
                headerBg: "transparent",
            },
            Input: {
                borderRadius: 12,
                activeShadow: dark ? "0 0 0 2px rgba(192, 132, 252, 0.22)" : "0 0 0 2px rgba(139, 92, 246, 0.14)",
            },
            InputNumber: {
                borderRadius: 12,
                activeShadow: dark ? "0 0 0 2px rgba(192, 132, 252, 0.22)" : "0 0 0 2px rgba(139, 92, 246, 0.14)",
            },
            Modal: {
                borderRadiusLG: 20,
            },
            Drawer: {
                colorBgElevated: dark ? "#0e0e14" : "#ffffff",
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
                borderRadius: 12,
                borderRadiusSM: 10,
            },
            Select: {
                borderRadius: 12,
                optionActiveBg: color.selectActiveBg,
                optionSelectedBg: color.selectSelectedBg,
                optionSelectedColor: color.selectText,
            },
            Table: {
                headerBg: dark ? "#13131c" : "#f4f2fa",
                rowSelectedBg: color.tableSelectedBg,
                rowSelectedHoverBg: color.tableSelectedHoverBg,
                borderColor: dark ? "rgba(255, 255, 255, 0.065)" : "rgba(20, 16, 40, 0.06)",
            },
            Tabs: {
                inkBarColor: color.primary,
                itemSelectedColor: color.primary,
                itemHoverColor: color.primary,
            },
            Tag: {
                borderRadiusSM: 8,
            },
        },
    };
}
