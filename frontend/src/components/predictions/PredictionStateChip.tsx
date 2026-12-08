import {
    CheckCircleIcon,
    ClockIcon,
    HandThumbDownIcon,
    HandThumbUpIcon,
    MinusCircleIcon,
    XCircleIcon,
} from '@heroicons/react/24/outline';
import type { HeroIcon } from '../ui';
import type { PredictionPickState } from '../../types';

interface Look {
    label: string;
    icon: HeroIcon;
    className: string;
    provisional: boolean;
}

// CLINCHED and BUSTED are provisional until an admin confirms the match's
// results, so they read as "looking good" / "needs help", never as won or lost.
const LOOKS: Record<PredictionPickState, Look> = {
    PENDING: {
        label: 'Waiting',
        icon: ClockIcon,
        className: 'bg-gray-100 text-gray-700 border-gray-200 dark:bg-gray-700/60 dark:text-gray-200 dark:border-gray-600',
        provisional: false,
    },
    CLINCHED: {
        label: 'Looking good',
        icon: HandThumbUpIcon,
        className: 'bg-amber-50 text-amber-800 border-amber-200 dark:bg-amber-950/40 dark:text-amber-300 dark:border-amber-800',
        provisional: true,
    },
    BUSTED: {
        label: 'Needs help',
        icon: HandThumbDownIcon,
        className: 'bg-blue-50 text-blue-800 border-blue-200 dark:bg-blue-950/40 dark:text-blue-300 dark:border-blue-800',
        provisional: true,
    },
    WON: {
        label: 'Won',
        icon: CheckCircleIcon,
        className: 'bg-emerald-50 text-emerald-700 border-emerald-200 dark:bg-emerald-950/40 dark:text-emerald-300 dark:border-emerald-800',
        provisional: false,
    },
    LOST: {
        label: 'Lost',
        icon: XCircleIcon,
        className: 'bg-red-50 text-red-700 border-red-200 dark:bg-red-950/40 dark:text-red-300 dark:border-red-800',
        provisional: false,
    },
    VOID: {
        label: 'Void, no points',
        icon: MinusCircleIcon,
        className: 'bg-gray-100 text-gray-600 border-gray-200 dark:bg-gray-700/60 dark:text-gray-300 dark:border-gray-600',
        provisional: false,
    },
};

interface Props {
    state: PredictionPickState;
    className?: string;
}

/** Where a pick stands, as a small chip. Provisional verdicts say so. */
export const PredictionStateChip = ({ state, className = '' }: Props) => {
    const look = LOOKS[state] ?? LOOKS.PENDING;
    const Icon = look.icon;
    return (
        <span className={`inline-flex items-center gap-1 ${className}`}>
            <span
                className={`inline-flex items-center gap-1 rounded-md border px-2 py-0.5 text-[11px] font-black ${look.className}`}
            >
                <Icon className="w-3.5 h-3.5 shrink-0" aria-hidden="true" />
                {look.label}
            </span>
            {look.provisional && (
                <span className="text-[10px] font-bold text-gray-500 dark:text-gray-400">provisional</span>
            )}
        </span>
    );
};
