import { useQuery } from '@tanstack/react-query';
import { ChevronDownIcon } from '@heroicons/react/24/outline';
import { Spinner } from '../../components';
import { predictionKeys, predictionsApi } from '../../services';
import type { PredictionPoints } from '../../types';

const Section = ({ title, defaultOpen = false, children }: { title: string; defaultOpen?: boolean; children: React.ReactNode }) => (
    <details open={defaultOpen} className="group rounded-xl border border-gray-200 bg-white dark:border-gray-700 dark:bg-gray-800/80">
        <summary className="flex min-h-11 cursor-pointer list-none items-center justify-between gap-3 px-4 py-2 text-sm font-black text-sffl-navy marker:hidden dark:text-white [&::-webkit-details-marker]:hidden">
            {title}
            <ChevronDownIcon className="h-4 w-4 shrink-0 transition-transform group-open:rotate-180" aria-hidden="true" />
        </summary>
        <div className="space-y-2 border-t border-gray-100 px-4 py-3 text-sm text-gray-700 dark:border-gray-700 dark:text-gray-300">{children}</div>
    </details>
);

const pointRows = (p: PredictionPoints): [string, string][] => [
    ['Correct winner', `+${p.winner}`],
    ['Correct margin band (needs the right winner)', `+${p.margin_band}`],
    ['Total points, over or under', `+${p.total_ou}`],
    ['Match extra points, over or under', `+${p.match_xp_ou}`],
    ['A team\'s extra points, over or under', `+${p.team_xp_ou}`],
    ['First team to score', `+${p.first_score}`],
    ['First touchdown scorer', `+${p.first_td}`],
    ['Banker', `x${p.banker_multiplier} on one pick`],
];

/** The rules, in plain words. The points table comes from the server, so it always matches what is actually awarded. */
export const HowItWorks = () => {
    const { data, isLoading } = useQuery({ queryKey: predictionKeys.points, queryFn: predictionsApi.getPoints });

    return (
        <div className="space-y-3">
            <div className="rounded-2xl border border-emerald-200 bg-emerald-50 p-4 dark:border-emerald-800 dark:bg-emerald-950/30">
                <p className="text-base font-black text-emerald-900 dark:text-emerald-200">Free to enter. Takes about 2 minutes.</p>
                <p className="mt-1 text-sm text-emerald-800 dark:text-emerald-300">
                    Predict is a game of skill and knowledge. There is no entry fee and no stake. Players and fans can all play.
                </p>
            </div>

            <Section title="The basics" defaultOpen>
                <ul className="list-disc space-y-1 pl-5">
                    <li>Every round has a card with a few matches. Pick the winner of each one. You can also call the margin.</li>
                    <li>
                        Choose {data?.bonus_picks ?? 'a few'} bonus picks from across the whole card: totals, first score, first touchdown scorer and extra points.
                    </li>
                    <li>
                        Everyone gets the same number of picks, so it is fair. Skipping a pick costs you points, it never helps you.
                    </li>
                    <li>Tap a pick again to take it back. Press Save to lock it in.</li>
                </ul>
            </Section>

            <Section title="Picks lock at kickoff">
                <p>
                    Each match locks on its own at kickoff, so you can still pick a later match after an earlier one has started. After a match locks, your picks on it can no longer change.
                </p>
            </Section>

            <Section title="Banker">
                <p>
                    Pick one of your calls as your Banker and its points are multiplied
                    {data ? ` by ${data.points.banker_multiplier}` : ''}. You get {data?.bankers ?? 1} per round. Use it where you are most sure.
                </p>
            </Section>

            <Section title="Points">
                {isLoading || !data ? (
                    <Spinner label="" size="sm" className="py-2" />
                ) : (
                    <dl className="divide-y divide-gray-100 dark:divide-gray-700">
                        {pointRows(data.points).map(([label, value]) => (
                            <div key={label} className="flex items-center justify-between gap-3 py-1.5">
                                <dt className="min-w-0">{label}</dt>
                                <dd className="shrink-0 font-black text-sffl-navy dark:text-white">{value}</dd>
                            </div>
                        ))}
                    </dl>
                )}
                <p className="text-xs text-gray-500 dark:text-gray-400">
                    A draw pick scores the winner points if the match is a draw. It has no margin band.
                </p>
            </Section>

            <Section title="When do results come in?">
                <ul className="list-disc space-y-1 pl-5">
                    <li>Match stats are entered by Showtime during or after each match, so results update as the stats come in, not at the final whistle.</li>
                    <li>Until then, a pick can show as looking good or needing help. That is provisional and can change if a stat is corrected.</li>
                    <li>Once Showtime confirms a match's results, every pick on it settles as won, lost or void and counts on the leaderboard.</li>
                    <li>A void pick scores nothing but is not a loss. This can happen if a match is postponed or a stat was never recorded.</li>
                </ul>
            </Section>

            <Section title="Leaderboards and the tie-breaker">
                <p>
                    There is a leaderboard for each round and one for the whole season. Only confirmed results count. If fans are level on points, the closest guess to the combined score of the tie-breaker match wins.
                </p>
            </Section>

            <p className="px-1 text-xs text-gray-500 dark:text-gray-400">
                This is a prediction competition, not a cash-wagering activity. You never pay to play and nothing here involves betting money.
            </p>
        </div>
    );
};
