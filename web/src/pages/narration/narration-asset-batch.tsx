import { useEffect, useRef, useState } from "react";
import { App, Button, Checkbox, InputNumber, Popconfirm, Radio, Select, Space, Table } from "antd";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { AppModal } from "@/components/ui/product/app-modal";
import { useUserStore } from "@/stores/use-user-store";
import * as api from "@/services/api/narration";
import { formatDramaCredits } from "@/lib/drama/drama-format";
import { NarrationModelPicker } from "./narration-model-picker";

const labels: Record<string, string> = {
    waiting: "等待派发",
    dispatching: "提交中",
    queued: "排队中",
    running: "生成中",
    saving: "保存中",
    write_failed: "回写失败",
    failed: "失败",
    done: "已完成",
    cancelled: "已取消",
    cancelling: "取消中",
    paused: "已暂停",
};
const terminal = (s: string) => ["done", "failed", "write_failed", "cancelled"].includes(s);
const kinds = [
    { value: "character", label: "角色" },
    { value: "look", label: "造型" },
    { value: "scene", label: "场景" },
    { value: "prop", label: "道具" },
];
const kindOf = (a: api.NarrationAsset) => (a.parentId ? "look" : a.kind);
const toggleIds = (ids: string[], next: string[]) => {
    const result = new Set(ids);
    for (const id of next)
        if (result.has(id)) result.delete(id);
        else result.add(id);
    return [...result];
};

export function useAssetBatch(project: string, enabled: boolean) {
    const user = useUserStore((s) => s.user?.id);
    const client = useQueryClient();
    const { message, modal } = App.useApp();
    const key = ["narration", user, "asset-batch", project];
    const [selecting, setSelecting] = useState(false);
    const [ids, setIds] = useState<string[]>([]);
    const [busy, setBusy] = useState(false);
    const flight = useRef(false);
    const query = useQuery({ queryKey: key, enabled: enabled && !!user, queryFn: ({ signal }) => api.getImageBatch(project, signal), refetchInterval: ({ state }) => (state.data && !state.data.finishedAt ? 2500 : false) });
    const data = query.data;
    const active = !!data && !data.finishedAt;
    const pending = new Map<string, string>();
    if (active) for (const item of data.items) if (!terminal(item.status)) pending.set(item.targetId, labels[item.status]);
    const refresh = () => {
        for (const scope of ["project", "assets"]) void client.invalidateQueries({ queryKey: ["narration", user, scope, project] });
    };
    const previous = useRef<api.ImageBatch | null | undefined>(undefined);
    useEffect(() => {
        const old = previous.current;
        previous.current = data;
        if (!data || !old || old.id !== data.id) return;
        if (!old.finishedAt && data.finishedAt) {
            refresh();
            return;
        }
        const before = new Map(old.items.map((i) => [i.id, i.status]));
        const changed = data.items.filter((i) => terminal(i.status) && before.get(i.id) !== i.status);
        if (!changed.length) return;
        const assetsKey = ["narration", user, "assets", project];
        const original = client.getQueryData<api.NarrationAssetView[]>(assetsKey);
        const byId = new Map(original?.map((a) => [a.id, a]));
        void api
            .getNarrationAssetStates(
                project,
                changed.map((i) => i.targetId),
            )
            .then((rows) => {
                const updates = new Map(rows.map((a) => [a.id, a]));
                client.setQueryData<api.NarrationAssetView[]>(assetsKey, (current) =>
                    current?.map((a) => {
                        const row = updates.get(a.id);
                        return row && a === byId.get(a.id) ? { ...row, usage: a.usage, episodeId: a.episodeId } : a;
                    }),
                );
            })
            .catch(() => void client.invalidateQueries({ queryKey: assetsKey }));
    }, [data]);
    async function run(fn: () => Promise<api.ImageBatch | void>) {
        if (flight.current) return false;
        flight.current = true;
        setBusy(true);
        try {
            const result = await fn();
            if (result) {
                await client.cancelQueries({ queryKey: key });
                client.setQueryData(key, result);
            } else {
                refresh();
                void query.refetch();
            }
            return true;
        } catch (e) {
            void message.error(e instanceof Error ? e.message : "操作失败");
            void query.refetch();
            return false;
        } finally {
            flight.current = false;
            setBusy(false);
        }
    }
    const control = (action: "pause" | "resume" | "cancel", items?: string[], keepLooks = false) => run(() => api.controlImageBatch(project, data!.id, action, items, keepLooks));
    function cancel(items?: string[]) {
        if (!data) return;
        const targets = data.items.filter((i) => i.canCancel && (!items || items.includes(i.id)));
        const parents = new Set(targets.map((i) => i.targetId));
        const looks = items ? data.items.filter((i) => i.status === "waiting" && i.parentId && parents.has(i.parentId) && !items.includes(i.id)) : [];
        let keep = false;
        modal.confirm({
            title: items ? "取消选中的生成任务？" : "取消本批生成？",
            okText: "确认取消",
            cancelText: "返回",
            content: (
                <Space direction="vertical">
                    <span>
                        可尝试取消 {targets.length + looks.length} 项{looks.length > 0 ? "（含关联造型）" : ""}。已提交第三方的任务将继续执行，已生成的参考图会保留。
                    </span>
                    {looks.length > 0 && (
                        <Checkbox
                            onChange={(e) => {
                                keep = e.target.checked;
                            }}
                        >
                            保留关联的 {looks.length} 个待生成造型，使用已有主图。没有主图时将无法生成。
                        </Checkbox>
                    )}
                </Space>
            ),
            onOk: () => control("cancel", items, keep),
        });
    }
    function cancelButton(asset?: api.NarrationAssetView) {
        if (!asset) return null;
        const item = active && data.items.find((i) => i.targetId === asset.id && !terminal(i.status));
        if (item)
            return item.canCancel ? (
                <Button danger disabled={busy} onClick={() => cancel([item.id])}>
                    取消生成
                </Button>
            ) : (
                <span>{labels[item.status]}</span>
            );
        const task = asset.taskId;
        if (!asset.canCancel || !task) return null;
        return (
            <Popconfirm
                title="取消本张参考图生成？"
                description="现有图片会保留。已提交第三方的任务无法取消。"
                onConfirm={() =>
                    run(async () => {
                        await api.cancelNarrationImage(project, asset.id, task);
                    })
                }
            >
                <Button danger disabled={busy}>
                    取消生成
                </Button>
            </Popconfirm>
        );
    }
    return { data, active, pending, busy, run, control, cancel, cancelButton, selecting, setSelecting, ids, setIds, toggle: (id: string) => setIds((old) => toggleIds(old, [id])), user, error: query.error, reload: query.refetch };
}

type Props = { batch: ReturnType<typeof useAssetBatch>; project: api.NarrationProject; assets: api.NarrationAssetView[]; visible: api.NarrationAsset[]; kind: string; episodeId?: string; disabled: boolean };
export function NarrationBatchBar({ batch, project, assets, visible, kind, episodeId, disabled }: Props) {
    const { data, active, selecting, ids, setIds, setSelecting, busy } = batch;
    const [panel, setPanel] = useState<"new" | "detail">();
    const [scope, setScope] = useState("all");
    const [types, setTypes] = useState(kinds.map((k) => k.value));
    const [models, setModels] = useState<api.NarrationSettings["models"]>({});
    const [mode, setMode] = useState<api.ImageBatchInput["mode"]>("missing");
    const [concurrency, setConcurrency] = useState(project.settings.concurrency || 2);
    const [checked, setChecked] = useState<string[]>([]);
    const request = useRef({ hash: "", key: "" });
    const filtered = new Set(scope === "selected" ? ids : visible.map((a) => a.id));
    const targets = panel !== "new" ? [] : assets.filter((a) => types.includes(kindOf(a)) && (scope === "all" || (scope === "kind" ? kindOf(a) === kind : scope === "episode" ? a.usage.some((u) => u.episodeId === episodeId) : filtered.has(a.id))));
    const input = { ids: targets.map((a) => a.id), mode, concurrency, models };
    const preview = useQuery({
        queryKey: ["narration", batch.user, "image-preview", project.id, input],
        enabled: panel === "new" && targets.length > 0 && !active,
        retry: false,
        gcTime: 0,
        queryFn: ({ signal }) => api.previewImageBatch(project.id, input, signal),
    });
    const plan = preview.data;
    const visibleIds = visible.map((a) => a.id);
    function open(failed?: string[]) {
        if (failed) {
            setIds(failed);
            setSelecting(true);
        }
        setScope(failed || selecting ? "selected" : "all");
        setTypes(kinds.map((k) => k.value));
        setMode(failed ? "regenerate" : "missing");
        setModels({});
        setConcurrency(project.settings.concurrency || 2);
        setPanel("new");
    }
    async function submit() {
        if (!plan || !targets.length || !plan.count || busy || active || preview.isFetching) return;
        if (request.current.hash !== plan.hash) request.current = { hash: plan.hash, key: globalThis.crypto.randomUUID() };
        if (await batch.run(() => api.submitImageBatch(project.id, input, request.current.key, plan.hash))) {
            request.current = { hash: "", key: "" };
            setIds([]);
            setSelecting(false);
            setChecked([]);
            setPanel("detail");
        } else void preview.refetch();
    }
    const items = data?.items || [];
    const failed = items.filter((i) => i.status === "failed");
    const cancelIds = items.filter((i) => i.canCancel && checked.includes(i.id)).map((i) => i.id);
    const done = items.filter((i) => terminal(i.status)).length;
    const progress = (
        <span>
            {data ? labels[data.status] : ""} · 已结束 {done}/{items.length} · 成功 {items.filter((i) => i.status === "done").length} · 失败 {failed.length} · 回写失败 {items.filter((i) => i.status === "write_failed").length} · 取消{" "}
            {items.filter((i) => i.status === "cancelled").length}
        </span>
    );
    return (
        <div className="narration-assets-tools">
            <Button type="primary" disabled={disabled || busy || active || !assets.length || (selecting && !ids.length)} onClick={() => open()}>
                {selecting ? "生成已选参考图" : "一键生成参考图"}
            </Button>
            <Button
                disabled={busy || disabled}
                onClick={() => {
                    setSelecting(!selecting);
                    setIds([]);
                }}
            >
                {selecting ? "退出选择" : "批量选择"}
            </Button>
            {selecting && (
                <>
                    <span>已选 {ids.length} 项</span>
                    <Button size="small" onClick={() => setIds([...new Set([...ids, ...visibleIds])])}>
                        全选当前
                    </Button>
                    <Button size="small" onClick={() => setIds(toggleIds(ids, visibleIds))}>
                        反选当前
                    </Button>
                    <Button size="small" onClick={() => setIds([])}>
                        清空
                    </Button>
                </>
            )}
            {batch.error && <Button onClick={() => void batch.reload()}>重试读取批次</Button>}
            {data && (
                <Button
                    type="link"
                    onClick={() => {
                        setPanel("detail");
                        setChecked([]);
                    }}
                >
                    {active ? "本批进度" : "最近批次"} {done}/{items.length} · {labels[data.status]}
                </Button>
            )}
            {active && data && data.status !== "cancelling" && (
                <>
                    <Button disabled={busy} onClick={() => void batch.control(data.status === "paused" ? "resume" : "pause")}>
                        {data.status === "paused" ? "继续派发" : "暂停派发"}
                    </Button>
                    <Button danger disabled={busy} onClick={() => batch.cancel()}>
                        取消本批
                    </Button>
                </>
            )}
            {panel === "new" && (
                <AppModal
                    open
                    title="一键生成参考图"
                    onCancel={() => !busy && setPanel(undefined)}
                    onOk={submit}
                    confirmLoading={busy}
                    okText={plan?.count ? "确认生成 " + plan.count + " 张" : "确认生成"}
                    okButtonProps={{ disabled: disabled || active || !plan?.count || !targets.length || preview.isFetching || !!preview.error }}
                >
                    <div className="narration-fields">
                        <Space wrap>
                            范围
                            <Select
                                className="w-48"
                                aria-label="生成范围"
                                value={scope}
                                onChange={setScope}
                                options={[
                                    { value: "all", label: "整个作品" },
                                    { value: "kind", label: "当前类型" },
                                    { value: "filtered", label: "当前筛选结果" },
                                    { value: "episode", label: "本集引用", disabled: !episodeId },
                                    { value: "selected", label: "已选资产", disabled: !ids.length },
                                ]}
                            />
                        </Space>
                        <Checkbox.Group options={kinds} value={types} onChange={(v) => setTypes(v.map(String))} />
                        <Radio.Group
                            value={mode}
                            aria-label="生成方式"
                            onChange={(e) => setMode(e.target.value)}
                            options={[
                                { label: "仅补缺图", value: "missing" },
                                { label: "仅重试失败", value: "failed" },
                                { label: "重新生成", value: "regenerate" },
                            ]}
                        />
                        <Space wrap>
                            并发数
                            <InputNumber aria-label="并发数" min={1} max={4} precision={0} value={concurrency} onChange={(v) => v && setConcurrency(v)} />
                            受作品总并发限制
                        </Space>
                        {(["character", "scene", "prop"] as const).map((k) => {
                            const key = `${k}Image` as const;
                            if (!targets.some((a) => a.kind === k)) return null;
                            return (
                                <Space key={k}>
                                    {k === "character" ? "角色与造型" : k === "scene" ? "场景" : "道具"}
                                    <NarrationModelPicker size="sm" capability="image" value={models[key] || project.settings.models?.[key] || project.settings.models?.image} onChange={(value) => setModels({ ...models, [key]: value })} />
                                </Space>
                            );
                        })}
                        <p>模型仅对本批生效。按实际提交计费，重新生成会保留旧版本。</p>
                        {!targets.length ? (
                            <p>当前范围没有资产</p>
                        ) : preview.error ? (
                            <p role="alert">{preview.error.message}</p>
                        ) : preview.isFetching ? (
                            <p>正在核对资产与费用…</p>
                        ) : (
                            plan && (
                                <>
                                    <strong>
                                        预计生成 {plan.count} 张 · {plan.known ? "约 " + formatDramaCredits(plan.amount) + " 积分" : "暂无法估价"}
                                    </strong>
                                    {plan.added.length > 0 && (
                                        <p>
                                            含自动补齐的角色主图 {plan.added.length} 张（{plan.added.join("、")}）。造型在主图完成后生成。
                                        </p>
                                    )}
                                    {Object.entries(plan.skipped).map(([reason, count]) => (
                                        <span key={reason}>
                                            跳过 {count} 项 · {reason}
                                        </span>
                                    ))}
                                </>
                            )
                        )}
                    </div>
                </AppModal>
            )}
            {panel === "detail" && data && (
                <AppModal open width={760} title="参考图生成进度" footer={null} onCancel={() => setPanel(undefined)}>
                    <Space direction="vertical" className="w-full">
                        {progress}
                        <Space wrap>
                            {active ? (
                                <>
                                    <Button danger disabled={busy || !cancelIds.length} onClick={() => batch.cancel(cancelIds)}>
                                        取消已选（{cancelIds.length}）
                                    </Button>
                                    <span>暂停只停止新派发，已提交第三方的任务会继续完成。</span>
                                </>
                            ) : (
                                failed.length > 0 && (
                                    <Button disabled={disabled || busy} onClick={() => open(failed.map((i) => i.targetId))}>
                                        重新生成失败项
                                    </Button>
                                )
                            )}
                        </Space>
                        <Table<api.ImageBatchItem>
                            size="small"
                            rowKey="id"
                            dataSource={items}
                            pagination={{ pageSize: 8, showSizeChanger: false }}
                            rowSelection={active ? { selectedRowKeys: checked, onChange: (keys) => setChecked(keys.map(String)), getCheckboxProps: (i) => ({ disabled: !i.canCancel }) } : undefined}
                            columns={[
                                { title: "资产", dataIndex: "name" },
                                {
                                    title: "状态",
                                    render: (_, i) => (
                                        <>
                                            {labels[i.status]}
                                            {i.error && <p>{i.error}</p>}
                                        </>
                                    ),
                                },
                                {
                                    title: "操作",
                                    render: (_, i) =>
                                        i.canCancel ? (
                                            <Button size="small" danger disabled={busy} onClick={() => batch.cancel([i.id])}>
                                                取消生成
                                            </Button>
                                        ) : i.status === "write_failed" && i.taskId ? (
                                            <Button
                                                size="small"
                                                disabled={busy}
                                                onClick={() =>
                                                    void batch.run(async () => {
                                                        await api.applyNarrationTask(i.episodeId, i.taskId!, i.revision);
                                                    })
                                                }
                                            >
                                                重试保存
                                            </Button>
                                        ) : null,
                                },
                            ]}
                        />
                    </Space>
                </AppModal>
            )}
        </div>
    );
}
