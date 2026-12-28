"use client";

import { App, Button, Form, Input } from "antd";
import { ArrowLeft, Sparkles } from "lucide-react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useEffect, useState } from "react";

import { AnimatedThemeToggler } from "@/components/ui/animated-theme-toggler";
import { resetPassword, sendPasswordResetEmailCode, sendRegistrationEmailCode } from "@/services/api/auth";
import { useConfigStore } from "@/stores/use-config-store";
import { useThemeStore } from "@/stores/use-theme-store";
import { useUserStore } from "@/stores/use-user-store";

import { LoginChallenge } from "./components/login-challenge";

type LoginFormValues = {
    username: string;
    email?: string;
    code?: string;
    password: string;
    confirmPassword?: string;
    referralCode?: string;
};

const highlights = [
    { index: "01", text: "GPT Image 2 免费文生图、图生图与精细改图" },
    { index: "02", text: "无限画布串联参考图、多图比稿与批量交付" },
    { index: "03", text: "可灵 Kling 免费生成质感短视频与商业成片" },
];

const ambientMosaic = [
    "/home-gallery/home-v3-01.webp",
    "/home-gallery/home-v3-02.webp",
    "/home-gallery/home-v3-03.webp",
    "/home-gallery/home-v3-04.webp",
    "/home-gallery/home-v3-05.webp",
    "/home-gallery/home-v3-06.webp",
    "/home-gallery/home-v3-07.webp",
    "/home-gallery/home-v3-08.webp",
];

const inputClass = "!h-11 !rounded-xl";

// 仅放行站内相对路径，拦截开放重定向。浏览器会忽略 URL 中的 Tab/换行/回车，并把
// //host 或 /\host 解析为协议相对的跨站地址，因此先剥离控制字符，再拒绝 // 与 /\ 前缀。
function safeRedirect(value: string | null): string {
    const cleaned = (value ?? "").replace(/[\t\n\r]/g, "");
    if (!cleaned.startsWith("/") || cleaned.startsWith("//") || cleaned.startsWith("/\\")) {
        return "/";
    }
    return cleaned;
}

export default function LoginPage() {
    return (
        <Suspense fallback={null}>
            <LoginContent />
        </Suspense>
    );
}

function LoginContent() {
    const { message } = App.useApp();
    const [form] = Form.useForm<LoginFormValues>();
    const router = useRouter();
    const searchParams = useSearchParams();
    const theme = useThemeStore((state) => state.theme);
    const setTheme = useThemeStore((state) => state.setTheme);
    const login = useUserStore((state) => state.login);
    const register = useUserStore((state) => state.register);
    const isLoading = useUserStore((state) => state.isLoading);
    const allowRegister = useConfigStore((state) => state.publicSettings?.auth?.allowRegister !== false);
    const emailDomainRestriction = useConfigStore((state) => state.publicSettings?.auth?.emailDomainRestriction === true);
    const emailDomains = useConfigStore((state) => state.publicSettings?.auth?.emailDomains);
    const [mode, setMode] = useState<"login" | "register" | "reset">("login");
    const [isSendingCode, setIsSendingCode] = useState(false);
    const [isResettingPassword, setIsResettingPassword] = useState(false);
    const [codeCountdown, setCodeCountdown] = useState(0);
    const redirect = safeRedirect(searchParams.get("redirect"));
    const referralFromUrl = (searchParams.get("ref") || searchParams.get("referralCode") || "").trim().toUpperCase();
    const isRegister = mode === "register";
    const isReset = mode === "reset";
    const isCompact = isRegister || isReset;
    const [challenge, setChallenge] = useState<string | null>("");
    const [challengeAttempt, setChallengeAttempt] = useState(0);

    useEffect(() => {
        if (referralFromUrl && isRegister && !form.getFieldValue("referralCode")) form.setFieldValue("referralCode", referralFromUrl);
    }, [form, isRegister, referralFromUrl]);

    useEffect(() => {
        if (!allowRegister && isRegister) setMode("login");
    }, [allowRegister, isRegister]);

    useEffect(() => {
        if (codeCountdown <= 0) return;
        const timer = window.setTimeout(() => setCodeCountdown((value) => value - 1), 1000);
        return () => window.clearTimeout(timer);
    }, [codeCountdown]);

    const inputHeightClass = isCompact ? "!h-10 !rounded-xl" : inputClass;

    const switchMode = (next: "login" | "register" | "reset") => {
        if (next === mode) return;
        const currentUsername = (form.getFieldValue("username") || "").trim();
        setMode(next);
        setCodeCountdown(0);
        if (next === "login" || next === "reset") {
            setChallenge((current) => (current === null ? null : ""));
            setChallengeAttempt((value) => value + 1);
        }
        form.resetFields();
        if (next === "register" && referralFromUrl) {
            form.setFieldValue("referralCode", referralFromUrl);
        }
        if (next === "reset" && currentUsername.includes("@")) {
            form.setFieldValue("email", currentUsername);
        }
    };

    const sendCode = async () => {
        let attemptedResetSend = false;
        try {
            const { email } = await form.validateFields(["email"]);
            if (isReset && challenge === "") {
                message.error("请先完成人机验证");
                return;
            }
            setIsSendingCode(true);
            if (isReset) {
                attemptedResetSend = true;
                await sendPasswordResetEmailCode(email || "", challenge ?? undefined);
                setCodeCountdown(60);
                message.success("如果该邮箱已注册且可自助找回，验证码已发送，请检查邮箱");
            } else {
                await sendRegistrationEmailCode(email || "");
                setCodeCountdown(60);
                message.success("验证码已发送，请检查邮箱");
            }
        } catch (error) {
            if (error instanceof Error) message.error(error.message);
        } finally {
            setIsSendingCode(false);
            if (attemptedResetSend && challenge !== null) {
                setChallenge("");
                setChallengeAttempt((value) => value + 1);
            }
        }
    };

    const submit = async (values: LoginFormValues) => {
        if (isReset) {
            if (values.password !== values.confirmPassword) {
                message.error("两次输入的密码不一致");
                return;
            }
            setIsResettingPassword(true);
            try {
                await resetPassword({ email: values.email || "", code: values.code || "", newPassword: values.password });
                message.success("密码已重置，请使用新密码登录");
                const resetEmail = (values.email || "").trim();
                setMode("login");
                setCodeCountdown(0);
                setChallenge((current) => (current === null ? null : ""));
                setChallengeAttempt((value) => value + 1);
                form.resetFields();
                if (resetEmail) form.setFieldValue("username", resetEmail);
            } catch (error) {
                message.error(error instanceof Error ? error.message : "重置密码失败");
            } finally {
                setIsResettingPassword(false);
            }
            return;
        }
        try {
            if (isRegister && !allowRegister) {
                message.error("当前未开放注册");
                return;
            }
            if (isRegister && values.password !== values.confirmPassword) {
                message.error("两次输入的密码不一致");
                return;
            }
            const user = isRegister
                ? await register({ username: values.username, email: values.email || "", code: values.code || "", password: values.password, referralCode: values.referralCode?.trim() || referralFromUrl || undefined })
                : await login({ username: values.username, password: values.password, turnstileToken: challenge ?? undefined });
            message.success(isRegister ? "注册成功" : "登录成功");
            router.replace(redirect);
            router.refresh();
            if ((redirect === "/admin" || redirect.startsWith("/admin/")) && user.role !== "admin") router.replace("/");
        } catch (error) {
            message.error(error instanceof Error ? error.message : "登录失败");
        } finally {
            if (!isRegister && challenge !== null) {
                setChallenge("");
                setChallengeAttempt((value) => value + 1);
            }
        }
    };

    return (
        <main className="relative flex h-full min-h-0 flex-col overflow-y-auto bg-background px-4 py-6 text-foreground sm:px-8 sm:py-8">
            <div aria-hidden className="pointer-events-none fixed inset-0 overflow-hidden">
                <div className="grid size-full scale-105 grid-cols-2 gap-3 opacity-[0.08] blur-[2px] dark:opacity-[0.14] sm:grid-cols-4">
                    {ambientMosaic.map((src) => (
                        <div key={src} className="overflow-hidden rounded-2xl">
                            {/* eslint-disable-next-line @next/next/no-img-element */}
                            <img src={src} alt="" className="size-full object-cover" />
                        </div>
                    ))}
                </div>
                <div className="absolute inset-0 bg-[radial-gradient(ellipse_70%_60%_at_50%_15%,rgba(139,92,246,0.22),transparent_70%),linear-gradient(180deg,color-mix(in_srgb,var(--background)_75%,transparent)_0%,var(--background)_92%)]" />
            </div>

            <div className="relative z-10 mx-auto mb-5 flex w-full max-w-[980px] shrink-0 items-center justify-between">
                <Link
                    href="/"
                    prefetch={false}
                    className="inline-flex items-center gap-2 rounded-full border border-border bg-card/80 px-3.5 py-1.5 text-xs font-medium text-muted-foreground backdrop-blur-md transition hover:border-primary/40 hover:text-foreground"
                >
                    <ArrowLeft className="size-3.5" />
                    <span>返回首页</span>
                </Link>
                <AnimatedThemeToggler
                    theme={theme}
                    onThemeChange={setTheme}
                    className="inline-flex size-9 items-center justify-center rounded-full border border-border bg-card/80 text-muted-foreground backdrop-blur-md transition hover:border-primary/40 hover:text-foreground [&_svg]:size-4"
                    aria-label={theme === "dark" ? "切换到浅色主题" : "切换到深色主题"}
                    title={theme === "dark" ? "切换到浅色主题" : "切换到深色主题"}
                />
            </div>

            <section className="studio-glass relative z-10 mx-auto my-auto grid w-full max-w-[980px] shrink-0 overflow-hidden rounded-[28px] lg:grid-cols-[1.02fr_0.98fr]">
                <aside className="relative hidden min-h-[580px] flex-col justify-between overflow-hidden bg-[#090912] px-10 py-10 text-white lg:flex">
                    {/* eslint-disable-next-line @next/next/no-img-element */}
                    <img src="/home-gallery/home-v3-01.webp" alt="" className="pointer-events-none absolute inset-0 size-full object-cover opacity-40" />
                    <div aria-hidden className="pointer-events-none absolute inset-0 bg-[radial-gradient(circle_at_20%_15%,rgba(139,92,246,0.38),transparent_55%),linear-gradient(180deg,rgba(9,9,18,0.72)_0%,rgba(9,9,18,0.6)_46%,rgba(7,7,14,0.94)_100%)]" />

                    <Link href="/" prefetch={false} className="relative inline-flex items-center gap-3 self-start">
                        {/* eslint-disable-next-line @next/next/no-img-element */}
                        <img src="/brand-mark.png" alt="" className="size-9 rounded-xl object-cover ring-1 ring-white/20" />
                        <span className="text-lg font-bold tracking-[-0.02em] text-white">幻图</span>
                        <span className="rounded-full border border-white/15 bg-white/10 px-2 py-0.5 font-mono text-[10px] uppercase tracking-[0.18em] text-white/80 backdrop-blur-md">STUDIO</span>
                    </Link>

                    <div className="relative my-auto py-8">
                        <div className="inline-flex items-center gap-1.5 rounded-full border border-[#c084fc]/35 bg-[#c084fc]/15 px-3 py-1 font-mono text-[11px] uppercase tracking-[0.18em] text-[#d8b4fe]">
                            <Sparkles className="size-3" />
                            <span>AI VISUAL STUDIO</span>
                        </div>
                        <h1 className="mt-5 max-w-[320px] text-[36px] font-bold leading-[1.18] tracking-[-0.03em] text-white">
                            一句话，
                            <br />
                            展开你的无限画廊
                        </h1>
                        <ul className="mt-8 flex flex-col gap-3.5 border-t border-white/12 pt-7 text-[13px] leading-6 text-white/80">
                            {highlights.map((item) => (
                                <li key={item.index} className="flex items-baseline gap-3">
                                    <span className="font-mono text-[11px] font-semibold tabular-nums text-[#c084fc]">{item.index}</span>
                                    <span>{item.text}</span>
                                </li>
                            ))}
                        </ul>
                    </div>

                    <div className="relative flex items-center justify-between border-t border-white/12 pt-5 font-mono text-[10px] tracking-[0.2em] text-white/50">
                        <span>IMAGE · VIDEO · CANVAS</span>
                        <span>FREE TO START</span>
                    </div>
                </aside>

                <div className={`flex flex-col justify-center bg-card/65 px-6 sm:px-10 ${isCompact ? "py-7 lg:py-8" : "py-9 lg:py-11"}`}>
                    <Link href="/" prefetch={false} className="mb-5 inline-flex items-center gap-2.5 self-start lg:hidden">
                        {/* eslint-disable-next-line @next/next/no-img-element */}
                        <img src="/brand-mark.png" alt="" className="size-8 rounded-xl object-cover ring-1 ring-border" />
                        <span className="text-base font-bold tracking-[-0.02em]">幻图</span>
                    </Link>

                    {isReset ? (
                        <button type="button" onClick={() => switchMode("login")} className="mb-4 inline-flex cursor-pointer items-center gap-1.5 self-start text-muted-foreground transition hover:text-foreground">
                            <ArrowLeft className="size-3.5" />
                            <span className="text-xs font-medium">返回登录</span>
                        </button>
                    ) : allowRegister ? (
                        <div className={`grid grid-cols-2 rounded-full border border-border bg-surface-2/80 p-1 ${isRegister ? "mb-4" : "mb-6"}`}>
                            <button
                                type="button"
                                onClick={() => switchMode("login")}
                                className={`h-9 cursor-pointer rounded-full transition ${!isRegister ? "bg-card text-foreground shadow-sm ring-1 ring-border" : "text-muted-foreground hover:text-foreground"}`}
                            >
                                <span className="text-xs font-semibold">登录账号</span>
                            </button>
                            <button
                                type="button"
                                onClick={() => switchMode("register")}
                                className={`h-9 cursor-pointer rounded-full transition ${isRegister ? "bg-card text-foreground shadow-sm ring-1 ring-border" : "text-muted-foreground hover:text-foreground"}`}
                            >
                                <span className="text-xs font-semibold">免费注册</span>
                            </button>
                        </div>
                    ) : null}

                    <div className={isCompact ? "mb-4" : "mb-6"}>
                        <h2 className="text-2xl font-bold tracking-[-0.03em] text-foreground">{isReset ? "重置登录密码" : isRegister ? "创建你的创作账号" : "欢迎回到幻图"}</h2>
                        <p className="mt-1.5 text-sm text-muted-foreground">{isReset ? "通过注册邮箱接收验证码，重置后其他设备需重新登录。" : isRegister ? "几秒钟完成注册，即刻进入 AI 生图、视频与无限画布。" : "登录后继续你的视觉创作与云端画布项目。"}</p>
                    </div>

                    <Form<LoginFormValues>
                        key={mode}
                        form={form}
                        layout="vertical"
                        requiredMark={false}
                        onFinish={submit}
                        className={`${isCompact ? "[&_.ant-form-item]:!mb-3" : "[&_.ant-form-item]:!mb-4"} [&_.ant-form-item-extra]:!mt-1 [&_.ant-form-item-extra]:!text-xs [&_.ant-form-item-label]:!pb-1 [&_.ant-form-item-label>label]:!h-auto [&_.ant-form-item-label>label]:!text-[13px] [&_.ant-form-item-label>label]:!text-muted-foreground`}
                    >
                        {isRegister ? (
                            <>
                                <div className="grid sm:grid-cols-2 sm:gap-3">
                                    <Form.Item name="username" label="用户名" rules={[{ required: true, message: "请输入用户名" }]}>
                                        <Input className={inputHeightClass} autoComplete="off" placeholder="设置用户名" />
                                    </Form.Item>
                                    <Form.Item name="referralCode" label="邀请码（可选）">
                                        <Input className={inputHeightClass} maxLength={32} autoComplete="off" placeholder="选填，如 A1B2C3D4" />
                                    </Form.Item>
                                </div>
                                <Form.Item
                                    name="email"
                                    label="电子邮箱"
                                    extra={emailDomainRestriction && emailDomains?.length ? `支持：${emailDomains.join("、")}` : "用于接收注册验证码"}
                                    rules={[
                                        { required: true, message: "请输入电子邮箱" },
                                        { type: "email", message: "请输入有效的电子邮箱" },
                                    ]}
                                >
                                    <Input className={inputHeightClass} autoComplete="email" placeholder="name@example.com" />
                                </Form.Item>
                                <Form.Item label="邮箱验证码">
                                    <div className="flex gap-2">
                                        <Form.Item
                                            name="code"
                                            noStyle
                                            rules={[
                                                { required: true, message: "请输入邮箱验证码" },
                                                { pattern: /^\d{6}$/, message: "请输入 6 位数字验证码" },
                                            ]}
                                        >
                                            <Input className={`flex-1 ${inputHeightClass}`} inputMode="numeric" autoComplete="one-time-code" maxLength={6} placeholder="6 位验证码" />
                                        </Form.Item>
                                        <Button htmlType="button" className="!h-10 shrink-0 !rounded-xl" loading={isSendingCode} disabled={codeCountdown > 0} onClick={() => void sendCode()}>
                                            {codeCountdown > 0 ? `${codeCountdown} 秒后重发` : "发送验证码"}
                                        </Button>
                                    </div>
                                </Form.Item>
                            </>
                        ) : isReset ? (
                            <>
                                <Form.Item
                                    name="email"
                                    label="电子邮箱"
                                    extra="仅支持已绑定邮箱的普通账号自助找回"
                                    rules={[
                                        { required: true, message: "请输入电子邮箱" },
                                        { type: "email", message: "请输入有效的电子邮箱" },
                                    ]}
                                >
                                    <Input className={inputHeightClass} autoComplete="email" placeholder="name@example.com" />
                                </Form.Item>
                                <LoginChallenge key={`reset-${challengeAttempt}`} action="password_reset" onChange={setChallenge} />
                                <Form.Item label="邮箱验证码">
                                    <div className="flex gap-2">
                                        <Form.Item
                                            name="code"
                                            noStyle
                                            rules={[
                                                { required: true, message: "请输入邮箱验证码" },
                                                { pattern: /^\d{6}$/, message: "请输入 6 位数字验证码" },
                                            ]}
                                        >
                                            <Input className={`flex-1 ${inputHeightClass}`} inputMode="numeric" autoComplete="one-time-code" maxLength={6} placeholder="6 位验证码" />
                                        </Form.Item>
                                        <Button htmlType="button" className="!h-10 shrink-0 !rounded-xl" loading={isSendingCode} disabled={codeCountdown > 0 || challenge === ""} onClick={() => void sendCode()}>
                                            {codeCountdown > 0 ? `${codeCountdown} 秒后重发` : "发送验证码"}
                                        </Button>
                                    </div>
                                </Form.Item>
                            </>
                        ) : (
                            <Form.Item name="username" label="账号" rules={[{ required: true, message: "请输入用户名或邮箱" }]}>
                                <Input className={inputHeightClass} autoComplete="username" placeholder="用户名或邮箱" />
                            </Form.Item>
                        )}
                        <Form.Item name="password" label={isReset ? "新密码" : "密码"} rules={[{ required: true, message: isReset ? "请输入新密码" : "请输入密码" }, ...(isRegister || isReset ? [{ min: 12, message: "密码至少 12 个字符" }] : [])]}>
                            <Input.Password className={inputHeightClass} autoComplete={isRegister || isReset ? "new-password" : "current-password"} placeholder={isRegister || isReset ? "至少 12 个字符，避免常见弱密码" : "输入密码"} />
                        </Form.Item>
                        {!isRegister && !isReset ? (
                            <div className="-mt-2 mb-3 flex justify-end">
                                <button type="button" onClick={() => switchMode("reset")} className="cursor-pointer text-muted-foreground transition hover:text-primary">
                                    <span className="text-xs font-medium">忘记密码？</span>
                                </button>
                            </div>
                        ) : null}
                        {isRegister || isReset ? (
                            <Form.Item name="confirmPassword" label={isReset ? "确认新密码" : "确认密码"} rules={[{ required: true, message: isReset ? "请再次输入新密码" : "请再次输入密码" }]}>
                                <Input.Password className={inputHeightClass} autoComplete="new-password" placeholder={isReset ? "再次输入新密码" : "再次输入密码"} />
                            </Form.Item>
                        ) : null}
                        {!isRegister && !isReset ? <LoginChallenge key={`login-${challengeAttempt}`} action="login" onChange={setChallenge} /> : null}
                        <button
                            type="submit"
                            disabled={isLoading || isResettingPassword || (!isRegister && !isReset && challenge === "")}
                            className="studio-gradient-btn mt-1.5 flex h-11 w-full cursor-pointer items-center justify-center rounded-full transition disabled:cursor-not-allowed disabled:opacity-45"
                        >
                            <span className="text-sm font-semibold">{isLoading || isResettingPassword ? "处理中..." : isReset ? "重置密码" : isRegister ? "创建账号" : "登录进入"}</span>
                        </button>
                    </Form>

                    {!isReset && !allowRegister ? <p className="mt-7 border-t border-border pt-5 text-center text-xs text-muted-foreground">当前未开放自助注册，请联系管理员开通账号</p> : null}
                </div>
            </section>
        </main>
    );
}
