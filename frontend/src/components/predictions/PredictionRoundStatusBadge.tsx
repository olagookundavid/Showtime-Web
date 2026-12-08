import type { PredictionRoundStatus } from '../../types';

const CLASSES: Record<PredictionRoundStatus, string> = {
    DRAFT: 'bg-amber-50 text-amber-700 border-amber-200 dark:bg-amber-950/40 dark:text-amber-300 dark:border-amber-800',
    OPEN: 'bg-emerald-50 text-emerald-700 border-emerald-200 dark:bg-emerald-950/40 dark:text-emerald-300 dark:border-emerald-800',
    CLOSED: 'bg-gray-100 text-gray-600 border-gray-200 dark:bg-gray-700/60 dark:text-gray-300 dark:border-gray-600',
};

const LABELS: Record<PredictionRoundStatus, string> = { DRAFT: 'Draft', OPEN: 'Open', CLOSED: 'Closed' };

/** A round's status as a badge: Draft, Open or Closed. */
export const PredictionRoundStatusBadge = ({ status }: { status: PredictionRoundStatus }) => (
    <span className={`inline-flex items-center rounded-md border px-2 py-0.5 text-xs font-bold ${CLASSES[status] ?? CLASSES.CLOSED}`}>
        {LABELS[status] ?? status}
    </span>
);
