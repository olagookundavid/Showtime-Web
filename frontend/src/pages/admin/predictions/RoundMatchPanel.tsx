import { useMemo, useState } from 'react';
import { ArrowPathIcon, CheckBadgeIcon, ExclamationTriangleIcon, PencilSquareIcon, PlusIcon, TrashIcon } from '@heroicons/react/24/outline';
import { Button, ConfirmDialog, ConfirmSummary, DataTable, Modal, PredictionMatchFacts, RowActions, type Column } from '../../../components';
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
    if (m.kind === 'CUSTOM') {
        const answer = m.answer ? `Answer: ${m.answer}` : 'No answer recorded yet';
        return `${(m.options ?? []).join(' / ')} · ${m.points ?? 0} pts · ${answer}`;
    }
    if (m.line !== undefined) return `Line ${m.line}`;
    return '—';
};

/** One fixture in the round builder: its markets, results state and the actions on both. */
export const RoundMatchPanel = ({ round, match }: Props) => {
    const { run, busy } = useAdminPredictionWrite();
    const [editing, setEditing] = useState<Editing>(null);
    const [deleting, setDeleting] = useState<PredictionAdminMarket | null>(null);
    const [answering, setAnswering] = useState<PredictionAdminMarket | null>(null);
    const markets = match.markets ?? NO_MARKETS;
    const locked = match.picks > 0;
    const started = round.round.status !== 'DRAFT';

    const columns = useMemo<Column<PredictionAdminMarket>[]>(() => {
        const why = 'Fans have already picked on this question, so it can no longer change.';
        return [
            { header: 'Question', cell: (m) => <span className="font-bold">{m.label}</span> },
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
                                ...(m.kind === 'CUSTOM'
                                    ? [
                                          {
                                              label: m.answer ? 'Change answer' : 'Record answer',
                                              icon: CheckBadgeIcon,
                                              onSelect: () => setAnswering(m),
                                          },
                                      ]
                                    : []),
                                ...(editable
                                    ? [
                                          {
                                              label: m.kind === 'CUSTOM' ? 'Edit question and answers' : m.kind === 'FIRST_TD' ? 'Edit featured players' : 'Edit line',
                                              icon: PencilSquareIcon,
                                              disabled: m.picks > 0,
                                              hint: m.picks > 0 ? why : undefined,
                                              onSelect: () => setEditing({ market: m }),
                                          },
                                      ]
                                    : []),
                                {
                                    label: 'Delete question',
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
            'Missing standard questions added',
            'Could not generate the markets',
        );

    const remove = async () => {
        if (!deleting) return;
        const ok = await run(() => adminPredictionsApi.deleteMarket(deleting.id), 'Question deleted', 'Could not delete the question');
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
                        Add standard questions
                    </Button>
                    <Button size="md" variant="outline" icon={PlusIcon} onClick={() => setEditing({})}>
                        Add question or scenario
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
                    Fans have picked on this match, so questions that have picks can't be edited or deleted. You can still add new ones and record scenario answers.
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
                    emptyMessage="No questions on this match yet. Add the standard set, or write your own."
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
            {answering && <AnswerModal market={answering} onClose={() => setAnswering(null)} />}
            <ConfirmDialog
                open={!!deleting}
                title="Delete this question?"
                tone="danger"
                confirmLabel="Delete question"
                pending={busy}
                description="Fans will no longer see this question on the card."
                body={<ConfirmSummary rows={[['Match', `${match.home.name} v ${match.away.name}`], ['Question', deleting?.label]]} />}
                onConfirm={remove}
                onCancel={() => setDeleting(null)}
            />
        </section>
    );
};

/** Records which option of a custom scenario came true. Works after fans have picked. */
const AnswerModal = ({ market, onClose }: { market: PredictionAdminMarket; onClose: () => void }) => {
    const { run, busy } = useAdminPredictionWrite();
    const set = async (answer: string) => {
        const ok = await run(
            () => adminPredictionsApi.setMarketAnswer(market.id, answer),
            answer === '' ? 'Answer cleared' : 'Answer recorded. Picks are regraded.',
            'Could not record the answer',
        );
        if (ok) onClose();
    };
    return (
        <Modal
            open
            onClose={busy ? undefined : onClose}
            maxWidth="md"
            title="What happened?"
            subtitle={market.question}
            footer={
                <>
                    {market.answer && (
                        <Button variant="ghost" disabled={busy} onClick={() => set('')}>
                            Clear answer
                        </Button>
                    )}
                    <Button variant="secondary" disabled={busy} onClick={onClose}>
                        Close
                    </Button>
                </>
            }
        >
            <p className="mb-3 text-sm text-gray-700 dark:text-gray-300">
                Choose the answer that came true. Fans who picked it clinch the points now, and they settle when you confirm the match results.
            </p>
            <div className="grid gap-2">
                {(market.options ?? []).map((o) => (
                    <Button key={o} variant={market.answer === o ? 'primary' : 'outline'} disabled={busy} onClick={() => set(o)}>
                        {o}
                    </Button>
                ))}
            </div>
        </Modal>
    );
};
