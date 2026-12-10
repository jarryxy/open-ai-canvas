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
                <BatchSettingsRow label="自动重试" hint="前两次分别等待 5、15 秒，之后每次等待 30 秒。次数用尽后，失败项进入待处理。">
                    <Select aria-label="自动重试次数" value={settings.mediaRetries ?? 3} options={[1, 2, 3, 4, 5].map((v) => ({ value: v, label: `${v} 次` }))} onChange={(mediaRetries) => patch({ mediaRetries })} />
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
