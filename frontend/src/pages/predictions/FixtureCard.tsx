import { ClockIcon, LockClosedIcon, MapPinIcon } from '@heroicons/react/24/outline';
import { PredictionMatchFacts } from '../../components';
import { formatKickoff, kickoffCountdown } from '../../utils';
import type { Draft, DraftPick } from '../../utils';
import type { PredictionMatchView, PredictionPick } from '../../types';
import { BankerToggle } from './BankerToggle';
import { BonusMarketRow } from './BonusMarketRow';
import { LockedMarketRow } from './LockedMarketRow';
import { WinnerPicker } from './WinnerPicker';

interface Props {
    match: PredictionMatchView;
    draft: Draft;
    now: number;
    bankerMultiplier: number;
    bonusUsed: number;
    bonusAllowed: number;
    onPick: (marketId: string, pick: PredictionPick | null) => void;
    onBanker: (marketId: string, on: boolean) => void;
}

/** One fixture on the card: both teams, kickoff, the winner picker and the bonus rows, or the read-only view once it has kicked off. */
export const FixtureCard = ({ match, draft, now, bankerMultiplier, bonusUsed, bonusAllowed, onPick, onBanker }: Props) => {
    const winner = match.markets.find((m) => m.kind === 'MATCH_RESULT');
    const bonus = match.markets.filter((m) => m.kind !== 'MATCH_RESULT');
    const countdown = kickoffCountdown(match.start_time, now);
    const capped = bonusUsed >= bonusAllowed;
    const get = (id: string): DraftPick | undefined => draft[id];

    return (
        <section className="overflow-hidden rounded-2xl border border-gray-200 bg-white shadow-sm dark:border-gray-700 dark:bg-gray-800/80">
            <header className="border-b border-gray-100 bg-gray-50 p-3 dark:border-gray-700 dark:bg-gray-900/40 sm:p-4">
                <div className="grid grid-cols-[1fr_auto_1fr] items-center gap-2">
                    <div className="flex min-w-0 items-center gap-2">
                        <img src={match.home.logo || '/images/default_football.webp'} alt="" loading="lazy" className="h-10 w-10 shrink-0 rounded-full bg-white object-contain sm:h-12 sm:w-12" />
                        <span className="min-w-0 truncate text-sm font-black text-sffl-navy dark:text-white sm:text-base" title={match.home.name}>
                            {match.home.short_name || match.home.name}
                        </span>
                    </div>
                    <span className="text-xs font-black text-gray-400 dark:text-gray-500">v</span>
                    <div className="flex min-w-0 items-center justify-end gap-2">
                        <span className="min-w-0 truncate text-right text-sm font-black text-sffl-navy dark:text-white sm:text-base" title={match.away.name}>
                            {match.away.short_name || match.away.name}
                        </span>
                        <img src={match.away.logo || '/images/default_football.webp'} alt="" loading="lazy" className="h-10 w-10 shrink-0 rounded-full bg-white object-contain sm:h-12 sm:w-12" />
                    </div>
                </div>
                <div className="mt-2 flex flex-wrap items-center justify-between gap-x-3 gap-y-1 text-xs font-semibold text-gray-600 dark:text-gray-300">
                    <span className="inline-flex items-center gap-1">
                        <ClockIcon className="h-4 w-4" aria-hidden="true" />
                        {formatKickoff(match.start_time)}
                    </span>
                    {match.venue && (
                        <span className="inline-flex min-w-0 items-center gap-1">
                            <MapPinIcon className="h-4 w-4 shrink-0" aria-hidden="true" />
                            <span className="truncate">{match.venue}</span>
                        </span>
                    )}
                    {match.locked ? (
                        <span className="inline-flex items-center gap-1 rounded-md bg-gray-200 px-2 py-0.5 font-black text-gray-700 dark:bg-gray-700 dark:text-gray-200">
                            <LockClosedIcon className="h-3.5 w-3.5" aria-hidden="true" />
                            Locked
                        </span>
                    ) : (
                        <span className="font-black text-sffl-red">{countdown || 'Kicking off'}</span>
                    )}
                </div>
            </header>

            <div className="space-y-3 p-3 sm:p-4">
                {match.locked ? (
                    <>
                        <PredictionMatchFacts facts={match.facts} home={match.home} away={match.away} />
                        {match.markets
                            .filter((m) => m.kind === 'MATCH_RESULT' || m.mine)
                            .map((m) => (
                                <LockedMarketRow key={m.id} market={m} match={match} />
                            ))}
                    </>
                ) : (
                    <>
                        {winner && (
                            <WinnerPicker
                                market={winner}
                                match={match}
                                value={get(winner.id)?.pick}
                                onChange={(pick) => onPick(winner.id, pick)}
                            />
                        )}
                        {winner && get(winner.id) && (
                            <BankerToggle
                                on={!!get(winner.id)?.banker}
                                multiplier={bankerMultiplier}
                                onToggle={(on) => onBanker(winner.id, on)}
                            />
                        )}
                        {bonus.length > 0 && (
                            <div className="space-y-2 pt-1">
                                <p className="text-xs font-black text-gray-500 dark:text-gray-400">
                                    Bonus picks ({bonusUsed}/{bonusAllowed} used across the card)
                                </p>
                                {bonus.map((m) => (
                                    <BonusMarketRow
                                        key={m.id}
                                        market={m}
                                        match={match}
                                        value={get(m.id)}
                                        bankerMultiplier={bankerMultiplier}
                                        capped={capped}
                                        bonusUsed={bonusUsed}
                                        bonusAllowed={bonusAllowed}
                                        onPick={(pick) => onPick(m.id, pick)}
                                        onBanker={(on) => onBanker(m.id, on)}
                                    />
                                ))}
                            </div>
                        )}
                    </>
                )}
            </div>
        </section>
    );
};
