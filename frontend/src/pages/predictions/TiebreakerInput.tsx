import { LockClosedIcon } from '@heroicons/react/24/outline';
import { Field, Input } from '../../components';
import type { PredictionTiebreaker } from '../../types';

interface Props {
    tiebreaker: PredictionTiebreaker;
    text: string;
    error?: string;
    onChange: (text: string) => void;
}

/** The tie-breaker: guess the combined final score of one match. Closest guess wins a tie on points. */
export const TiebreakerInput = ({ tiebreaker, text, error, onChange }: Props) => {
    const home = tiebreaker.home.short_name || tiebreaker.home.name;
    const away = tiebreaker.away.short_name || tiebreaker.away.name;
    const actual = tiebreaker.actual_total;

    return (
        <section className="rounded-2xl border border-gray-200 bg-white p-3 shadow-sm dark:border-gray-700 dark:bg-gray-800/80 sm:p-4">
            <h3 className="text-sm font-black text-sffl-navy dark:text-white">Tie-breaker</h3>
            <p className="mt-1 text-xs text-gray-600 dark:text-gray-300">
                If fans finish level on points, the closest guess wins. Optional.
            </p>
            <Field
                className="mt-3 max-w-xs"
                label={`Combined final score of ${home} v ${away}`}
                htmlFor="predict-tiebreaker"
                hint={tiebreaker.locked ? undefined : 'Locks when that match kicks off.'}
                error={error}
            >
                <Input
                    id="predict-tiebreaker"
                    type="text"
                    inputMode="numeric"
                    autoComplete="off"
                    placeholder="e.g. 38"
                    value={text}
                    readOnly={tiebreaker.locked}
                    invalid={!!error}
                    onChange={(e) => onChange(e.target.value)}
                />
            </Field>
            {tiebreaker.locked && (
                <p className="mt-2 inline-flex items-center gap-1 text-xs font-bold text-gray-600 dark:text-gray-300">
                    <LockClosedIcon className="h-4 w-4" aria-hidden="true" />
                    Locked.
                    {actual !== null && actual !== undefined ? ` The actual total was ${actual}.` : ' The actual total shows once results are confirmed.'}
                </p>
            )}
        </section>
    );
};
