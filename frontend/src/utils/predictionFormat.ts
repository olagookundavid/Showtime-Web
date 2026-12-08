import type { PredictionMarketView, PredictionMatchView, PredictionPick } from '../types';

// Fan predictions: how times, lines and points read on screen. Pure helpers.

const LAGOS = 'Africa/Lagos';

/** "Sat 12 Dec, 5:40 PM" in league time (Lagos), whatever the visitor's own zone. */
export const formatKickoff = (iso: string): string => {
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return '';
    const day = d.toLocaleDateString('en-GB', { weekday: 'short', day: 'numeric', month: 'short', timeZone: LAGOS });
    const time = d.toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit', timeZone: LAGOS });
    return `${day}, ${time}`;
};

/** "5:40 PM" in league time. */
export const formatClock = (iso: string): string => {
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return '';
    return d.toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit', timeZone: LAGOS });
};

/** "Kicks off in 2h 10m", "Kicks off in 12m", or "" once the time has passed. */
export const kickoffCountdown = (iso: string, now: number): string => {
    const ms = new Date(iso).getTime() - now;
    if (Number.isNaN(ms) || ms <= 0) return '';
    const mins = Math.max(1, Math.round(ms / 60000));
    if (mins < 60) return `Kicks off in ${mins}m`;
    const hours = Math.floor(mins / 60);
    if (hours < 24) return `Kicks off in ${hours}h ${mins % 60}m`;
    const days = Math.floor(hours / 24);
    return `Kicks off in ${days}d ${hours % 24}h`;
};

/** "+3", or "+16" once the banker doubles it. */
export const plusPoints = (points: number): string => `+${points}`;

/** A margin band for display: "1-6" reads "1 to 6", "19+" stays. */
export const bandLabel = (band: string): string => (band.endsWith('+') ? band : band.replace('-', ' to '));

/** Whole-number percentages that add to 100 where they can, for the crowd bars. */
export const crowdShares = (crowd: Record<string, number>): { key: string; count: number; percent: number }[] => {
    const entries = Object.entries(crowd).filter(([, n]) => n > 0);
    const total = entries.reduce((sum, [, n]) => sum + n, 0);
    if (total === 0) return [];
    return entries
        .map(([key, count]) => ({ key, count, percent: Math.round((count / total) * 100) }))
        .sort((a, b) => b.count - a.count);
};

const shortName = (team: { short_name: string; name: string }): string => team.short_name || team.name;

/** The question a market asks, e.g. "Total points over/under 38.5". */
export const marketTitle = (market: PredictionMarketView, match: PredictionMatchView): string => {
    const line = market.line !== undefined ? ` ${market.line}` : '';
    switch (market.kind) {
        case 'MATCH_RESULT':
            return 'Who wins?';
        case 'TOTAL_OU':
            return `Total points, over or under${line}`;
        case 'MATCH_XP_OU':
            return `Match extra points, over or under${line}`;
        case 'TEAM_XP_OU': {
            const team = market.team_side === 'AWAY' ? match.away : match.home;
            return `${shortName(team)} extra points, over or under${line}`;
        }
        case 'FIRST_SCORE':
            return 'Who scores first?';
        case 'FIRST_TD':
            return 'First touchdown scorer';
        case 'CUSTOM':
            return market.question ?? 'Scenario';
    }
};

/** A pick in words, e.g. "Over 38.5" or "Lions by 7 to 12". */
export const pickLabel = (market: PredictionMarketView, match: PredictionMatchView, pick: PredictionPick): string => {
    const sideName = (side?: string) =>
        side === 'HOME' ? shortName(match.home) : side === 'AWAY' ? shortName(match.away) : '';
    switch (market.kind) {
        case 'MATCH_RESULT': {
            if (pick.side === 'DRAW') return 'Draw';
            const by = pick.band ? ` by ${bandLabel(pick.band)}` : '';
            return `${sideName(pick.side)} win${by}`;
        }
        case 'FIRST_SCORE':
            return pick.side === 'NONE' ? 'Nobody scores' : `${sideName(pick.side)} score first`;
        case 'FIRST_TD': {
            if (pick.player_id === 'NONE') return 'No touchdown';
            if (pick.player_id === 'OTHER') return 'Any other player';
            return market.players?.find((p) => p.id === pick.player_id)?.name ?? 'A featured player';
        }
        case 'CUSTOM':
            return pick.option ?? '';
        default: {
            const line = market.line !== undefined ? ` ${market.line}` : '';
            return `${pick.choice === 'OVER' ? 'Over' : 'Under'}${line}`;
        }
    }
};

/** What a crowd option id means for a market: HOME, OVER, NONE, a player id, OTHER... */
export const crowdOptionLabel = (market: PredictionMarketView, match: PredictionMatchView, key: string): string => {
    switch (market.kind) {
        case 'MATCH_RESULT':
            return key === 'DRAW' ? 'Draw' : key === 'HOME' ? shortName(match.home) : shortName(match.away);
        case 'FIRST_SCORE':
            return key === 'NONE' ? 'Nobody' : key === 'HOME' ? shortName(match.home) : shortName(match.away);
        case 'FIRST_TD':
            if (key === 'NONE') return 'No touchdown';
            if (key === 'OTHER') return 'Other player';
            return market.players?.find((p) => p.id === key)?.name ?? 'Player';
        case 'CUSTOM':
            return key;
        default:
            return key === 'OVER' ? 'Over' : 'Under';
    }
};
