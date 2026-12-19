import { continuityLabels } from "./narration-continuity";
import { useMemo, useState } from "react";
import { App, Button, Popconfirm, Popover, Select } from "antd";
import { Check, Info, AlertTriangle, Copy, Play, Pencil, RefreshCw } from "lucide-react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { generateNarrationTask, prepareNarrationVideo, type NarrationDetail, type NarrationModelChoice, type NarrationShot, type NarrationRewritePatch } from "@/services/api/narration";
import { useUserStore } from "@/stores/use-user-store";
import { modelOptionName, resolveModelChannel, useEffectiveConfig } from "@/stores/use-config-store";
import { narrationReferenceIds } from "@/lib/narration/segments";
import { narrationMentions, narrationMentionToken } from "@/lib/narration/mentions";
import { narrationChoiceToModel } from "@/lib/narration/model-choice";
import { priceTiersForCurrentSelection } from "@/lib/model-pricing";
import type { ModelRequirements } from "@/lib/model-selection";
import { CanvasResourceMentionTextarea } from "@/components/canvas/canvas-resource-mention-textarea";
import type { CanvasResourceReference } from "@/lib/canvas/canvas-resource-references";
import { NarrationPromptRewrite } from "./narration-prompt-rewrite";
import { narrationPromptState, narrationPromptUsage, narrationSentPrompt } from "@/lib/narration/prompt";
import { AntTooltip as Tooltip } from "@/components/ui/base/tooltip/ant-tooltip";
import { formatVideoResolutionLabel } from "@/lib/video-generation-options";
import { NarrationSegmentAssets } from "./narration-segment-assets";
import { CachedResourceImage } from "@/components/cached-resource-image";
import { NarrationModelPicker } from "./narration-model-picker";
import { NarrationReviewActions } from "./narration-review-actions";
import { narrationPromptStatus } from "@/lib/narration/review";

export function NarrationVideoControls({
    detail,
    audible,
    shot,
    defaultModel,
    promptModel,
    aspectRatio,
    disabled,
    canGenerate,
    running,
    queued,
    editingDisabled,
    promptDisabled,
    dirty,
    onShotChange,
    onSave,
    onOpenAssets,
}: {
    detail: NarrationDetail;
    audible: boolean;
    shot: NarrationShot;
    defaultModel?: NarrationModelChoice;
    promptModel?: NarrationModelChoice;
    aspectRatio: string;
    disabled: boolean;
    canGenerate: boolean;
    running: boolean;
    queued: boolean;
    editingDisabled: boolean;
    promptDisabled: boolean;
    dirty: boolean;
    onShotChange: (shot: NarrationShot) => void;
    onSave: (shot?: NarrationShot, rewrite?: NarrationRewritePatch) => Promise<void>;
    onOpenAssets?: (assetId?: string) => void;
}) {
    const { message } = App.useApp();
    const client = useQueryClient();
    const userId = useUserStore((state) => state.user?.id);
    const credits = useUserStore((state) => state.features.creditsEnabled);
    const config = useEffectiveConfig();
    const [override, setOverride] = useState<NarrationModelChoice>();
    const [pending, setPending] = useState(false);
    const [showHeader, setShowHeader] = useState(false);
    const [editorHeight, setEditorHeight] = useState(260);
    const [saving, setSaving] = useState(false);
    const [saveError, setSaveError] = useState("");
    const promptState = narrationPromptState(detail, shot);
    const reviewPrompt = narrationPromptStatus(shot) === "review";
    const choice = override || defaultModel;
    const input = {
        revision: detail.episode.revision,
        expectedStateHash: detail.stateHash,
        expectedSoundMode: audible ? ("audible" as const) : ("silent" as const),
        kind: "video" as const,
        targetId: shot.id,
        logicalModelId: choice?.logicalModelId,
        provider: choice?.provider,
        model: choice?.model,
        config: choice?.config,
    };
    const preview = useQuery({
        queryKey: ["narration", userId, "video-prepare", detail.episode.id, detail.videoPredecessors?.[shot.id], detail.continuityPlan?.[shot.id], input],
        queryFn: ({ signal }) => prepareNarrationVideo(detail.episode.id, input, signal),
        enabled: !!userId && !dirty && !detail.needsReview,
        retry: false,
        staleTime: 30000,
    });
    const prepared = preview.data;
    const actual = prepared?.config.narrationContinuity as keyof typeof continuityLabels | undefined;
    const names = detail.mentionNames?.[shot.id] ?? {};
    const { matches, rendered } = narrationMentions(shot.videoPrompt, names, prepared?.references, audible);
    const sent = narrationSentPrompt(prepared, rendered);
    const sentChars = Array.from(sent).length;
    const maxChars = Number(prepared?.config.narrationPromptMaxChars) || 0;
    const maxSeconds = Number(prepared?.config.narrationMaxVideoSeconds) || 0;
    const usage = narrationPromptUsage(rendered, prepared?.references.length || 0);
    const overLimit = !!maxChars && sentChars > maxChars;
    const unmentioned = prepared?.references.filter((_, index) => !usage.used.has(index + 1)) || [];
    const omitted = [...new Set(matches.filter((item) => !item.slot).map((item) => item.name))];
    async function commit() {
        if (saving || promptDisabled) throw new Error("当前无法保存，请稍后重试");
        if (!dirty) return;
        if (overLimit || (prepared && usage.unknown.length)) {
            const error = new Error("请先修正提示词字数和引用编号");
            setSaveError(error.message);
            throw error;
        }
        setSaving(true);
        setSaveError("");
        try {
            await onSave();
        } catch (error) {
            setSaveError(error instanceof Error ? error.message : "保存失败，请重试");
            throw error;
        } finally {
            setSaving(false);
        }
    }
    const references: CanvasResourceReference[] = (prepared?.references || []).map((ref, index) => {
        const asset = detail.assets.find((item) => item.id === ref.id);
        const kind = asset?.category === "material" ? "image" : asset?.kind === "character" || asset?.kind === "scene" || asset?.kind === "prop" ? asset.kind : "image";
        const label = `参考图${index + 1}`;
        const title = ref.name || "上一段尾帧";
        const token = narrationMentionToken(names, ref.id, title);
        return {
            id: ref.id,
            nodeId: "",
            kind: "image",
            label,
            mentionToken: token ?? label,
            inlineMatches: matches.filter((item) => item.id === ref.id),
            displayLabel: token ? token.slice(2, -1) : title,
            title,
            storageKey: ref.storageKey,
            assetKind: kind,
            assetKindLabel: { character: "角色", scene: "环境", prop: "道具", image: "素材" }[kind],
            active: true,
        };
    });
    const requirements = useMemo<ModelRequirements | undefined>(
        () =>
            prepared
                ? {
                      capability: "video",
                      videoOperation: String(prepared.config.narrationOperation || ""),
                      videoSeconds: String(prepared.config.videoSeconds || ""),
                      input: { textCount: 1, imageCount: prepared.references.length, videoCount: 0, audioCount: prepared.referenceAudios?.length ?? 0, characterCount: 0 },
                      options: { size: prepared.config.size || aspectRatio, vquality: prepared.config.videoResolution || prepared.config.vquality, videoGenerateAudio: String(prepared.config.videoGenerateAudio) === "true" },
                  }
                : undefined,
        [prepared, aspectRatio],
    );
    const model = narrationChoiceToModel(config, "video", choice);
    const cost = model ? resolveModelChannel(config, model).modelCosts?.find((item) => item.model === modelOptionName(model)) : undefined;
    const tiers = cost?.pricePolicy === "channel" ? cost.logicalPriceTiers || [] : [];
    const noQuote = !!(credits && requirements?.options?.vquality && requirements.videoOperation && tiers.length && priceTiersForCurrentSelection(tiers, "video", config, requirements).length === 0);
    const receipt = [
        {
            label: "参考图实发",
            value: prepared ? `${prepared.references.filter((ref) => ref.id !== "continuation").length}/${narrationReferenceIds(shot).length} 张（不含前镜图）` : "等待请求计算",
            tone: prepared && prepared.references.filter((ref) => ref.id !== "continuation").length === narrationReferenceIds(shot).length ? "ok" : "warn",
        },
        {
            label: actual === "reframe" ? "空间参考" : prepared?.references.some((ref) => ref.id === "continuation" && ref.role === "reference_image") ? "开场参考" : "首帧",
            value: prepared?.config.narrationFirstFramePending
                ? "等待上一同场景段正片尾帧"
                : prepared?.references.some((ref) => ref.id === "continuation")
                  ? "上一同场景段正片尾帧"
                  : prepared
                    ? detail.shots[0]?.id === shot.id
                        ? "开场段，无首帧"
                        : "本段独立生成，无首帧"
                    : "待计算",
            tone: prepared && !prepared.config.narrationFirstFramePending ? "ok" : "warn",
        },
        { label: "生成方式", value: ({ reference_to_video: "参考图生视频", image_to_video: "图生视频（上一段尾帧作首帧）", text_to_video: "文生视频" } as Record<string, string>)[String(prepared?.config.narrationOperation)] || "待计算", tone: "info" },
        { label: "时长", value: prepared ? `${prepared.config.videoSeconds} 秒${maxSeconds ? `（模型单次最长 ${maxSeconds} 秒）` : ""}` : "待计算", tone: "info" },
        { label: "画面", value: `${aspectRatio}${prepared?.config.videoResolution || prepared?.config.vquality ? `（按 ${prepared.config.videoResolution || prepared.config.vquality} 出片）` : ""}`, tone: "info" },
        { label: "声音", value: audible ? `角色对白与现场声，解说单独导入${prepared?.referenceAudios?.length ? `（参考音频 ${prepared.referenceAudios.length} 段）` : ""}` : "静音画面，解说配音在成片中导入", tone: "info" },
        { label: "视频模型", value: choice?.label || choice?.model || "作品默认", tone: "info" },
        { label: "提示词", value: dirty ? "修改未保存" : promptState.label, tone: dirty || promptState.busy || promptState.error || detail.needsReview || narrationPromptStatus(shot) !== "ready" ? "warn" : "ok" },
    ];
    async function submit(kind: "video" | "prompts") {
        if (pending || disabled) return;
        setPending(true);
        try {
            await generateNarrationTask(
                detail.episode.id,
                kind === "video"
                    ? { ...input, ...(reviewPrompt ? { useCurrentPrompt: true } : {}), idempotencyKey: crypto.randomUUID() }
                    : { revision: detail.episode.revision, expectedStateHash: detail.stateHash, kind, targetId: shot.id, idempotencyKey: crypto.randomUUID() },
            );
            void Promise.all([
                client.invalidateQueries({ queryKey: ["narration", userId, "episode", detail.episode.id] }),
                client.invalidateQueries({ queryKey: ["narration", userId, "project", detail.episode.projectId] }),
                client.invalidateQueries({ queryKey: ["narration", userId, "queue", detail.episode.projectId] }),
            ]);
            void message.success(kind === "video" ? "已提交本段视频" : "已提交本段提示词重写");
        } catch (error) {
            void message.error(error instanceof Error ? error.message : "提交失败");
        } finally {
            setPending(false);
        }
    }
    return (
        <>
            <section className="drama-sdx-toolbar" aria-label="生成设置">
                <div className="drama-sdx-toolbar-row">
                    {actual && !dirty && (
                        <small title={String(prepared?.config.narrationContinuityReason || "")}>
                            实际：{continuityLabels[actual]} · {String(prepared?.config.narrationContinuityReason || "")}
                        </small>
                    )}
                    <Select<"default" | NonNullable<NarrationShot["continuity"]>>
                        aria-label="镜头衔接"
                        value={shot.continuity || "default"}
                        disabled={editingDisabled || pending || saving}
                        options={[{ value: "default", label: "衔接：跟随作品" }, ...Object.entries(continuityLabels).map(([value, label]) => ({ value, label }))]}
                        onChange={(value) => {
                            setSaving(true);
                            void onSave({ ...shot, continuity: value === "default" ? undefined : value })
                                .catch((error) => message.error(error instanceof Error ? error.message : "保存镜头衔接失败"))
                                .finally(() => setSaving(false));
                        }}
                    />
                    <NarrationModelPicker capability="video" size="sm" className="drama-sdx-model" disabled={disabled || pending} value={choice} onChange={setOverride} aspectRatio={aspectRatio} requirements={requirements} />
                    <span className="drama-sdx-chip">{audible ? "有声" : "静音"}</span>
                    <Tooltip title={`${audible ? "按画面和明确对白估算素材时长" : "按本段镜头时长生成"}${maxSeconds ? `，模型单次最长 ${maxSeconds} 秒` : ""}`}>
                        <span className="drama-sdx-chip">{prepared ? `${prepared.config.videoSeconds}s` : "—"}</span>
                    </Tooltip>
                    <Tooltip title="画幅随作品设置">
                        <span className="drama-sdx-chip">{aspectRatio}</span>
                    </Tooltip>
                    <Tooltip title="本段实际出片分辨率">
                        <span className="drama-sdx-chip">{prepared?.config.videoResolution || prepared?.config.vquality ? formatVideoResolutionLabel(String(prepared.config.videoResolution || prepared.config.vquality)) : "模型默认"}</span>
                    </Tooltip>
                    {override && (
                        <Tooltip title="点击恢复作品默认模型">
                            <button className="drama-sdx-chip is-accent" disabled={pending} onClick={() => setOverride(undefined)}>
                                本段换模型
                            </button>
                        </Tooltip>
                    )}
                </div>
                <div className="drama-sdx-toolbar-row">
                    <Popconfirm title="AI 重新撰写本段提示词？" description="仅修改本段，按文本模型计费，成功后自动保存。" onConfirm={() => submit("prompts")}>
                        <Button size="small" icon={<Pencil size={13} />} loading={promptState.busy} disabled={disabled || pending || running || promptState.busy || !promptModel}>
                            {reviewPrompt ? "按最新分镜更新提示词" : shot.videoPrompt.trim() ? "AI 重新撰写（可选）" : "AI 撰写提示词"}
                        </Button>
                    </Popconfirm>
                    <Button
                        size="small"
                        icon={<Copy size={13} />}
                        disabled={!prepared || !shot.videoPrompt.trim()}
                        onClick={() => {
                            void navigator.clipboard.writeText(sent).then(
                                () => message.success("已复制完整提示词"),
                                () => message.error("复制失败"),
                            );
                        }}
                    >
                        复制提示词
                    </Button>
                    <span className="drama-sdx-spacer" />
                    <Popconfirm
                        title={reviewPrompt ? "提示词待核对，仍按现有正文生成本段视频？" : "生成本段视频？"}
                        description={reviewPrompt ? "本次将使用保留的正文，按实际用量计费，提示词仍保持待核对。也可取消后根据最新分镜更新正文。" : "按当前模型和请求规格计费，不修改作品默认模型。"}
                        onConfirm={() => submit("video")}
                    >
                        <Button
                            size="small"
                            type="primary"
                            icon={<Play size={13} />}
                            loading={pending}
                            disabled={
                                disabled ||
                                !canGenerate ||
                                running ||
                                !shot.videoPrompt.trim() ||
                                !prepared ||
                                preview.isFetching ||
                                preview.isError ||
                                noQuote ||
                                !!prepared.config.narrationSoundConflict ||
                                overLimit ||
                                usage.unknown.length > 0 ||
                                promptState.busy ||
                                !!prepared.config.narrationFirstFramePending
                            }
                        >
                            {" "}
                            {queued ? "排队中" : running ? "视频生成中" : shot.resourceId ? "重新生成视频" : "生成本段视频"}
                        </Button>
                    </Popconfirm>
                </div>
                {dirty ? <p className="drama-sdx-hint">保存当前修改后更新生成请求。</p> : preview.isFetching ? <p className="drama-sdx-hint">正在计算实际生成请求…</p> : null}
                {preview.isError && (
                    <div role="alert" className="narration-studio-error">
                        {preview.error.message}
                        <Button size="small" icon={<RefreshCw size={13} />} onClick={() => void preview.refetch()}>
                            重试
                        </Button>
                    </div>
                )}
                {!dirty && !!prepared?.config.narrationSoundConflict && (
                    <p role="alert" className="narration-studio-error">
                        {String(prepared.config.narrationSoundConflict)}
                    </p>
                )}
                {!dirty && !!prepared?.config.narrationDialogueWarning && (
                    <p role="alert" className="narration-studio-error">
                        {String(prepared.config.narrationDialogueWarning)}
                    </p>
                )}
                {noQuote && (
                    <p role="alert" className="narration-studio-error">
                        当前规格无报价，请调整分段或更换模型。
                    </p>
                )}
            </section>
            <NarrationSegmentAssets detail={detail} shot={shot} prepared={prepared} disabled={editingDisabled || pending} dirty={dirty} onSave={(referenceAssetIds) => onSave({ ...shot, referenceAssetIds })} onOpenAssets={onOpenAssets} />
            <section className="drama-sdx-section drama-sdx-prompt" aria-label="完整视频提示词">
                <div className="drama-sdx-section-head">
                    <strong>完整视频提示词</strong>
                    <small>输入 @ 按名称引用资产，双击引用查看原图；资产名称对应当前参考图编号</small>
                </div>
                <NarrationReviewActions detail={detail} shot={shot} disabled={dirty || editingDisabled || saving || pending || promptState.busy || detail.needsReview} />
                <div className="drama-asset-legend">
                    {Object.entries({ character: "角色", scene: "环境", prop: "道具", image: "素材" }).map(([kind, label]) => (
                        <span key={kind} className="drama-asset-kind" data-asset-kind={kind}>
                            {label}
                        </span>
                    ))}
                    <small>同场换景别可选“参考前镜起幅”。不等前镜时选“重新起幅”，仅按文字衔接。连续动作需要跟拍时请在正文中写明。{audible ? "有对白时请写成「角色说：“台词”」，方便估算素材时长。解说单独导入。" : "仅画内发言者需要无声嘴型。"}</small>
                </div>
                <NarrationPromptRewrite detail={detail} shot={shot} prepared={prepared} model={promptModel} applyDisabled={editingDisabled || pending || saving || promptState.busy} onApply={(candidate) => onSave(candidate.shot, candidate.patch)} />
                {(promptState.busy || promptState.error) && (
                    <div className={`drama-sd-notice is-${promptState.error ? "failed" : "running"}`} role="status">
                        {promptState.label}
                        {promptState.error ? `：${promptState.error}` : ""}
                    </div>
                )}

                <div className="drama-sdx-prefix">
                    <div className="drama-sdx-prefix-head">
                        <span>提交时附上作品设定、声音策略与参考编号</span>
                        <button type="button" className="drama-sdx-link" onClick={() => setShowHeader(!showHeader)} aria-expanded={showHeader}>
                            {showHeader ? "收起原文" : "查看原文"}
                        </button>
                    </div>
                    <div className="drama-sdx-prefix-refs">
                        {references.map((ref) => (
                            <Popover
                                key={ref.id}
                                trigger={["hover", "focus"]}
                                placement="bottom"
                                content={
                                    <figure className="drama-sdx-prefix-preview">
                                        <CachedResourceImage storageKey={ref.storageKey!} alt={ref.title} />
                                        <figcaption>{ref.displayLabel} · 随请求发送</figcaption>
                                    </figure>
                                }
                            >
                                <span tabIndex={0} className={`drama-sdx-prefix-ref drama-asset-reference ${usage.used.has(references.indexOf(ref) + 1) ? "" : "is-unused"}`} data-asset-kind={ref.assetKind}>
                                    <span className="drama-sdx-prefix-thumb">{ref.storageKey && <CachedResourceImage storageKey={ref.storageKey} alt="" />}</span>
                                    <b>{ref.assetKindLabel}</b>
                                    {ref.displayLabel}
                                    <small>{ref.label}</small>
                                </span>
                            </Popover>
                        ))}
                    </div>
                    {showHeader && <pre>{prepared?.header || "暂无附加设定"}</pre>}
                </div>
                <div className="drama-sdx-editor" style={{ height: Math.min(560, Math.max(260, editorHeight + 4)) }}>
                    <CanvasResourceMentionTextarea
                        value={shot.videoPrompt}
                        references={references}
                        readOnly={promptDisabled || pending || saving || promptState.busy}
                        onContentSizeChange={setEditorHeight}
                        onKeyDown={(event) => {
                            if (event.key === "Escape" && dirty && !promptDisabled) {
                                event.stopPropagation();
                                const saved = detail.shots.find((item) => item.id === shot.id);
                                if (saved) onShotChange({ ...shot, videoPrompt: saved.videoPrompt });
                            }
                        }}
                        onChange={(videoPrompt) => onShotChange({ ...shot, videoPrompt })}
                        onBlur={() => {
                            void commit().catch(() => {});
                        }}
                        onSubmit={() => {
                            void commit().catch(() => {});
                        }}
                        sendOnEnter={false}
                        className="drama-sdx-editor-input thin-scrollbar"
                        aria-label="完整视频提示词"
                        placeholder="写下本段视频提示词，输入 @ 引用参考图。失焦自动保存。"
                        mentionMenuLabels={{ connected: "本段参考图" }}
                    />
                </div>
                {prepared && omitted.length > 0 && <p className="drama-sg-note">本段未发送 {omitted.join("、")} 的图片，正文仅保留名称。请在本段资产中核对缺图、选择和发送上限。</p>}
                {prepared && usage.unknown.length > 0 ? (
                    <p className="drama-sg-note is-error" role="alert">
                        正文里的 {usage.unknown.join("、")} 不是本段的参考图，请改成正确编号或用 @ 重新插入。
                    </p>
                ) : (
                    unmentioned.length > 0 && shot.videoPrompt && <p className="drama-sg-note">正文还没有引用 {unmentioned.map((ref) => ref.name || "上一段尾帧").join("、")}；参考图仍会随请求发送。</p>
                )}
                {overLimit && (
                    <p className="drama-sg-note is-error" role="alert">
                        完整提交内容共 {sentChars} 字，超过视频模型上限 {maxChars} 字，请精简。
                    </p>
                )}
                {saveError && (
                    <p className="drama-sg-note is-error" role="alert">
                        {saveError}
                    </p>
                )}
                <div className="drama-sd-pane-foot">
                    <span role="status">{saving ? "正在保存提示词…" : dirty ? "未保存 · 失焦或 ⌘↵ 保存，Esc 放弃" : "直接修改正文，失焦自动保存"}</span>
                    <span className={overLimit ? "is-over" : undefined} title="包含正文及实际提交的作品设定与素材说明">
                        提示词 {sentChars}
                        {maxChars ? ` / ${maxChars}` : ""} 字
                    </span>
                </div>
            </section>
            <section className="drama-sdx-receipt" aria-label="生成依据回执">
                <strong>生成依据回执</strong>
                <ul>
                    {receipt.map((row) => (
                        <li key={row.label} className={`is-${row.tone}`}>
                            {row.tone === "ok" ? <Check size={14} /> : row.tone === "warn" ? <AlertTriangle size={14} /> : <Info size={14} />}
                            <span>{row.label}：</span>
                            <b>{row.value}</b>
                        </li>
                    ))}
                    {dirty && (
                        <li className="is-warn">
                            <AlertTriangle size={14} />
                            <b>当前回执为保存前的请求，保存修改后重新计算。</b>
                        </li>
                    )}
                    {preview.isError && (
                        <li className="is-warn">
                            <AlertTriangle size={14} />
                            <b>{preview.error.message}</b>
                        </li>
                    )}
                </ul>
            </section>
        </>
    );
}
