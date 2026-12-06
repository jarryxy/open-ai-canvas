import { useQueries } from "@tanstack/react-query";
import { getNarrationEpisode, type NarrationEpisode, type NarrationDetail } from "@/services/api/narration";
import { narrationNeedsPolling } from "@/lib/narration/progress";

export function useNarrationEpisodes(episodes: NarrationEpisode[], userId?: string, polling = false) {
    return useQueries({
        queries: episodes.map((episode) => ({
            queryKey: ["narration", userId, "episode", episode.id],
            queryFn: ({ signal }: { signal: AbortSignal }) => getNarrationEpisode(episode.id, signal),
            enabled: !!userId,
            staleTime: 10000,
            refetchInterval: (query: { state: { data?: NarrationDetail } }) => (polling ? (narrationNeedsPolling(query.state.data) ? 2500 : 10000) : false),
        })),
    });
}
