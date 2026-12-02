import { ArrowUpRight, Home, LogIn } from "lucide-react";
import Link from "next/link";

export default function NotFound() {
    return (
        <div className="flex h-dvh flex-col overflow-hidden bg-background text-foreground">
            <main className="relative flex h-full min-h-0 items-center justify-center overflow-y-auto px-6 py-12">
                <section className="w-full max-w-md rounded-2xl border border-border bg-card px-8 py-12 text-center">
                    <p className="font-mono text-xs uppercase tracking-[0.26em] text-primary">ERROR · 404</p>
                    <div className="mt-4 font-serif text-7xl font-medium leading-none tracking-[-0.04em] text-foreground">404</div>
                    <h1 className="mt-5 font-serif text-2xl font-medium tracking-[-0.02em] text-foreground">未找到该展厅页面</h1>
                    <p className="mt-3 text-sm leading-6 text-muted-foreground">这个地址没有对应的页面，可能已经迁移或合并到了其他创作入口。</p>
                    <div className="mt-8 flex flex-wrap justify-center gap-3">
                        <Link href="/" className="inline-flex h-10 items-center gap-2 rounded-full bg-foreground px-5 text-sm font-medium text-background transition hover:opacity-90">
                            <Home className="size-4" />
                            <span>返回首页</span>
                            <ArrowUpRight className="size-3.5" />
                        </Link>
                        <Link href="/login" className="inline-flex h-10 items-center gap-2 rounded-full border border-border bg-background px-5 text-sm font-medium text-foreground transition hover:border-border-strong hover:bg-muted">
                            <LogIn className="size-4" />
                            <span>前往登录</span>
                        </Link>
                    </div>
                </section>
            </main>
        </div>
    );
}
