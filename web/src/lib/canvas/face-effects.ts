export type FaceRegion = { id: number; x: number; y: number; width: number; height: number };
export type FaceParams = { intensity: number; thickness: number; label: string; color: string; puzzle: string; scale: number };
export const tools = [
    ["fishnet", "黑网遮罩", "▦"],
    ["scribble", "涂鸦遮脸", "〰"],
    ["blur", "雾化马赛克", "♧"],
    ["cross", "十字划线", "╋"],
    ["landscape", "景色叠映", "▧"],
    ["label", "面部标签", "T"],
    ["separate", "脸身分离", "◐"],
    ["puzzle", "残缺拼图", "▥"],
    ["dots", "光点遮罩", "⠿"],
    ["metal", "金属网格", "⬡"],
    ["horn", "角装饰", "♈"],
];
export function canvas(w: number, h: number) {
    const c = document.createElement("canvas");
    c.width = w;
    c.height = h;
    return c;
}
export function blob(c: HTMLCanvasElement) {
    return new Promise<Blob>((res, rej) => c.toBlob((b) => (b ? res(b) : rej(new Error("导出失败"))), "image/png"));
}
const ellipse = (ctx: CanvasRenderingContext2D, r: FaceRegion) => {
    ctx.beginPath();
    ctx.ellipse(r.x + r.width / 2, r.y + r.height / 2, r.width / 2, r.height / 2, 0, 0, Math.PI * 2);
};
function random(seed: number) {
    return () => {
        seed = (seed * 16807) % 2147483647;
        return (seed - 1) / 2147483646;
    };
}
export async function renderEffect(image: HTMLImageElement, regions: FaceRegion[], tool: string, p: FaceParams, overlay?: HTMLImageElement) {
    const w = image.width,
        h = image.height,
        base = () => {
            const c = canvas(w, h);
            c.getContext("2d")!.drawImage(image, 0, 0);
            return c;
        };
    if (tool === "separate") {
        const face = canvas(w, h),
            body = base(),
            f = face.getContext("2d")!,
            b = body.getContext("2d")!;
        for (const r of regions) {
            f.save();
            ellipse(f, r);
            f.clip();
            f.drawImage(image, 0, 0);
            f.restore();
            b.save();
            b.globalCompositeOperation = "destination-out";
            ellipse(b, r);
            b.fill();
            b.restore();
        }
        return [
            { name: "面部", canvas: face },
            { name: "身体", canvas: body },
        ];
    }
    if (tool === "puzzle") {
        const cols = p.puzzle === "grid" || p.puzzle === "six" ? 2 : 1,
            rows = p.puzzle === "grid" ? 2 : p.puzzle === "venetian" ? 20 : 3,
            count = p.puzzle === "venetian" ? 2 : cols * rows;
        return Array.from({ length: count }, (_, index) => {
            const c = base(),
                ctx = c.getContext("2d")!;
            ctx.globalCompositeOperation = "destination-out";
            for (const r of regions)
                for (let y = 0; y < rows; y++)
                    for (let x = 0; x < cols; x++) {
                        const part = y * cols + x;
                        if ((p.puzzle === "venetian" ? part % 2 : part) !== index) ctx.fillRect(r.x + (r.width * x) / cols, r.y + (r.height * y) / rows, r.width / cols + 0.25, r.height / rows + 0.25);
                    }
            return { name: `分片 ${index + 1}`, canvas: c };
        });
    }
    const c = base(),
        ctx = c.getContext("2d")!;
    if (tool === "landscape") {
        if (!overlay) throw new Error("请先选择一张风景叠层图片");
        const scale = (Math.max(w / overlay.width, h / overlay.height) * p.scale) / 100;
        ctx.globalAlpha = p.intensity / 100;
        ctx.drawImage(overlay, (w - overlay.width * scale) / 2, (h - overlay.height * scale) / 2, overlay.width * scale, overlay.height * scale);
        return [{ name: "景色叠映", canvas: c }];
    }
    for (const r of regions) {
        const { x, y, width: rw, height: rh } = r,
            cx = x + rw / 2,
            cy = y + rh / 2,
            unit = Math.min(rw, rh),
            rand = random(Math.round(x + y + rw * 17 + rh * 31) + 1);
        ctx.save();
        if (!["cross", "horn", "label"].includes(tool)) {
            ellipse(ctx, r);
            ctx.clip();
        }
        ctx.lineCap = "round";
        ctx.lineJoin = "round";
        ctx.lineWidth = Math.max(1, (unit * p.thickness) / 220);
        ctx.strokeStyle = "#10121c";
        if (tool === "blur") {
            const factor = 2 + p.intensity / 8,
                small = canvas(Math.max(2, Math.round(rw / factor)), Math.max(2, Math.round(rh / factor)));
            small.getContext("2d")!.drawImage(image, x, y, rw, rh, 0, 0, small.width, small.height);
            ctx.imageSmoothingEnabled = true;
            ctx.drawImage(small, 0, 0, small.width, small.height, x, y, rw, rh);
            ctx.fillStyle = `rgba(255,255,255,${p.intensity / 700})`;
            ctx.fillRect(x, y, rw, rh);
        }
        if (tool === "scribble") {
            for (let j = 0; j < 15 + p.intensity; j++) {
                ctx.beginPath();
                ctx.moveTo(x + rand() * rw, y + rand() * rh);
                ctx.bezierCurveTo(x + rand() * rw, y + rand() * rh, x + rand() * rw, y + rand() * rh, x + rand() * rw, y + rand() * rh);
                ctx.stroke();
            }
        }
        if (tool === "fishnet") {
            const step = Math.max(5, unit / (5 + p.intensity / 5));
            for (let k = -rh; k < rw + rh; k += step) {
                ctx.beginPath();
                ctx.moveTo(x + k, y);
                ctx.lineTo(x + k + rh, y + rh);
                ctx.moveTo(x + k, y);
                ctx.lineTo(x + k - rh, y + rh);
                ctx.stroke();
            }
        }
        if (tool === "cross") {
            ctx.beginPath();
            ctx.moveTo(x - rw * 0.15, y + rh * 0.35);
            ctx.lineTo(x + rw * 1.15, y + rh * 0.35);
            ctx.moveTo(cx, y - rh * 0.1);
            ctx.lineTo(cx, y + rh);
            ctx.stroke();
        }
        if (tool === "label") {
            let size = rw * 0.22;
            ctx.textAlign = "center";
            ctx.textBaseline = "middle";
            do {
                ctx.font = `600 ${size}px sans-serif`;
                if (ctx.measureText(p.label || "虚拟面部模型").width <= rw * 0.9) break;
                size -= 1;
            } while (size > 4);
            ctx.fillStyle = p.color;
            ctx.fillText(p.label || "虚拟面部模型", cx, cy);
        }
        if (tool === "dots") {
            const step = Math.max(8, unit / (3 + p.intensity / 10)),
                radius = step * 0.34;
            for (let dy = y + step / 2; dy < y + rh; dy += step)
                for (let dx = x + step / 2; dx < x + rw; dx += step) {
                    const grad = ctx.createRadialGradient(dx, dy, 0, dx, dy, radius * 1.8);
                    grad.addColorStop(0, "white");
                    grad.addColorStop(0.4, "#e3ffff");
                    grad.addColorStop(1, "#aaffff00");
                    ctx.fillStyle = grad;
                    ctx.fillRect(dx - radius * 1.8, dy - radius * 1.8, radius * 3.6, radius * 3.6);
                }
        }
        if (tool === "metal") {
            ctx.fillStyle = "#aab0bf44";
            ctx.fillRect(x, y, rw, rh);
            const radius = Math.max(7, unit / (4 + p.intensity / 7)),
                dy = Math.sqrt(3) * radius;
            for (let col = 0; col < rw / (1.5 * radius) + 2; col++)
                for (let row = -1; row < rh / dy + 1; row++) {
                    const hx = x + col * 1.5 * radius,
                        hy = y + row * dy + ((col % 2) * dy) / 2;
                    ctx.beginPath();
                    for (let j = 0; j < 6; j++) {
                        const px = hx + radius * Math.cos((j * Math.PI) / 3),
                            py = hy + radius * Math.sin((j * Math.PI) / 3);
                        j ? ctx.lineTo(px, py) : ctx.moveTo(px, py);
                    }
                    ctx.closePath();
                    ctx.strokeStyle = "#5e6572";
                    ctx.stroke();
                }
        }
        if (tool === "horn") {
            for (const direction of [-1, 1]) {
                ctx.save();
                ctx.translate(cx + direction * rw * 0.35, y + rh * 0.08);
                ctx.scale(direction, 1);
                const grad = ctx.createLinearGradient(0, -rh * 0.7, rw * 0.4, 0);
                grad.addColorStop(0, "#f1debb");
                grad.addColorStop(1, "#6f4835");
                ctx.fillStyle = grad;
                ctx.beginPath();
                ctx.moveTo(-rw * 0.12, 0);
                ctx.bezierCurveTo(-rw * 0.3, -rh * 0.3, rw * 0.05, -rh * 0.4, rw * 0.12, -rh * 0.8);
                ctx.bezierCurveTo(rw * 0.45, -rh * 0.18, rw * 0.25, rh * 0.1, -rw * 0.12, 0);
                ctx.fill();
                ctx.restore();
            }
        }
        ctx.restore();
    }
    return [{ name: tools.find((t) => t[0] === tool)![1], canvas: c }];
}
