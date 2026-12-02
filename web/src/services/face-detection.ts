import type { FaceRegion } from "@/lib/canvas/face-effects";

let model: Promise<typeof import("face-api.js")> | undefined;
export async function detectFaceRegions(image: HTMLImageElement): Promise<FaceRegion[]> {
    model ??= import("face-api.js")
        .then(async (api) => {
            await api.nets.ssdMobilenetv1.loadFromUri(`${import.meta.env.BASE_URL}models/face-tools`);
            return api;
        })
        .catch((error) => {
            model = undefined;
            throw error;
        });
    const api = await model;
    const faces = await api.detectAllFaces(image, new api.SsdMobilenetv1Options({ minConfidence: 0.5 }));
    return faces.slice(0, 10).map(({ box }, id) => {
        const x = Math.max(0, box.x - box.width * 0.1);
        const y = Math.max(0, box.y - box.height * 0.1);
        return { id: id + 1, x: Math.round(x), y: Math.round(y), width: Math.round(Math.min(box.width * 1.2, image.width - x)), height: Math.round(Math.min(box.height * 1.2, image.height - y)) };
    });
}
