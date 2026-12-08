import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Button, Checkbox, Field, Modal, Select, Spinner } from '../../../components';
import { adminPredictionKeys, adminPredictionsApi, getAllEventDays } from '../../../services';
import { formatKickoff } from '../../../utils';
import type { PredictionAdminRound } from '../../../types';
import { useAdminPredictionWrite } from './useAdminPredictionWrite';

interface Props {
    round: PredictionAdminRound;
    onClose: () => void;
}

/**
 * Adds fixtures to the card. A fixture joins a round when its standard markets
 * are generated, so this picks them from a match day and generates for them.
 * Mount it only while open.
 */
export const AddFixturesModal = ({ round, onClose }: Props) => {
    const { run, busy } = useAdminPredictionWrite();
    const [eventDayId, setEventDayId] = useState(round.event_day_id ?? '');
    const [picked, setPicked] = useState<string[] | null>(null);

    const days = useQuery({ queryKey: ['adminEventDaysAll'], queryFn: getAllEventDays });
    const fixtures = useQuery({
        queryKey: adminPredictionKeys.eventDayMatches(eventDayId),
        queryFn: () => adminPredictionsApi.getEventDayMatches(eventDayId),
        enabled: eventDayId !== '',
    });

    const onThisCard = new Set(round.matches.map((m) => m.match_id));
    // Until the admin touches a tick box, every fixture that can still be added is selected.
    const addable = (fixtures.data ?? []).filter((m) => !onThisCard.has(m.match_id) && !m.in_another_round).map((m) => m.match_id);
    const selected = picked ?? addable;
    const setSelected = (fn: (prev: string[]) => string[]) => setPicked(fn(selected));

    const generate = async () => {
        const result = await run(
            () => adminPredictionsApi.generateMarkets(round.round.id, { match_ids: selected }),
            `Standard markets generated for ${selected.length} ${selected.length === 1 ? 'fixture' : 'fixtures'}`,
            'Could not generate the markets',
        );
        if (result) onClose();
    };

    return (
        <Modal
            open
            onClose={busy ? undefined : onClose}
            maxWidth="xl"
            title="Add fixtures"
            subtitle={round.round.name}
            footer={
                <>
                    <Button variant="secondary" disabled={busy} onClick={onClose}>
                        Cancel
                    </Button>
                    <Button variant="primary" loading={busy} disabled={selected.length === 0} onClick={generate}>
                        Generate standard markets ({selected.length})
                    </Button>
                </>
            }
        >
            <div className="space-y-4">
                <p className="text-sm text-gray-700 dark:text-gray-300">
                    Every fixture still open is ticked. Untick any you want to leave out. Each gets winner and margin, total points, first score, first touchdown scorer, match extra points and each team's extra points, with lines suggested from recent results. You can edit them after.
                </p>
                <Field label="Match day" htmlFor="fixtures-day">
                    <Select
                        id="fixtures-day"
                        value={eventDayId}
                        onChange={(e) => {
                            setEventDayId(e.target.value);
                            setPicked(null);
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

                {eventDayId === '' ? (
                    <p className="text-sm text-gray-500 dark:text-gray-400">Choose a match day to see its fixtures.</p>
                ) : fixtures.isLoading ? (
                    <Spinner label="Loading fixtures" size="sm" className="py-4" />
                ) : (fixtures.data ?? []).length === 0 ? (
                    <p className="text-sm text-gray-500 dark:text-gray-400">This match day has no fixtures yet. Schedule them under Matches first.</p>
                ) : (
                    <div className="divide-y divide-gray-100 rounded-lg border border-gray-200 px-3 dark:divide-gray-700 dark:border-gray-700">
                        {(fixtures.data ?? []).map((m) => {
                            const here = onThisCard.has(m.match_id);
                            const taken = !here && m.in_another_round;
                            return (
                                <Checkbox
                                    key={m.match_id}
                                    label={`${m.home.name} v ${m.away.name}`}
                                    hint={
                                        here
                                            ? 'Already on this card'
                                            : taken
                                              ? 'Already in another round'
                                              : `${formatKickoff(m.start_time)} · ${m.status.toLowerCase()}`
                                    }
                                    disabled={here || taken}
                                    checked={selected.includes(m.match_id)}
                                    onChange={(e) =>
                                        setSelected((prev) =>
                                            e.target.checked ? [...prev, m.match_id] : prev.filter((x) => x !== m.match_id),
                                        )
                                    }
                                />
                            );
                        })}
                    </div>
                )}
            </div>
        </Modal>
    );
};
