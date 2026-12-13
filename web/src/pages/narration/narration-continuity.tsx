import { useState } from "react";
import { App, Button, Checkbox } from "antd";
import { AppModal } from "@/components/ui/product/app-modal";
import type { NarrationDetail, NarrationShot, NarrationSpatialState } from "@/services/api/narration";

export const linkLabels = { match: "同场延续构图", reframe: "同场换构图", reset: "时空或事件变化" };
export function spatialDescription(state?: NarrationSpatialState) {
    return [state?.cameraSide, ...(state?.characters || []).map((c) => [c.name, c.position, c.screenPosition, c.facing, c.gaze, c.pose, c.holding].filter(Boolean).join("，"))].filter(Boolean).join("；");
}
export const continuityLabels = { smart: "智能衔接", scene_tail: "同场景续接", reframe: "参考前镜起幅", restart: "重新起幅" } as const;

export function NarrationContinuityBatch({ detail, disabled, save, followsSmart }: { followsSmart: boolean; detail: NarrationDetail; disabled: boolean; save: (shots: NarrationShot[]) => Promise<void> }) {
    const { message } = App.useApp();
    const [selected, setSelected] = useState<Set<string> | null>(null);
    const [saving, setSaving] = useState(false);
    const plan = detail.continuityPlan;
    if (!plan || detail.shots.length < 2) return null;
    const candidates = detail.shots.slice(1).filter((s) => plan[s.id] && s.continuity !== "smart" && (!followsSmart || s.continuity));
    const inherited = candidates.filter((s) => !s.continuity);
    async function apply() {
        if (disabled || saving || !selected?.size) return;
        setSaving(true);
        try {
            await save(detail.shots.map((s) => (selected.has(s.id) ? { ...s, continuity: followsSmart ? undefined : "smart" } : s)));
            void message.success(`已为 ${selected.size} 段启用智能衔接，请核对提示词和参考图号`);
            setSelected(null);
        } catch (error) {
            void message.error(error instanceof Error ? error.message : "衔接设置保存失败");
        } finally {
            setSaving(false);
        }
    }
    return (
        <>
            <Button size="small" disabled={disabled || !candidates.length} onClick={() => setSelected(new Set(inherited.map((s) => s.id)))}>
                重新分析衔接
            </Button>
            <AppModal
                open={!!selected}
                title="重新分析衔接"
                width={700}
                onCancel={() => !saving && setSelected(null)}
                onOk={apply}
                confirmLoading={saving}
                okButtonProps={{ disabled: disabled || !selected?.size }}
                okText={`启用智能衔接（${selected?.size ?? 0}）`}
            >
                <p>按相邻镜头的场景、构图和动作标记判断。首段和已启用智能衔接的段落无需调整。模型能力可能影响实际方式。</p>
                <p>已有选择默认保留。仅修改勾选段的衔接设置，保留正文、视频和时间轴，不调用模型。变更后可能需要核对正文和视频。</p>
                <div className="my-3 flex gap-3">
                    <Button size="small" onClick={() => setSelected(new Set(inherited.map((s) => s.id)))}>
                        仅选跟随作品
                    </Button>
                    <Button size="small" onClick={() => setSelected(new Set(candidates.map((s) => s.id)))}>
                        全选（含已有选择）
                    </Button>
                    <Button size="small" onClick={() => setSelected(new Set())}>
                        清空选择
                    </Button>
                </div>
                <div className="flex max-h-[50vh] flex-col gap-3 overflow-y-auto">
                    {detail.shots.map((shot, i) => {
                        const suggestion = plan[shot.id];
                        if (!candidates.includes(shot) || !suggestion) return null;
                        return (
                            <Checkbox
                                key={shot.id}
                                checked={selected?.has(shot.id) ?? false}
                                onChange={(e) => {
                                    const next = new Set(selected);
                                    if (e.target.checked) next.add(shot.id);
                                    else next.delete(shot.id);
                                    setSelected(next);
                                }}
                            >
                                第 {i + 1} 段 · {shot.continuity ? continuityLabels[shot.continuity] : "跟随作品"} → {continuityLabels[suggestion.mode]}
                                <div className="text-xs">
                                    {suggestion.reason} · {shot.action.slice(0, 48)}
                                </div>
                            </Checkbox>
                        );
                    })}
                </div>
            </AppModal>
        </>
    );
}
