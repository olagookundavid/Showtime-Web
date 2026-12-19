import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import toast from 'react-hot-toast';
import { Button, Field, Input, Modal, Select } from '../../../components';
import { arenaApi } from '../../../services';
import type { ArenaDivision, ArenaSchedule } from '../../../types';
import { describeSchedule, errorMessage } from '../../utils';
import { invalidateArena } from './seasonHelpers';

const FORM_ID = 'arena-division-form';

interface DivisionFormModalProps {
  seasonId: string;
  /** The season's schedule, shown as a reminder of when this division plays. */
  schedule?: ArenaSchedule;
  /** Leave out to add a division. */
  division?: ArenaDivision;
  onClose: () => void;
}

/** Add a division, or edit its name and playoff places. When it plays comes from the season. */
export const DivisionFormModal = ({ seasonId, schedule, division, onClose }: DivisionFormModalProps) => {
  const qc = useQueryClient();
  const editing = Boolean(division);
  const [name, setName] = useState(division?.name ?? '');
  const [description, setDescription] = useState(division?.description ?? '');
  const [playoffSpots, setPlayoffSpots] = useState(String(division?.playoff_spots ?? 4));
  const [submitted, setSubmitted] = useState(false);

  const errors = {
    name: name.trim().length < 2 || name.trim().length > 40 ? 'Give the division a name of 2 to 40 characters.' : '',
  };
  const hasErrors = Boolean(errors.name);

  const save = useMutation({
    mutationFn: () => {
      const body = {
        name: name.trim(),
        description: description.trim(),
        playoff_spots: Number(playoffSpots),
      };
      return division ? arenaApi.updateDivision(division.id, body) : arenaApi.createDivision(seasonId, body);
    },
    onSuccess: (saved) => {
      toast.success(editing ? 'Division updated.' : `${saved.name} added.`);
      invalidateArena(qc);
      onClose();
    },
    onError: (err) => toast.error(errorMessage(err)),
  });

  return (
    <Modal shape="square"
      open
      onClose={onClose}
      title={editing ? 'Edit division' : 'Add a division'}
      subtitle={editing ? division?.name : 'A league of clubs that play each other'}
      maxWidth="xl"
      footer={
        <>
          <Button shape="square" variant="outline" onClick={onClose} disabled={save.isPending}>
            Cancel
          </Button>
          <Button shape="square" type="submit" form={FORM_ID} loading={save.isPending}>
            {editing ? 'Save changes' : 'Add division'}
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
        <Field label="Division name" htmlFor="division-name" error={submitted ? errors.name : undefined} className="sm:col-span-2">
          <Input shape="square"
            id="division-name"
            value={name}
            maxLength={40}
            placeholder="Premier Division"
            invalid={submitted && Boolean(errors.name)}
            onChange={(e) => setName(e.target.value)}
          />
        </Field>
        <Field label="Description" htmlFor="division-description" hint="Optional. One short line shown to visitors." className="sm:col-span-2">
          <Input shape="square" id="division-description" value={description} maxLength={90} placeholder="The top flight" onChange={(e) => setDescription(e.target.value)} />
        </Field>

        <Field label="Playoff places" htmlFor="division-playoffs" hint="How many clubs go on to the knock-out rounds after the league.">
          <Select shape="square" id="division-playoffs" value={playoffSpots} onChange={(e) => setPlayoffSpots(e.target.value)}>
            <option value="0">No playoffs</option>
            <option value="2">Top 2 (straight final)</option>
            <option value="4">Top 4 (semi-finals and final)</option>
            <option value="7">Top 7 (bye, quarter-finals, semis and final)</option>
          </Select>
        </Field>

        <p className="text-sm text-gray-600 dark:text-gray-400 sm:col-span-2">
          {schedule ? `Matches are played ${describeSchedule(schedule)}.` : 'Match days and kick-off times are set on the season.'} To change them, edit the season.
        </p>
      </form>
    </Modal>
  );
};
