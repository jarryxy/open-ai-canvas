import { narrationStoryboard, type NarrationStoryboard } from "./storyboard";
type DurationDeclaration = { selection?: string; min?: number; max?: number; step?: number; values?: unknown[] };

/** Select the shortest declared generation duration that still covers the planned shot. */
export function narrationGenerationSeconds(targetMs: number, declaration?: DurationDeclaration, storyboard?: NarrationStoryboard) {
    if (!Number.isFinite(targetMs) || targetMs <= 0) throw new Error("镜头时长无效");
    const rules = narrationStoryboard(storyboard);
    if (rules.segmentMinSeconds > rules.segmentMaxSeconds) throw new Error("生成时长范围的最短值不能大于最长值");
    const target = Math.max(targetMs / 1000, rules.segmentMode === "fixed" ? rules.segmentSeconds : rules.segmentMode === "range" ? rules.segmentMinSeconds : 0);
    const checked = (value: number) => {
        if ((rules.segmentMode === "fixed" && value !== rules.segmentSeconds) || (rules.segmentMode === "range" && value > rules.segmentMaxSeconds)) throw new Error("所选生成时长内没有能覆盖镜头的模型档位");
        return value;
    };
    if (declaration?.selection !== "range" && declaration?.values?.length) {
        const available = declaration.values
            .map(Number)
            .filter((value) => Number.isFinite(value) && value >= target)
            .sort((a, b) => a - b);
        if (!available.length) throw new Error("镜头超过所选模型的生成时长，请拆分镜头或选择其他模型");
        return checked(available[0]);
    }
    const min = Math.max(0, declaration?.min ?? 1);
    const step = declaration?.step && declaration.step > 0 ? declaration.step : 1;
    const value = min + Math.ceil(Math.max(0, target - min) / step) * step;
    if (declaration?.max !== undefined && value > declaration.max) throw new Error("镜头超过所选模型的生成时长，请拆分镜头或选择其他模型");
    return checked(Number(value.toFixed(6)));
}
