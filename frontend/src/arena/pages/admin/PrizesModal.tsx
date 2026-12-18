import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import toast from 'react-hot-toast';
import { PlusIcon, TrashIcon } from '@heroicons/react/24/outline';
import { Button, Field, IconButton, Input, Modal } from '../../../components';
import { arenaApi } from '../../../services';
import type { ArenaSeason } from '../../../types';
import { errorMessage } from '../../utils';
import { invalidateArena } from './seasonHelpers';

const MAX_PRIZES = 30;
const FORM_ID = 'arena-prizes-form';

interface Row {
  key: number;
  label: string;
  amount: string;
}

interface PrizesModalProps {
  season: ArenaSeason;
  onClose: () => void;
}

/** Set the season's prizes: any number of them, each with a name and an amount. Mount it when needed so it starts fresh. */
export const PrizesModal = ({ season, onClose }: PrizesModalProps) => {
  const qc = useQueryClient();
  const [currency, setCurrency] = useState(season.prize_currency || '$');
  const [nextKey, setNextKey] = useState(season.prizes?.length ?? 0);
  const [rows, setRows] = useState<Row[]>(() => (season.prizes ?? []).map((p, i) => ({ key: i, label: p.label, amount: String(p.amount) })));
  const [submitted, setSubmitted] = useState(false);

  const rowError = (r: Row): string => {
    const label = r.label.trim();
    if (label.length < 2 || label.length > 60) return 'Name the prize in 2 to 60 characters.';
    const amount = Number(r.amount);
    if (r.amount.trim() === '' || !Number.isInteger(amount) || amount < 0) return 'Enter the amount as a whole number.';
    return '';
  };
  const currencyError = currency.trim().length < 1 || currency.trim().length > 5 ? 'Use 1 to 5 characters, like $ or NGN.' : '';
  const hasErrors = Boolean(currencyError) || rows.some((r) => rowError(r));

  const save = useMutation({
    mutationFn: () =>
      arenaApi.setPrizes(season.id, {
        currency: currency.trim(),
        prizes: rows.map((r) => ({ label: r.label.trim(), amount: Number(r.amount) })),
      }),
    onSuccess: () => {
      toast.success('Prizes saved.');
      invalidateArena(qc);
      onClose();
    },
    onError: (err) => toast.error(errorMessage(err)),
  });

  const update = (key: number, patch: Partial<Row>) => setRows((prev) => prev.map((r) => (r.key === key ? { ...r, ...patch } : r)));
  const add = () => {
    setRows((prev) => [...prev, { key: nextKey, label: '', amount: '' }]);
    setNextKey((k) => k + 1);
  };

  return (
    <Modal shape="square"
      open
      onClose={save.isPending ? undefined : onClose}
      title="Season prizes"
      subtitle={season.name}
      maxWidth="xl"
      footer={
        <>
          <Button shape="square" variant="outline" onClick={onClose} disabled={save.isPending}>
            Cancel
          </Button>
          <Button shape="square" type="submit" form={FORM_ID} loading={save.isPending}>
            Save prizes
          </Button>
        </>
      }
    >
      <form
        id={FORM_ID}
        noValidate
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          setSubmitted(true);
          if (!hasErrors) save.mutate();
        }}
      >
        <p className="text-sm text-gray-600 dark:text-gray-400">
          Add any prize you like. Only the prizes listed here are shown to visitors on the Tournament page, and nothing is shown if the list is empty.
        </p>

        <Field label="Currency" htmlFor="prize-currency" hint="Shown before each amount, for example $ or NGN." error={submitted ? currencyError : undefined}>
          <Input shape="square"
            id="prize-currency"
            value={currency}
            maxLength={5}
            invalid={submitted && Boolean(currencyError)}
            className="max-w-32"
            onChange={(e) => setCurrency(e.target.value)}
          />
        </Field>

        {rows.length === 0 ? (
          <p className="border border-dashed border-gray-300 p-4 text-sm text-gray-600 dark:border-white/20 dark:text-gray-400">
            No prizes yet. Add any prize you like, for example Regular Season Winner or Highest Goal Scorer.
          </p>
        ) : (
          <ul className="flex flex-col gap-3">
            {rows.map((r, i) => {
              const error = submitted ? rowError(r) : '';
              return (
                <li key={r.key} className="grid grid-cols-[minmax(0,1fr)_auto] items-start gap-2 sm:grid-cols-[minmax(0,1fr)_10rem_auto]">
                  <Field label={`Prize ${i + 1}`} htmlFor={`prize-label-${r.key}`} error={error || undefined} className="col-span-2 sm:col-span-1">
                    <Input shape="square"
                      id={`prize-label-${r.key}`}
                      value={r.label}
                      maxLength={60}
                      placeholder="Regular Season Winner"
                      invalid={Boolean(error)}
                      onChange={(e) => update(r.key, { label: e.target.value })}
                    />
                  </Field>
                  <Field label={`Amount (${currency.trim() || '$'})`} htmlFor={`prize-amount-${r.key}`}>
                    <Input shape="square"
                      id={`prize-amount-${r.key}`}
                      type="number"
                      inputMode="numeric"
                      min={0}
                      value={r.amount}
                      placeholder="200"
                      invalid={Boolean(error)}
                      onChange={(e) => update(r.key, { amount: e.target.value })}
                    />
                  </Field>
                  <IconButton shape="square"
                    icon={TrashIcon}
                    variant="danger"
                    label={`Remove prize ${i + 1}`}
                    className="mt-7"
                    onClick={() => setRows((prev) => prev.filter((x) => x.key !== r.key))}
                  />
                </li>
              );
            })}
          </ul>
        )}

        <div>
          <Button shape="square" variant="outline" size="sm" icon={PlusIcon} disabled={rows.length >= MAX_PRIZES} onClick={add}>
            Add prize
          </Button>
        </div>
      </form>
    </Modal>
  );
};
