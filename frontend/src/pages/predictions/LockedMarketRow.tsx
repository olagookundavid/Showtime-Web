import { StarIcon } from '@heroicons/react/24/solid';
import { PredictionStateChip } from '../../components';
import { marketTitle, pickLabel } from '../../utils';
import type { PredictionMarketView, PredictionMatchView } from '../../types';
import { CrowdBar } from './CrowdBar';

interface Props {
    market: PredictionMarketView;
    match: PredictionMatchView;
}

/** A market after kickoff: read-only, with the fan's pick, how it's going, and the crowd split. */
export const LockedMarketRow = ({ market, match }: Props) => {
    const mine = market.mine;
    const void_ = mine?.state === 'VOID';
    return (
        <div className="rounded-xl border border-gray-200 bg-white p-3 dark:border-gray-700 dark:bg-gray-800">
            <p className="text-xs font-bold text-gray-500 dark:text-gray-400">{marketTitle(market, match)}</p>
            {mine ? (
                <>
                    <div className="mt-1 flex flex-wrap items-center justify-between gap-2">
                        <p className="min-w-0 text-sm font-black text-sffl-navy dark:text-white">
                            {pickLabel(market, match, mine.pick)}
                            {mine.banker && (
                                <span className="ml-2 inline-flex items-center gap-0.5 align-middle text-xs font-black text-sffl-gold">
                                    <StarIcon className="h-3.5 w-3.5" aria-hidden="true" />
                                    Banker
                                </span>
                            )}
                        </p>
                        <PredictionStateChip state={mine.state} />
                    </div>
                    <p className="mt-1 text-xs font-semibold text-gray-600 dark:text-gray-300">
                        {void_
                            ? 'Void, no points. This is not a loss.'
                            : mine.settled
                              ? `${mine.points} points (settled)`
                              : mine.points > 0
                                ? `${mine.points} points so far (provisional)`
                                : 'No points yet'}
                    </p>
                </>
            ) : (
                <p className="mt-1 text-sm font-semibold text-gray-500 dark:text-gray-400">No pick made</p>
            )}
            <CrowdBar market={market} match={match} />
        </div>
    );
};
