import { useState } from "react";
import { App, InputNumber, Select, Switch } from "antd";
import { useMutation } from "@tanstack/react-query";
import { BatchSettingsDialog, BatchSettingsRow, BatchSettingsSection } from "@/components/production/batch-settings-dialog";
import { updateDramaSettings, type DramaProductionView } from "@/services/api/drama";

export function BatchSettings({ projectId, production, onClose, onChanged, onAdvanced }: { projectId: string; production: DramaProductionView; onClose: () => void; onChanged: () => void; onAdvanced: () => void }) {
    const { message } = App.useApp();
    const [source] = useState(production);
    const [settings, setSettings] = useState(source.settings);
    const save = useMutation({
        mutationFn: () => updateDramaSettings(projectId, { expectedRevision: source.revision, settings }),
        onSuccess: () => {
            onChanged();
            onClose();
            message.success("批产设置已保存");
        },
        onError: (err) => message.error(err.message),
    });
    const patch = (changes: Partial<typeof settings>) => setSettings((current) => ({ ...current, ...changes }));
    return (
        <BatchSettingsDialog pending={save.isPending} onClose={onClose} onAdvanced={onAdvanced} onSave={() => save.mutate()}>
            <BatchSettingsSection title="参考图与视频">
                <BatchSettingsRow label="自动重试" hint="文本、图片和视频遇到限流或临时波动时自动退避重试，次数用尽后进入待处理。">
                    <Select aria-label="自动重试次数" value={settings.mediaRetries ?? 3} options={[1, 2, 3, 4, 5].map((v) => ({ value: v, label: `${v} 次` }))} onChange={(mediaRetries) => patch({ mediaRetries })} />
                </BatchSettingsRow>
                <BatchSettingsRow label="模型异常自动切备用" hint="主模型连续波动或画幅不符时，自动切至同能力健康备用模型继续制作。">
                    <Switch aria-label="模型异常自动切备用" checked={!!settings.autoFallbackModel} onChange={(autoFallbackModel) => patch({ autoFallbackModel })} />
                </BatchSettingsRow>
                <BatchSettingsRow label="安全拦截自动合规润色" hint="画面或视频描述触发模型安全审核时，自动改写为克制影视表达后重试一次。">
                    <Switch aria-label="安全拦截自动合规润色" checked={!!settings.autoSafeRewrite} onChange={(autoSafeRewrite) => patch({ autoSafeRewrite })} />
                </BatchSettingsRow>
                <BatchSettingsRow label="主角定妆防降级锁" hint="主角参考图失败时不静默退回纯文字生视频，避免前后镜头换脸。">
                    <Switch aria-label="主角定妆防降级锁" checked={!!settings.strictCastReferences} onChange={(strictCastReferences) => patch({ strictCastReferences })} />
                </BatchSettingsRow>
                <BatchSettingsRow label="关键帧先行（首帧图 → 视频）" hint="新场景首段先生成高清起幅关键帧锁定构图与人物，再由图生视频驱动动作。">
                    <Switch aria-label="关键帧先行" checked={!!settings.keyframeFirst} onChange={(keyframeFirst) => patch({ keyframeFirst })} />
                </BatchSettingsRow>
                {(
                    [
                        ["imageConcurrency", "参考图并发"],
                        ["videoConcurrency", "视频并发"],
                    ] as const
                ).map(([key, label]) => (
                    <BatchSettingsRow key={key} label={label}>
                        <InputNumber
                            aria-label={label}
                            min={1}
                            max={16}
                            precision={0}
                            value={settings[key] || settings.concurrency}
                            onChange={(v) => {
                                if (v) patch({ [key]: v });
                            }}
                        />
                    </BatchSettingsRow>
                ))}
                <BatchSettingsRow label="每段附图上限" hint="0 表示使用模型上限。续接首帧会占用模型图片名额。">
                    <InputNumber
                        aria-label="每段附图上限"
                        min={0}
                        max={20}
                        precision={0}
                        value={settings.referenceLimit}
                        onChange={(v) => {
                            if (v != null) patch({ referenceLimit: v });
                        }}
                    />
                </BatchSettingsRow>
            </BatchSettingsSection>
            <BatchSettingsSection title="批量操作">
                <BatchSettingsRow label="开工与放行免确认">
                    <Switch aria-label="开工与放行免确认" checked={!settings.confirmBatch} onChange={(v) => patch({ confirmBatch: !v })} />
                </BatchSettingsRow>
                <BatchSettingsRow label="删除分镜免确认">
                    <Switch aria-label="删除分镜免确认" checked={!settings.confirmDelete} onChange={(v) => patch({ confirmDelete: !v })} />
                </BatchSettingsRow>
                <BatchSettingsRow label="新增分集默认直通保真导入">
                    <Switch aria-label="直通保真导入" checked={!!settings.passthrough} onChange={(passthrough) => patch({ passthrough })} />
                </BatchSettingsRow>
            </BatchSettingsSection>
        </BatchSettingsDialog>
    );
}
