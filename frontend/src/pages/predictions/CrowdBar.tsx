import { crowdOptionLabel, crowdShares } from '../../utils';
import type { PredictionMarketView, PredictionMatchView } from '../../types';

interface Props {
    market: PredictionMarketView;
    match: PredictionMatchView;
}

/** How the crowd split on a market. The server only sends it after kickoff. */
export const CrowdBar = ({ market, match }: Props) => {
    if (!market.crowd) return null;
    const shares = crowdShares(market.crowd).slice(0, 4);
    if (shares.length === 0) return null;
    const mineKey =
        market.mine?.pick.player_id ?? market.mine?.pick.choice ?? market.mine?.pick.side;

    return (
        <div className="mt-2 space-y-1" aria-label="What other fans picked">
            <p className="text-[10px] font-bold text-gray-500 dark:text-gray-400">What other fans picked</p>
            {shares.map((s) => (
                <div key={s.key} className="flex items-center gap-2 text-[11px]">
                    <span className={`w-24 shrink-0 truncate font-bold sm:w-32 ${s.key === mineKey ? 'text-sffl-red' : 'text-gray-600 dark:text-gray-300'}`}>
                        {crowdOptionLabel(market, match, s.key)}
                    </span>
                    <span className="h-2 min-w-0 flex-1 overflow-hidden rounded-full bg-gray-200 dark:bg-gray-700">
                        <span
                            className={`block h-full rounded-full ${s.key === mineKey ? 'bg-sffl-red' : 'bg-sffl-navy/60 dark:bg-gray-400'}`}
                            style={{ width: `${s.percent}%` }}
                        />
                    </span>
                    <span className="w-9 shrink-0 text-right font-black tabular-nums text-gray-700 dark:text-gray-200">{s.percent}%</span>
                </div>
            ))}
        </div>
    );
};
