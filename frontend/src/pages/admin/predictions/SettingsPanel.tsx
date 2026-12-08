import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Button, ConfirmDialog, Field, Input, Spinner } from '../../../components';
import { adminPredictionKeys, adminPredictionsApi } from '../../../services';
import { POINT_FIELDS, parseWholeNumber } from '../../../utils';
import type { PredictionPoints } from '../../../types';
import { useAdminPredictionWrite } from './useAdminPredictionWrite';

type Text = Record<keyof PredictionPoints, string>;

const toText = (p: PredictionPoints): Text =>
    Object.fromEntries(POINT_FIELDS.map((f) => [f.key, String(p[f.key])])) as Text;

/** The points table. Changing it affects how picks are scored from then on. */
export const SettingsPanel = () => {
    const { data, isLoading } = useQuery({
        queryKey: adminPredictionKeys.settings,
        queryFn: adminPredictionsApi.getSettings,
    });
    const { run, busy } = useAdminPredictionWrite();
    const [edits, setEdits] = useState<Partial<Text>>({});
    const [confirming, setConfirming] = useState(false);

    if (isLoading || !data) return <Spinner label="Loading settings" className="py-10" />;

    const saved = toText(data.points);
    const text: Text = { ...saved, ...edits };
    const parsed = POINT_FIELDS.map((f) => ({ f, value: parseWholeNumber(text[f.key], f.min, 1000) }));
    const invalid = parsed.some((p) => p.value === null);
    const dirty = POINT_FIELDS.some((f) => text[f.key] !== saved[f.key]);

    const save = async () => {
        const points = Object.fromEntries(parsed.map((p) => [p.f.key, p.value])) as unknown as PredictionPoints;
        const ok = await run(() => adminPredictionsApi.updateSettings({ points }), 'Points table saved', 'Could not save the points');
        if (ok) {
            setEdits({});
            setConfirming(false);
        }
    };

    return (
        <div className="max-w-2xl space-y-4">
            <p className="text-sm text-gray-700 dark:text-gray-300">
                What each correct pick is worth. The banker multiplier applies to the one pick a fan banks. Fans see this table on the How it works tab.
            </p>
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                {parsed.map(({ f, value }) => (
                    <Field
                        key={f.key}
                        label={f.label}
                        htmlFor={`points-${f.key}`}
                        hint={f.hint}
                        error={value === null ? `Enter a whole number${f.min > 0 ? ` of ${f.min} or more` : ''}.` : undefined}
                    >
                        <Input
                            id={`points-${f.key}`}
                            type="text"
                            inputMode="numeric"
                            value={text[f.key]}
                            invalid={value === null}
                            onChange={(e) => setEdits((prev) => ({ ...prev, [f.key]: e.target.value }))}
                        />
                    </Field>
                ))}
            </div>
            <div className="flex flex-wrap gap-2">
                <Button variant="primary" disabled={!dirty || invalid} onClick={() => setConfirming(true)}>
                    Save points
                </Button>
                <Button variant="secondary" disabled={!dirty} onClick={() => setEdits({})}>
                    Discard changes
                </Button>
            </div>
            <ConfirmDialog
                open={confirming}
                title="Change the points table?"
                tone="warning"
                confirmLabel="Save points"
                pending={busy}
                description="New values apply to picks as they are graded from now on. Check any rounds already in play: provisional points on open rounds will change."
                onConfirm={save}
                onCancel={() => setConfirming(false)}
            />
        </div>
    );
};
