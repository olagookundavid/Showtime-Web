import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Field, Input, Modal, Button, Select } from '../../../components';
import { adminPredictionKeys, adminPredictionsApi, getAllEventDays } from '../../../services';
import { formatKickoff, parseWholeNumber } from '../../../utils';
import { useAdminPredictionWrite } from './useAdminPredictionWrite';

interface Props {
    open: boolean;
    onClose: () => void;
    onCreated: (roundId: string) => void;
}

/** New round: a name, optionally the match day it covers, the pick allowances and a tie-breaker match. Starts as a draft. */
export const NewRoundModal = ({ open, onClose, onCreated }: Props) => {
    const { run, busy } = useAdminPredictionWrite();
    const [name, setName] = useState('');
    const [eventDayId, setEventDayId] = useState('');
    const [bonus, setBonus] = useState('3');
    const [bankers, setBankers] = useState('1');
    const [tiebreakerId, setTiebreakerId] = useState('');

    const days = useQuery({ queryKey: ['adminEventDaysAll'], queryFn: getAllEventDays, enabled: open });
    const fixtures = useQuery({
        queryKey: adminPredictionKeys.eventDayMatches(eventDayId),
        queryFn: () => adminPredictionsApi.getEventDayMatches(eventDayId),
        enabled: open && eventDayId !== '',
    });

    const bonusN = parseWholeNumber(bonus, 0, 20);
    const bankersN = parseWholeNumber(bankers, 0, 10);
    const valid = name.trim() !== '' && bonusN !== null && bankersN !== null;

    const reset = () => {
        setName('');
        setEventDayId('');
        setBonus('3');
        setBankers('1');
        setTiebreakerId('');
    };

    const create = async () => {
        if (!valid) return;
        const round = await run(
            () =>
                adminPredictionsApi.createRound({
                    name: name.trim(),
                    event_day_id: eventDayId || null,
                    bonus_picks: bonusN,
                    bankers: bankersN,
                    tiebreaker_match_id: tiebreakerId || null,
                }),
            'Round created as a draft',
            'Could not create the round',
        );
        if (round) {
            reset();
            onCreated(round.round.id);
        }
    };

    return (
        <Modal
            open={open}
            onClose={busy ? undefined : onClose}
            maxWidth="lg"
            title="New round"
            subtitle="Starts as a draft. Fans see nothing until you publish."
            footer={
                <>
                    <Button variant="secondary" disabled={busy} onClick={onClose}>
                        Cancel
                    </Button>
                    <Button variant="primary" loading={busy} disabled={!valid} onClick={create}>
                        Create round
                    </Button>
                </>
            }
        >
            <form
                className="space-y-4"
                onSubmit={(e) => {
                    e.preventDefault();
                    void create();
                }}
            >
                <Field label="Round name" htmlFor="round-name">
                    <Input id="round-name" value={name} maxLength={80} placeholder="e.g. Match day 4" onChange={(e) => setName(e.target.value)} />
                </Field>
                <Field label="Match day (optional)" htmlFor="round-day" hint="Lets you pick this day's fixtures when building the card.">
                    <Select
                        id="round-day"
                        value={eventDayId}
                        onChange={(e) => {
                            setEventDayId(e.target.value);
                            setTiebreakerId('');
                        }}
                    >
                        <option value="">No match day</option>
                        {(days.data ?? []).map((d) => (
                            <option key={d.id} value={d.id}>
                                {d.title} ({d.date.slice(0, 10)})
                            </option>
                        ))}
                    </Select>
                </Field>
                <div className="grid grid-cols-2 gap-4">
                    <Field
                        label="Bonus picks per fan"
                        htmlFor="round-bonus"
                        error={bonusN === null ? 'Enter 0 to 20.' : undefined}
                    >
                        <Input id="round-bonus" inputMode="numeric" value={bonus} invalid={bonusN === null} onChange={(e) => setBonus(e.target.value)} />
                    </Field>
                    <Field label="Bankers per fan" htmlFor="round-bankers" error={bankersN === null ? 'Enter 0 to 10.' : undefined}>
                        <Input id="round-bankers" inputMode="numeric" value={bankers} invalid={bankersN === null} onChange={(e) => setBankers(e.target.value)} />
                    </Field>
                </div>
                <Field
                    label="Tie-breaker match (optional)"
                    htmlFor="round-tiebreaker"
                    hint={
                        eventDayId === ''
                            ? 'Choose a match day first, or set the tie-breaker later in the round settings.'
                            : 'Fans guess this match\'s combined score. Usually the last match of the day.'
                    }
                >
                    <Select
                        id="round-tiebreaker"
                        value={tiebreakerId}
                        disabled={eventDayId === '' || fixtures.isLoading}
                        onChange={(e) => setTiebreakerId(e.target.value)}
                    >
                        <option value="">No tie-breaker</option>
                        {(fixtures.data ?? []).map((m) => (
                            <option key={m.match_id} value={m.match_id}>
                                {m.home.short_name || m.home.name} v {m.away.short_name || m.away.name} ({formatKickoff(m.start_time)})
                            </option>
                        ))}
                    </Select>
                </Field>
            </form>
        </Modal>
    );
};
