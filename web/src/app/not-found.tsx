import { ArrowUpRight, Home, LogIn } from "lucide-react";
import Link from "next/link";

export default function NotFound() {
    return (
        <div className="flex h-dvh flex-col overflow-hidden bg-background text-foreground">
            <main className="relative flex h-full min-h-0 items-center justify-center overflow-y-auto px-6 py-12">
                <div aria-hidden className="pointer-events-none absolute inset-0 overflow-hidden">
                    <div className="absolute left-1/2 top-1/2 size-[520px] -translate-x-1/2 -translate-y-1/2 rounded-full bg-[radial-gradient(closest-side,var(--accent-glow),transparent)] blur-3xl" />
                </div>
                <section className="studio-glass relative w-full max-w-md rounded-3xl px-8 py-12 text-center">
                    <p className="font-mono text-xs uppercase tracking-[0.26em] text-primary">404 · NOT FOUND</p>
                    <div className="mt-4 text-7xl font-bold leading-none tracking-[-0.06em] text-foreground">404</div>
                    <h1 className="mt-4 text-xl font-semibold tracking-[-0.02em] text-foreground">页面不存在</h1>
                    <p className="mt-2.5 text-sm leading-6 text-muted-foreground">这个地址没有对应的页面，可能已经迁移或合并到了其他入口。</p>
                    <div className="mt-8 flex flex-wrap justify-center gap-3">
                        <Link href="/" className="studio-gradient-btn inline-flex h-10 items-center gap-2 rounded-full px-5 text-sm font-medium transition">
                            <Home className="size-4" />
                            <span>返回首页</span>
                            <ArrowUpRight className="size-3.5" />
                        </Link>
                        <Link href="/login" className="inline-flex h-10 items-center gap-2 rounded-full border border-border-strong bg-card/60 px-5 text-sm font-medium text-foreground transition hover:bg-muted">
                            <LogIn className="size-4" />
                            <span>前往登录</span>
                        </Link>
                    </div>
                </section>
            </main>
        </div>
    );
}
