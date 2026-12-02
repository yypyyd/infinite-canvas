"use client";

import { ArrowUpRight, Film, Layers3, Sparkles } from "lucide-react";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import Link from "next/link";
import NextImage from "next/image";
import { useEffect, useState } from "react";
import { App } from "antd";

import { PromptDetailDialog } from "@/components/prompts/prompt-detail-dialog";
import { commercePresets } from "@/constant/commerce-presets";
import { useCopyText } from "@/hooks/use-copy-text";
import { fetchPrompts, type Prompt } from "@/services/api/prompts";
import { useAssetStore } from "@/stores/use-asset-store";
import { useUserStore } from "@/stores/use-user-store";

const media = Array.from({ length: 27 }, (_, index) => `/home-gallery/home-v3-${String(index + 1).padStart(2, "0")}.webp`);
const heroCount = Math.min(6, Math.max(3, Math.ceil(media.length * 0.35)));
const heroMedia = media.slice(0, heroCount);
const galleryMedia = media.slice(heroCount);
const heroColumns = Array.from({ length: 3 }, (_, column) => heroMedia.filter((_, index) => index % 3 === column));
const galleryColumns = Array.from({ length: 5 }, (_, column) => galleryMedia.filter((_, index) => index % 5 === column));
const galleryRatios = ["aspect-[3/4]", "aspect-square", "aspect-[4/5]", "aspect-[5/4]", "aspect-[2/3]"];
const galleryOffsets = ["pt-0", "pt-8", "pt-16", "pt-4", "pt-12"];
const capabilityNames = ["GPT Image 2", "可灵视频", "参考图编辑", "无限画布", "灵感模板", "开放 API"];
const heroSpecs = [
    { index: "01", label: "GPT Image 2", detail: "文生图、图生图与细节精修" },
    { index: "02", label: "可灵 Kling", detail: "自然运镜与质感短视频" },
    { index: "03", label: "无限画布", detail: "多节点串联比稿与批量交付" },
];
const workflow = [
    { step: "01", title: "写下一句话", detail: "用自然语言描述想要的画面与光线，或直接拖入参考图。" },
    { step: "02", title: "挑选模型与比例", detail: "GPT Image 2 出图改图，可灵 Kling 生成视频，注册即可免费体验。" },
    { step: "03", title: "成片或继续延展", detail: "满意即刻高清下载，也可一键放入无限画布继续串联创作。" },
];

export default function IndexPage() {
    const { message } = App.useApp();
    const copyText = useCopyText();
    const user = useUserStore((state) => state.user);
    const addAsset = useAssetStore((state) => state.addAsset);
    const canSaveAsset = Boolean(user && user.role !== "guest");
    const reducedMotion = useReducedMotion();
    const [promptShowcase, setPromptShowcase] = useState<Prompt[]>([]);
    const [selectedPrompt, setSelectedPrompt] = useState<Prompt | null>(null);
    const [activePreset, setActivePreset] = useState(0);
    const [tickerPaused, setTickerPaused] = useState(false);

    useEffect(() => {
        void fetchPrompts({ pageSize: 6 })
            .then((data) => setPromptShowcase(data.items))
            .catch((error) => message.error(error instanceof Error ? error.message : "获取灵感案例失败"));
    }, [message]);

    return (
        <main className="thin-scrollbar h-full overflow-y-auto bg-background text-foreground">
            <section className="relative overflow-hidden border-b border-border px-5 pb-12 pt-10 sm:px-8 lg:px-12 lg:pb-16 lg:pt-14">
                <div aria-hidden className="pointer-events-none absolute -top-32 right-[8%] size-[480px] rounded-full bg-[radial-gradient(closest-side,var(--accent-glow),transparent)] blur-3xl" />
                <div className="relative mx-auto grid max-w-[1380px] items-center gap-10 lg:grid-cols-[minmax(0,0.92fr)_minmax(0,1.08fr)] lg:gap-12">
                    <motion.div initial={reducedMotion ? false : { opacity: 0, y: 14 }} animate={{ opacity: 1, y: 0 }} transition={{ duration: 0.55 }} className="flex flex-col">
                        <div className="inline-flex items-center gap-2.5 self-start font-mono text-[11px] uppercase tracking-[0.22em] text-primary">
                            <span className="size-1.5 rounded-full bg-primary" />
                            <span>幻图 · 免费 AI 视觉工坊</span>
                        </div>
                        <h1 className="mt-5 font-serif text-[40px] font-medium leading-[1.1] tracking-[-0.03em] text-foreground sm:text-[52px] xl:text-[58px]">
                            免费 AI 生图，
                            <br />
                            一句话成画。
                        </h1>
                        <p className="mt-5 max-w-md text-[15px] leading-7 text-muted-foreground">用 GPT Image 2 文生图、图生图和改图，用可灵 Kling 生成视频，并在无限画布里串联创作——注册即可免费使用。</p>

                        <div className="mt-8 flex flex-col gap-4 sm:max-w-[440px]">
                            <Link
                                href="/image"
                                prefetch={false}
                                className="group flex min-h-14 items-center gap-3 rounded-full border border-border-strong bg-card pl-5 pr-2 text-sm text-muted-foreground shadow-[var(--shadow-gallery)] transition hover:border-primary/50"
                            >
                                <Sparkles className="size-4 shrink-0 text-primary" />
                                <span className="flex-1 truncate">输入一句话，免费生成第一张图…</span>
                                <span className="grid size-10 shrink-0 place-items-center rounded-full bg-foreground text-background transition group-hover:bg-primary group-hover:text-primary-foreground">
                                    <ArrowUpRight className="size-4" />
                                </span>
                            </Link>
                            <div className="flex flex-wrap items-center gap-5 px-1">
                                <Link href="/canvas" prefetch={false} className="inline-flex items-center gap-1.5 text-sm font-medium text-foreground transition hover:text-primary">
                                    <Layers3 className="size-4 text-primary" />
                                    <span>进入无限画布</span>
                                </Link>
                                <span className="h-3.5 w-px bg-border" />
                                <Link href="/video" prefetch={false} className="inline-flex items-center gap-1.5 text-sm font-medium text-muted-foreground transition hover:text-foreground">
                                    <Film className="size-4" />
                                    <span>免费生成视频</span>
                                </Link>
                            </div>
                        </div>

                        <div className="mt-10 grid grid-cols-3 gap-4 border-t border-border pt-6">
                            {heroSpecs.map((item) => (
                                <div key={item.index} className="min-w-0">
                                    <div className="font-mono text-[10px] tabular-nums tracking-[0.18em] text-primary">{item.index}</div>
                                    <div className="mt-1 text-sm font-medium text-foreground">{item.label}</div>
                                    <div className="mt-0.5 text-xs leading-5 text-muted-foreground">{item.detail}</div>
                                </div>
                            ))}
                        </div>
                    </motion.div>

                    <div className="relative h-[420px] overflow-hidden rounded-[22px] border border-border bg-surface-2/80 p-2.5 sm:h-[520px] sm:p-3.5 lg:h-[560px]">
                        <div className="pointer-events-none absolute inset-x-0 top-0 z-10 h-14 bg-gradient-to-b from-surface-2 via-surface-2/50 to-transparent" />
                        <div className="pointer-events-none absolute inset-x-0 bottom-0 z-10 h-16 bg-gradient-to-t from-surface-2 via-surface-2/55 to-transparent" />
                        <div className="grid h-full grid-cols-2 gap-2.5 sm:grid-cols-3 sm:gap-3">
                            {heroColumns.map((column, columnIndex) => (
                                <motion.div
                                    key={columnIndex}
                                    className="flex min-w-0 flex-col gap-2.5 sm:gap-3"
                                    animate={reducedMotion ? undefined : { y: columnIndex % 2 ? [-22, 16, -22] : [16, -22, 16] }}
                                    transition={{ duration: 15 + columnIndex * 1.6, repeat: Infinity, ease: "easeInOut" }}
                                >
                                    {column.map((src, index) => (
                                        <Link key={`${src}-${index}`} href="/image?preset=product-main" prefetch={false} className="group relative block aspect-[4/5] overflow-hidden rounded-[14px] border border-border bg-card p-1">
                                            <div className="relative size-full overflow-hidden rounded-[10px]">
                                                <NextImage src={src} alt="AI 生成的图片作品" fill loading="eager" sizes="(max-width: 640px) 50vw, (max-width: 1024px) 33vw, 24vw" className="object-cover transition duration-700 group-hover:scale-[1.05]" />
                                            </div>
                                        </Link>
                                    ))}
                                </motion.div>
                            ))}
                        </div>
                    </div>
                </div>
            </section>

            <section className="group relative overflow-hidden border-b border-border bg-card/75" onMouseEnter={() => setTickerPaused(true)} onMouseLeave={() => setTickerPaused(false)}>
                <div className="pointer-events-none absolute inset-y-0 left-0 z-10 w-24 bg-gradient-to-r from-background to-transparent" />
                <div className="pointer-events-none absolute inset-y-0 right-0 z-10 w-24 bg-gradient-to-l from-background to-transparent" />
                <motion.div className="flex w-max items-center gap-10 whitespace-nowrap px-4 py-4" animate={tickerPaused || reducedMotion ? undefined : { x: [0, -780] }} transition={{ duration: 26, repeat: Infinity, ease: "linear" }}>
                    {[...capabilityNames, ...capabilityNames, ...capabilityNames].map((item, index) => (
                        <span key={`${item}-${index}`} className="inline-flex items-center gap-3 text-[13px] font-medium text-muted-foreground transition-colors hover:text-foreground">
                            <span className="font-mono text-[10px] tabular-nums text-primary">0{(index % capabilityNames.length) + 1}</span>
                            <span>{item}</span>
                            <span className="ml-2 text-border-strong">/</span>
                        </span>
                    ))}
                </motion.div>
            </section>

            <section className="mx-auto max-w-[1380px] px-5 py-20 sm:px-8 lg:px-12 lg:py-24">
                <div className="mb-10 flex flex-col justify-between gap-4 border-b border-border pb-6 md:flex-row md:items-end">
                    <div className="max-w-2xl">
                        <p className="font-mono text-[11px] uppercase tracking-[0.22em] text-primary">EXHIBITION · 精选作品</p>
                        <h2 className="mt-3 font-serif text-3xl font-medium tracking-[-0.025em] text-foreground sm:text-[42px] sm:leading-[1.14]">看看 AI 生成的真实质感。</h2>
                    </div>
                    <div className="flex flex-col items-start gap-3 md:items-end">
                        <p className="max-w-md text-sm leading-6 text-muted-foreground md:text-right">不同题材与光影语言的成品样本，点击任意一幅即可按同款思路开始创作。</p>
                        <Link href="/image" prefetch={false} className="inline-flex items-center gap-1 text-xs font-medium text-primary transition hover:opacity-80">
                            <span>前往 AI 生图工作台</span>
                            <ArrowUpRight className="size-3.5" />
                        </Link>
                    </div>
                </div>
                <div className="grid grid-cols-2 items-start gap-3.5 overflow-hidden sm:grid-cols-3 lg:grid-cols-5">
                    {galleryColumns.map((column, columnIndex) => (
                        <motion.div
                            key={columnIndex}
                            animate={reducedMotion ? undefined : { y: columnIndex % 2 ? [10, -8, 10] : [-8, 10, -8] }}
                            transition={{ duration: 18 + columnIndex * 1.4, repeat: Infinity, ease: "easeInOut" }}
                            className={`flex min-w-0 flex-col gap-3.5 ${galleryOffsets[columnIndex]}`}
                        >
                            {column.map((src, index) => {
                                const figNo = String(columnIndex + index * 5 + 1).padStart(2, "0");
                                return (
                                    <motion.div
                                        key={src}
                                        initial={reducedMotion ? false : { opacity: 0, y: 22 }}
                                        whileInView={{ opacity: 1, y: 0 }}
                                        viewport={{ once: true, margin: "80px" }}
                                        transition={{ delay: (index + columnIndex) * 0.035, duration: 0.45 }}
                                    >
                                        <Link
                                            href="/image?preset=product-main"
                                            prefetch={false}
                                            className="group relative block overflow-hidden rounded-[16px] border border-border bg-card p-1.5 transition duration-300 hover:-translate-y-1 hover:border-border-strong hover:shadow-[var(--shadow-gallery)]"
                                        >
                                            <div className={`relative overflow-hidden rounded-[11px] bg-surface-2 ${galleryRatios[(index + columnIndex) % galleryRatios.length]}`}>
                                                <NextImage
                                                    src={src}
                                                    alt={`AI 生成的图片作品 ${index + heroCount + 1}`}
                                                    fill
                                                    sizes="(max-width: 640px) 50vw, (max-width: 1024px) 33vw, 20vw"
                                                    className="object-cover transition duration-700 group-hover:scale-[1.045]"
                                                />
                                                <div className="absolute inset-x-0 bottom-0 flex translate-y-2 items-center justify-between bg-gradient-to-t from-[#14110e]/85 via-[#14110e]/40 to-transparent p-3 pt-12 text-[#f4efe8] opacity-0 transition duration-300 group-hover:translate-y-0 group-hover:opacity-100">
                                                    <span className="font-mono text-[10px] tracking-[0.16em] opacity-75">FIG.{figNo}</span>
                                                    <span className="inline-flex items-center gap-1 text-xs font-medium">
                                                        使用同款 <ArrowUpRight className="size-3.5" />
                                                    </span>
                                                </div>
                                            </div>
                                        </Link>
                                    </motion.div>
                                );
                            })}
                        </motion.div>
                    ))}
                </div>
            </section>

            <motion.section initial={reducedMotion ? false : { opacity: 0, y: 32 }} whileInView={{ opacity: 1, y: 0 }} viewport={{ once: true, amount: 0.16 }} transition={{ duration: 0.65 }} className="mx-auto max-w-[1380px] px-5 py-20 sm:px-8 lg:px-12">
                <div className="mb-10 max-w-2xl">
                    <p className="font-mono text-[11px] uppercase tracking-[0.22em] text-primary">ATELIER PRESETS · 常用模板</p>
                    <h2 className="mt-3 font-serif text-3xl font-medium tracking-[-0.025em] sm:text-[42px] sm:leading-[1.14]">选个模板，不必从空白开始。</h2>
                    <p className="mt-3 max-w-xl text-sm leading-6 text-muted-foreground">白底主图、生活场景、质感模特等高频视觉需求都已打磨好提示词结构。</p>
                </div>
                <div className="grid gap-8 lg:grid-cols-[340px_minmax(0,1fr)] lg:gap-10">
                    <div className="divide-y divide-border border-y border-border">
                        {commercePresets.map((preset, index) => {
                            const active = activePreset === index;
                            return (
                                <button
                                    key={preset.id}
                                    type="button"
                                    onMouseEnter={() => setActivePreset(index)}
                                    onFocus={() => setActivePreset(index)}
                                    onClick={() => setActivePreset(index)}
                                    className={`flex w-full flex-col gap-1.5 py-4 text-left transition ${active ? "text-foreground" : "text-muted-foreground hover:text-foreground"}`}
                                >
                                    <span className="flex w-full items-center justify-between gap-3">
                                        <span className="flex items-center gap-3">
                                            <span className={`font-mono text-[11px] tabular-nums ${active ? "text-primary" : "text-muted-foreground/60"}`}>0{index + 1}</span>
                                            <span className={`text-[15px] ${active ? "font-semibold" : "font-medium"}`}>{preset.title}</span>
                                        </span>
                                        <ArrowUpRight className={`size-4 transition ${active ? "translate-x-0 text-primary" : "-translate-x-1 opacity-0"}`} />
                                    </span>
                                    {active ? <span className="pl-7 text-xs leading-5 text-muted-foreground">{preset.description}</span> : null}
                                </button>
                            );
                        })}
                    </div>
                    <div className="relative min-h-[380px] overflow-hidden rounded-[22px] border border-border bg-card p-2 shadow-[var(--shadow-gallery)] lg:min-h-[440px]">
                        <div className="relative size-full min-h-[364px] overflow-hidden rounded-[15px] bg-surface-2 lg:min-h-[424px]">
                            <AnimatePresence mode="wait">
                                <motion.div
                                    key={activePreset}
                                    initial={reducedMotion ? false : { opacity: 0, scale: 1.03 }}
                                    animate={{ opacity: 1, scale: 1 }}
                                    exit={reducedMotion ? undefined : { opacity: 0, scale: 0.99 }}
                                    transition={{ duration: 0.36 }}
                                    className="absolute inset-0"
                                >
                                    <NextImage src={media[activePreset]} alt={commercePresets[activePreset]?.title ?? "商品视觉"} fill sizes="(max-width: 1024px) 100vw, 680px" className="object-cover" />
                                    <div className="absolute inset-x-0 bottom-0 flex flex-wrap items-end justify-between gap-4 bg-gradient-to-t from-[#14110e]/88 via-[#14110e]/45 to-transparent p-6 pt-24 text-[#f4efe8]">
                                        <div className="max-w-lg">
                                            <span className="font-mono text-[10px] uppercase tracking-[0.2em] text-[#e37854]">PRESET 0{activePreset + 1}</span>
                                            <h3 className="mt-1 font-serif text-2xl font-medium">{commercePresets[activePreset]?.title}</h3>
                                            <p className="mt-1.5 text-sm leading-6 text-[#f4efe8]/75">{commercePresets[activePreset]?.description}</p>
                                        </div>
                                        <Link
                                            href={`/image?preset=${commercePresets[activePreset]?.id}`}
                                            prefetch={false}
                                            className="inline-flex h-10 shrink-0 items-center gap-1.5 rounded-full bg-[#fcfbf8] px-5 text-xs font-semibold text-[#1c1917] transition hover:bg-[#f7e9e3]"
                                        >
                                            <span>立即使用模板</span>
                                            <ArrowUpRight className="size-3.5" />
                                        </Link>
                                    </div>
                                </motion.div>
                            </AnimatePresence>
                        </div>
                    </div>
                </div>
            </motion.section>

            <section className="border-y border-border bg-card/70">
                <motion.div initial={reducedMotion ? false : { opacity: 0, y: 28 }} whileInView={{ opacity: 1, y: 0 }} viewport={{ once: true, amount: 0.2 }} transition={{ duration: 0.6 }} className="mx-auto max-w-[1380px] px-5 py-20 sm:px-8 lg:px-12">
                    <p className="font-mono text-[11px] uppercase tracking-[0.22em] text-primary">WORKFLOW · 使用流程</p>
                    <h2 className="mt-3 font-serif text-3xl font-medium tracking-[-0.025em] sm:text-[42px] sm:leading-[1.14]">三步，完成一次创作。</h2>
                    <div className="mt-12 grid divide-y divide-border border-y border-border sm:grid-cols-3 sm:divide-x sm:divide-y-0">
                        {workflow.map((item, index) => (
                            <motion.div
                                key={item.step}
                                initial={reducedMotion ? false : { opacity: 0, y: 16 }}
                                whileInView={{ opacity: 1, y: 0 }}
                                viewport={{ once: true }}
                                transition={{ delay: index * 0.08, duration: 0.45 }}
                                className="py-8 sm:px-8 sm:first:pl-0 sm:last:pr-0"
                            >
                                <span className="font-serif text-4xl font-normal tabular-nums text-primary/85">{item.step}</span>
                                <h3 className="mt-5 text-lg font-medium text-foreground">{item.title}</h3>
                                <p className="mt-2.5 max-w-xs text-sm leading-6 text-muted-foreground">{item.detail}</p>
                            </motion.div>
                        ))}
                    </div>
                </motion.div>
            </section>

            {promptShowcase.length ? (
                <motion.section
                    initial={reducedMotion ? false : { opacity: 0, y: 28 }}
                    whileInView={{ opacity: 1, y: 0 }}
                    viewport={{ once: true, amount: 0.12 }}
                    transition={{ duration: 0.6 }}
                    className="mx-auto max-w-[1380px] px-5 py-20 sm:px-8 lg:px-12 lg:py-24"
                >
                    <div className="mb-10 flex flex-wrap items-end justify-between gap-4 border-b border-border pb-6">
                        <div>
                            <p className="font-mono text-[11px] uppercase tracking-[0.22em] text-primary">PROMPT ARCHIVE · 灵感流</p>
                            <h2 className="mt-3 font-serif text-3xl font-medium tracking-[-0.025em] sm:text-[42px] sm:leading-[1.14]">看看别人如何起笔。</h2>
                        </div>
                        <Link href="/prompts" prefetch={false} className="inline-flex items-center gap-1 text-sm font-medium text-muted-foreground transition hover:text-primary">
                            <span>浏览全部灵感</span>
                            <ArrowUpRight className="size-4" />
                        </Link>
                    </div>
                    <div className="grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
                        {promptShowcase.map((item, index) => (
                            <motion.button
                                key={item.id}
                                type="button"
                                initial={reducedMotion ? false : { opacity: 0, y: 20 }}
                                whileInView={{ opacity: 1, y: 0 }}
                                viewport={{ once: true }}
                                transition={{ delay: index * 0.05, duration: 0.45 }}
                                onClick={() => setSelectedPrompt(item)}
                                className="group flex flex-col overflow-hidden rounded-[18px] border border-border bg-card p-2 text-left transition duration-300 hover:-translate-y-1 hover:border-border-strong hover:shadow-[var(--shadow-gallery)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
                            >
                                <span className="relative block aspect-[4/3] w-full overflow-hidden rounded-[12px] bg-surface-2">
                                    <img src={item.coverUrl} alt={item.title} loading="lazy" decoding="async" className="size-full object-cover transition duration-700 group-hover:scale-[1.04]" />
                                </span>
                                <span className="flex items-center justify-between gap-3 px-2.5 pb-2 pt-3.5">
                                    <span className="min-w-0">
                                        <span className="block truncate text-sm font-medium text-foreground">{item.title}</span>
                                        <span className="mt-0.5 block truncate text-xs text-muted-foreground">点击查看完整提示词</span>
                                    </span>
                                    <span className="grid size-8 shrink-0 place-items-center rounded-full border border-border text-muted-foreground transition group-hover:border-primary group-hover:bg-primary group-hover:text-primary-foreground">
                                        <ArrowUpRight className="size-3.5" />
                                    </span>
                                </span>
                            </motion.button>
                        ))}
                    </div>
                </motion.section>
            ) : null}

            <motion.section initial={reducedMotion ? false : { opacity: 0, y: 24 }} whileInView={{ opacity: 1, y: 0 }} viewport={{ once: true }} className="mx-auto max-w-[1380px] px-5 pb-20 pt-4 sm:px-8 lg:px-12 lg:pb-24">
                <div className="relative overflow-hidden rounded-[28px] border border-border bg-card px-6 py-16 text-center sm:px-12 sm:py-20">
                    <div aria-hidden className="pointer-events-none absolute -top-24 left-1/2 size-[360px] -translate-x-1/2 rounded-full bg-[radial-gradient(closest-side,var(--accent-glow),transparent)] blur-3xl" />
                    <p className="relative font-mono text-[11px] uppercase tracking-[0.24em] text-primary">BEGIN YOUR STUDIO</p>
                    <h2 className="relative mx-auto mt-4 max-w-2xl font-serif text-3xl font-medium tracking-[-0.025em] text-foreground sm:text-[44px] sm:leading-[1.15]">现在就免费生成你的第一幅作品。</h2>
                    <p className="relative mx-auto mt-4 max-w-md text-sm leading-6 text-muted-foreground">无需繁琐部署，打开浏览器即可使用 GPT Image 2、可灵视频与无限画布。</p>
                    <div className="relative mt-9 flex flex-wrap items-center justify-center gap-3">
                        <Link href="/image" prefetch={false} className="inline-flex h-11 items-center gap-2 rounded-full bg-primary px-7 text-sm font-medium text-primary-foreground transition hover:opacity-90">
                            <span>免费开始生图</span>
                            <ArrowUpRight className="size-4" />
                        </Link>
                        <Link href="/canvas" prefetch={false} className="inline-flex h-11 items-center gap-2 rounded-full border border-border-strong bg-background px-6 text-sm font-medium text-foreground transition hover:bg-muted">
                            <Layers3 className="size-4 text-primary" />
                            <span>打开无限画布</span>
                        </Link>
                    </div>
                </div>
            </motion.section>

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
