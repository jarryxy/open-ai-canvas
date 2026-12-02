import { afterEach, expect, test } from "bun:test";
import { renderEffect, type FaceParams } from "../src/lib/canvas/face-effects";

const previous = globalThis.document;
afterEach(() => {
    globalThis.document = previous;
});
const params: FaceParams = { intensity: 40, thickness: 4, label: "测试", color: "#fff", puzzle: "grid", scale: 112 };
const regions = [
    { id: 1, x: 20, y: 30, width: 40, height: 60 },
    { id: 2, x: 100, y: 50, width: 40, height: 60 },
];
type Operation = { mode: string; rect?: number[]; ellipse?: number[] };
function setup() {
    const logs = new Map<HTMLCanvasElement, Operation[]>();
    globalThis.document = {
        createElement: () => {
            const operations: Operation[] = [];
            let shape: number[] | undefined;
            const context = {
                globalCompositeOperation: "source-over",
                drawImage() {},
                save() {},
                restore() {},
                beginPath() {},
                clip() {},
                ellipse(...args: number[]) {
                    shape = args;
                },
                fill() {
                    operations.push({ mode: this.globalCompositeOperation, ellipse: shape });
                },
                fillRect(...args: number[]) {
                    operations.push({ mode: this.globalCompositeOperation, rect: args });
                },
            };
            const canvas = { width: 0, height: 0, getContext: () => context } as unknown as HTMLCanvasElement;
            logs.set(canvas, operations);
            return canvas;
        },
    } as unknown as Document;
    return logs;
}
for (const [mode, count] of [
    ["grid", 4],
    ["strip", 3],
    ["six", 6],
    ["venetian", 2],
] as const) {
    test("puzzle " + mode + " keeps original dimensions and complementary regions for multiple faces", async () => {
        const logs = setup();
        const image = { width: 200, height: 150 } as HTMLImageElement;
        const results = await renderEffect(image, regions, "puzzle", { ...params, puzzle: mode });
        expect(results).toHaveLength(count);
        for (const result of results) {
            expect([result.canvas.width, result.canvas.height]).toEqual([200, 150]);
            for (const op of logs.get(result.canvas)!) {
                expect(op.mode).toBe("destination-out");
                const [x, y, w, h] = op.rect!;
                expect(regions.some((r) => x >= r.x && y >= r.y && x + w <= r.x + r.width + 0.26 && y + h <= r.y + r.height + 0.26)).toBe(true);
            }
        }
        // A point within each partition survives exactly one output.
        for (const region of regions)
            for (let row = 0; row < 20; row++)
                for (let col = 0; col < 2; col++) {
                    const x = region.x + (region.width * (col + 0.5)) / 2;
                    const y = region.y + (region.height * (row + 0.5)) / 20;
                    const surviving = results.filter((r) => !logs.get(r.canvas)!.some(({ rect }) => rect && x >= rect[0] && x < rect[0] + rect[2] && y >= rect[1] && y < rect[1] + rect[3]));
                    expect(surviving).toHaveLength(1);
                }
    });
}
test("separation yields two full-size canvases and removes each face ellipse only from body", async () => {
    const logs = setup();
    const results = await renderEffect({ width: 200, height: 150 } as HTMLImageElement, regions, "separate", params);
    expect(results.map((r) => r.name)).toEqual(["面部", "身体"]);
    expect(results.map((r) => [r.canvas.width, r.canvas.height])).toEqual([
        [200, 150],
        [200, 150],
    ]);
    expect(logs.get(results[0].canvas)).toEqual([]);
    const erased = logs.get(results[1].canvas)!;
    expect(erased).toHaveLength(2);
    expect(erased.map((o) => o.mode)).toEqual(["destination-out", "destination-out"]);
    expect(erased[0].ellipse?.slice(0, 4)).toEqual([40, 60, 20, 30]);
});
test("landscape requires an overlay instead of returning a false successful result", async () => {
    setup();
    await expect(renderEffect({ width: 200, height: 150 } as HTMLImageElement, [], "landscape", params)).rejects.toThrow("风景叠层");
});
