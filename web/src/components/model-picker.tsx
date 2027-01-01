"use client";

import { useEffect, useId, useMemo, useState } from "react";
import { Cpu } from "lucide-react";

import { Select, SelectContent, SelectItem, SelectTrigger } from "@/components/ui/select";
import { cn } from "@/lib/utils";
import { formatUserTextModelId, isUserTextModelId, parseUserTextModelId } from "@/services/api/user-text-providers";
import { audioModelsForKind, selectableModelsByCapability, useConfigStore, type AiConfig, type ModelCapability } from "@/stores/use-config-store";

type ModelPickerProps = {
    config: AiConfig;
    value?: string;
    onChange: (model: string) => void;
    capability?: ModelCapability;
    className?: string;
    fullWidth?: boolean;
    placeholder?: string;
    side?: "top" | "bottom";
    onMissingConfig?: () => void;
};

export function ModelPicker({ config, value, onChange, capability, className, fullWidth = false, placeholder = "选择模型", side = "bottom", onMissingConfig }: ModelPickerProps) {
    const pickerId = useId();
    const [open, setOpen] = useState(false);
    const managedModels = useConfigStore((state) => state.publicSettings?.modelChannel.models);
    const userTextProviders = useConfigStore((state) => state.userTextProviders);
    const options = useMemo(() => {
        const raw = Array.from(new Set(selectableModelsByCapability(config, capability).filter(Boolean)));
        return capability === "audio" ? audioModelsForKind(raw, userTextProviders, config.audioKind) : raw;
    }, [capability, config, userTextProviders]);
    const modelNames = useMemo(() => new Map(managedModels?.map((model) => [model.id, model.name?.trim() || model.id])), [managedModels]);
    const byokModelMeta = useMemo(() => {
        const map = new Map<string, { label: string; providerName: string }>();
        for (const provider of userTextProviders) {
            for (const modelName of provider.models || []) {
                const trimmed = modelName.trim();
                if (!trimmed) continue;
                map.set(formatUserTextModelId(provider.id, trimmed), { label: trimmed, providerName: provider.name });
            }
        }
        return map;
    }, [userTextProviders]);
    const resolveDisplay = (modelId: string) => {
        const byok = byokModelMeta.get(modelId);
        if (byok) return { label: byok.label, badge: byok.providerName || "自有", isBYOK: true };
        const parsed = parseUserTextModelId(modelId);
        if (parsed) return { label: parsed.upstreamModel, badge: "自有", isBYOK: true };
        return { label: modelNames.get(modelId) || modelId, badge: "", isBYOK: false };
    };
    const current = value || "";
    const currentMeta = resolveDisplay(current);
    const currentLabel = currentMeta.label;

    useEffect(() => {
        const closeOtherPicker = (event: Event) => {
            if ((event as CustomEvent<string>).detail !== pickerId) setOpen(false);
        };
        window.addEventListener("model-picker-open", closeOtherPicker);
        return () => window.removeEventListener("model-picker-open", closeOtherPicker);
    }, [pickerId]);

    return (
        <Select
            open={open}
            value={current}
            onOpenChange={(nextOpen) => {
                if (nextOpen) window.dispatchEvent(new CustomEvent("model-picker-open", { detail: pickerId }));
                setOpen(nextOpen);
            }}
            onValueChange={onChange}
        >
            <SelectTrigger
                className={cn(
                    "canvas-composer-model-picker h-9 w-fit max-w-full gap-2 rounded-full border border-border-strong bg-card px-3.5 text-sm font-normal transition-colors hover:border-primary/45",
                    fullWidth ? "w-full min-w-0 justify-start" : "min-w-[9rem] justify-start",
                    "data-[state=open]:border-ring data-[state=open]:ring-2 data-[state=open]:ring-ring/20",
                    className,
                )}
                onMouseDown={(event) => event.stopPropagation()}
                onPointerDown={(event) => event.stopPropagation()}
                title={currentMeta.isBYOK ? `${currentLabel} (${currentMeta.badge})` : currentLabel || placeholder}
            >
                <ModelIcon model={current} />
                <span className="canvas-model-picker-text min-w-0 flex-1 truncate text-left">{currentLabel || placeholder}</span>
                {currentMeta.isBYOK ? <span className="shrink-0 rounded bg-primary/15 px-1.5 py-0.5 text-[10px] font-medium leading-none text-primary">自有</span> : null}
            </SelectTrigger>
            <SelectContent
                data-canvas-no-zoom
                className="z-[1200] w-80 max-w-[calc(100vw-24px)] rounded-xl border border-border bg-popover p-1 shadow-[var(--shadow-gallery)]"
                position="popper"
                align="start"
                side={side}
                sideOffset={6}
                onPointerDown={(event) => event.stopPropagation()}
                onMouseDown={(event) => event.stopPropagation()}
            >
                {options.length ? (
                    options.map((model) => {
                        const display = resolveDisplay(model);
                        return (
                            <SelectItem key={model} value={model} textValue={display.isBYOK ? `${display.label} ${display.badge}` : display.label}>
                                <ModelLabel model={model} label={display.label} badge={display.badge} />
                            </SelectItem>
                        );
                    })
                ) : (
                    <SelectItem value="__empty__" disabled>
                        {emptyModelLabel(config, capability)}
                    </SelectItem>
                )}
            </SelectContent>
        </Select>
    );
}

function emptyModelLabel(config: AiConfig, capability?: ModelCapability) {
    const label = capability === "image" ? "生图" : capability === "video" ? "视频" : capability === "text" ? "文本" : capability === "audio" ? (config.audioKind === "music" ? "音乐" : config.audioKind === "sfx" ? "音效" : "配音") : "";
    return `暂无可用${label}模型`;
}

function ModelLabel({ model, label, badge }: { model: string; label: string; badge?: string }) {
    return (
        <span className="flex w-full min-w-0 items-center gap-2">
            <ModelIcon model={model} />
            <span className="min-w-0 flex-1 truncate">{label}</span>
            {badge ? <span className="shrink-0 rounded bg-primary/15 px-1.5 py-0.5 text-[10px] font-medium leading-none text-primary">{badge}</span> : null}
        </span>
    );
}

function ModelIcon({ model }: { model: string }) {
    const icon = resolveModelIcon(isUserTextModelId(model) ? parseUserTextModelId(model)?.upstreamModel || model : model);
    return icon ? <img src={icon} alt="" className="size-4 shrink-0 dark:invert" /> : <Cpu className="size-4 shrink-0 opacity-70" />;
}

function resolveModelIcon(model: string) {
    const name = model.toLowerCase();
    if (name.includes("claude") || name.includes("anthropic")) return "/icons/claude.svg";
    if (name.includes("gemini") || name.includes("google")) return "/icons/gemini.svg";
    if (name.includes("gpt") || name.includes("openai")) return "/icons/openai.svg";
    if (name.includes("grok") || name.includes("grok")) return "/icons/grok.svg";
    if (name.includes("deepseek") || name.includes("deepseek")) return "/icons/deepseek.svg";
    if (name.includes("glm") || name.includes("glm")) return "/icons/glm.svg";
    return "";
}
