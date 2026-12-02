import { referencePickStatuses } from "@/lib/canvas/reference-pick";
import { useRef, useState } from "react";
import type { Dispatch, RefObject, SetStateAction } from "react";
import { nanoid } from "nanoid";
import { AssetPickerModal, type InsertAssetPayload } from "@/components/canvas/asset-picker-modal";
import { bindingForNode, type ReferenceBinding } from "@/lib/canvas/generation-contract";
import { applyReferenceShelfSelection, type ReferenceShelfRequest as Request } from "@/lib/canvas/reference-shelf";
import { type CanvasResourceReference } from "@/lib/canvas/canvas-resource-references";
import { importResourceFromUrl, uploadResourceFile } from "@/services/api/resources";
import type { CanvasConnection, CanvasNodeData } from "@/types/canvas";

import type { ReferencePickSource } from "@/lib/canvas/reference-drag";

export function useReferenceShelfActions({
    nodesRef,
    connectionsRef,
    setNodes,
    setConnections,
    reportError,
}: {
    nodesRef: RefObject<CanvasNodeData[]>;
    connectionsRef: RefObject<CanvasConnection[]>;
    setNodes: Dispatch<SetStateAction<CanvasNodeData[]>>;
    setConnections: Dispatch<SetStateAction<CanvasConnection[]>>;
    reportError: (message: string) => void;
}) {
    const [picker, setPicker] = useState<Request | null>(null);
    const [canvasPick, setCanvasPick] = useState<Request | null>(null);
    const inputRef = useRef<HTMLInputElement>(null);
    const uploadRequest = useRef<Request | null>(null);
    const commit = (request: Request, additions: ReferenceBinding[]) => {
        const next = applyReferenceShelfSelection(nodesRef.current, connectionsRef.current, request, additions);
        nodesRef.current = next.nodes;
        connectionsRef.current = next.connections;
        setNodes(next.nodes);
        setConnections(next.connections);
    };
    const fail = (error: unknown) => reportError(error instanceof Error ? error.message : "参考图片操作失败");
    const request = (targetId: string, source: ReferencePickSource, old?: CanvasResourceReference) => {
        const value = { targetId, old };
        if (source === "asset") setPicker(value);
        else if (source === "canvas") setCanvasPick(value);
        else {
            uploadRequest.current = value;
            if (inputRef.current) {
                inputRef.current.multiple = !old;
                inputRef.current.click();
            }
        }
    };
    const finishCanvasPick = () => setCanvasPick(null);
    const selectCanvasNode = (id: string) => {
        if (!canvasPick) return;
        const status = referencePickStatuses(nodesRef.current, connectionsRef.current, canvasPick).get(id);
        const node = nodesRef.current.find((item) => item.id === id);
        if (!status?.selectable || !node) return;
        try {
            commit(canvasPick, [bindingForNode(node, 0)!]);
            if (canvasPick.old) finishCanvasPick();
        } catch (error) {
            fail(error);
        }
    };
    const insertAssets = async (payloads: InsertAssetPayload[]) => {
        if (!picker) return;
        const additions: ReferenceBinding[] = [];
        for (const payload of payloads) {
            if (payload.kind !== "image") throw new Error("请选择图片素材");
            const resourceId = payload.storageKey?.startsWith("resource:")
                ? payload.storageKey.slice(9)
                : (
                      await (async () => {
                          const url = payload.url || payload.dataUrl;
                          if (url.startsWith("data:") || url.startsWith("blob:")) {
                              const response = await fetch(url);
                              if (!response.ok) throw new Error("读取素材失败");
                              return uploadResourceFile(await response.blob(), "image", { fileName: payload.title });
                          }
                          return importResourceFromUrl(url, "image");
                      })()
                  ).id;
            additions.push({ id: nanoid(), resourceId, mediaType: "image", role: "reference", resolution: "snapshot", order: additions.length });
        }
        commit(picker, additions);
    };
    return {
        request,
        canvasPick,
        finishCanvasPick,
        selectCanvasNode,
        content: (
            <>
                <input
                    ref={inputRef}
                    type="file"
                    accept="image/*"
                    hidden
                    onChange={async (event) => {
                        const files = Array.from(event.target.files || []);
                        event.target.value = "";
                        const pending = uploadRequest.current;
                        if (!pending || !files.length) return;
                        try {
                            const additions: ReferenceBinding[] = [];
                            for (const file of files) {
                                const resource = await uploadResourceFile(file, "image", { fileName: file.name });
                                additions.push({ id: nanoid(), resourceId: resource.id, mediaType: "image", role: "reference", resolution: "snapshot", order: additions.length });
                            }
                            commit(pending, additions);
                        } catch (error) {
                            fail(error);
                        }
                    }}
                />
                <AssetPickerModal
                    open={Boolean(picker)}
                    mediaKinds={["image"]}
                    multiple={!picker?.old}
                    onClose={() => setPicker(null)}
                    onInsert={async (payloads) => {
                        try {
                            await insertAssets(payloads);
                        } catch (error) {
                            fail(error);
                            throw error;
                        }
                    }}
                />
            </>
        ),
    };
}
