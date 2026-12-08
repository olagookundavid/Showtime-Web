import { useState } from 'react';
import { ArrowUturnLeftIcon, CheckBadgeIcon, NoSymbolIcon } from '@heroicons/react/24/outline';
import { Button, ConfirmDialog, ConfirmSummary, Field, Modal, Textarea } from '../../../components';
import { adminPredictionsApi } from '../../../services';
import type { PredictionMatchAdmin } from '../../../types';
import { useAdminPredictionWrite } from './useAdminPredictionWrite';

type Pending = 'confirm' | 'unconfirm' | 'unvoid' | null;

interface Props {
    match: PredictionMatchAdmin;
}

const teams = (m: PredictionMatchAdmin) => `${m.home.short_name || m.home.name} v ${m.away.short_name || m.away.name}`;

/**
 * Confirm / un-confirm results and void / un-void for one match. Confirming is
 * what settles every pick onto the leaderboard, so each action explains that
 * before it runs.
 */
export const MatchResultActions = ({ match }: Props) => {
    const { run, busy } = useAdminPredictionWrite();
    const [pending, setPending] = useState<Pending>(null);
    const [voiding, setVoiding] = useState(false);
    const [reason, setReason] = useState('');
    const { facts } = match;

    const noLog = !facts.has_play_log;
    const serverMentionsLog = (match.warnings ?? []).some((w) => /play log/i.test(w));

    const confirm = async (confirmed: boolean) => {
        const ok = await run(
            () => adminPredictionsApi.confirmResults(match.match_id, { confirmed }),
            confirmed ? 'Results confirmed. Picks are settled.' : 'Results un-confirmed. Picks are provisional again.',
            'Could not update the results',
        );
        if (ok) setPending(null);
    };

    const setVoid = async (voided: boolean) => {
        const ok = await run(
            () => adminPredictionsApi.voidMatch(match.match_id, { voided, reason: voided ? reason.trim() : '' }),
            voided ? 'Match voided. Every pick on it is void.' : 'Match is no longer void.',
            'Could not update the match',
        );
        if (ok) {
            setPending(null);
            setVoiding(false);
            setReason('');
        }
    };

    const summary = (
        <ConfirmSummary
            rows={[
                ['Match', teams(match)],
                ['Round', match.round_name],
                ['Fans with picks', String(match.picks)],
                [
                    'Score',
                    facts.home_score !== null && facts.away_score !== null ? `${facts.home_score} - ${facts.away_score}` : 'Not entered',
                ],
            ]}
        />
    );

    return (
        <div className="flex flex-wrap gap-2">
            {!facts.voided && !facts.confirmed && facts.status === 'FINISHED' && (
                <Button size="md" variant="success" icon={CheckBadgeIcon} disabled={busy} onClick={() => setPending('confirm')}>
                    Confirm results
                </Button>
            )}
            {!facts.voided && facts.confirmed && (
                <Button size="md" variant="warning" icon={ArrowUturnLeftIcon} disabled={busy} onClick={() => setPending('unconfirm')}>
                    Un-confirm
                </Button>
            )}
            {facts.voided ? (
                <Button size="md" variant="secondary" icon={ArrowUturnLeftIcon} disabled={busy} onClick={() => setPending('unvoid')}>
                    Un-void match
                </Button>
            ) : (
                <Button size="md" variant="outline" icon={NoSymbolIcon} disabled={busy} onClick={() => setVoiding(true)}>
                    Void match
                </Button>
            )}

            <ConfirmDialog
                open={pending === 'confirm'}
                title="Confirm results?"
                tone="success"
                icon={CheckBadgeIcon}
                confirmLabel="Confirm and settle picks"
                pending={busy}
                maxWidth="lg"
                description="Confirming settles every pick on this match as won, lost or void and puts the points on the leaderboards. Only confirm once all the stats are entered."
                body={
                    <div className="space-y-3">
                        {summary}
                        {(match.warnings ?? []).map((w) => (
                            <p key={w} className="rounded-lg bg-amber-50 p-2 text-xs font-bold text-amber-800 dark:bg-amber-950/40 dark:text-amber-300">
                                {w}
                            </p>
                        ))}
                        {noLog && !serverMentionsLog && (
                            <p className="rounded-lg bg-amber-50 p-2 text-xs font-bold text-amber-800 dark:bg-amber-950/40 dark:text-amber-300">
                                No play log entered yet. First-score, first-touchdown and extra-point picks will be void.
                            </p>
                        )}
                        <p className="text-xs text-gray-500 dark:text-gray-400">You can un-confirm later to fix a stat, then confirm again.</p>
                    </div>
                }
                onConfirm={() => confirm(true)}
                onCancel={() => setPending(null)}
            />
            <ConfirmDialog
                open={pending === 'unconfirm'}
                title="Un-confirm results?"
                tone="warning"
                confirmLabel="Un-confirm"
                pending={busy}
                description="Picks on this match go back to provisional and their points leave the leaderboards until you confirm again. Fans will see the match as not confirmed."
                body={summary}
                onConfirm={() => confirm(false)}
                onCancel={() => setPending(null)}
            />
            <ConfirmDialog
                open={pending === 'unvoid'}
                title="Make this match count again?"
                tone="warning"
                confirmLabel="Un-void match"
                pending={busy}
                description="Picks on this match stop being void and are graded from the stats again."
                body={summary}
                onConfirm={() => setVoid(false)}
                onCancel={() => setPending(null)}
            />

            <Modal
                open={voiding}
                onClose={busy ? undefined : () => setVoiding(false)}
                maxWidth="lg"
                title="Void this match?"
                subtitle={teams(match)}
                footer={
                    <>
                        <Button variant="secondary" disabled={busy} onClick={() => setVoiding(false)}>
                            Cancel
                        </Button>
                        <Button variant="danger" loading={busy} disabled={reason.trim() === ''} onClick={() => setVoid(true)}>
                            Void match
                        </Button>
                    </>
                }
            >
                <div className="space-y-4">
                    <p className="text-sm text-gray-700 dark:text-gray-300">
                        Use this when a match is postponed, abandoned or forfeited. Every pick on it becomes void: it scores no points and is not a loss.
                        Voiding settles the match, so those picks count as settled on the leaderboard.
                    </p>
                    <Field label="Reason" htmlFor="void-reason" hint="Fans see this on the card.">
                        <Textarea
                            id="void-reason"
                            rows={3}
                            value={reason}
                            maxLength={300}
                            placeholder="e.g. Match postponed because of rain"
                            onChange={(e) => setReason(e.target.value)}
                        />
                    </Field>
                </div>
            </Modal>
        </div>
    );
};
