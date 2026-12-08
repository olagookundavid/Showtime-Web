import { useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Button, Checkbox, DataTable, type Column } from '../../components';
import { useAuth } from '../../contexts';
import { predictionKeys, predictionsApi } from '../../services';
import type { PredictionLeaderboardRow } from '../../types';

const TOP = 50;
const NO_ROWS: PredictionLeaderboardRow[] = [];

type Scope = 'round' | 'season';

interface Props {
    roundId: string;
    roundName: string;
}

const strikeRate = (row: PredictionLeaderboardRow): string => {
    if (row.settled_picks === 0) return '—';
    const pct = Math.round((row.correct_picks / row.settled_picks) * 100);
    return `${row.correct_picks}/${row.settled_picks} (${pct}%)`;
};

/** Round and season tables, top 50, with the signed-in fan highlighted and pinned if they are outside the top. */
export const PredictLeaderboard = ({ roundId, roundName }: Props) => {
    const { user } = useAuth();
    const [scope, setScope] = useState<Scope>('round');
    const [eligibleOnly, setEligibleOnly] = useState(false);

    const { data, isLoading, isError } = useQuery({
        queryKey: [...predictionKeys.leaderboard(scope === 'round' ? roundId : null, eligibleOnly), user?.id ?? 'anon'],
        queryFn: () =>
            predictionsApi.getLeaderboard(scope === 'round' ? roundId : null, { limit: TOP, eligibleOnly }),
        refetchInterval: 30_000,
    });

    const rows = useMemo(() => {
        if (!data) return NO_ROWS;
        // Pin the fan's own row beneath the table when they are outside the top.
        const inTop = data.rows.some((r) => r.is_me);
        return data.me && !inTop ? [...data.rows, data.me] : data.rows;
    }, [data]);

    const columns = useMemo<Column<PredictionLeaderboardRow>[]>(
        () => [
            {
                header: 'Fan',
                cell: (r) => (
                    <div className="flex min-w-0 items-center gap-2">
                        <span className="w-9 shrink-0 text-right text-xs font-black tabular-nums text-gray-500 dark:text-gray-400">
                            #{r.rank}
                        </span>
                        <span className="min-w-0">
                            <span className="flex items-center gap-1.5">
                                <span className="truncate font-black text-sffl-navy dark:text-white">{r.name}</span>
                                {r.is_me && (
                                    <span className="rounded bg-sffl-red px-1.5 py-0.5 text-[10px] font-black text-white">You</span>
                                )}
                            </span>
                            {!r.prize_eligible && (
                                <span className="block text-[10px] font-semibold text-gray-400 dark:text-gray-500">Not prize-eligible</span>
                            )}
                        </span>
                    </div>
                ),
            },
            {
                header: 'Points',
                align: 'right',
                cell: (r) => <span className="font-black tabular-nums">{r.settled_points}</span>,
            },
            { header: 'Strike rate', align: 'right', cell: (r) => <span className="tabular-nums">{strikeRate(r)}</span> },
            {
                header: 'Tie-break',
                align: 'right',
                cell: (r) => (
                    <span className="tabular-nums">
                        {r.tiebreaker_diff === null || r.tiebreaker_diff === undefined ? '—' : `off by ${r.tiebreaker_diff}`}
                    </span>
                ),
            },
        ],
        [],
    );

    return (
        <div className="space-y-3">
            <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
                <div className="flex gap-2" role="group" aria-label="Leaderboard scope">
                    <Button size="md" variant={scope === 'round' ? 'navy' : 'secondary'} aria-pressed={scope === 'round'} onClick={() => setScope('round')}>
                        This round
                    </Button>
                    <Button size="md" variant={scope === 'season' ? 'navy' : 'secondary'} aria-pressed={scope === 'season'} onClick={() => setScope('season')}>
                        Season
                    </Button>
                </div>
                <Checkbox
                    label="Prize-eligible only"
                    checked={eligibleOnly}
                    onChange={(e) => setEligibleOnly(e.target.checked)}
                />
            </div>

            <p className="text-xs text-gray-600 dark:text-gray-300">
                {scope === 'round' ? roundName : 'Whole season'}: only points from matches Showtime has confirmed count here.
                {data ? ` ${data.total} ${data.total === 1 ? 'fan' : 'fans'} on the board.` : ''}
            </p>

            {isError ? (
                <p className="rounded-xl border border-red-200 bg-red-50 p-4 text-sm font-semibold text-red-700 dark:border-red-800 dark:bg-red-950/30 dark:text-red-300">
                    We could not load the leaderboard. Try again in a moment.
                </p>
            ) : (
                <DataTable
                    data={rows}
                    columns={columns}
                    loading={isLoading}
                    searchable={false}
                    paginated={false}
                    compact
                    getRowId={(r) => r.user_id}
                    rowClassName={(r) => (r.is_me ? 'bg-sffl-red/10 dark:bg-sffl-red/20' : 'bg-white dark:bg-gray-800')}
                    emptyMessage="No settled results yet. Points appear here once Showtime confirms a match's results."
                />
            )}
            {data?.me && !data.rows.some((r) => r.is_me) && (
                <p className="text-xs text-gray-500 dark:text-gray-400">Your row is pinned at the bottom because you are outside the top {TOP}.</p>
            )}
            {eligibleOnly ? null : (
                <p className="text-[11px] text-gray-500 dark:text-gray-400">
                    Staff who enter match data can play but are not prize-eligible.
                </p>
            )}
        </div>
    );
};
