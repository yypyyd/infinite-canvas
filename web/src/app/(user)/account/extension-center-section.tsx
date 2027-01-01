"use client";

import { Card, Tag } from "antd";
import { Cpu, PlugZap, ShieldCheck } from "lucide-react";

import { McpServerSection } from "./mcp-server-section";
import { TextProviderSection } from "./text-provider-section";

export function ExtensionCenterSection() {
    return (
        <div className="flex flex-col gap-4">
            <Card>
                <div>
                    <h2 className="text-lg font-semibold">扩展中心</h2>
                    <p className="mt-1 text-sm text-muted-foreground">统一管理你的自有模型接口和远程 MCP 服务。平台核心生成能力保持统一渠道和算力计费，辅助能力可按需接入你自己的服务。</p>
                </div>
                <div className="mt-4 grid gap-3 md:grid-cols-2">
                    <div className="rounded-xl border border-border bg-muted/30 p-4">
                        <div className="flex items-center gap-2 text-sm font-semibold">
                            <ShieldCheck className="size-4 text-primary" />
                            平台独占能力
                        </div>
                        <p className="mt-2 text-xs leading-5 text-muted-foreground">AI 生图、AI 修图和 AI 视频生成只能使用平台内置模型渠道，不支持用户自定义 API 或通过 MCP 绕过。</p>
                        <div className="mt-3 flex flex-wrap gap-1.5">
                            <Tag className="m-0">AI 生图</Tag>
                            <Tag className="m-0">AI 修图</Tag>
                            <Tag className="m-0">AI 视频生成</Tag>
                        </div>
                    </div>
                    <div className="rounded-xl border border-border bg-muted/30 p-4">
                        <div className="flex items-center gap-2 text-sm font-semibold">
                            <PlugZap className="size-4 text-primary" />
                            可自定义扩展
                        </div>
                        <p className="mt-2 text-xs leading-5 text-muted-foreground">文本模型、配音/音乐/音效模型与远程 MCP 可使用你自己的账号凭据，密钥仅在服务端加密保存，调用费用由对应服务商结算。</p>
                        <div className="mt-3 flex flex-wrap gap-1.5">
                            <Tag className="m-0">文本模型</Tag>
                            <Tag className="m-0">配音 TTS</Tag>
                            <Tag className="m-0">音乐生成</Tag>
                            <Tag className="m-0">音效生成</Tag>
                            <Tag className="m-0" icon={<Cpu className="size-3" />}>
                                远程 MCP
                            </Tag>
                        </div>
                    </div>
                </div>
            </Card>

            <TextProviderSection />
            <McpServerSection />
        </div>
    );
}
