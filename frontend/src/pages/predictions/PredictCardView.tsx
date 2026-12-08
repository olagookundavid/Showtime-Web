import { useEffect, useMemo, useState } from 'react';
import { useLocation } from 'react-router-dom';
import { useMutation, useQueryClient, type QueryKey } from '@tanstack/react-query';
import toast from 'react-hot-toast';
import { InformationCircleIcon, SparklesIcon } from '@heroicons/react/24/outline';
import { AuthRequiredDialog } from '../../components';
import { useAuth } from '../../contexts';
import { useNow } from '../../hooks';
import { predictionsApi } from '../../services';
import {
    applyEdits,
    buildSaveRequest,
    changeBanker,
    changePick,
    formatClock,
    formatKickoff,
    getApiErrorMessage,
    isDirty,
    parseTiebreaker,
    savedTiebreakerText,
    serverDraft,
    tally,
    validateCard,
} from '../../utils';
import type { DraftEdits } from '../../utils';
import type { PredictionCard, PredictionPick } from '../../types';
import { CardMeter } from './CardMeter';
import { FixtureCard } from './FixtureCard';
import { TiebreakerInput } from './TiebreakerInput';

interface Props {
    card: PredictionCard;
    /** Where the card lives in the query cache, so a save can replace it. */
    cardKey: QueryKey;
}

interface Stash {
    edits: DraftEdits;
    tiebreaker: string | null;
}

const stashKey = (roundId: string) => `predict-draft:${roundId}`;

/** Picks made while signed out, kept across the sign-in round trip so nobody has to start again. */
const readStash = (roundId: string): Stash | null => {
    try {
        const raw = window.sessionStorage.getItem(stashKey(roundId));
        return raw ? (JSON.parse(raw) as Stash) : null;
    } catch {
        return null;
    }
};

/**
 * One round's card. Keeps the fan's edits on top of what the server sent
 * (`mine`), so a refetch while they are mid-pick never wipes their changes, and
 * saves the whole card in one go. Render it with `key={roundId}`.
 */
export const PredictCardView = ({ card, cardKey }: Props) => {
    const { isAuthenticated } = useAuth();
    const location = useLocation();
    const queryClient = useQueryClient();
    const now = useNow();
    const roundId = card.round.id;

    const [stash] = useState(() => readStash(roundId));
    const [edits, setEdits] = useState<DraftEdits>(stash?.edits ?? {});
    const [tbEdit, setTbEdit] = useState<string | null>(stash?.tiebreaker ?? null);
    const [saveError, setSaveError] = useState<string | null>(null);
    const [authPrompt, setAuthPrompt] = useState(false);

    // The stash has done its job once it has been read into state. (Removed here,
    // not while reading, so React's double-invoked initialisers both see it.)
    useEffect(() => {
        try {
            window.sessionStorage.removeItem(stashKey(roundId));
        } catch {
            // Nothing to clean up.
        }
    }, [roundId]);

    const base = useMemo(() => serverDraft(card), [card]);
    const draft = useMemo(() => applyEdits(card, base, edits), [card, base, edits]);
    const counts = useMemo(() => tally(card, draft), [card, draft]);
    const problems = useMemo(() => validateCard(card, draft), [card, draft]);
    const tbText = tbEdit ?? savedTiebreakerText(card);
    const tbParsed = parseTiebreaker(tbText);
    const tbError = tbParsed.ok ? undefined : tbParsed.message;
    const dirty = isDirty(card, base, draft, tbText);
    const canEdit = card.matches.some((m) => !m.locked);
    const anyLocked = card.matches.some((m) => m.locked);

    // A fan with unsaved picks who closes the tab deserves a nudge.
    useEffect(() => {
        if (!dirty || !isAuthenticated) return;
        const warn = (e: BeforeUnloadEvent) => e.preventDefault();
        window.addEventListener('beforeunload', warn);
        return () => window.removeEventListener('beforeunload', warn);
    }, [dirty, isAuthenticated]);

    const save = useMutation({
        mutationFn: () => predictionsApi.saveCard(roundId, buildSaveRequest(card, draft, tbText)),
        onSuccess: (saved) => {
            queryClient.setQueryData(cardKey, saved);
            setEdits({});
            setTbEdit(null);
            setSaveError(null);
            toast.success('Picks saved');
        },
        onError: (err) => {
            const message = getApiErrorMessage(err, 'We could not save your picks. Try again.');
            setSaveError(message);
            toast.error(message);
        },
    });

    const onPick = (marketId: string, pick: PredictionPick | null) => {
        const result = changePick(card, draft, marketId, pick);
        if (!result.ok) {
            toast.error(result.message);
            return;
        }
        setSaveError(null);
        setEdits((prev) => ({ ...prev, [marketId]: result.value }));
    };

    const onBanker = (marketId: string, on: boolean) => {
        const result = changeBanker(card, draft, marketId, on);
        if (!result.ok) {
            toast.error(result.message);
            return;
        }
        setSaveError(null);
        setEdits((prev) => ({ ...prev, ...result.value }));
    };

    const onSave = () => {
        if (!isAuthenticated) {
            try {
                window.sessionStorage.setItem(stashKey(roundId), JSON.stringify({ edits, tiebreaker: tbEdit } satisfies Stash));
            } catch {
                // Private mode: they just start again after signing in.
            }
            setAuthPrompt(true);
            return;
        }
        if (tbError) {
            setSaveError(tbError);
            return;
        }
        save.mutate();
    };

    return (
        <div className="space-y-4">
            <div className="flex items-start gap-3 rounded-2xl border border-emerald-200 bg-emerald-50 p-3 text-sm dark:border-emerald-800 dark:bg-emerald-950/30 sm:p-4">
                <SparklesIcon className="mt-0.5 h-5 w-5 shrink-0 text-emerald-700 dark:text-emerald-300" aria-hidden="true" />
                <div className="min-w-0">
                    <p className="font-black text-emerald-900 dark:text-emerald-200">Free to enter. No entry fee, ever.</p>
                    <p className="text-xs text-emerald-800 dark:text-emerald-300">
                        Pick a winner for each match, choose {card.bonus_picks} bonus picks and bank your best call. It takes about 2 minutes.
                    </p>
                </div>
            </div>

            <p className="flex items-start gap-1.5 text-xs font-semibold text-gray-600 dark:text-gray-300">
                <InformationCircleIcon className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
                <span>
                    Results update as match stats are entered. Updated {formatClock(card.generated_at)}.
                </span>
            </p>

            {card.matches.length === 0 && (
                <div className="rounded-2xl border border-dashed border-gray-300 p-8 text-center text-sm font-semibold text-gray-500 dark:border-gray-600 dark:text-gray-400">
                    No matches on this card yet. Check back soon.
                </div>
            )}

            {card.round.closes_at && (
                <p className="rounded-xl bg-sffl-navy/5 px-3 py-2 text-sm font-semibold text-sffl-navy dark:bg-white/10 dark:text-white">
                    {now >= new Date(card.round.closes_at).getTime() || !card.round.accepting_picks
                        ? `Picks closed ${formatKickoff(card.round.closes_at)}.`
                        : `Picks close ${formatKickoff(card.round.closes_at)}. After that nothing can be changed.`}
                </p>
            )}

            {card.matches.map((match) => (
                <FixtureCard
                    key={match.match_id}
                    match={match}
                    draft={draft}
                    now={now}
                    bankerMultiplier={card.points.banker_multiplier}
                    bonusUsed={counts.bonusUsed}
                    bonusAllowed={counts.bonusAllowed}
                    onPick={onPick}
                    onBanker={onBanker}
                />
            ))}

            {card.tiebreaker && (
                <TiebreakerInput
                    tiebreaker={card.tiebreaker}
                    text={tbText}
                    error={tbError}
                    onChange={(text) => {
                        setSaveError(null);
                        setTbEdit(text);
                    }}
                />
            )}

            <CardMeter
                tally={counts}
                me={card.me}
                canEdit={canEdit}
                signedIn={isAuthenticated}
                dirty={dirty}
                problems={problems}
                saving={save.isPending}
                saveError={saveError}
                showTotals={anyLocked}
                onSave={onSave}
            />

            <AuthRequiredDialog
                open={authPrompt}
                onClose={() => setAuthPrompt(false)}
                returnUrl={`${location.pathname}${location.search}`}
                actionText="save your predictions"
                closeLabel="Keep picking"
            />
        </div>
    );
};
