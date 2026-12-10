import { useEffect, useRef, useState, type ReactNode } from "react";
import { App, Button, Input, Switch } from "antd";
import { RefreshCw } from "lucide-react";

export function AssetImageFields({
    ownStyle,
    onOwnStyle,
    stylePicker,
    prompt,
    onPrompt,
    disabled,
    rebuildDisabled,
    onRebuild,
    snapshot,
    onBuildingChange,
    onError,
    promptLabel = "参考图生成提示词",
}: {
    ownStyle: boolean;
    onOwnStyle: (enabled: boolean) => void;
    stylePicker: (disabled: boolean) => ReactNode;
    prompt: string;
    onPrompt: (value: string) => void;
    disabled?: boolean;
    rebuildDisabled?: boolean;
    onRebuild?: () => Promise<string>;
    snapshot: string;
    onBuildingChange?: (building: boolean) => void;
    onError?: (message: string) => void;
    promptLabel?: string;
}) {
    const { message } = App.useApp();
    const [building, setBuilding] = useState(false);
    const inFlight = useRef(false);
    const latest = useRef(snapshot);
    latest.current = snapshot;
    const mounted = useRef(true);
    useEffect(() => {
        mounted.current = true;
        return () => {
            mounted.current = false;
        };
    }, []);
    async function rebuild() {
        if (!onRebuild || inFlight.current || disabled || rebuildDisabled) return;
        inFlight.current = true;
        setBuilding(true);
        onBuildingChange?.(true);
        try {
            const result = await onRebuild();
            if (!mounted.current) return;
            if (latest.current === snapshot) {
                onPrompt(result);
                void message.success("提示词已重新编排，保存后用于生成参考图");
            } else void message.info("设定已变化，请按最新内容重新编排提示词");
        } catch (error) {
            if (mounted.current) {
                const text = error instanceof Error ? error.message : "编排提示词失败";
                if (onError) onError(text);
                else void message.error(text);
            }
        } finally {
            inFlight.current = false;
            if (mounted.current) {
                setBuilding(false);
                onBuildingChange?.(false);
            }
        }
    }
    return (
        <div className="drama-cast-image-fields">
            <label className="drama-switch-label">
                <Switch size="small" checked={ownStyle} disabled={disabled || building} onChange={onOwnStyle} />
                为此设定单独设置风格
            </label>
            {ownStyle ? stylePicker(Boolean(disabled || building)) : <small className="drama-editor-note">沿用作品风格；穿越、幼年或不同世界的造型可在此单独选择。</small>}
            <div className="drama-field-label">
                <span>参考图生成提示词</span>
                {onRebuild && (
                    <Button size="small" type="text" icon={<RefreshCw className="size-3.5" />} loading={building} disabled={disabled || rebuildDisabled} onClick={() => void rebuild()}>
                        重新编排提示词
                    </Button>
                )}
            </div>
            <Input.TextArea
                aria-label={promptLabel}
                value={prompt}
                maxLength={12000}
                autoSize={{ minRows: 3, maxRows: 8 }}
                disabled={disabled || building}
                placeholder="留空按外观、风格和参考图方案自动编排；也可填写自己的生图要求"
                onChange={(event) => onPrompt(event.target.value)}
            />
            <small className="drama-editor-note">切换风格后可重新编排提示词。编排不调用模型；保存设定后，点击生成才开始生图。</small>
        </div>
    );
}
