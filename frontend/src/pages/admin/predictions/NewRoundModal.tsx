import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Field, Input, Modal, Button, Select } from '../../../components';
import { adminPredictionKeys, adminPredictionsApi, getAllEventDays } from '../../../services';
import { formatKickoff, fromLeagueInput, parseWholeNumber } from '../../../utils';
import { useAdminPredictionWrite } from './useAdminPredictionWrite';

interface Props {
    open: boolean;
    onClose: () => void;
    onCreated: (roundId: string) => void;
}

/** New round: pick the match day and every fixture on it is added, with questions built, and the round goes live. */
export const NewRoundModal = ({ open, onClose, onCreated }: Props) => {
    const { run, busy } = useAdminPredictionWrite();
    const [name, setName] = useState('');
    const [autoName, setAutoName] = useState('');
    const [eventDayId, setEventDayId] = useState('');
    const [bonus, setBonus] = useState('3');
    const [bankers, setBankers] = useState('1');
    const [tiebreakerId, setTiebreakerId] = useState('');
    const [closeText, setCloseText] = useState('');
    const closeIso = fromLeagueInput(closeText);
    const closeBad = closeText !== '' && closeIso === null;

    const days = useQuery({ queryKey: ['adminEventDaysAll'], queryFn: getAllEventDays, enabled: open });
    const fixtures = useQuery({
        queryKey: adminPredictionKeys.eventDayMatches(eventDayId),
        queryFn: () => adminPredictionsApi.getEventDayMatches(eventDayId),
        enabled: open && eventDayId !== '',
    });

    const bonusN = parseWholeNumber(bonus, 0, 20);
    const bankersN = parseWholeNumber(bankers, 0, 10);
    const valid = name.trim() !== '' && eventDayId !== '' && bonusN !== null && bankersN !== null && !closeBad;

    const reset = () => {
        setName('');
        setAutoName('');
        setEventDayId('');
        setBonus('3');
        setBankers('1');
        setTiebreakerId('');
        setCloseText('');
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
                    closes_at: closeIso,
                }),
            'Round is live. Fans can pick now.',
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
            subtitle="Choose the match day. Its fixtures are added and the round goes live straight away."
            footer={
                <>
                    <Button variant="secondary" disabled={busy} onClick={onClose}>
                        Cancel
                    </Button>
                    <Button variant="primary" loading={busy} disabled={!valid} onClick={create}>
                        Create and go live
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
                <Field label="Match day" htmlFor="round-day" hint="Every upcoming fixture on this day is added to the card, with the standard questions.">
                    <Select
                        id="round-day"
                        value={eventDayId}
                        onChange={(e) => {
                            const id = e.target.value;
                            setEventDayId(id);
                            setTiebreakerId('');
                            const day = (days.data ?? []).find((d) => d.id === id);
                            if (day && (name.trim() === '' || name === autoName)) {
                                setName(day.title);
                                setAutoName(day.title);
                            }
                        }}
                    >
                        <option value="">Choose a match day</option>
                        {(days.data ?? []).map((d) => (
                            <option key={d.id} value={d.id}>
                                {d.title} ({d.date.slice(0, 10)})
                            </option>
                        ))}
                    </Select>
                </Field>
                {eventDayId !== '' && (
                    <p className="rounded-lg bg-gray-50 p-3 text-sm text-gray-700 dark:bg-gray-900/40 dark:text-gray-300">
                        {fixtures.isLoading
                            ? 'Loading fixtures...'
                            : `${(fixtures.data ?? []).filter((m) => !m.in_another_round).length} fixture(s) will be added: ${(fixtures.data ?? [])
                                  .filter((m) => !m.in_another_round)
                                  .map((m) => `${m.home.short_name || m.home.name} v ${m.away.short_name || m.away.name}`)
                                  .join(', ')}.`}
                    </p>
                )}
                <Field label="Round name" htmlFor="round-name">
                    <Input id="round-name" value={name} maxLength={80} placeholder="e.g. Match day 4" onChange={(e) => setName(e.target.value)} />
                </Field>
                <Field
                    label="Picks close (optional)"
                    htmlFor="round-close"
                    error={closeBad ? 'Enter a valid date and time.' : undefined}
                    hint={
                        fixtures.data && fixtures.data.length > 0 && closeText === ''
                            ? `Leave blank to close at the first kickoff (${formatKickoff(
                                  [...fixtures.data].map((m) => m.start_time).sort()[0],
                              )}). League time (Lagos).`
                            : 'Leave blank to close at the first kickoff of the day. League time (Lagos).'
                    }
                >
                    <Input id="round-close" type="datetime-local" value={closeText} invalid={closeBad} onChange={(e) => setCloseText(e.target.value)} />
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
                            ? 'Choose a match day first.'
                            : 'Fans guess this match\'s combined score. Leave as is to use the last match of the day.'
                    }
                >
                    <Select
                        id="round-tiebreaker"
                        value={tiebreakerId}
                        disabled={eventDayId === '' || fixtures.isLoading}
                        onChange={(e) => setTiebreakerId(e.target.value)}
                    >
                        <option value="">Last match of the day</option>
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
