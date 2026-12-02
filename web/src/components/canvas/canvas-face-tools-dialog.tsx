import { useEffect, useRef, useState, type Dispatch, type SetStateAction } from "react";
import { Button, Checkbox, Input, InputNumber, Segmented, Slider, Spin } from "antd";
import { ScanFace, SquareDashed, Trash2, X, Download, Plus, Grid2X2, Pencil, Cloud, Crosshair, Image, Type, Scissors, Puzzle, Sparkles, Hexagon, Shapes } from "lucide-react";
import { saveAs } from "file-saver";
import { AppModal } from "@/components/ui/product/app-modal";
import { RegionImage } from "./face-region-image";
import { blob, renderEffect, tools, type FaceParams, type FaceRegion } from "@/lib/canvas/face-effects";
import { loadRasterImage } from "@/lib/image-raster";
import { resolveProcessableImageSource } from "@/services/canvas-raster-source";
import { detectFaceRegions } from "@/services/face-detection";
import type { CanvasNodeData } from "@/types/canvas";
import "./canvas-face-tools-dialog.css";

export type FaceOutput = { name: string; blob: Blob };
type Result = FaceOutput & { url: string };
const icons = [Grid2X2, Pencil, Cloud, Crosshair, Image, Type, Scissors, Puzzle, Sparkles, Hexagon, Shapes];
const defaults: FaceParams = { intensity: 40, thickness: 4, label: "虚拟面部模型", color: "#ffffff", puzzle: "grid", scale: 112 };

export function CanvasFaceToolsDialog({ node, onClose, onConfirm }: { node: CanvasNodeData; onClose: () => void; onConfirm: (results: FaceOutput[]) => Promise<void> }) {
    const [source, setSource] = useState<{ image: HTMLImageElement; url: string } | null>(null);
    const [regions, setRegions] = useState<FaceRegion[]>([]);
    const [selected, setSelected] = useState<number | null>(null);
    const [tool, setTool] = useState("blur");
    const [params, setParams] = useState(defaults);
    const [overlay, setOverlay] = useState<HTMLImageElement>();
    const [overlayName, setOverlayName] = useState("");
    const [results, setResults] = useState<Result[]>([]);
    const [checked, setChecked] = useState<Set<number>>(new Set());
    const [active, setActive] = useState(0);
    const [view, setView] = useState("选区");
    const [compare, setCompare] = useState(false);
    const [zoom, setZoom] = useState(100);
    const [busy, setBusy] = useState(false);
    const [detecting, setDetecting] = useState(false);
    const [error, setError] = useState("");
    const revision = useRef(0);
    const alive = useRef(true);
    const resultRef = useRef<Result[]>([]);
    const overlayRevision = useRef(0);
    const manualRef = useRef<HTMLDivElement>(null);
    function invalidate() {
        revision.current++;
        resultRef.current.forEach((r) => URL.revokeObjectURL(r.url));
        resultRef.current = [];
        setResults([]);
        setChecked(new Set());
        setCompare(false);
        setView("选区");
    }
    const changeRegions: Dispatch<SetStateAction<FaceRegion[]>> = (value) => {
        invalidate();
        setError("");
        setRegions(value);
    };
    function update<K extends keyof FaceParams>(key: K, value: FaceParams[K]) {
        invalidate();
        setParams((p) => ({ ...p, [key]: value }));
    }
    async function detect(image = source?.image) {
        if (!image) return;
        invalidate();
        const ticket = revision.current;
        setDetecting(true);
        setError("");
        try {
            const next = await detectFaceRegions(image);
            if (!alive.current || ticket !== revision.current) return;
            setRegions(next);
            setSelected(next[0]?.id ?? null);
            if (!next.length) setError("未检测到人脸，请手动框选");
        } catch {
            if (alive.current && ticket === revision.current) setError("人脸检测失败，请手动框选或重试");
        } finally {
            if (alive.current) setDetecting(false);
        }
    }
    useEffect(() => {
        alive.current = true;
        const controller = new AbortController();
        let release = () => {};
        void (async () => {
            try {
                const raster = await resolveProcessableImageSource(node);
                if (controller.signal.aborted) {
                    raster.release();
                    return;
                }
                release = raster.release;
                const image = await loadRasterImage(raster.url, controller.signal);
                if (image.width * image.height > 24000000) throw new Error("图片超过 2400 万像素，请缩小后重试");
                if (controller.signal.aborted) return;
                setSource({ image, url: raster.url });
                void detect(image);
            } catch (failure) {
                if (!controller.signal.aborted) setError(failure instanceof Error ? failure.message : "图片读取失败");
            }
        })();
        return () => {
            alive.current = false;
            revision.current++;
            overlayRevision.current++;
            controller.abort();
            release();
            resultRef.current.forEach((r) => URL.revokeObjectURL(r.url));
        };
    }, [node.id]);
    async function readOverlay(file?: File) {
        if (!file) return;
        const ticket = ++overlayRevision.current;
        invalidate();
        setOverlay(undefined);
        setOverlayName("");
        setError("");
        if (!["image/png", "image/jpeg", "image/webp"].includes(file.type) || file.size > 10 * 1024 * 1024) {
            setError("请选择不超过 10 MB 的 JPG、PNG 或 WebP 图片");
            return;
        }
        const url = URL.createObjectURL(file);
        try {
            const image = await loadRasterImage(url);
            if (image.width * image.height > 24000000) throw new Error("叠层图片超过 2400 万像素");
            if (alive.current && ticket === overlayRevision.current) {
                setOverlay(image);
                setOverlayName(file.name);
            }
        } catch (failure) {
            if (alive.current) setError(failure instanceof Error ? failure.message : "叠层读取失败");
        } finally {
            URL.revokeObjectURL(url);
        }
    }
    async function process() {
        if (!source || busy || detecting) return;
        invalidate();
        const ticket = revision.current;
        setBusy(true);
        setError("");
        try {
            await new Promise((resolve) => setTimeout(resolve, 0));
            const rendered = await renderEffect(source.image, regions, tool, params, overlay);
            const files = await Promise.all(rendered.map(async (r) => ({ name: r.name, blob: await blob(r.canvas) })));
            if (!alive.current || revision.current !== ticket) return;
            const next = files.map((r) => ({ ...r, url: URL.createObjectURL(r.blob) }));
            resultRef.current = next;
            setResults(next);
            setChecked(new Set(next.map((_, i) => i)));
            setActive(0);
            setView("处理结果");
        } catch (failure) {
            if (alive.current) setError(failure instanceof Error ? failure.message : "处理失败");
        } finally {
            if (alive.current) setBusy(false);
        }
    }
    const chosen = results.filter((_, i) => checked.has(i));
    async function perform(action: () => Promise<void>) {
        if (busy) return;
        setBusy(true);
        setError("");
        try {
            await action();
        } catch (failure) {
            if (alive.current) setError(failure instanceof Error ? failure.message : "操作失败");
        } finally {
            if (alive.current) setBusy(false);
        }
    }
    async function download() {
        if (chosen.length === 1) {
            saveAs(chosen[0].blob, chosen[0].name + ".png");
            return;
        }
        const { zipSync } = await import("fflate");
        const files: Record<string, Uint8Array> = {};
        for (const [index, result] of chosen.entries()) files[index + 1 + "-" + result.name + ".png"] = new Uint8Array(await result.blob.arrayBuffer());
        const zipped = zipSync(files, { level: 0 });
        saveAs(new Blob([new Uint8Array(zipped)], { type: "application/zip" }), "人脸处理.zip");
    }
    const locked = busy || detecting;
    const shape = tool === "puzzle" ? params.puzzle : tool === "label" ? "rect" : "ellipse";
    return (
        <AppModal
            open
            centered
            flush
            closable={false}
            footer={null}
            width="min(1360px, calc(100vw - 48px))"
            onCancel={() => {
                if (!busy) onClose();
            }}
            aria-label="人脸工具"
        >
            <div className="face-tools" data-canvas-no-zoom data-canvas-wheel-scroll>
                <section className="face-workspace">
                    <header>
                        <div>
                            <strong>{node.title || "图片"}</strong>
                            {source && (
                                <small>
                                    {source.image.width} × {source.image.height} · PNG
                                </small>
                            )}
                        </div>
                        <Segmented
                            value={view}
                            disabled={locked}
                            options={[
                                { label: "选区", value: "选区" },
                                { label: "处理结果", value: "处理结果", disabled: !results.length },
                            ]}
                            onChange={(value) => {
                                setView(value);
                                setCompare(false);
                            }}
                        />
                    </header>
                    <div
                        className="face-stage"
                        ref={manualRef}
                        tabIndex={0}
                        onKeyDown={(event) => {
                            if (!locked && view === "选区" && (event.key === "Delete" || event.key === "Backspace")) {
                                event.preventDefault();
                                changeRegions((rs) => rs.filter((r) => r.id !== selected));
                                setSelected(null);
                            }
                        }}
                    >
                        {!source ? (
                            error ? null : (
                                <Spin />
                            )
                        ) : (
                            <div className="face-image-wrap" style={{ width: zoom + "%", maxWidth: zoom + "%", aspectRatio: source.image.width + "/" + source.image.height }}>
                                {view === "选区" ? (
                                    <RegionImage source={source} regions={regions} selected={selected} onSelect={setSelected} onChange={changeRegions} shape={shape} preview={locked} />
                                ) : (
                                    <img src={compare ? source.url : results[active]?.url} alt={compare ? "原图" : results[active]?.name} />
                                )}
                            </div>
                        )}
                    </div>
                    <div className="face-dock">
                        {view === "选区" ? (
                            <>
                                <Button icon={<ScanFace size={16} />} loading={detecting} disabled={!source || busy} onClick={() => void detect()}>
                                    自动检测
                                </Button>
                                <Button icon={<SquareDashed size={16} />} disabled={!source || locked || regions.length >= 10} onClick={() => manualRef.current?.focus()}>
                                    手动框选
                                </Button>
                                <Button
                                    aria-label="删除选区"
                                    icon={<Trash2 size={16} />}
                                    disabled={locked || selected === null}
                                    onClick={() => {
                                        changeRegions((rs) => rs.filter((r) => r.id !== selected));
                                        setSelected(null);
                                    }}
                                />
                            </>
                        ) : (
                            <Button aria-pressed={compare} onClick={() => setCompare(!compare)}>
                                原图对比
                            </Button>
                        )}
                        <Button aria-label="缩小" onClick={() => setZoom((z) => Math.max(25, z - 25))}>
                            −
                        </Button>
                        <span>{zoom}%</span>
                        <Button aria-label="放大" onClick={() => setZoom((z) => Math.min(200, z + 25))}>
                            ＋
                        </Button>
                    </div>
                    {view === "处理结果" && results.length > 1 && (
                        <div className="face-results">
                            {results.map((r, i) => (
                                <div className="face-result" key={r.url}>
                                    <button
                                        className="face-thumb"
                                        aria-label={"预览" + r.name}
                                        aria-pressed={active === i}
                                        onClick={() => {
                                            setActive(i);
                                            setCompare(false);
                                        }}
                                    >
                                        <img src={r.url} alt={r.name} />
                                    </button>
                                    <Checkbox
                                        aria-label={"选择" + r.name}
                                        checked={checked.has(i)}
                                        disabled={busy}
                                        onChange={(e) =>
                                            setChecked((current) => {
                                                const next = new Set(current);
                                                if (e.target.checked) next.add(i);
                                                else next.delete(i);
                                                return next;
                                            })
                                        }
                                    />
                                    <span>{r.name}</span>
                                </div>
                            ))}
                        </div>
                    )}
                </section>
                <aside className="face-panel">
                    <header>
                        <h2>人脸工具</h2>
                        <Button type="text" aria-label="关闭" disabled={busy} icon={<X size={18} />} onClick={onClose} />
                    </header>
                    <div className="face-settings">
                        <strong>处理效果</strong>
                        <div className="face-effects">
                            {tools.map(([id, label], i) => {
                                const Icon = icons[i];
                                return (
                                    <button
                                        key={id}
                                        disabled={locked}
                                        aria-pressed={tool === id}
                                        onClick={() => {
                                            invalidate();
                                            setTool(id);
                                        }}
                                    >
                                        <Icon size={17} />
                                        {label}
                                    </button>
                                );
                            })}
                        </div>
                        {!["separate", "puzzle", "label", "horn"].includes(tool) && (
                            <label>
                                {tool === "landscape" ? "叠层透明度" : "效果强度"}
                                <div className="face-slider">
                                    <Slider min={5} max={90} value={params.intensity} disabled={locked} onChange={(v) => update("intensity", v)} />
                                    <InputNumber
                                        min={5}
                                        max={90}
                                        value={params.intensity}
                                        disabled={locked}
                                        onChange={(v) => {
                                            if (v !== null) update("intensity", v);
                                        }}
                                    />
                                </div>
                            </label>
                        )}
                        {["scribble", "fishnet", "cross", "metal"].includes(tool) && (
                            <label>
                                线条粗细
                                <Slider min={1} max={14} value={params.thickness} disabled={locked} onChange={(v) => update("thickness", v)} />
                            </label>
                        )}
                        {tool === "label" && (
                            <>
                                <label>
                                    标签文字
                                    <Input maxLength={40} value={params.label} disabled={locked} onChange={(e) => update("label", e.target.value)} />
                                </label>
                                <label>
                                    文字颜色
                                    <input type="color" value={params.color} disabled={locked} onChange={(e) => update("color", e.target.value)} />
                                </label>
                            </>
                        )}
                        {tool === "puzzle" && (
                            <label>
                                拼图模式
                                <div className="face-effects">
                                    {[
                                        ["grid", "四宫格"],
                                        ["strip", "条状切割"],
                                        ["six", "六宫格"],
                                        ["venetian", "百叶窗"],
                                    ].map(([id, label]) => (
                                        <button key={id} disabled={locked} aria-pressed={params.puzzle === id} onClick={() => update("puzzle", id)}>
                                            {label}
                                        </button>
                                    ))}
                                </div>
                            </label>
                        )}
                        {tool === "landscape" && (
                            <>
                                <label>
                                    风景叠层
                                    <input
                                        type="file"
                                        accept="image/png,image/jpeg,image/webp"
                                        disabled={locked}
                                        onChange={(e) => {
                                            void readOverlay(e.target.files?.[0]);
                                            e.target.value = "";
                                        }}
                                    />
                                    {overlayName}
                                </label>
                                <label>
                                    叠层缩放
                                    <Slider min={100} max={180} value={params.scale} disabled={locked} onChange={(v) => update("scale", v)} />
                                </label>
                            </>
                        )}
                        <Button block loading={busy} disabled={detecting || !source || (tool === "landscape" ? !overlay : !regions.length)} onClick={() => void process()}>
                            {results.length ? "重新处理" : "开始处理"}
                        </Button>
                        {error && (
                            <div role="alert" className="face-error">
                                {error}
                            </div>
                        )}
                    </div>
                </aside>
                <footer>
                    {results.length > 1 && (
                        <div className="face-selection">
                            <Checkbox
                                disabled={busy}
                                checked={checked.size === results.length}
                                indeterminate={checked.size > 0 && checked.size < results.length}
                                onChange={(e) => setChecked(e.target.checked ? new Set(results.map((_, i) => i)) : new Set())}
                            >
                                全选
                            </Checkbox>
                            <span>
                                已选 {checked.size} / {results.length}
                            </span>
                        </div>
                    )}
                    <div className="face-actions">
                        <Button icon={<Download size={16} />} disabled={!chosen.length || locked} onClick={() => void perform(download)}>
                            {chosen.length > 1 ? "打包下载（" + chosen.length + "）" : "下载 PNG"}
                        </Button>
                        <Button
                            type="primary"
                            icon={<Plus size={16} />}
                            disabled={!chosen.length || locked}
                            onClick={() =>
                                void perform(async () => {
                                    await onConfirm(chosen);
                                    onClose();
                                })
                            }
                        >
                            {results.length > 1 ? "添加所选到画布（" + chosen.length + "）" : "添加到画布"}
                        </Button>
                    </div>
                </footer>
            </div>
        </AppModal>
    );
}
