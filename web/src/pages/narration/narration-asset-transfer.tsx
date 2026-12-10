import { useEffect, useRef, useState } from "react";
import { App, Button, Checkbox, Progress } from "antd";
import { WorkspaceState, WorkspaceLoadingState, WorkspaceErrorState } from "@/components/layout/workspace-state";
import { FileArchive, X } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import { AppModal } from "@/components/ui/product/app-modal";
import { useUserStore } from "@/stores/use-user-store";
import { getNarrationProject } from "@/services/api/narration";
import { openNarrationAssetPackage, type NarrationAssetPackage, type NarrationAssetImportPlan, type NarrationImportOptions } from "@/lib/narration/asset-package";
import { applyNarrationAssetImport, exportNarrationAssetPackage, planNarrationAssetImport, type NarrationImportResult } from "@/services/narration-asset-package";
import "./narration-asset-transfer.css";

type Props = { projectId: string; mode: "export" | "import" | null; onClose: () => void; onChanged: () => void | Promise<void> };
export function NarrationAssetTransfer(props: Props) {
    const userId = useUserStore((state) => state.user?.id);
    if (!props.mode) return null;
    return <NarrationAssetTransferDialog key={`${userId}:${props.projectId}:${props.mode}`} {...props} mode={props.mode} userId={userId} />;
}

export default NarrationAssetTransfer;

function NarrationAssetTransferDialog({ projectId, mode, onClose, onChanged, userId }: Props & { mode: "export" | "import"; userId?: string }) {
    const { message } = App.useApp();
    const project = useQuery({ queryKey: ["narration", userId, "asset-package-project", projectId], queryFn: ({ signal }) => getNarrationProject(projectId, signal), enabled: mode === "export" && !!userId });
    const episodes = project.data?.episodes || [];
    const [picked, setPicked] = useState<Set<string> | null>(null);
    const selected = picked ?? new Set(episodes.map((episode) => episode.id));
    const [media, setMedia] = useState(true);
    const [prompts, setPrompts] = useState(true);
    const [pkg, setPackage] = useState<NarrationAssetPackage>();
    const [fileName, setFileName] = useState("");
    const [opening, setOpening] = useState(false);
    const [options, setOptions] = useState<NarrationImportOptions>({ images: true, descriptions: false, prompts: true });
    const [plan, setPlan] = useState<{ source: NarrationAssetPackage; options: NarrationImportOptions; data?: NarrationAssetImportPlan; error?: string }>();
    const [progress, setProgress] = useState<{ done: number; total: number }>();
    const [result, setResult] = useState<NarrationImportResult>();
    const [runError, setRunError] = useState("");
    const inputRef = useRef<HTMLInputElement>(null);
    const busy = !!progress && !result;
    const currentPlan = plan && plan.source === pkg && plan.options === options ? plan : undefined;
    const changes = currentPlan?.data?.operations.reduce((total, operation) => total + operation.labels.length, 0) || 0;
    useEffect(() => {
        if (!pkg || result) return;
        let active = true;
        planNarrationAssetImport(projectId, pkg, options)
            .then((data) => active && setPlan({ source: pkg, options, data }))
            .catch((error) => active && setPlan({ source: pkg, options, error: error instanceof Error ? error.message : "读取当前作品失败" }));
        return () => {
            active = false;
        };
    }, [pkg, options, projectId, result]);
    const close = () => {
        if (!busy && !opening) onClose();
    };
    async function choose(file?: File) {
        if (!file) return;
        setOpening(true);
        setRunError("");
        try {
            const source = await openNarrationAssetPackage(file);
            setPackage(source);
            setFileName(file.name);
            setPlan(undefined);
            setProgress(undefined);
            setResult(undefined);
            setOptions({ images: true, voices: false, descriptions: false, prompts: source.manifest.includes.prompts });
        } catch (error) {
            setRunError(error instanceof Error ? error.message : "读取资产包失败");
        } finally {
            setOpening(false);
        }
    }
    async function importPackage() {
        if (!pkg || !currentPlan?.data || !changes || busy || !userId) return;
        setProgress({ done: 0, total: currentPlan.data.operations.length });
        setRunError("");
        try {
            const outcome = await applyNarrationAssetImport(pkg, currentPlan.data, userId, (done, total) => setProgress({ done, total }));
            setResult(outcome);
            await onChanged();
            if (outcome.failed.length) void message.warning(`已导入 ${outcome.succeeded} 项，${outcome.failed.length} 集未完成`);
            else void message.success(`已导入 ${outcome.succeeded} 项`);
        } catch (error) {
            setProgress(undefined);
            setRunError(error instanceof Error ? error.message : "导入失败");
        }
    }
    function exportPackage() {
        const episodeIds = episodes.filter((episode) => selected.has(episode.id)).map((episode) => episode.id);
        try {
            exportNarrationAssetPackage(projectId, { episodeIds, media, prompts }, (text) => void message.error(text));
            void message.info("已提交打包请求，可在浏览器下载列表查看进度");
            onClose();
        } catch (error) {
            setRunError(error instanceof Error ? error.message : "无法提交下载");
        }
    }
    return (
        <AppModal open onCancel={close} footer={null} title={null} closable={false} flush centered width="min(680px, calc(100vw - 32px))" aria-label={mode === "export" ? "一键打包全部资产" : "导入资产包"}>
            <div className="narration-transfer">
                <header className="narration-transfer-head">
                    <div>
                        <strong>{mode === "export" ? "一键打包全部资产" : "导入资产包"}</strong>
                        <span>{mode === "export" ? "选择剧集打包文案、设定与镜头。导出不消耗积分。" : "先对照当前作品预览，再套用参考图、设定资料与镜头提示词。"}</span>
                    </div>
                    <Button type="text" icon={<X size={16} />} aria-label="关闭资产包" disabled={busy || opening} onClick={close} />
                </header>
                <div className="narration-transfer-body">
                    {mode === "export" ? (
                        <>
                            {project.isLoading && <WorkspaceLoadingState label="正在读取作品资产" rows={0} />}
                            {project.error && <WorkspaceErrorState compact title="作品资产读取失败" description={project.error.message} actionLabel="重新读取" onRetry={() => void project.refetch()} />}
                            <div className="narration-transfer-row">
                                <span>剧集</span>
                                <Button size="small" disabled={!episodes.length} onClick={() => setPicked(episodes.every((episode) => selected.has(episode.id)) ? new Set() : new Set(episodes.map((episode) => episode.id)))}>
                                    {episodes.length > 0 && episodes.every((episode) => selected.has(episode.id)) ? "取消全选" : "全选"}
                                </Button>
                            </div>
                            <div className="narration-transfer-episodes" role="group" aria-label="选择打包剧集">
                                {episodes.map((episode, index) => (
                                    <button
                                        type="button"
                                        key={episode.id}
                                        aria-pressed={selected.has(episode.id)}
                                        title={episode.title}
                                        onClick={() => {
                                            const next = new Set(selected);
                                            if (next.has(episode.id)) next.delete(episode.id);
                                            else next.add(episode.id);
                                            setPicked(next);
                                        }}
                                    >
                                        第{String(index + 1).padStart(2, "0")}集
                                    </button>
                                ))}
                            </div>
                            {!project.isLoading && !project.error && !episodes.length && <WorkspaceState compact title="暂无可打包的分集" description="请先上传每集 SRT 后再打包。" />}
                            <div className="narration-transfer-options">
                                <Checkbox checked={media} onChange={(event) => setMedia(event.target.checked)}>
                                    媒体文件：角色、场景、道具参考图、角色音色、镜头视频与外部配音
                                </Checkbox>
                                <Checkbox checked={prompts} onChange={(event) => setPrompts(event.target.checked)}>
                                    设定资料与提示词：镜头画面、动作、视频提示词（含 Markdown）
                                </Checkbox>
                            </div>
                            <p className="narration-transfer-note">每集 SRT 和资产清单始终包含。尚未生成的媒体不占位；浏览器本地合成的成片请在成片页下载。</p>
                        </>
                    ) : (
                        <>
                            <input
                                ref={inputRef}
                                className="hidden"
                                type="file"
                                accept=".zip,application/zip"
                                aria-label="资产包 ZIP 文件"
                                onChange={(event) => {
                                    const file = event.target.files?.[0];
                                    event.target.value = "";
                                    void choose(file);
                                }}
                            />
                            <div className="narration-transfer-file">
                                <FileArchive size={20} aria-hidden />
                                <div>
                                    <strong title={fileName}>{fileName || "选择资产包（.zip）"}</strong>
                                    <span>{pkg ? `来自「${pkg.manifest.project.name}」 · ${pkg.manifest.episodes.length} 集` : "读取资产清单和需要的图片，媒体大包无需整包载入。"}</span>
                                </div>
                                <Button loading={opening} disabled={busy} onClick={() => inputRef.current?.click()}>
                                    {pkg ? "重新选择" : "选择文件"}
                                </Button>
                            </div>
                            {pkg && (
                                <>
                                    <div className="narration-transfer-options">
                                        <Checkbox checked={options.images} disabled={busy || !!result || opening} onChange={(event) => setOptions({ ...options, images: event.target.checked })}>
                                            设定参考图：按集号、类型与名称匹配
                                        </Checkbox>
                                        <Checkbox checked={!!options.voices} disabled={busy || !!result || opening || !pkg.manifest.includes.media} onChange={(event) => setOptions({ ...options, voices: event.target.checked })}>
                                            角色音色样本
                                        </Checkbox>
                                        <Checkbox checked={options.descriptions} disabled={busy || !!result || opening || !pkg.manifest.includes.prompts} onChange={(event) => setOptions({ ...options, descriptions: event.target.checked })}>
                                            设定资料：简介与参考图提示词
                                        </Checkbox>
                                        <Checkbox checked={options.prompts} disabled={busy || !!result || opening || !pkg.manifest.includes.prompts} onChange={(event) => setOptions({ ...options, prompts: event.target.checked })}>
                                            镜头动作与提示词：仅 SRT 内容、时间码及镜头关系一致的集
                                        </Checkbox>
                                    </div>
                                    <p className="narration-transfer-note">保留当前 SRT、镜头时间、资产关联与已生成视频。视频与外部配音不自动导入。</p>
                                    <div className="narration-transfer-plan" role="status">
                                        {currentPlan?.error ? (
                                            <p role="alert">{currentPlan.error}</p>
                                        ) : !currentPlan ? (
                                            <span>正在对照当前作品…</span>
                                        ) : (
                                            <span>
                                                将写入 {changes} 项，涉及 {currentPlan.data!.operations.length} 集
                                            </span>
                                        )}
                                        {!!currentPlan?.data?.operations.length && (
                                            <details open>
                                                <summary>查看导入内容</summary>
                                                <ul>
                                                    {currentPlan.data.operations.flatMap((operation) =>
                                                        operation.labels.map((label, index) => (
                                                            <li key={`${operation.number}:${index}`}>
                                                                第 {operation.number} 集 · {label}
                                                            </li>
                                                        )),
                                                    )}
                                                </ul>
                                            </details>
                                        )}
                                        {!!currentPlan?.data?.skipped.length && (
                                            <details>
                                                <summary>跳过 {currentPlan.data.skipped.length} 项</summary>
                                                <ul>
                                                    {currentPlan.data.skipped.map((text, index) => (
                                                        <li key={index}>{text}</li>
                                                    ))}
                                                </ul>
                                            </details>
                                        )}
                                        {progress && <Progress percent={Math.round((progress.done / Math.max(progress.total, 1)) * 100)} size="small" />}
                                        {result && (
                                            <span>
                                                已导入 {result.succeeded} 项{result.failed.length ? `，${result.failed.length} 集失败` : ""}
                                            </span>
                                        )}
                                        {!!result?.failed.length && (
                                            <ul role="alert">
                                                {result.failed.map((failure) => (
                                                    <li key={failure.label}>
                                                        {failure.label}：{failure.message}
                                                    </li>
                                                ))}
                                            </ul>
                                        )}
                                    </div>
                                </>
                            )}
                        </>
                    )}
                    {runError && (
                        <p role="alert" className="narration-transfer-error">
                            {runError}
                        </p>
                    )}
                </div>
                <footer className="narration-transfer-foot">
                    <span>{mode === "export" ? `已选 ${episodes.filter((episode) => selected.has(episode.id)).length} 集` : result ? "导入处理完成" : `待写入 ${changes} 项`}</span>
                    <Button onClick={close} disabled={busy || opening}>
                        {result ? "关闭" : "取消"}
                    </Button>
                    {mode === "export" ? (
                        <Button type="primary" disabled={!episodes.some((episode) => selected.has(episode.id)) || !!project.error} onClick={exportPackage}>
                            确认打包
                        </Button>
                    ) : (
                        !result && (
                            <Button type="primary" loading={busy} disabled={!changes || !!currentPlan?.error || opening || !userId} onClick={() => void importPackage()}>
                                确认导入
                            </Button>
                        )
                    )}
                </footer>
            </div>
        </AppModal>
    );
}
