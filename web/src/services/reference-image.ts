import type { Asset } from "@/stores/use-asset-store";
import { resourceIdFromStorageKey } from "@/services/api/resources";
import { getImageBlob, uploadImage } from "@/services/image-storage";

export type ReferenceImageSource = { title: string; asset?: Asset; external?: { item: { kind: string; fileUrl?: string } } };

/** 素材里能当设定参考图的：图片；角色设定还可以用角色卡的当前形象。 */
export function referenceImageDisabledReason(asset: Asset, character: boolean) {
    if (asset.kind === "image") return undefined;
    if (asset.kind === "entity" && character) return asset.data.coverStorageKey ? undefined : "这个角色卡还没有形象图";
    return character ? "只能使用图片或角色卡" : "只能使用图片";
}

/**
 * 选中素材对应的服务端图片资源。已在服务端的素材直接复用同一资源；只存在本机的素材先上传，
 * 上传没有真正落到服务端时报错，不把本机缓存当成已保存。
 */
export async function referenceImageResourceId(item: ReferenceImageSource) {
    if (item.external) {
        const url = item.external.item.fileUrl;
        if (item.external.item.kind !== "image" || !url) throw new Error(`“${item.title}”不是可读取的图片`);
        return uploadedResourceId(await uploadImage(url));
    }
    const asset = item.asset;
    if (asset?.kind === "entity") {
        const id = resourceIdFromStorageKey(asset.data.coverStorageKey);
        if (!id) throw new Error(`角色卡“${item.title}”还没有已保存的形象图`);
        return id;
    }
    if (asset?.kind !== "image") throw new Error(`“${item.title}”不是图片`);
    const direct = resourceIdFromStorageKey(asset.data.storageKey);
    if (direct) return direct;
    const blob = asset.data.storageKey ? await getImageBlob(asset.data.storageKey) : null;
    const source = blob || asset.data.dataUrl || asset.coverUrl;
    if (!source) throw new Error(`“${item.title}”的图片文件已不存在`);
    return uploadedResourceId(await uploadImage(source));
}

function uploadedResourceId(uploaded: Awaited<ReturnType<typeof uploadImage>>) {
    const id = resourceIdFromStorageKey(uploaded.storageKey);
    if (uploaded.pendingRemoteUpload || !id) throw new Error(`图片没能上传到服务器${uploaded.remoteUploadError ? `：${uploaded.remoteUploadError}` : ""}，请稍后重试`);
    return id;
}
