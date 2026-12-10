import { Button, Input } from "antd";
import { PenLine } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { CanvasResourceMentionTextarea } from "@/components/canvas/canvas-resource-mention-textarea";
import type { CanvasResourceReference } from "@/lib/canvas/canvas-resource-references";

export type PromptRewriteRequest = { prompt: string; instruction: string; signal: AbortSignal; onTextDelta: (text: string) => void };

type Props = {
    prompt: string;
    sourceKey: string;
    generateDisabled?: boolean;
    applyDisabled: boolean;
    description: string;
    placeholder: string;
    disabledReason?: string;
    onRewrite: (request: PromptRewriteRequest) => Promise<string>;
    onApply: (prompt: string) => Promise<unknown>;
    inlineReferences?: CanvasResourceReference[];
    onRegenerate?: () => void;
    canRegenerate?: boolean;
};

export function PromptRewrite({ prompt, sourceKey, generateDisabled = false, applyDisabled, description, placeholder, disabledReason, onRewrite, onApply, inlineReferences, onRegenerate, canRegenerate }: Props) {
    const [instruction, setInstruction] = useState("");
    const [candidate, setCandidate] = useState("");
    const [source, setSource] = useState("");
    const [busy, setBusy] = useState(false);
    const [applying, setApplying] = useState(false);
    const [error, setError] = useState("");
    const [streamed, setStreamed] = useState("");
    const [showCandidate, setShowCandidate] = useState(false);
    const abortRef = useRef<AbortController | null>(null);
    const currentSource = sourceKey;
    const latestSource = useRef(currentSource);
    latestSource.current = currentSource;
    const stale = Boolean(source && source !== currentSource);
    const lock = useRef(false);
    const alive = useRef(true);
    const latestApplyDisabled = useRef(applyDisabled);
    latestApplyDisabled.current = applyDisabled;
    useEffect(() => {
        alive.current = true;
        return () => {
            alive.current = false;
            abortRef.current?.abort();
        };
    }, []);

    const rewrite = async (quick = false, rerun = false) => {
        if (lock.current || generateDisabled || !prompt.trim() || (!quick && !instruction.trim())) return;
        lock.current = true;
        const controller = new AbortController();
        abortRef.current = controller;
        setBusy(true);
        setError("");
        setStreamed("");
        if (quick) setShowCandidate(true);
        const baseline = currentSource;
        try {
            const next = await onRewrite({
                prompt: !stale && candidate ? candidate : prompt,
                instruction: quick ? (rerun ? "将受拦截内容改写成适合公开呈现的非暴力或含蓄表达，保留镜号、台词与随图引用。" : "精简并润色镜头表达，保持时长、台词、分镜和所有随图引用。") : instruction,
                signal: controller.signal,
                onTextDelta: (text) => {
                    if (!controller.signal.aborted) setStreamed(text);
                },
            });
            if (controller.signal.aborted) return;
            setCandidate(next);
            setSource(baseline);
            if (quick && baseline === latestSource.current && !latestApplyDisabled.current) {
                await onApply(next);
                if (!alive.current) return;
                setCandidate("");
                setSource("");
                setShowCandidate(false);
                if (rerun) onRegenerate?.();
            }
        } catch (reason) {
            if (!controller.signal.aborted) setError(reason instanceof Error ? reason.message : "AI 修改失败");
        } finally {
            lock.current = false;
            if (!controller.signal.aborted) setBusy(false);
        }
    };
    const apply = async () => {
        if (lock.current || applyDisabled || stale || !candidate) return;
        lock.current = true;
        setApplying(true);
        setError("");
        try {
            await onApply(candidate);
            if (!alive.current) return;
            setCandidate("");
            setSource("");
        } catch (reason) {
            if (alive.current) setError(reason instanceof Error ? reason.message : "保存失败，请重试");
        } finally {
            lock.current = false;
            if (alive.current) setApplying(false);
        }
    };
    if (inlineReferences)
        return (
            <div className="drama-sheet-rewrite" data-working={busy || !!candidate || !!error}>
                <button
                    type="button"
                    className="drama-sheet-link"
                    title="用作品的提示词模型逐字润色并保存"
                    disabled={generateDisabled || applyDisabled || busy || applying || !prompt.trim()}
                    onMouseDown={(e) => e.preventDefault()}
                    onClick={() => void rewrite(true)}
                >
                    <PenLine size={12} />
                    {busy ? "润色中…" : "润色"}
                </button>
                {onRegenerate && canRegenerate && (
                    <button type="button" className="drama-sheet-link" disabled={generateDisabled || applyDisabled || busy || applying || !prompt.trim()} onMouseDown={(e) => e.preventDefault()} onClick={() => void rewrite(true, true)}>
                        降敏改写并重跑
                    </button>
                )}
                {showCandidate && (busy || candidate) && (
                    <div className="drama-sheet-stream" role="status">
                        {stale && <small>原稿已更新，请重新润色。</small>}
                        <CanvasResourceMentionTextarea readOnly className="drama-sheet-editor-input" style={{ color: "var(--foreground)" }} value={busy ? streamed : candidate} references={inlineReferences} onChange={() => {}} aria-label="流式润色候选" />
                    </div>
                )}
                {error && (
                    <p role="alert" className="drama-sg-note is-error">
                        {error}
                    </p>
                )}
            </div>
        );
    return (
        <details className="mt-3 rounded-[var(--radius-md)] border border-border p-3">
            <summary className="cursor-pointer text-sm font-medium">让 AI 按要求修改</summary>
            <div className="mt-3 flex flex-col gap-3">
                <p className="text-sm text-muted-foreground">{description}</p>
                <Input.TextArea aria-label="提示词修改要求" value={instruction} maxLength={2000} rows={3} disabled={busy || applying} onChange={(event) => setInstruction(event.target.value)} placeholder={placeholder} />
                {candidate ? <Input.TextArea aria-label="AI 修改候选" value={candidate} readOnly rows={8} /> : null}
                {stale ? (
                    <p role="status" className="text-sm text-muted-foreground">
                        本段内容已变化，请基于最新提示词、镜头脚本和参考素材重新修改。
                    </p>
                ) : null}
                {disabledReason && <p className="text-sm text-muted-foreground">{disabledReason}</p>}
                {error ? (
                    <p role="alert" className="text-sm text-destructive">
                        {error}
                    </p>
                ) : null}
                <div className="flex flex-wrap gap-2">
                    <Button loading={busy} disabled={generateDisabled || busy || applying || !prompt.trim() || !instruction.trim()} onClick={() => void rewrite()}>
                        {candidate && !stale ? "按新要求继续修改" : "生成修改候选"}
                    </Button>
                    {candidate ? (
                        <>
                            <Button type="primary" loading={applying} disabled={applyDisabled || busy || applying || stale} onClick={() => void apply()}>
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
                    ) : null}
                </div>
                {candidate && applyDisabled && !generateDisabled && <p className="text-sm text-muted-foreground">当前暂不可保存，可继续生成候选，待编辑限制解除后再采用。</p>}
            </div>
        </details>
    );
}
