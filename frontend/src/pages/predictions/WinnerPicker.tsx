import type { PredictionMarketView, PredictionMatchView, PredictionPick, PredictionTeam } from '../../types';
import { MARGIN_BANDS, bandLabel } from '../../utils';
import { PickTile } from './PickTile';

interface Props {
    market: PredictionMarketView;
    match: PredictionMatchView;
    value: PredictionPick | undefined;
    onChange: (pick: PredictionPick | null) => void;
}

const TeamFace = ({ team }: { team: PredictionTeam }) => (
    <>
        <img
            src={team.logo || '/images/default_football.webp'}
            alt=""
            loading="lazy"
            className="h-9 w-9 rounded-full bg-white object-contain"
        />
        <span className="w-full truncate">{team.short_name || team.name}</span>
    </>
);

/**
 * Winner first, then the margin. The margin chips only appear once HOME or AWAY
 * is chosen, and the margin is optional (it just forgoes the bonus points).
 */
export const WinnerPicker = ({ market, match, value, onChange }: Props) => {
    const side = value?.side;
    const choose = (next: 'HOME' | 'DRAW' | 'AWAY') => {
        if (side === next) return onChange(null);
        // Keep an already-chosen band when switching between HOME and AWAY.
        onChange(next === 'DRAW' ? { side: next } : { side: next, band: value?.band });
    };
    const chooseBand = (band: string) => {
        if (!side || side === 'DRAW') return;
        onChange({ side, band: value?.band === band ? undefined : band });
    };

    return (
        <div>
            <div className="mb-2 flex items-baseline justify-between gap-2">
                <p className="text-sm font-black text-sffl-navy dark:text-white">Who wins?</p>
                <span className="text-xs font-bold text-gray-500 dark:text-gray-400">+{market.points} for the winner</span>
            </div>
            <div className="grid grid-cols-3 gap-2">
                <PickTile size="lg" selected={side === 'HOME'} onClick={() => choose('HOME')} aria-label={`${match.home.name} win`}>
                    <TeamFace team={match.home} />
                </PickTile>
                <PickTile size="lg" selected={side === 'DRAW'} onClick={() => choose('DRAW')} aria-label="Draw">
                    <span className="text-base">Draw</span>
                </PickTile>
                <PickTile size="lg" selected={side === 'AWAY'} onClick={() => choose('AWAY')} aria-label={`${match.away.name} win`}>
                    <TeamFace team={match.away} />
                </PickTile>
            </div>

            {(side === 'HOME' || side === 'AWAY') && (
                <div className="mt-3">
                    <div className="mb-2 flex items-baseline justify-between gap-2">
                        <p className="text-xs font-black text-sffl-navy dark:text-white">Win by (optional)</p>
                        {market.band_points ? (
                            <span className="text-xs font-bold text-gray-500 dark:text-gray-400">+{market.band_points} if you get it right</span>
                        ) : null}
                    </div>
                    <div className="grid grid-cols-4 gap-2">
                        {MARGIN_BANDS.map((band) => (
                            <PickTile key={band} selected={value?.band === band} onClick={() => chooseBand(band)}>
                                {bandLabel(band)}
                            </PickTile>
                        ))}
                    </div>
                </div>
            )}
        </div>
    );
};
