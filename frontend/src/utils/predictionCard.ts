import type {
    PredictionCard,
    PredictionKind,
    PredictionMarketView,
    PredictionMatchView,
    PredictionPick,
    SaveCardRequest,
} from '../types';

// Fan predictions: the rules of a Predict card, as pure functions.
//
// No React and no network in here. The page keeps two things: the card the
// server sent, and `edits`, what the fan has changed on top of it. Everything
// below turns those into a draft, enforces the limits and builds the save
// request. The server is still the authority; these rules exist so the page can
// stop a fan before they hit an error, and mirror domain.ValidateCard.
//
// Rules:
//   - one pick per market, and one winner (MATCH_RESULT) pick per fixture;
//   - exactly `bonus_picks` bonus (non-MATCH_RESULT) picks, at most that many;
//   - at most `bankers` bankers, and a banker needs a pick to sit on;
//   - a locked market (its match has kicked off) can't change, but its pick still
//     counts toward the bonus and banker allowance;
//   - the margin band is optional and only makes sense after HOME or AWAY.

/** One pick as the page holds it. */
export interface DraftPick {
    pick: PredictionPick;
    banker: boolean;
}

/** Every pick on the card by market id, locked markets included. */
export type Draft = Record<string, DraftPick>;

/** What the fan changed on top of the server's picks: a new pick, or null for "removed". */
export type DraftEdits = Record<string, DraftPick | null>;

export interface CardTally {
    bonusUsed: number;
    bonusAllowed: number;
    bankerUsed: number;
    bankerAllowed: number;
    winnersPicked: number;
    winnersTotal: number;
    picksMade: number;
}

export type ChangeResult<T> = { ok: true; value: T } | { ok: false; message: string };

export const MARGIN_BANDS = ['1-6', '7-12', '13-18', '19+'] as const;

/** The tie-breaker is a combined score; nobody needs more than this. */
export const MAX_TIEBREAKER = 999;

export const isMatchResultKind = (kind: PredictionKind): boolean => kind === 'MATCH_RESULT';

/** Does this pick answer the question? An empty pick is not a pick. */
export const isPickMade = (kind: PredictionKind, pick: PredictionPick | undefined): boolean => {
    if (!pick) return false;
    switch (kind) {
        case 'MATCH_RESULT':
            return pick.side === 'HOME' || pick.side === 'AWAY' || pick.side === 'DRAW';
        case 'FIRST_SCORE':
            return pick.side === 'HOME' || pick.side === 'AWAY' || pick.side === 'NONE';
        case 'TOTAL_OU':
        case 'MATCH_XP_OU':
        case 'TEAM_XP_OU':
            return pick.choice === 'OVER' || pick.choice === 'UNDER';
        case 'FIRST_TD':
            return !!pick.player_id;
        case 'CUSTOM':
            return !!pick.option;
    }
};

/** A pick with only the fields its kind uses, so equal answers compare equal. */
const normalise = (kind: PredictionKind, pick: PredictionPick): PredictionPick => {
    switch (kind) {
        case 'MATCH_RESULT':
            return pick.side === 'DRAW' || !pick.band
                ? { side: pick.side }
                : { side: pick.side, band: pick.band };
        case 'FIRST_SCORE':
            return { side: pick.side };
        case 'FIRST_TD':
            return { player_id: pick.player_id };
        case 'CUSTOM':
            return { option: pick.option };
        default:
            return { choice: pick.choice };
    }
};

const sameDraftPick = (kind: PredictionKind, a: DraftPick | undefined, b: DraftPick | undefined): boolean => {
    if (!a || !b) return !a && !b;
    if (a.banker !== b.banker) return false;
    const x = normalise(kind, a.pick);
    const y = normalise(kind, b.pick);
    return x.side === y.side && x.band === y.band && x.choice === y.choice && x.player_id === y.player_id && x.option === y.option;
};

/** Every market on the card with the match it belongs to. */
const allMarkets = (card: PredictionCard): { match: PredictionMatchView; market: PredictionMarketView }[] =>
    card.matches.flatMap((match) => match.markets.map((market) => ({ match, market })));

/** The fan's saved picks, straight from `mine`. */
export const serverDraft = (card: PredictionCard): Draft => {
    const draft: Draft = {};
    for (const { market } of allMarkets(card)) {
        if (market.mine) draft[market.id] = { pick: market.mine.pick, banker: market.mine.banker };
    }
    return draft;
};

/** The saved picks with the fan's edits laid over the unlocked markets. */
export const applyEdits = (card: PredictionCard, base: Draft, edits: DraftEdits): Draft => {
    const draft: Draft = { ...base };
    for (const { match, market } of allMarkets(card)) {
        if (match.locked || !(market.id in edits)) continue;
        const edit = edits[market.id];
        if (edit) draft[market.id] = edit;
        else delete draft[market.id];
    }
    return draft;
};

/** Allowances come from the card itself so a signed-out visitor sees them too. */
export const allowances = (card: PredictionCard) => ({
    bonus: card.me?.bonus_allowed ?? card.bonus_picks,
    bankers: card.me?.banker_allowed ?? card.bankers,
});

export const tally = (card: PredictionCard, draft: Draft): CardTally => {
    const { bonus, bankers } = allowances(card);
    let bonusUsed = 0;
    let bankerUsed = 0;
    let winnersPicked = 0;
    let picksMade = 0;
    let winnersTotal = 0;
    for (const { market } of allMarkets(card)) {
        if (isMatchResultKind(market.kind)) winnersTotal++;
        const d = draft[market.id];
        if (!d || !isPickMade(market.kind, d.pick)) continue;
        picksMade++;
        if (isMatchResultKind(market.kind)) winnersPicked++;
        else bonusUsed++;
        if (d.banker) bankerUsed++;
    }
    return {
        bonusUsed,
        bonusAllowed: bonus,
        bankerUsed,
        bankerAllowed: bankers,
        winnersPicked,
        winnersTotal,
        picksMade,
    };
};

const findMarket = (card: PredictionCard, marketId: string) =>
    allMarkets(card).find((x) => x.market.id === marketId);

/**
 * Set (or with `null`, remove) the pick on one market. Refuses a locked market, a
 * pick that doesn't answer the question, and a new bonus pick once the allowance
 * is used. Changing an existing bonus pick is always allowed. A banker stays on
 * its market when the answer changes, and goes when the pick is removed.
 */
export const changePick = (
    card: PredictionCard,
    draft: Draft,
    marketId: string,
    next: PredictionPick | null,
): ChangeResult<DraftPick | null> => {
    const found = findMarket(card, marketId);
    if (!found) return { ok: false, message: 'That question is no longer on this card.' };
    const { match, market } = found;
    if (match.locked) return { ok: false, message: 'This match has kicked off, so its picks are locked.' };

    if (next === null) return { ok: true, value: null };
    if (!isPickMade(market.kind, next)) return { ok: false, message: 'Choose an option first.' };

    const current = draft[market.id];
    const alreadyPicked = !!current && isPickMade(market.kind, current.pick);
    if (market.is_bonus && !alreadyPicked) {
        const t = tally(card, draft);
        if (t.bonusUsed >= t.bonusAllowed) {
            return {
                ok: false,
                message: `You've used all ${t.bonusAllowed} bonus picks. Remove one to pick another.`,
            };
        }
    }
    return {
        ok: true,
        value: { pick: normalise(market.kind, next), banker: current?.banker ?? false },
    };
};

/**
 * Turn the banker on or off for one market. It needs a pick to sit on. With one
 * banker allowed, turning it on elsewhere moves it; with more, it refuses at the
 * cap. A banker on a locked market is fixed and can't be moved. Returns every
 * edit to apply.
 */
export const changeBanker = (
    card: PredictionCard,
    draft: Draft,
    marketId: string,
    on: boolean,
): ChangeResult<DraftEdits> => {
    const found = findMarket(card, marketId);
    if (!found) return { ok: false, message: 'That question is no longer on this card.' };
    const { match, market } = found;
    if (match.locked) return { ok: false, message: 'This match has kicked off, so its picks are locked.' };
    const current = draft[market.id];
    if (!current || !isPickMade(market.kind, current.pick)) {
        return { ok: false, message: 'Make a pick first, then bank it.' };
    }
    if (!on) return { ok: true, value: { [market.id]: { ...current, banker: false } } };
    if (current.banker) return { ok: true, value: {} };

    const t = tally(card, draft);
    const edits: DraftEdits = { [market.id]: { ...current, banker: true } };
    if (t.bankerUsed < t.bankerAllowed) return { ok: true, value: edits };

    // At the cap. Move the banker if there's exactly one and it isn't locked.
    const holders = allMarkets(card).filter(({ market: m }) => draft[m.id]?.banker);
    const movable = holders.filter(({ match: mm }) => !mm.locked);
    if (t.bankerAllowed === 1 && holders.length === 1 && movable.length === 1) {
        const from = movable[0].market.id;
        edits[from] = { ...draft[from], banker: false };
        return { ok: true, value: edits };
    }
    return {
        ok: false,
        message:
            t.bankerAllowed === 1
                ? 'Your banker is on a locked match and cannot move.'
                : `You've used all ${t.bankerAllowed} bankers. Remove one first.`,
    };
};

/** What's wrong with the card as it stands, in words a fan can act on. Empty means it can be saved. */
export const validateCard = (card: PredictionCard, draft: Draft): string[] => {
    const t = tally(card, draft);
    const problems: string[] = [];
    if (t.bonusUsed > t.bonusAllowed) {
        problems.push(`You have ${t.bonusUsed} bonus picks and the limit is ${t.bonusAllowed}. Remove ${t.bonusUsed - t.bonusAllowed}.`);
    }
    if (t.bankerUsed > t.bankerAllowed) {
        problems.push(`You have ${t.bankerUsed} bankers and the limit is ${t.bankerAllowed}.`);
    }
    return problems;
};

/** Parses the tie-breaker box. Blank is fine (no guess); otherwise a whole number from 0 to 999. */
export const parseTiebreaker = (text: string): ChangeResult<number | null> => {
    const trimmed = text.trim();
    if (trimmed === '') return { ok: true, value: null };
    if (!/^\d+$/.test(trimmed)) return { ok: false, message: 'Enter a whole number, like 38.' };
    const n = Number(trimmed);
    if (n > MAX_TIEBREAKER) return { ok: false, message: `Enter a number up to ${MAX_TIEBREAKER}.` };
    return { ok: true, value: n };
};

/** The tie-breaker value as saved on the server, as text for the input. */
export const savedTiebreakerText = (card: PredictionCard): string => {
    const saved = card.me?.tiebreaker_total;
    return saved === null || saved === undefined ? '' : String(saved);
};

/** Has the fan changed anything the server would care about? Locked markets never count. */
export const isDirty = (
    card: PredictionCard,
    base: Draft,
    draft: Draft,
    tiebreakerText: string,
): boolean => {
    for (const { match, market } of allMarkets(card)) {
        if (match.locked) continue;
        if (!sameDraftPick(market.kind, base[market.id], draft[market.id])) return true;
    }
    if (card.tiebreaker && !card.tiebreaker.locked) {
        const parsed = parseTiebreaker(tiebreakerText);
        const saved = card.me?.tiebreaker_total ?? null;
        if (!parsed.ok) return true;
        if (parsed.value !== saved) return true;
    }
    return false;
};

/**
 * The body for PUT /rounds/:id/card: every made pick on an UNLOCKED market. A
 * market left out is removed on the server, and locked markets are left alone by
 * it, so they are never sent. When the tie-breaker has locked, its saved value is
 * sent back unchanged. A tie-breaker that doesn't parse is sent as no guess; the
 * page blocks saving before that happens.
 */
export const buildSaveRequest = (
    card: PredictionCard,
    draft: Draft,
    tiebreakerText: string,
): SaveCardRequest => {
    const picks: SaveCardRequest['picks'] = [];
    for (const { match, market } of allMarkets(card)) {
        if (match.locked) continue;
        const d = draft[market.id];
        if (!d || !isPickMade(market.kind, d.pick)) continue;
        picks.push({ market_id: market.id, pick: normalise(market.kind, d.pick), banker: d.banker });
    }
    let tiebreaker: number | null;
    if (!card.tiebreaker || card.tiebreaker.locked) {
        tiebreaker = card.me?.tiebreaker_total ?? null;
    } else {
        const parsed = parseTiebreaker(tiebreakerText);
        tiebreaker = parsed.ok ? parsed.value : null;
    }
    return { picks, tiebreaker_total: tiebreaker };
};
