import { ArrowRightOnRectangleIcon, CheckIcon } from '@heroicons/react/24/outline';
import { Button } from '../../components';
import type { CardTally } from '../../utils';
import type { PredictionMe } from '../../types';

interface Props {
    tally: CardTally;
    me: PredictionMe | undefined;
    /** At least one match is still open for picks. */
    canEdit: boolean;
    signedIn: boolean;
    dirty: boolean;
    problems: string[];
    saving: boolean;
    saveError: string | null;
    showTotals: boolean;
    onSave: () => void;
}

const Stat = ({ children, bad = false }: { children: React.ReactNode; bad?: boolean }) => (
    <span className={bad ? 'text-red-600 dark:text-red-400' : ''}>{children}</span>
);

/**
 * The bar pinned above the bottom nav: how much of the card is filled in, the
 * points so far, and the one Save button. It sits inside the card's own column,
 * so it never covers the picks it is counting.
 */
export const CardMeter = ({ tally, me, canEdit, signedIn, dirty, problems, saving, saveError, showTotals, onSave }: Props) => {
    const overBonus = tally.bonusUsed > tally.bonusAllowed;
    const overBanker = tally.bankerUsed > tally.bankerAllowed;

    return (
        <div className="sticky bottom-[calc(3.5rem+env(safe-area-inset-bottom,0px)+0.5rem)] z-30 lg:bottom-4">
            <div className="rounded-2xl border border-gray-200 bg-white/95 p-3 shadow-xl backdrop-blur-md dark:border-gray-700 dark:bg-gray-900/95">
                <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between sm:gap-4">
                    <div className="min-w-0 text-xs font-black text-sffl-navy dark:text-white sm:text-sm">
                        <p className="flex flex-wrap gap-x-2 gap-y-0.5">
                            <Stat bad={overBonus}>
                                Bonus picks {tally.bonusUsed}/{tally.bonusAllowed}
                            </Stat>
                            <span aria-hidden="true">·</span>
                            <Stat bad={overBanker}>
                                Banker {tally.bankerUsed}/{tally.bankerAllowed}
                            </Stat>
                            <span aria-hidden="true">·</span>
                            <Stat>
                                {tally.winnersPicked} of {tally.winnersTotal} winners picked
                            </Stat>
                        </p>
                        {showTotals && me && (
                            <p className="mt-0.5 text-[11px] font-bold text-gray-600 dark:text-gray-300">
                                Settled {me.settled_points} pts · Provisional {me.provisional_points} pts
                            </p>
                        )}
                        {problems.map((p) => (
                            <p key={p} className="mt-0.5 text-[11px] font-bold text-red-600 dark:text-red-400">
                                {p}
                            </p>
                        ))}
                        {saveError && (
                            <p role="alert" className="mt-0.5 text-[11px] font-bold text-red-600 dark:text-red-400">
                                {saveError}
                            </p>
                        )}
                    </div>
                    {canEdit && (
                        <Button
                            variant="primary"
                            size="lg"
                            icon={signedIn ? CheckIcon : ArrowRightOnRectangleIcon}
                            loading={saving}
                            disabled={signedIn && (!dirty || problems.length > 0)}
                            onClick={onSave}
                            className="w-full sm:w-auto"
                        >
                            {signedIn ? (dirty ? 'Save my picks' : 'Saved') : 'Sign in to save'}
                        </Button>
                    )}
                </div>
            </div>
        </div>
    );
};
