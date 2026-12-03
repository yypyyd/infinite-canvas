import { Aperture, Building2, Cpu, Feather, Gem, Sparkles } from "lucide-react";

export const creativePresets = [
    {
        id: "cinematic-portrait",
        title: "电影光影人像",
        description: "强烈明暗对比与胶片颗粒，叙事感人物肖像",
        thumb: "/home-gallery/editorial-portrait.jpg",
        icon: Aperture,
        prompt: "电影级人像摄影，戏剧性冷暖侧逆光勾勒轮廓，浅景深自然散景，细腻胶片颗粒质感，真实皮肤纹理与眼神光，克制高级色调，无文字、无水印，8K 专业画质。",
    },
    {
        id: "cyber-neon",
        title: "未来赛博美学",
        description: "霓虹雨夜倒影、液态金属与科幻氛围",
        thumb: "/video-bento-cover.jpg",
        icon: Cpu,
        prompt: "赛博朋克雨夜街头，潮湿路面反射紫靛蓝与品红霓虹光晕，液态金属与半透明玻璃材质折射光线，电影宽银幕构图，强烈体积雾与氛围光影，细节锐利，无文字水印。",
    },
    {
        id: "macro-material",
        title: "微观雕塑静物",
        description: "通透玻璃、水波折射与高质感微距细节",
        thumb: "/home-gallery/editorial-mobius.jpg",
        icon: Gem,
        prompt: "微距艺术静物摄影，半透明水晶与液态金属交融的雕塑形态置于静谧暗色水波之上，柔和体积光穿透折射出细腻焦散光影，极简构图，大师级布光，无文字水印。",
    },
    {
        id: "surreal-concept",
        title: "超现实概念艺术",
        description: "梦幻云海、奇幻地貌与极具想象力的世界观",
        thumb: "/home-gallery/home-v3-23.webp",
        icon: Sparkles,
        prompt: "超现实主义概念艺术画面，悬浮于云端之上的诗意建筑与飘动光线，柔和黄昏紫金渐变天际线，恢弘空间透视与空灵光影，美术馆级视觉质感，无文字水印。",
    },
    {
        id: "architecture-space",
        title: "极简建筑空间",
        description: "自然光影切分、清水混凝土与留白美学",
        thumb: "/home-gallery/home-v3-26.webp",
        icon: Building2,
        prompt: "极简现代主义建筑摄影，几何感清水混凝土墙面被午后斜射阳光切分出利落光影层次，克制构图与大面积呼吸留白，真实材质肌理与自然影调，无人物干扰、无文字水印。",
    },
    {
        id: "eastern-poetic",
        title: "东方新中式意境",
        description: "山水云雾、宋式雅致留白与诗意柔光",
        thumb: "/home-gallery/home-v3-06.webp",
        icon: Feather,
        prompt: "现代东方诗意美学画面，烟雨薄雾中的远山与静水倒影，温润宣纸与宋式极简留白构图，柔和晨光穿透薄云，高级低饱和雅致配色，细腻艺术质感，无文字水印。",
    },
] as const;

export function findCreativePreset(id: string | null) {
    return creativePresets.find((item) => item.id === id);
}
