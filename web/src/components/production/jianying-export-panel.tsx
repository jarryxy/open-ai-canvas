import { useEffect, useRef, useState, type ReactNode } from "react";
import { Button, Checkbox, Input } from "antd";
import { X } from "lucide-react";
import { formatBytes } from "@/lib/image-utils";
import { defaultJianyingDraftRoot, jianyingDraftRootProblem } from "@/lib/jianying-draft";
import { captureUserSession, assertCurrentUserSession, type UserSessionSnapshot } from "@/lib/user-scope";

export type JianyingExportOptions = { draftRoot: string; captions: boolean };
export type JianyingExportRequest = JianyingExportOptions & { revision: string; allowIncomplete: boolean; allowStale: boolean };
export type JianyingExportPreview = {
    draftRoot: string;
    revision: string;
    totalSegments: number;
    availableSegments: number;
    missingSegments: number;
    staleSegments: number;
    durationMs: number;
    mediaBytes: number;
    segments: { index: number }[];
    warnings: string[];
};

type Props<T extends JianyingExportPreview> = {
    sourceKey: string;
    title: string;
    description: string;
    captionsLabel: string;
    segmentLabel: string;
    subtitleFile: string;
    downloadLabel: string;
    permitIncomplete?: boolean;
    renderSegment: (segment: T["segments"][number]) => ReactNode;
    previewNote?: (preview: T) => ReactNode;
    readRoot: () => string;
    saveRoot: (root: string) => void;
    onInspect: (options: JianyingExportOptions, signal: AbortSignal) => Promise<T>;
    onDownload: (options: JianyingExportRequest, onError: (message: string) => void) => { stopObserving: () => void };
    onClose: () => void;
};

export function JianyingExportPanel<T extends JianyingExportPreview>({
    sourceKey,
    title,
    description,
    captionsLabel,
    segmentLabel,
    subtitleFile,
    downloadLabel,
    permitIncomplete = false,
    renderSegment,
    previewNote,
    readRoot,
    saveRoot,
    onInspect,
    onDownload,
    onClose,
}: Props<T>) {
    const [root, setRoot] = useState(() => readRoot() || defaultJianyingDraftRoot());
    const [captions, setCaptions] = useState(true);
    const [checked, setChecked] = useState<{ value: T; key: string; session: UserSessionSnapshot }>();
    const [checking, setChecking] = useState(false);
    const [requested, setRequested] = useState(false);
    const [error, setError] = useState("");
    const [allowIncomplete, setAllowIncomplete] = useState(false);
    const [allowStale, setAllowStale] = useState(false);
    const submitted = useRef(false);
    const request = useRef<AbortController | null>(null);
    const download = useRef<{ stopObserving: () => void } | null>(null);
    const alive = useRef(true);
    const key = JSON.stringify([sourceKey, root, captions]);
    const latestKey = useRef(key);
    latestKey.current = key;
    const preview = checked?.key === key ? checked.value : undefined;
    const problem = jianyingDraftRootProblem(root);
    const invalidate = () => {
        submitted.current = false;
        setChecked(undefined);
        setRequested(false);
        setError("");
        setAllowIncomplete(false);
        setAllowStale(false);
    };
    useEffect(() => {
        alive.current = true;
        request.current = null;
        setChecking(false);
        invalidate();
        return () => {
            alive.current = false;
            request.current?.abort();
            download.current?.stopObserving();
        };
    }, [key]);
    const inspect = async () => {
        if (problem || request.current) return;
        const controller = new AbortController();
        request.current = controller;
        setChecking(true);
        invalidate();
        download.current?.stopObserving();
        const abort = () => controller.abort();
        let session: UserSessionSnapshot | undefined;
        try {
            session = captureUserSession();
            session.signal.addEventListener("abort", abort, { once: true });
            assertCurrentUserSession(session);
            const result = await onInspect({ draftRoot: root.trim(), captions }, controller.signal);
            controller.signal.throwIfAborted();
            assertCurrentUserSession(session);
            if (alive.current && latestKey.current === key) setChecked({ value: result, key, session });
        } catch (cause) {
            if (!controller.signal.aborted && alive.current && latestKey.current === key) setError(cause instanceof Error ? cause.message : "检查失败，请重试");
        } finally {
            session?.signal.removeEventListener("abort", abort);
            if (request.current === controller) {
                request.current = null;
                if (alive.current) setChecking(false);
            }
        }
    };
    const canDownload = Boolean(preview?.availableSegments && (!preview.missingSegments || (permitIncomplete && allowIncomplete)) && (!preview.staleSegments || allowStale));
    const submit = () => {
        if (problem || !preview || !checked || !canDownload || submitted.current || request.current) return;
        submitted.current = true;
        const fail = (message: string) => {
            if (!alive.current || latestKey.current !== key) return;
            setError(message);
            setRequested(false);
            setChecked(undefined);
            submitted.current = false;
        };
        try {
            assertCurrentUserSession(checked.session);
            saveRoot(preview.draftRoot);
            setRequested(true);
            setError("");
            download.current = onDownload({ draftRoot: preview.draftRoot, captions, revision: preview.revision, allowIncomplete: permitIncomplete && allowIncomplete, allowStale }, fail);
        } catch (cause) {
            fail(cause instanceof Error ? cause.message : "浏览器没有提交下载，请重新检查后重试");
        }
    };
    return (
        <section className="drama-composer drama-transfer" aria-label="导出剪映草稿">
            <header className="drama-composer-head">
                <div className="min-w-0">
                    <strong>导出剪映草稿 · {title}</strong>
                    <span>{description}</span>
                </div>
                <Button type="text" icon={<X className="size-4" />} aria-label="关闭" onClick={onClose} />
            </header>
            <div className="drama-transfer-body thin-scrollbar">
                <label className="drama-composer-field">
                    <span className="drama-composer-label">本机剪映草稿目录</span>
                    <Input
                        aria-label="本机剪映草稿目录"
                        value={root}
                        disabled={checking || requested}
                        onChange={(event) => {
                            setRoot(event.target.value);
                            invalidate();
                        }}
                        status={problem ? "warning" : undefined}
                        spellCheck={false}
                    />
                    <span className={problem ? "drama-transfer-problem" : "drama-transfer-note"}>{problem || "从剪映设置中复制实际草稿位置。此路径会随导出请求发送，用于生成素材引用；服务器不会访问你的电脑，也不保存该目录配置。"}</span>
                </label>
                <div className="flex flex-wrap gap-2">
                    <Button
                        size="small"
                        disabled={checking || requested}
                        onClick={() => {
                            setRoot(defaultJianyingDraftRoot("windows"));
                            invalidate();
                        }}
                    >
                        Windows 路径示例
                    </Button>
                    <Button
                        size="small"
                        disabled={checking || requested}
                        onClick={() => {
                            setRoot(defaultJianyingDraftRoot("macos"));
                            invalidate();
                        }}
                    >
                        macOS 路径示例
                    </Button>
                </div>
                <div className="drama-transfer-options">
                    <Checkbox
                        checked={captions}
                        disabled={checking || requested}
                        onChange={(event) => {
                            setCaptions(event.target.checked);
                            invalidate();
                        }}
                    >
                        {captionsLabel}
                    </Checkbox>
                </div>
                {error ? (
                    <p className="drama-transfer-problem" role="alert">
                        {error}
                    </p>
                ) : null}
                {preview ? (
                    <div className="drama-transfer-plan" role="status">
                        <strong>
                            可导出 {preview.availableSegments} / {preview.totalSegments} 段 · {(preview.durationMs / 1000).toFixed(1)} 秒 · 媒体约 {formatBytes(preview.mediaBytes)}
                        </strong>
                        {!preview.availableSegments ? <p className="drama-transfer-problem">没有可导出的视频，请先生成或修复下列素材后重新检查。</p> : null}
                        {previewNote?.(preview)}
                        {preview.warnings.length ? (
                            <ul>
                                {preview.warnings.map((warning) => (
                                    <li key={warning}>{warning}</li>
                                ))}
                            </ul>
                        ) : (
                            <p>已检查所选视频的资源记录与读取状态。下载时仍会再次核对。</p>
                        )}
                        <details open={preview.missingSegments > 0 || preview.staleSegments > 0}>
                            <summary>查看{segmentLabel}清单</summary>
                            <ul>
                                {preview.segments.map((segment) => (
                                    <li key={segment.index}>{renderSegment(segment)}</li>
                                ))}
                            </ul>
                        </details>
                        <div className="drama-transfer-options">
                            {preview.missingSegments > 0 && permitIncomplete ? (
                                <Checkbox checked={allowIncomplete} disabled={requested} onChange={(event) => setAllowIncomplete(event.target.checked)}>
                                    确认跳过 {preview.missingSegments} 个不可用{segmentLabel}，仅导出当前可用片段
                                </Checkbox>
                            ) : null}
                            {preview.staleSegments > 0 ? (
                                <Checkbox checked={allowStale} disabled={requested} onChange={(event) => setAllowStale(event.target.checked)}>
                                    确认使用 {preview.staleSegments} 个{segmentLabel}的旧版本视频
                                </Checkbox>
                            ) : null}
                        </div>
                    </div>
                ) : null}
                {requested ? (
                    <p className="drama-transfer-note" role="status">
                        已提交下载请求。请在浏览器下载列表确认是否开始、进度和最终结果；页面无法确认文件已下载完成。关闭此面板不会中断下载。
                    </p>
                ) : null}
                <ol className="drama-transfer-steps">
                    <li>下载完成后关闭剪映，将 ZIP 解压到填写的目录；导出的草稿文件夹直接放在该目录下，不要改名，也不要多套一层文件夹。</li>
                    <li>重新打开剪映，尝试从草稿列表打开同名草稿。不同客户端版本可能不识别外部草稿，尚未保证全部版本兼容。</li>
                    <li>若提示素材丢失，重新链接草稿内 materials 文件夹；若草稿无法识别，仍可按文件名顺序导入其中的视频及{subtitleFile}。</li>
                </ol>
            </div>
            <footer className="drama-composer-foot">
                <span className="flex-1" />
                <Button onClick={onClose}>{requested ? "关闭" : "取消"}</Button>
                {requested ? (
                    <>
                        <Button onClick={() => void inspect()}>未收到下载，重新检查</Button>
                        <Button type="primary" disabled>
                            {downloadLabel}
                        </Button>
                    </>
                ) : preview ? (
                    <>
                        <Button onClick={() => void inspect()}>重新检查</Button>
                        <Button type="primary" disabled={!canDownload} onClick={submit}>
                            {downloadLabel}
                        </Button>
                    </>
                ) : (
                    <Button type="primary" loading={checking} disabled={Boolean(problem)} onClick={() => void inspect()}>
                        检查导出内容
                    </Button>
                )}
            </footer>
        </section>
    );
}
