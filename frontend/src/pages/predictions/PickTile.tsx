import type { ReactNode } from 'react';

interface Props {
    selected: boolean;
    onClick: () => void;
    children: ReactNode;
    disabled?: boolean;
    /** Tap target height. `lg` is the big winner buttons. */
    size?: 'md' | 'lg';
    className?: string;
    'aria-label'?: string;
}

/**
 * A selectable answer: one of HOME / DRAW / AWAY, a margin chip, Over or Under.
 * Tapping a selected tile again clears it, so a fan can take a pick back.
 */
export const PickTile = ({ selected, onClick, children, disabled = false, size = 'md', className = '', ...rest }: Props) => (
    <button
        type="button"
        aria-pressed={selected}
        aria-label={rest['aria-label']}
        disabled={disabled}
        onClick={onClick}
        className={`flex min-w-0 flex-col items-center justify-center gap-1 rounded-xl border-2 px-2 text-center font-black transition-all focus:outline-none focus-visible:ring-2 focus-visible:ring-sffl-red active:scale-95 disabled:cursor-not-allowed disabled:opacity-50 disabled:active:scale-100 ${
            size === 'lg' ? 'min-h-20 py-2 text-sm' : 'min-h-11 py-1.5 text-xs sm:text-sm'
        } ${
            selected
                ? 'border-sffl-red bg-sffl-red text-white shadow-md'
                : 'border-gray-200 bg-white text-sffl-navy hover:border-sffl-red/60 dark:border-gray-600 dark:bg-gray-800 dark:text-white'
        } ${className}`}
    >
        {children}
    </button>
);
