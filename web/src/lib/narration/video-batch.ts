import type { NarrationJob, NarrationEpisode } from "@/services/api/narration";

export function narrationVideoJobs(jobs: NarrationJob[], episode: NarrationEpisode) {
    return jobs.filter((job) => job.episodeId === episode.id && job.revision === episode.revision && job.kind === "video" && !!job.batchId && !job.taskId && ["queued", "dispatching", "failed"].includes(job.status));
}
