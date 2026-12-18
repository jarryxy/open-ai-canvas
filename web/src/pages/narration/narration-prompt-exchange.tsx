import { useRef, useState, type ReactNode } from "react";
import { Alert, App, Button, Dropdown, Input, Select, Space, Spin } from "antd";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ChevronDown, Copy, Download, FileInput, FileOutput, Upload } from "lucide-react";
import { downloadNarrationFile } from "./narration-download";
import copy from "copy-to-clipboard";
import { AppModal } from "@/components/ui/product/app-modal";
import { formatJobTime } from "@/lib/production-queue";
import { useUserStore } from "@/stores/use-user-store";
import { ApiError } from "@/services/api/request";
import * as api from "@/services/api/narration";

const stepNames = { assets: "提取资产", plan: "拆分分镜", prompts: "生成视频提示词" };
type Context = { episode: api.NarrationEpisode; kind: api.NarrationTextKind; disabled: boolean };
type ActionProps = Context & { children: ReactNode; stateHash?: string; onSelectRange?: () => void };

export function NarrationGenerationAction({ episode, kind, disabled, children, stateHash, onSelectRange }: ActionProps) {
    const [dialog, setDialog] = useState<api.NarrationPromptExport | "import">();
    const [loading, setLoading] = useState(false);
    const { message } = App.useApp();
    async function choose(key: string) {
        if (disabled || loading) return;
        if (key === "import") {
            setDialog("import");
            return;
        }
        if (onSelectRange) {
            onSelectRange();
            return;
        }
        setLoading(true);
        try {
            setDialog(await api.exportNarrationPrompt(episode.id, { kind, revision: episode.revision, expectedStateHash: stateHash }));
        } catch (err) {
            void message.error(err instanceof Error ? err.message : "导出失败");
        } finally {
            setLoading(false);
        }
    }
    return (
        <>
            <Space.Compact>
                {children}
                <Dropdown
                    trigger={["click"]}
                    disabled={disabled || loading}
                    menu={{
                        items: [
                            { key: "export", icon: <FileOutput size={15} />, label: "导出提示词" },
                            { key: "import", icon: <FileInput size={15} />, label: "导入结果" },
                        ],
                        onClick: ({ key }) => void choose(key),
                    }}
                >
                    <Button aria-label={stepNames[kind] + "更多操作"} title="导出提示词或导入结果" loading={loading} disabled={disabled} icon={<ChevronDown size={14} />} />
                </Dropdown>
            </Space.Compact>
            {dialog && (dialog === "import" || dialog.episodeId === episode.id) && (
                <NarrationExchangeModal key={episode.id} episode={episode} kind={kind} disabled={disabled} initial={dialog === "import" ? undefined : dialog} onClose={() => setDialog(undefined)} />
            )}
        </>
    );
}

function ResultPreview({ value, kind }: { value: api.NarrationImportPreview; kind: api.NarrationTextKind }) {
    const { assets = [], shots = [], previous = {}, reusedIds = [], replaced } = value;
    const reused = new Set(reusedIds);
    const types: Record<string, string> = { character: "角色", scene: "场景", prop: "道具" };
    const updates = shots.filter((s) => previous[s.id]).length;
    return (
        <div className="narration-fields">
            {kind === "assets" && (
                <strong>
                    本集共 {assets.length} 个资产，新增 {assets.length - reused.size} 个，复用或保留 {reused.size} 个
                </strong>
            )}
            {kind === "plan" && (
                <>
                    <strong>
                        共 {shots.length} 段，{shots.reduce((sum, s) => sum + (s.frames?.length || 1), 0)} 镜，新增 {assets.length} 个造型
                    </strong>
                    {!!replaced && <Alert type="warning" showIcon title={`将替换原有 ${replaced} 段分镜，原视频提示词和已选视频不会沿用。`} />}
                </>
            )}
            {kind === "prompts" && (
                <strong>
                    共 {shots.length} 段，新增 {shots.length - updates} 段，更新 {updates} 段
                </strong>
            )}
            <div className="flex flex-col gap-3">
                {assets.map((a) => (
                    <div className="narration-exchange-item" key={a.id}>
                        <div>
                            <strong>
                                {a.parentId ? "造型" : types[a.kind]} · {a.name}
                            </strong>{" "}
                            · {reused.has(a.id) ? "复用" : "新增"}
                        </div>
                        {a.parentId && <div>所属角色 · {assets.find((x) => x.id === a.parentId)?.name || a.parentId}</div>}
                        <div>{a.description}</div>
                    </div>
                ))}
                {shots.map((s) => (
                    <div className="narration-exchange-item" key={s.id}>
                        <div>
                            <strong>{s.id}</strong> · {(s.startMs / 1000).toFixed(3)} – {(s.endMs / 1000).toFixed(3)} 秒
                        </div>
                        {kind === "prompts" ? (
                            <>
                                {previous[s.id] && <div className="narration-muted">原稿 · {previous[s.id]}</div>}
                                <div>新稿 · {s.videoPrompt}</div>
                            </>
                        ) : (
                            (s.frames?.length ? s.frames : [s]).map((f) => (
                                <div key={f.id}>
                                    <div className="narration-muted">
                                        {f.cueIds?.join("、")} · {f.imagePrompt}
                                    </div>
                                    {f.action}
                                    {"movement" in f && f.movement ? " · " + f.movement : ""}
                                </div>
                            ))
                        )}
                    </div>
                ))}
            </div>
        </div>
    );
}

type ModalProps = Context & { initial?: api.NarrationPromptExport; onClose: () => void };
export function NarrationExchangeModal({ episode, kind, disabled, initial, onClose }: ModalProps) {
    const user = useUserStore((s) => s.user?.id);
    const client = useQueryClient();
    const { message } = App.useApp();
    const [showPrompt, setShowPrompt] = useState(!!initial);
    const [selected, setSelected] = useState(initial?.id);
    const [text, setText] = useState("");
    const [preview, setPreview] = useState<api.NarrationImportPreview>();
    const [error, setError] = useState("");
    const [correctable, setCorrectable] = useState(false);
    const [busy, setBusy] = useState(false);
    const fileInput = useRef<HTMLInputElement>(null);
    const step = stepNames[kind];
    const id = episode.id;
    const history = useQuery({ queryKey: ["narration", user, "prompt-exports", id, kind], queryFn: ({ signal }) => api.listNarrationExports(id, kind, signal), enabled: !showPrompt, refetchOnWindowFocus: false, retry: false, gcTime: 0 });
    const rows = history.data ?? [];
    const record = selected ? (rows.find((r) => r.id === selected) ?? (initial?.id === selected ? initial : undefined)) : (rows.find((r) => !r.appliedAt && !r.stale) ?? rows[0]);
    const original = useQuery({
        queryKey: ["narration", user, "prompt-export", id, record?.id],
        queryFn: ({ signal }) => api.getNarrationExport(id, record!.id, signal),
        enabled: showPrompt && !!record && record.id !== initial?.id,
        retry: false,
        gcTime: 0,
    });
    const prompt = record?.id === initial?.id ? initial?.prompt : original.data?.prompt;
    const title = episode.title || episode.fileName || "当前分集";
    const canImport = record && !record.appliedAt && !record.stale && !disabled && !busy && text.trim();
    function reset() {
        setError("");
        setCorrectable(false);
        setPreview(undefined);
    }
    async function copyText(value: string) {
        try {
            if (navigator.clipboard?.writeText) await navigator.clipboard.writeText(value);
            else if (!copy(value)) throw new Error();
            void message.success("已复制");
        } catch {
            void message.error("复制失败，请手动选择并复制");
        }
    }
    async function read(file: File) {
        reset();
        setBusy(true);
        try {
            if (file.size > 2 * 1024 * 1024 || !/[.](json|txt|md)$/i.test(file.name)) throw new Error("请选择不超过 2 MB 的 JSON、TXT 或 MD 文件");
            setText(new TextDecoder("utf-8", { fatal: true }).decode(await file.arrayBuffer()));
        } catch (err) {
            setError(err instanceof TypeError ? "请使用 UTF-8 编码的文件" : err instanceof Error ? err.message : "读取失败");
        } finally {
            setBusy(false);
        }
    }
    async function submit() {
        if (!canImport || !record) return;
        setBusy(true);
        setError("");
        setCorrectable(false);
        try {
            if (!preview) {
                const result = await api.previewNarrationImport(id, record.id, text);
                setSelected(record.id);
                setPreview(result);
            } else {
                await api.applyNarrationImport(id, record.id, text, preview.previewHash);
                void client.invalidateQueries({ queryKey: ["narration", user] });
                void message.success(step + "结果已导入");
                onClose();
            }
        } catch (err) {
            setError(err instanceof Error ? err.message : "操作失败");
            setCorrectable(!preview && err instanceof ApiError && err.status === 400);
            setPreview(undefined);
        } finally {
            setBusy(false);
        }
    }
    const promptFooter = (
        <div className="flex flex-wrap justify-end gap-2">
            <Button disabled={!prompt} icon={<Download size={15} />} onClick={() => downloadNarrationFile(new Blob([prompt!], { type: "text/plain;charset=utf-8" }), `${title.replace(/[\\/:*?"<>|]/g, "_")}_${step}_提示词.txt`)}>
                下载 TXT
            </Button>
            <Button onClick={() => setShowPrompt(false)}>导入结果</Button>
            <Button type="primary" disabled={!prompt} icon={<Copy size={15} />} onClick={() => void copyText(prompt!)}>
                复制提示词
            </Button>
        </div>
    );
    return (
        <AppModal
            open
            centered
            width={760}
            title={`${showPrompt ? "导出提示词" : preview ? "确认导入" : "导入结果"} · ${step}`}
            onCancel={() => !busy && onClose()}
            mask={{ closable: false }}
            closable={!busy}
            footer={
                showPrompt ? (
                    promptFooter
                ) : (
                    <div className="flex justify-end gap-2">
                        <Button disabled={busy} onClick={() => (preview ? reset() : onClose())}>
                            {preview ? "返回修改" : "取消"}
                        </Button>
                        <Button type="primary" loading={busy} disabled={!canImport} onClick={() => void submit()}>
                            {preview ? "确认导入" : "解析并预览"}
                        </Button>
                    </div>
                )
            }
        >
            <div className="narration-fields max-h-[65vh] overflow-y-auto p-1" key={showPrompt ? "prompt" : preview ? "preview" : "edit"}>
                <div className="narration-muted break-all">
                    {title} · {(episode.durationMs / 1000).toFixed(2)} 秒{record?.targetIds?.length ? ` · 已选 ${record.targetIds.length} 段` : ""}
                </div>
                {showPrompt ? (
                    <>
                        {prompt ? (
                            <>
                                <div>共 {Array.from(prompt).length.toLocaleString()} 字符。提示词可能包含字幕、资产设定和技能正文，请确认可提供给第三方平台。</div>
                                <Input.TextArea aria-label="完整提示词" rows={14} readOnly value={prompt} />
                            </>
                        ) : original.error ? (
                            <Alert type="error" title={original.error.message} />
                        ) : (
                            <Spin />
                        )}
                    </>
                ) : preview ? (
                    <ResultPreview kind={kind} value={preview} />
                ) : history.isLoading ? (
                    <Spin />
                ) : history.error ? (
                    <Alert type="error" title={history.error.message} action={<Button onClick={() => void history.refetch()}>重试</Button>} />
                ) : !record ? (
                    <Alert type="info" title="本集还没有该步骤的导出记录，请先导出提示词。" />
                ) : (
                    <>
                        <div className="flex items-center gap-2">
                            <Select
                                aria-label="导出记录"
                                className="min-w-0 flex-1"
                                value={record.id}
                                disabled={busy}
                                onChange={(v) => {
                                    setSelected(v);
                                    reset();
                                }}
                                options={rows.map((r) => ({ value: r.id, label: `${formatJobTime(r.createdAt)} · 第 ${r.revision} 版${r.targetIds ? ` · ${r.targetIds.length} 段` : ""} · ${r.appliedAt ? "已导入" : r.stale ? "已失效" : "待导入"}` }))}
                            />
                            <Button
                                disabled={busy}
                                onClick={() => {
                                    setSelected(record.id);
                                    setShowPrompt(true);
                                }}
                            >
                                查看提示词
                            </Button>
                        </div>
                        {record.targetIds && (
                            <details className="break-all">
                                <summary>查看目标段{record.includeProtected ? "（含受保护正文）" : ""}</summary>
                                {record.targetIds.join("、")}
                                {record.instruction && <div>{record.instruction}</div>}
                            </details>
                        )}
                        {record.appliedAt || record.stale ? (
                            <Alert type="warning" title={record.appliedAt ? "该记录已导入，请选择其他记录。" : "本集已更新，请重新导出提示词。"} />
                        ) : (
                            <>
                                <div className="flex flex-wrap items-center justify-between gap-2">
                                    <span>粘贴完整回复，或选择 JSON、TXT、MD 文件（最多 2 MB）</span>
                                    <input
                                        type="file"
                                        hidden
                                        ref={fileInput}
                                        accept=".json,.txt,.md"
                                        onChange={(e) => {
                                            const file = e.target.files?.[0];
                                            e.target.value = "";
                                            if (file) void read(file);
                                        }}
                                    />
                                    <Button disabled={busy} icon={<Upload size={15} />} onClick={() => fileInput.current?.click()}>
                                        选择文件
                                    </Button>
                                </div>
                                <Input.TextArea
                                    aria-label="模型返回结果"
                                    placeholder="在这里粘贴第三方模型返回的完整内容，支持 Markdown 代码块"
                                    rows={10}
                                    value={text}
                                    disabled={busy}
                                    onChange={(e) => {
                                        setText(e.target.value);
                                        reset();
                                    }}
                                />
                            </>
                        )}
                    </>
                )}
                {error && (
                    <Alert
                        type="error"
                        showIcon
                        title={error}
                        action={
                            correctable ? (
                                <Button onClick={() => void copyText(`请修正上一次${step}返回的 JSON。校验错误如下。\n${error}\n保留正确内容和原始 ID，按原要求完整返回一个 JSON 对象，不要只返回修改部分或添加解释。`)}>复制修正要求</Button>
                            ) : undefined
                        }
                    />
                )}
            </div>
        </AppModal>
    );
}
