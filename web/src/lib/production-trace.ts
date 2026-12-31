/** 两种制作台共用的展示合同，业务模块负责计算进度与下一步。 */
export type ProductionTrace = {
    phase: string;
    outcome?: string;
    warningItems?: number;
    phaseLabel: string;
    progress?: number;
    totalEpisodes: number;
    runningJobs: number;
    queuedJobs: number;
    steps: { key: string; label: string; state: string; done: number; total: number; detail: string }[];
    primaryAction: { action: string; reason: string };
};
