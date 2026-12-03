"use client";

import { useQuery } from "@tanstack/react-query";
import { Button, Empty, Skeleton, theme } from "antd";
import dayjs from "dayjs";
import { Activity, AlertTriangle, Maximize2, Minimize2, Users, UserPlus, Wallet, Zap } from "lucide-react";
import { motion, useReducedMotion } from "motion/react";
import type { ReactNode } from "react";
import { useEffect, useRef, useState } from "react";

import { fetchAdminDashboard, type AdminDashboardSeriesPoint, type AdminGenerationTask } from "@/services/api/admin";
import { useUserStore } from "@/stores/use-user-store";

import { FailureGauge, RankBars, Sparkline, StackedMix, TrendArea, withAlpha, type Slice } from "./dashboard-charts";

const metricIcons: Record<string, ReactNode> = {
    registrations: <UserPlus className="size-4" />,
    activeUsers: <Users className="size-4" />,
    tasks: <Activity className="size-4" />,
    consumedCredits: <Zap className="size-4" />,
    failureRate: <AlertTriangle className="size-4" />,
    rechargedCredits: <Wallet className="size-4" />,
};

const statusMeta = {
    running: { label: "运行中", tone: "warning" },
    success: { label: "成功", tone: "success" },
    failed: { label: "失败", tone: "error" },
} as const;

const modalityLabels: Record<string, string> = { image: "图片", video: "视频", text: "文本", audio: "音频" };

const placeholderMetrics = [
    { key: "registrations", label: "今日注册", value: 0 },
    { key: "activeUsers", label: "今日活跃", value: 0 },
    { key: "tasks", label: "今日生成", value: 0 },
    { key: "consumedCredits", label: "算力消耗", value: 0 },
    { key: "failureRate", label: "失败率", value: 0 },
    { key: "rechargedCredits", label: "兑换充值", value: 0 },
];

export default function AdminDashboardPage() {
    const { token } = theme.useToken();
    const reducedMotion = useReducedMotion();
    const authToken = useUserStore((state) => state.token);
    const screenRef = useRef<HTMLElement>(null);
    const [clock, setClock] = useState(() => dayjs());
    const [fullscreen, setFullscreen] = useState(false);
    const query = useQuery({
        queryKey: ["admin-dashboard", authToken],
        queryFn: () => fetchAdminDashboard(authToken),
        enabled: Boolean(authToken),
        refetchInterval: 30000,
    });
    const data = query.data;
    const hourly = data?.hourly || emptyHourly();
    const todayTasks = hourly.reduce((sum, item) => sum + item.tasks, 0);
    const todaySuccess = hourly.reduce((sum, item) => sum + item.success, 0);
    const todayFailed = hourly.reduce((sum, item) => sum + item.failed, 0);
    const todayCredits = data?.metrics.find((item) => item.key === "consumedCredits")?.value || 0;
    const healthRate = todayTasks ? Math.round((todaySuccess * 100) / todayTasks) : 0;
    const running = data?.statuses.find((item) => item.name === "运行中")?.value || 0;
    const statusColors: Record<string, string> = { 成功: token.colorSuccess, 失败: token.colorError, 运行中: token.colorWarning };
    const modalitySlices = toSlices(data?.modalities || [], [token.colorPrimary, token.colorSuccess, token.colorWarning, token.colorError]);

    useEffect(() => {
        const timer = window.setInterval(() => setClock(dayjs()), 1000);
        return () => window.clearInterval(timer);
    }, []);

    useEffect(() => {
        const onChange = () => setFullscreen(Boolean(document.fullscreenElement));
        document.addEventListener("fullscreenchange", onChange);
        return () => document.removeEventListener("fullscreenchange", onChange);
    }, []);

    const toggleFullscreen = () => {
        if (document.fullscreenElement) {
            void document.exitFullscreen();
            return;
        }
        void screenRef.current?.requestFullscreen();
    };

    return (
        <main ref={screenRef} className="min-h-full w-full p-6" style={{ backgroundColor: token.colorBgLayout }}>
            <div className="mx-auto flex max-w-[1600px] flex-col gap-5">
                <header className="flex flex-wrap items-end justify-between gap-4 border-b pb-5" style={{ borderColor: token.colorBorderSecondary }}>
                    <div>
                        <div className="flex items-center gap-2 font-mono text-[11px] uppercase tracking-[0.18em]" style={{ color: token.colorPrimary }}>
                            <span className="size-2 rounded-full shadow-[0_0_8px_currentColor]" style={{ background: token.colorSuccess, color: token.colorSuccess }} />
                            <span>LIVE TELEMETRY · 今日 24 小时</span>
                        </div>
                        <h2 className="mt-2 text-2xl font-bold tracking-[-0.03em]" style={{ color: token.colorText }}>
                            今日运营总览
                        </h2>
                    </div>

                    <div className="flex flex-wrap items-center gap-3">
                        <div className="flex items-center gap-3 rounded-full border px-4 py-1.5 font-mono text-xs tabular-nums" style={{ background: token.colorBgContainer, borderColor: token.colorBorderSecondary, color: token.colorTextSecondary }}>
                            <span>运行 {running}</span>
                            <span style={{ color: token.colorBorder }}>·</span>
                            <span>今日 {todayTasks.toLocaleString()} 次</span>
                            <span style={{ color: token.colorBorder }}>·</span>
                            <span>{todayCredits.toLocaleString()} 点</span>
                        </div>
                        <div className="hidden items-baseline gap-2 font-mono text-xs tabular-nums sm:flex" style={{ color: token.colorTextTertiary }}>
                            <span>{clock.format("YYYY.MM.DD")}</span>
                            <span className="text-sm font-semibold" style={{ color: token.colorText }}>
                                {clock.format("HH:mm:ss")}
                            </span>
                        </div>
                        <Button size="small" icon={fullscreen ? <Minimize2 className="size-3.5" /> : <Maximize2 className="size-3.5" />} onClick={toggleFullscreen}>
                            {fullscreen ? "退出全屏" : "全屏"}
                        </Button>
                    </div>
                </header>

                <section className="grid grid-cols-12 gap-4">
                    {(data?.metrics || placeholderMetrics).map((item, index) => (
                        <motion.div key={item.key} className="col-span-6 sm:col-span-4 2xl:col-span-2" initial={reducedMotion ? false : { opacity: 0, y: 8 }} animate={{ opacity: 1, y: 0 }} transition={{ delay: index * 0.04, duration: 0.35 }}>
                            <Panel>
                                <div className="flex items-start justify-between gap-2">
                                    <div className="min-w-0">
                                        <div className="flex items-center gap-2 text-xs font-medium" style={{ color: token.colorTextSecondary }}>
                                            <span className="grid size-6 shrink-0 place-items-center rounded-lg" style={{ background: withAlpha(token.colorPrimary, 0.1), color: token.colorPrimary }}>
                                                {metricIcons[item.key]}
                                            </span>
                                            <span className="truncate">{item.label}</span>
                                        </div>
                                        <div className="mt-3.5 font-mono text-[28px] font-semibold leading-none tabular-nums" style={{ color: token.colorText }}>
                                            {query.isLoading ? <Skeleton.Button active size="small" /> : item.key === "failureRate" ? `${item.value}%` : item.value.toLocaleString()}
                                        </div>
                                        <div className="mt-2.5 text-[11px] tabular-nums" style={{ color: token.colorTextTertiary }}>
                                            {item.key === "tasks" ? `成功 ${todaySuccess} · 失败 ${todayFailed}` : item.key === "failureRate" ? `失败 ${todayFailed} 次` : "今日口径"}
                                        </div>
                                    </div>
                                    {item.key === "tasks" || item.key === "consumedCredits" || item.key === "failureRate" ? (
                                        <div className="pt-1">
                                            <Sparkline
                                                values={hourly.map((point) => (item.key === "consumedCredits" ? point.credits : item.key === "failureRate" ? point.failed : point.tasks))}
                                                color={item.key === "failureRate" ? token.colorError : item.key === "consumedCredits" ? token.colorWarning : token.colorPrimary}
                                            />
                                        </div>
                                    ) : null}
                                </div>
                            </Panel>
                        </motion.div>
                    ))}
                </section>

                <section className="grid grid-cols-12 gap-4">
                    <Panel className="col-span-12 min-h-[320px] xl:col-span-8" title="今日生成趋势" subtitle="按小时统计总任务与成功趋势">
                        <div className="h-[260px]">
                            <TrendArea points={hourly} />
                        </div>
                    </Panel>
                    <Panel className="col-span-12 min-h-[320px] xl:col-span-4" title="健康度 · 今日" subtitle="成功率与状态分布">
                        <div className="flex h-full flex-col items-center justify-center gap-4">
                            <FailureGauge percent={healthRate} label="今日成功率" />
                            <div className="grid w-full grid-cols-3 divide-x border-t pt-3 text-center text-xs" style={{ borderColor: token.colorBorderSecondary }}>
                                {(data?.statuses || []).map((item) => (
                                    <div key={item.name} style={{ borderColor: token.colorBorderSecondary }}>
                                        <div className="font-mono text-lg font-semibold tabular-nums" style={{ color: statusColors[item.name] || token.colorText }}>
                                            {item.value}
                                        </div>
                                        <div className="mt-0.5" style={{ color: token.colorTextTertiary }}>
                                            {item.name}
                                        </div>
                                    </div>
                                ))}
                            </div>
                        </div>
                    </Panel>
                </section>

                <section className="grid grid-cols-12 gap-4">
                    <Panel className="col-span-12 min-h-[250px] md:col-span-6 2xl:col-span-3" title="热门模型">
                        <RankBars items={data?.topModels || []} color={token.colorPrimary} empty="今日暂无模型请求" />
                    </Panel>
                    <Panel className="col-span-12 min-h-[250px] md:col-span-6 2xl:col-span-3" title="类型构成">
                        <StackedMix slices={modalitySlices} />
                    </Panel>
                    <Panel className="col-span-12 min-h-[250px] md:col-span-6 2xl:col-span-2" title="渠道错误">
                        <RankBars items={data?.channelErrors || []} color={token.colorError} empty="今日暂无渠道错误" />
                    </Panel>
                    <Panel className="col-span-12 min-h-[250px] md:col-span-6 2xl:col-span-4" title="实时任务">
                        <TaskStream tasks={data?.recentTasks || []} loading={query.isLoading} empty="暂无任务" />
                    </Panel>
                </section>
            </div>
        </main>
    );
}

function Panel({ title, subtitle, extra, children, className = "" }: { title?: string; subtitle?: string; extra?: ReactNode; children: ReactNode; className?: string }) {
    const { token } = theme.useToken();
    return (
        <section className={`flex min-h-0 flex-col overflow-hidden rounded-2xl border transition hover:border-primary/35 ${className}`} style={{ background: token.colorBgContainer, borderColor: token.colorBorderSecondary }}>
            {title ? (
                <header className="flex items-baseline justify-between gap-3 border-b px-5 py-3.5" style={{ borderColor: token.colorBorderSecondary }}>
                    <div className="flex items-baseline gap-2.5">
                        <span className="text-sm font-semibold" style={{ color: token.colorText }}>
                            {title}
                        </span>
                        {subtitle ? (
                            <span className="text-xs" style={{ color: token.colorTextTertiary }}>
                                {subtitle}
                            </span>
                        ) : null}
                    </div>
                    {extra}
                </header>
            ) : null}
            <div className={`min-h-0 flex-1 overflow-hidden ${title ? "p-5" : "p-4"}`}>{children}</div>
        </section>
    );
}

function TaskStream({ tasks, loading, empty }: { tasks: AdminGenerationTask[]; loading: boolean; empty: string }) {
    const { token } = theme.useToken();
    const tone = { success: token.colorSuccess, error: token.colorError, warning: token.colorWarning };
    if (loading) return <Skeleton active paragraph={{ rows: 4 }} title={false} />;
    if (!tasks.length) return <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={empty} />;
    return (
        <div className="thin-scrollbar flex h-[200px] min-h-0 flex-col divide-y overflow-auto" style={{ borderColor: token.colorBorderSecondary }}>
            {tasks.map((task) => {
                const meta = statusMeta[task.status] || statusMeta.running;
                const created = dayjs(task.createdAt);
                return (
                    <div
                        key={task.id}
                        className="grid grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-2.5 py-2 text-xs"
                        style={{
                            borderColor: token.colorBorderSecondary,
                            contentVisibility: "auto",
                            containIntrinsicSize: "auto 44px",
                        }}
                    >
                        <span className="size-1.5 rounded-full" style={{ background: tone[meta.tone] }} />
                        <div className="min-w-0">
                            <div className="truncate font-medium" style={{ color: token.colorText }}>
                                {task.model || "未知模型"}
                                <span className="ml-2 font-normal" style={{ color: token.colorTextTertiary }}>
                                    {modalityLabels[task.modality] || task.modality || task.path}
                                </span>
                            </div>
                            <div className="truncate text-[11px]" style={{ color: task.status === "failed" ? token.colorError : token.colorTextTertiary }}>
                                {task.status === "failed" ? task.errorMessage || "未返回错误信息" : `${task.channelName || "未分配渠道"} · ${task.credits} 点`}
                            </div>
                        </div>
                        <div className="text-right font-mono tabular-nums" style={{ color: token.colorTextSecondary }}>
                            <div>{created.isSame(dayjs(), "day") ? created.format("HH:mm:ss") : created.format("MM-DD HH:mm")}</div>
                            <div className="text-[11px]" style={{ color: tone[meta.tone] }}>
                                {meta.label}
                            </div>
                        </div>
                    </div>
                );
            })}
        </div>
    );
}

function toSlices(items: { name: string; value: number }[], palette: string[]): Slice[] {
    return items.filter((item) => item.value > 0).map((item, index) => ({ name: item.name, value: item.value, color: palette[index % palette.length] }));
}

function emptyHourly(): AdminDashboardSeriesPoint[] {
    return Array.from({ length: 24 }, (_, hour) => ({ label: `${String(hour).padStart(2, "0")}:00`, tasks: 0, success: 0, failed: 0, credits: 0 }));
}
