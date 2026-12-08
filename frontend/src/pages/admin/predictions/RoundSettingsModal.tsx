import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Button, Field, Input, Modal, Select } from '../../../components';
import { adminPredictionsApi, getAllEventDays } from '../../../services';
import { formatKickoff, fromLeagueInput, parseWholeNumber, toLeagueInput } from '../../../utils';
import type { PredictionAdminRound, UpdatePredictionRoundRequest } from '../../../types';
import { useAdminPredictionWrite } from './useAdminPredictionWrite';

interface Props {
    round: PredictionAdminRound;
    onClose: () => void;
}

/** Rename a round, change its allowances, match day or tie-breaker match. Mount it only while open. */
export const RoundSettingsModal = ({ round, onClose }: Props) => {
    const { run, busy } = useAdminPredictionWrite();
    const [name, setName] = useState(round.round.name);
    const [eventDayId, setEventDayId] = useState(round.event_day_id ?? '');
    const [bonus, setBonus] = useState(String(round.bonus_picks));
    const [bankers, setBankers] = useState(String(round.bankers));
    const [tiebreakerId, setTiebreakerId] = useState(round.tiebreaker_match_id ?? '');
    // Only a hand-set closing time is shown in the box; blank means "first kickoff".
    const savedClose = round.round.closes_at_custom ? toLeagueInput(round.round.closes_at) : '';
    const [closeText, setCloseText] = useState(savedClose);
    const closeIso = fromLeagueInput(closeText);
    const closeBad = closeText !== '' && closeIso === null;

    const days = useQuery({ queryKey: ['adminEventDaysAll'], queryFn: getAllEventDays });
    const bonusN = parseWholeNumber(bonus, 0, 20);
    const bankersN = parseWholeNumber(bankers, 0, 10);
    const valid = name.trim() !== '' && bonusN !== null && bankersN !== null && !closeBad;
    const hasPicks = round.round.players > 0;

    const save = async () => {
        if (!valid) return;
        const body: UpdatePredictionRoundRequest = {
            name: name.trim(),
            bonus_picks: bonusN,
            bankers: bankersN,
        };
        const hadDay = round.event_day_id ?? '';
        if (eventDayId !== hadDay) {
            if (eventDayId === '') body.clear_event_day = true;
            else body.event_day_id = eventDayId;
        }
        if (closeText !== savedClose) {
            if (closeIso === null) body.clear_closes_at = true;
            else body.closes_at = closeIso;
        }
        const hadTb = round.tiebreaker_match_id ?? '';
        if (tiebreakerId !== hadTb) {
            if (tiebreakerId === '') body.clear_tiebreaker = true;
            else body.tiebreaker_match_id = tiebreakerId;
        }
        const result = await run(() => adminPredictionsApi.updateRound(round.round.id, body), 'Round updated', 'Could not update the round');
        if (result) onClose();
    };

    return (
        <Modal
            open
            onClose={busy ? undefined : onClose}
            maxWidth="lg"
            title="Round settings"
            subtitle={round.round.name}
            footer={
                <>
                    <Button variant="secondary" disabled={busy} onClick={onClose}>
                        Cancel
                    </Button>
                    <Button variant="primary" loading={busy} disabled={!valid} onClick={save}>
                        Save changes
                    </Button>
                </>
            }
        >
            <div className="space-y-4">
                {hasPicks && (
                    <p className="rounded-lg bg-amber-50 p-3 text-xs font-bold text-amber-800 dark:bg-amber-950/40 dark:text-amber-300">
                        {round.round.players} {round.round.players === 1 ? 'fan has' : 'fans have'} already picked. Changing the allowances now can make existing cards invalid, so the server may refuse.
                    </p>
                )}
                <Field label="Round name" htmlFor="settings-name">
                    <Input id="settings-name" value={name} maxLength={80} onChange={(e) => setName(e.target.value)} />
                </Field>
                <Field label="Match day" htmlFor="settings-day">
                    <Select id="settings-day" value={eventDayId} onChange={(e) => setEventDayId(e.target.value)}>
                        <option value="">No match day</option>
                        {(days.data ?? []).map((d) => (
                            <option key={d.id} value={d.id}>
                                {d.title} ({d.date.slice(0, 10)})
                            </option>
                        ))}
                    </Select>
                </Field>
                <div className="grid grid-cols-2 gap-4">
                    <Field label="Bonus picks per fan" htmlFor="settings-bonus" error={bonusN === null ? 'Enter 0 to 20.' : undefined}>
                        <Input id="settings-bonus" inputMode="numeric" value={bonus} invalid={bonusN === null} onChange={(e) => setBonus(e.target.value)} />
                    </Field>
                    <Field label="Bankers per fan" htmlFor="settings-bankers" error={bankersN === null ? 'Enter 0 to 10.' : undefined}>
                        <Input id="settings-bankers" inputMode="numeric" value={bankers} invalid={bankersN === null} onChange={(e) => setBankers(e.target.value)} />
                    </Field>
                </div>
                <Field
                    label="Picks close"
                    htmlFor="settings-close"
                    error={closeBad ? 'Enter a valid date and time.' : undefined}
                    hint={
                        closeText === ''
                            ? `Default: the first kickoff${round.round.first_kickoff ? ` (${formatKickoff(round.round.first_kickoff)})` : ''}. League time (Lagos).`
                            : 'Fans can pick until this time, or until a match kicks off if that is sooner. League time (Lagos).'
                    }
                >
                    <div className="flex items-center gap-2">
                        <Input
                            id="settings-close"
                            type="datetime-local"
                            value={closeText}
                            invalid={closeBad}
                            onChange={(e) => setCloseText(e.target.value)}
                        />
                        {closeText !== '' && (
                            <Button variant="ghost" onClick={() => setCloseText('')}>
                                Use first kickoff
                            </Button>
                        )}
                    </div>
                </Field>
                <Field
                    label="Tie-breaker match"
                    htmlFor="settings-tiebreaker"
                    hint={round.matches.length === 0 ? 'Add fixtures to the card first, then pick one.' : 'Fans guess its combined score.'}
                >
                    <Select
                        id="settings-tiebreaker"
                        value={tiebreakerId}
                        disabled={round.matches.length === 0}
                        onChange={(e) => setTiebreakerId(e.target.value)}
                    >
                        <option value="">No tie-breaker</option>
                        {round.matches.map((m) => (
                            <option key={m.match_id} value={m.match_id}>
                                {m.home.short_name || m.home.name} v {m.away.short_name || m.away.name}
                            </option>
                        ))}
                    </Select>
                </Field>
            </div>
        </Modal>
    );
};
