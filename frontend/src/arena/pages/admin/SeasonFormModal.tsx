import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import toast from 'react-hot-toast';
import { PlusIcon, TrashIcon } from '@heroicons/react/24/outline';
import { Button, Field, IconButton, Input, Modal, Select } from '../../../components';
import { arenaApi } from '../../../services';
import type { ArenaMatchSlot, ArenaSeason } from '../../../types';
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
const TIME_PATTERN = /^\d{2}:\d{2}$/;
const MAX_MANAGERS = 10;
const DEFAULT_MANAGERS = 4;
const DEFAULT_SLOTS: ArenaMatchSlot[] = [
  { day: 0, time: '20:00' },
  { day: 0, time: '20:30' },
];

/** The next row to offer: the same day, half an hour after the last one. */
const nextSlot = (slots: ArenaMatchSlot[]): ArenaMatchSlot => {
  const last = slots[slots.length - 1];
  if (!last || !TIME_PATTERN.test(last.time)) return { day: 0, time: '20:00' };
  const [h, m] = last.time.split(':').map(Number);
  const total = h * 60 + m + 30;
  if (total >= 24 * 60) return { day: last.day, time: last.time };
  return { day: last.day, time: `${String(Math.floor(total / 60)).padStart(2, '0')}:${String(total % 60).padStart(2, '0')}` };
};

/** Create a season, or edit one's name, dates, manager limit and schedule. Once the season has started only the schedule can change.
 * Mount it when needed so it always starts fresh. */
export const SeasonFormModal = ({ season, suggestedNumber = 1, onClose, onSaved }: SeasonFormModalProps) => {
  const qc = useQueryClient();
  const editing = Boolean(season);
  const [number, setNumber] = useState(String(season?.number ?? suggestedNumber));
  const [name, setName] = useState(season?.name ?? `Season ${suggestedNumber}`);
  const [nameTouched, setNameTouched] = useState(editing);
  const [startsOn, setStartsOn] = useState(dateValue(season?.starts_on));
  const [endsOn, setEndsOn] = useState(dateValue(season?.ends_on));
  const [slots, setSlots] = useState<ArenaMatchSlot[]>(season?.match_slots?.length ? season.match_slots : DEFAULT_SLOTS);
  const [maxManagers, setMaxManagers] = useState(String(season?.max_managers ?? DEFAULT_MANAGERS));
  const [submitted, setSubmitted] = useState(false);
  // A season that is live, in its playoffs or completed keeps its name, dates and manager limit.
  const locked = Boolean(season && season.status !== 'setup');
  const lockedHint = season?.status === 'completed' ? "This season is completed, so this can't be changed." : "This season has started, so this can't be changed.";

  const numberValue = Number(number);
  const maxManagersValue = Number(maxManagers);
  const errors = {
    number: !editing && (!Number.isInteger(numberValue) || numberValue < 1 || numberValue > 999) ? 'Use a whole number from 1 to 999.' : '',
    name: name.trim().length < 2 || name.trim().length > 60 ? 'Give the season a name of 2 to 60 characters.' : '',
    dates: startsOn && endsOn && endsOn < startsOn ? "The season can't end before it starts." : '',
    slots: slots.length === 0 || slots.some((sl) => !TIME_PATTERN.test(sl.time)) ? 'Add at least one kick-off slot, and fill in every time.' : '',
    maxManagers:
      !Number.isInteger(maxManagersValue) || maxManagersValue < 1 || maxManagersValue > MAX_MANAGERS ? `Use a whole number from 1 to ${MAX_MANAGERS}.` : '',
  };
  const hasErrors = Boolean(errors.number || errors.name || errors.dates || errors.slots || errors.maxManagers);

  const setSlot = (index: number, patch: Partial<ArenaMatchSlot>) => setSlots((prev) => prev.map((sl, i) => (i === index ? { ...sl, ...patch } : sl)));

  const save = useMutation({
    mutationFn: () => {
      const body = {
        number: numberValue,
        name: name.trim(),
        starts_on: startsOn,
        ends_on: endsOn,
        match_slots: slots,
        max_managers: maxManagersValue,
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
        <Field label="Season name" htmlFor="season-name" hint={locked ? lockedHint : undefined} error={submitted ? errors.name : undefined}>
          <Input shape="square"
            id="season-name"
            value={name}
            maxLength={60}
            placeholder="Season 1"
            disabled={locked}
            invalid={submitted && Boolean(errors.name)}
            onChange={(e) => {
              setName(e.target.value);
              setNameTouched(true);
            }}
          />
        </Field>
        <Field label="Start date" htmlFor="season-start" hint={locked ? lockedHint : 'Optional. Fixtures begin on or after this date.'}>
          <Input shape="square" id="season-start" type="date" value={startsOn} disabled={locked} onChange={(e) => setStartsOn(e.target.value)} />
        </Field>
        <Field label="End date" htmlFor="season-end" hint={locked ? lockedHint : 'Optional.'} error={submitted ? errors.dates : undefined}>
          <Input
            shape="square"
            id="season-end"
            type="date"
            value={endsOn}
            min={startsOn || undefined}
            disabled={locked}
            invalid={submitted && Boolean(errors.dates)}
            onChange={(e) => setEndsOn(e.target.value)}
          />
        </Field>

        <div className="border-t border-gray-200 pt-4 dark:border-white/10 sm:col-span-2">
          <h3 className="text-sm font-extrabold text-sffl-navy dark:text-white">Club managers</h3>
          <p className="mt-1 text-sm text-gray-600 dark:text-gray-400">
            Managers pick team sheets, make contract offers, answer release requests and report results. Every manager of a club can do all of it.
          </p>
        </div>
        <Field
          label="Managers per club"
          htmlFor="season-max-managers"
          hint={
            locked
              ? lockedHint
              : editing
                ? `1 to ${MAX_MANAGERS}. Lowering it removes nobody: clubs over the limit just can't add more.`
                : `1 to ${MAX_MANAGERS}. You can change it until the season starts.`
          }
          error={submitted ? errors.maxManagers : undefined}
        >
          <Input
            shape="square"
            id="season-max-managers"
            type="number"
            inputMode="numeric"
            min={1}
            max={MAX_MANAGERS}
            value={maxManagers}
            disabled={locked}
            invalid={submitted && Boolean(errors.maxManagers)}
            onChange={(e) => setMaxManagers(e.target.value)}
          />
        </Field>

        <div className="border-t border-gray-200 pt-4 dark:border-white/10 sm:col-span-2">
          <h3 className="text-sm font-extrabold text-sffl-navy dark:text-white">Match schedule</h3>
          <p className="mt-1 text-sm text-gray-600 dark:text-gray-400">
            Add a slot for every match you play in a week: a day and a kick-off time. Matches take the slots in order, one each, and the week repeats until every
            fixture has a time. Every division in this season uses it.
          </p>
        </div>

        <div className="sm:col-span-2">
          <Field
            label={`Kick-off slots (${slots.length} ${slots.length === 1 ? 'match' : 'matches'} a week)`}
            hint="Times are in West Africa Time (WAT). Add as many as you like. Add the same day and time twice to play two matches at once. A club is never put in two matches at the same time, so a slot that would do that is left empty."
            error={submitted ? errors.slots : undefined}
          >
            <ul className="flex flex-col gap-2">
              {slots.map((slot, i) => (
                <li key={i} className="flex flex-wrap items-center gap-2">
                  <Select
                    shape="square"
                    aria-label={`Slot ${i + 1} day`}
                    value={slot.day}
                    className="w-40 max-w-full"
                    onChange={(e) => setSlot(i, { day: Number(e.target.value) })}
                  >
                    {WEEKDAYS.map((w, d) => (
                      <option key={w} value={d}>
                        {w}
                      </option>
                    ))}
                  </Select>
                  <Input
                    shape="square"
                    type="time"
                    aria-label={`Slot ${i + 1} kick-off time`}
                    value={slot.time}
                    invalid={submitted && !TIME_PATTERN.test(slot.time)}
                    className="w-40 max-w-full"
                    onChange={(e) => setSlot(i, { time: e.target.value })}
                  />
                  <IconButton
                    shape="square"
                    icon={TrashIcon}
                    variant="danger"
                    label={`Remove slot ${i + 1}`}
                    disabled={slots.length <= 1}
                    onClick={() => setSlots((prev) => prev.filter((_, j) => j !== i))}
                  />
                </li>
              ))}
            </ul>
          </Field>
          <Button shape="square" variant="outline" size="sm" icon={PlusIcon} className="mt-2" onClick={() => setSlots((prev) => [...prev, nextSlot(prev)])}>
            Add a kick-off slot
          </Button>
        </div>
      </form>
    </Modal>
  );
};
