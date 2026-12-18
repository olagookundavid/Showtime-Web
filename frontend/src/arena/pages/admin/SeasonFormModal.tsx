import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import toast from 'react-hot-toast';
import { PlusIcon, TrashIcon } from '@heroicons/react/24/outline';
import { Button, Field, IconButton, Input, Modal } from '../../../components';
import { arenaApi } from '../../../services';
import type { ArenaSeason } from '../../../types';
import { WEEKDAYS, errorMessage } from '../../utils';
import { dateValue, invalidateArena } from './seasonHelpers';

interface SeasonFormModalProps {
  /** Leave out to create a season. */
  season?: ArenaSeason;
  /** The number to offer for a new season. */
  suggestedNumber?: number;
  onClose: () => void;
  onSaved?: (season: ArenaSeason) => void;
}

const FORM_ID = 'arena-season-form';
const MAX_SLOTS = 24;
const TIME_PATTERN = /^\d{2}:\d{2}$/;

/** Create a season, or edit one's name and dates. Mount it when needed so it always starts fresh. */
export const SeasonFormModal = ({ season, suggestedNumber = 1, onClose, onSaved }: SeasonFormModalProps) => {
  const qc = useQueryClient();
  const editing = Boolean(season);
  const [number, setNumber] = useState(String(season?.number ?? suggestedNumber));
  const [name, setName] = useState(season?.name ?? `Season ${suggestedNumber}`);
  const [nameTouched, setNameTouched] = useState(editing);
  const [startsOn, setStartsOn] = useState(dateValue(season?.starts_on));
  const [endsOn, setEndsOn] = useState(dateValue(season?.ends_on));
  const [matchDays, setMatchDays] = useState<number[]>(season?.match_days?.length ? season.match_days : [0]);
  const [slots, setSlots] = useState<string[]>(season?.kickoff_slots?.length ? season.kickoff_slots : ['20:00', '20:30']);
  const [perDay, setPerDay] = useState(season?.matches_per_day ? String(season.matches_per_day) : '');
  const [submitted, setSubmitted] = useState(false);

  const perDayValue = perDay.trim() === '' ? 0 : Number(perDay);
  const numberValue = Number(number);
  const errors = {
    number: !editing && (!Number.isInteger(numberValue) || numberValue < 1 || numberValue > 999) ? 'Use a whole number from 1 to 999.' : '',
    name: name.trim().length < 2 || name.trim().length > 60 ? 'Give the season a name of 2 to 60 characters.' : '',
    dates: startsOn && endsOn && endsOn < startsOn ? "The season can't end before it starts." : '',
    days: matchDays.length === 0 ? 'Pick at least one match day.' : '',
    slots: slots.length === 0 || slots.some((t) => !TIME_PATTERN.test(t)) ? 'Add at least one kick-off time, and fill in every box.' : '',
    perDay: !Number.isInteger(perDayValue) || perDayValue < 0 || perDayValue > 99 ? 'Use a whole number from 1 to 99, or leave it empty.' : '',
  };
  const hasErrors = Boolean(errors.number || errors.name || errors.dates || errors.days || errors.slots || errors.perDay);

  const toggleDay = (day: number) => setMatchDays((prev) => (prev.includes(day) ? prev.filter((d) => d !== day) : [...prev, day].sort((a, b) => a - b)));
  const setSlot = (index: number, value: string) => setSlots((prev) => prev.map((t, i) => (i === index ? value : t)));

  const save = useMutation({
    mutationFn: () => {
      const body = {
        number: numberValue,
        name: name.trim(),
        starts_on: startsOn,
        ends_on: endsOn,
        match_days: matchDays,
        kickoff_slots: slots,
        matches_per_day: perDayValue,
      };
      return season ? arenaApi.updateSeason(season.id, body) : arenaApi.createSeason(body);
    },
    onSuccess: (saved) => {
      toast.success(editing ? 'Season updated.' : `${saved.name} created.`);
      invalidateArena(qc);
      onSaved?.(saved);
      onClose();
    },
    onError: (err) => toast.error(errorMessage(err)),
  });

  const onNumberChange = (value: string) => {
    setNumber(value);
    if (!nameTouched) setName(`Season ${value}`);
  };

  return (
    <Modal shape="square"
      open
      onClose={save.isPending ? undefined : onClose}
      title={editing ? 'Edit season' : 'New season'}
      subtitle={editing ? season?.name : 'A season holds your divisions, clubs and fixtures'}
      maxWidth="xl"
      footer={
        <>
          <Button shape="square" variant="outline" onClick={onClose} disabled={save.isPending}>
            Cancel
          </Button>
          <Button shape="square" type="submit" form={FORM_ID} loading={save.isPending}>
            {editing ? 'Save changes' : 'Create season'}
          </Button>
        </>
      }
    >
      <form
        id={FORM_ID}
        noValidate
        className="grid grid-cols-1 gap-4 sm:grid-cols-2"
        onSubmit={(e) => {
          e.preventDefault();
          setSubmitted(true);
          if (!hasErrors) save.mutate();
        }}
      >
        <Field
          label="Season number"
          htmlFor="season-number"
          hint={editing ? "The number can't be changed once the season exists." : 'Seasons are numbered in order: 1, 2, 3...'}
          error={submitted ? errors.number : undefined}
        >
          <Input shape="square"
            id="season-number"
            type="number"
            inputMode="numeric"
            min={1}
            max={999}
            value={number}
            disabled={editing}
            invalid={submitted && Boolean(errors.number)}
            onChange={(e) => onNumberChange(e.target.value)}
          />
        </Field>
        <Field label="Season name" htmlFor="season-name" error={submitted ? errors.name : undefined}>
          <Input shape="square"
            id="season-name"
            value={name}
            maxLength={60}
            placeholder="Season 1"
            invalid={submitted && Boolean(errors.name)}
            onChange={(e) => {
              setName(e.target.value);
              setNameTouched(true);
            }}
          />
        </Field>
        <Field label="Start date" htmlFor="season-start" hint="Optional. Fixtures begin on or after this date.">
          <Input shape="square" id="season-start" type="date" value={startsOn} onChange={(e) => setStartsOn(e.target.value)} />
        </Field>
        <Field label="End date" htmlFor="season-end" hint="Optional." error={submitted ? errors.dates : undefined}>
          <Input shape="square" id="season-end" type="date" value={endsOn} min={startsOn || undefined} invalid={submitted && Boolean(errors.dates)} onChange={(e) => setEndsOn(e.target.value)} />
        </Field>

        <div className="border-t border-gray-200 pt-4 dark:border-white/10 sm:col-span-2">
          <h3 className="text-sm font-extrabold text-sffl-navy dark:text-white">Match schedule</h3>
          <p className="mt-1 text-sm text-gray-600 dark:text-gray-400">
            When matches are played. Every division in this season uses it, and fixtures are spread over these days and times.
          </p>
        </div>

        <div className="sm:col-span-2">
          <Field label="Match days" hint="Tap every day of the week matches are played. Pick as many as you like." error={submitted ? errors.days : undefined}>
            <div role="group" aria-label="Match days" className="flex flex-wrap gap-2">
              {WEEKDAYS.map((w, i) => (
                <Button
                  key={w}
                  shape="square"
                  size="sm"
                  variant={matchDays.includes(i) ? 'navy' : 'outline'}
                  aria-pressed={matchDays.includes(i)}
                  aria-label={w}
                  className="min-h-11 min-w-14"
                  onClick={() => toggleDay(i)}
                >
                  {w.slice(0, 3)}
                </Button>
              ))}
            </div>
          </Field>
        </div>

        <div className="sm:col-span-2">
          <Field
            label="Kick-off times"
            hint="In West Africa Time (WAT). Matches on a game day are spread over these times, one after the other."
            error={submitted ? errors.slots : undefined}
          >
            <ul className="flex flex-col gap-2">
              {slots.map((slot, i) => (
                <li key={i} className="flex items-center gap-2">
                  <Input shape="square"
                    type="time"
                    aria-label={`Kick-off time ${i + 1}`}
                    value={slot}
                    invalid={submitted && !TIME_PATTERN.test(slot)}
                    className="w-full max-w-48"
                    onChange={(e) => setSlot(i, e.target.value)}
                  />
                  <IconButton shape="square"
                    icon={TrashIcon}
                    variant="danger"
                    label={`Remove kick-off time ${i + 1}`}
                    disabled={slots.length <= 1}
                    onClick={() => setSlots((prev) => prev.filter((_, j) => j !== i))}
                  />
                </li>
              ))}
            </ul>
          </Field>
          <Button shape="square"
            variant="outline"
            size="sm"
            icon={PlusIcon}
            className="mt-2"
            disabled={slots.length >= MAX_SLOTS}
            onClick={() => setSlots((prev) => [...prev, '21:00'])}
          >
            Add a kick-off time
          </Button>
        </div>

        <Field
          label="Matches per game day"
          htmlFor="season-per-day"
          hint="Optional. Leave empty to play one full round each game day, so every club plays once. Or set how many matches the division plays on each game day."
          error={submitted ? errors.perDay : undefined}
          className="sm:col-span-2"
        >
          <Input shape="square"
            id="season-per-day"
            type="number"
            inputMode="numeric"
            min={0}
            max={99}
            value={perDay}
            placeholder="A full round"
            invalid={submitted && Boolean(errors.perDay)}
            className="max-w-48"
            onChange={(e) => setPerDay(e.target.value)}
          />
        </Field>
      </form>
    </Modal>
  );
};
