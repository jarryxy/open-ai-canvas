import { useEffect, useRef, useState } from "react";
import { Button, Input } from "antd";
import { useEffectiveConfig } from "@/stores/use-config-store";
import { rewriteNarrationPrompt } from "@/services/narration-prompt-rewrite";
import type { NarrationDetail, NarrationShot, NarrationModelChoice, NarrationVideoPreparation } from "@/services/api/narration";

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
    onApply: (prompt: string) => Promise<void>;
}) {
    const config = useEffectiveConfig();
    const [instruction, setInstruction] = useState("");
    const [candidate, setCandidate] = useState("");
    const [source, setSource] = useState("");
    const [busy, setBusy] = useState(false);
    const [applying, setApplying] = useState(false);
    const [error, setError] = useState("");
    const abort = useRef<AbortController | null>(null);
    const baseline = JSON.stringify([shot, detail.stateHash, prepared]);
    const stale = !!source && source !== baseline;
    useEffect(() => () => abort.current?.abort(), []);
    async function rewrite() {
        if (!prepared || !model || busy || applying || !shot.videoPrompt.trim() || !instruction.trim()) return;
        const controller = new AbortController();
        abort.current = controller;
        setBusy(true);
        setError("");
        try {
            const next = await rewriteNarrationPrompt({ detail, shot, prompt: !stale && candidate ? candidate : shot.videoPrompt, instruction, model, prepared, config, signal: controller.signal });
            if (!controller.signal.aborted) {
                setCandidate(next);
                setSource(baseline);
            }
        } catch (reason) {
            if (!controller.signal.aborted) setError(reason instanceof Error ? reason.message : "AI 修改失败");
        } finally {
            if (!controller.signal.aborted) setBusy(false);
        }
    }
    return (
        <details className="mt-3 rounded-[var(--radius-md)] border border-border p-3">
            <summary className="cursor-pointer text-sm font-medium">让 AI 按要求修改</summary>
            <div className="mt-3 flex flex-col gap-3">
                <p className="text-sm text-muted-foreground">写明需要调整的内容，也可粘贴生成失败原因并补充要求。先查看候选，不满意可继续修改，采用后保存。调用作品的提示词文本模型，按实际用量计费。</p>
                <Input.TextArea
                    aria-label="提示词修改要求"
                    value={instruction}
                    maxLength={2000}
                    rows={3}
                    disabled={busy || applying}
                    onChange={(event) => setInstruction(event.target.value)}
                    placeholder="例如，保持 SRT 时间和人物身份，用人物反应和镜头切换表现冲突。"
                />
                {candidate && <Input.TextArea aria-label="AI 修改候选" value={candidate} readOnly rows={8} />}
                {stale && (
                    <p role="status" className="text-sm text-muted-foreground">
                        本段内容已变化，请基于最新提示词、镜头脚本和参考素材重新修改。
                    </p>
                )}
                {!model && <p className="text-sm text-muted-foreground">请先在制作设置中选择提示词文本模型。</p>}
                {error && (
                    <p role="alert" className="text-sm text-destructive">
                        {error}
                    </p>
                )}
                <div className="flex flex-wrap gap-2">
                    <Button loading={busy} disabled={busy || applying || !prepared || !model || !shot.videoPrompt.trim() || !instruction.trim()} onClick={() => void rewrite()}>
                        {candidate && !stale ? "按新要求继续修改" : "生成修改候选"}
                    </Button>
                    {candidate && (
                        <>
                            <Button
                                type="primary"
                                loading={applying}
                                disabled={applyDisabled || busy || applying || stale}
                                onClick={async () => {
                                    if (applyDisabled || busy || applying || stale) return;
                                    setApplying(true);
                                    setError("");
                                    try {
                                        await onApply(candidate);
                                        setCandidate("");
                                        setSource("");
                                    } catch (reason) {
                                        setError(reason instanceof Error ? reason.message : "保存失败，请重试");
                                    } finally {
                                        setApplying(false);
                                    }
                                }}
                            >
                                采用这版提示词
                            </Button>
                            <Button
                                disabled={busy || applying}
                                onClick={() => {
                                    setCandidate("");
                                    setSource("");
                                    setError("");
                                }}
                            >
                                放弃候选
                            </Button>
                        </>
                    )}
                </div>
                {candidate && applyDisabled && <p className="text-sm text-muted-foreground">当前暂不可保存，可继续生成候选，待编辑限制解除后再采用。</p>}
            </div>
        </details>
    );
}
