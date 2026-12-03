"use client";

import { ArrowRight, ArrowUpRight, Film, ImagePlus, Layers3, Sparkles, Wand2 } from "lucide-react";
import { motion, useReducedMotion } from "motion/react";
import Link from "next/link";
import NextImage from "next/image";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { App } from "antd";

import { PromptDetailDialog } from "@/components/prompts/prompt-detail-dialog";
import { commercePresets } from "@/constant/commerce-presets";
import { useCopyText } from "@/hooks/use-copy-text";
import { fetchPrompts, type Prompt } from "@/services/api/prompts";
import { useAssetStore } from "@/stores/use-asset-store";
import { useUserStore } from "@/stores/use-user-store";

const media = Array.from({ length: 27 }, (_, index) => `/home-gallery/home-v3-${String(index + 1).padStart(2, "0")}.webp`);
// 长度 7 与 2/3/4/5/6 列均互质，避免多列首行撞成齐平网格
const masonryRatios = ["aspect-[3/4]", "aspect-[4/3]", "aspect-[4/5]", "aspect-square", "aspect-[2/3]", "aspect-[5/4]", "aspect-[3/5]"];

const heroBackdropMedia = ["/home-gallery/home-v3-02.webp", "/home-gallery/home-v3-04.webp", "/home-gallery/home-v3-05.webp"];

const quickIdeas = [
    { label: "赛博雨夜人像", prompt: "赛博霓虹雨夜，银发少女手持透明雨伞回眸，电影级景深光影，8k 摄影质感" },
    { label: "高奢香水棚拍", prompt: "极简奢华香水瓶置于水波大理石台面，清晨斜射柔光，商业棚拍微距" },
    { label: "云端空中书店", prompt: "宫崎骏风格云端空中书店，温暖夕阳与飘浮花瓣，细腻手绘质感" },
    { label: "侘寂阳光客厅", prompt: "奶油侘寂风客厅软装，自然亚麻质感与午后百叶窗投影，建筑摄影" },
];

const studioPortals = [
    {
        href: "/image",
        badge: "GPT Image 2",
        title: "AI 生图",
        desc: "一句话免费出图、参考图精修与电商棚拍",
        cover: "/home-gallery/home-v3-04.webp",
        icon: ImagePlus,
    },
    {
        href: "/video",
        badge: "可灵 Kling",
        title: "AI 视频",
        desc: "电影级运镜、首尾帧控制与商业短视频",
        cover: "/home-gallery/home-v3-01.webp",
        icon: Film,
    },
    {
        href: "/canvas",
        badge: "节点工坊",
        title: "无限画布",
        desc: "多图串联、提示词分叉比稿与批量交付",
        cover: "/home-gallery/home-v3-06.webp",
        icon: Layers3,
    },
];

type FeedTab = "gallery" | "presets" | "prompts";
type ComposerMode = "image" | "video" | "canvas";

export default function IndexPage() {
    const router = useRouter();
    const { message } = App.useApp();
    const copyText = useCopyText();
    const user = useUserStore((state) => state.user);
    const addAsset = useAssetStore((state) => state.addAsset);
    const canSaveAsset = Boolean(user && user.role !== "guest");
    const reducedMotion = useReducedMotion();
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
        if (composerMode === "canvas") {
            router.push("/canvas");
            return;
        }
        const target = composerMode === "video" ? "/video" : "/image";
        router.push(text ? `${target}?prompt=${encodeURIComponent(text)}` : target);
    };

    return (
        <main className="thin-scrollbar relative h-full overflow-y-auto bg-background text-foreground">
            <div className="w-full px-4 pb-16 pt-4 sm:px-6 lg:px-7 lg:pt-5">
                {/* 电影感全幅氛围首屏 + 居中创作舱 */}
                <section className="relative overflow-hidden rounded-[24px] border border-border/70 bg-card">
                    <div aria-hidden className="pointer-events-none absolute inset-0 grid grid-cols-3 gap-0 opacity-20 saturate-125 dark:opacity-35">
                        {heroBackdropMedia.map((src) => (
                            <div key={src} className="relative size-full">
                                <NextImage src={src} alt="" fill priority sizes="33vw" className="object-cover scale-105" />
                            </div>
                        ))}
                    </div>
                    <div
                        aria-hidden
                        className="pointer-events-none absolute inset-0 bg-[radial-gradient(ellipse_70%_80%_at_50%_15%,rgba(139,92,246,0.16),transparent_65%),linear-gradient(180deg,rgba(246,246,250,0.82)_0%,rgba(246,246,250,0.92)_62%,rgba(246,246,250,0.98)_100%)] dark:bg-[radial-gradient(ellipse_70%_80%_at_50%_15%,rgba(139,92,246,0.28),transparent_65%),linear-gradient(180deg,rgba(7,7,12,0.52)_0%,rgba(7,7,12,0.84)_62%,rgba(7,7,12,0.97)_100%)]"
                    />

                    <div className="relative mx-auto flex max-w-3xl flex-col items-center px-5 py-11 text-center sm:px-8 sm:py-14 lg:py-16">
                        <motion.div initial={reducedMotion ? false : { opacity: 0, y: 8 }} animate={{ opacity: 1, y: 0 }} transition={{ duration: 0.35 }} className="flex flex-col items-center">
                            <p className="inline-flex items-center gap-2 font-mono text-[11px] font-medium uppercase tracking-[0.2em] text-primary">
                                <Sparkles className="size-3.5" />
                                <span>GPT Image 2 · 可灵 Kling · 无限画布</span>
                            </p>
                            <h1 className="mt-3.5 text-3xl font-bold leading-[1.1] tracking-[-0.04em] text-foreground sm:text-5xl lg:text-[52px]">
                                免费 AI 生图，
                                <span className="bg-gradient-to-r from-[#8b5cf6] via-[#c084fc] to-[#6366f1] bg-clip-text text-transparent">一句话成画</span>
                            </h1>
                            <p className="mt-3 max-w-lg text-sm leading-6 text-muted-foreground sm:text-[15px]">文生图、参考图精修、电影级短视频与节点式无限画布，打开浏览器即刻创作。</p>
                        </motion.div>

                        {/* 居中主创作舱 */}
                        <div className="studio-glass mt-7 w-full max-w-[740px] rounded-[22px] p-2 text-left transition focus-within:ring-1 focus-within:ring-primary/50">
                            <input
                                type="text"
                                value={draftPrompt}
                                onChange={(event) => setDraftPrompt(event.target.value)}
                                onKeyDown={(event) => {
                                    if (event.key === "Enter" && !event.nativeEvent.isComposing) launchCreate();
                                }}
                                placeholder={composerMode === "video" ? "描述镜头运动与主体动作，回车进入 AI 视频..." : composerMode === "canvas" ? "回车直接进入无限画布节点工作区..." : "描述你脑海中的画面、光影、材质与构图，回车免费生图..."}
                                className="h-12 w-full bg-transparent px-3.5 text-[15px] text-foreground placeholder:text-muted-foreground/75 outline-none"
                            />
                            <div className="flex flex-wrap items-center justify-between gap-2 border-t border-border/50 px-1.5 pb-0.5 pt-2">
                                <div className="flex items-center gap-1">
                                    {(
                                        [
                                            { key: "image", label: "AI 生图" },
                                            { key: "video", label: "AI 视频" },
                                            { key: "canvas", label: "无限画布" },
                                        ] as const
                                    ).map((mode) => {
                                        const active = composerMode === mode.key;
                                        return (
                                            <button key={mode.key} type="button" onClick={() => setComposerMode(mode.key)} className={`h-8 cursor-pointer rounded-full px-3.5 transition ${active ? "bg-foreground" : "hover:bg-muted/80"}`}>
                                                <span className={`text-xs font-semibold leading-none ${active ? "text-background" : "text-muted-foreground"}`}>{mode.label}</span>
                                            </button>
                                        );
                                    })}
                                </div>
                                <button type="button" onClick={() => launchCreate()} className="studio-gradient-btn inline-flex h-9 shrink-0 cursor-pointer items-center gap-1.5 rounded-full px-5 transition">
                                    <span className="text-xs font-semibold leading-none text-white">{composerMode === "canvas" ? "进入画布" : "开始创作"}</span>
                                    <ArrowRight className="size-3.5 text-white" />
                                </button>
                            </div>
                        </div>

                        {/* 极简短词灵感 */}
                        <div className="mt-4 flex flex-wrap items-center justify-center gap-x-5 gap-y-1.5">
                            {quickIdeas.map((idea) => (
                                <button key={idea.label} type="button" onClick={() => setDraftPrompt(idea.prompt)} className="cursor-pointer bg-transparent p-0 text-muted-foreground transition hover:text-primary">
                                    <span className="text-xs font-medium leading-none">{idea.label}</span>
                                </button>
                            ))}
                        </div>
                    </div>
                </section>

                {/* 3 张全出血视觉大片功能入口 */}
                <section className="mt-4 grid grid-cols-1 gap-3.5 md:grid-cols-3">
                    {studioPortals.map((portal) => {
                        const Icon = portal.icon;
                        return (
                            <Link key={portal.href} href={portal.href} prefetch={false} className="group relative flex h-[136px] overflow-hidden rounded-[20px] bg-surface-2 sm:h-[148px]">
                                <NextImage src={portal.cover} alt={portal.title} fill sizes="(max-width: 768px) 100vw, 33vw" className="object-cover transition duration-700 group-hover:scale-[1.06]" />
                                <div className="absolute inset-0 bg-gradient-to-r from-[#07070d]/92 via-[#07070d]/68 to-[#07070d]/15 transition duration-300 group-hover:via-[#07070d]/55" />
                                <div className="relative flex flex-1 flex-col justify-between p-5 text-white">
                                    <div className="flex items-center gap-2 font-mono text-[11px] font-medium tracking-wider text-[#d8b4fe]">
                                        <Icon className="size-3.5" />
                                        <span>{portal.badge}</span>
                                    </div>
                                    <div>
                                        <div className="flex items-center gap-1.5 text-lg font-bold tracking-[-0.02em] text-white">
                                            <span>{portal.title}</span>
                                            <ArrowUpRight className="size-4 opacity-60 transition duration-300 group-hover:translate-x-0.5 group-hover:-translate-y-0.5 group-hover:text-[#c084fc] group-hover:opacity-100" />
                                        </div>
                                        <p className="mt-0.5 line-clamp-1 text-xs text-white/70">{portal.desc}</p>
                                    </div>
                                </div>
                            </Link>
                        );
                    })}
                </section>

                {/* 全宽错落灵感展墙 */}
                <section className="mt-8">
                    <div className="flex flex-wrap items-center justify-between gap-4 border-b border-border/60 pb-3">
                        <div className="flex items-center gap-6">
                            {(
                                [
                                    { key: "gallery", label: "精选展墙" },
                                    { key: "presets", label: "常用模板" },
                                    { key: "prompts", label: "灵感提示词" },
                                ] as const
                            ).map((tab) => {
                                const active = feedTab === tab.key;
                                return (
                                    <button key={tab.key} type="button" onClick={() => setFeedTab(tab.key)} className="relative cursor-pointer bg-transparent pb-3 -mb-[13px] transition">
                                        <span className={`text-sm font-semibold ${active ? "text-foreground" : "text-muted-foreground hover:text-foreground"}`}>{tab.label}</span>
                                        {active ? <span className="absolute inset-x-0 bottom-0 h-[2px] rounded-full bg-primary" /> : null}
                                    </button>
                                );
                            })}
                        </div>
                        <div className="flex items-center gap-5 text-xs font-medium text-muted-foreground">
                            <Link href="/prompts" prefetch={false} className="inline-flex items-center gap-1 transition hover:text-foreground">
                                <span>全部灵感</span>
                                <ArrowUpRight className="size-3.5" />
                            </Link>
                            <Link href="/api-docs" prefetch={false} className="inline-flex items-center gap-1 transition hover:text-foreground">
                                <span>模型广场</span>
                                <ArrowUpRight className="size-3.5" />
                            </Link>
                        </div>
                    </div>

                    <div className="mt-4">
                        {feedTab === "gallery" ? (
                            <div className="columns-2 gap-2.5 sm:columns-3 lg:columns-4 xl:columns-5 2xl:columns-6">
                                {media.map((src, index) => (
                                    <Link
                                        key={src}
                                        href="/image?preset=product-main"
                                        prefetch={false}
                                        className="group relative mb-2.5 block break-inside-avoid overflow-hidden rounded-xl bg-surface-2 transition duration-300 hover:shadow-[var(--shadow-gallery)]"
                                    >
                                        <div className={`relative w-full ${masonryRatios[index % masonryRatios.length]}`}>
                                            <NextImage
                                                src={src}
                                                alt={`AI 生成作品 ${index + 1}`}
                                                fill
                                                loading={index < 10 ? "eager" : "lazy"}
                                                sizes="(max-width: 640px) 50vw, (max-width: 1024px) 33vw, (max-width: 1536px) 20vw, 17vw"
                                                className="object-cover transition duration-700 group-hover:scale-[1.05]"
                                            />
                                        </div>
                                        <div className="pointer-events-none absolute inset-0 bg-gradient-to-t from-black/80 via-black/10 to-transparent opacity-0 transition duration-300 group-hover:opacity-100" />
                                        <div className="absolute inset-x-0 bottom-0 flex translate-y-2 items-center justify-between gap-2 p-3 text-white opacity-0 transition duration-300 group-hover:translate-y-0 group-hover:opacity-100">
                                            <span className="inline-flex items-center gap-1.5 rounded-full bg-black/55 px-3 py-1 text-xs font-medium backdrop-blur-md">
                                                <Wand2 className="size-3" />
                                                做同款
                                            </span>
                                            <span className="grid size-7 place-items-center rounded-full bg-white text-black">
                                                <ArrowUpRight className="size-3.5" />
                                            </span>
                                        </div>
                                    </Link>
                                ))}
                            </div>
                        ) : null}

                        {feedTab === "presets" ? (
                            <div className="grid gap-3.5 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
                                {commercePresets.map((preset, index) => {
                                    const Icon = preset.icon;
                                    return (
                                        <Link
                                            key={preset.id}
                                            href={`/image?preset=${preset.id}`}
                                            prefetch={false}
                                            className="group relative aspect-[4/3] overflow-hidden rounded-2xl bg-surface-2 transition duration-300 hover:-translate-y-0.5 hover:shadow-[var(--shadow-gallery)]"
                                        >
                                            <NextImage src={media[index % media.length]} alt={preset.title} fill sizes="(max-width: 640px) 100vw, (max-width: 1280px) 33vw, 25vw" className="object-cover transition duration-700 group-hover:scale-[1.06]" />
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
                            <div className="columns-2 gap-2.5 sm:columns-3 lg:columns-4 xl:columns-5">
                                {promptShowcase.map((item) => (
                                    <button
                                        key={item.id}
                                        type="button"
                                        onClick={() => setSelectedPrompt(item)}
                                        className="group relative mb-2.5 block w-full cursor-pointer break-inside-avoid overflow-hidden rounded-xl bg-surface-2 text-left transition duration-300 hover:shadow-[var(--shadow-gallery)]"
                                    >
                                        <img src={item.coverUrl} alt={item.title} loading="lazy" decoding="async" className="aspect-[4/5] w-full object-cover transition duration-700 group-hover:scale-[1.05]" />
                                        <div className="absolute inset-0 bg-gradient-to-t from-black/88 via-black/20 to-transparent" />
                                        <div className="absolute inset-x-0 bottom-0 p-3.5 text-white">
                                            <span className="block line-clamp-1 text-sm font-semibold">{item.title}</span>
                                            <span className="mt-1 block line-clamp-2 text-xs leading-5 text-white/70">{item.prompt}</span>
                                        </div>
                                    </button>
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
