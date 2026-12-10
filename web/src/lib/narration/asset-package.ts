import { listZipEntries, readZipEntry, type ZipEntry } from "@/lib/zip-entries";
import type { NarrationAsset, NarrationCue, NarrationDetail, NarrationShot } from "@/services/api/narration";

export const NARRATION_ASSET_PACKAGE_FORMAT = "yingce.narration-asset-package";
const MAX_MANIFEST = 20 << 20;
const MAX_IMAGE = 40 << 20;
const MAX_ENTRIES = 50_000;
const VOICE_TYPES: Record<string, string> = { mp3: "audio/mpeg", wav: "audio/wav", m4a: "audio/mp4", mp4: "audio/mp4", aac: "audio/aac", ogg: "audio/ogg", opus: "audio/ogg", flac: "audio/flac", webm: "audio/webm" };
const IMAGE_TYPES: Record<string, string> = { png: "image/png", jpg: "image/jpeg", jpeg: "image/jpeg", webp: "image/webp" };
type PackageAsset = {
    id?: string;
    parentId?: string;
    category?: string;
    aliases?: string[];
    imageStyle?: string;
    lookName?: string;
    kind: string;
    name: string;
    description?: string;
    imagePrompt?: string;
    voiceInstructions?: string;
    voice?: string;
    image?: string;
};
type PackageShot = { startMs: number; endMs: number; cueIds: string[]; action?: string; imagePrompt?: string; videoPrompt?: string; video?: string };
export type NarrationPackageEpisode = { number: number; title: string; fileName: string; srt: string; cues: NarrationCue[]; assets: PackageAsset[]; shots: PackageShot[]; audio?: string };
export type NarrationAssetManifest = {
    format: string;
    version: number;
    project: { name: string; aspectRatio: string };
    includes: { media: boolean; prompts: boolean };
    episodes: NarrationPackageEpisode[];
};
export type NarrationAssetPackage = { file: Blob; manifest: NarrationAssetManifest; entry: (path: string) => ZipEntry | undefined };
export type NarrationImportOptions = { images: boolean; voices?: boolean; descriptions: boolean; prompts: boolean };
export type NarrationAssetImportOperation = {
    number: number;
    detail: NarrationDetail;
    assets: NarrationAsset[];
    shots: NarrationShot[];
    voices: Array<{ assetId: string; entry: ZipEntry; mime: string; fileName: string }>;
    images: Array<{ assetId: string; entry: ZipEntry; mime: string; fileName: string }>;
    labels: string[];
};
export type NarrationAssetImportPlan = { operations: NarrationAssetImportOperation[]; skipped: string[] };

function isObject(value: unknown): value is Record<string, unknown> {
    return !!value && typeof value === "object" && !Array.isArray(value);
}
function isText(value: unknown, max = 60_000): value is string {
    return typeof value === "string" && (max < 1000 ? Array.from(value).length : value.length) <= max;
}
function optionalText(value: unknown) {
    return value === undefined || isText(value);
}
function time(value: unknown): value is number {
    return Number.isSafeInteger(value) && Number(value) >= 0;
}
function safePath(value: unknown): value is string {
    return isText(value, 1500) && !!value && !value.startsWith("/") && !/[\\\u0000-\u001f:]/u.test(value) && value.split("/").every((part) => part && part !== "." && part !== "..");
}

export function parseNarrationAssetManifest(value: unknown): NarrationAssetManifest {
    if (!isObject(value) || value.format !== NARRATION_ASSET_PACKAGE_FORMAT || value.version !== 1) throw new Error("请选择当前版本影策导出的文案解说资产包");
    if (!isObject(value.project) || !isText(value.project.name, 160) || !isText(value.project.aspectRatio, 20) || !isObject(value.includes) || typeof value.includes.media !== "boolean" || typeof value.includes.prompts !== "boolean")
        throw new Error("资产清单中的作品信息不完整");
    if (!Array.isArray(value.episodes) || value.episodes.length === 0 || value.episodes.length > 500) throw new Error("资产清单的集列表无效");
    const numbers = new Set<number>();
    for (const episode of value.episodes) {
        if (!isObject(episode) || !Number.isSafeInteger(episode.number) || Number(episode.number) < 1 || numbers.has(Number(episode.number)) || !isText(episode.title, 160) || !isText(episode.fileName, 255) || !safePath(episode.srt))
            throw new Error("资产清单包含无效或重复的集号");
        numbers.add(Number(episode.number));
        if (!Array.isArray(episode.cues) || episode.cues.length === 0 || episode.cues.length > 20_000 || !Array.isArray(episode.assets) || episode.assets.length > 1000 || !Array.isArray(episode.shots) || episode.shots.length > 20_000)
            throw new Error("资产清单的字幕、设定或镜头列表无效");
        const cueIds = new Set<string>();
        for (const cue of episode.cues) {
            if (!isObject(cue) || !isText(cue.id, 80) || !cue.id || cueIds.has(cue.id) || !time(cue.startMs) || !time(cue.endMs) || cue.endMs <= cue.startMs || !isText(cue.text)) throw new Error("资产清单包含无效字幕");
            cueIds.add(cue.id);
        }
        for (const asset of episode.assets) {
            if (
                !isObject(asset) ||
                !["character", "scene", "prop"].includes(String(asset.kind)) ||
                !isText(asset.name, 160) ||
                !asset.name.trim() ||
                !optionalText(asset.description) ||
                !optionalText(asset.voiceInstructions) ||
                (asset.voice !== undefined && (!safePath(asset.voice) || asset.kind !== "character" || !!asset.parentId)) ||
                !optionalText(asset.imagePrompt) ||
                !optionalText(asset.id) ||
                !optionalText(asset.parentId) ||
                !optionalText(asset.category) ||
                !optionalText(asset.imageStyle) ||
                !optionalText(asset.lookName) ||
                (asset.aliases !== undefined && (!Array.isArray(asset.aliases) || asset.aliases.length > 30 || asset.aliases.some((v) => !isText(v, 120)))) ||
                (asset.image !== undefined && !safePath(asset.image))
            )
                throw new Error("资产清单包含无效设定");
        }
        for (const shot of episode.shots) {
            if (
                !isObject(shot) ||
                !time(shot.startMs) ||
                !time(shot.endMs) ||
                shot.endMs <= shot.startMs ||
                !Array.isArray(shot.cueIds) ||
                !shot.cueIds.length ||
                shot.cueIds.some((id) => typeof id !== "string" || !cueIds.has(id)) ||
                !optionalText(shot.action) ||
                !optionalText(shot.imagePrompt) ||
                !optionalText(shot.videoPrompt) ||
                (shot.video !== undefined && !safePath(shot.video))
            )
                throw new Error("资产清单包含无效镜头");
        }
        if (episode.audio !== undefined && !safePath(episode.audio)) throw new Error("资产清单包含无效配音路径");
    }
    return value as NarrationAssetManifest;
}

// Bound central-directory allocation before the shared ZIP reader reads it.
async function checkDirectorySize(file: Blob) {
    if (file.size < 22 || file.size > 8 * 1024 ** 3) throw new Error("请选择不超过 8 GB 的有效 ZIP 资产包");
    const tail = new DataView(await file.slice(Math.max(0, file.size - 65_557)).arrayBuffer());
    let offset = tail.byteLength - 22;
    for (; offset >= 0; offset--) if (tail.getUint32(offset, true) === 0x06054b50) break;
    if (offset < 0) throw new Error("ZIP 文件不完整");
    if (offset + 22 + tail.getUint16(offset + 20, true) !== tail.byteLength) throw new Error("ZIP 尾部校验失败，请重新打包");
    let count = tail.getUint16(offset + 10, true);
    let size = tail.getUint32(offset + 12, true);
    if (count === 0xffff || size === 0xffffffff || tail.getUint32(offset + 16, true) === 0xffffffff) {
        if (offset < 20 || tail.getUint32(offset - 20, true) !== 0x07064b50) throw new Error("ZIP64 目录无效");
        const position = Number(tail.getBigUint64(offset - 12, true));
        if (!Number.isSafeInteger(position) || position < 0 || position + 56 > file.size) throw new Error("ZIP64 目录越界");
        const record = new DataView(await file.slice(position, position + 56).arrayBuffer());
        if (record.getUint32(0, true) !== 0x06064b50) throw new Error("ZIP64 目录无效");
        count = Number(record.getBigUint64(32, true));
        size = Number(record.getBigUint64(40, true));
    }
    if (count > MAX_ENTRIES || size > 32 << 20) throw new Error("资产包的文件目录过大，请分集导出后再导入");
}

export async function openNarrationAssetPackage(file: Blob): Promise<NarrationAssetPackage> {
    await checkDirectorySize(file);
    const entries = await listZipEntries(file);
    if (entries.length > MAX_ENTRIES) throw new Error("资产包文件数量过多");
    const byName = new Map<string, ZipEntry>();
    for (const entry of entries) {
        if (!safePath(entry.name) || byName.has(entry.name) || entry.size < 0 || entry.compressedSize < 0 || entry.localHeaderOffset < 0 || entry.localHeaderOffset + 30 + entry.compressedSize > file.size)
            throw new Error("资产包包含重复、越界或不安全的文件路径");
        byName.set(entry.name, entry);
    }
    const manifests = entries.filter((entry) => entry.name === "资产清单.json" || entry.name.endsWith("/资产清单.json"));
    if (manifests.length !== 1) throw new Error("资产包必须包含唯一的「资产清单.json」");
    const manifestEntry = manifests[0];
    if (manifestEntry.size > MAX_MANIFEST || manifestEntry.compressedSize > MAX_MANIFEST) throw new Error("资产清单超过 20 MB");
    let json: unknown;
    try {
        json = JSON.parse(await (await readZipEntry(file, manifestEntry)).text());
    } catch {
        throw new Error("资产清单 JSON 无效或压缩包已损坏");
    }
    const manifest = parseNarrationAssetManifest(json);
    const prefix = manifestEntry.name.slice(0, -"资产清单.json".length);
    return {
        file,
        manifest,
        entry: (path) => {
            if (!safePath(path)) return undefined;
            return byName.get(path) || byName.get(prefix + path.split("/").slice(1).join("/"));
        },
    };
}

function assetKey(asset: Pick<NarrationAsset, "kind" | "name" | "parentId">, assets: Array<{ id?: string; name: string; parentId?: string; kind: string }>) {
    const parent = asset.parentId ? assets.find((item) => item.id === asset.parentId && item.kind === "character" && !item.parentId) : undefined;
    return `${asset.kind}\u0000${asset.parentId ? `look\u0000${parent?.name.trim() || asset.parentId}` : "base"}\u0000${asset.name.trim()}`;
}
function countKeys<T>(items: T[], key: (item: T) => string) {
    const counts = new Map<string, number>();
    for (const item of items) counts.set(key(item), (counts.get(key(item)) || 0) + 1);
    return counts;
}
function matchingTimeline(source: NarrationPackageEpisode, target: NarrationDetail) {
    if (target.needsReview || source.cues.length !== target.cues.length || source.shots.length !== target.shots.length) return false;
    if (source.cues.some((cue, i) => cue.startMs !== target.cues[i].startMs || cue.endMs !== target.cues[i].endMs || cue.text !== target.cues[i].text)) return false;
    const sourceCuePositions = new Map(source.cues.map((cue, i) => [cue.id, i]));
    const targetCuePositions = new Map(target.cues.map((cue, i) => [cue.id, i]));
    return source.shots.every((shot, i) => {
        const current = target.shots[i];
        return shot.startMs === current.startMs && shot.endMs === current.endMs && JSON.stringify(shot.cueIds.map((id) => sourceCuePositions.get(id))) === JSON.stringify(current.cueIds.map((id) => targetCuePositions.get(id)));
    });
}

export function buildNarrationAssetImportPlan(pkg: NarrationAssetPackage, options: NarrationImportOptions, targets: Array<{ number: number; detail: NarrationDetail }>): NarrationAssetImportPlan {
    const operations: NarrationAssetImportOperation[] = [];
    const skipped: string[] = [];
    const shared = new Set<string>();
    const importedVoices = new Set<string>();
    for (const source of pkg.manifest.episodes) {
        const target = targets.find((item) => item.number === source.number)?.detail;
        const label = `第 ${source.number} 集`;
        if (!target) {
            skipped.push(`${label}：当前作品没有这一集`);
            continue;
        }
        if (target.needsReview) {
            skipped.push(`${label}：SRT 更新后的分镜尚未复核，请先完成重新规划`);
            continue;
        }
        const operation: NarrationAssetImportOperation = { number: source.number, detail: target, assets: target.assets.map((asset) => ({ ...asset })), shots: target.shots.map((shot) => ({ ...shot })), images: [], voices: [], labels: [] };
        const sourceNames = countKeys(source.assets, (asset) => assetKey(asset, source.assets));
        const targetNames = countKeys(target.assets, (asset) => assetKey(asset, target.assets));
        for (const asset of source.assets) {
            if (!options.images && !options.descriptions && !options.voices) break;
            if (asset.parentId) {
                const parent = source.assets.find((item) => item.id === asset.parentId && item.kind === "character" && !item.parentId);
                if (
                    !parent ||
                    source.assets.filter((item) => item.kind === "character" && !item.parentId && item.name.trim() === parent.name.trim()).length !== 1 ||
                    target.assets.filter((item) => item.kind === "character" && !item.parentId && item.name.trim() === parent.name.trim()).length !== 1
                ) {
                    skipped.push(`${label} · ${asset.name}：所属角色缺失或有重名，未自动匹配造型`);
                    continue;
                }
            }
            const name = assetKey(asset, source.assets);
            if (sourceNames.get(name) !== 1 || targetNames.get(name) !== 1) {
                skipped.push(`${label} · ${asset.name}：同类型名称缺失或有重复，未自动匹配`);
                continue;
            }
            const destination = operation.assets.find((item) => assetKey(item, operation.assets) === name)!;
            if (options.voices && asset.voice && !importedVoices.has(destination.id)) {
                const entry = pkg.entry(asset.voice);
                const fileName = asset.voice.split("/").pop()!;
                const mime = VOICE_TYPES[fileName.split(".").pop()!.toLowerCase()];
                if (!entry || !mime || !entry.size || entry.size > 20 << 20 || entry.compressedSize > 20 << 20) skipped.push(label + " · " + asset.name + "：声音样本缺失、格式不支持或超过 20 MB");
                else {
                    importedVoices.add(destination.id);
                    operation.voices.push({ assetId: destination.id, entry, mime, fileName });
                    operation.labels.push(asset.name + " · 角色音色");
                }
            }
            if (!options.images && !options.descriptions) continue;
            if (destination.locked) {
                skipped.push(`${label} · ${asset.name}：已锁定，未覆盖设定和参考图`);
                continue;
            }
            if (shared.has(destination.id)) {
                skipped.push(`${label} · ${asset.name}：共享资产已在前面的分集中处理，避免重复覆盖`);
                continue;
            }
            shared.add(destination.id);
            if (options.descriptions && pkg.manifest.includes.prompts) {
                let changed = false;
                for (const key of ["description", "imagePrompt", "category", "imageStyle", "lookName", "voiceInstructions"] as const)
                    if (asset[key] !== undefined && asset[key] !== destination[key]) {
                        destination[key] = asset[key]!;
                        changed = true;
                    }
                if (asset.aliases && JSON.stringify(asset.aliases) !== JSON.stringify(destination.aliases)) {
                    destination.aliases = [...asset.aliases];
                    changed = true;
                }
                if (changed) operation.labels.push(`${asset.name} · 设定资料`);
            }
            if (options.images && asset.image) {
                const entry = pkg.entry(asset.image);
                const fileName = asset.image.split("/").pop()!;
                const mime = IMAGE_TYPES[fileName.split(".").pop()!.toLowerCase()];
                if (!entry || !mime || entry.size > MAX_IMAGE || entry.compressedSize > MAX_IMAGE || entry.size === 0) skipped.push(`${label} · ${asset.name}：参考图缺失、格式不支持或超过 40 MB`);
                else {
                    operation.images.push({ assetId: destination.id, entry, mime, fileName });
                    operation.labels.push(`${asset.name} · 参考图`);
                }
            }
        }
        if (options.prompts && pkg.manifest.includes.prompts) {
            if (!matchingTimeline(source, target)) skipped.push(`${label}：SRT 内容、时间码或镜头对应关系不同，跳过镜头提示词`);
            else
                source.shots.forEach((shot, index) => {
                    let changed = false;
                    for (const key of ["action", "imagePrompt", "videoPrompt"] as const)
                        if (shot[key] !== undefined && shot[key] !== operation.shots[index][key]) {
                            operation.shots[index][key] = shot[key]!;
                            changed = true;
                        }
                    if (changed) operation.labels.push(`镜头 ${index + 1} · 动作与提示词`);
                });
        }
        if (operation.labels.length) operations.push(operation);
    }
    return { operations, skipped };
}
