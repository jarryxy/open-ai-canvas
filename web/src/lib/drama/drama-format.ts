import type { DramaCast, DramaCastKind, DramaStatus } from "@/services/api/drama";

// 短剧文案与数字格式：制作台和精修画布共用，避免两边各写一份。

export const DRAMA_CAST_KIND_LABEL: Record<DramaCastKind | "image", string> = { character: "角色", prop: "道具", scene: "场景", image: "图片" };

export const DRAMA_STATUS_LABEL: Record<DramaStatus, string> = { draft: "未开始", running: "制作中", paused: "已暂停", completed: "已完成" };

export function formatDuration(ms: number) {
    const seconds = Math.max(0, Math.round(ms / 1000));
    const minutes = Math.floor(seconds / 60);
    return minutes ? `${minutes}分${String(seconds % 60).padStart(2, "0")}秒` : `${seconds}秒`;
}

export function dramaCastDisplayName(cast: Pick<DramaCast, "name" | "lookName">) {
    return cast.lookName ? `${cast.name} · ${cast.lookName}` : cast.name;
}

export function formatDramaCredits(microcredits: number) {
    const credits = microcredits / 1_000_000;
    if (credits >= 10_000) return `${(credits / 10_000).toFixed(credits >= 100_000 ? 0 : 1)}万`;
    return credits.toLocaleString("zh-CN", { maximumFractionDigits: credits >= 100 ? 0 : 2 });
}
