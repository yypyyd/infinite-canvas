"use client";

import { ArrowUpRight, Play, Sparkles, Wand2 } from "lucide-react";
import Link from "next/link";
import NextImage from "next/image";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { App } from "antd";

import { PromptDetailDialog } from "@/components/prompts/prompt-detail-dialog";
import { creativePresets } from "@/constant/creative-presets";
import { useCopyText } from "@/hooks/use-copy-text";
import { fetchPrompts, type Prompt } from "@/services/api/prompts";
import { useAssetStore } from "@/stores/use-asset-store";
import { useUserStore } from "@/stores/use-user-store";

// 精选 15 张非电商高定艺术展墙（5 列 × 3 行，首行均为高定人像/建筑/紫夜/宝石/艺术丝绸，与主视觉无缝衔接不重复）
const media = [
    "/home-gallery/editorial-portrait.jpg",
    "/home-gallery/home-v3-06.webp",
    "/home-gallery/home-v3-15.webp",
    "/home-gallery/home-v3-26.webp",
    "/home-gallery/home-v3-18.webp",
    "/home-gallery/editorial-mobius.jpg",
    "/home-gallery/home-v3-23.webp",
    "/home-gallery/home-v3-16.webp",
    "/home-gallery/home-v3-08.webp",
    "/home-gallery/home-v3-17.webp",
    "/home-gallery/home-v3-21.webp",
    "/home-gallery/home-v3-01.webp",
    "/home-gallery/home-v3-09.webp",
    "/home-gallery/home-v3-11.webp",
    "/home-gallery/home-v3-05.webp",
];

// 长度 7 与 2/3/4/5 列均互质，确保多列瀑布流自然高低错落
const masonryRatios = ["aspect-[3/4]", "aspect-[4/3]", "aspect-[4/5]", "aspect-square", "aspect-[2/3]", "aspect-[5/4]", "aspect-[3/5]"];

const heroQuickPrompts = [
    { label: "霓虹雨夜跑车", prompt: "赛博朋克雨夜东京街头，潮湿反光路面与霓虹紫蓝倒影，低机位跟踪流线型超跑疾驰，电影宽银幕光影，8K 写实" },
    { label: "清水混凝土建筑", prompt: "极简主义清水混凝土建筑空间，午后金色斜射光线在墙面切分出利落几何光影，安藤忠雄风格，静谧呼吸感" },
    { label: "紫夜星空湖泊", prompt: "深邃紫靛蓝银河星空倒映在静谧镜面湖泊之上，远山微光薄雾与萤火点缀，广角电影级史诗风景" },
] as const;

type FeedTab = "gallery" | "presets" | "prompts";
type ComposerMode = "image" | "video";

export default function IndexPage() {
    const router = useRouter();
    const { message } = App.useApp();
    const copyText = useCopyText();
    const user = useUserStore((state) => state.user);
    const addAsset = useAssetStore((state) => state.addAsset);
    const canSaveAsset = Boolean(user && user.role !== "guest");
    const [feedTab, setFeedTab] = useState<FeedTab>("gallery");
    const [composerMode, setComposerMode] = useState<ComposerMode>("image");
    const [draftPrompt, setDraftPrompt] = useState("");
    const [promptShowcase, setPromptShowcase] = useState<Prompt[]>([]);
    const [selectedPrompt, setSelectedPrompt] = useState<Prompt | null>(null);

    useEffect(() => {
        void fetchPrompts({ pageSize: 12 })
            .then((data) => setPromptShowcase(data.items))
            .catch((error) => message.error(error instanceof Error ? error.message : "获取灵感案例失败"));
    }, [message]);

    const launchCreate = (customPrompt?: string) => {
        const text = (customPrompt ?? draftPrompt).trim();
        const target = composerMode === "video" ? "/video" : "/image";
        router.push(text ? `${target}?prompt=${encodeURIComponent(text)}` : target);
    };

    return (
        <main className="thin-scrollbar relative h-full overflow-y-auto bg-background text-foreground">
            <div className="mx-auto w-full max-w-[1480px] px-4 pb-16 pt-4 sm:px-6 lg:px-8 lg:pt-6">
                {/* 方案 C 旗舰级非对称视觉 Bento 工坊 */}
                <section className="grid grid-cols-1 gap-3.5 lg:h-[520px] lg:grid-cols-12 xl:h-[548px]">
                    {/* 左侧 58%：虹彩无限液态玻璃雕塑主视觉 + 嵌入式毛玻璃创作舱 */}
                    <div className="relative flex min-h-[400px] flex-col justify-between overflow-hidden rounded-[24px] border border-black/10 bg-[#06070d] p-6 shadow-[0_28px_70px_-28px_rgba(24,16,62,0.38)] sm:p-9 lg:col-span-7 lg:min-h-0 xl:p-11 dark:border-white/[0.09] dark:shadow-none">
                        <NextImage src="/hero-bento-sculpture.jpg" alt="幻图虹彩无限玻璃雕塑主视觉" fill priority sizes="(max-width: 1024px) 100vw, 58vw" className="object-cover object-right" />
                        <div aria-hidden className="pointer-events-none absolute inset-0 bg-[radial-gradient(ellipse_50%_46%_at_24%_46%,rgba(139,92,246,0.22),transparent_72%)]" />
                        <div aria-hidden className="pointer-events-none absolute inset-0 bg-gradient-to-r from-[#06070d]/88 via-[#06070d]/35 to-transparent" />
                        <div aria-hidden className="pointer-events-none absolute inset-x-0 bottom-0 h-32 bg-gradient-to-t from-[#06070d]/90 to-transparent" />

                        <div className="relative z-10 flex items-center">
                            <span className="inline-flex items-center gap-1.5 rounded-full border border-white/12 bg-white/[0.06] px-3 py-1 text-[11px] font-medium text-white/80 backdrop-blur-md">
                                <Sparkles className="size-3 text-[#c084fc]" />
                                <span>AI 生图 · 可灵视频 · 节点式无限画布</span>
                            </span>
                        </div>

                        <div className="relative z-10 my-auto max-w-[430px] py-3">
                            <h1 className="text-4xl font-extrabold leading-[1.1] tracking-[-0.04em] text-white drop-shadow-[0_8px_36px_rgba(139,92,246,0.36)] sm:text-5xl xl:text-[58px]">
                                一句灵感，
                                <br />
                                多维创作
                            </h1>
                            <p className="mt-4 text-sm leading-6 text-white/65">文字、图片与视频在无限画布自由流转，打开即刻开启创作。</p>
                        </div>

                        <div className="relative z-10 flex w-full max-w-[548px] flex-col gap-2.5">
                            <div className="flex items-center gap-2 rounded-2xl border border-white/15 bg-[#101018]/88 p-1.5 pl-4 shadow-[0_24px_60px_-14px_rgba(0,0,0,0.88),inset_0_1px_0_rgba(255,255,255,0.12)] backdrop-blur-xl transition focus-within:border-[#c084fc]/60 focus-within:shadow-[0_24px_60px_-14px_rgba(139,92,246,0.35),inset_0_1px_0_rgba(255,255,255,0.16)]">
                                <input
                                    type="text"
                                    value={draftPrompt}
                                    onChange={(event) => setDraftPrompt(event.target.value)}
                                    onKeyDown={(event) => {
                                        if (event.key === "Enter" && !event.nativeEvent.isComposing) launchCreate();
                                    }}
                                    placeholder={composerMode === "video" ? "描述你想生成的镜头运动与画面..." : "描述你想生成的画面或视频..."}
                                    className="h-10 min-w-0 flex-1 bg-transparent text-sm text-white placeholder:text-white/45 outline-none"
                                />
                                <div className="hidden shrink-0 items-center rounded-xl border border-white/10 bg-black/40 p-0.5 sm:inline-flex">
                                    {(
                                        [
                                            { key: "image", label: "图像" },
                                            { key: "video", label: "视频" },
                                        ] as const
                                    ).map((mode) => {
                                        const active = composerMode === mode.key;
                                        return (
                                            <button key={mode.key} type="button" onClick={() => setComposerMode(mode.key)} className={`h-8 cursor-pointer rounded-lg px-3 transition ${active ? "bg-white/16" : "hover:bg-white/6"}`}>
                                                <span className={`text-xs font-medium leading-none ${active ? "text-white" : "text-white/55"}`}>{mode.label}</span>
                                            </button>
                                        );
                                    })}
                                </div>
                                <button type="button" onClick={() => launchCreate()} className="studio-gradient-btn inline-flex h-10 shrink-0 cursor-pointer items-center justify-center rounded-xl px-5 transition">
                                    <span className="text-xs font-semibold leading-none text-white">立即生成</span>
                                </button>
                            </div>

                            <div className="hidden flex-wrap items-center gap-1.5 sm:flex">
                                <span className="mr-0.5 text-[11px] text-white/40">试试：</span>
                                {heroQuickPrompts.map((item) => (
                                    <button
                                        key={item.label}
                                        type="button"
                                        onClick={() => setDraftPrompt(item.prompt)}
                                        className="inline-flex h-6 cursor-pointer items-center rounded-full border border-white/10 bg-white/[0.04] px-2.5 text-white/65 backdrop-blur-md transition hover:border-[#c084fc]/50 hover:bg-white/[0.1] hover:text-white"
                                    >
                                        <span className="text-[11px] leading-none">{item.label}</span>
                                    </button>
                                ))}
                            </div>
                        </div>
                    </div>

                    {/* 右侧 42%：视频大片卡 + 无限画布节点卡 + 灵感提示词扇形卡 */}
                    <div className="grid grid-rows-2 gap-3.5 lg:col-span-5">
                        {/* 右上：AI 视频 · 可灵 Kling 电影卡 */}
                        <Link
                            href="/video"
                            prefetch={false}
                            className="group relative flex min-h-[215px] flex-col justify-end overflow-hidden rounded-[24px] border border-black/10 bg-[#0b0b12] p-5 !text-white shadow-[0_20px_54px_-26px_rgba(24,16,62,0.34)] transition hover:border-primary/50 lg:min-h-0 dark:border-white/[0.09] dark:shadow-none"
                        >
                            <NextImage src="/video-bento-cover.jpg" alt="AI 视频 · 可灵 Kling" fill priority sizes="(max-width: 1024px) 100vw, 40vw" className="object-cover transition duration-700 group-hover:scale-[1.06]" />
                            <div className="absolute inset-0 bg-gradient-to-t from-black/85 via-black/22 to-black/12" />

                            <span className="absolute left-1/2 top-1/2 flex size-13 -translate-x-1/2 -translate-y-1/2 items-center justify-center rounded-full border border-white/30 bg-white/16 shadow-[0_12px_32px_rgba(0,0,0,0.45)] backdrop-blur-md transition duration-300 group-hover:scale-110 group-hover:border-primary group-hover:bg-primary/90">
                                <Play className="ml-0.5 size-5 fill-white text-white" />
                            </span>

                            <div className="relative z-10 flex items-end justify-between gap-3 text-white">
                                <div>
                                    <div className="text-base font-bold tracking-[-0.02em] sm:text-lg">AI 视频 · 可灵 Kling</div>
                                    <div className="mt-0.5 text-xs text-white/70">电影级运镜生成</div>
                                </div>
                                <ArrowUpRight className="size-4 text-white/65 transition duration-300 group-hover:translate-x-0.5 group-hover:-translate-y-0.5 group-hover:text-white" />
                            </div>
                        </Link>

                        {/* 右下：双主题高定瓷白/曜石玻璃卡（无限画布 + 灵感提示词） */}
                        <div className="grid grid-cols-2 gap-3.5">
                            {/* 无限画布：等比微缩节点连线预览 + 氛围紫光 */}
                            <Link
                                href="/canvas"
                                prefetch={false}
                                className="group relative flex min-h-[215px] flex-col justify-end overflow-hidden rounded-[24px] border border-border/90 bg-gradient-to-br from-white via-[#faf9ff] to-[#f1ebff] p-5 !text-foreground shadow-[0_16px_42px_-24px_rgba(24,16,62,0.16)] transition hover:border-primary/50 lg:min-h-0 dark:border-white/[0.09] dark:from-[#0f0f18] dark:via-[#0b0b13] dark:to-[#110e1c] dark:!text-white dark:shadow-none"
                            >
                                <div
                                    aria-hidden
                                    className="pointer-events-none absolute inset-0 opacity-50 dark:opacity-55"
                                    style={{
                                        backgroundImage: "radial-gradient(circle, currentColor 1px, transparent 1px)",
                                        backgroundSize: "16px 16px",
                                        color: "var(--border-strong)",
                                    }}
                                />
                                <div
                                    aria-hidden
                                    className="pointer-events-none absolute inset-0 bg-[radial-gradient(ellipse_78%_68%_at_50%_42%,rgba(139,92,246,0.16),transparent_72%)] dark:bg-[radial-gradient(ellipse_78%_68%_at_50%_42%,rgba(139,92,246,0.24),transparent_72%)]"
                                />

                                <div aria-hidden className="pointer-events-none absolute inset-x-3.5 bottom-14 top-3 flex items-center justify-center">
                                    <div className="relative aspect-[260/144] max-h-full w-full max-w-[260px]">
                                        <svg viewBox="0 0 260 144" className="absolute inset-0 size-full overflow-visible" fill="none">
                                            <path d="M78 70.5 C 128 70.5, 134 36, 187 36" stroke="#8b5cf6" strokeWidth="1.85" strokeOpacity="0.92" />
                                            <path d="M78 70.5 C 128 70.5, 134 108, 187 108" stroke="#a78bfa" strokeWidth="1.85" strokeOpacity="0.88" />
                                            <circle cx="78" cy="70.5" r="3.5" fill="#c084fc" />
                                            <circle cx="187" cy="36" r="3" fill="#8b5cf6" />
                                            <circle cx="187" cy="108" r="3" fill="#a78bfa" />
                                        </svg>
                                        <div className="absolute left-[2%] top-[24%] h-[50%] w-[28%] overflow-hidden rounded-xl border border-[#a78bfa]/80 bg-black/50 shadow-[0_8px_24px_rgba(139,92,246,0.38)] transition duration-500 group-hover:scale-105">
                                            <img src="/home-gallery/editorial-mobius.jpg" alt="" className="size-full object-cover" />
                                        </div>
                                        <div className="absolute right-[2%] top-[4%] h-[42%] w-[26%] overflow-hidden rounded-xl border border-black/10 bg-black/50 shadow-md transition duration-500 group-hover:-translate-y-0.5 dark:border-white/20">
                                            <img src="/home-gallery/editorial-portrait.jpg" alt="" className="size-full object-cover" />
                                        </div>
                                        <div className="absolute bottom-[4%] right-[2%] h-[42%] w-[26%] overflow-hidden rounded-xl border border-black/10 bg-black/50 shadow-md transition duration-500 group-hover:translate-y-0.5 dark:border-white/20">
                                            <img src="/home-gallery/home-v3-23.webp" alt="" className="size-full object-cover" />
                                        </div>
                                    </div>
                                </div>

                                <div className="relative z-10 flex items-end justify-between gap-2">
                                    <div>
                                        <div className="text-[15px] font-bold tracking-[-0.02em]">无限画布</div>
                                        <div className="mt-0.5 text-[11px] opacity-60">多节点可视化工作流</div>
                                    </div>
                                    <ArrowUpRight className="size-4 opacity-55 transition duration-300 group-hover:translate-x-0.5 group-hover:-translate-y-0.5 group-hover:opacity-100" />
                                </div>
                            </Link>

                            {/* 灵感提示词：画廊聚光灯 + 三卡扇形高定视觉 */}
                            <Link
                                href="/prompts"
                                prefetch={false}
                                className="group relative flex min-h-[215px] flex-col justify-end overflow-hidden rounded-[24px] border border-border/90 bg-gradient-to-br from-white via-[#faf9ff] to-[#f4edff] p-5 !text-foreground shadow-[0_16px_42px_-24px_rgba(24,16,62,0.16)] transition hover:border-primary/50 lg:min-h-0 dark:border-white/[0.09] dark:from-[#0f0f18] dark:via-[#0b0b13] dark:to-[#130e1e] dark:!text-white dark:shadow-none"
                            >
                                <div
                                    aria-hidden
                                    className="pointer-events-none absolute inset-0 bg-[radial-gradient(ellipse_75%_65%_at_50%_42%,rgba(192,132,252,0.18),transparent_72%)] dark:bg-[radial-gradient(ellipse_75%_65%_at_50%_42%,rgba(192,132,252,0.22),transparent_72%)]"
                                />

                                <div aria-hidden className="pointer-events-none absolute inset-x-0 bottom-14 top-3 flex items-center justify-center">
                                    <div className="relative h-28 w-20 -translate-x-4 translate-y-1.5 -rotate-12 overflow-hidden rounded-xl border border-black/10 shadow-xl transition duration-500 group-hover:-translate-x-6 group-hover:-rotate-[15deg] xl:h-30 xl:w-22 dark:border-white/15">
                                        <img src="/home-gallery/home-v3-09.webp" alt="" className="size-full object-cover" />
                                    </div>
                                    <div className="relative z-10 -mx-8 h-32 w-24 overflow-hidden rounded-xl border border-black/15 shadow-[0_18px_38px_rgba(0,0,0,0.45)] transition duration-500 group-hover:scale-105 xl:h-34 xl:w-26 dark:border-white/25 dark:shadow-[0_18px_38px_rgba(0,0,0,0.85)]">
                                        <img src="/home-gallery/editorial-portrait.jpg" alt="" className="size-full object-cover" />
                                    </div>
                                    <div className="relative h-28 w-20 translate-x-4 translate-y-1.5 rotate-12 overflow-hidden rounded-xl border border-black/10 shadow-xl transition duration-500 group-hover:translate-x-6 group-hover:rotate-[15deg] xl:h-30 xl:w-22 dark:border-white/15">
                                        <img src="/home-gallery/home-v3-23.webp" alt="" className="size-full object-cover" />
                                    </div>
                                </div>

                                <div className="relative z-10 flex items-end justify-between gap-2">
                                    <div>
                                        <div className="text-[15px] font-bold tracking-[-0.02em]">灵感提示词</div>
                                        <div className="mt-0.5 text-[11px] opacity-60">高定风格与镜头配方</div>
                                    </div>
                                    <ArrowUpRight className="size-4 opacity-55 transition duration-300 group-hover:translate-x-0.5 group-hover:-translate-y-0.5 group-hover:opacity-100" />
                                </div>
                            </Link>
                        </div>
                    </div>
                </section>

                {/* 下半区：精选作品展墙（5 列非电商博物馆级艺术瀑布流） */}
                <section className="mt-9">
                    <div className="flex flex-wrap items-center justify-between gap-4 border-b border-border/60 pb-3">
                        <div className="flex items-center gap-6">
                            {(
                                [
                                    { key: "gallery", label: "精选作品展墙" },
                                    { key: "presets", label: "风格预设" },
                                    { key: "prompts", label: "热门灵感" },
                                ] as const
                            ).map((tab) => {
                                const active = feedTab === tab.key;
                                return (
                                    <button key={tab.key} type="button" onClick={() => setFeedTab(tab.key)} className="relative -mb-[13px] cursor-pointer bg-transparent pb-3 transition">
                                        <span className={`text-sm font-semibold ${active ? "text-foreground" : "text-muted-foreground hover:text-foreground"}`}>{tab.label}</span>
                                        {active ? <span className="absolute inset-x-0 bottom-0 h-[2px] rounded-full bg-primary" /> : null}
                                    </button>
                                );
                            })}
                        </div>
                        <div className="flex items-center gap-5 text-xs font-medium">
                            <Link href="/prompts" prefetch={false} className="inline-flex items-center gap-1 !text-muted-foreground transition hover:!text-foreground">
                                <span>浏览全部灵感</span>
                                <ArrowUpRight className="size-3.5" />
                            </Link>
                            <Link href="/api-docs" prefetch={false} className="inline-flex items-center gap-1 !text-muted-foreground transition hover:!text-foreground">
                                <span>模型广场</span>
                                <ArrowUpRight className="size-3.5" />
                            </Link>
                        </div>
                    </div>

                    <div className="mt-4">
                        {feedTab === "gallery" ? (
                            <div className="columns-2 gap-3.5 sm:columns-3 lg:columns-4 xl:columns-5">
                                {media.map((src, index) => {
                                    const preset = creativePresets[index % creativePresets.length];
                                    return (
                                        <Link
                                            key={src}
                                            href={`/image?preset=${preset.id}`}
                                            prefetch={false}
                                            className="group relative mb-3.5 block break-inside-avoid overflow-hidden rounded-2xl bg-surface-2 !text-white transition duration-300 hover:shadow-[var(--shadow-gallery)]"
                                        >
                                            <div className={`relative w-full ${masonryRatios[index % masonryRatios.length]}`}>
                                                <NextImage
                                                    src={src}
                                                    alt={`AI 视觉作品 ${index + 1}`}
                                                    fill
                                                    loading={index < 10 ? "eager" : "lazy"}
                                                    sizes="(max-width: 640px) 50vw, (max-width: 1024px) 33vw, (max-width: 1536px) 20vw, 18vw"
                                                    className="object-cover transition duration-700 group-hover:scale-[1.05]"
                                                />
                                            </div>
                                            <div className="pointer-events-none absolute inset-0 bg-gradient-to-t from-black/80 via-black/10 to-transparent opacity-0 transition duration-300 group-hover:opacity-100" />
                                            <div className="absolute inset-x-0 bottom-0 flex translate-y-2 items-center justify-between gap-2 p-3 text-white opacity-0 transition duration-300 group-hover:translate-y-0 group-hover:opacity-100">
                                                <span className="inline-flex items-center gap-1.5 rounded-full border border-white/15 bg-black/60 px-3 py-1.5 text-xs font-medium backdrop-blur-md">
                                                    <Wand2 className="size-3" />
                                                    使用同款创作
                                                </span>
                                                <span className="grid size-7 place-items-center rounded-full bg-white text-black">
                                                    <ArrowUpRight className="size-3.5" />
                                                </span>
                                            </div>
                                        </Link>
                                    );
                                })}
                            </div>
                        ) : null}

                        {feedTab === "presets" ? (
                            <div className="grid gap-3.5 sm:grid-cols-2 lg:grid-cols-3">
                                {creativePresets.map((preset, index) => {
                                    const Icon = preset.icon;
                                    return (
                                        <Link
                                            key={preset.id}
                                            href={`/image?preset=${preset.id}`}
                                            prefetch={false}
                                            className="group relative aspect-[4/3] overflow-hidden rounded-2xl bg-surface-2 !text-white transition duration-300 hover:-translate-y-0.5 hover:shadow-[var(--shadow-gallery)]"
                                        >
                                            <NextImage src={preset.thumb} alt={preset.title} fill sizes="(max-width: 640px) 100vw, (max-width: 1280px) 50vw, 33vw" className="object-cover transition duration-700 group-hover:scale-[1.06]" />
                                            <div className="absolute inset-0 bg-gradient-to-t from-black/90 via-black/30 to-transparent" />
                                            <div className="absolute left-3.5 top-3.5 inline-flex items-center gap-1.5 rounded-full bg-black/50 px-2.5 py-1 text-[11px] font-medium text-white/90 backdrop-blur-md">
                                                <Icon className="size-3 text-[#c084fc]" />
                                                <span>0{index + 1}</span>
                                            </div>
                                            <div className="absolute inset-x-0 bottom-0 p-4 text-white">
                                                <h3 className="text-base font-semibold">{preset.title}</h3>
                                                <p className="mt-1 line-clamp-2 text-xs leading-5 text-white/75">{preset.description}</p>
                                            </div>
                                        </Link>
                                    );
                                })}
                            </div>
                        ) : null}

                        {feedTab === "prompts" ? (
                            <div className="grid grid-cols-2 gap-3.5 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5">
                                {promptShowcase.map((item) => (
                                    <article
                                        key={item.id}
                                        role="button"
                                        tabIndex={0}
                                        onClick={() => setSelectedPrompt(item)}
                                        onKeyDown={(event) => {
                                            if (event.key === "Enter" || event.key === " ") {
                                                event.preventDefault();
                                                setSelectedPrompt(item);
                                            }
                                        }}
                                        className="group relative aspect-[4/5] cursor-pointer overflow-hidden rounded-2xl border border-border/60 bg-surface-2 text-left transition duration-300 hover:-translate-y-0.5 hover:border-primary/45 hover:shadow-[var(--shadow-gallery)]"
                                    >
                                        <img src={item.coverUrl} alt={item.title} loading="lazy" decoding="async" className="size-full object-cover transition duration-700 group-hover:scale-[1.05]" />
                                        <div className="pointer-events-none absolute inset-0 bg-gradient-to-t from-black/88 via-black/25 to-transparent" />
                                        {item.tags[0] ? (
                                            <span className="pointer-events-none absolute left-3 top-3 max-w-[70%] truncate rounded-full border border-white/15 bg-black/45 px-2.5 py-1 text-[10px] font-medium text-white/90 backdrop-blur-md">
                                                {item.tags[0]}
                                            </span>
                                        ) : null}
                                        <div className="pointer-events-none absolute inset-x-0 bottom-0 p-3.5 text-white">
                                            <h3 className="line-clamp-1 text-sm font-semibold text-white">{item.title}</h3>
                                            <p className="mt-1 line-clamp-2 text-xs leading-5 text-white/75">{item.prompt}</p>
                                        </div>
                                    </article>
                                ))}
                            </div>
                        ) : null}
                    </div>
                </section>
            </div>

            <PromptDetailDialog
                prompt={selectedPrompt}
                onClose={() => setSelectedPrompt(null)}
                onCopy={(prompt) => copyText(prompt, "提示词已复制")}
                onSaveAsset={
                    canSaveAsset
                        ? (item) => {
                              addAsset({
                                  kind: "text",
                                  title: item.title,
                                  coverUrl: item.coverUrl,
                                  tags: item.tags,
                                  source: item.category,
                                  data: { content: item.prompt },
                                  metadata: { source: "home-showcase", promptId: item.id, githubUrl: item.githubUrl },
                              });
                              message.success("已加入我的素材");
                          }
                        : undefined
                }
            />
        </main>
    );
}
