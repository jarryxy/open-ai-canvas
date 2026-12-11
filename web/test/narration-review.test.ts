import { describe, expect, test } from "bun:test";
import { narrationBatchPrompts, narrationPromptReady } from "../src/lib/narration/review";
import { narrationEpisodeProgress } from "../src/lib/narration/progress";
import { narrationWorkflow } from "../src/lib/narration/workflow";
import { narrationPromptState } from "../src/lib/narration/prompt";
import type { NarrationDetail, NarrationShot } from "../src/services/api/narration";

const shot = (id: string, prompt: string, props: Partial<NarrationShot> = {}): NarrationShot => ({ id, startMs: 0, endMs: 1000, cueIds: [], assetIds: [], action: "抬眼", imagePrompt: "近景", videoPrompt: prompt, ...props });
const data = {
    episode: { id: "e", revision: 1 },
    shots: [
        shot("empty", ""),
        shot("ai", "旧稿", { promptStatus: "review", promptSource: "ai" }),
        shot("manual", "精修", { promptStatus: "review", promptSource: "manual", resourceId: "current" }),
        shot("rewrite", "采用稿", { promptStatus: "review", promptSource: "rewrite" }),
        shot("legacy", "已有正文"),
        shot("finished", "已撰写", { promptSource: "ai", promptStatus: "ready" }),
        shot("upload", "", { resourceId: "uploaded" }),
    ],
    assets: [],
    tasks: [],
} as NarrationDetail;

describe("按本集范围更新提示词", () => {
    test("单段状态只显示最新包含本段的任务", () => {
        const tasks = [
            { kind: "prompts", revision: 1, targetIds: ["empty"], applied: false, task: { status: "running" } },
            { kind: "prompts", revision: 1, targetId: "empty", applied: true },
        ] as NarrationDetail["tasks"];
        expect(narrationPromptState({ ...data, tasks }, data.shots[0]).busy).toBe(true);
        expect(narrationPromptState({ ...data, tasks }, data.shots[2])).toMatchObject({ busy: false, label: "提示词待核对" });
    });
    test("默认只选缺失、待核对的自动稿，保护已有素材、精修与未知来源", () => {
        const normal = narrationBatchPrompts(data, "missing-review");
        expect(normal.targets.map((s) => s.id)).toEqual(["empty", "ai"]);
        expect(normal.protectedCount).toBe(2);
        expect(narrationBatchPrompts(data, "missing").targets.map((s) => s.id)).toEqual(["empty", "upload"]);
        expect(narrationBatchPrompts(data, "review", true).targets.map((s) => s.id)).toEqual(["ai", "manual", "rewrite"]);
        expect(narrationBatchPrompts(data, "all").targets.map((s) => s.id)).not.toContain("legacy");
        expect(narrationBatchPrompts(data, "all", true).targets).toEqual(data.shots);
    });
    test("已确认正文和视频各自判定；提示词待核对不能进入自动或批量视频制作", () => {
        expect(narrationPromptReady(data, data.shots[2])).toBe(false);
        expect(narrationPromptReady(data, data.shots[4])).toBe(true);
        expect(narrationPromptReady({ ...data, needsReview: true }, data.shots[4])).toBe(false);
        expect(narrationEpisodeProgress(data)).toMatchObject({ prompts: 2, reviewPrompts: 3 });
        expect(narrationWorkflow(data, { models: {}, concurrency: 1, reviewMode: "every" }, false).review).toBe(false);
        const uploadedAndReady = { ...data, shots: [data.shots[6], data.shots[5]] };
        expect(narrationWorkflow(uploadedAndReady, { models: {}, concurrency: 1, reviewMode: "every" }, false).review).toBe(true);
        expect(narrationPromptReady(uploadedAndReady, data.shots[6])).toBe(false);
    });
});
