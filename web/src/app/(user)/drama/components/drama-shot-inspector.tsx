"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { App, Button, Collapse, Input, InputNumber, Popconfirm, Segmented, Select, Slider, Switch, Tag, Tooltip } from "antd";
import type { CollapseProps } from "antd";
import { Clapperboard, ExternalLink, Film, ImagePlus, Link2, Lock, Mic, Music2, Plus, RotateCcw, Save, Scissors, ShieldCheck, Sparkles, Trash2, Unlock, Upload, Video } from "lucide-react";
import { nanoid } from "nanoid";

import { ModelPicker } from "@/components/model-picker";
import { analyzeAudioBeatsInBrowser, computeBeatAlignedTrims } from "@/lib/browser-audio-beats";
import { dramaVideoModelRequiresKeyframe } from "@/lib/video-reference";
import type { DramaAsset, DramaEpisode, DramaProject, DramaShot, DramaSubtitleLine, SaveDramaEpisodePayload, SaveDramaShotPayload } from "@/services/api/drama";
import { uploadWorkspaceFile, workspaceFileUrl } from "@/services/api/workspace";
import { useConfigStore, useEffectiveConfig } from "@/stores/use-config-store";
import { useUserStore } from "@/stores/use-user-store";
import { DramaEpisodePlayer } from "./drama-episode-player";

type DramaShotInspectorProps = {
    project: DramaProject;
    episode: DramaEpisode;
    assets: DramaAsset[];
    shots: DramaShot[];
    shot: DramaShot | null;
    panelTab: "compose" | "shot";
    isVisible: boolean;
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
    isVisible,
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
    const managedModels = useConfigStore((s) => s.publicSettings?.modelChannel.models);
    const token = useUserStore((s) => s.token);
    const userId = useUserStore((s) => s.user?.id || "");
    const organizationId = useUserStore((s) => s.user?.organizationId || "");
    const bgmInputRef = useRef<HTMLInputElement>(null);

    const [bgmVolume, setBgmVolume] = useState(episode.bgmVolume ?? 0.22);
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
    const [shotSize, setShotSize] = useState("");
    const [cameraAngle, setCameraAngle] = useState("");
    const [staging, setStaging] = useState("");
    const [performance, setPerformance] = useState("");
    const [soundDesign, setSoundDesign] = useState("");
    const [trimDirty, setTrimDirty] = useState(false);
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
        setShotSize(shot.shotSize || "");
        setCameraAngle(shot.cameraAngle || "");
        setStaging(shot.staging || "");
        setPerformance(shot.performance || "");
        setSoundDesign(shot.soundDesign || "");
        setTrimDirty(false);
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

    const { characters, scenes } = useMemo(() => {
        const chars: DramaAsset[] = [];
        const scns: DramaAsset[] = [];
        for (const a of assets) {
            if (a.kind === "character") chars.push(a);
            else if (a.kind === "scene") scns.push(a);
        }
        return { characters: chars, scenes: scns };
    }, [assets]);

    const videoTakes = useMemo(() => (shot?.takes || []).filter((t) => t.kind === "video" && t.status === "success" && t.storageKey), [shot?.takes]);
    const readyVideoShots = useMemo(() => shots.filter((s) => Boolean(s.videoStorageKey)), [shots]);
    const hasAnyTrim = useMemo(() => shots.some((s) => !s.locked && (s.trimStartSec != null || s.trimEndSec != null)), [shots]);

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

    const handleSaveShot = useCallback(async () => {
        if (!shot) return;
        const payload: SaveDramaShotPayload = {
            title,
            sceneAssetId,
            characterAssetIds,
            speakerAssetId,
            dialogueMode,
            dialogueStartSec,
            endState,
            shotSize,
            cameraAngle,
            staging,
            performance,
            soundDesign,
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
        if (trimDirty) {
            if (trimStartSec === null && trimEndSec === null) {
                payload.clearTrim = true;
            } else {
                if (trimStartSec !== null) payload.trimStartSec = trimStartSec;
                if (trimEndSec !== null) payload.trimEndSec = trimEndSec;
            }
        }
        await onUpdateShot(shot.id, payload);
        setTrimDirty(false);
    }, [
        audioMode,
        cameraAngle,
        cameraMove,
        characterAssetIds,
        continueFromPrev,
        dialogue,
        dialogueMode,
        dialogueStartSec,
        durationSec,
        endState,
        keyframePrompt,
        lightingNote,
        onUpdateShot,
        performance,
        sceneAssetId,
        shot,
        shotSize,
        soundDesign,
        speakerAssetId,
        staging,
        subtitles,
        title,
        trimDirty,
        trimEndSec,
        trimStartSec,
        videoModel,
        visualPrompt,
    ]);

    const saveShotRef = useRef(handleSaveShot);
    saveShotRef.current = handleSaveShot;

    const canShortcutSave = isVisible && panelTab === "shot" && Boolean(shot);

    useEffect(() => {
        if (!canShortcutSave) return;
        const onKeyDown = (e: KeyboardEvent) => {
            if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "s") {
                e.preventDefault();
                void saveShotRef.current();
            }
        };
        window.addEventListener("keydown", onKeyDown);
        return () => window.removeEventListener("keydown", onKeyDown);
    }, [canShortcutSave]);

    const composeCollapseItems: CollapseProps["items"] = [
        {
            key: "bgm",
            label: (
                <span className="inline-flex items-center gap-1.5 text-xs font-semibold text-foreground">
                    <Music2 className="size-3.5 text-primary" />
                    <span>转场与 BGM / 鼓点卡点</span>
                </span>
            ),
            extra: episode.bgmStorageKey ? (
                <Tag color="purple" className="!mr-0 !text-[10px]">
                    已配乐
                </Tag>
            ) : null,
            children: (
                <div className="flex flex-col gap-2.5">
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
                    {transition === "fade" ? (
                        <span className="text-[11px] text-muted-foreground">柔缓淡变在镜头间做约 0.35s 叠化；尾帧接力镜头自动保持硬切，避免连续动作叠出重影。</span>
                    ) : null}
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
            ),
        },
        {
            key: "summary",
            label: <span className="text-xs font-semibold text-foreground">本集剧情记忆摘要</span>,
            children: (
                <div className="flex flex-col gap-1.5">
                    <span className="text-[11px] text-muted-foreground">自动注入下一集拆镜防吃设定</span>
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
            ),
        },
    ];

    const shotCollapseItems: CollapseProps["items"] = shot
        ? [
              {
                  key: "core",
                  label: <span className="text-xs font-semibold text-foreground">导演核心</span>,
                  children: (
                      <div className="flex flex-col gap-2.5">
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

                          <div className="flex flex-col gap-1">
                              <span className="text-[11px] text-muted-foreground">画面动作描写（2–10s 成片动作节拍，一镜一转折）</span>
                              <Input.TextArea rows={3} value={visualPrompt} onChange={(e) => setVisualPrompt(e.target.value)} placeholder="描述画面连续动作与表演..." />
                          </div>

                          <div className="flex flex-col gap-1.5">
                              <div className="flex flex-wrap items-center justify-between gap-1.5">
                                  <span className="text-[11px] text-muted-foreground">台词 / 旁白</span>
                                  <div className="flex items-center gap-1.5">
                                      <Segmented
                                          size="small"
                                          value={dialogueMode}
                                          onChange={(v) => setDialogueMode(String(v))}
                                          options={[
                                              { label: "对白", value: "onscreen" },
                                              { label: "旁白", value: "voiceover" },
                                          ]}
                                      />
                                      <Button size="small" icon={<Mic className="size-3" />} loading={busyKey === `aud:${shot.id}`} onClick={() => void onGenerateAudio(shot.id)}>
                                          配音
                                      </Button>
                                  </div>
                              </div>
                              <Input.TextArea rows={2} value={dialogue} onChange={(e) => setDialogue(e.target.value)} placeholder="本镜唯一说话人台词或旁白" />
                              {dialogue.trim() ? (
                                  <label className="flex items-center justify-between gap-2">
                                      <span className="text-xs text-muted-foreground">计划开口时间（秒）</span>
                                      <InputNumber size="small" min={0} max={Math.max(0, durationSec - 0.1)} step={0.1} value={dialogueStartSec} onChange={(v) => setDialogueStartSec(v ?? 0)} />
                                  </label>
                              ) : null}
                          </div>
                      </div>
                  ),
              },
              {
                  key: "camera",
                  label: <span className="text-xs font-semibold text-foreground">景别机位、表演与模型</span>,
                  children: (
                      <div className="flex flex-col gap-2.5">
                          <div className="flex items-center justify-between rounded-lg border border-border bg-muted/20 px-2.5 py-2">
                              <span className="flex items-center gap-1 text-xs text-foreground">
                                  <Link2 className="size-3.5 text-primary" />
                                  <span>尾帧接力上一镜（连续动作）</span>
                              </span>
                              <Switch size="small" checked={continueFromPrev} onChange={setContinueFromPrev} />
                          </div>

                          <div className="grid grid-cols-2 gap-2">
                              <div className="flex flex-col gap-1">
                                  <span className="text-[11px] text-muted-foreground">成片剪辑时长（秒）</span>
                                  <InputNumber size="small" min={2} max={30} value={durationSec} onChange={(v) => setDurationSec(Number(v) || 4)} className="!w-full" />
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

                          <div className="grid grid-cols-2 gap-2">
                              <div className="flex flex-col gap-1">
                                  <span className="text-[11px] text-muted-foreground">景别（锁定切线占比）</span>
                                  <Select
                                      size="small"
                                      allowClear
                                      value={shotSize || undefined}
                                      onChange={(v) => setShotSize(v || "")}
                                      placeholder="选择景别"
                                      options={["大特写", "特写", "近景", "中近景", "中景", "全景", "远景"].map((s) => ({ label: s, value: s }))}
                                  />
                              </div>
                              <div className="flex flex-col gap-1">
                                  <span className="text-[11px] text-muted-foreground">静态机位角度（首帧）</span>
                                  <Input size="small" value={cameraAngle} onChange={(e) => setCameraAngle(e.target.value)} placeholder="如：平视微仰15°、过肩侧拍" />
                              </div>
                          </div>

                          <div className="flex flex-col gap-1">
                              <span className="text-[11px] text-muted-foreground">运镜方式（单镜只写一种）</span>
                              <Input size="small" value={cameraMove} onChange={(e) => setCameraMove(e.target.value)} placeholder="如：固定机位 / 缓慢推近 / 轻微横移" />
                          </div>

                          <div className="flex flex-col gap-1">
                              <span className="text-[11px] text-muted-foreground">空间站位与朝向（胸口头朝向分离）</span>
                              <Input size="small" value={staging} onChange={(e) => setStaging(e.target.value)} placeholder="如：立于画面左1/3处面朝右，胸口侧对镜头，头转向门口" />
                          </div>

                          <div className="flex flex-col gap-1">
                              <span className="text-[11px] text-muted-foreground">微表情与肌肉表演（替代抽象心理词）</span>
                              <Input size="small" value={performance} onChange={(e) => setPerformance(e.target.value)} placeholder="如：下眼睑微收，咬肌轻绷，指节发白后缓缓松开" />
                          </div>

                          <div className="flex flex-col gap-1">
                              <span className="text-[11px] text-muted-foreground">单镜视频模型覆盖（可选）</span>
                              <ModelPicker config={config} capability="video" value={videoModel} onChange={setVideoModel} fullWidth placeholder="跟随剧目默认视频模型" />
                          </div>

                          <div className="flex flex-col gap-1">
                              <span className="text-[11px] text-muted-foreground">场次时段与光影锁</span>
                              <Input size="small" value={lightingNote} onChange={(e) => setLightingNote(e.target.value)} placeholder="如：黎明前冷青蓝阴天微光，湿泥地面反光" />
                          </div>

                          <div className="flex flex-col gap-1">
                              <span className="text-[11px] text-muted-foreground">环境与动作音效（不含配乐）</span>
                              <Input size="small" value={soundDesign} onChange={(e) => setSoundDesign(e.target.value)} placeholder="如：雨打青瓦声、远处闷雷、剑鞘轻鸣" />
                          </div>

                          <div className="flex flex-col gap-1">
                              <span className="text-[11px] text-muted-foreground">首帧静态画面（t=0 单幅定格）</span>
                              <Input.TextArea rows={2} value={keyframePrompt} onChange={(e) => setKeyframePrompt(e.target.value)} placeholder="单一机位、单一瞬间的静态构图描述..." />
                          </div>

                          <div className="flex flex-col gap-1">
                              <span className="text-[11px] text-muted-foreground">收尾画面 · 下一镜接续状态</span>
                              <Input.TextArea rows={2} maxLength={400} value={endState} onChange={(e) => setEndState(e.target.value)} placeholder="人物站位、姿势与关键道具的最终状态" />
                          </div>
                      </div>
                  ),
              },
              {
                  key: "trim",
                  label: <span className="text-xs font-semibold text-foreground">裁切与分时字幕</span>,
                  extra: subtitles.length > 0 || trimStartSec !== null || trimEndSec !== null ? <span className="text-[10px] text-muted-foreground">{subtitles.length} 条字幕</span> : null,
                  children: (
                      <div className="flex flex-col gap-3">
                          <div className="flex flex-col gap-1.5 rounded-lg border border-border bg-muted/20 p-2">
                              <div className="flex items-center justify-between">
                                  <span className="flex items-center gap-1 text-xs font-medium text-foreground">
                                      <Scissors className="size-3.5 text-primary" />
                                      <span>首尾裁切（秒）</span>
                                  </span>
                                  <div className="flex items-center gap-2">
                                      {shot.trimAuto ? (
                                          <Tag color="green" className="!mr-0 !text-[10px]">
                                              自动剪辑·护台词
                                          </Tag>
                                      ) : null}
                                      <Button
                                          size="small"
                                          type="link"
                                          className="!h-auto !p-0 !text-xs"
                                          onClick={() => {
                                              setTrimStartSec(null);
                                              setTrimEndSec(null);
                                              setTrimDirty(false);
                                              void onUpdateShot(shot.id, { trimAuto: true, clearTrim: true });
                                          }}
                                      >
                                          恢复自动出点
                                      </Button>
                                  </div>
                              </div>
                              <div className="grid grid-cols-2 gap-2">
                                  <InputNumber
                                      size="small"
                                      min={0}
                                      step={0.1}
                                      placeholder="开始秒"
                                      value={trimStartSec}
                                      onChange={(v) => {
                                          setTrimDirty(true);
                                          setTrimStartSec(v);
                                      }}
                                      className="!w-full"
                                  />
                                  <InputNumber
                                      size="small"
                                      min={0}
                                      step={0.1}
                                      placeholder="结束秒"
                                      value={trimEndSec}
                                      onChange={(v) => {
                                          setTrimDirty(true);
                                          setTrimEndSec(v);
                                      }}
                                      className="!w-full"
                                  />
                              </div>
                          </div>

                          <div className="flex flex-col gap-1.5">
                              <div className="flex items-center justify-between">
                                  <span className="text-xs font-medium text-foreground">分时字幕 · 原片秒数</span>
                                  <Button size="small" type="dashed" icon={<Plus className="size-3" />} onClick={() => setSubtitles((prev) => [...prev, { text: "", startSec: 0, endSec: Math.max(2, durationSec - 0.5) }])}>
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
                                                  setSubtitles((prev) => prev.map((item, i) => (i === idx ? { ...item, text: e.target.value } : item)));
                                              }}
                                          />
                                          <div className="flex items-center gap-1.5">
                                              <InputNumber
                                                  size="small"
                                                  min={0}
                                                  step={0.1}
                                                  value={line.startSec}
                                                  onChange={(v) => {
                                                      setSubtitles((prev) => prev.map((item, i) => (i === idx ? { ...item, startSec: Number(v) || 0 } : item)));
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
                                                      setSubtitles((prev) => prev.map((item, i) => (i === idx ? { ...item, endSec: Number(v) || 1 } : item)));
                                                  }}
                                                  className="!w-20"
                                              />
                                              <span className="text-[11px] text-muted-foreground">秒</span>
                                              <Button size="small" type="text" danger className="ml-auto" icon={<Trash2 className="size-3" />} onClick={() => setSubtitles((prev) => prev.filter((_, i) => i !== idx))} />
                                          </div>
                                      </div>
                                  ))}
                              </div>
                          </div>
                      </div>
                  ),
              },
          ]
        : [];

    return (
        <div className="flex h-full min-h-0 w-full flex-col overflow-hidden bg-card">
            {/* Top Mode Switcher */}
            <div className="shrink-0 border-b border-border px-3 py-2">
                <Segmented
                    block
                    value={panelTab}
                    onChange={(v) => onPanelTabChange(v as "compose" | "shot")}
                    options={[
                        { label: "整集连播与导出", value: "compose" },
                        { label: shot ? `分镜 #${shot.sortOrder}` : "单镜精调", value: "shot", disabled: !shot },
                    ]}
                />
            </div>

            {panelTab === "compose" || !shot ? (
                <DramaEpisodePlayer
                    key={episode.id}
                    project={project}
                    episode={episode}
                    shots={shots}
                    onSelectShot={onSelectShot}
                    middleContent={<Collapse size="small" defaultActiveKey={episode.bgmStorageKey ? ["bgm"] : []} items={composeCollapseItems} />}
                />
            ) : (
                <div className="flex min-h-0 flex-1 flex-col overflow-hidden">
                    {/* Sticky Header: Title + Lock/Delete + Compact Preview + Takes + 4-Grid Actions */}
                    <div className="flex shrink-0 flex-col gap-2 border-b border-border/60 p-3">
                        <div className="flex items-center gap-1.5">
                            <Input size="small" value={title} onChange={(e) => setTitle(e.target.value)} className="font-medium" placeholder="分镜标题" />
                            <Tooltip title={shot.locked ? "已锁定（全自动跳过）" : "锁定分镜"}>
                                <Button size="small" type={shot.locked ? "primary" : "default"} icon={shot.locked ? <Lock className="size-3.5" /> : <Unlock className="size-3.5" />} onClick={() => void onUpdateShot(shot.id, { locked: !shot.locked })} />
                            </Tooltip>
                            <Popconfirm title="删除这个分镜？" onConfirm={() => void onDeleteShot(shot.id)}>
                                <Button size="small" danger icon={<Trash2 className="size-3.5" />} />
                            </Popconfirm>
                        </div>

                        {/* Compact Media Preview (max-h-[180px], uncropped) */}
                        {shot.videoStorageKey ? (
                            <div className="overflow-hidden rounded-xl border border-border bg-black">
                                <video
                                    key={shot.videoStorageKey}
                                    controls
                                    preload="metadata"
                                    poster={shot.keyframeStorageKey ? workspaceFileUrl(shot.keyframeStorageKey, userId, organizationId, "preview") : undefined}
                                    src={workspaceFileUrl(shot.videoStorageKey, userId, organizationId)}
                                    className="max-h-[180px] w-full object-contain"
                                />
                            </div>
                        ) : shot.keyframeStorageKey ? (
                            <div className="flex items-center justify-center overflow-hidden rounded-xl border border-border bg-muted/40">
                                <img src={workspaceFileUrl(shot.keyframeStorageKey, userId, organizationId, "preview")} alt={shot.title} className="max-h-[180px] w-full object-contain" />
                            </div>
                        ) : (
                            <div className="flex h-20 items-center justify-center gap-2 rounded-xl border border-dashed border-border bg-muted/20 text-xs text-muted-foreground">
                                <Film className="size-4 opacity-50" />
                                <span>尚未生成首帧或视频</span>
                            </div>
                        )}

                        {videoTakes.length > 1 ? (
                            <div className="flex flex-wrap items-center gap-1">
                                <span className="text-[11px] text-muted-foreground">版本：</span>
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

                        {/* Compact 4-Grid Actions */}
                        <div className="flex flex-col gap-1.5">
                            <div className="grid grid-cols-4 gap-1">
                                <Button size="small" icon={<ImagePlus className="size-3" />} loading={busyKey === `kf:${shot.id}`} onClick={() => void onGenerateKeyframe(shot.id)} className="!px-1.5">
                                    首帧
                                </Button>
                                {(() => {
                                    const shotPos = shots.findIndex((s) => s.id === shot.id);
                                    const prevShot = shotPos > 0 ? shots[shotPos - 1] : undefined;
                                    const prevHasVideo = Boolean(prevShot?.videoStorageKey);
                                    const relayMissingPrev = Boolean(shot.continueFromPrev && !shot.keyframeStorageKey && !prevHasVideo);
                                    const needsKf =
                                        !relayMissingPrev &&
                                        !shot.keyframeStorageKey &&
                                        !shot.continueFromPrev &&
                                        dramaVideoModelRequiresKeyframe(managedModels, videoModel || shot.videoModel || project.videoModel);
                                    const tip = relayMissingPrev
                                        ? "尾帧接力镜头需前镜先拍出视频：请先拍前镜（也可点左侧「首帧」为本镜单独出首帧）"
                                        : needsKf
                                          ? "所选模型需先有首帧：点击直接生成首帧，避免把角色定妆立绘当开场画面浪费算力"
                                          : undefined;
                                    return (
                                        <Tooltip title={tip}>
                                            <span className="block">
                                                <Button
                                                    size="small"
                                                    type="primary"
                                                    icon={needsKf ? <ImagePlus className="size-3" /> : <Video className="size-3" />}
                                                    loading={busyKey === (needsKf ? `kf:${shot.id}` : `vid:${shot.id}`)}
                                                    disabled={relayMissingPrev}
                                                    onClick={() => void (needsKf ? onGenerateKeyframe(shot.id) : onGenerateVideo(shot.id))}
                                                    className="!w-full !px-1.5"
                                                >
                                                    {relayMissingPrev ? "先拍前镜" : needsKf ? "先出首帧" : "拍视频"}
                                                </Button>
                                            </span>
                                        </Tooltip>
                                    );
                                })()}
                                <Button size="small" icon={<ShieldCheck className="size-3" />} loading={busyKey === `ins:${shot.id}`} disabled={!shot.videoStorageKey} onClick={() => void onInspectShot(shot.id)} className="!px-1.5">
                                    质检
                                </Button>
                                <Button size="small" icon={<ExternalLink className="size-3" />} loading={busyKey === `canvas:${shot.id}`} onClick={() => void onSendToCanvas(shot.id)} className="!px-1.5">
                                    画布
                                </Button>
                            </div>
                            {!shot.keyframeStorageKey && dramaVideoModelRequiresKeyframe(managedModels, videoModel || shot.videoModel || project.videoModel) ? (
                                <span className="text-[11px] leading-snug text-muted-foreground">无首帧提示：当前模型需先有首帧再拍视频；尾帧接力镜在前镜出片后会自动抽取前镜尾帧。</span>
                            ) : null}
                        </div>

                        {shot.canvasProjectId ? (
                            <Button size="small" block icon={<Clapperboard className="size-3.5" />} loading={busyKey === `sync:${shot.id}`} onClick={() => void onSyncFromCanvas(shot.id)}>
                                从画布回写最新视频
                            </Button>
                        ) : null}
                    </div>

                    {/* Middle Single Scroll Area: Inspect Summary + 3-Group Accordion */}
                    <div className="thin-scrollbar flex min-h-0 flex-1 flex-col gap-2.5 overflow-y-auto p-3">
                        {shot.inspectSummary ? (
                            <div className="rounded-lg border border-border bg-muted/30 p-2.5 text-xs text-muted-foreground">
                                <div className="mb-1 flex items-center gap-1.5 font-medium text-foreground">
                                    <span>质检结论</span>
                                    <Tag color={shot.inspectStatus === "passed" ? "success" : "warning"} className="!mr-0">
                                        {shot.inspectStatus === "passed" ? "已通过" : shot.inspectStatus === "unavailable" ? "未能完成" : shot.inspectVerdict === "review_audio" ? "核对声音" : "需返工"}
                                    </Tag>
                                </div>
                                <p className="m-0 leading-relaxed">{shot.inspectSummary}</p>
                            </div>
                        ) : null}

                        <Collapse size="small" defaultActiveKey={["core"]} items={shotCollapseItems} />
                    </div>

                    {/* Sticky Bottom Save Bar */}
                    <div className="shrink-0 border-t border-border bg-card p-3">
                        <Button type="primary" block icon={<Save className="size-3.5" />} loading={busyKey === `save:${shot.id}`} onClick={() => void handleSaveShot()}>
                            保存分镜修改
                        </Button>
                    </div>
                </div>
            )}
        </div>
    );
}
