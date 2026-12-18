import { useRef, useState } from "react";
import { App, Button, Checkbox, Input, InputNumber, Radio } from "antd";
import { useQueryClient } from "@tanstack/react-query";
import { AppModal } from "@/components/ui/product/app-modal";
import { NarrationGenerationAction, NarrationExchangeModal } from "./narration-prompt-exchange";
import { exportNarrationPrompt, type NarrationPromptExport, generateNarrationTask, type NarrationDetail, type NarrationModelChoice } from "@/services/api/narration";
import { narrationBatchPrompts, type NarrationPromptScope } from "@/lib/narration/review";
import { useUserStore } from "@/stores/use-user-store";
import { narrationPendingWrites } from "@/lib/narration/task-conflicts";

type Props = { detail: NarrationDetail; model?: NarrationModelChoice; disabled: boolean; studio?: boolean };
const scopes: { value: NarrationPromptScope; label: string }[] = [
    { value: "missing-review", label: "补全未撰写并更新待核对" },
    { value: "missing", label: "仅补全未撰写" },
    { value: "review", label: "仅更新待核对" },
    { value: "all", label: "重新撰写全部" },
];

export function NarrationPromptBatchButton(props: Props) {
    const [open, setOpen] = useState<"online" | "export">();
    const disabled = props.disabled || !props.detail.shots.length || props.detail.needsReview;
    return (
        <>
            <NarrationGenerationAction episode={props.detail.episode} kind="prompts" disabled={disabled} onSelectRange={() => setOpen("export")}>
                <Button disabled={disabled || !props.model} onClick={() => setOpen("online")}>
                    {props.studio ? "批量重写提示词" : "生成视频提示词"}
                </Button>
            </NarrationGenerationAction>
            {open && <NarrationPromptBatchModal {...props} exporting={open === "export"} onClose={() => setOpen(undefined)} />}
        </>
    );
}

export function NarrationPromptBatchModal({ detail, model, disabled, onClose, studio, exporting }: Props & { onClose: () => void; exporting?: boolean }) {
    const [record, setRecord] = useState<NarrationPromptExport>();
    const [scope, setScope] = useState<NarrationPromptScope>(studio ? "all" : "missing-review");
    const [instruction, setInstruction] = useState("");
    const [from, setFrom] = useState<number | null>(1);
    const [to, setTo] = useState<number | null>(detail.shots.length);
    const [excluded, setExcluded] = useState<Set<string>>(() => new Set());
    const [includeProtected, setIncludeProtected] = useState(false);
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState("");
    const user = useUserStore((s) => s.user?.id);
    const client = useQueryClient();
    const { message } = App.useApp();
    const lock = useRef(false);
    const [snapshot] = useState(() => ({ id: detail.episode.id, revision: detail.episode.revision, hash: detail.stateHash }));
    const changed = snapshot.id !== detail.episode.id || snapshot.revision !== detail.episode.revision || snapshot.hash !== detail.stateHash;
    const request = useRef<{ signature: string; key: string } | null>(null);
    const running = new Set(
        studio
            ? narrationPendingWrites(detail)
                  .filter((task) => task.kind === "video")
                  .map((task) => task.targetId)
            : [],
    );
    const { targets: eligible, protectedCount } = narrationBatchPrompts(running.size ? { ...detail, shots: detail.shots.filter((shot) => !running.has(shot.id)) } : detail, scope, includeProtected);
    const targets = eligible.filter((s) => !excluded.has(s.id));
    const indices = new Map(detail.shots.map((shot, index) => [shot.id, index + 1]));
    const blocked = disabled || changed || detail.needsReview || !targets.length;
    async function submit(external: boolean) {
        if (lock.current || blocked || (!external && !model)) return;
        lock.current = true;
        setError("");
        setBusy(true);
        try {
            const selection = {
                kind: "prompts" as const,
                revision: detail.episode.revision,
                expectedStateHash: detail.stateHash,
                targetIds: targets.map((s) => s.id),
                includeProtected,
                ...(instruction.trim() ? { instruction: instruction.trim() } : {}),
            };
            if (external) {
                setRecord(await exportNarrationPrompt(detail.episode.id, selection));
                return;
            }
            if (!model) return;
            const payload = { ...selection, logicalModelId: model.logicalModelId, model: model.model, provider: model.provider, config: model.config };
            const signature = JSON.stringify([detail.episode.id, payload]);
            if (request.current?.signature !== signature) request.current = { signature, key: crypto.randomUUID() };
            await generateNarrationTask(detail.episode.id, { ...payload, idempotencyKey: request.current.key });
            void Promise.all([
                client.invalidateQueries({ queryKey: ["narration", user, "episode", detail.episode.id] }),
                client.invalidateQueries({ queryKey: ["narration", user, "project", detail.episode.projectId] }),
                client.invalidateQueries({ queryKey: ["narration", user, "queue", detail.episode.projectId] }),
            ]);
            void message.success(`已提交 ${targets.length} 段提示词撰写`);
            onClose();
        } catch (reason) {
            setError(reason instanceof Error ? reason.message : "提交失败，请重试");
        } finally {
            lock.current = false;
            setBusy(false);
        }
    }
    if (record) return <NarrationExchangeModal episode={detail.episode} kind="prompts" disabled={disabled} initial={record} onClose={onClose} />;
    return (
        <AppModal
            open
            title={exporting ? "导出视频提示词 · 选择范围" : studio ? "批量重写提示词" : "批量撰写视频提示词"}
            onCancel={() => !busy && onClose()}
            footer={
                <div className="flex flex-wrap justify-end gap-2">
                    <Button disabled={busy} onClick={onClose}>
                        取消
                    </Button>
                    <Button type={exporting ? "primary" : "default"} disabled={blocked || busy} onClick={() => void submit(true)}>
                        导出提示词
                    </Button>
                    {!exporting && (
                        <Button type="primary" disabled={blocked || !model || busy} onClick={() => void submit(false)}>
                            {studio ? "重写" : "生成"} {targets.length} 段
                        </Button>
                    )}
                </div>
            }
        >
            <div className="narration-fields max-h-[65vh] overflow-y-auto p-1">
                <Radio.Group
                    aria-label="提示词更新范围"
                    value={scope}
                    disabled={busy}
                    options={scopes}
                    onChange={(e) => {
                        setScope(e.target.value);
                        setIncludeProtected(false);
                        setExcluded(new Set());
                    }}
                />
                <Checkbox checked={includeProtected} disabled={busy || !protectedCount} onChange={(e) => setIncludeProtected(e.target.checked)}>
                    包含此范围内受保护的正文（{protectedCount} 段）
                </Checkbox>
                <p>{exporting ? "导出后可在第三方平台执行，导入时仅更新所选段。" : "在线生成按文本模型实际用量计费，导出不调用模型。"}手动编辑、已采用的精修稿和来源不明的已有正文默认保留。</p>
                {!!running.size && <p>已跳过 {running.size} 段正在生成或等待保存的视频。</p>}
                <Input.TextArea aria-label="统一修改要求" placeholder="统一修改要求（选填），例如减少运镜，保留原有切点" rows={3} maxLength={4000} value={instruction} disabled={busy} onChange={(event) => setInstruction(event.target.value)} />
                {!!eligible.length && (
                    <>
                        <Checkbox
                            disabled={busy}
                            checked={targets.length === eligible.length}
                            indeterminate={targets.length > 0 && targets.length < eligible.length}
                            onChange={(e) => setExcluded(e.target.checked ? new Set() : new Set(eligible.map((s) => s.id)))}
                        >
                            全选当前范围
                        </Checkbox>
                        {eligible.length > 1 && (
                            <div className="flex flex-wrap items-center gap-2">
                                <InputNumber aria-label="起始段" min={1} max={detail.shots.length} precision={0} disabled={busy} value={from} onChange={setFrom} />
                                至
                                <InputNumber aria-label="结束段" min={1} max={detail.shots.length} precision={0} disabled={busy} value={to} onChange={setTo} />
                                <Button disabled={busy || !from || !to || from > to} onClick={() => setExcluded(new Set(eligible.filter((s) => indices.get(s.id)! < from! || indices.get(s.id)! > to!).map((s) => s.id)))}>
                                    按段号选择
                                </Button>
                                <Button disabled={busy} onClick={() => setExcluded(new Set(targets.map((s) => s.id)))}>
                                    反选
                                </Button>
                            </div>
                        )}
                        <div className="flex max-h-44 flex-col gap-2 overflow-auto" role="group" aria-label="重写段落">
                            {eligible.map((s) => (
                                <Checkbox
                                    key={s.id}
                                    disabled={busy}
                                    checked={!excluded.has(s.id)}
                                    onChange={(e) => {
                                        const next = new Set(excluded);
                                        if (e.target.checked) next.delete(s.id);
                                        else next.add(s.id);
                                        setExcluded(next);
                                    }}
                                >
                                    第 {indices.get(s.id)} 段 · {s.action || s.videoPrompt.slice(0, 40) || "未撰写"}
                                </Checkbox>
                            ))}
                        </div>
                    </>
                )}
                {scope === "missing-review" && detail.shots.some((s) => s.resourceId && !s.videoPrompt.trim()) && <p>默认跳过已有视频的空稿。选择「仅补全未撰写」可将这些段一并列入。</p>}
                {changed && <p role="alert">本集内容已变化，请关闭并重新打开，核对本次段落。</p>}
                <p role="status">
                    本次更新 {targets.length} 段，共 {detail.shots.length} 段。
                </p>
                {error && <p role="alert">{error}</p>}
            </div>
        </AppModal>
    );
}
