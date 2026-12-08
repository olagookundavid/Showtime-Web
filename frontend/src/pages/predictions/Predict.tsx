import { useEffect } from 'react';
import { useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { ChartBarIcon, QuestionMarkCircleIcon, TicketIcon } from '@heroicons/react/24/outline';
import { PageHeader, PredictionRoundStatusBadge, Select, Spinner, Tabs } from '../../components';
import { useAuth } from '../../contexts';
import { usePredictionStream } from '../../hooks';
import { predictionKeys, predictionsApi } from '../../services';
import type { PredictionRoundSummary } from '../../types';
import { HowItWorks } from './HowItWorks';
import { PredictCardView } from './PredictCardView';
import { PredictLeaderboard } from './PredictLeaderboard';

type Tab = 'picks' | 'leaderboard' | 'how';

const TABS = [
    { value: 'picks' as const, label: 'My picks', icon: TicketIcon },
    { value: 'leaderboard' as const, label: 'Leaderboard', icon: ChartBarIcon },
    { value: 'how' as const, label: 'How it works', icon: QuestionMarkCircleIcon },
];

/** The newest open round, else the newest round. The list comes back newest first. */
const defaultRound = (rounds: PredictionRoundSummary[]): PredictionRoundSummary | undefined =>
    rounds.find((r) => r.status === 'OPEN') ?? rounds[0];

const NO_ROUNDS: PredictionRoundSummary[] = [];

/** /predict and /predict/:roundId. Free to enter; anyone can look, saving needs an account. */
export const Predict = () => {
    const { roundId: routeRoundId } = useParams<{ roundId: string }>();
    const [searchParams, setSearchParams] = useSearchParams();
    const navigate = useNavigate();
    const { user, isLoading: authLoading } = useAuth();

    useEffect(() => {
        document.title = 'Predict: free fan predictions — Showtime';
    }, []);

    const tabParam = searchParams.get('tab');
    const tab: Tab = tabParam === 'leaderboard' || tabParam === 'how' ? tabParam : 'picks';
    const setTab = (next: Tab) => {
        const params = new URLSearchParams(searchParams);
        if (next === 'picks') params.delete('tab');
        else params.set('tab', next);
        setSearchParams(params, { replace: true });
    };

    const roundsQuery = useQuery({
        queryKey: predictionKeys.rounds,
        queryFn: predictionsApi.getRounds,
        refetchInterval: 60_000,
        refetchOnWindowFocus: true,
    });
    const rounds = roundsQuery.data ?? NO_ROUNDS;
    const activeId = routeRoundId ?? defaultRound(rounds)?.id;
    const activeRound = rounds.find((r) => r.id === activeId);

    const cardKey = [...predictionKeys.card(activeId ?? ''), user?.id ?? 'anon'];
    const cardQuery = useQuery({
        queryKey: cardKey,
        queryFn: () => predictionsApi.getCard(activeId as string),
        enabled: !!activeId && !authLoading,
        // Results are not real-time: poll as a fallback to the event stream, and
        // refetch when the fan comes back to the tab.
        refetchInterval: 30_000,
        refetchOnWindowFocus: true,
    });
    const card = cardQuery.data;
    const shownRound = activeRound ?? card?.round;

    // Only listen while some match on the card is still waiting on results.
    const waitingOnResults = !!card && card.matches.some((m) => !m.facts.confirmed && !m.facts.voided);
    usePredictionStream(activeId, waitingOnResults);

    const selectRound = (id: string) => navigate({ pathname: `/predict/${id}`, search: searchParams.toString() });

    let body: React.ReactNode;
    if (roundsQuery.isLoading || (!!activeId && cardQuery.isLoading)) {
        body = <Spinner label="Loading the card" className="py-16" />;
    } else if (roundsQuery.isError || cardQuery.isError) {
        body = (
            <div className="rounded-2xl border border-red-200 bg-red-50 p-6 text-center text-sm font-semibold text-red-700 dark:border-red-800 dark:bg-red-950/30 dark:text-red-300">
                We could not load this round. Check your connection and try again in a moment.
            </div>
        );
    } else if (!activeId || !card) {
        body = (
            <div className="rounded-2xl border border-dashed border-gray-300 p-10 text-center dark:border-gray-600">
                <p className="text-base font-black text-sffl-navy dark:text-white">No prediction rounds yet</p>
                <p className="mt-1 text-sm text-gray-600 dark:text-gray-300">
                    A new card opens before each match day. It is free to play, so check back soon.
                </p>
            </div>
        );
    } else if (tab === 'leaderboard') {
        body = <PredictLeaderboard roundId={activeId} roundName={card.round.name} />;
    } else if (tab === 'how') {
        body = <HowItWorks />;
    } else {
        body = <PredictCardView key={activeId} card={card} cardKey={cardKey} />;
    }

    return (
        <div className="space-y-4 md:space-y-8">
            {/* Full-bleed hero, same technique as FantasyLayout. */}
            <div className="relative -mt-3 w-[var(--viewport-w)] ml-[calc(50%_-_var(--viewport-w)/2)] md:-mt-8">
                <PageHeader
                    eyebrow="Free to play"
                    title="Predict"
                    subtitle="Call the winners, pick your bonuses and bank your best call. Free to enter, about 2 minutes."
                />
            </div>

            <div className="mx-auto w-full max-w-3xl space-y-4">
                {rounds.length > 0 && (
                    <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
                        <div className="flex min-w-0 items-center gap-2">
                            <h2 className="truncate text-lg font-black text-sffl-navy dark:text-white">
                                {shownRound?.name ?? 'Round'}
                            </h2>
                            {shownRound && <PredictionRoundStatusBadge status={shownRound.status} />}
                        </div>
                        {rounds.length > 1 && (
                            <Select
                                aria-label="Choose a round"
                                className="w-full sm:w-64"
                                value={activeId ?? ''}
                                onChange={(e) => selectRound(e.target.value)}
                            >
                                {rounds.map((r) => (
                                    <option key={r.id} value={r.id}>
                                        {r.name}
                                        {r.status === 'CLOSED' ? ' (closed)' : ''}
                                    </option>
                                ))}
                            </Select>
                        )}
                    </div>
                )}

                <Tabs items={TABS} value={tab} onChange={setTab} aria-label="Predict sections" fill />

                {body}
            </div>
        </div>
    );
};
