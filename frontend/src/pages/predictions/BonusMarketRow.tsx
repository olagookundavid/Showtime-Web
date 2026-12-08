import { useState } from 'react';
import { Button } from '../../components';
import { marketTitle, pickLabel } from '../../utils';
import type { DraftPick } from '../../utils';
import type { PredictionMarketView, PredictionMatchView, PredictionPick } from '../../types';
import { BankerToggle } from './BankerToggle';
import { FirstTdPicker } from './FirstTdPicker';
import { PickTile } from './PickTile';

interface Props {
    market: PredictionMarketView;
    match: PredictionMatchView;
    value: DraftPick | undefined;
    bankerMultiplier: number;
    /** All bonus picks are used and this market has none: it can't take a new one. */
    capped: boolean;
    bonusUsed: number;
    bonusAllowed: number;
    onPick: (pick: PredictionPick | null) => void;
    onBanker: (on: boolean) => void;
}

/** A bonus market as a compact toggle row: question, what it's worth, the options, and the banker switch. */
export const BonusMarketRow = ({ market, match, value, bankerMultiplier, capped, bonusUsed, bonusAllowed, onPick, onBanker }: Props) => {
    const [choosing, setChoosing] = useState(false);
    const picked = !!value;
    const blocked = capped && !picked;
    const home = match.home.short_name || match.home.name;
    const away = match.away.short_name || match.away.name;
    const line = market.line !== undefined ? ` ${market.line}` : '';

    const toggle = (next: PredictionPick, isSelected: boolean) => onPick(isSelected ? null : next);

    let options: React.ReactNode;
    if (market.kind === 'FIRST_TD') {
        options = (
            <div className="flex flex-wrap items-center gap-2">
                <Button size="md" variant={picked ? 'navy' : 'outline'} disabled={blocked} onClick={() => setChoosing(true)}>
                    {picked ? 'Change player' : 'Choose a player'}
                </Button>
                {picked && value && (
                    <>
                        <span className="min-w-0 truncate text-sm font-black text-sffl-navy dark:text-white">
                            {pickLabel(market, match, value.pick)}
                        </span>
                        <Button size="sm" variant="ghost" onClick={() => onPick(null)}>
                            Remove
                        </Button>
                    </>
                )}
                <FirstTdPicker
                    open={choosing}
                    market={market}
                    match={match}
                    value={value?.pick.player_id}
                    onClose={() => setChoosing(false)}
                    onSelect={(playerId) => {
                        setChoosing(false);
                        onPick({ player_id: playerId });
                    }}
                />
            </div>
        );
    } else if (market.kind === 'CUSTOM') {
        const chosen = value?.pick.option;
        options = (
            <div className="grid grid-cols-2 gap-2">
                {(market.options ?? []).map((o) => (
                    <PickTile key={o} selected={chosen === o} disabled={blocked} onClick={() => toggle({ option: o }, chosen === o)}>
                        {o}
                    </PickTile>
                ))}
            </div>
        );
    } else if (market.kind === 'FIRST_SCORE') {
        const side = value?.pick.side;
        options = (
            <div className="grid grid-cols-3 gap-2">
                <PickTile selected={side === 'HOME'} disabled={blocked} onClick={() => toggle({ side: 'HOME' }, side === 'HOME')}>
                    {home}
                </PickTile>
                <PickTile selected={side === 'NONE'} disabled={blocked} onClick={() => toggle({ side: 'NONE' }, side === 'NONE')}>
                    Nobody
                </PickTile>
                <PickTile selected={side === 'AWAY'} disabled={blocked} onClick={() => toggle({ side: 'AWAY' }, side === 'AWAY')}>
                    {away}
                </PickTile>
            </div>
        );
    } else {
        const choice = value?.pick.choice;
        options = (
            <div className="grid grid-cols-2 gap-2">
                <PickTile selected={choice === 'OVER'} disabled={blocked} onClick={() => toggle({ choice: 'OVER' }, choice === 'OVER')}>
                    Over{line}
                </PickTile>
                <PickTile selected={choice === 'UNDER'} disabled={blocked} onClick={() => toggle({ choice: 'UNDER' }, choice === 'UNDER')}>
                    Under{line}
                </PickTile>
            </div>
        );
    }

    return (
        <div
            className={`rounded-xl border p-3 transition-colors ${
                picked
                    ? 'border-sffl-red/40 bg-sffl-red/5 dark:border-sffl-red/50 dark:bg-sffl-red/10'
                    : 'border-gray-200 bg-white dark:border-gray-700 dark:bg-gray-800'
            }`}
        >
            <div className="mb-2 flex items-start justify-between gap-2">
                <p className="min-w-0 text-sm font-black text-sffl-navy dark:text-white">{marketTitle(market, match)}</p>
                <span className="shrink-0 rounded-md bg-sffl-navy px-2 py-0.5 text-xs font-black text-white dark:bg-gray-600">
                    +{market.points}
                </span>
            </div>
            {options}
            {blocked && (
                <p className="mt-2 text-xs font-semibold text-amber-700 dark:text-amber-300">
                    All {bonusAllowed} bonus picks are used ({bonusUsed}/{bonusAllowed}). Remove one to pick this.
                </p>
            )}
            {picked && (
                <div className="mt-2">
                    <BankerToggle on={!!value?.banker} multiplier={bankerMultiplier} onToggle={onBanker} />
                </div>
            )}
        </div>
    );
};
