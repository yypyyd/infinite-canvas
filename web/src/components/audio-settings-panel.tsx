"use client";

import { type ReactNode } from "react";

import { ImageSettingsTheme } from "@/components/image-settings-panel";
import { audioFormatOptions, audioSpeedLabel, audioVoiceOptions, normalizeAudioFormatValue, normalizeAudioSpeedValue, normalizeAudioVoiceValue } from "@/lib/audio-generation";
import { type CanvasTheme } from "@/lib/canvas-theme";
import { audioModelsForKind, useConfigStore, type AiConfig } from "@/stores/use-config-store";

const speedOptions = ["0.75", "1", "1.25", "1.5"];
const audioKindOptions = [
    { value: "speech", label: "配音" },
    { value: "music", label: "音乐" },
    { value: "sfx", label: "音效" },
];

type AudioSettingKey = "audioKind" | "model" | "audioVoice" | "audioFormat" | "audioSpeed" | "audioInstructions";

type AudioSettingsPanelProps = {
    config: AiConfig;
    onConfigChange: (key: AudioSettingKey, value: string) => void;
    theme: CanvasTheme;
    showTitle?: boolean;
    className?: string;
};

export function AudioSettingsPanel({ config, onConfigChange, theme, showTitle = true, className = "w-[320px] space-y-4 rounded-2xl px-1 py-0.5" }: AudioSettingsPanelProps) {
    const providers = useConfigStore((state) => state.userTextProviders);
    const voice = normalizeAudioVoiceValue(config.audioVoice);
    const format = normalizeAudioFormatValue(config.audioFormat);
    const speed = normalizeAudioSpeedValue(config.audioSpeed);
    const audioKind = config.audioKind === "music" || config.audioKind === "sfx" ? config.audioKind : "speech";
    const handleKindChange = (nextKind: "speech" | "music" | "sfx") => {
        onConfigChange("audioKind", nextKind);
        const compatible = audioModelsForKind(config.audioModels, providers, nextKind);
        const currentModel = (config.model || config.audioModel || "").trim();
        if (!compatible.includes(currentModel)) onConfigChange("model", compatible[0] || "");
    };
    const compatibleModels = audioModelsForKind(config.audioModels, providers, audioKind);
    const kindLabel = audioKind === "music" ? "音乐" : audioKind === "sfx" ? "音效" : "配音";
    const instructionsTitle = audioKind === "music" ? "音乐风格" : audioKind === "sfx" ? "音效描述" : "声音指令";
    const instructionsPlaceholder = audioKind === "music" ? "例如：温暖治愈的钢琴纯音乐，90 BPM，适合产品短片。" : audioKind === "sfx" ? "例如：柔和的金属转场 whoosh，短促、干净、有空间感。" : "例如：自然、温暖、适合旁白。";

    return (
        <ImageSettingsTheme theme={theme}>
            <div className={className} style={{ color: theme.node.text }} onMouseDown={(event) => event.stopPropagation()}>
                {showTitle ? <div className="text-base font-semibold tracking-[-0.01em]">音频设置</div> : null}
                <SettingGroup title="音频类型" color={theme.node.muted}>
                    <div className="grid grid-cols-3 gap-2.5">
                        {audioKindOptions.map((item) => (
                            <OptionPill key={item.value} selected={audioKind === item.value} theme={theme} onClick={() => handleKindChange(item.value as "speech" | "music" | "sfx")}>
                                {item.label}
                            </OptionPill>
                        ))}
                    </div>
                </SettingGroup>
                {!compatibleModels.length ? (
                    <div className="rounded-xl border px-3 py-2 text-xs leading-5" style={{ borderColor: theme.node.stroke, color: theme.node.muted }}>
                        暂无可用{kindLabel}模型，请到「个人中心 → 扩展中心」接入对应的模型接口并填写模型名称。
                    </div>
                ) : null}
                {audioKind === "speech" ? (
                    <SettingGroup title="声音" color={theme.node.muted}>
                        <div className="grid grid-cols-3 gap-2.5">
                            {audioVoiceOptions.map((item) => (
                                <OptionPill key={item.value} selected={voice === item.value} theme={theme} onClick={() => onConfigChange("audioVoice", item.value)}>
                                    {item.label}
                                </OptionPill>
                            ))}
                        </div>
                    </SettingGroup>
                ) : null}
                <SettingGroup title="格式" color={theme.node.muted}>
                    <div className="grid grid-cols-3 gap-2.5">
                        {audioFormatOptions.map((item) => (
                            <OptionPill key={item.value} selected={format === item.value} theme={theme} onClick={() => onConfigChange("audioFormat", item.value)}>
                                {item.label}
                            </OptionPill>
                        ))}
                    </div>
                </SettingGroup>
                {audioKind === "speech" ? (
                    <SettingGroup title="语速" color={theme.node.muted}>
                        <div className="grid grid-cols-4 gap-2.5">
                            {speedOptions.map((value) => (
                                <OptionPill key={value} selected={speed === value} theme={theme} onClick={() => onConfigChange("audioSpeed", value)}>
                                    {audioSpeedLabel(value)}
                                </OptionPill>
                            ))}
                        </div>
                        <input
                            type="number"
                            min={0.25}
                            max={4}
                            step={0.05}
                            className="h-9 w-full rounded-full border bg-transparent px-3 text-center text-sm outline-none [appearance:textfield] [&::-webkit-inner-spin-button]:appearance-none [&::-webkit-outer-spin-button]:appearance-none"
                            style={{ borderColor: theme.node.stroke, color: theme.node.text, WebkitTextFillColor: theme.node.text }}
                            value={config.audioSpeed || "1"}
                            onChange={(event) => onConfigChange("audioSpeed", event.target.value)}
                            onBlur={(event) => onConfigChange("audioSpeed", normalizeAudioSpeedValue(event.target.value))}
                            onMouseDown={(event) => event.stopPropagation()}
                        />
                    </SettingGroup>
                ) : null}
                <SettingGroup title={instructionsTitle} color={theme.node.muted}>
                    <textarea
                        value={config.audioInstructions || ""}
                        placeholder={instructionsPlaceholder}
                        className="thin-scrollbar h-20 w-full resize-none rounded-xl border bg-transparent px-3 py-2 text-sm leading-5 outline-none"
                        style={{ borderColor: theme.node.stroke, color: theme.node.text }}
                        onChange={(event) => onConfigChange("audioInstructions", event.target.value)}
                        onMouseDown={(event) => event.stopPropagation()}
                    />
                </SettingGroup>
            </div>
        </ImageSettingsTheme>
    );
}

function OptionPill({ selected, theme, onClick, children }: { selected: boolean; theme: CanvasTheme; onClick: () => void; children: ReactNode }) {
    return (
        <button
            type="button"
            className="h-9 cursor-pointer rounded-full border px-2 transition hover:opacity-90"
            style={{
                background: selected ? theme.toolbar.activeBg : "transparent",
                borderColor: selected ? theme.node.activeStroke : theme.node.stroke,
                color: selected ? theme.toolbar.activeText : theme.node.text,
            }}
            onMouseDown={(event) => event.stopPropagation()}
            onClick={onClick}
        >
            <span className={selected ? "text-xs font-semibold" : "text-xs font-medium"}>{children}</span>
        </button>
    );
}

function SettingGroup({ title, color, children }: { title: string; color: string; children: ReactNode }) {
    return (
        <div className="space-y-2.5">
            <div className="text-xs font-medium" style={{ color }}>
                {title}
            </div>
            {children}
        </div>
    );
}
