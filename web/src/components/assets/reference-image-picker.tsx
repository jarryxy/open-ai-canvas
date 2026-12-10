import { useMemo } from "react";
import { AssetLibraryPickerModal, type AssetLibraryPickerItem } from "@/components/assets/asset-library-picker-modal";
import { useExternalAssetSources } from "@/hooks/use-external-asset-sources";
import { ASSET_CATEGORY_LABELS, normalizeAssetCategory, type AssetCategory } from "@/lib/asset-category";
import { referenceImageDisabledReason, referenceImageResourceId } from "@/services/reference-image";
import { useAssetStore } from "@/stores/use-asset-store";

const CATEGORY_LABELS: Record<string, string> = { all: "全部素材", ...ASSET_CATEGORY_LABELS };

export type ReferenceImagePickerProps = {
    open: boolean;
    character: boolean;
    title: string;
    eyebrow: string;
    confirmLabel: string;
    footerNote: string;
    onClose: () => void;
    onPick: (resourceId: string, name: string, asset?: { assetId: string; category: AssetCategory }) => Promise<unknown>;
};

export function ReferenceImagePicker({ open, character, title, eyebrow, confirmLabel, footerNote, onClose, onPick }: ReferenceImagePickerProps) {
    const assets = useAssetStore((state) => state.assets);
    const externalAssetSources = useExternalAssetSources(open);
    const items = useMemo<AssetLibraryPickerItem[]>(
        () => [
            ...assets
                .filter((asset) => asset.kind === "image" || (character && asset.kind === "entity"))
                .map((asset) => ({
                    id: asset.id,
                    title: asset.title,
                    category: normalizeAssetCategory(asset.category),
                    archived: asset.status === "archived",
                    kindLabel: asset.kind === "entity" ? "角色卡" : "图片",
                    mediaKind: "image" as const,
                    asset,
                    searchText: (asset.tags || []).join(" "),
                    disabledReason: referenceImageDisabledReason(asset, character),
                })),
            ...externalAssetSources.items.map((item) => ({ ...item, disabledReason: item.external?.item.kind === "image" ? item.disabledReason : "只能使用图片" })),
        ],
        [assets, character, externalAssetSources.items],
    );
    return (
        <AssetLibraryPickerModal
            remoteLibrary
            acceptRemoteItems
            allowCharacters={character}
            remoteKind={character ? undefined : "image"}
            remoteItemDisabledReason={(asset) => referenceImageDisabledReason(asset, character)}
            mediaKinds={["image"]}
            multiple={false}
            open={open}
            items={items}
            categoryLabels={{ ...CATEGORY_LABELS, ...externalAssetSources.categoryLabels }}
            folders={externalAssetSources.folders}
            title={title}
            eyebrow={eyebrow}
            confirmLabel={() => confirmLabel}
            emptyDescription={character ? "先在素材库中添加图片或角色卡。" : "先在素材库中添加图片。"}
            footerNote={externalAssetSources.error || footerNote}
            onClose={onClose}
            onConfirm={async (ids, pickedItems) => {
                const pool = new Map([...items, ...(pickedItems || [])].map((item) => [item.id, item]));
                const item = ids[0] ? pool.get(ids[0]) : undefined;
                if (!item) throw new Error("请选择一张图片");
                const linkedAsset = item.remoteAssetId && item.asset?.kind === "image" ? { assetId: item.remoteAssetId, category: normalizeAssetCategory(item.category) } : undefined;
                await onPick(await referenceImageResourceId(item), item.title, linkedAsset);
                onClose();
            }}
        />
    );
}
