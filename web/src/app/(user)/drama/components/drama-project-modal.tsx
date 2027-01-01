"use client";

import { useEffect, useState } from "react";
import { App, Button, Collapse, Input, Modal, Segmented } from "antd";
import type { CollapseProps } from "antd";
import { Sparkles } from "lucide-react";

import { ModelPicker } from "@/components/model-picker";
import { cn } from "@/lib/utils";
import type { DramaProject, DramaStylePreset, SaveDramaProjectPayload } from "@/services/api/drama";
import { useEffectiveConfig } from "@/stores/use-config-store";

type DramaProjectModalProps = {
    open: boolean;
    presets: DramaStylePreset[];
    initial?: DramaProject | null;
    submitting?: boolean;
    onCancel: () => void;
    onSubmit: (payload: SaveDramaProjectPayload) => Promise<void> | void;
};

export function DramaProjectModal({ open, presets, initial, submitting, onCancel, onSubmit }: DramaProjectModalProps) {
    const { message } = App.useApp();
    const config = useEffectiveConfig();
    const [title, setTitle] = useState("");
    const [description, setDescription] = useState("");
    const [worldSummary, setWorldSummary] = useState("");
    const [aspectRatio, setAspectRatio] = useState("9:16");
    const [resolution, setResolution] = useState("720p");
    const [styleKey, setStyleKey] = useState("guoman");
    const [stylePrompt, setStylePrompt] = useState("");
    const [voiceMode, setVoiceMode] = useState<"native" | "tts">("native");
    const [paceStyle, setPaceStyle] = useState("standard");
    const [textModel, setTextModel] = useState("");
    const [imageModel, setImageModel] = useState("");
    const [videoModel, setVideoModel] = useState("");
    const [audioModel, setAudioModel] = useState("");
    const [advancedKeys, setAdvancedKeys] = useState<string[]>([]);

    useEffect(() => {
        if (!open) return;
        setAdvancedKeys([]);
        if (initial) {
            setTitle(initial.title || "");
            setDescription(initial.description || "");
            setWorldSummary(initial.worldSummary || "");
            setAspectRatio(initial.aspectRatio || "9:16");
            setResolution(initial.resolution || "720p");
            setStyleKey(initial.styleKey || "guoman");
            setStylePrompt(initial.stylePrompt || "");
            setVoiceMode(initial.voiceMode === "tts" ? "tts" : "native");
            setPaceStyle(initial.paceStyle === "fast" ? "fast" : "standard");
            setTextModel(initial.textModel || "");
            setImageModel(initial.imageModel || "");
            setVideoModel(initial.videoModel || "");
            setAudioModel(initial.audioModel || "");
        } else {
            const firstPreset = presets[0];
            setTitle("");
            setDescription("");
            setWorldSummary("");
            setAspectRatio("9:16");
            setResolution("720p");
            setStyleKey(firstPreset?.key || "guoman");
            setStylePrompt(firstPreset?.stylePrompt || "");
            setVoiceMode("native");
            setPaceStyle("standard");
            setTextModel(config.textModel || "");
            setImageModel(config.imageModel || config.model || "");
            setVideoModel(config.videoModel || "");
            setAudioModel(config.audioModel || "");
        }
    }, [config.audioModel, config.imageModel, config.model, config.textModel, config.videoModel, initial, open, presets]);

    const handleSelectPreset = (preset: DramaStylePreset) => {
        setStyleKey(preset.key);
        setStylePrompt(preset.stylePrompt);
    };

    const handleOk = async () => {
        if (!title.trim()) {
            message.warning("请填写剧目名称");
            return;
        }
        await onSubmit({
            title: title.trim(),
            description: description.trim(),
            worldSummary: worldSummary.trim(),
            aspectRatio,
            resolution,
            styleKey,
            stylePrompt: stylePrompt.trim(),
            voiceMode,
            paceStyle,
            textModel: textModel.trim(),
            imageModel: imageModel.trim(),
            videoModel: videoModel.trim(),
            audioModel: audioModel.trim(),
        });
    };

    const advancedItems: CollapseProps["items"] = [
        {
            key: "advanced",
            label: <span className="text-xs font-semibold text-foreground">进阶配置：AI 模型与世界观设定</span>,
            extra: initial && (textModel || imageModel || videoModel || audioModel || description || worldSummary) ? <span className="text-[11px] text-muted-foreground">按需展开修改</span> : null,
            children: (
                <div className="flex flex-col gap-3.5">
                    <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                        <div className="flex flex-col gap-1.5">
                            <label className="text-xs font-medium text-muted-foreground">拆镜与场记复核模型</label>
                            <ModelPicker config={config} capability="text" value={textModel} onChange={setTextModel} fullWidth placeholder="跟随全局默认文本模型" />
                        </div>
                        <div className="flex flex-col gap-1.5">
                            <label className="text-xs font-medium text-muted-foreground">定妆与首帧生图模型</label>
                            <ModelPicker config={config} capability="image" value={imageModel} onChange={setImageModel} fullWidth placeholder="跟随全局默认生图模型" />
                        </div>
                        <div className="flex flex-col gap-1.5">
                            <label className="text-xs font-medium text-muted-foreground">动态短剧视频模型</label>
                            <ModelPicker config={config} capability="video" value={videoModel} onChange={setVideoModel} fullWidth placeholder="跟随全局默认视频模型" />
                        </div>
                        <div className="flex flex-col gap-1.5">
                            <label className="text-xs font-medium text-muted-foreground">角色配音 / 音色样本模型</label>
                            <ModelPicker config={{ ...config, audioKind: "speech" }} capability="audio" value={audioModel} onChange={setAudioModel} fullWidth placeholder="跟随全局默认配音模型" />
                        </div>
                    </div>

                    <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                        <div className="flex flex-col gap-1.5">
                            <label className="text-xs font-medium text-muted-foreground">剧目简介（可选）</label>
                            <Input.TextArea rows={2} value={description} onChange={(e) => setDescription(e.target.value)} placeholder="一句话介绍本剧题材和卖点" />
                        </div>
                        <div className="flex flex-col gap-1.5">
                            <label className="text-xs font-medium text-muted-foreground">世界观与连戏设定（可选）</label>
                            <Input.TextArea rows={2} value={worldSummary} onChange={(e) => setWorldSummary(e.target.value)} placeholder="时代背景、核心设定，自动注入每集拆镜" />
                        </div>
                    </div>
                </div>
            ),
        },
    ];

    return (
        <Modal
            open={open}
            title={initial ? "剧目全局设置" : "新建全 AI 动态短剧"}
            onCancel={onCancel}
            width={720}
            centered
            footer={
                <div className="flex justify-end gap-2">
                    <Button onClick={onCancel}>取消</Button>
                    <Button type="primary" loading={submitting} onClick={() => void handleOk()}>
                        {initial ? "保存设置" : "创建并进入工作台"}
                    </Button>
                </div>
            }
        >
            <div className="thin-scrollbar flex max-h-[72vh] flex-col gap-4 overflow-y-auto pr-1 pt-2">
                {/* Section 1: Basic Info */}
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                    <div className="flex flex-col gap-1.5">
                        <label className="text-xs font-medium text-muted-foreground">剧目名称 *</label>
                        <Input value={title} onChange={(e) => setTitle(e.target.value)} placeholder="例如：《雨夜逆袭》" maxLength={80} />
                    </div>
                    <div className="flex flex-col gap-1.5">
                        <label className="text-xs font-medium text-muted-foreground">画幅与清晰度</label>
                        <div className="flex flex-wrap items-center gap-2">
                            <Segmented
                                value={aspectRatio}
                                onChange={(val) => setAspectRatio(String(val))}
                                options={[
                                    { label: "9:16 竖屏", value: "9:16" },
                                    { label: "16:9 横屏", value: "16:9" },
                                ]}
                            />
                            <Segmented
                                value={resolution}
                                onChange={(val) => setResolution(String(val))}
                                options={[
                                    { label: "720p", value: "720p" },
                                    { label: "1080p", value: "1080p" },
                                ]}
                            />
                        </div>
                    </div>
                </div>

                {/* Section 2: Style & Voice */}
                <div className="flex flex-col gap-3 rounded-xl border border-border bg-muted/20 p-3">
                    <div className="flex flex-col gap-1.5">
                        <label className="flex items-center gap-1.5 text-xs font-medium text-muted-foreground">
                            <Sparkles className="size-3.5 text-primary" />
                            <span>全剧画风预设（全集自动锁定，避免跨镜跳风）</span>
                        </label>
                        <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
                            {presets.map((preset) => {
                                const active = styleKey === preset.key;
                                return (
                                    <button
                                        key={preset.key}
                                        type="button"
                                        onClick={() => handleSelectPreset(preset)}
                                        className={cn("flex cursor-pointer flex-col items-start gap-1 rounded-xl border p-2.5 text-left transition", active ? "border-primary bg-primary/10" : "border-border bg-card hover:border-primary/40")}
                                    >
                                        <span className="text-xs font-semibold leading-snug text-foreground">{preset.name}</span>
                                        <span className="line-clamp-2 text-[11px] leading-relaxed text-muted-foreground">{preset.description}</span>
                                    </button>
                                );
                            })}
                        </div>
                        <Input.TextArea rows={2} value={stylePrompt} onChange={(e) => setStylePrompt(e.target.value)} placeholder="全剧画风锁定词，可在预设基础上微调..." />
                    </div>

                    <div className="flex flex-col gap-1.5">
                        <label className="text-xs font-medium text-muted-foreground">声音方案</label>
                        <Segmented
                            block
                            value={voiceMode}
                            onChange={(val) => setVoiceMode(val === "tts" ? "tts" : "native")}
                            options={[
                                { label: "原生对白", value: "native" },
                                { label: "角色配音", value: "tts" },
                            ]}
                        />
                        <span className="text-xs text-muted-foreground">
                            {voiceMode === "tts"
                                ? "角色配音：未单独指定发声方式的镜头统一用各角色 TTS 音色配音并自动合成音频，跨镜嗓音更稳定；已拍正脸开口镜头若改配音后口型错位，可单独重拍或改为旁白。配音按模型计费。"
                                : "原生对白：出镜台词由视频模型随画面一起发声（口型贴合但跨镜嗓音可能漂移），画外旁白仍走角色配音。若更在意「同一角色始终是同一把嗓子」，建议切换为「角色配音」。"}
                        </span>
                    </div>

                    <div className="flex flex-col gap-1.5">
                        <label className="text-xs font-medium text-muted-foreground">镜头节奏档位（作用于后续重新拆镜）</label>
                        <Segmented
                            block
                            value={paceStyle}
                            onChange={(val) => setPaceStyle(String(val))}
                            options={[
                                { label: "标准紧凑（14–22 镜 / 单镜 3–7s）", value: "standard" },
                                { label: "极速快切（16–26 镜 / 单镜 2–5s）", value: "fast" },
                            ]}
                        />
                        <span className="text-xs text-muted-foreground">规划的是成片剪辑秒数：模型按档位拍足原片，系统按开口与收尾自动裁切，对白时自动压低背景音乐。</span>
                    </div>
                </div>

                {/* Section 3: Collapsible Advanced Settings */}
                <Collapse size="small" activeKey={advancedKeys} onChange={(keys) => setAdvancedKeys(Array.isArray(keys) ? keys.map(String) : [String(keys)])} items={advancedItems} />
            </div>
        </Modal>
    );
}
