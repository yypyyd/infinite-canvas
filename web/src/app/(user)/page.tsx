"use client";

import { ArrowUpRight, Play, Wand2 } from "lucide-react";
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

// 精选 15 张非电商高定艺术展墙（5 列 × 3 行，每列首图统一为深曜石/建筑/雕塑色调与 Bento 浑然一体）
const media = [
    "/home-gallery/editorial-mobius.jpg",
    "/home-gallery/home-v3-06.webp",
    "/home-gallery/home-v3-15.webp",
    "/home-gallery/editorial-portrait.jpg",
    "/home-gallery/home-v3-18.webp",
    "/home-gallery/home-v3-08.webp",
    "/home-gallery/home-v3-26.webp",
    "/home-gallery/home-v3-09.webp",
    "/home-gallery/home-v3-11.webp",
    "/home-gallery/home-v3-23.webp",
    "/home-gallery/home-v3-16.webp",
    "/home-gallery/home-v3-01.webp",
    "/home-gallery/home-v3-17.webp",
    "/home-gallery/home-v3-21.webp",
    "/home-gallery/home-v3-05.webp",
];
// 长度 7 与 2/3/4/5/6 列均互质，确保多列瀑布流自然高低错落
const masonryRatios = ["aspect-[3/4]", "aspect-[4/3]", "aspect-[4/5]", "aspect-square", "aspect-[2/3]", "aspect-[5/4]", "aspect-[3/5]"];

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
                {/* 方案 C：杂志感非对称视觉 Bento 工坊 */}
                <section className="grid grid-cols-1 gap-3.5 lg:h-[510px] lg:grid-cols-12 xl:h-[540px]">
                    {/* 左侧 58%：雕塑视觉大主卡 + 嵌入式毛玻璃创作条 */}
                    <div className="relative flex min-h-[380px] flex-col justify-between overflow-hidden rounded-[22px] border border-border/80 bg-[#08080e] p-6 sm:p-9 lg:col-span-7 lg:min-h-0 xl:p-11">
                        <NextImage src="/hero-bento-sculpture.jpg" alt="幻图视觉主画" fill priority sizes="(max-width: 1024px) 100vw, 58vw" className="object-cover object-right" />
                        <div aria-hidden className="pointer-events-none absolute inset-0 bg-[radial-gradient(ellipse_48%_44%_at_25%_45%,rgba(139,92,246,0.24),transparent_72%)]" />
                        <div aria-hidden className="pointer-events-none absolute inset-0 bg-gradient-to-r from-[#08080e]/92 via-[#08080e]/45 to-transparent" />
                        <div aria-hidden className="pointer-events-none absolute inset-x-0 bottom-0 h-28 bg-gradient-to-t from-[#08080e]/85 to-transparent" />

                        <div className="relative z-10 my-auto max-w-[400px] py-2">
                            <h1 className="text-4xl font-extrabold leading-[1.12] tracking-[-0.04em] text-white drop-shadow-[0_6px_32px_rgba(139,92,246,0.38)] sm:text-5xl xl:text-[60px]">
                                一句灵感，
                                <br />
                                多维创作
                            </h1>
                            <p className="mt-4 text-sm leading-6 text-white/65">AI 生图、电影级视频与节点式无限画布，打开即刻创作。</p>
                        </div>

                        <div className="relative z-10 flex w-full max-w-[540px] items-center gap-2 rounded-2xl border border-white/14 bg-[#13131c]/88 p-1.5 pl-4 shadow-[0_20px_50px_-14px_rgba(0,0,0,0.8)] backdrop-blur-xl transition focus-within:border-[#a78bfa]/55">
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
                            <div className="hidden shrink-0 items-center rounded-xl border border-white/10 bg-black/35 p-0.5 sm:inline-flex">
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
                    </div>

                    {/* 右侧 42%：视频大片卡 + 无限画布节点卡 + 灵感提示词扇形卡 */}
                    <div className="grid grid-rows-2 gap-3.5 lg:col-span-5">
                        {/* 右上：AI 视频 · 可灵 Kling 电影卡 */}
                        <Link
                            href="/video"
                            prefetch={false}
                            className="group relative flex min-h-[210px] flex-col justify-end overflow-hidden rounded-[22px] border border-border/80 bg-[#0b0b12] p-5 !text-white transition hover:border-primary/45 lg:min-h-0"
                        >
                            <NextImage src="/video-bento-cover.jpg" alt="AI 视频 · 可灵 Kling" fill priority sizes="(max-width: 1024px) 100vw, 40vw" className="object-cover transition duration-700 group-hover:scale-[1.06]" />
                            <div className="absolute inset-0 bg-gradient-to-t from-black/85 via-black/25 to-black/15" />

                            <span className="absolute left-1/2 top-1/2 flex size-13 -translate-x-1/2 -translate-y-1/2 items-center justify-center rounded-full border border-white/25 bg-white/15 backdrop-blur-md transition duration-300 group-hover:scale-110 group-hover:border-primary group-hover:bg-primary/85">
                                <Play className="ml-0.5 size-5 fill-white text-white" />
                            </span>

                            <div className="relative z-10 flex items-end justify-between gap-3 text-white">
                                <div>
                                    <div className="text-base font-bold tracking-[-0.02em] sm:text-lg">AI 视频 · 可灵 Kling</div>
                                    <div className="mt-0.5 text-xs text-white/70">电影级运镜生成</div>
                                </div>
                                <ArrowUpRight className="size-4 text-white/60 transition duration-300 group-hover:translate-x-0.5 group-hover:-translate-y-0.5 group-hover:text-white" />
                            </div>
                        </Link>

                        {/* 右下：无限画布节点预览卡 + 灵感提示词扇形卡 */}
                        <div className="grid grid-cols-2 gap-3.5">
                            {/* 无限画布：真实微缩节点连线预览（等比坐标系确保连线严丝合缝） */}
                            <Link
                                href="/canvas"
                                prefetch={false}
                                className="group relative flex min-h-[210px] flex-col justify-end overflow-hidden rounded-[22px] border border-border/80 bg-[#0c0c13] p-5 !text-white transition hover:border-primary/45 lg:min-h-0"
                            >
                                <div
                                    aria-hidden
                                    className="pointer-events-none absolute inset-0 opacity-55"
                                    style={{
                                        backgroundImage: "radial-gradient(circle, rgba(255,255,255,0.14) 1px, transparent 1px)",
                                        backgroundSize: "16px 16px",
                                    }}
                                />
                                <div aria-hidden className="pointer-events-none absolute inset-x-4 bottom-12 top-3.5 flex items-center justify-center">
                                    <div className="relative aspect-[260/144] max-h-full w-full max-w-[260px]">
                                        <svg viewBox="0 0 260 144" className="absolute inset-0 size-full overflow-visible" fill="none">
                                            <path d="M78 70.5 C 128 70.5, 134 36, 187 36" stroke="#8b5cf6" strokeWidth="1.75" strokeOpacity="0.92" />
                                            <path d="M78 70.5 C 128 70.5, 134 108, 187 108" stroke="#a78bfa" strokeWidth="1.75" strokeOpacity="0.88" />
                                            <circle cx="78" cy="70.5" r="3.5" fill="#c084fc" />
                                            <circle cx="187" cy="36" r="3" fill="#8b5cf6" />
                                            <circle cx="187" cy="108" r="3" fill="#a78bfa" />
                                        </svg>
                                        <div className="absolute left-[2%] top-[24%] h-[50%] w-[28%] overflow-hidden rounded-xl border border-[#a78bfa]/75 bg-black/50 shadow-[0_0_24px_rgba(139,92,246,0.42)] transition duration-500 group-hover:scale-105">
                                            <img src="/home-gallery/editorial-mobius.jpg" alt="" className="size-full object-cover" />
                                        </div>
                                        <div className="absolute right-[2%] top-[4%] h-[42%] w-[26%] overflow-hidden rounded-xl border border-white/18 bg-black/50 transition duration-500 group-hover:-translate-y-0.5">
                                            <img src="/home-gallery/editorial-portrait.jpg" alt="" className="size-full object-cover" />
                                        </div>
                                        <div className="absolute bottom-[4%] right-[2%] h-[42%] w-[26%] overflow-hidden rounded-xl border border-white/18 bg-black/50 transition duration-500 group-hover:translate-y-0.5">
                                            <img src="/home-gallery/home-v3-23.webp" alt="" className="size-full object-cover" />
                                        </div>
                                    </div>
                                </div>

                                <div className="relative z-10 flex items-center justify-between text-white">
                                    <span className="text-[15px] font-bold tracking-[-0.02em]">无限画布</span>
                                    <ArrowUpRight className="size-4 text-white/55 transition duration-300 group-hover:translate-x-0.5 group-hover:-translate-y-0.5 group-hover:text-white" />
                                </div>
                            </Link>

                            {/* 灵感提示词：三卡扇形高定视觉展示 */}
                            <Link
                                href="/prompts"
                                prefetch={false}
                                className="group relative flex min-h-[210px] flex-col justify-end overflow-hidden rounded-[22px] border border-border/80 bg-[#0c0c13] p-5 !text-white transition hover:border-primary/45 lg:min-h-0"
                            >
                                <div aria-hidden className="pointer-events-none absolute inset-x-0 bottom-12 top-3.5 flex items-center justify-center">
                                    <div className="relative h-28 w-20 -translate-x-4 translate-y-1.5 -rotate-12 overflow-hidden rounded-xl border border-white/15 shadow-xl transition duration-500 group-hover:-translate-x-6 group-hover:-rotate-[15deg] xl:h-32 xl:w-24">
                                        <img src="/home-gallery/home-v3-09.webp" alt="" className="size-full object-cover" />
                                    </div>
                                    <div className="relative z-10 -mx-8 h-32 w-24 overflow-hidden rounded-xl border border-white/25 shadow-[0_18px_38px_rgba(0,0,0,0.85)] transition duration-500 group-hover:scale-105 xl:h-36 xl:w-28">
                                        <img src="/home-gallery/editorial-portrait.jpg" alt="" className="size-full object-cover" />
                                    </div>
                                    <div className="relative h-28 w-20 translate-x-4 translate-y-1.5 rotate-12 overflow-hidden rounded-xl border border-white/15 shadow-xl transition duration-500 group-hover:translate-x-6 group-hover:rotate-[15deg] xl:h-32 xl:w-24">
                                        <img src="/home-gallery/editorial-mobius.jpg" alt="" className="size-full object-cover" />
                                    </div>
                                </div>

                                <div className="relative z-10 flex items-center justify-between text-white">
                                    <span className="text-[15px] font-bold tracking-[-0.02em]">灵感提示词</span>
                                    <ArrowUpRight className="size-4 text-white/55 transition duration-300 group-hover:translate-x-0.5 group-hover:-translate-y-0.5 group-hover:text-white" />
                                </div>
                            </Link>
                        </div>
                    </div>
                </section>

                {/* 下半区：精选作品展墙（方案 C 标题 + 方案 B 全宽错落瀑布流） */}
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
                                            className="group relative mb-3 block break-inside-avoid overflow-hidden rounded-2xl bg-surface-2 !text-white transition duration-300 hover:shadow-[var(--shadow-gallery)]"
                                        >
                                            <div className={`relative w-full ${masonryRatios[index % masonryRatios.length]}`}>
                                                <NextImage
                                                    src={src}
                                                    alt={`AI 视觉作品 ${index + 1}`}
                                                    fill
                                                    loading={index < 10 ? "eager" : "lazy"}
                                                    sizes="(max-width: 640px) 50vw, (max-width: 1024px) 33vw, (max-width: 1536px) 20vw, 17vw"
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
                            <div className="grid grid-cols-2 gap-3.5 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5 2xl:grid-cols-6">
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
