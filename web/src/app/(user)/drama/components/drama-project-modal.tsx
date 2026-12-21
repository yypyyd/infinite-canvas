"use client";

import { useEffect, useState } from "react";
import { App, Button, Input, Modal, Segmented } from "antd";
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
    const [textModel, setTextModel] = useState("");
    const [imageModel, setImageModel] = useState("");
    const [videoModel, setVideoModel] = useState("");
    const [audioModel, setAudioModel] = useState("");

    useEffect(() => {
        if (!open) return;
        if (initial) {
            setTitle(initial.title || "");
            setDescription(initial.description || "");
            setWorldSummary(initial.worldSummary || "");
            setAspectRatio(initial.aspectRatio || "9:16");
            setResolution(initial.resolution || "720p");
            setStyleKey(initial.styleKey || "guoman");
            setStylePrompt(initial.stylePrompt || "");
            setVoiceMode(initial.voiceMode === "tts" ? "tts" : "native");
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
            textModel: textModel.trim(),
            imageModel: imageModel.trim(),
            videoModel: videoModel.trim(),
            audioModel: audioModel.trim(),
        });
    };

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
            <div className="flex max-h-[72vh] flex-col gap-4 overflow-y-auto pr-1 pt-2">
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                    <div className="flex flex-col gap-1.5">
                        <label className="text-xs font-medium text-muted-foreground">剧目名称 *</label>
                        <Input value={title} onChange={(e) => setTitle(e.target.value)} placeholder="例如：《雨夜逆袭》" maxLength={80} />
                    </div>
                    <div className="flex flex-col gap-1.5">
                        <label className="text-xs font-medium text-muted-foreground">画幅与清晰度</label>
                        <div className="flex items-center gap-2">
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
                                    className={cn(
                                        "flex cursor-pointer flex-col items-start gap-1 rounded-xl border p-2.5 text-left transition",
                                        active ? "border-primary bg-primary/10" : "border-border bg-card hover:border-primary/40",
                                    )}
                                >
                                    <span className="text-xs font-semibold leading-snug text-foreground">{preset.name}</span>
                                    <span className="line-clamp-2 text-[11px] leading-relaxed text-muted-foreground">{preset.description}</span>
                                </button>
                            );
                        })}
                    </div>
                    <Input.TextArea
                        rows={2}
                        value={stylePrompt}
                        onChange={(e) => setStylePrompt(e.target.value)}
                        placeholder="全剧画风锁定词，可在预设基础上微调..."
                    />
                </div>

                <div className="flex flex-col gap-1.5">
                    <label className="text-xs font-medium text-muted-foreground">声音方案</label>
                    <Segmented
                        block
                        value={voiceMode}
                        onChange={(val) => setVoiceMode(val === "tts" ? "tts" : "native")}
                        options={[
                            { label: "模型原生音画同出（推荐 · Seedance 自动挂角色参考音）", value: "native" },
                            { label: "固定角色 TTS 配音（静音原声 · 音色 100% 稳定）", value: "tts" },
                        ]}
                    />
                </div>

                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                    <div className="flex flex-col gap-1.5">
                        <label className="text-xs font-medium text-muted-foreground">拆镜与质检文本模型</label>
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
                        <ModelPicker config={config} capability="audio" value={audioModel} onChange={setAudioModel} fullWidth placeholder="跟随全局默认音频模型" />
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
        </Modal>
    );
}
