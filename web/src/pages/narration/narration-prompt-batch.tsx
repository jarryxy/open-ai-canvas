import { useRef, useState } from "react";
import { App, Button, Checkbox, Radio } from "antd";
import { useQueryClient } from "@tanstack/react-query";
import { AppModal } from "@/components/ui/product/app-modal";
import { generateNarrationTask, type NarrationDetail, type NarrationModelChoice } from "@/services/api/narration";
import { narrationBatchPrompts, type NarrationPromptScope } from "@/lib/narration/review";
import { useUserStore } from "@/stores/use-user-store";

type Props = { detail: NarrationDetail; model?: NarrationModelChoice; disabled: boolean };
const scopes: { value: NarrationPromptScope; label: string }[] = [
    { value: "missing-review", label: "补全未撰写并更新待核对" },
    { value: "missing", label: "仅补全未撰写" },
    { value: "review", label: "仅更新待核对" },
    { value: "all", label: "重新撰写全部" },
];

export function NarrationPromptBatchButton(props: Props) {
    const [open, setOpen] = useState(false);
    return (
        <>
            <Button disabled={props.disabled || !props.model || !props.detail.shots.length || props.detail.needsReview} onClick={() => setOpen(true)}>
                生成视频提示词
            </Button>
            {open && <NarrationPromptBatchModal {...props} onClose={() => setOpen(false)} />}
        </>
    );
}

export function NarrationPromptBatchModal({ detail, model, disabled, onClose }: Props & { onClose: () => void }) {
    const [scope, setScope] = useState<NarrationPromptScope>("missing-review");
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
    const { targets, protectedCount } = narrationBatchPrompts(detail, scope, includeProtected);
    async function submit() {
        if (lock.current || disabled || !model || changed || detail.needsReview || !targets.length) return;
        lock.current = true;
        setError("");
        setBusy(true);
        try {
            const payload = {
                kind: "prompts" as const,
                revision: detail.episode.revision,
                expectedStateHash: detail.stateHash,
                targetIds: targets.map((s) => s.id),
                includeProtected,
                logicalModelId: model.logicalModelId,
                model: model.model,
                provider: model.provider,
                config: model.config,
            };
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
    return (
        <AppModal
            open
            title="批量撰写视频提示词"
            onCancel={() => !busy && onClose()}
            onOk={submit}
            confirmLoading={busy}
            okButtonProps={{ disabled: disabled || !model || changed || !targets.length || detail.needsReview }}
            okText={`生成 ${targets.length} 段`}
        >
            <div className="narration-fields">
                <Radio.Group
                    aria-label="提示词更新范围"
                    value={scope}
                    disabled={busy}
                    options={scopes}
                    onChange={(e) => {
                        setScope(e.target.value);
                        setIncludeProtected(false);
                    }}
                />
                <Checkbox checked={includeProtected} disabled={busy || !protectedCount} onChange={(e) => setIncludeProtected(e.target.checked)}>
                    包含此范围内受保护的正文（{protectedCount} 段）
                </Checkbox>
                <p>仅更新所选段的提示词，按文本模型实际用量计费，不生成视频。手动编辑、已采用的精修稿和来源不明的已有正文默认保留。</p>
                {scope === "missing-review" && detail.shots.some((s) => s.resourceId && !s.videoPrompt.trim()) && <p>默认跳过已有视频的空稿。选择「仅补全未撰写」可将这些段一并列入。</p>}
                {changed && <p role="alert">本集内容已变化，请关闭并重新打开，核对本次段落。</p>}
                <p role="status">
                    本次更新 {targets.length} 段，共 {detail.shots.length} 段。
                </p>
                {!!targets.length && (
                    <details>
                        <summary>查看本次段落</summary>
                        <ul className="max-h-44 overflow-auto">
                            {targets.map((s) => (
                                <li key={s.id}>
                                    第 {detail.shots.indexOf(s) + 1} 段 · {s.action}
                                </li>
                            ))}
                        </ul>
                    </details>
                )}
                {error && <p role="alert">{error}</p>}
            </div>
        </AppModal>
    );
}
