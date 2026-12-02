import React, { useRef, useEffect } from "react";
import type { FaceRegion } from "@/lib/canvas/face-effects";
type Props = { source: { image: HTMLImageElement; url: string }; regions: FaceRegion[]; selected: number | null; onSelect: (id: number) => void; onChange: React.Dispatch<React.SetStateAction<FaceRegion[]>>; shape?: string; preview?: boolean };
type Drag = { id: number; mode: string; start: { x: number; y: number }; original?: FaceRegion };
export function RegionImage({ source, regions, selected, onSelect, onChange, shape = "ellipse", preview = false }: Props) {
    const svg = useRef<SVGSVGElement>(null),
        drag = useRef<Drag | null>(null),
        [scale, setScale] = React.useState(1);
    useEffect(() => {
        const el = svg.current!;
        const observer = new ResizeObserver(() => setScale(el.getScreenCTM()?.a || 1));
        observer.observe(el);
        return () => observer.disconnect();
    }, [source]);
    const point = (e: React.PointerEvent<SVGSVGElement>) => {
        const p = new DOMPoint(e.clientX, e.clientY).matrixTransform(svg.current!.getScreenCTM()!.inverse());
        return {
            x: Math.max(0, Math.min(source.image.width, p.x)),
            y: Math.max(0, Math.min(source.image.height, p.y)),
        };
    };
    function down(e: React.PointerEvent<SVGSVGElement>) {
        if (preview) return;
        e.preventDefault();
        svg.current!.setPointerCapture(e.pointerId);
        const p = point(e),
            id = Number((e.target as SVGElement).dataset.id),
            mode = (e.target as SVGElement).dataset.mode;
        if (id) {
            const r = regions.find((r) => r.id === id)!;
            drag.current = { id, mode: mode || "move", start: p, original: { ...r } };
            onSelect(id);
        } else {
            if (regions.length >= 10) return;
            const id = Date.now();
            drag.current = { id, mode: "new", start: p };
            onSelect(id);
            onChange([...regions, { id, x: p.x, y: p.y, width: 0, height: 0 }]);
        }
    }
    function move(e: React.PointerEvent<SVGSVGElement>) {
        const d = drag.current;
        if (!d) return;
        const p = point(e),
            w = source.image.width,
            h = source.image.height,
            min = Math.min(10 / scale, 20);
        onChange((rs) =>
            rs.map((r) => {
                if (r.id !== d.id) return r;
                if (d.mode === "new")
                    return {
                        ...r,
                        x: Math.min(p.x, d.start.x),
                        y: Math.min(p.y, d.start.y),
                        width: Math.abs(p.x - d.start.x),
                        height: Math.abs(p.y - d.start.y),
                    };
                const o = d.original!;
                if (d.mode === "move")
                    return {
                        ...r,
                        x: Math.max(0, Math.min(w - o.width, o.x + p.x - d.start.x)),
                        y: Math.max(0, Math.min(h - o.height, o.y + p.y - d.start.y)),
                    };
                let left = o.x,
                    right = o.x + o.width,
                    top = o.y,
                    bottom = o.y + o.height;
                if (d.mode.includes("l")) left = Math.max(0, Math.min(p.x, right - min));
                if (d.mode.includes("r")) right = Math.min(w, Math.max(p.x, left + min));
                if (d.mode.includes("t")) top = Math.max(0, Math.min(p.y, bottom - min));
                if (d.mode.includes("b")) bottom = Math.min(h, Math.max(p.y, top + min));
                return {
                    ...r,
                    x: left,
                    y: top,
                    width: right - left,
                    height: bottom - top,
                };
            }),
        );
    }
    function up() {
        if (!drag.current) return;
        drag.current = null;
        onChange((rs) => rs.filter((r) => r.width * scale > 10 && r.height * scale > 10));
    }
    const px = (n: number) => n / scale;
    return (
        <svg
            ref={svg}
            className="face-region-image"
            viewBox={`0 0 ${source.image.width} ${source.image.height}`}
            style={{ aspectRatio: `${source.image.width}/${source.image.height}` }}
            onPointerDown={down}
            onPointerMove={preview ? undefined : move}
            onPointerUp={preview ? undefined : up}
            onPointerCancel={preview ? undefined : up}
            aria-label={preview ? "人脸选区预览" : "人脸区域编辑器"}
        >
            <image href={source.url} width={source.image.width} height={source.image.height} />
            {regions.map((r, i) => {
                const active = preview || r.id === selected,
                    color = active ? "var(--palette-status-success)" : "#71717a",
                    ellipse = shape === "ellipse",
                    lines = [];
                if (shape === "grid" || shape === "six") lines.push([r.x + r.width / 2, r.y, r.x + r.width / 2, r.y + r.height]);
                const rows = shape === "grid" ? 2 : shape === "six" || shape === "strip" ? 3 : shape === "venetian" ? 10 : 1;
                for (let j = 1; j < rows; j++) lines.push([r.x, r.y + (r.height * j) / rows, r.x + r.width, r.y + (r.height * j) / rows]);
                const props = ellipse
                    ? {
                          cx: r.x + r.width / 2,
                          cy: r.y + r.height / 2,
                          rx: r.width / 2,
                          ry: r.height / 2,
                      }
                    : {
                          x: r.x,
                          y: r.y,
                          width: r.width,
                          height: r.height,
                          rx: preview ? px(10) : 0,
                      };
                const Tag = ellipse ? "ellipse" : "rect";
                const handles: [string, number, number][] = ellipse
                    ? [
                          ["t", r.x + r.width / 2, r.y],
                          ["b", r.x + r.width / 2, r.y + r.height],
                          ["l", r.x, r.y + r.height / 2],
                          ["r", r.x + r.width, r.y + r.height / 2],
                          ["tl", r.x, r.y],
                          ["tr", r.x + r.width, r.y],
                          ["bl", r.x, r.y + r.height],
                          ["br", r.x + r.width, r.y + r.height],
                      ]
                    : [
                          ["tl", r.x, r.y],
                          ["tr", r.x + r.width, r.y],
                          ["bl", r.x, r.y + r.height],
                          ["br", r.x + r.width, r.y + r.height],
                      ];
                return (
                    <g
                        key={r.id}
                        role="button"
                        tabIndex={preview ? undefined : 0}
                        aria-label={"人脸选区 " + (i + 1)}
                        onFocus={() => {
                            if (!preview) onSelect(r.id);
                        }}
                        onKeyDown={(event) => {
                            if (preview) return;
                            const offsets: Record<string, [number, number]> = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] };
                            const offset = offsets[event.key];
                            if (!offset) return;
                            event.preventDefault();
                            event.stopPropagation();
                            const step = event.shiftKey ? 10 : 1;
                            onChange((items) =>
                                items.map((item) =>
                                    item.id !== r.id ? item : { ...item, x: Math.max(0, Math.min(source.image.width - item.width, item.x + offset[0] * step)), y: Math.max(0, Math.min(source.image.height - item.height, item.y + offset[1] * step)) },
                                ),
                            );
                        }}
                    >
                        <Tag {...props} fill={active ? "transparent" : "transparent"} stroke="white" strokeWidth={px(3)} data-id={r.id} />
                        <Tag {...props} fill="none" stroke={color} strokeWidth={px(2.5)} strokeDasharray={`${px(7)} ${px(6)}`} pointerEvents="none" />
                        {lines.map(([x1, y1, x2, y2], j) => (
                            <g key={j} pointerEvents="none">
                                <line {...{ x1, y1, x2, y2 }} stroke="#ffffffcc" strokeWidth={px(1.8)} />
                                <line {...{ x1, y1, x2, y2 }} stroke={color} strokeWidth={px(1.4)} strokeDasharray={`${px(4)} ${px(4)}`} />
                            </g>
                        ))}
                        <circle cx={r.x + px(12)} cy={r.y + px(12)} r={px(10)} fill={active ? "var(--palette-status-success)" : "#52525b"} pointerEvents="none" />
                        <text x={r.x + px(12)} y={r.y + px(12)} textAnchor="middle" dominantBaseline="central" fontSize={px(11)} fontWeight="700" fill="white" pointerEvents="none">
                            {i + 1}
                        </text>
                        {!preview &&
                            active &&
                            handles.map(([mode, x, y]) => (
                                <circle
                                    key={mode}
                                    cx={x}
                                    cy={y}
                                    r={px(5)}
                                    fill="white"
                                    stroke="var(--palette-status-success)"
                                    strokeWidth={px(2)}
                                    data-id={r.id}
                                    data-mode={mode}
                                    style={{
                                        cursor: mode === "tl" || mode === "br" ? "nwse-resize" : mode === "tr" || mode === "bl" ? "nesw-resize" : mode === "t" || mode === "b" ? "ns-resize" : "ew-resize",
                                    }}
                                />
                            ))}
                    </g>
                );
            })}
        </svg>
    );
}
