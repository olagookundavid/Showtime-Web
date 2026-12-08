import { useEffect } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { predictionKeys, predictionsApi } from '../services';

/**
 * Keeps an open prediction card fresh. The server sends `predictions_updated`
 * when a match's stats change; it carries no results, so we just refetch the card
 * and the leaderboards. It is a convenience, not a promise: the page also polls
 * and refetches on focus, so a dropped connection costs nothing. Same approach as
 * PlayByPlayTimeline's EventSource.
 */
export const usePredictionStream = (roundId: string | undefined, enabled: boolean) => {
    const queryClient = useQueryClient();

    useEffect(() => {
        if (!enabled || !roundId || typeof EventSource === 'undefined') return;

        const es = new EventSource(predictionsApi.streamUrl(roundId));
        const refresh = () => {
            queryClient.invalidateQueries({ queryKey: predictionKeys.card(roundId) });
            queryClient.invalidateQueries({ queryKey: ['predictions', 'leaderboard'] });
        };
        es.addEventListener('predictions_updated', refresh);

        return () => {
            es.close();
        };
    }, [roundId, enabled, queryClient]);
};
