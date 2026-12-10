import { ReferenceImagePicker, type ReferenceImagePickerProps } from "@/components/assets/reference-image-picker";
import type { DramaCast } from "@/services/api/drama";
import { CAST_KIND_LABEL } from "../drama-shared";

export function CastLibraryPicker({ open, cast, onClose, onPick, segment = false }: { open: boolean; cast: Pick<DramaCast, "kind" | "name">; onClose: () => void; onPick: ReferenceImagePickerProps["onPick"]; segment?: boolean }) {
    return (
        <ReferenceImagePicker
            open={open}
            character={cast.kind === "character"}
            title={segment ? "添加本段参考图" : `选择「${cast.name}」的${CAST_KIND_LABEL[cast.kind]}参考图`}
            eyebrow="短剧设定"
            confirmLabel={segment ? "添加到本段参考" : "用作参考图并锁定"}
            footerNote={segment ? "添加图片仅影响当前剧情段，移除参考不会删除原素材" : "选中的图片会替换当前参考图并锁定，之后不会被重新生成覆盖"}
            onClose={onClose}
            onPick={onPick}
        />
    );
}
