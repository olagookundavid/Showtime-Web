import api from './client';
import { API_URL } from '../constants';
import type {
    ConfirmResultsRequest,
    CreatePredictionRoundRequest,
    GenerateMarketsRequest,
    PredictionAdminRound,
    PredictionCard,
    PredictionLeaderboard,
    PredictionMarketRequest,
    PredictionMatchAdmin,
    PredictionMatchOption,
    PredictionPlayerOption,
    PredictionPointsInfo,
    PredictionRoundSummary,
    PredictionSettings,
    SaveCardRequest,
    UpdatePredictionRoundRequest,
    VoidMatchRequest,
} from '../types';

// Fan predictions. Public routes live under /predictions, admin routes under
// /admin/predictions (feature "predictions"). See backend/internal/dto/prediction.go.

/**
 * The contract documents bare bodies (`PredictionCard`, `[]PredictionRoundSummary`),
 * but most other endpoints wrap theirs as `{ data: ... }`. Accept both, so the page
 * works whichever way the handlers answer. No prediction body has a lone `data` key.
 */
const unwrap = <T>(body: unknown): T => {
    if (body && typeof body === 'object' && !Array.isArray(body)) {
        const keys = Object.keys(body);
        if (keys.length === 1 && keys[0] === 'data') return (body as { data: T }).data;
    }
    return body as T;
};

/** Go encodes a nil slice as null; the pages want an array. */
const list = <T>(body: unknown): T[] => unwrap<T[] | null>(body) ?? [];

export const predictionKeys = {
    all: ['predictions'] as const,
    rounds: ['predictions', 'rounds'] as const,
    card: (roundId: string) => ['predictions', 'card', roundId] as const,
    leaderboard: (roundId: string | null, eligibleOnly: boolean) =>
        ['predictions', 'leaderboard', roundId ?? 'season', eligibleOnly] as const,
    points: ['predictions', 'points'] as const,
};

export const adminPredictionKeys = {
    all: ['adminPredictions'] as const,
    rounds: ['adminPredictions', 'rounds'] as const,
    round: (roundId: string) => ['adminPredictions', 'round', roundId] as const,
    pending: ['adminPredictions', 'pending'] as const,
    eventDayMatches: (eventDayId: string) => ['adminPredictions', 'eventDayMatches', eventDayId] as const,
    settings: ['adminPredictions', 'settings'] as const,
};

export const predictionsApi = {
    getRounds: async (): Promise<PredictionRoundSummary[]> => {
        const res = await api.get('/predictions/rounds');
        return list<PredictionRoundSummary>(res.data);
    },

    getCard: async (roundId: string): Promise<PredictionCard> => {
        const res = await api.get(`/predictions/rounds/${roundId}`);
        return unwrap<PredictionCard>(res.data);
    },

    /** Replaces the fan's picks on every unlocked market. Needs sign-in and a verified email. */
    saveCard: async (roundId: string, body: SaveCardRequest): Promise<PredictionCard> => {
        const res = await api.put(`/predictions/rounds/${roundId}/card`, body);
        return unwrap<PredictionCard>(res.data);
    },

    /** One round's table, or the season table when `roundId` is null. */
    getLeaderboard: async (
        roundId: string | null,
        opts: { limit?: number; eligibleOnly?: boolean } = {},
    ): Promise<PredictionLeaderboard> => {
        const path = roundId ? `/predictions/rounds/${roundId}/leaderboard` : '/predictions/leaderboard';
        const res = await api.get(path, {
            params: {
                limit: opts.limit,
                eligible_only: opts.eligibleOnly ? true : undefined,
            },
        });
        const board = unwrap<PredictionLeaderboard>(res.data);
        return { ...board, rows: board.rows ?? [] };
    },

    getPoints: async (): Promise<PredictionPointsInfo> => {
        const res = await api.get('/predictions/points');
        return unwrap<PredictionPointsInfo>(res.data);
    },

    /** Server-sent events URL; event `predictions_updated` says "refetch the card". */
    streamUrl: (roundId: string): string => `${API_URL}/predictions/rounds/${roundId}/stream`,
};

export const adminPredictionsApi = {
    getRounds: async (): Promise<PredictionRoundSummary[]> => {
        const res = await api.get('/admin/predictions/rounds');
        return list<PredictionRoundSummary>(res.data);
    },
    createRound: async (body: CreatePredictionRoundRequest): Promise<PredictionAdminRound> => {
        const res = await api.post('/admin/predictions/rounds', body);
        return unwrap<PredictionAdminRound>(res.data);
    },
    getRound: async (roundId: string): Promise<PredictionAdminRound> => {
        const res = await api.get(`/admin/predictions/rounds/${roundId}`);
        return unwrap<PredictionAdminRound>(res.data);
    },
    updateRound: async (roundId: string, body: UpdatePredictionRoundRequest): Promise<PredictionAdminRound> => {
        const res = await api.put(`/admin/predictions/rounds/${roundId}`, body);
        return unwrap<PredictionAdminRound>(res.data);
    },
    /** Only while the round has no picks. */
    deleteRound: async (roundId: string): Promise<void> => {
        await api.delete(`/admin/predictions/rounds/${roundId}`);
    },
    generateMarkets: async (roundId: string, body: GenerateMarketsRequest): Promise<PredictionAdminRound> => {
        const res = await api.post(`/admin/predictions/rounds/${roundId}/generate`, body);
        return unwrap<PredictionAdminRound>(res.data);
    },
    createMarket: async (roundId: string, body: PredictionMarketRequest): Promise<PredictionAdminRound> => {
        const res = await api.post(`/admin/predictions/rounds/${roundId}/markets`, body);
        return unwrap<PredictionAdminRound>(res.data);
    },
    updateMarket: async (marketId: string, body: PredictionMarketRequest): Promise<PredictionAdminRound> => {
        const res = await api.put(`/admin/predictions/markets/${marketId}`, body);
        return unwrap<PredictionAdminRound>(res.data);
    },
    /** CUSTOM scenarios: record which option came true ('' clears it). Works after fans have picked. */
    setMarketAnswer: async (marketId: string, answer: string): Promise<PredictionAdminRound> => {
        const res = await api.put(`/admin/predictions/markets/${marketId}/answer`, { answer });
        return unwrap<PredictionAdminRound>(res.data);
    },
    /** Only while the market has no picks. */
    deleteMarket: async (marketId: string): Promise<PredictionAdminRound> => {
        const res = await api.delete(`/admin/predictions/markets/${marketId}`);
        return unwrap<PredictionAdminRound>(res.data);
    },
    publishRound: async (roundId: string): Promise<PredictionAdminRound> => {
        const res = await api.post(`/admin/predictions/rounds/${roundId}/publish`);
        return unwrap<PredictionAdminRound>(res.data);
    },
    closeRound: async (roundId: string): Promise<PredictionAdminRound> => {
        const res = await api.post(`/admin/predictions/rounds/${roundId}/close`);
        return unwrap<PredictionAdminRound>(res.data);
    },
    confirmResults: async (matchId: string, body: ConfirmResultsRequest): Promise<PredictionMatchAdmin> => {
        const res = await api.post(`/admin/predictions/matches/${matchId}/confirm`, body);
        return unwrap<PredictionMatchAdmin>(res.data);
    },
    voidMatch: async (matchId: string, body: VoidMatchRequest): Promise<PredictionMatchAdmin> => {
        const res = await api.post(`/admin/predictions/matches/${matchId}/void`, body);
        return unwrap<PredictionMatchAdmin>(res.data);
    },
    getPendingMatches: async (): Promise<PredictionMatchAdmin[]> => {
        const res = await api.get('/admin/predictions/matches/pending');
        return list<PredictionMatchAdmin>(res.data);
    },
    getEventDayMatches: async (eventDayId: string): Promise<PredictionMatchOption[]> => {
        const res = await api.get(`/admin/predictions/event-days/${eventDayId}/matches`);
        return list<PredictionMatchOption>(res.data);
    },
    /** The match's team sheets (home, then away). Gated by the predictions feature, not matches. */
    getMatchPlayers: async (matchId: string): Promise<PredictionPlayerOption[]> => {
        const res = await api.get(`/admin/predictions/matches/${matchId}/players`);
        return list<PredictionPlayerOption>(res.data);
    },
    getSettings: async (): Promise<PredictionSettings> => {
        const res = await api.get('/admin/predictions/settings');
        return unwrap<PredictionSettings>(res.data);
    },
    updateSettings: async (body: PredictionSettings): Promise<PredictionSettings> => {
        const res = await api.put('/admin/predictions/settings', body);
        return unwrap<PredictionSettings>(res.data);
    },
};
