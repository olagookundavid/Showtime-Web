import { CheckBadgeIcon, ExclamationTriangleIcon, InformationCircleIcon } from '@heroicons/react/24/outline';
import { formatClock } from '../../utils';
import type { PredictionMatchFacts as Facts, PredictionTeam } from '../../types';

interface Props {
    facts: Facts;
    home: PredictionTeam;
    away: PredictionTeam;
    className?: string;
}

const Stat = ({ label, value }: { label: string; value: string }) => (
    <div className="min-w-0">
        <dt className="text-[10px] font-bold text-gray-500 dark:text-gray-400">{label}</dt>
        <dd className="truncate text-sm font-black text-sffl-navy dark:text-white">{value}</dd>
    </div>
);

/**
 * What the system knows about a match right now. Stats are entered during or
 * after the match, so this is "as entered so far", never a live feed. Used on the
 * fan card and in the admin's results list.
 */
export const PredictionMatchFacts = ({ facts, home, away, className = '' }: Props) => {
    const hasScore = facts.home_score !== null && facts.away_score !== null;
    const side = (s: string) => (s === 'HOME' ? home.short_name || home.name : s === 'AWAY' ? away.short_name || away.name : '');

    return (
        <div className={`rounded-xl border border-gray-200 bg-gray-50 p-3 dark:border-gray-700 dark:bg-gray-900/40 ${className}`}>
            <div className="flex flex-wrap items-center gap-2">
                {facts.voided ? (
                    <span className="inline-flex items-center gap-1 rounded-md border border-gray-300 bg-gray-100 px-2 py-0.5 text-[11px] font-black text-gray-700 dark:border-gray-600 dark:bg-gray-700 dark:text-gray-200">
                        <ExclamationTriangleIcon className="w-3.5 h-3.5" aria-hidden="true" />
                        Match void
                    </span>
                ) : facts.confirmed ? (
                    <span className="inline-flex items-center gap-1 rounded-md border border-emerald-200 bg-emerald-50 px-2 py-0.5 text-[11px] font-black text-emerald-700 dark:border-emerald-800 dark:bg-emerald-950/40 dark:text-emerald-300">
                        <CheckBadgeIcon className="w-3.5 h-3.5" aria-hidden="true" />
                        Results confirmed
                    </span>
                ) : (
                    <span className="inline-flex items-center gap-1 rounded-md border border-amber-200 bg-amber-50 px-2 py-0.5 text-[11px] font-black text-amber-800 dark:border-amber-800 dark:bg-amber-950/40 dark:text-amber-300">
                        <InformationCircleIcon className="w-3.5 h-3.5" aria-hidden="true" />
                        Not confirmed yet
                    </span>
                )}
                {facts.updated_at && (
                    <span className="text-[11px] font-semibold text-gray-500 dark:text-gray-400">
                        Updated {formatClock(facts.updated_at)}
                    </span>
                )}
            </div>

            {facts.voided && (
                <p className="mt-2 text-xs text-gray-700 dark:text-gray-300">
                    Every pick on this match is void and scores no points
                    {facts.void_reason ? `. Reason: ${facts.void_reason}` : '.'}
                </p>
            )}

            {!facts.voided && (
                <dl className="mt-2 grid grid-cols-2 gap-x-3 gap-y-2 sm:grid-cols-4">
                    <Stat
                        label={facts.confirmed ? 'Final score' : 'Score so far'}
                        value={hasScore ? `${facts.home_score} - ${facts.away_score}` : 'Not entered'}
                    />
                    <Stat
                        label="Extra points"
                        value={facts.has_play_log ? `${facts.home_xp} - ${facts.away_xp}` : 'Not entered'}
                    />
                    <Stat label="First score" value={side(facts.first_score_side) || 'Not yet'} />
                    <Stat label="First touchdown" value={facts.first_td_player || 'Not yet'} />
                </dl>
            )}

            {!facts.confirmed && !facts.voided && (
                <p className="mt-2 text-[11px] text-gray-500 dark:text-gray-400">
                    Results update as match stats are entered. Verdicts stay provisional until Showtime confirms the match.
                </p>
            )}
        </div>
    );
};
