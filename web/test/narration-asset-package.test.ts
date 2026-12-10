import { describe, expect, test } from "bun:test";
import { strToU8, zipSync } from "fflate";
import { buildNarrationAssetImportPlan, openNarrationAssetPackage, parseNarrationAssetManifest, type NarrationAssetManifest, type NarrationAssetPackage } from "../src/lib/narration/asset-package";
import type { NarrationDetail } from "../src/services/api/narration";

function manifest(): NarrationAssetManifest {
    return {
        format: "yingce.narration-asset-package",
        version: 1,
        project: { name: "测试作品", aspectRatio: "16:9" },
        includes: { media: false, prompts: true },
        episodes: [
            {
                number: 1,
                title: "第一集",
                fileName: "原文.srt",
                srt: "作品/第一集/文案.srt",
                cues: [{ id: "source-cue", startMs: 0, endMs: 2000, text: "推开门" }],
                assets: [{ kind: "character", name: "主角", description: "新的介绍", imagePrompt: "新的设定" }],
                shots: [{ startMs: 0, endMs: 2000, cueIds: ["source-cue"], action: "轻轻推门", imagePrompt: "新的画面", videoPrompt: "新的动作" }],
            },
        ],
    };
}
function detail(): NarrationDetail {
    return {
        episode: { id: "target-episode", projectId: "target-project", revision: 4, durationMs: 2000, title: "第一集", fileName: "字幕.srt", createdAt: "", updatedAt: "" },
        stateHash: "original-hash",
        needsReview: false,
        cues: [{ id: "target-cue", startMs: 0, endMs: 2000, text: "推开门" }],
        warnings: [],
        tasks: [],
        cut: { audioResourceId: "voice" },
        assets: [{ id: "asset", kind: "character", name: "主角", description: "旧的介绍", imagePrompt: "旧的设定", resourceId: "old-image" }],
        shots: [{ id: "shot", startMs: 0, endMs: 2000, cueIds: ["target-cue"], assetIds: ["asset"], action: "推门", imagePrompt: "旧画面", videoPrompt: "旧动作", resourceId: "video", sourceInMs: 200 }],
    };
}
function pkg(source = manifest()): NarrationAssetPackage {
    return { file: new Blob(), manifest: source, entry: () => undefined };
}
const options = { images: true, descriptions: true, prompts: true };

describe("narration asset package boundaries", () => {
    test("matches same-named looks by their parent character across different IDs", () => {
        const source = manifest();
        source.episodes[0].assets = [
            { id: "source-a", kind: "character", name: "甲" },
            { id: "source-b", kind: "character", name: "乙" },
            { id: "source-look-a", kind: "character", parentId: "source-a", name: "婚服", description: "甲的红衣" },
            { id: "source-look-b", kind: "character", parentId: "source-b", name: "婚服", description: "乙的白衣" },
        ];
        const target = detail();
        target.assets = source.episodes[0].assets.map((asset) => ({ ...asset, id: asset.id!.replace("source", "target"), parentId: asset.parentId?.replace("source", "target"), description: "原设定", imagePrompt: "" }));
        const plan = buildNarrationAssetImportPlan(pkg(source), { images: false, descriptions: true, prompts: false }, [{ number: 1, detail: target }]);
        expect(plan.operations).toHaveLength(1);
        expect(plan.operations[0].assets.find((asset) => asset.id === "target-look-a")?.description).toBe("甲的红衣");
        expect(plan.operations[0].assets.find((asset) => asset.id === "target-look-b")?.description).toBe("乙的白衣");
        source.episodes[0].assets = source.episodes[0].assets.filter((asset) => asset.id !== "source-look-b");
        target.assets = target.assets.filter((asset) => asset.id !== "target-look-a");
        const mismatch = buildNarrationAssetImportPlan(pkg(source), { images: false, descriptions: true, prompts: false }, [{ number: 1, detail: target }]);
        expect(mismatch.operations).toHaveLength(0);
        expect(mismatch.skipped.join(" ")).toContain("婚服");
    });
    test("locked assets are skipped and shared project assets are imported only once", () => {
        const target = detail();
        target.assets[0].locked = true;
        const locked = buildNarrationAssetImportPlan(pkg(), { ...options, prompts: false }, [{ number: 1, detail: target }]);
        expect(locked.operations).toHaveLength(0);
        expect(locked.skipped.join(" ")).toContain("已锁定");
        target.assets[0].locked = false;
        const source = manifest();
        source.episodes.push({ ...source.episodes[0], number: 2 });
        const shared = buildNarrationAssetImportPlan(pkg(source), { ...options, prompts: false }, [
            { number: 1, detail: target },
            { number: 2, detail: { ...target, episode: { ...target.episode, id: "second" } } },
        ]);
        expect(shared.operations).toHaveLength(1);
        expect(shared.skipped.join(" ")).toContain("共享资产");
    });
    test("matches semantic subtitle identities without changing target timing, references, media or snapshots", () => {
        const target = detail();
        const plan = buildNarrationAssetImportPlan(pkg(), options, [{ number: 1, detail: target }]);
        expect(plan.operations).toHaveLength(1);
        expect(plan.operations[0].shots[0]).toEqual({ ...target.shots[0], action: "轻轻推门", imagePrompt: "新的画面", videoPrompt: "新的动作" });
        expect(plan.operations[0].assets[0].resourceId).toBe("old-image");
        expect(plan.operations[0].detail.stateHash).toBe("original-hash");
        expect(target.shots[0].action).toBe("推门");
        expect(target.assets[0].description).toBe("旧的介绍");
    });
    test("equal shot counts cannot override a different SRT or changed cut point", () => {
        for (const change of ["text", "time"] as const) {
            const target = detail();
            if (change === "text") target.cues[0].text = "关上门";
            else target.shots[0].endMs = 1900;
            const plan = buildNarrationAssetImportPlan(pkg(), { images: false, descriptions: false, prompts: true }, [{ number: 1, detail: target }]);
            expect(plan.operations).toHaveLength(0);
            expect(plan.skipped[0]).toContain("SRT 内容、时间码或镜头对应关系不同");
        }
    });
    test("ambiguous source or target names are skipped rather than last-write-wins", () => {
        for (const side of ["source", "target"] as const) {
            const source = manifest(),
                target = detail();
            if (side === "source") source.episodes[0].assets.push({ ...source.episodes[0].assets[0] });
            else target.assets.push({ ...target.assets[0], id: "other" });
            const plan = buildNarrationAssetImportPlan(pkg(source), { ...options, prompts: false }, [{ number: 1, detail: target }]);
            expect(plan.operations).toHaveLength(0);
            expect(plan.skipped.some((message) => message.includes("重复"))).toBe(true);
        }
    });
    test("requires current review state and skips missing episode numbers", () => {
        const target = detail();
        target.needsReview = true;
        expect(buildNarrationAssetImportPlan(pkg(), options, [{ number: 1, detail: target }]).operations).toHaveLength(0);
        expect(buildNarrationAssetImportPlan(pkg(), options, []).skipped[0]).toContain("没有这一集");
    });
    test("rejects future schemas, duplicate episode identifiers and unsafe file paths", () => {
        for (const mutation of [(source: NarrationAssetManifest) => (source.version = 2), (source: NarrationAssetManifest) => source.episodes.push(source.episodes[0]), (source: NarrationAssetManifest) => (source.episodes[0].srt = "../文案.srt")]) {
            const source = manifest();
            mutation(source);
            expect(() => parseNarrationAssetManifest(source)).toThrow();
        }
    });
    test("reads a real compressed manifest and safely handles repacked root folders", async () => {
        const source = manifest();
        source.episodes[0].assets[0].image = "作品/图片.png";
        const bytes = zipSync({ "重新打包/资产清单.json": strToU8(JSON.stringify(source)), "重新打包/图片.png": new Uint8Array([1, 2, 3]) });
        const opened = await openNarrationAssetPackage(new Blob([bytes]));
        expect(opened.manifest.project.name).toBe("测试作品");
        expect(opened.entry("作品/图片.png")?.name).toBe("重新打包/图片.png");
    });
    test("rejects multiple manifests and traversing archive entries", async () => {
        for (const extra of ["another/资产清单.json", "../escape.png"]) {
            const bytes = zipSync({ "作品/资产清单.json": strToU8(JSON.stringify(manifest())), [extra]: strToU8("{}") });
            await expect(openNarrationAssetPackage(new Blob([bytes]))).rejects.toThrow();
        }
    });
});

test("角色音色按用户选择导入，已锁定的形象仍可单独采用声音样本", () => {
    const source = manifest();
    source.episodes[0].assets[0].voice = "作品/音色/主角.wav";
    const p = pkg(source);
    p.entry = (path) => ({ name: path, size: 2048, compressedSize: 1024 }) as NonNullable<ReturnType<typeof p.entry>>;
    const target = detail();
    target.assets[0].locked = true;
    const targetRows = [{ number: 1, detail: target }];
    expect(buildNarrationAssetImportPlan(p, { images: false, descriptions: false, prompts: false }, targetRows).operations).toHaveLength(0);
    const result = buildNarrationAssetImportPlan(p, { images: false, voices: true, descriptions: false, prompts: false }, targetRows);
    expect(result.operations[0].voices[0]).toMatchObject({ assetId: "asset", mime: "audio/wav" });
    expect(result.operations[0].images).toEqual([]);
});
