import { spatialDescription, linkLabels } from "./narration-continuity";
import { Button, Input } from "antd";
import { useEffect, useRef, useState } from "react";
import { narrationFrames } from "@/lib/narration/segments";
import { useEffectiveConfig } from "@/stores/use-config-store";
import { rewriteNarrationPrompt, type NarrationRewriteCandidate } from "@/services/narration-prompt-rewrite";
import type { NarrationDetail, NarrationShot, NarrationRewriteMode, NarrationModelChoice, NarrationVideoPreparation } from "@/services/api/narration";

const modes = [
    { value: "prompt", label: "仅修改提示词", hint: "保留分镜和切点，只改整段视频正文。" },
    { value: "smart", label: "智能联动修改", hint: "按要求调整相关镜头和正文。需要时可在本段内增减镜头或移动切点。" },
    { value: "redesign", label: "重新设计本段镜头", hint: "在本段原时长内重新安排镜数、构图、动作和切点，同步重写正文。" },
] as const;
const seconds = (ms: number) => String(ms / 1000);
const cuts = (shot: NarrationShot) =>
    shot.frames
        ?.slice(1)
        .map((f) => seconds(f.startMs - shot.startMs) + " 秒")
        .join("、") || "无";
function Difference({ label, before, after }: { label: string; before?: string; after?: string }) {
    const changed = (before || "") !== (after || "");
    return (
        <div className="grid grid-cols-[5em_minmax(0,1fr)] gap-2">
            <dt className="text-muted-foreground">{label}</dt>
            <dd className="whitespace-pre-wrap break-words">
                {changed && before && (
                    <>
                        <del className="text-muted-foreground">{before}</del>
                        {" → "}
                    </>
                )}
                <span className={changed ? "font-medium" : undefined}>{after || "无"}</span>
            </dd>
        </div>
    );
}

function DirectionChanges({ detail, before, after }: { detail: NarrationDetail; before: NarrationShot; after: NarrationShot }) {
    const old = narrationFrames(before),
        frames = narrationFrames(after);
    const names = new Map(detail.assets.map((a) => [a.id, a.name]));
    for (const asset of detail.assets) {
        if (asset.parentId && names.has(asset.parentId)) names.set(asset.id, names.get(asset.parentId) + " · " + asset.name);
    }
    const assets = (ids: string[]) => ids.map((id) => names.get(id) || id).join("、");
    const range = (start: number, end: number) => seconds(start - before.startMs) + "–" + seconds(end - before.startMs) + " 秒";
    return (
        <div className="flex flex-col gap-2 text-sm" aria-label="本段镜头修改对比">
            <strong>本段镜头修改对比</strong>
            <dl className="grid gap-1">
                <Difference label="镜头数量" before={old.length + " 镜"} after={frames.length + " 镜"} />
                <Difference label="段内切点" before={cuts(before)} after={cuts(after)} />
                <Difference label="出镜资产" before={assets(before.assetIds)} after={assets(after.assetIds)} />
                <Difference label="所属场景" before={assets(before.sceneIds || [])} after={assets(after.sceneIds || [])} />
            </dl>
            <p className="text-muted-foreground">本段 {seconds(after.endMs - after.startMs)} 秒，原 SRT 和本段起止时间不变。时间从本段开头算起。</p>
            {after.referenceAssetIds && <p className="text-muted-foreground">保留手动设置的参考图。更改出镜资产后请核对参考图。</p>}
            {Array.from({ length: Math.max(old.length, frames.length) }, (_, i) => {
                const frame = frames[i],
                    prior = old[i];
                const shown = frame || prior;
                return (
                    <details key={i} open={i === 0} className="border-t border-border pt-2">
                        <summary className="cursor-pointer font-medium">
                            镜头 {i + 1} · {range(shown.startMs, shown.endMs)} · {shown.shotSize || "未设景别"}
                            {!prior ? " · 新增" : !frame ? " · 删除" : ""}
                        </summary>
                        <dl className="mt-2 grid gap-1">
                            <Difference label="段内时间" before={prior && range(prior.startMs, prior.endMs)} after={frame && range(frame.startMs, frame.endMs)} />
                            <Difference label="景别" before={prior?.shotSize} after={frame?.shotSize} />
                            <Difference label="运镜" before={prior?.camera} after={frame?.camera} />
                            <Difference label="转场" before={prior?.transition} after={frame?.transition} />
                            <Difference label="出镜资产" before={prior && assets(prior.assetIds)} after={frame && assets(frame.assetIds)} />
                            <Difference label="所属场景" before={prior && assets(prior.sceneIds || [])} after={frame && assets(frame.sceneIds || [])} />
                            <Difference label="空间衔接" before={prior?.link && linkLabels[prior.link]} after={frame?.link && linkLabels[frame.link]} />
                            <Difference label="起始站位" before={spatialDescription(prior?.startState)} after={spatialDescription(frame?.startState)} />
                            <Difference label="结束站位" before={spatialDescription(prior?.endState)} after={spatialDescription(frame?.endState)} />
                            <Difference label="画面" before={prior?.imagePrompt} after={frame?.imagePrompt} />
                            <Difference label="动作" before={prior?.action} after={frame?.action} />
                            <Difference label="运动" before={prior?.movement} after={frame?.movement} />
                        </dl>
                    </details>
                );
            })}
        </div>
    );
}

function rewriteBlockReason(detail: NarrationDetail, shot: NarrationShot, linked: boolean, model?: NarrationModelChoice, prepared?: NarrationVideoPreparation) {
    if (!model) return "请先在制作设置中选择提示词文本模型。";
    if (detail.needsReview) return "请先确认本段分镜。";
    const original = detail.shots.find((item) => item.id === shot.id);
    if (!original) return "本段已变化，请重新打开。";
    if (original.startMs !== shot.startMs || original.endMs !== shot.endMs) return "本段边界有未保存的变化，请先保存或撤销字幕调整。";
    if (!prepared) return "请等待本段视频设置与参考素材准备完成。";
    if (!linked) {
        const design = (s: NarrationShot) =>
            JSON.stringify([
                s.continuity,
                s.referenceAssetIds,
                narrationFrames(s).map((f) => [f.id, f.startMs, f.endMs, f.cueIds, f.sceneIds, f.assetIds, f.action, f.imagePrompt, f.shotSize, f.camera, f.transition, f.movement, f.link, f.startState, f.endState]),
            ]);
        if (design(shot) !== design(original)) return "仅修改提示词前，请先保存或撤销分镜草稿。";
    }
    if (!linked && !shot.videoPrompt.trim()) return "请先填写视频提示词。";
    return "";
}

export function NarrationPromptRewrite({
    detail,
    shot,
    model,
    prepared,
    applyDisabled,
    onApply,
}: {
    detail: NarrationDetail;
    shot: NarrationShot;
    model?: NarrationModelChoice;
    prepared?: NarrationVideoPreparation;
    applyDisabled: boolean;
    onApply: (candidate: NarrationRewriteCandidate) => Promise<void>;
}) {
    const config = useEffectiveConfig();
    const [mode, setMode] = useState<NarrationRewriteMode>("smart");
    const [instruction, setInstruction] = useState("");
    const [pending, setPending] = useState<"generate" | "apply">();
    const [error, setError] = useState("");
    const [candidate, setCandidate] = useState<{ result: NarrationRewriteCandidate; source: string }>();
    const active = useRef<AbortController | null>(null);
    useEffect(
        () => () => {
            active.current?.abort();
            active.current = null;
        },
        [],
    );
    const source = JSON.stringify([mode, detail.episode.id, detail.episode.revision, detail.stateHash, shot, model, prepared]);
    const stale = !!candidate && candidate.source !== source;
    const linked = mode !== "prompt";
    const blocked = rewriteBlockReason(detail, shot, linked, model, prepared);
    function discard() {
        setCandidate(undefined);
        setError("");
    }
    async function run(action: "generate" | "apply") {
        if (active.current || blocked || !prepared || !model) return;
        if (action === "apply" && (!candidate || stale || applyDisabled)) return;
        if (action === "generate" && !instruction.trim()) return;
        const controller = new AbortController();
        active.current = controller;
        setPending(action);
        setError("");
        try {
            if (action === "generate") {
                const base = candidate && !stale ? candidate.result.shot : shot;
                const result = await rewriteNarrationPrompt({ mode, detail, shot: base, model, prepared, config, instruction: instruction.trim(), signal: controller.signal });
                if (!controller.signal.aborted) setCandidate({ result, source });
            } else if (candidate) {
                await onApply(candidate.result);
                if (!controller.signal.aborted) {
                    discard();
                    setInstruction("");
                }
            }
        } catch (reason) {
            if (!controller.signal.aborted) setError(reason instanceof Error ? reason.message : action === "apply" ? "保存失败，请重试" : "AI 修改失败，请重试");
        } finally {
            if (active.current === controller) {
                active.current = null;
                setPending(undefined);
            }
        }
    }
    return (
        <details className="mt-3 rounded-[var(--radius-md)] border border-border p-3">
            <summary className="cursor-pointer text-sm font-medium">让 AI 按要求修改</summary>
            <div className="mt-3 flex min-w-0 flex-col gap-3">
                <div role="group" aria-label="修改范围" className="flex flex-wrap gap-1">
                    {modes.map((item) => (
                        <button
                            key={item.value}
                            type="button"
                            className="drama-filter"
                            aria-pressed={mode === item.value}
                            disabled={!!pending}
                            onClick={() => {
                                if (mode !== item.value) {
                                    discard();
                                    setMode(item.value);
                                }
                            }}
                        >
                            {item.label}
                        </button>
                    ))}
                </div>
                <p className="text-sm text-muted-foreground">{modes.find((item) => item.value === mode)?.hint} 每次生成候选调用一次提示词文本模型，按实际用量计费。采用前不保存。</p>
                <Input.TextArea
                    aria-label="提示词修改要求"
                    value={instruction}
                    maxLength={2000}
                    rows={3}
                    disabled={!!pending}
                    onChange={(event) => setInstruction(event.target.value)}
                    placeholder="例如，取消推进，先从肩后拍清手机屏幕，再直接切到人物反应。"
                />
                {candidate && (
                    <>
                        {linked && <DirectionChanges detail={detail} before={shot} after={candidate.result.shot} />}
                        {shot.videoPrompt && (
                            <details className="text-sm">
                                <summary className="cursor-pointer">原视频提示词</summary>
                                <p className="whitespace-pre-wrap break-words">{shot.videoPrompt}</p>
                            </details>
                        )}
                        <strong className="text-sm">修改后的视频提示词</strong>
                        <Input.TextArea aria-label="AI 修改候选" value={candidate.result.shot.videoPrompt} readOnly rows={6} />
                        {shot.resourceId && <p className="text-sm text-muted-foreground">采用后保留当前视频和历史版本。内容有变化时，当前视频会标为旧版，需手动重新生成。</p>}
                        <p className="text-sm text-muted-foreground">继续修改会沿用这版候选。切换修改范围将放弃当前候选。</p>
                    </>
                )}
                {stale && (
                    <p role="status" className="text-sm text-muted-foreground">
                        本段或参考素材已变化，原候选不可采用，请重新生成。
                    </p>
                )}
                {blocked && <p className="text-sm text-muted-foreground">{blocked}</p>}
                {error && (
                    <p role="alert" className="text-sm text-destructive">
                        {error}
                    </p>
                )}
                <div className="flex flex-wrap gap-2">
                    <Button loading={pending === "generate"} disabled={!!blocked || !!pending || !instruction.trim()} onClick={() => void run("generate")}>
                        {candidate && !stale ? "按新要求继续修改" : "生成修改候选"}
                    </Button>
                    {candidate && (
                        <>
                            <Button type="primary" loading={pending === "apply"} disabled={!!blocked || applyDisabled || !!pending || stale} onClick={() => void run("apply")}>
                                {linked ? "采用全部修改" : "采用这版提示词"}
                            </Button>
                            <Button disabled={!!pending} onClick={discard}>
                                放弃候选
                            </Button>
                        </>
                    )}
                </div>
                {candidate && applyDisabled && !stale && <p className="text-sm text-muted-foreground">当前暂不可保存，可继续生成候选，待编辑限制解除后再采用。</p>}
            </div>
        </details>
    );
}
