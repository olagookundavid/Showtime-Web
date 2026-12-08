import { useMemo, useState } from 'react';
import { ArrowPathIcon, ExclamationTriangleIcon, PencilSquareIcon, PlusIcon, TrashIcon } from '@heroicons/react/24/outline';
import { Button, ConfirmDialog, ConfirmSummary, DataTable, PredictionMatchFacts, RowActions, type Column } from '../../../components';
import { adminPredictionsApi } from '../../../services';
import { formatKickoff } from '../../../utils';
import type { PredictionAdminMarket, PredictionAdminRound, PredictionMatchAdmin } from '../../../types';
import { MarketFormModal } from './MarketFormModal';
import { MatchResultActions } from './MatchResultActions';
import { useAdminPredictionWrite } from './useAdminPredictionWrite';

const NO_MARKETS: PredictionAdminMarket[] = [];

type Editing = { market?: PredictionAdminMarket } | null;

interface Props {
    round: PredictionAdminRound;
    match: PredictionMatchAdmin;
}

/** Details column: the line, or who is featured. */
const detail = (m: PredictionAdminMarket): string => {
    if (m.kind === 'FIRST_TD') {
        const names = (m.players ?? []).map((p) => p.name);
        return names.length === 0 ? 'No players featured' : `${names.length}: ${names.join(', ')}`;
    }
    if (m.line !== undefined) return `Line ${m.line}`;
    return '—';
};

/** One fixture in the round builder: its markets, results state and the actions on both. */
export const RoundMatchPanel = ({ round, match }: Props) => {
    const { run, busy } = useAdminPredictionWrite();
    const [editing, setEditing] = useState<Editing>(null);
    const [deleting, setDeleting] = useState<PredictionAdminMarket | null>(null);
    const markets = match.markets ?? NO_MARKETS;
    const locked = match.picks > 0;
    const started = round.round.status !== 'DRAFT';

    const columns = useMemo<Column<PredictionAdminMarket>[]>(() => {
        const why = 'Fans have already picked on this market, so it can no longer change.';
        return [
            { header: 'Market', cell: (m) => <span className="font-bold">{m.label}</span> },
            { header: 'Details', cell: (m) => <span className="block max-w-xs truncate sm:max-w-md" title={detail(m)}>{detail(m)}</span> },
            { header: 'Fans picked', align: 'right', accessor: 'picks' },
            {
                header: 'Actions',
                align: 'right',
                cell: (m) => {
                    const editable = m.kind !== 'MATCH_RESULT';
                    return (
                        <RowActions
                            label={`Actions for ${m.label}`}
                            actions={[
                                ...(editable
                                    ? [
                                          {
                                              label: m.kind === 'FIRST_TD' ? 'Edit featured players' : 'Edit line',
                                              icon: PencilSquareIcon,
                                              disabled: m.picks > 0,
                                              hint: m.picks > 0 ? why : undefined,
                                              onSelect: () => setEditing({ market: m }),
                                          },
                                      ]
                                    : []),
                                {
                                    label: 'Delete market',
                                    icon: TrashIcon,
                                    danger: true,
                                    disabled: m.picks > 0,
                                    hint: m.picks > 0 ? why : undefined,
                                    onSelect: () => setDeleting(m),
                                },
                            ]}
                        />
                    );
                },
            },
        ];
    }, []);

    const regenerate = () =>
        run(
            () => adminPredictionsApi.generateMarkets(round.round.id, { match_ids: [match.match_id] }),
            'Missing standard markets added',
            'Could not generate the markets',
        );

    const remove = async () => {
        if (!deleting) return;
        const ok = await run(() => adminPredictionsApi.deleteMarket(deleting.id), 'Market deleted', 'Could not delete the market');
        if (ok) setDeleting(null);
    };

    return (
        <section className="rounded-2xl border border-gray-200 bg-white p-4 shadow-sm dark:border-gray-700 dark:bg-gray-800">
            <div className="flex flex-wrap items-start justify-between gap-3">
                <div className="min-w-0">
                    <h3 className="text-base font-black text-sffl-navy dark:text-white">
                        {match.home.name} v {match.away.name}
                    </h3>
                    <p className="text-xs text-gray-600 dark:text-gray-300">
                        {formatKickoff(match.start_time)} · {match.picks} {match.picks === 1 ? 'pick' : 'picks'} made
                    </p>
                </div>
                <div className="flex flex-wrap gap-2">
                    <Button size="md" variant="secondary" icon={ArrowPathIcon} disabled={busy} onClick={regenerate}>
                        Generate standard markets
                    </Button>
                    <Button size="md" variant="outline" icon={PlusIcon} onClick={() => setEditing({})}>
                        Add market
                    </Button>
                </div>
            </div>

            {(match.warnings ?? []).length > 0 && (
                <ul className="mt-3 space-y-1">
                    {(match.warnings ?? []).map((w) => (
                        <li key={w} className="flex items-start gap-2 rounded-lg bg-amber-50 p-2 text-xs font-bold text-amber-800 dark:bg-amber-950/40 dark:text-amber-300">
                            <ExclamationTriangleIcon className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
                            {w}
                        </li>
                    ))}
                </ul>
            )}

            {locked && (
                <p className="mt-3 text-xs font-semibold text-gray-600 dark:text-gray-300">
                    Fans have picked on this match, so markets that have picks can't be edited or deleted. You can still add new ones.
                </p>
            )}

            <div className="mt-3">
                <DataTable
                    data={markets}
                    columns={columns}
                    searchable={false}
                    paginated={false}
                    compact
                    getRowId={(m) => m.id}
                    emptyMessage="No markets on this match yet. Use Generate standard markets to build the usual set."
                />
            </div>

            {started && (
                <div className="mt-4 space-y-3 border-t border-gray-100 pt-4 dark:border-gray-700">
                    <h4 className="text-sm font-black text-sffl-navy dark:text-white">Results</h4>
                    <PredictionMatchFacts facts={match.facts} home={match.home} away={match.away} />
                    <MatchResultActions match={{ ...match, round_name: round.round.name }} />
                </div>
            )}

            {editing && (
                <MarketFormModal
                    roundId={round.round.id}
                    match={match}
                    market={editing.market}
                    onClose={() => setEditing(null)}
                />
            )}
            <ConfirmDialog
                open={!!deleting}
                title="Delete this market?"
                tone="danger"
                confirmLabel="Delete market"
                pending={busy}
                description="Fans will no longer see this question on the card."
                body={<ConfirmSummary rows={[['Match', `${match.home.name} v ${match.away.name}`], ['Market', deleting?.label]]} />}
                onConfirm={remove}
                onCancel={() => setDeleting(null)}
            />
        </section>
    );
};
