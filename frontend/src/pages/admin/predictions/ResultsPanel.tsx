import { useQuery } from '@tanstack/react-query';
import { CheckBadgeIcon, ClockIcon, ExclamationTriangleIcon } from '@heroicons/react/24/outline';
import { PredictionMatchFacts, Spinner } from '../../../components';
import { adminPredictionKeys, adminPredictionsApi } from '../../../services';
import { formatKickoff } from '../../../utils';
import type { PredictionMatchAdmin } from '../../../types';
import { MatchResultActions } from './MatchResultActions';

const waitingClass = (days: number) =>
    days >= 5
        ? 'bg-red-50 text-red-700 border-red-200 dark:bg-red-950/40 dark:text-red-300 dark:border-red-800'
        : days >= 2
          ? 'bg-amber-50 text-amber-800 border-amber-200 dark:bg-amber-950/40 dark:text-amber-300 dark:border-amber-800'
          : 'bg-gray-100 text-gray-700 border-gray-200 dark:bg-gray-700/60 dark:text-gray-200 dark:border-gray-600';

const waitingText = (days: number) =>
    days <= 0 ? 'Finished today' : `Waiting ${days} ${days === 1 ? 'day' : 'days'}`;

const PendingMatch = ({ match }: { match: PredictionMatchAdmin }) => (
    <section className="rounded-2xl border border-gray-200 bg-white p-4 shadow-sm dark:border-gray-700 dark:bg-gray-800">
        <div className="flex flex-wrap items-start justify-between gap-2">
            <div className="min-w-0">
                <h3 className="text-base font-black text-sffl-navy dark:text-white">
                    {match.home.name} v {match.away.name}
                </h3>
                <p className="text-xs text-gray-600 dark:text-gray-300">
                    {match.round_name ? `${match.round_name} · ` : ''}
                    {formatKickoff(match.start_time)} · {match.picks} {match.picks === 1 ? 'pick' : 'picks'} on it
                </p>
            </div>
            <span className={`inline-flex items-center gap-1 rounded-md border px-2 py-0.5 text-xs font-black ${waitingClass(match.waiting_days)}`}>
                <ClockIcon className="h-3.5 w-3.5" aria-hidden="true" />
                {waitingText(match.waiting_days)}
            </span>
        </div>

        {(match.warnings ?? []).length > 0 && (
            <ul className="mt-3 space-y-1">
                {(match.warnings ?? []).map((w) => (
                    <li
                        key={w}
                        className="flex items-start gap-2 rounded-lg bg-amber-50 p-2 text-xs font-bold text-amber-800 dark:bg-amber-950/40 dark:text-amber-300"
                    >
                        <ExclamationTriangleIcon className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
                        {w}
                    </li>
                ))}
            </ul>
        )}

        <PredictionMatchFacts facts={match.facts} home={match.home} away={match.away} className="mt-3" />

        <div className="mt-3">
            <MatchResultActions match={match} />
        </div>
    </section>
);

/** Finished matches nobody has confirmed yet. Until a match is confirmed its picks stay provisional. */
export const ResultsPanel = () => {
    const { data, isLoading, isError } = useQuery({
        queryKey: adminPredictionKeys.pending,
        queryFn: adminPredictionsApi.getPendingMatches,
        refetchInterval: 60_000,
    });

    if (isLoading) return <Spinner label="Loading matches" className="py-10" />;
    if (isError) {
        return (
            <p className="rounded-xl border border-red-200 bg-red-50 p-4 text-sm font-semibold text-red-700 dark:border-red-800 dark:bg-red-950/30 dark:text-red-300">
                Could not load the matches waiting for results.
            </p>
        );
    }
    const matches = data ?? [];
    if (matches.length === 0) {
        return (
            <div className="rounded-2xl border border-dashed border-gray-300 p-10 text-center dark:border-gray-600">
                <CheckBadgeIcon className="mx-auto h-8 w-8 text-emerald-600" aria-hidden="true" />
                <p className="mt-2 text-base font-black text-sffl-navy dark:text-white">Nothing is waiting</p>
                <p className="mt-1 text-sm text-gray-600 dark:text-gray-300">
                    Every finished match in a round has had its results confirmed. New ones show up here when a match is marked finished.
                </p>
            </div>
        );
    }
    return (
        <div className="space-y-3">
            <p className="text-sm text-gray-700 dark:text-gray-300">
                These matches are finished but their prediction results are not confirmed. Confirm each one once its stats are fully entered. Until then fans only see provisional verdicts and nothing reaches the leaderboard.
            </p>
            {matches.map((m) => (
                <PendingMatch key={m.match_id} match={m} />
            ))}
        </div>
    );
};
