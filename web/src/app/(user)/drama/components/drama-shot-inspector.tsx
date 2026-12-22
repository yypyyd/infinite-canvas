"use client";

import { useEffect, useRef, useState } from "react";
import { App, Button, Input, InputNumber, Popconfirm, Segmented, Select, Slider, Switch, Tag } from "antd";
import { Clapperboard, ExternalLink, ImagePlus, Link2, Lock, Mic, Music2, Plus, RotateCcw, Scissors, ShieldCheck, Sparkles, Trash2, Unlock, Upload, Video } from "lucide-react";
import { nanoid } from "nanoid";

import { ModelPicker } from "@/components/model-picker";
import { analyzeAudioBeatsInBrowser, computeBeatAlignedTrims } from "@/lib/browser-audio-beats";
import type { DramaAsset, DramaEpisode, DramaProject, DramaShot, DramaSubtitleLine, SaveDramaEpisodePayload, SaveDramaShotPayload } from "@/services/api/drama";
import { uploadWorkspaceFile, workspaceFileUrl } from "@/services/api/workspace";
import { useEffectiveConfig } from "@/stores/use-config-store";
import { useUserStore } from "@/stores/use-user-store";
import { DramaEpisodePlayer } from "./drama-episode-player";

type DramaShotInspectorProps = {
    project: DramaProject;
    episode: DramaEpisode;
    assets: DramaAsset[];
    shots: DramaShot[];
    shot: DramaShot | null;
    panelTab: "compose" | "shot";
    onPanelTabChange: (tab: "compose" | "shot") => void;
    onSelectShot: (shotId: string) => void;
    busyKey: string | null;
    onUpdateEpisode: (payload: SaveDramaEpisodePayload) => Promise<void>;
    onUpdateShot: (shotId: string, payload: SaveDramaShotPayload, options?: { silent?: boolean }) => Promise<void>;
    onDeleteShot: (shotId: string) => Promise<void>;
    onSelectTake: (shotId: string, takeId: string) => Promise<void>;
    onGenerateKeyframe: (shotId: string) => Promise<void>;
    onGenerateVideo: (shotId: string) => Promise<void>;
    onGenerateAudio: (shotId: string) => Promise<void>;
    onInspectShot: (shotId: string) => Promise<void>;
    onSendToCanvas: (shotId: string) => Promise<void>;
    onSyncFromCanvas: (shotId: string) => Promise<void>;
};

export function DramaShotInspector({
    project,
    episode,
    assets,
    shots,
    shot,
    panelTab,
    onPanelTabChange,
    onSelectShot,
    busyKey,
    onUpdateEpisode,
    onUpdateShot,
    onDeleteShot,
    onSelectTake,
    onGenerateKeyframe,
    onGenerateVideo,
    onGenerateAudio,
    onInspectShot,
    onSendToCanvas,
    onSyncFromCanvas,
}: DramaShotInspectorProps) {
    const { message } = App.useApp();
    const config = useEffectiveConfig();
    const token = useUserStore((s) => s.token);
    const userId = useUserStore((s) => s.user?.id || "");
    const organizationId = useUserStore((s) => s.user?.organizationId || "");
    const bgmInputRef = useRef<HTMLInputElement>(null);

    const [bgmVolume, setBgmVolume] = useState(episode.bgmVolume || 0.22);
    const [transition, setTransition] = useState(episode.transition || "cut");
    const [summary, setSummary] = useState(episode.summary || "");
    const [uploadingBgm, setUploadingBgm] = useState(false);
    const [aligningBeats, setAligningBeats] = useState(false);
    const [resettingTrims, setResettingTrims] = useState(false);
    const [beatInfo, setBeatInfo] = useState<{ bpm: number; beatCount: number } | null>(null);

    // Shot editor draft
    const [title, setTitle] = useState("");
    const [sceneAssetId, setSceneAssetId] = useState("");
    const [characterAssetIds, setCharacterAssetIds] = useState<string[]>([]);
    const [speakerAssetId, setSpeakerAssetId] = useState("");
    const [dialogueMode, setDialogueMode] = useState("onscreen");
    const [dialogueStartSec, setDialogueStartSec] = useState(0);
    const [endState, setEndState] = useState("");
    const [continueFromPrev, setContinueFromPrev] = useState(false);
    const [durationSec, setDurationSec] = useState(8);
    const [cameraMove, setCameraMove] = useState("");
    const [lightingNote, setLightingNote] = useState("");
    const [keyframePrompt, setKeyframePrompt] = useState("");
    const [visualPrompt, setVisualPrompt] = useState("");
    const [dialogue, setDialogue] = useState("");
    const [audioMode, setAudioMode] = useState("");
    const [videoModel, setVideoModel] = useState("");
    const [trimStartSec, setTrimStartSec] = useState<number | null>(null);
    const [trimEndSec, setTrimEndSec] = useState<number | null>(null);
    const [subtitles, setSubtitles] = useState<DramaSubtitleLine[]>([]);

    useEffect(() => {
        setBgmVolume(episode.bgmVolume ?? 0.22);
        setTransition(episode.transition || "cut");
        setSummary(episode.summary || "");
        setBeatInfo(null);
    }, [episode.bgmStorageKey, episode.bgmVolume, episode.id, episode.summary, episode.transition]);

    useEffect(() => {
        if (!shot) return;
        setTitle(shot.title || "");
        setSceneAssetId(shot.sceneAssetId || "");
        setCharacterAssetIds(shot.characterAssetIds || []);
        setSpeakerAssetId(shot.speakerAssetId || "");
        setDialogueMode(shot.dialogueMode || "onscreen");
        setDialogueStartSec(shot.dialogueStartSec || 0);
        setEndState(shot.endState || "");
        setContinueFromPrev(Boolean(shot.continueFromPrev));
        setDurationSec(shot.durationSec || 8);
        setCameraMove(shot.cameraMove || "");
        setLightingNote(shot.lightingNote || "");
        setKeyframePrompt(shot.keyframePrompt || "");
        setVisualPrompt(shot.visualPrompt || "");
        setDialogue(shot.dialogue || "");
        setAudioMode(shot.audioMode || "");
        setVideoModel(shot.videoModel || "");
        setTrimStartSec(shot.trimStartSec ?? null);
        setTrimEndSec(shot.trimEndSec ?? null);
        setSubtitles(shot.subtitles || []);
    }, [shot]);

    const characters = assets.filter((a) => a.kind === "character");
    const scenes = assets.filter((a) => a.kind === "scene");
    const videoTakes = (shot?.takes || []).filter((t) => t.kind === "video" && t.status === "success" && t.storageKey);

    const handleUploadBgm = async (file: File) => {
        if (!token) return;
        setUploadingBgm(true);
        try {
            const key = `audio:drama-bgm-${nanoid(12)}`;
            await uploadWorkspaceFile(token, key, file);
            await onUpdateEpisode({ bgmStorageKey: key, bgmVolume, transition });
            message.success("背景音乐已上传");
        } catch (error) {
            message.error(error instanceof Error ? error.message : "上传背景音乐失败");
        } finally {
            setUploadingBgm(false);
        }
    };

    const readyVideoShots = shots.filter((s) => Boolean(s.videoStorageKey));
    const hasAnyTrim = shots.some((s) => !s.locked && (s.trimStartSec != null || s.trimEndSec != null));

    const handleBeatSyncTrims = async () => {
        if (!episode.bgmStorageKey) return;
        if (!readyVideoShots.length) {
            message.warning("请先拍完至少 1 个视频分镜再进行鼓点卡点");
            return;
        }
        setAligningBeats(true);
        try {
            const bgmUrl = workspaceFileUrl(episode.bgmStorageKey, userId, organizationId);
            const analysis = await analyzeAudioBeatsInBrowser(bgmUrl);
            setBeatInfo({ bpm: analysis.bpm, beatCount: analysis.beats.length });
            const plans = computeBeatAlignedTrims(shots, analysis.beats, analysis.durationSec);
            if (plans.length === 0) {
                message.info(`已测得 ${analysis.bpm} BPM，当前镜头切点已贴合鼓点或受台词保护无需调整`);
                return;
            }
            for (const plan of plans) {
                await onUpdateShot(plan.shotId, plan.clearTrim ? { clearTrim: true } : { trimEndSec: plan.nextTrimEndSec }, { silent: true });
            }
            message.success(`已测得 ${analysis.bpm} BPM，为 ${plans.length} 个镜头对齐鼓点切点（已自动避开台词）`);
        } catch (error) {
            message.error(error instanceof Error ? error.message : "BGM 鼓点分析失败");
        } finally {
            setAligningBeats(false);
        }
    };

    const handleResetAllTrims = async () => {
        const targets = shots.filter((s) => !s.locked && (s.trimStartSec != null || s.trimEndSec != null));
        if (!targets.length) return;
        setResettingTrims(true);
        try {
            for (const item of targets) {
                await onUpdateShot(item.id, { clearTrim: true }, { silent: true });
            }
            message.success(`已重置 ${targets.length} 个分镜的首尾裁切`);
        } catch (error) {
            message.error(error instanceof Error ? error.message : "重置裁切失败");
        } finally {
            setResettingTrims(false);
        }
    };

    const handleSaveShot = async () => {
        if (!shot) return;
        const payload: SaveDramaShotPayload = {
            title,
            sceneAssetId,
            characterAssetIds,
            speakerAssetId,
            dialogueMode,
            dialogueStartSec,
            endState,
            continueFromPrev,
            durationSec,
            cameraMove,
            lightingNote,
            keyframePrompt,
            visualPrompt,
            dialogue,
            audioMode,
            videoModel,
            subtitles,
        };
        if (trimStartSec === null && trimEndSec === null) {
            payload.clearTrim = true;
        } else {
            if (trimStartSec !== null) payload.trimStartSec = trimStartSec;
            if (trimEndSec !== null) payload.trimEndSec = trimEndSec;
        }
        await onUpdateShot(shot.id, payload);
    };

    return (
        <aside className="flex h-full w-full shrink-0 flex-col border-l border-border bg-card lg:w-[360px] xl:w-[390px]">
            <div className="border-b border-border px-3 py-2.5">
                <Segmented
                    block
                    value={panelTab}
                    onChange={(v) => onPanelTabChange(v as "compose" | "shot")}
                    options={[
                        { label: "整集连播与导出", value: "compose" },
                        { label: shot ? `分镜 #${shot.sortOrder}` : "当前分镜", value: "shot", disabled: !shot },
                    ]}
                />
            </div>

            {panelTab === "compose" || !shot ? (
                <div className="thin-scrollbar flex flex-1 flex-col gap-4 overflow-y-auto p-4">
                    <DramaEpisodePlayer key={episode.id} project={project} episode={episode} shots={shots} onSelectShot={onSelectShot} />

                    <div className="flex flex-col gap-2.5 rounded-xl border border-border bg-muted/20 p-3">
                        <span className="flex items-center gap-1.5 text-xs font-semibold text-foreground">
                            <Music2 className="size-3.5 text-primary" />
                            <span>转场与背景音乐（BGM）</span>
                        </span>
                        <div className="flex items-center justify-between gap-2">
                            <span className="text-xs text-muted-foreground">镜间转场</span>
                            <Segmented
                                size="small"
                                value={transition}
                                onChange={(val) => {
                                    const next = String(val);
                                    setTransition(next);
                                    void onUpdateEpisode({ transition: next });
                                }}
                                options={[
                                    { label: "干净硬切", value: "cut" },
                                    { label: "柔缓淡变", value: "fade" },
                                ]}
                            />
                        </div>
                        <div className="flex items-center justify-between gap-2">
                            <span className="text-xs text-muted-foreground">BGM 音轨</span>
                            <div className="flex items-center gap-1.5">
                                <input
                                    ref={bgmInputRef}
                                    type="file"
                                    accept="audio/*"
                                    className="hidden"
                                    onChange={(e) => {
                                        const file = e.target.files?.[0];
                                        if (file) void handleUploadBgm(file);
                                        e.target.value = "";
                                    }}
                                />
                                <Button size="small" icon={<Upload className="size-3.5" />} loading={uploadingBgm} onClick={() => bgmInputRef.current?.click()}>
                                    {episode.bgmStorageKey ? "更换 BGM" : "上传 BGM"}
                                </Button>
                                {episode.bgmStorageKey ? (
                                    <Button size="small" danger type="text" onClick={() => void onUpdateEpisode({ bgmStorageKey: "" })}>
                                        移除
                                    </Button>
                                ) : null}
                            </div>
                        </div>
                        {episode.bgmStorageKey ? (
                            <>
                                <audio controls preload="metadata" src={workspaceFileUrl(episode.bgmStorageKey, userId, organizationId)} className="h-8 w-full" />
                                <div className="flex items-center gap-3">
                                    <span className="shrink-0 text-xs text-muted-foreground">音量 {Math.round(bgmVolume * 100)}%</span>
                                    <Slider className="flex-1" min={0} max={1} step={0.02} value={bgmVolume} onChange={setBgmVolume} onChangeComplete={(v) => void onUpdateEpisode({ bgmVolume: v })} />
                                </div>
                                <div className="flex flex-wrap items-center justify-between gap-1.5 border-t border-border/60 pt-2">
                                    <div className="flex items-center gap-1.5">
                                        <Button size="small" icon={<Sparkles className="size-3" />} loading={aligningBeats} disabled={!readyVideoShots.length} onClick={() => void handleBeatSyncTrims()}>
                                            测 BPM & 鼓点卡点
                                        </Button>
                                        {hasAnyTrim ? (
                                            <Button size="small" type="text" icon={<RotateCcw className="size-3" />} loading={resettingTrims} onClick={() => void handleResetAllTrims()}>
                                                重置裁切
                                            </Button>
                                        ) : null}
                                    </div>
                                    {beatInfo ? (
                                        <Tag color="purple" className="!mr-0">
                                            {beatInfo.bpm} BPM · {beatInfo.beatCount} 拍
                                        </Tag>
                                    ) : null}
                                </div>
                            </>
                        ) : null}
                    </div>

                    <div className="flex flex-col gap-1.5">
                        <label className="text-xs font-medium text-muted-foreground">本集剧情记忆摘要（自动注入下一集拆镜防吃设定）</label>
                        <Input.TextArea
                            rows={3}
                            value={summary}
                            onChange={(e) => setSummary(e.target.value)}
                            onBlur={() => {
                                if (summary !== (episode.summary || "")) void onUpdateEpisode({ summary });
                            }}
                            placeholder="AI 拆镜时自动生成本集前情提要..."
                        />
                    </div>
                </div>
            ) : (
                <div className="thin-scrollbar flex flex-1 flex-col gap-3.5 overflow-y-auto p-4">
                    <div className="flex items-center justify-between gap-2">
                        <Input size="small" value={title} onChange={(e) => setTitle(e.target.value)} className="font-medium" />
                        <Button
                            size="small"
                            type={shot.locked ? "primary" : "default"}
                            icon={shot.locked ? <Lock className="size-3.5" /> : <Unlock className="size-3.5" />}
                            onClick={() => void onUpdateShot(shot.id, { locked: !shot.locked })}
                            title={shot.locked ? "已锁定（全自动跑片跳过）" : "未锁定"}
                        />
                        <Popconfirm title="删除这个分镜？" onConfirm={() => void onDeleteShot(shot.id)}>
                            <Button size="small" danger icon={<Trash2 className="size-3.5" />} />
                        </Popconfirm>
                    </div>

                    {/* Video preview + Take switcher */}
                    {shot.videoStorageKey ? (
                        <div className="flex flex-col gap-2">
                            <div className="overflow-hidden rounded-xl border border-border bg-black">
                                <video key={shot.videoStorageKey} controls preload="metadata" src={workspaceFileUrl(shot.videoStorageKey, userId, organizationId)} className="max-h-[240px] w-full object-contain" />
                            </div>
                            {videoTakes.length > 1 ? (
                                <div className="flex flex-wrap items-center gap-1.5">
                                    <span className="text-[11px] text-muted-foreground">候选版本：</span>
                                    {videoTakes.map((take, idx) => {
                                        const active = take.id === shot.selectedTakeId || take.storageKey === shot.videoStorageKey;
                                        return (
                                            <button
                                                key={take.id}
                                                type="button"
                                                onClick={() => void onSelectTake(shot.id, take.id)}
                                                className={`cursor-pointer rounded-md border px-2 py-0.5 transition ${active ? "border-primary bg-primary/15 text-primary" : "border-border bg-card text-muted-foreground hover:text-foreground"}`}
                                            >
                                                <span className="text-[11px] leading-none">{take.source === "canvas" ? `画布 v${videoTakes.length - idx}` : `v${videoTakes.length - idx}`}</span>
                                            </button>
                                        );
                                    })}
                                </div>
                            ) : null}
                        </div>
                    ) : null}

                    {/* Quick Shot Actions */}
                    <div className="grid grid-cols-2 gap-1.5">
                        <Button size="small" icon={<ImagePlus className="size-3.5" />} loading={busyKey === `kf:${shot.id}`} onClick={() => void onGenerateKeyframe(shot.id)}>
                            生成首帧
                        </Button>
                        <Button size="small" type="primary" icon={<Video className="size-3.5" />} loading={busyKey === `vid:${shot.id}`} onClick={() => void onGenerateVideo(shot.id)}>
                            {shot.videoStorageKey ? "重拍新版本" : "开拍视频"}
                        </Button>
                        <Button size="small" icon={<Mic className="size-3.5" />} loading={busyKey === `aud:${shot.id}`} onClick={() => void onGenerateAudio(shot.id)}>
                            生成配音
                        </Button>
                        <Button size="small" icon={<ShieldCheck className="size-3.5" />} loading={busyKey === `ins:${shot.id}`} disabled={!shot.videoStorageKey} onClick={() => void onInspectShot(shot.id)}>
                            质检与对时
                        </Button>
                        <Button size="small" icon={<ExternalLink className="size-3.5" />} loading={busyKey === `canvas:${shot.id}`} onClick={() => void onSendToCanvas(shot.id)}>
                            送画布精修
                        </Button>
                        <Button size="small" icon={<Clapperboard className="size-3.5" />} loading={busyKey === `sync:${shot.id}`} disabled={!shot.canvasProjectId} onClick={() => void onSyncFromCanvas(shot.id)}>
                            从画布回写
                        </Button>
                    </div>

                    {shot.inspectSummary ? (
                        <div className="rounded-lg border border-border bg-muted/30 p-2.5 text-xs text-muted-foreground">
                            <div className="mb-1 flex items-center gap-1.5 font-medium text-foreground">
                                <span>质检结论</span>
                                <Tag color={shot.inspectStatus === "passed" ? "success" : "warning"}>
                                    {shot.inspectStatus === "passed" ? "已通过" : shot.inspectStatus === "unavailable" ? "未能完成" : shot.inspectVerdict === "review_audio" ? "核对声音" : "需返工"}
                                </Tag>
                            </div>
                            <p className="m-0 leading-relaxed">{shot.inspectSummary}</p>
                        </div>
                    ) : null}

                    {/* Asset bindings */}
                    <div className="flex flex-col gap-2">
                        <div className="grid grid-cols-2 gap-2">
                            <div className="flex flex-col gap-1">
                                <span className="text-[11px] text-muted-foreground">关联场景</span>
                                <Select size="small" allowClear value={sceneAssetId || undefined} onChange={(v) => setSceneAssetId(v || "")} placeholder="选择场景" options={scenes.map((a) => ({ label: a.name, value: a.id }))} />
                            </div>
                            <div className="flex flex-col gap-1">
                                <span className="text-[11px] text-muted-foreground">主说话角色</span>
                                <Select size="small" allowClear value={speakerAssetId || undefined} onChange={(v) => setSpeakerAssetId(v || "")} placeholder="选择说话人" options={characters.map((a) => ({ label: a.name, value: a.id }))} />
                            </div>
                        </div>
                        <div className="flex flex-col gap-1">
                            <span className="text-[11px] text-muted-foreground">出场角色（自动注入定妆母图锁脸）</span>
                            <Select size="small" mode="multiple" value={characterAssetIds} onChange={setCharacterAssetIds} placeholder="勾选出场角色" options={characters.map((a) => ({ label: a.name, value: a.id }))} />
                        </div>
                    </div>

                    {/* Continuity, Model, Duration */}
                    <div className="flex flex-col gap-2 rounded-xl border border-border bg-muted/20 p-2.5">
                        <div className="flex items-center justify-between">
                            <span className="flex items-center gap-1 text-xs text-foreground">
                                <Link2 className="size-3.5 text-primary" />
                                <span>同场景接续上镜尾帧</span>
                            </span>
                            <Switch size="small" checked={continueFromPrev} onChange={setContinueFromPrev} />
                        </div>
                        <div className="grid grid-cols-2 gap-2">
                            <div className="flex flex-col gap-1">
                                <span className="text-[11px] text-muted-foreground">时长（秒）</span>
                                <InputNumber size="small" min={3} max={30} value={durationSec} onChange={(v) => setDurationSec(Number(v) || 10)} className="!w-full" />
                            </div>
                            <div className="flex flex-col gap-1">
                                <span className="text-[11px] text-muted-foreground">声音模式</span>
                                <Select
                                    size="small"
                                    value={audioMode}
                                    onChange={setAudioMode}
                                    options={[
                                        { label: "跟随全剧", value: "" },
                                        { label: "模型原生音画", value: "native" },
                                        { label: "角色 TTS 配音", value: "tts" },
                                    ]}
                                />
                            </div>
                        </div>
                        <div className="flex flex-col gap-1">
                            <span className="text-[11px] text-muted-foreground">单镜视频模型覆盖（可选）</span>
                            <ModelPicker config={config} capability="video" value={videoModel} onChange={setVideoModel} fullWidth placeholder="跟随剧目默认视频模型" />
                        </div>
                    </div>

                    <div className="flex flex-col gap-1">
                        <span className="text-[11px] text-muted-foreground">场次时段与物理光影锁（同场所有镜保持一致防昼夜跳变）</span>
                        <Input size="small" value={lightingNote} onChange={(e) => setLightingNote(e.target.value)} placeholder="例如：黎明前冷青蓝阴天微光，湿泥地面反冷光" />
                    </div>
                    <div className="flex flex-col gap-1">
                        <span className="text-[11px] text-muted-foreground">运镜与景别</span>
                        <Input size="small" value={cameraMove} onChange={(e) => setCameraMove(e.target.value)} placeholder="例如：固定中景起幅，随人物抬头缓推至近景" />
                    </div>
                    <div className="flex flex-col gap-1">
                        <span className="text-[11px] text-muted-foreground">首帧静态画面（仅描 t=0 单幅定格，防分屏漫画）</span>
                        <Input.TextArea rows={2} value={keyframePrompt} onChange={(e) => setKeyframePrompt(e.target.value)} placeholder="单一机位、单一瞬间的静态构图描述..." />
                    </div>
                    <div className="flex flex-col gap-1">
                        <span className="text-[11px] text-muted-foreground">视频连续动作推进（6–10s 单一动作节拍）</span>
                        <Input.TextArea rows={3} value={visualPrompt} onChange={(e) => setVisualPrompt(e.target.value)} />
                    </div>
                    <label className="flex flex-col gap-1">
                        <span className="text-[11px] text-muted-foreground">收尾画面 · 下一镜从这里接续</span>
                        <Input.TextArea rows={2} maxLength={400} value={endState} onChange={(e) => setEndState(e.target.value)} placeholder="人物站位、姿势和关键道具的最终状态" />
                    </label>
                    <div className="flex flex-col gap-1.5">
                        <div className="flex items-center justify-between gap-2">
                            <span className="text-[11px] text-muted-foreground">本镜唯一说话人台词 / 旁白</span>
                            <Segmented
                                size="small"
                                value={dialogueMode}
                                onChange={(v) => setDialogueMode(String(v))}
                                options={[
                                    { label: "出镜对白", value: "onscreen" },
                                    { label: "画外音旁白", value: "voiceover" },
                                ]}
                            />
                        </div>
                        <Input.TextArea rows={2} value={dialogue} onChange={(e) => setDialogue(e.target.value)} />
                        {dialogue.trim() ? (
                            <label className="flex items-center justify-between gap-2">
                                <span className="text-xs text-muted-foreground">计划开口时间（原片秒数）</span>
                                <InputNumber size="small" min={0} max={Math.max(0, durationSec - 0.1)} step={0.1} value={dialogueStartSec} onChange={(v) => setDialogueStartSec(v ?? 0)} />
                            </label>
                        ) : null}
                    </div>

                    {/* Trim */}
                    <div className="flex flex-col gap-1.5 rounded-xl border border-border bg-muted/20 p-2.5">
                        <div className="flex items-center justify-between">
                            <span className="flex items-center gap-1 text-xs font-medium text-foreground">
                                <Scissors className="size-3.5 text-primary" />
                                <span>首尾裁切（秒，合片生效）</span>
                            </span>
                            {trimStartSec !== null || trimEndSec !== null ? (
                                <Button
                                    size="small"
                                    type="link"
                                    className="!h-auto !p-0 !text-xs"
                                    onClick={() => {
                                        setTrimStartSec(null);
                                        setTrimEndSec(null);
                                    }}
                                >
                                    重置
                                </Button>
                            ) : null}
                        </div>
                        <div className="grid grid-cols-2 gap-2">
                            <InputNumber size="small" min={0} step={0.1} placeholder="开始秒" value={trimStartSec} onChange={setTrimStartSec} className="!w-full" />
                            <InputNumber size="small" min={0} step={0.1} placeholder="结束秒" value={trimEndSec} onChange={setTrimEndSec} className="!w-full" />
                        </div>
                    </div>

                    {/* Timed Subtitles */}
                    <div className="flex flex-col gap-1.5">
                        <div className="flex items-center justify-between">
                            <span className="text-xs font-medium text-foreground">分时字幕 · 原片秒数</span>
                            <Button size="small" type="dashed" icon={<Plus className="size-3" />} onClick={() => setSubtitles([...subtitles, { text: "", startSec: 0, endSec: Math.max(2, durationSec - 0.5) }])}>
                                添加字幕
                            </Button>
                        </div>
                        {shot.manualSubtitles ? (
                            <div className="flex items-center justify-between gap-2">
                                <span className="text-xs text-muted-foreground">复检保留手动字幕</span>
                                <Button size="small" type="link" onClick={() => void onUpdateShot(shot.id, { manualSubtitles: false, subtitles: [] })}>
                                    恢复自动对时
                                </Button>
                            </div>
                        ) : null}
                        <div className="flex flex-col gap-1.5">
                            {subtitles.map((line, idx) => (
                                <div key={idx} className="flex flex-col gap-1 rounded-lg border border-border bg-background p-2">
                                    <Input
                                        size="small"
                                        value={line.text}
                                        placeholder="纯字幕文本"
                                        onChange={(e) => {
                                            const next = [...subtitles];
                                            next[idx] = { ...line, text: e.target.value };
                                            setSubtitles(next);
                                        }}
                                    />
                                    <div className="flex items-center gap-1.5">
                                        <InputNumber
                                            size="small"
                                            min={0}
                                            step={0.1}
                                            value={line.startSec}
                                            onChange={(v) => {
                                                const next = [...subtitles];
                                                next[idx] = { ...line, startSec: Number(v) || 0 };
                                                setSubtitles(next);
                                            }}
                                            className="!w-20"
                                        />
                                        <span className="text-[11px] text-muted-foreground">~</span>
                                        <InputNumber
                                            size="small"
                                            min={0}
                                            step={0.1}
                                            value={line.endSec}
                                            onChange={(v) => {
                                                const next = [...subtitles];
                                                next[idx] = { ...line, endSec: Number(v) || 1 };
                                                setSubtitles(next);
                                            }}
                                            className="!w-20"
                                        />
                                        <span className="text-[11px] text-muted-foreground">秒</span>
                                        <Button size="small" type="text" danger className="ml-auto" icon={<Trash2 className="size-3" />} onClick={() => setSubtitles(subtitles.filter((_, i) => i !== idx))} />
                                    </div>
                                </div>
                            ))}
                        </div>
                    </div>

                    <Button type="primary" block loading={busyKey === `save:${shot.id}`} onClick={() => void handleSaveShot()}>
                        保存分镜修改
                    </Button>
                </div>
            )}
        </aside>
    );
}
