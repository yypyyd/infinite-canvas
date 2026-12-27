import type { DramaPipelineStage, DramaShot } from "@/services/api/drama";

export type DramaPipelineStep = {
    key: DramaPipelineStage;
    label: string;
    shortLabel: string;
};

export const PIPELINE_STEPS: DramaPipelineStep[] = [
    { key: "script", label: "①拆镜", shortLabel: "拆镜" },
    { key: "assets", label: "②定妆", shortLabel: "定妆" },
    { key: "keyframes", label: "③首帧", shortLabel: "首帧" },
    { key: "videos", label: "④视频", shortLabel: "视频" },
    { key: "inspect", label: "⑤质检", shortLabel: "质检" },
    { key: "compose", label: "⑥交付", shortLabel: "交付" },
];

export function stageIndex(stage: DramaPipelineStage): number {
    if (stage === "done") return PIPELINE_STEPS.length;
    return PIPELINE_STEPS.findIndex((s) => s.key === stage);
}

export function elapsedSecondsSince(iso?: string, nowMs = Date.now()): number {
    if (!iso) return 0;
    const ts = Date.parse(iso);
    if (!Number.isFinite(ts)) return 0;
    return Math.max(0, Math.floor((nowMs - ts) / 1000));
}

export function formatElapsed(sec: number): string {
    if (sec < 60) return `${sec}s`;
    const m = Math.floor(sec / 60);
    const s = sec % 60;
    return `${m}分${s < 10 ? "0" : ""}${s}秒`;
}

export function isLandscapeAspectRatio(ratio?: string): boolean {
    if (!ratio) return false;
    const parts = ratio.split(":").map((v) => Number(v));
    if (parts.length === 2 && Number.isFinite(parts[0]) && Number.isFinite(parts[1]) && parts[1] > 0) {
        return parts[0] > parts[1];
    }
    return ratio === "16:9" || ratio === "4:3";
}

export function getListMediaBoxClass(ratio?: string): string {
    switch (ratio) {
        case "16:9":
            return "w-[192px] aspect-[16/9]";
        case "4:3":
            return "w-[164px] aspect-[4/3]";
        case "1:1":
            return "w-[132px] aspect-square";
        case "3:4":
            return "w-[116px] aspect-[3/4]";
        default:
            return "w-[104px] aspect-[9/16]";
    }
}

export function getGridMediaBoxClass(ratio?: string): string {
    switch (ratio) {
        case "16:9":
            return "w-full aspect-[16/9]";
        case "4:3":
            return "w-full aspect-[4/3]";
        case "1:1":
            return "w-full aspect-square max-h-[260px]";
        case "3:4":
            return "w-full aspect-[3/4] max-h-[280px]";
        default:
            return "w-full aspect-[9/16] max-h-[280px]";
    }
}

export type ShotFilterKey = "all" | "pending" | "review" | "passed";

export function matchesShotFilter(shot: DramaShot, filter: ShotFilterKey): boolean {
    if (filter === "all") return true;
    if (filter === "pending") return !shot.videoStorageKey;
    if (filter === "passed") return Boolean(shot.videoStorageKey) && shot.inspectStatus === "passed" && shot.status === "ready";
    return Boolean(shot.videoStorageKey) && (shot.inspectStatus !== "passed" || shot.status !== "ready");
}
