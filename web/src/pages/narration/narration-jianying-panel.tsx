import { useEffect, useRef, useState } from "react";
import { Button, Checkbox, Input } from "antd";
import { X } from "lucide-react";
import { defaultJianyingDraftRoot, jianyingDraftRootProblem, savedJianyingDraftRoot, saveJianyingDraftRoot, downloadNarrationJianying } from "@/services/narration-jianying-download";
import { formatBytes } from "@/lib/image-utils";
import { previewNarrationJianying, type NarrationJianyingPreview } from "@/services/api/narration-jianying";
import { captureUserSession, assertCurrentUserSession } from "@/lib/user-scope";

export function NarrationJianyingPanel({ input, title, onClose }: { input: { episodeId: string; renderHash: string }; title: string; onClose: () => void }) {
    const [root, setRoot] = useState(() => savedJianyingDraftRoot() || defaultJianyingDraftRoot());
    const [captions, setCaptions] = useState(true);
    const [preview, setPreview] = useState<NarrationJianyingPreview>();
    const [allowStale, setAllowStale] = useState(false);
    const [busy, setBusy] = useState("");
    const [error, setError] = useState("");
    const [requested, setRequested] = useState(false);
    const request = useRef<AbortController | null>(null);
    const downloadRequest = useRef<ReturnType<typeof downloadNarrationJianying> | null>(null);
    const problem = jianyingDraftRootProblem(root);
    const sourceKey = JSON.stringify([input, root, captions]);
    useEffect(() => {
        request.current?.abort();
        downloadRequest.current?.stopObserving();
        request.current = null;
        setBusy("");
        setPreview(undefined);
        setAllowStale(false);
        setRequested(false);
        setError("");
        return () => {
            request.current?.abort();
            downloadRequest.current?.stopObserving();
        };
    }, [sourceKey]);
    async function inspect() {
        if (problem || request.current) return;
        const controller = new AbortController();
        request.current = controller;
        downloadRequest.current?.stopObserving();
        const session = captureUserSession();
        const abort = () => controller.abort();
        session.signal.addEventListener("abort", abort, { once: true });
        setBusy("正在检查视频…");
        setError("");
        setRequested(false);
        setPreview(undefined);
        setAllowStale(false);
        try {
            assertCurrentUserSession(session);
            const result = await previewNarrationJianying(input.episodeId, { draftRoot: root.trim(), captions }, controller.signal);
            controller.signal.throwIfAborted();
            assertCurrentUserSession(session);
            setPreview(result);
        } catch (cause) {
            if (!controller.signal.aborted) setError(cause instanceof Error ? cause.message : "检查失败，请重试");
        } finally {
            session.signal.removeEventListener("abort", abort);
            if (request.current === controller) {
                request.current = null;
                setBusy("");
            }
        }
    }
    function submit() {
        if (!preview || problem || request.current || requested || !preview.availableSegments || preview.missingSegments || (preview.staleSegments && !allowStale)) return;
        const fail = (message: string) => {
            setError(message);
            setRequested(false);
            setPreview(undefined);
        };
        try {
            assertCurrentUserSession(captureUserSession());
            saveJianyingDraftRoot(root);
            setRequested(true);
            setError("");
            downloadRequest.current = downloadNarrationJianying(input.episodeId, { draftRoot: preview.draftRoot, captions, revision: preview.revision, allowStale }, fail);
        } catch (cause) {
            fail(cause instanceof Error ? cause.message : "浏览器没有提交下载，请重新检查");
        }
    }
    return (
        <section className="drama-composer drama-transfer" aria-label="导出剪映草稿">
            <header className="drama-composer-head">
                <div className="min-w-0">
                    <strong>导出剪映草稿 · {title}</strong>
                    <span>先检查可用视频、缺段和旧版本，再按分镜顺序交给剪映继续剪辑。</span>
                </div>
                <Button type="text" icon={<X className="size-4" />} aria-label="关闭" onClick={onClose} />
            </header>
            <div className="drama-transfer-body thin-scrollbar">
                <label className="drama-composer-field">
                    <span className="drama-composer-label">本机剪映草稿目录</span>
                    <Input aria-label="本机剪映草稿目录" value={root} disabled={!!busy || requested} status={problem ? "warning" : undefined} spellCheck={false} onChange={(event) => setRoot(event.target.value)} />
                    <span className={problem ? "drama-transfer-problem" : "drama-transfer-note"}>{problem || "从剪映设置中复制实际草稿位置。此路径用于生成素材引用，服务器不会访问你的电脑，也不保存该目录配置。"}</span>
                </label>
                <div className="flex flex-wrap gap-2">
                    {(["windows", "macos"] as const).map((platform) => (
                        <Button key={platform} size="small" disabled={!!busy || requested} onClick={() => setRoot(defaultJianyingDraftRoot(platform))}>
                            {platform === "windows" ? "Windows" : "macOS"} 路径示例
                        </Button>
                    ))}
                </div>
                <div className="drama-transfer-options">
                    <Checkbox checked={captions} disabled={!!busy || requested} onChange={(event) => setCaptions(event.target.checked)}>
                        附带文案字幕轨及 SRT（沿用原字幕时间）
                    </Checkbox>
                </div>
                {error && (
                    <p className="drama-transfer-problem" role="alert">
                        {error}
                    </p>
                )}
                {preview && (
                    <div className="drama-transfer-plan" role="status">
                        <strong>
                            可用 {preview.availableSegments} / {preview.totalSegments} 段 · {(preview.durationMs / 1000).toFixed(1)} 秒 · 媒体约 {formatBytes(preview.mediaBytes)}
                        </strong>
                        <p>{preview.missingSegments ? "请先处理下列不可用原因。文案解说须完整覆盖 SRT，不能跳过缺段后压缩字幕时间。" : "已检查视频读取状态与剪辑范围，下载时会再次核对。"}</p>
                        {preview.warnings.length > 0 && (
                            <ul>
                                {preview.warnings.map((warning) => (
                                    <li key={warning}>{warning}</li>
                                ))}
                            </ul>
                        )}
                        <details open={preview.missingSegments > 0 || preview.staleSegments > 0}>
                            <summary>查看分镜清单</summary>
                            <ul>
                                {preview.segments.map((segment) => (
                                    <li key={segment.index}>
                                        {segment.title}：
                                        {segment.reason || `${(segment.durationMs / 1000).toFixed(1)} 秒${segment.stale ? " · 旧版本" : ""}${segment.durationEstimated ? ` · 素材时长估算 ${(segment.sourceDurationMs / 1000).toFixed(1)} 秒` : ""}`}
                                    </li>
                                ))}
                            </ul>
                        </details>
                        {preview.staleSegments > 0 && (
                            <Checkbox checked={allowStale} disabled={!!busy || requested} onChange={(event) => setAllowStale(event.target.checked)}>
                                确认使用 {preview.staleSegments} 个镜头的旧版本视频
                            </Checkbox>
                        )}
                    </div>
                )}
                {busy && <p role="status">{busy}</p>}
                {requested && (
                    <p className="drama-transfer-note" role="status">
                        已提交下载请求，请在浏览器下载列表确认进度和最终结果。关闭此面板不会中断下载。
                    </p>
                )}
                <ol className="drama-transfer-steps">
                    <li>下载完成后关闭剪映，将 ZIP 解压到填写的目录；草稿文件夹直接放在该目录下，不要改名，也不要多套一层文件夹。</li>
                    <li>重新打开剪映，从草稿列表打开同名草稿。不同客户端版本的兼容性需要在本机核对。</li>
                    <li>若提示素材丢失，重新链接草稿内 materials 文件夹；若草稿无法识别，可按文件名顺序导入视频及文案字幕.srt。</li>
                </ol>
            </div>
            <footer className="drama-composer-foot">
                <span className="flex-1" />
                <Button onClick={onClose}>{busy ? "取消并关闭" : "关闭"}</Button>
                <Button disabled={!!busy || !!problem} onClick={() => void inspect()}>
                    {requested ? "未收到下载，重新检查" : preview ? "重新检查" : "检查导出内容"}
                </Button>
                {preview && (
                    <Button type="primary" disabled={requested || !preview.availableSegments || !!busy || !!problem || !!preview.missingSegments || (!!preview.staleSegments && !allowStale)} onClick={() => submit()}>
                        下载剪映草稿 ZIP
                    </Button>
                )}
            </footer>
        </section>
    );
}
