"use client";

import { App, Button, Form, Input, Space } from "antd";
import { ArrowLeft } from "lucide-react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useEffect, useState } from "react";

import { AnimatedThemeToggler } from "@/components/ui/animated-theme-toggler";
import { sendRegistrationEmailCode } from "@/services/api/auth";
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

const inputClass = "!h-11 !rounded-[10px]";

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
    const [mode, setMode] = useState<"login" | "register">("login");
    const [isSendingCode, setIsSendingCode] = useState(false);
    const [codeCountdown, setCodeCountdown] = useState(0);
    const redirect = safeRedirect(searchParams.get("redirect"));
    const referralFromUrl = (searchParams.get("ref") || searchParams.get("referralCode") || "").trim().toUpperCase();
    const isRegister = mode === "register";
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

    const sendCode = async () => {
        try {
            const { email } = await form.validateFields(["email"]);
            setIsSendingCode(true);
            await sendRegistrationEmailCode(email || "");
            setCodeCountdown(60);
            message.success("验证码已发送，请检查邮箱");
        } catch (error) {
            if (error instanceof Error) message.error(error.message);
        } finally {
            setIsSendingCode(false);
        }
    };

    const submit = async (values: LoginFormValues) => {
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
        <main className="relative flex h-full min-h-0 flex-col overflow-y-auto bg-background px-4 py-6 text-foreground sm:px-8 sm:py-10">
            <div aria-hidden className="pointer-events-none fixed inset-0 overflow-hidden">
                <div className="absolute -top-40 right-[12%] size-[520px] rounded-full bg-[radial-gradient(closest-side,var(--accent-glow),transparent)] blur-3xl" />
                <div className="absolute -bottom-32 left-[8%] size-[420px] rounded-full bg-[radial-gradient(closest-side,var(--accent-soft),transparent)] blur-3xl opacity-60" />
            </div>

            <div className="relative mx-auto mb-6 flex w-full max-w-[1000px] items-center justify-between">
                <Link href="/" prefetch={false} className="inline-flex items-center gap-2 text-xs font-medium text-muted-foreground transition hover:text-foreground">
                    <ArrowLeft className="size-3.5" />
                    <span>返回展厅首页</span>
                </Link>
                <AnimatedThemeToggler
                    theme={theme}
                    onThemeChange={setTheme}
                    className="inline-flex size-8 items-center justify-center rounded-full border border-border bg-card text-muted-foreground transition hover:border-border-strong hover:text-foreground [&_svg]:size-4"
                    aria-label={theme === "dark" ? "切换到浅色主题" : "切换到深色主题"}
                    title={theme === "dark" ? "切换到浅色主题" : "切换到深色主题"}
                />
            </div>

            <section className="relative m-auto grid w-full max-w-[1000px] overflow-hidden rounded-[24px] border border-border bg-card shadow-[var(--shadow-gallery)] lg:grid-cols-[1.04fr_0.96fr]">
                <aside className="relative hidden min-h-[560px] flex-col justify-between overflow-hidden bg-[#1a1714] px-10 py-10 text-[#f4efe8] lg:flex">
                    {/* eslint-disable-next-line @next/next/no-img-element */}
                    <img src="/home-gallery/home-v3-01.webp" alt="" className="pointer-events-none absolute inset-0 size-full object-cover opacity-35" />
                    <div aria-hidden className="pointer-events-none absolute inset-0 bg-[linear-gradient(180deg,rgba(20,17,14,0.84)_0%,rgba(20,17,14,0.68)_46%,rgba(17,15,12,0.94)_100%)]" />
                    <Link href="/" prefetch={false} className="relative inline-flex items-center gap-3 self-start">
                        {/* eslint-disable-next-line @next/next/no-img-element */}
                        <img src="/brand-mark.png" alt="" className="size-8 rounded-full object-cover ring-1 ring-white/15" />
                        <span className="font-serif text-lg font-semibold tracking-[-0.02em] text-[#f4efe8]">幻图</span>
                        <span className="font-mono text-[10px] uppercase tracking-[0.22em] text-[#f4efe8]/50">STUDIO</span>
                    </Link>

                    <div className="relative my-auto py-8">
                        <p className="font-mono text-[11px] uppercase tracking-[0.24em] text-[#e37854]">ATELIER · 免费 AI 视觉创作</p>
                        <h1 className="mt-4 max-w-[300px] font-serif text-[36px] font-medium leading-[1.18] tracking-[-0.03em] text-[#f4efe8]">
                            一句话，
                            <br />
                            展开你的画廊。
                        </h1>
                        <ul className="mt-9 flex flex-col gap-4 border-t border-white/12 pt-7 text-[13px] leading-6 text-[#f4efe8]/78">
                            {highlights.map((item) => (
                                <li key={item.index} className="flex items-baseline gap-3">
                                    <span className="font-mono text-[11px] tabular-nums text-[#e37854]">{item.index}</span>
                                    <span>{item.text}</span>
                                </li>
                            ))}
                        </ul>
                    </div>

                    <div className="relative flex items-center justify-between border-t border-white/12 pt-5 font-mono text-[10px] tracking-[0.2em] text-[#f4efe8]/45">
                        <span>IMAGE · VIDEO · CANVAS</span>
                        <span>FREE TO START</span>
                    </div>
                </aside>

                <div className="flex flex-col justify-center px-6 py-9 sm:px-11 lg:py-11">
                    <Link href="/" prefetch={false} className="mb-8 inline-flex items-center gap-2.5 self-start lg:hidden">
                        {/* eslint-disable-next-line @next/next/no-img-element */}
                        <img src="/brand-mark.png" alt="" className="size-7 rounded-full object-cover ring-1 ring-border" />
                        <span className="font-serif text-base font-semibold">幻图</span>
                    </Link>
                    <div className="mb-7">
                        <p className="font-mono text-[11px] uppercase tracking-[0.22em] text-primary">{isRegister ? "NEW MEMBER" : "WELCOME BACK"}</p>
                        <h2 className="mt-2 font-serif text-[28px] font-medium tracking-[-0.02em] text-foreground">{isRegister ? "创建创作账号" : "欢迎回到幻图"}</h2>
                        <p className="mt-1.5 text-sm text-muted-foreground">{isRegister ? "几秒钟完成注册，即刻进入 AI 生图与画布。" : "登录后继续你的生图、视频与无限画布项目。"}</p>
                    </div>
                    <Form<LoginFormValues>
                        form={form}
                        layout="vertical"
                        requiredMark={false}
                        onFinish={submit}
                        className="[&_.ant-form-item]:!mb-4 [&_.ant-form-item-label>label]:!h-auto [&_.ant-form-item-label>label]:!text-[13px] [&_.ant-form-item-label>label]:!text-muted-foreground"
                    >
                        <Form.Item name="username" label={isRegister ? "用户名" : "账号"} rules={[{ required: true, message: isRegister ? "请输入用户名" : "请输入用户名或邮箱" }]}>
                            <Input className={inputClass} autoComplete="username" placeholder={isRegister ? "设置用户名" : "用户名或邮箱"} />
                        </Form.Item>
                        {isRegister ? (
                            <>
                                <Form.Item
                                    name="email"
                                    label="电子邮箱"
                                    extra={emailDomainRestriction && emailDomains?.length ? `支持：${emailDomains.join("、")}` : "用于接收注册验证码"}
                                    rules={[
                                        { required: true, message: "请输入电子邮箱" },
                                        { type: "email", message: "请输入有效的电子邮箱" },
                                    ]}
                                >
                                    <Input className={inputClass} autoComplete="email" placeholder="name@example.com" />
                                </Form.Item>
                                <Form.Item label="邮箱验证码">
                                    <Space.Compact block>
                                        <Form.Item
                                            name="code"
                                            noStyle
                                            rules={[
                                                { required: true, message: "请输入邮箱验证码" },
                                                { pattern: /^\d{6}$/, message: "请输入 6 位数字验证码" },
                                            ]}
                                        >
                                            <Input className={inputClass} inputMode="numeric" autoComplete="one-time-code" maxLength={6} placeholder="6 位验证码" />
                                        </Form.Item>
                                        <Button htmlType="button" className="!h-11" loading={isSendingCode} disabled={codeCountdown > 0} onClick={() => void sendCode()}>
                                            {codeCountdown > 0 ? `${codeCountdown} 秒后重发` : "发送验证码"}
                                        </Button>
                                    </Space.Compact>
                                </Form.Item>
                                <Form.Item name="referralCode" label="邀请码（可选）" extra="填写邀请人的邀请码，注册后将自动建立邀请关系">
                                    <Input className={inputClass} maxLength={32} autoComplete="off" placeholder="例如：A1B2C3D4" />
                                </Form.Item>
                            </>
                        ) : null}
                        <Form.Item name="password" label="密码" rules={[{ required: true, message: "请输入密码" }]}>
                            <Input.Password className={inputClass} autoComplete={isRegister ? "new-password" : "current-password"} placeholder={isRegister ? "至少 12 个字符，避免常见弱密码" : "输入密码"} />
                        </Form.Item>
                        {isRegister ? (
                            <Form.Item name="confirmPassword" label="确认密码" rules={[{ required: true, message: "请再次输入密码" }]}>
                                <Input.Password className={inputClass} autoComplete="new-password" placeholder="再次输入密码" />
                            </Form.Item>
                        ) : null}
                        {!isRegister ? <LoginChallenge key={challengeAttempt} onChange={setChallenge} /> : null}
                        <Button block htmlType="submit" disabled={!isRegister && challenge === ""} loading={isLoading} className="!mt-2 !h-11 !rounded-full !border-0 !bg-foreground !font-medium !text-background hover:!opacity-90">
                            {isRegister ? "创建账号" : "登录进入"}
                        </Button>
                    </Form>
                    <p className="mt-8 border-t border-border pt-6 text-center text-sm text-muted-foreground">
                        {isRegister ? "已有账号？" : "还没有账号？"}
                        {allowRegister ? (
                            <button type="button" className="ml-1.5 text-primary underline underline-offset-[5px] transition hover:opacity-80" onClick={() => setMode(isRegister ? "login" : "register")}>
                                <span className="text-sm font-semibold">{isRegister ? "直接登录" : "免费注册"}</span>
                            </button>
                        ) : (
                            <span className="ml-1.5">请联系管理员开通</span>
                        )}
                    </p>
                </div>
            </section>
        </main>
    );
}
