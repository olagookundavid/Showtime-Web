import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Cog6ToothIcon, MegaphoneIcon, PlusIcon, StopCircleIcon, TrashIcon } from '@heroicons/react/24/outline';
import { Button, ConfirmDialog, ConfirmSummary, DashboardPageHeader, PredictionRoundStatusBadge, Spinner } from '../../../components';
import { useAuth } from '../../../contexts';
import { adminPredictionKeys, adminPredictionsApi } from '../../../services';
import { formatKickoff } from '../../../utils';
import { AddFixturesModal } from './AddFixturesModal';
import { RoundMatchPanel } from './RoundMatchPanel';
import { RoundSettingsModal } from './RoundSettingsModal';
import { useAdminPredictionWrite } from './useAdminPredictionWrite';

type Pending = 'publish' | 'close' | 'delete' | null;

interface Props {
    roundId: string;
    onBack: () => void;
}

/** Builds one round: fixtures, markets and lines, then publish and close. */
export const RoundBuilder = ({ roundId, onBack }: Props) => {
    const { user } = useAuth();
    // Deleting wipes fans' picks and points, so only the admin role gets the button.
    const canDelete = user?.role === 'admin' || user?.role === 'app_admin';
    const { run, busy } = useAdminPredictionWrite();
    const [pending, setPending] = useState<Pending>(null);
    const [addingFixtures, setAddingFixtures] = useState(false);
    const [settingsOpen, setSettingsOpen] = useState(false);

    const { data: round, isLoading, isError } = useQuery({
        queryKey: adminPredictionKeys.round(roundId),
        queryFn: () => adminPredictionsApi.getRound(roundId),
    });

    if (isLoading) return <Spinner label="Loading round" className="py-16" />;
    if (isError || !round) {
        return (
            <div className="space-y-4">
                <DashboardPageHeader title="Round not found" subtitle="This round could not be loaded. It may have been deleted." back={{ to: '/admin/predictions', label: 'All rounds' }} />
                <Button variant="secondary" onClick={onBack}>
                    Back to rounds
                </Button>
            </div>
        );
    }

    const { status, players } = round.round;
    const noMarkets = round.matches.every((m) => (m.markets ?? []).length === 0);
    const tiebreaker = round.matches.find((m) => m.match_id === round.tiebreaker_match_id);

    const act = async () => {
        let ok: unknown = null;
        if (pending === 'publish') {
            ok = await run(() => adminPredictionsApi.publishRound(roundId), 'Round published. Fans can pick now.', 'Could not publish the round');
        } else if (pending === 'close') {
            ok = await run(() => adminPredictionsApi.closeRound(roundId), 'Round closed', 'Could not close the round');
        } else if (pending === 'delete') {
            ok = await run(
                async () => {
                    await adminPredictionsApi.deleteRound(roundId);
                    return true;
                },
                'Round deleted',
                'Could not delete the round',
            );
            if (ok) onBack();
        }
        if (ok) setPending(null);
    };

    const summary = (
        <ConfirmSummary
            rows={[
                ['Round', round.round.name],
                ['Matches', String(round.matches.length)],
                ['Fans playing', String(players)],
            ]}
        />
    );

    return (
        <div className="space-y-4">
            <DashboardPageHeader
                title={round.round.name}
                subtitle="Live for fans. Check the lines, add fixtures if needed, and confirm results as the stats come in."
                back={{ to: '/admin/predictions', label: 'All rounds' }}
                actions={
                    <>
                        <Button variant="secondary" icon={Cog6ToothIcon} onClick={() => setSettingsOpen(true)}>
                            Round settings
                        </Button>
                        {status === 'DRAFT' && (
                            <Button
                                variant="primary"
                                icon={MegaphoneIcon}
                                disabled={round.matches.length === 0 || noMarkets}
                                onClick={() => setPending('publish')}
                            >
                                Publish
                            </Button>
                        )}
                        {status === 'OPEN' && (
                            <Button variant="warning" icon={StopCircleIcon} onClick={() => setPending('close')}>
                                Close round
                            </Button>
                        )}
                        {canDelete && (
                            <Button variant="danger" icon={TrashIcon} onClick={() => setPending('delete')}>
                                Delete
                            </Button>
                        )}
                    </>
                }
            />

            <dl className="grid grid-cols-2 gap-3 rounded-2xl border border-gray-200 bg-white p-4 text-sm dark:border-gray-700 dark:bg-gray-800 sm:grid-cols-5">
                <div>
                    <dt className="text-xs font-bold text-gray-500 dark:text-gray-400">Status</dt>
                    <dd className="mt-0.5"><PredictionRoundStatusBadge status={status} /></dd>
                </div>
                <div>
                    <dt className="text-xs font-bold text-gray-500 dark:text-gray-400">Fans playing</dt>
                    <dd className="font-black text-sffl-navy dark:text-white">{players}</dd>
                </div>
                <div>
                    <dt className="text-xs font-bold text-gray-500 dark:text-gray-400">Allowances</dt>
                    <dd className="font-black text-sffl-navy dark:text-white">
                        {round.bonus_picks} bonus, {round.bankers} banker{round.bankers === 1 ? '' : 's'}
                    </dd>
                </div>
                <div className="min-w-0">
                    <dt className="text-xs font-bold text-gray-500 dark:text-gray-400">Picks close</dt>
                    <dd className="font-black text-sffl-navy dark:text-white">
                        {round.round.closes_at ? formatKickoff(round.round.closes_at) : 'No fixtures yet'}
                        {round.round.closes_at && !round.round.closes_at_custom && (
                            <span className="ml-1 text-xs font-semibold text-gray-500 dark:text-gray-400">(first kickoff)</span>
                        )}
                    </dd>
                </div>
                <div className="min-w-0">
                    <dt className="text-xs font-bold text-gray-500 dark:text-gray-400">Tie-breaker</dt>
                    <dd className="truncate font-black text-sffl-navy dark:text-white">
                        {tiebreaker ? `${tiebreaker.home.short_name || tiebreaker.home.name} v ${tiebreaker.away.short_name || tiebreaker.away.name}` : 'None set'}
                    </dd>
                </div>
            </dl>

            {status === 'DRAFT' && (
                <p className="rounded-xl border border-amber-200 bg-amber-50 p-3 text-sm font-semibold text-amber-800 dark:border-amber-800 dark:bg-amber-950/30 dark:text-amber-300">
                    This round is a draft and fans cannot see it. Lines must be checked by Showtime before you publish, because they cannot change once any fan has picked.
                </p>
            )}

            <div className="flex flex-wrap items-center justify-between gap-2">
                <h2 className="text-lg font-black text-sffl-navy dark:text-white">Fixtures and markets</h2>
                <Button variant="primary" icon={PlusIcon} onClick={() => setAddingFixtures(true)}>
                    Add fixtures
                </Button>
            </div>

            {round.matches.length === 0 ? (
                <div className="rounded-2xl border border-dashed border-gray-300 p-10 text-center dark:border-gray-600">
                    <p className="text-base font-black text-sffl-navy dark:text-white">No fixtures on this card yet</p>
                    <p className="mt-1 text-sm text-gray-600 dark:text-gray-300">
                        Add the fixtures from a match day and the standard questions are built for you.
                    </p>
                    <Button className="mt-4" variant="primary" icon={PlusIcon} onClick={() => setAddingFixtures(true)}>
                        Add fixtures
                    </Button>
                </div>
            ) : (
                <div className="space-y-4">
                    {[...round.matches]
                        .sort((a, b) => a.start_time.localeCompare(b.start_time))
                        .map((m) => (
                            <RoundMatchPanel key={m.match_id} round={round} match={m} />
                        ))}
                </div>
            )}

            {round.matches.length > 0 && (
                <p className="text-xs text-gray-500 dark:text-gray-400">
                    First kickoff {round.round.first_kickoff ? formatKickoff(round.round.first_kickoff) : 'not set'}.
                </p>
            )}

            {addingFixtures && <AddFixturesModal round={round} onClose={() => setAddingFixtures(false)} />}
            {settingsOpen && <RoundSettingsModal round={round} onClose={() => setSettingsOpen(false)} />}

            <ConfirmDialog
                open={pending === 'publish'}
                title="Publish this round?"
                tone="success"
                icon={MegaphoneIcon}
                confirmLabel="Publish round"
                pending={busy}
                description="Fans will see this card and can start picking. Markets and lines cannot be edited once any fan has picked, so check them first."
                body={summary}
                onConfirm={act}
                onCancel={() => setPending(null)}
            />
            <ConfirmDialog
                open={pending === 'close'}
                title="Close this round?"
                tone="warning"
                confirmLabel="Close round"
                pending={busy}
                description="Fans can no longer start or change picks on it. Existing picks stay, and you can still confirm results for its matches."
                body={summary}
                onConfirm={act}
                onCancel={() => setPending(null)}
            />
            <ConfirmDialog
                open={pending === 'delete'}
                title="Delete this round?"
                tone="danger"
                confirmLabel="Delete round"
                pending={busy}
                description={
                    players > 0
                        ? `This permanently removes the round, its markets and the picks and points of ${players} fan${players === 1 ? '' : 's'}. Leaderboards will change. This cannot be undone.`
                        : 'This removes the round and all its markets. This cannot be undone.'
                }
                body={summary}
                onConfirm={act}
                onCancel={() => setPending(null)}
            />
        </div>
    );
};
