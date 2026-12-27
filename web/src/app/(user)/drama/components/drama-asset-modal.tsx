"use client";

import { useEffect, useRef, useState } from "react";
import { App, Button, Input, Modal, Segmented, Switch } from "antd";
import { Box, MapPin, Mic, Sparkles, Trash2, Upload, User } from "lucide-react";
import { nanoid } from "nanoid";

import { cn } from "@/lib/utils";
import { generateDramaAssetImage, generateDramaAssetVoice, saveDramaAsset, type DramaAsset, type DramaAssetKind } from "@/services/api/drama";
import { uploadWorkspaceFile, workspaceFileUrl } from "@/services/api/workspace";
import { useUserStore } from "@/stores/use-user-store";

type DramaAssetModalProps = {
    open: boolean;
    projectId: string;
    initial?: DramaAsset | null;
    defaultKind?: DramaAssetKind;
    onCancel: () => void;
    onSaved: (asset: DramaAsset) => void;
};

const VOICE_PRESETS = ["alloy", "echo", "fable", "onyx", "nova", "shimmer"];

export function DramaAssetModal({ open, projectId, initial, defaultKind = "character", onCancel, onSaved }: DramaAssetModalProps) {
    const { message } = App.useApp();
    const token = useUserStore((s) => s.token);
    const userId = useUserStore((s) => s.user?.id || "");
    const organizationId = useUserStore((s) => s.user?.organizationId || "");

    const [kind, setKind] = useState<DramaAssetKind>(defaultKind);
    const [name, setName] = useState("");
    const [description, setDescription] = useState("");
    const [lockPrompt, setLockPrompt] = useState("");
    const [imageStorageKey, setImageStorageKey] = useState("");
    const [voiceId, setVoiceId] = useState("alloy");
    const [voiceInstructions, setVoiceInstructions] = useState("");
    const [refAudioStorageKey, setRefAudioStorageKey] = useState("");
    const [locked, setLocked] = useState(false);
    const [saving, setSaving] = useState(false);
    const [genImageLoading, setGenImageLoading] = useState(false);
    const [genVoiceLoading, setGenVoiceLoading] = useState(false);
    const [uploading, setUploading] = useState(false);
    const imageInputRef = useRef<HTMLInputElement>(null);
    const audioInputRef = useRef<HTMLInputElement>(null);

    useEffect(() => {
        if (!open) return;
        if (initial) {
            setKind(initial.kind || "character");
            setName(initial.name || "");
            setDescription(initial.description || "");
            setLockPrompt(initial.lockPrompt || "");
            setImageStorageKey(initial.imageStorageKey || "");
            setVoiceId(initial.voiceId || "alloy");
            setVoiceInstructions(initial.voiceInstructions || "");
            setRefAudioStorageKey(initial.refAudioStorageKey || "");
            setLocked(Boolean(initial.locked));
        } else {
            setKind(defaultKind);
            setName("");
            setDescription("");
            setLockPrompt("");
            setImageStorageKey("");
            setVoiceId("alloy");
            setVoiceInstructions("");
            setRefAudioStorageKey("");
            setLocked(false);
        }
    }, [defaultKind, initial, open]);

    const persistAsset = async () => {
        if (!name.trim()) {
            message.warning("请填写设定名称");
            return null;
        }
        return saveDramaAsset(projectId, {
            id: initial?.id,
            kind,
            name: name.trim(),
            description: description.trim(),
            lockPrompt: lockPrompt.trim(),
            imageStorageKey: imageStorageKey.trim(),
            voiceId: voiceId.trim(),
            voiceInstructions: voiceInstructions.trim(),
            refAudioStorageKey: refAudioStorageKey.trim(),
            locked,
        });
    };

    const handleSave = async () => {
        setSaving(true);
        try {
            const saved = await persistAsset();
            if (!saved) return;
            message.success("设定资产已保存");
            onSaved(saved);
        } catch (error) {
            message.error(error instanceof Error ? error.message : "保存失败");
        } finally {
            setSaving(false);
        }
    };

    const handleGenerateImage = async () => {
        setGenImageLoading(true);
        try {
            const saved = await persistAsset();
            if (!saved) return;
            const updated = await generateDramaAssetImage(saved.id);
            if (updated.imageStorageKey) {
                setImageStorageKey(updated.imageStorageKey);
            }
            message.success(updated.status === "generating" ? "已提交后台生成定妆图，完成后自动刷新" : "定妆锚点图已生成");
            onSaved(updated);
        } catch (error) {
            message.error(error instanceof Error ? error.message : "定妆图生成失败");
        } finally {
            setGenImageLoading(false);
        }
    };

    const handleGenerateVoice = async () => {
        setGenVoiceLoading(true);
        try {
            const saved = await persistAsset();
            if (!saved) return;
            const updated = await generateDramaAssetVoice(saved.id);
            setRefAudioStorageKey(updated.refAudioStorageKey);
            message.success("角色音色样本已生成");
            onSaved(updated);
        } catch (error) {
            message.error(error instanceof Error ? error.message : "音色样本生成失败");
        } finally {
            setGenVoiceLoading(false);
        }
    };

    const handleUploadFile = async (file: File, target: "image" | "audio") => {
        if (!token) return;
        setUploading(true);
        try {
            const key = `${target}:drama-${nanoid(12)}`;
            await uploadWorkspaceFile(token, key, file);
            if (target === "image") setImageStorageKey(key);
            else setRefAudioStorageKey(key);
            message.success(target === "image" ? "参考图已上传" : "参考音已上传");
        } catch (error) {
            message.error(error instanceof Error ? error.message : "上传失败");
        } finally {
            setUploading(false);
        }
    };

    const previewAspectClass = kind === "character" ? "aspect-[3/4]" : kind === "scene" ? "aspect-video" : "aspect-square";
    const KindIcon = kind === "character" ? User : kind === "scene" ? MapPin : Box;

    return (
        <Modal
            open={open}
            title={initial ? `编辑设定 · ${initial.name}` : "新建全剧设定资产"}
            onCancel={onCancel}
            width={760}
            centered
            footer={
                <div className="flex items-center justify-between gap-2">
                    <div className="flex items-center gap-2">
                        <Switch size="small" checked={locked} onChange={setLocked} />
                        <span className="text-xs text-muted-foreground">锁定资产（全自动跑片不覆盖）</span>
                    </div>
                    <div className="flex gap-2">
                        <Button onClick={onCancel}>关闭</Button>
                        <Button type="primary" loading={saving} onClick={() => void handleSave()}>
                            保存资产
                        </Button>
                    </div>
                </div>
            }
        >
            <div className="thin-scrollbar grid max-h-[72vh] grid-cols-1 gap-5 overflow-y-auto pr-1 pt-2 md:grid-cols-12">
                {/* Left 5 Cols: Visual Anchor Preview + Horizontal Action Buttons */}
                <div className="flex flex-col gap-2.5 md:col-span-5">
                    <span className="text-xs font-medium text-foreground">视觉锚点底图</span>
                    <div className={cn("relative w-full overflow-hidden rounded-xl border border-border bg-muted/30", previewAspectClass)}>
                        {imageStorageKey ? (
                            <img src={workspaceFileUrl(imageStorageKey, userId, organizationId, "preview")} alt={name || "设定底图"} className="h-full w-full object-cover" />
                        ) : (
                            <div className="flex h-full w-full flex-col items-center justify-center gap-2 p-4 text-center text-xs text-muted-foreground">
                                <KindIcon className="size-8 opacity-40" />
                                <span>尚未设置锚点图</span>
                                <span className="text-[11px] opacity-80">全自动跑片时将按锁定词自动生成</span>
                            </div>
                        )}
                    </div>

                    <input
                        ref={imageInputRef}
                        type="file"
                        accept="image/*"
                        className="hidden"
                        onChange={(e) => {
                            const file = e.target.files?.[0];
                            if (file) void handleUploadFile(file, "image");
                            e.target.value = "";
                        }}
                    />

                    <div className="flex flex-wrap items-center gap-1.5">
                        <Button size="small" icon={<Upload className="size-3.5" />} loading={uploading} onClick={() => imageInputRef.current?.click()} className="flex-1">
                            上传底图
                        </Button>
                        <Button size="small" type="primary" ghost icon={<Sparkles className="size-3.5" />} loading={genImageLoading} onClick={() => void handleGenerateImage()} className="flex-1">
                            AI 定妆
                        </Button>
                        {imageStorageKey ? (
                            <Button size="small" danger icon={<Trash2 className="size-3.5" />} onClick={() => setImageStorageKey("")} title="清除底图" />
                        ) : null}
                    </div>

                    <span className="text-[11px] leading-relaxed text-muted-foreground">引用该设定的分镜会自动注入此图锁定跨镜一致性。</span>
                </div>

                {/* Right 7 Cols: Type & Name, Lock Prompt, Description, Character Voice */}
                <div className="flex flex-col gap-3.5 md:col-span-7">
                    <div className="flex flex-wrap items-center gap-2.5">
                        <Segmented
                            value={kind}
                            onChange={(val) => setKind(val as DramaAssetKind)}
                            options={[
                                { label: "角色", value: "character" },
                                { label: "场景", value: "scene" },
                                { label: "道具", value: "prop" },
                            ]}
                        />
                        <Input
                            className="min-w-[160px] flex-1"
                            value={name}
                            onChange={(e) => setName(e.target.value)}
                            placeholder={kind === "character" ? "角色名（如：林渊）" : kind === "scene" ? "场景名（如：雨夜天台）" : "道具名（如：玉佩）"}
                            maxLength={60}
                        />
                    </div>

                    <div className="flex flex-col gap-1.5">
                        <label className="text-xs font-medium text-muted-foreground">视觉锁定词（跨镜锁脸/锁衣/锁场景核心依据）</label>
                        <Input.TextArea
                            rows={3}
                            value={lockPrompt}
                            onChange={(e) => setLockPrompt(e.target.value)}
                            placeholder={kind === "character" ? "例如：22岁青年男子，锋利剑眉与冷峻黑眸，碎黑短发，身穿深墨蓝修身长风衣配银色袖扣" : "例如：深夜暴雨中的摩天楼天台，霓虹紫青反光积水地面，铁丝护栏与远处城市天际线"}
                        />
                    </div>

                    <div className="flex flex-col gap-1.5">
                        <label className="text-xs font-medium text-muted-foreground">简要说明（可选）</label>
                        <Input value={description} onChange={(e) => setDescription(e.target.value)} placeholder="人物性格/身份或场景氛围说明" />
                    </div>

                    {kind === "character" ? (
                        <div className="flex flex-col gap-2.5 rounded-xl border border-border bg-muted/30 p-3">
                            <div className="flex flex-wrap items-center justify-between gap-2">
                                <span className="text-xs font-medium text-foreground">角色专属声线（TTS & 参考音）</span>
                                <div className="flex items-center gap-1.5">
                                    <input
                                        ref={audioInputRef}
                                        type="file"
                                        accept="audio/*"
                                        className="hidden"
                                        onChange={(e) => {
                                            const file = e.target.files?.[0];
                                            if (file) void handleUploadFile(file, "audio");
                                            e.target.value = "";
                                        }}
                                    />
                                    <Button size="small" icon={<Upload className="size-3.5" />} loading={uploading} onClick={() => audioInputRef.current?.click()}>
                                        上传参考音
                                    </Button>
                                    <Button size="small" icon={<Mic className="size-3.5" />} loading={genVoiceLoading} onClick={() => void handleGenerateVoice()}>
                                        生成样本
                                    </Button>
                                </div>
                            </div>
                            <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                                <Input value={voiceId} onChange={(e) => setVoiceId(e.target.value)} placeholder="TTS 音色名（如 alloy / nova）" />
                                <Input value={voiceInstructions} onChange={(e) => setVoiceInstructions(e.target.value)} placeholder="配音语气提示（如：低沉冷静）" />
                            </div>
                            <div className="flex flex-wrap gap-1.5">
                                {VOICE_PRESETS.map((preset) => (
                                    <button
                                        key={preset}
                                        type="button"
                                        onClick={() => setVoiceId(preset)}
                                        className={`cursor-pointer rounded-full border px-2.5 py-0.5 transition ${voiceId === preset ? "border-primary bg-primary/15 text-primary" : "border-border bg-card text-muted-foreground hover:text-foreground"}`}
                                    >
                                        <span className="text-[11px] leading-none">{preset}</span>
                                    </button>
                                ))}
                            </div>
                            {refAudioStorageKey ? (
                                <div className="flex items-center gap-2">
                                    <audio controls preload="metadata" src={workspaceFileUrl(refAudioStorageKey, userId, organizationId)} className="h-9 flex-1" />
                                    <Button size="small" danger type="link" onClick={() => setRefAudioStorageKey("")}>
                                        清除
                                    </Button>
                                </div>
                            ) : null}
                        </div>
                    ) : null}
                </div>
            </div>
        </Modal>
    );
}
