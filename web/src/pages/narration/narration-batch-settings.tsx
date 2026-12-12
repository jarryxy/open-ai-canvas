import { useState } from "react";
import { App, Button, InputNumber, Select } from "antd";
import { BatchSettingsDialog, BatchSettingsRow, BatchSettingsSection } from "@/components/production/batch-settings-dialog";
import { updateNarrationSettings, type NarrationProject, type NarrationSettings } from "@/services/api/narration";
import { NARRATION_CONTINUITY_OPTIONS } from "./narration-workflow-settings";

function batchValues(settings: NarrationSettings) {
    return {
        concurrency: settings.concurrency || 2,
        referenceLimit: settings.referenceLimit ?? 0,
        videoContinuity: settings.videoContinuity || "parallel",
    };
}

export function NarrationBatchSettings({ project, onChanged, onClose, onAdvanced }: { project: NarrationProject; onChanged: () => Promise<unknown>; onClose: () => void; onAdvanced: () => void }) {
    const { message } = App.useApp();
    const [source, setSource] = useState(project);
    const [settings, setSettings] = useState(source.settings);
    const [pending, setPending] = useState(false);
    const values = batchValues(settings);
    const stale = source.revision !== project.revision;
    const dirty = JSON.stringify(values) !== JSON.stringify(batchValues(source.settings));
    const patch = (changes: Partial<typeof values>) => setSettings((current) => ({ ...current, ...changes }));
    async function save() {
        if (pending || !dirty || stale) return;
        setPending(true);
        try {
            await updateNarrationSettings(source.id, { expectedRevision: source.revision, settings });
            await onChanged();
            void message.success("批产设置已保存");
            onClose();
        } catch (error) {
            void message.error(error instanceof Error ? error.message : "批产设置保存失败");
            await onChanged();
        } finally {
            setPending(false);
        }
    }
    return (
        <BatchSettingsDialog pending={pending} saveDisabled={!dirty || stale} onClose={onClose} onAdvanced={onAdvanced} onSave={() => void save()}>
            {stale && (
                <p role="alert">
                    作品设置已更新，草稿已保留。
                    <Button
                        type="link"
                        size="small"
                        disabled={pending}
                        onClick={() => {
                            setSource(project);
                            setSettings(project.settings);
                        }}
                    >
                        载入最新设置
                    </Button>
                </p>
            )}
            <BatchSettingsSection title="参考图与视频">
                <BatchSettingsRow label="同时生成数" hint="文字、参考图和视频共用并发额度。">
                    <InputNumber
                        aria-label="同时生成数"
                        min={1}
                        max={4}
                        precision={0}
                        value={values.concurrency}
                        disabled={pending}
                        onChange={(concurrency) => {
                            if (concurrency != null) patch({ concurrency });
                        }}
                    />
                </BatchSettingsRow>
                <BatchSettingsRow label="每镜头最多参考图" hint="0 表示使用模型上限。续接时优先使用前镜结束帧。">
                    <InputNumber
                        aria-label="每镜头最多参考图"
                        min={0}
                        max={20}
                        precision={0}
                        value={values.referenceLimit}
                        disabled={pending}
                        onChange={(referenceLimit) => {
                            if (referenceLimit != null) patch({ referenceLimit });
                        }}
                    />
                </BatchSettingsRow>
                <BatchSettingsRow label="镜头衔接">
                    <Select aria-label="镜头衔接" className="w-36" options={[...NARRATION_CONTINUITY_OPTIONS]} value={values.videoContinuity} disabled={pending} onChange={(videoContinuity) => patch({ videoContinuity })} />
                </BatchSettingsRow>
            </BatchSettingsSection>
        </BatchSettingsDialog>
    );
}
