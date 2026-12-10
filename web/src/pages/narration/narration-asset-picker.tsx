import { useState } from "react";
import { Button, Checkbox, Select } from "antd";
import { useQuery } from "@tanstack/react-query";
import { AppModal } from "@/components/ui/product/app-modal";
import { ReferenceImagePicker } from "@/components/assets/reference-image-picker";
import { useUserStore } from "@/stores/use-user-store";
import { resourceFileUrl } from "@/services/api/resources";
import { getNarrationAssets, listNarrationProjects, mutateNarrationAsset, mutateNarrationProjectAsset, type NarrationAsset } from "@/services/api/narration";

export function NarrationAssetLibraryPicker({ asset, onClose, onPick }: { asset: NarrationAsset; onClose: () => void; onPick: (resourceId: string) => Promise<void> }) {
    return <ReferenceImagePicker open character={asset.kind === "character"} title={`选择「${asset.name}」的参考图`} eyebrow="文案解说设定" confirmLabel="用作参考图并锁定" footerNote="采用后保留旧版本并锁定参考图。" onClose={onClose} onPick={onPick} />;
}

export function NarrationAssetImport({ projectId, episodeId, onClose, onChanged }: { projectId: string; episodeId: string; onClose: () => void; onChanged: () => Promise<void> }) {
    const userId = useUserStore((s) => s.user?.id);
    const [source, setSource] = useState(projectId);
    const [selected, setSelected] = useState<string[]>([]);
    const [pending, setPending] = useState(false);
    const [error, setError] = useState("");
    const projects = useQuery({ queryKey: ["narration", userId, "asset-source-projects"], queryFn: ({ signal }) => listNarrationProjects(signal) });
    const assets = useQuery({ queryKey: ["narration", userId, "assets", source], queryFn: ({ signal }) => getNarrationAssets(source, signal) });
    return (
        <AppModal
            title="关联已有作品素材"
            open
            onCancel={() => !pending && onClose()}
            confirmLoading={pending}
            okText="关联选中素材"
            okButtonProps={{ disabled: !selected.length || assets.isFetching }}
            onOk={async () => {
                setPending(true);
                setError("");
                const failed: string[] = [];
                const remaining: string[] = [];
                for (const id of selected) {
                    const asset = assets.data?.find((a) => a.id === id);
                    if (!asset) continue;
                    try {
                        const link = { action: "link" as const, asset, sourceProjectId: source, sourceAssetId: id };
                        if (episodeId) await mutateNarrationAsset(projectId, { ...link, episodeId });
                        else await mutateNarrationProjectAsset(projectId, link);
                    } catch (e) {
                        failed.push(`${asset.name}：${e instanceof Error ? e.message : "关联失败"}`);
                        remaining.push(id);
                    }
                }
                try {
                    await onChanged();
                } catch (e) {
                    failed.push(e instanceof Error ? e.message : "刷新失败");
                }
                setSelected(remaining);
                setPending(false);
                if (failed.length) setError(failed.join("\n"));
                else onClose();
            }}
        >
            <div className="narration-fields">
                <Select
                    aria-label="来源作品"
                    disabled={pending}
                    loading={projects.isLoading}
                    value={source}
                    options={projects.data?.map((p) => ({ value: p.id, label: p.id === projectId ? `${p.name}（当前作品）` : p.name }))}
                    onChange={(id) => {
                        setSource(id);
                        setSelected([]);
                    }}
                />
                <div className="narration-assets-import-list">
                    {assets.data?.map((a) => (
                        <Checkbox key={a.id} disabled={pending} checked={selected.includes(a.id)} onChange={(e) => setSelected(e.target.checked ? [...selected, a.id] : selected.filter((id) => id !== a.id))}>
                            {a.resourceId ? <img src={resourceFileUrl(a.resourceId)} alt={a.name} /> : null}
                            {a.name}
                            {a.parentId ? " · 造型" : ""}
                            {!a.parentId && a.kind === "character" ? ` · ${assets.data?.filter((look) => look.parentId === a.id).length || 0} 套造型` : ""}
                        </Checkbox>
                    ))}
                </div>
                {!assets.isLoading && !assets.data?.length ? <p>该作品暂无资产</p> : null}
                {assets.error || projects.error || error ? (
                    <div role="alert" className="narration-assets-error">
                        {error || assets.error?.message || projects.error?.message}
                        <Button
                            onClick={() => {
                                void assets.refetch();
                                void projects.refetch();
                            }}
                        >
                            重新读取
                        </Button>
                    </div>
                ) : null}
                <p className="drama-editor-note">角色会连同造型一起关联。当前作品资产加入本集后可在镜头中选择；其他作品素材复制为独立设定，参考图自动锁定。</p>
            </div>
        </AppModal>
    );
}
