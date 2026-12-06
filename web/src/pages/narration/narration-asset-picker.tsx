import { useState } from "react";
import { Button, Checkbox, Select } from "antd";
import { useQuery } from "@tanstack/react-query";
import { AppModal } from "@/components/ui/product/app-modal";
import { AssetLibraryPickerModal, type AssetLibraryPickerItem } from "@/components/assets/asset-library-picker-modal";
import { useAssetStore } from "@/stores/use-asset-store";
import { useUserStore } from "@/stores/use-user-store";
import { useExternalAssetSources } from "@/hooks/use-external-asset-sources";
import { ASSET_CATEGORY_LABELS, normalizeAssetCategory } from "@/lib/asset-category";
import { getImageBlob, uploadImage } from "@/services/image-storage";
import { resourceFileUrl, resourceIdFromStorageKey } from "@/services/api/resources";
import { getNarrationAssets, listNarrationProjects, mutateNarrationAsset, type NarrationAsset } from "@/services/api/narration";

async function imageResource(item: AssetLibraryPickerItem) {
    const asset = item.asset;
    const key = asset?.kind === "entity" ? asset.data.coverStorageKey : asset?.kind === "image" ? asset.data.storageKey : undefined;
    const direct = resourceIdFromStorageKey(key);
    if (direct) return direct;
    const source = item.external?.item.fileUrl || (asset?.kind === "image" ? (asset.data.storageKey ? await getImageBlob(asset.data.storageKey) : null) || asset.data.dataUrl || asset.coverUrl : undefined);
    if (!source) throw new Error("该素材没有可读取的图片");
    const uploaded = await uploadImage(source);
    const id = resourceIdFromStorageKey(uploaded.storageKey);
    if (!id || uploaded.pendingRemoteUpload) throw new Error("图片未保存到服务器，请重试");
    return id;
}
export function NarrationAssetLibraryPicker({ asset, onClose, onPick }: { asset: NarrationAsset; onClose: () => void; onPick: (resourceId: string) => Promise<void> }) {
    const local = useAssetStore((s) => s.assets);
    const external = useExternalAssetSources(true);
    const character = asset.kind === "character";
    const items: AssetLibraryPickerItem[] = [
        ...local
            .filter((a) => a.kind === "image" || (character && a.kind === "entity"))
            .map((a) => ({ id: a.id, title: a.title, category: normalizeAssetCategory(a.category), asset: a, mediaKind: "image" as const, kindLabel: a.kind === "entity" ? "角色卡" : "图片" })),
        ...external.items.filter((a) => a.external?.item.kind === "image"),
    ];
    return (
        <AssetLibraryPickerModal
            open
            remoteLibrary
            acceptRemoteItems
            allowCharacters={character}
            remoteKind={character ? undefined : "image"}
            mediaKinds={["image"]}
            multiple={false}
            items={items}
            categoryLabels={{ all: "全部素材", ...ASSET_CATEGORY_LABELS, ...external.categoryLabels }}
            folders={external.folders}
            title={`选择「${asset.name}」的参考图`}
            eyebrow="文案解说设定"
            confirmLabel={() => "用作参考图并锁定"}
            footerNote={external.error || "采用后保留旧版本并锁定参考图。"}
            emptyDescription="先在素材库添加图片或角色卡。"
            remoteItemDisabledReason={(a) => (a.kind === "image" || (character && a.kind === "entity" && a.data.coverStorageKey) ? undefined : "请选择图片或有形象图的角色卡")}
            onClose={onClose}
            onConfirm={async (ids, picked) => {
                const item = [...items, ...(picked || [])].find((v) => v.id === ids[0]);
                if (!item) throw new Error("请选择图片");
                await onPick(await imageResource(item));
                onClose();
            }}
        />
    );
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
                        await mutateNarrationAsset(projectId, { action: "link", episodeId, asset, sourceProjectId: source, sourceAssetId: id });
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
