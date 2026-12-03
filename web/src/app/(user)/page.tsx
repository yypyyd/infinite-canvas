"use client";

import { ArrowUp, ArrowUpRight, Film, ImagePlus, Layers3, LayoutGrid, Sparkles, Wand2 } from "lucide-react";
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
const masonryRatios = ["aspect-[3/4]", "aspect-square", "aspect-[4/5]", "aspect-[5/4]", "aspect-[2/3]", "aspect-[4/3]"];

const quickPrompts = [
    "赛博霓虹雨夜，银发少女手持透明雨伞回眸，电影级景深光影",
    "极简奢华香水瓶置于水波大理石台面，清晨斜射柔光，商业棚拍",
    "宫崎骏风格云端空中书店，温暖夕阳与飘浮花瓣，细腻手绘质感",
    "奶油侘寂风客厅软装，自然亚麻质感与午后百叶窗投影，建筑摄影",
];

const studioShortcuts = [
    { href: "/image", title: "AI 生图", desc: "GPT Image 2 免费出图改图", icon: ImagePlus, accent: "from-violet-500/20 to-indigo-500/10 text-primary" },
    { href: "/video", title: "AI 视频", desc: "可灵 Kling 质感短视频", icon: Film, accent: "from-fuchsia-500/20 to-violet-500/10 text-primary" },
    { href: "/canvas", title: "无限画布", desc: "多图节点串联与批量交付", icon: Layers3, accent: "from-indigo-500/20 to-sky-500/10 text-primary" },
    { href: "/api-docs", title: "模型广场", desc: "兼容 OpenAI SDK 接入", icon: LayoutGrid, accent: "from-purple-500/20 to-pink-500/10 text-primary" },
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
            {/* 顶部柔和极光氛围 */}
            <div aria-hidden className="pointer-events-none fixed inset-x-0 top-0 h-[420px] overflow-hidden">
                <div className="absolute left-[18%] -top-48 size-[460px] rounded-full bg-[radial-gradient(closest-side,var(--accent-glow),transparent)] blur-3xl" />
                <div className="absolute right-[12%] -top-40 size-[420px] rounded-full bg-[radial-gradient(closest-side,rgba(99,102,241,0.14),transparent)] blur-3xl" />
            </div>

            <div className="relative mx-auto max-w-[1680px] px-4 pb-44 pt-6 sm:px-6 lg:px-8 lg:pt-8">
                {/* 紧凑沉浸首屏头 + 快捷入口 Bento */}
                <header className="flex flex-col gap-5">
                    <div className="flex flex-col justify-between gap-4 xl:flex-row xl:items-end">
                        <motion.div initial={reducedMotion ? false : { y: 10 }} animate={{ y: 0 }} transition={{ duration: 0.4 }}>
                            <div className="inline-flex items-center gap-2 rounded-full border border-border bg-card/70 px-3 py-1 text-[11px] font-medium text-muted-foreground backdrop-blur">
                                <span className="size-1.5 rounded-full bg-primary shadow-[0_0_8px_var(--primary)]" />
                                <span>GPT Image 2 · 可灵 Kling · 无限画布</span>
                                <span className="text-primary">免费使用</span>
                            </div>
                            <h1 className="mt-3 text-3xl font-bold tracking-[-0.04em] text-foreground sm:text-4xl lg:text-[42px] lg:leading-[1.12]">免费 AI 生图，一句话成画。</h1>
                        </motion.div>

                        {/* 发现流切换胶囊 */}
                        <div className="flex flex-wrap items-center gap-2">
                            <div className="inline-flex rounded-full border border-border bg-card/80 p-1 backdrop-blur">
                                {(
                                    [
                                        { key: "gallery", label: "精选展墙" },
                                        { key: "presets", label: "常用模板" },
                                        { key: "prompts", label: "灵感提示词" },
                                    ] as const
                                ).map((tab) => {
                                    const active = feedTab === tab.key;
                                    return (
                                        <button
                                            key={tab.key}
                                            type="button"
                                            onClick={() => setFeedTab(tab.key)}
                                            className={`rounded-full px-4 py-1.5 transition ${active ? "bg-primary text-primary-foreground shadow-sm" : "text-muted-foreground hover:text-foreground"}`}
                                        >
                                            <span className="text-xs font-semibold leading-none">{tab.label}</span>
                                        </button>
                                    );
                                })}
                            </div>
                            <Link
                                href="/prompts"
                                prefetch={false}
                                className="inline-flex h-9 items-center gap-1 rounded-full border border-border bg-card/70 px-3.5 text-xs font-medium text-muted-foreground transition hover:border-primary/40 hover:text-foreground"
                            >
                                <span>全部灵感</span>
                                <ArrowUpRight className="size-3.5" />
                            </Link>
                        </div>
                    </div>

                    {/* 四格紧凑创作入口 Bento */}
                    <div className="grid grid-cols-2 gap-2.5 lg:grid-cols-4">
                        {studioShortcuts.map((item) => {
                            const Icon = item.icon;
                            return (
                                <Link
                                    key={item.href}
                                    href={item.href}
                                    prefetch={false}
                                    className="group flex items-center gap-3 rounded-2xl border border-border bg-card/75 px-3.5 py-3 backdrop-blur transition hover:-translate-y-0.5 hover:border-primary/40 hover:bg-card hover:shadow-[var(--shadow-gallery)]"
                                >
                                    <span className={`grid size-10 shrink-0 place-items-center rounded-xl bg-gradient-to-br ${item.accent} ring-1 ring-primary/15 transition group-hover:scale-105`}>
                                        <Icon className="size-4.5" />
                                    </span>
                                    <span className="min-w-0 flex-1">
                                        <span className="flex items-center gap-1 text-sm font-semibold text-foreground">
                                            <span className="truncate">{item.title}</span>
                                            <ArrowUpRight className="size-3.5 opacity-0 transition group-hover:translate-x-0.5 group-hover:opacity-100 text-primary" />
                                        </span>
                                        <span className="mt-0.5 block truncate text-xs text-muted-foreground">{item.desc}</span>
                                    </span>
                                </Link>
                            );
                        })}
                    </div>
                </header>

                {/* 主展区：全出血无边框沉浸式瀑布流 / 模板 / 灵感 */}
                <section className="mt-6">
                    {feedTab === "gallery" ? (
                        <div className="columns-2 gap-3 sm:columns-3 lg:columns-4 2xl:columns-5">
                            {media.map((src, index) => (
                                <Link
                                    key={src}
                                    href="/image?preset=product-main"
                                    prefetch={false}
                                    className="group relative mb-3 block break-inside-avoid overflow-hidden rounded-2xl bg-surface-2 transition duration-300 hover:shadow-[var(--shadow-gallery)]"
                                >
                                    <div className={`relative w-full ${masonryRatios[index % masonryRatios.length]}`}>
                                        <NextImage
                                            src={src}
                                            alt={`AI 生成作品 ${index + 1}`}
                                            fill
                                            loading={index < 8 ? "eager" : "lazy"}
                                            sizes="(max-width: 640px) 50vw, (max-width: 1024px) 33vw, (max-width: 1536px) 25vw, 20vw"
                                            className="object-cover transition duration-700 group-hover:scale-[1.06]"
                                        />
                                    </div>
                                    <div className="pointer-events-none absolute inset-0 bg-gradient-to-t from-black/80 via-black/15 to-transparent opacity-0 transition duration-300 group-hover:opacity-100" />
                                    <div className="absolute inset-x-0 bottom-0 flex translate-y-2 items-center justify-between gap-2 p-3.5 text-white opacity-0 transition duration-300 group-hover:translate-y-0 group-hover:opacity-100">
                                        <span className="inline-flex items-center gap-1.5 rounded-full bg-white/15 px-3 py-1 text-xs font-medium backdrop-blur-md">
                                            <Wand2 className="size-3.5" />
                                            使用同款创作
                                        </span>
                                        <span className="grid size-8 place-items-center rounded-full bg-white text-black">
                                            <ArrowUpRight className="size-4" />
                                        </span>
                                    </div>
                                </Link>
                            ))}
                        </div>
                    ) : null}

                    {feedTab === "presets" ? (
                        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
                            {commercePresets.map((preset, index) => {
                                const Icon = preset.icon;
                                return (
                                    <Link
                                        key={preset.id}
                                        href={`/image?preset=${preset.id}`}
                                        prefetch={false}
                                        className="group relative aspect-[4/3] overflow-hidden rounded-3xl bg-surface-2 transition duration-300 hover:-translate-y-1 hover:shadow-[var(--shadow-gallery)]"
                                    >
                                        <NextImage src={media[index % media.length]} alt={preset.title} fill sizes="(max-width: 640px) 100vw, (max-width: 1024px) 50vw, 33vw" className="object-cover transition duration-700 group-hover:scale-[1.06]" />
                                        <div className="absolute inset-0 bg-gradient-to-t from-black/88 via-black/30 to-transparent" />
                                        <div className="absolute left-4 top-4 inline-flex items-center gap-1.5 rounded-full bg-black/45 px-3 py-1 text-xs font-medium text-white/90 backdrop-blur-md">
                                            <Icon className="size-3.5 text-[#c084fc]" />
                                            <span>预设模板 0{index + 1}</span>
                                        </div>
                                        <div className="absolute inset-x-0 bottom-0 p-5 text-white">
                                            <h3 className="text-lg font-semibold">{preset.title}</h3>
                                            <p className="mt-1 line-clamp-2 text-xs leading-5 text-white/75">{preset.description}</p>
                                            <span className="mt-3 inline-flex items-center gap-1 rounded-full bg-white/15 px-3.5 py-1.5 text-xs font-medium backdrop-blur-md transition group-hover:bg-primary group-hover:text-white">
                                                立即使用模板
                                                <ArrowUpRight className="size-3.5" />
                                            </span>
                                        </div>
                                    </Link>
                                );
                            })}
                        </div>
                    ) : null}

                    {feedTab === "prompts" ? (
                        <div className="columns-2 gap-3.5 sm:columns-3 lg:columns-4">
                            {promptShowcase.map((item) => (
                                <button
                                    key={item.id}
                                    type="button"
                                    onClick={() => setSelectedPrompt(item)}
                                    className="group relative mb-3.5 block w-full break-inside-avoid overflow-hidden rounded-2xl bg-surface-2 text-left transition duration-300 hover:shadow-[var(--shadow-gallery)]"
                                >
                                    <img src={item.coverUrl} alt={item.title} loading="lazy" decoding="async" className="aspect-[4/5] w-full object-cover transition duration-700 group-hover:scale-[1.05]" />
                                    <div className="absolute inset-0 bg-gradient-to-t from-black/85 via-black/20 to-transparent" />
                                    <div className="absolute inset-x-0 bottom-0 p-4 text-white">
                                        <div className="line-clamp-1 text-sm font-semibold">{item.title}</div>
                                        <div className="mt-1 line-clamp-2 text-xs leading-5 text-white/70">{item.prompt}</div>
                                    </div>
                                </button>
                            ))}
                        </div>
                    ) : null}
                </section>
            </div>

            {/* 底部常驻悬浮毛玻璃创作舱 */}
            <div className="pointer-events-none fixed bottom-4 left-0 right-0 z-20 flex justify-center px-4 md:left-[76px]">
                <div className="studio-glass pointer-events-auto w-full max-w-[760px] rounded-[26px] p-2.5">
                    <div className="hide-scrollbar mb-2 flex items-center gap-1.5 overflow-x-auto px-1">
                        <span className="shrink-0 text-[11px] font-medium text-muted-foreground">试试：</span>
                        {quickPrompts.map((sample) => (
                            <button
                                key={sample}
                                type="button"
                                onClick={() => setDraftPrompt(sample)}
                                className="shrink-0 rounded-full border border-border bg-card/60 px-2.5 py-1 text-muted-foreground transition hover:border-primary/40 hover:bg-primary/10 hover:text-foreground"
                            >
                                <span className="block max-w-[170px] truncate text-[11px] leading-none">{sample}</span>
                            </button>
                        ))}
                    </div>
                    <div className="flex items-center gap-2 rounded-[20px] bg-surface-2/85 p-1.5 pl-3">
                        <div className="hidden shrink-0 items-center rounded-full border border-border bg-card/80 p-0.5 sm:inline-flex">
                            {(
                                [
                                    { key: "image", label: "生图" },
                                    { key: "video", label: "视频" },
                                    { key: "canvas", label: "画布" },
                                ] as const
                            ).map((mode) => (
                                <button
                                    key={mode.key}
                                    type="button"
                                    onClick={() => setComposerMode(mode.key)}
                                    className={`rounded-full px-3 py-1 transition ${composerMode === mode.key ? "bg-primary text-primary-foreground" : "text-muted-foreground hover:text-foreground"}`}
                                >
                                    <span className="text-xs font-medium leading-none">{mode.label}</span>
                                </button>
                            ))}
                        </div>
                        <input
                            type="text"
                            value={draftPrompt}
                            onChange={(event) => setDraftPrompt(event.target.value)}
                            onKeyDown={(event) => {
                                if (event.key === "Enter" && !event.nativeEvent.isComposing) launchCreate();
                            }}
                            placeholder={composerMode === "video" ? "描述镜头动作，回车进入 AI 视频创作…" : composerMode === "canvas" ? "进入无限画布自由编排节点…" : "输入一句话描述想要的画面，回车免费生图…"}
                            className="h-10 min-w-0 flex-1 bg-transparent px-1.5 text-sm text-foreground outline-none placeholder:text-muted-foreground"
                        />
                        <button type="button" onClick={() => launchCreate()} className="studio-gradient-btn inline-flex h-10 shrink-0 items-center gap-1.5 rounded-full px-5 transition">
                            <Sparkles className="size-4" />
                            <span className="text-sm font-semibold leading-none">{composerMode === "canvas" ? "打开画布" : "立即生成"}</span>
                            <ArrowUp className="size-3.5" />
                        </button>
                    </div>
                </div>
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
                                  metadata: { source: "prompt-library", promptId: item.id, githubUrl: item.githubUrl },
                              });
                              message.success("已加入我的素材");
                          }
                        : undefined
                }
            />
        </main>
    );
}
